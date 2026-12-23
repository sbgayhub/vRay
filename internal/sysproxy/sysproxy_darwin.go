//go:build darwin

package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type darwinRunner func(...string) ([]byte, error)

type darwin struct {
	run darwinRunner
}

type darwinSnapshot struct {
	Services []darwinService
}

type darwinService struct {
	Name      string
	Web       darwinProxy
	SecureWeb darwinProxy
	Socks     darwinProxy
	Auto      darwinAutoProxy
	Bypass    []string
}

type darwinProxy struct {
	Enabled       bool
	Server        string
	Port          int
	Authenticated bool
}

type darwinAutoProxy struct {
	Enabled bool
	URL     string
}

func newDarwin() Backend {
	return &darwin{run: runDarwinNetworksetup}
}

// New 返回 macOS 的 networksetup 系统代理后端。
func New() Backend { return newDarwin() }

func runDarwinNetworksetup(args ...string) ([]byte, error) {
	return exec.Command("networksetup", args...).CombinedOutput()
}

func (d *darwin) Current() (Previous, error) {
	snapshot, err := d.snapshot()
	if err != nil {
		return Previous{}, err
	}
	return snapshot.previous()
}

func (d *darwin) Enable(s Settings) (Previous, error) {
	if strings.TrimSpace(s.Host) == "" {
		return Previous{}, errors.New("系统代理：代理地址不能为空")
	}
	if s.Port < 1 || s.Port > 65535 {
		return Previous{}, fmt.Errorf("系统代理：代理端口 %d 超出有效范围", s.Port)
	}
	snapshot, err := d.snapshot()
	if err != nil {
		return Previous{}, err
	}
	previous, err := snapshot.previous()
	if err != nil {
		return Previous{}, err
	}
	for _, service := range snapshot.Services {
		if service.Web.Authenticated || service.SecureWeb.Authenticated || service.Socks.Authenticated {
			return previous, fmt.Errorf("系统代理：网络服务 %q 使用认证代理，无法在没有凭据的情况下安全还原", service.Name)
		}
	}

	domains := splitDarwinBypass(s.Bypass)
	if len(domains) == 0 {
		domains = splitDarwinBypass(BypassDefault)
	}
	server := s.Host
	port := strconv.Itoa(s.Port)
	for _, service := range snapshot.Services {
		if err := d.enableService(service.Name, server, port, domains); err != nil {
			rollbackErr := d.restoreSnapshot(snapshot)
			if rollbackErr != nil {
				return previous, errors.Join(
					fmt.Errorf("系统代理：启用网络服务 %q 失败: %w", service.Name, err),
					fmt.Errorf("系统代理：回滚网络服务失败: %w", rollbackErr),
				)
			}
			return previous, fmt.Errorf("系统代理：启用网络服务 %q 失败: %w", service.Name, err)
		}
	}
	return previous, nil
}

func (d *darwin) Restore(previous Previous) error {
	if previous.Extra == "" {
		if previous == (Previous{}) {
			return nil
		}
		return errors.New("系统代理：恢复快照缺少 macOS 网络服务信息")
	}
	var snapshot darwinSnapshot
	if err := json.Unmarshal([]byte(previous.Extra), &snapshot); err != nil {
		return fmt.Errorf("系统代理：解析 macOS 恢复快照失败: %w", err)
	}
	if len(snapshot.Services) == 0 {
		return errors.New("系统代理：macOS 恢复快照没有网络服务")
	}
	return d.restoreSnapshot(snapshot)
}

func (d *darwin) snapshot() (darwinSnapshot, error) {
	services, err := d.listServices()
	if err != nil {
		return darwinSnapshot{}, err
	}
	if len(services) == 0 {
		return darwinSnapshot{}, errors.New("系统代理：networksetup 未返回任何网络服务")
	}

	snapshot := darwinSnapshot{Services: make([]darwinService, 0, len(services))}
	for _, name := range services {
		service, err := d.readService(name)
		if err != nil {
			return darwinSnapshot{}, err
		}
		snapshot.Services = append(snapshot.Services, service)
	}
	return snapshot, nil
}

func (d *darwin) listServices() ([]string, error) {
	out, err := d.command("-listallnetworkservices")
	if err != nil {
		return nil, fmt.Errorf("系统代理：读取 macOS 网络服务失败: %w", err)
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "An asterisk (") {
			continue
		}
		line = strings.TrimPrefix(line, "*")
		if line != "" {
			services = append(services, line)
		}
	}
	return services, nil
}

func (d *darwin) readService(name string) (darwinService, error) {
	web, err := d.readProxy(name, "-getwebproxy", "HTTP")
	if err != nil {
		return darwinService{}, err
	}
	secureWeb, err := d.readProxy(name, "-getsecurewebproxy", "HTTPS")
	if err != nil {
		return darwinService{}, err
	}
	socks, err := d.readProxy(name, "-getsocksfirewallproxy", "SOCKS")
	if err != nil {
		return darwinService{}, err
	}
	auto, err := d.readAutoProxy(name)
	if err != nil {
		return darwinService{}, err
	}
	bypass, err := d.readBypass(name)
	if err != nil {
		return darwinService{}, err
	}
	return darwinService{Name: name, Web: web, SecureWeb: secureWeb, Socks: socks, Auto: auto, Bypass: bypass}, nil
}

func (d *darwin) readProxy(service, command, label string) (darwinProxy, error) {
	out, err := d.command(command, service)
	if err != nil {
		return darwinProxy{}, fmt.Errorf("系统代理：读取网络服务 %q 的 %s 代理失败: %w", service, label, err)
	}
	proxy, err := parseDarwinProxy(string(out))
	if err != nil {
		return darwinProxy{}, fmt.Errorf("系统代理：解析网络服务 %q 的 %s 代理失败: %w", service, label, err)
	}
	return proxy, nil
}

func (d *darwin) readAutoProxy(service string) (darwinAutoProxy, error) {
	out, err := d.command("-getautoproxyurl", service)
	if err != nil {
		return darwinAutoProxy{}, fmt.Errorf("系统代理：读取网络服务 %q 的 PAC 失败: %w", service, err)
	}
	fields := darwinFields(string(out))
	enabled, err := parseDarwinBool(fields["enabled"])
	if err != nil {
		return darwinAutoProxy{}, fmt.Errorf("PAC enabled: %w", err)
	}
	return darwinAutoProxy{Enabled: enabled, URL: fields["url"]}, nil
}

func (d *darwin) readBypass(service string) ([]string, error) {
	out, err := d.command("-getproxybypassdomains", service)
	if err != nil {
		return nil, fmt.Errorf("系统代理：读取网络服务 %q 的绕过域名失败: %w", service, err)
	}
	return parseDarwinBypass(string(out)), nil
}

func parseDarwinProxy(output string) (darwinProxy, error) {
	fields := darwinFields(output)
	enabled, err := parseDarwinBool(fields["enabled"])
	if err != nil {
		return darwinProxy{}, fmt.Errorf("proxy enabled: %w", err)
	}
	port, err := strconv.Atoi(fields["port"])
	if err != nil || port < 0 || port > 65535 {
		return darwinProxy{}, fmt.Errorf("invalid proxy port %q", fields["port"])
	}
	authenticated, err := parseDarwinBool(fields["authenticated proxy enabled"])
	if err != nil {
		return darwinProxy{}, fmt.Errorf("authenticated proxy enabled: %w", err)
	}
	return darwinProxy{Enabled: enabled, Server: fields["server"], Port: port, Authenticated: authenticated}, nil
}

func parseDarwinBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "on", "true", "1":
		return true, nil
	case "no", "off", "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean value %q", value)
	}
}

func darwinFields(output string) map[string]string {
	fields := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}
	return fields
}

func parseDarwinBypass(output string) []string {
	var domains []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasSuffix(line, ":") || strings.Contains(strings.ToLower(line), "aren't any bypass") {
			continue
		}
		domains = append(domains, strings.Fields(line)...)
	}
	return domains
}

func splitDarwinBypass(value string) []string {
	var domains []string
	for _, domain := range strings.Split(value, ";") {
		if domain = strings.TrimSpace(domain); domain != "" {
			domains = append(domains, domain)
		}
	}
	return domains
}

func (s darwinSnapshot) previous() (Previous, error) {
	if len(s.Services) == 0 {
		return Previous{}, errors.New("系统代理：macOS 恢复快照没有网络服务")
	}
	var previous Previous
	for _, service := range s.Services {
		previous.Enabled = previous.Enabled || service.Web.Enabled || service.SecureWeb.Enabled || service.Socks.Enabled || service.Auto.Enabled
	}
	first := s.Services[0]
	if first.Web.Server != "" {
		previous.Address = fmt.Sprintf("%s:%d", first.Web.Server, first.Web.Port)
	}
	previous.Bypass = strings.Join(first.Bypass, ";")
	extra, err := json.Marshal(s)
	if err != nil {
		return Previous{}, fmt.Errorf("系统代理：编码 macOS 恢复快照失败: %w", err)
	}
	previous.Extra = string(extra)
	return previous, nil
}

func (d *darwin) enableService(service, server, port string, domains []string) error {
	operations := [][]string{
		{"-setwebproxy", service, server, port, "off"},
		{"-setwebproxystate", service, "on"},
		{"-setsecurewebproxy", service, server, port, "off"},
		{"-setsecurewebproxystate", service, "on"},
		{"-setsocksfirewallproxy", service, server, port, "off"},
		{"-setsocksfirewallproxystate", service, "on"},
		{"-setautoproxystate", service, "off"},
		darwinBypassCommand(service, domains),
	}
	for _, operation := range operations {
		if _, err := d.command(operation...); err != nil {
			return err
		}
	}
	return nil
}

func (d *darwin) restoreSnapshot(snapshot darwinSnapshot) error {
	var restoreErrors []error
	for _, service := range snapshot.Services {
		if err := d.restoreService(service); err != nil {
			restoreErrors = append(restoreErrors, err)
		}
	}
	return errors.Join(restoreErrors...)
}

func (d *darwin) restoreService(service darwinService) error {
	var restoreErrors []error
	for _, proxy := range []struct {
		label string
		set   string
		state string
		value darwinProxy
	}{
		{label: "HTTP", set: "-setwebproxy", state: "-setwebproxystate", value: service.Web},
		{label: "HTTPS", set: "-setsecurewebproxy", state: "-setsecurewebproxystate", value: service.SecureWeb},
		{label: "SOCKS", set: "-setsocksfirewallproxy", state: "-setsocksfirewallproxystate", value: service.Socks},
	} {
		if err := d.restoreProxy(service.Name, proxy.set, proxy.state, proxy.value); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("网络服务 %q 的 %s 代理: %w", service.Name, proxy.label, err))
		}
	}
	if _, err := d.command(darwinBypassCommand(service.Name, service.Bypass)...); err != nil {
		restoreErrors = append(restoreErrors, fmt.Errorf("网络服务 %q 的绕过域名: %w", service.Name, err))
	}
	if service.Auto.URL != "" {
		if _, err := d.command("-setautoproxyurl", service.Name, service.Auto.URL); err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("网络服务 %q 的 PAC 地址: %w", service.Name, err))
		}
	}
	autoState := "off"
	if service.Auto.Enabled {
		autoState = "on"
	}
	if _, err := d.command("-setautoproxystate", service.Name, autoState); err != nil {
		restoreErrors = append(restoreErrors, fmt.Errorf("网络服务 %q 的 PAC 状态: %w", service.Name, err))
	}
	return errors.Join(restoreErrors...)
}

func (d *darwin) restoreProxy(service, setCommand, stateCommand string, proxy darwinProxy) error {
	if proxy.Authenticated {
		return errors.New("原代理启用了认证，缺少凭据无法安全还原")
	}
	if _, err := d.command(setCommand, service, proxy.Server, strconv.Itoa(proxy.Port), "off"); err != nil {
		return fmt.Errorf("设置地址: %w", err)
	}
	state := "off"
	if proxy.Enabled {
		state = "on"
	}
	if _, err := d.command(stateCommand, service, state); err != nil {
		return fmt.Errorf("设置状态: %w", err)
	}
	return nil
}

func darwinBypassCommand(service string, domains []string) []string {
	command := []string{"-setproxybypassdomains", service}
	if len(domains) == 0 {
		return append(command, "Empty")
	}
	return append(command, domains...)
}

func (d *darwin) command(args ...string) ([]byte, error) {
	if d.run == nil {
		return nil, errors.New("系统代理：networksetup 命令执行器未初始化")
	}
	out, err := d.run(args...)
	if err != nil {
		if detail := strings.TrimSpace(string(out)); detail != "" {
			return nil, fmt.Errorf("networksetup %s: %s: %w", strings.Join(args, " "), detail, err)
		}
		return nil, fmt.Errorf("networksetup %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}
