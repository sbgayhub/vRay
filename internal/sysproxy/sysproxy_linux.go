//go:build linux

package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode"
)

const (
	schemaProxy      = "org.gnome.system.proxy"
	schemaProxyHTTP  = "org.gnome.system.proxy.http"
	schemaProxyHTTPS = "org.gnome.system.proxy.https"
	schemaProxyFTP   = "org.gnome.system.proxy.ftp"
	schemaProxySOCKS = "org.gnome.system.proxy.socks"

	keyMode          = "mode"
	keyAutoConfigURL = "autoconfig-url"
	keyIgnoreHosts   = "ignore-hosts"
	keyUseSameProxy  = "use-same-proxy"
	keyHost          = "host"
	keyPort          = "port"
)

var requiredGNOMESchemas = []string{
	schemaProxy,
	schemaProxyHTTP,
	schemaProxyHTTPS,
	schemaProxyFTP,
	schemaProxySOCKS,
}

var gnomeDesktopTokens = map[string]struct{}{
	"gnome":           {},
	"gnome-classic":   {},
	"gnome-flashback": {},
	"gnome-xorg":      {},
	"gnome-wayland":   {},
	"ubuntu":          {},
	"unity":           {},
	"cinnamon":        {},
	"x-cinnamon":      {},
	"mate":            {},
	"budgie":          {},
	"pantheon":        {},
	"pop":             {},
	"elementary":      {},
	"zorin":           {},
}

var errGNOMEUnsupported = errors.New(
	"系统代理：当前环境不支持 GNOME 系统代理（需要 GNOME 兼容桌面与 org.gnome.system.proxy schema）",
)

type gsettingsProxy struct {
	runCommand func(name string, args ...string) ([]byte, error)
	getenv     func(string) string
}

type gnomeSnapshot struct {
	Mode          string   `json:"mode"`
	AutoConfigURL string   `json:"autoConfigUrl"`
	IgnoreHosts   []string `json:"ignoreHosts"`
	UseSameProxy  bool     `json:"useSameProxy"`
	HTTPHost      string   `json:"httpHost"`
	HTTPPort      int      `json:"httpPort"`
	HTTPSHost     string   `json:"httpsHost"`
	HTTPSPort     int      `json:"httpsPort"`
	FTPHost       string   `json:"ftpHost"`
	FTPPort       int      `json:"ftpPort"`
	SOCKSHost     string   `json:"socksHost"`
	SOCKSPort     int      `json:"socksPort"`
}

// New 返回 Linux 桌面环境的 GNOME gsettings 代理后端。
func New() Backend {
	return &gsettingsProxy{
		runCommand: func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).CombinedOutput()
		},
		getenv: os.Getenv,
	}
}

// Current 实现 Backend。
func (g *gsettingsProxy) Current() (Previous, error) {
	if err := g.checkSupported(); err != nil {
		return Previous{}, err
	}
	snapshot, err := g.readSnapshot()
	if err != nil {
		return Previous{}, err
	}
	return previousFromSnapshot(snapshot)
}

// Enable 实现 Backend。
func (g *gsettingsProxy) Enable(s Settings) (Previous, error) {
	host := strings.TrimSpace(s.Host)
	if host == "" {
		return Previous{}, errors.New("系统代理：代理主机不能为空")
	}
	if s.Port < 1 || s.Port > 65535 {
		return Previous{}, fmt.Errorf("系统代理：代理端口 %d 超出范围", s.Port)
	}

	prev, err := g.Current()
	if err != nil {
		return Previous{}, err
	}
	original, err := snapshotFromPrevious(prev)
	if err != nil {
		return prev, fmt.Errorf("系统代理：读取原设置快照失败：%w", err)
	}

	target := original
	target.Mode = "manual"
	target.UseSameProxy = true
	if s.Bypass == "" {
		target.IgnoreHosts = translateBypass(BypassDefault)
	} else {
		target.IgnoreHosts = translateBypass(s.Bypass)
	}
	target.HTTPHost, target.HTTPPort = host, s.Port
	target.HTTPSHost, target.HTTPSPort = host, s.Port
	target.FTPHost, target.FTPPort = host, s.Port
	target.SOCKSHost, target.SOCKSPort = host, s.Port

	if err := g.applyEnabled(target); err != nil {
		if rollbackErr := g.restoreSnapshot(original); rollbackErr != nil {
			return prev, errors.Join(
				fmt.Errorf("系统代理：启用失败：%w", err),
				fmt.Errorf("系统代理：回滚原设置失败：%w", rollbackErr),
			)
		}
		return prev, fmt.Errorf("系统代理：启用失败，已恢复原设置：%w", err)
	}
	return prev, nil
}

// Restore 实现 Backend。
func (g *gsettingsProxy) Restore(prev Previous) error {
	if err := g.checkSupported(); err != nil {
		return err
	}
	snapshot, err := snapshotFromPrevious(prev)
	if err != nil {
		return fmt.Errorf("系统代理：解析原设置快照失败：%w", err)
	}
	if err := g.restoreSnapshot(snapshot); err != nil {
		return fmt.Errorf("系统代理：恢复原设置失败：%w", err)
	}
	return nil
}

func (g *gsettingsProxy) applyEnabled(snapshot gnomeSnapshot) error {
	if err := g.writeProxyValues(snapshot); err != nil {
		return err
	}
	return g.setString(schemaProxy, keyMode, "manual")
}

func (g *gsettingsProxy) restoreSnapshot(snapshot gnomeSnapshot) error {
	switch snapshot.Mode {
	case "none":
		if err := g.setString(schemaProxy, keyMode, snapshot.Mode); err != nil {
			return err
		}
	case "auto":
		if err := g.setString(schemaProxy, keyAutoConfigURL, snapshot.AutoConfigURL); err != nil {
			return err
		}
		if err := g.setString(schemaProxy, keyMode, snapshot.Mode); err != nil {
			return err
		}
	case "manual":
	default:
		return fmt.Errorf("不支持的代理模式 %q", snapshot.Mode)
	}

	if err := g.writeProxyValues(snapshot); err != nil {
		return err
	}
	if snapshot.Mode != "auto" {
		if err := g.setString(schemaProxy, keyAutoConfigURL, snapshot.AutoConfigURL); err != nil {
			return err
		}
	}
	if snapshot.Mode == "manual" {
		if err := g.setString(schemaProxy, keyMode, snapshot.Mode); err != nil {
			return err
		}
	}
	return nil
}

func (g *gsettingsProxy) writeProxyValues(snapshot gnomeSnapshot) error {
	if err := g.setHostPort(schemaProxyHTTP, snapshot.HTTPHost, snapshot.HTTPPort); err != nil {
		return err
	}
	if err := g.setHostPort(schemaProxyHTTPS, snapshot.HTTPSHost, snapshot.HTTPSPort); err != nil {
		return err
	}
	if err := g.setHostPort(schemaProxyFTP, snapshot.FTPHost, snapshot.FTPPort); err != nil {
		return err
	}
	if err := g.setHostPort(schemaProxySOCKS, snapshot.SOCKSHost, snapshot.SOCKSPort); err != nil {
		return err
	}
	if err := g.setStringArray(schemaProxy, keyIgnoreHosts, snapshot.IgnoreHosts); err != nil {
		return err
	}
	return g.setBool(schemaProxy, keyUseSameProxy, snapshot.UseSameProxy)
}

func (g *gsettingsProxy) checkSupported() error {
	if !isGNOMEDesktop(g.getenv) {
		return fmt.Errorf(
			"%w：当前桌面不是 GNOME 兼容环境（XDG_CURRENT_DESKTOP=%q，DESKTOP_SESSION=%q）",
			errGNOMEUnsupported,
			g.getenv("XDG_CURRENT_DESKTOP"),
			g.getenv("DESKTOP_SESSION"),
		)
	}
	raw, err := g.runGSettings("list-schemas")
	if err != nil {
		return fmt.Errorf("%w：无法读取 gsettings schema：%w", errGNOMEUnsupported, err)
	}
	available := map[string]struct{}{}
	for _, line := range strings.Split(raw, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			available[name] = struct{}{}
		}
	}
	missing := []string{}
	for _, schema := range requiredGNOMESchemas {
		if _, ok := available[schema]; !ok {
			missing = append(missing, schema)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w：缺少 gsettings schema %s", errGNOMEUnsupported, strings.Join(missing, "、"))
	}
	return nil
}

func isGNOMEDesktop(getenv func(string) string) bool {
	if xdg := strings.TrimSpace(getenv("XDG_CURRENT_DESKTOP")); xdg != "" {
		return containsGNOMEDesktopToken(xdg)
	}
	if strings.TrimSpace(getenv("GNOME_DESKTOP_SESSION_ID")) != "" {
		return true
	}
	for _, name := range []string{"XDG_SESSION_DESKTOP", "DESKTOP_SESSION"} {
		if containsGNOMEDesktopToken(getenv(name)) {
			return true
		}
	}
	return false
}

func containsGNOMEDesktopToken(value string) bool {
	for _, token := range desktopTokens(value) {
		if isGNOMEDesktopToken(token) {
			return true
		}
	}
	return false
}

func desktopTokens(value string) []string {
	raw := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return r == ':' || r == ',' || r == ';' || unicode.IsSpace(r)
	})
	tokens := make([]string, 0, len(raw))
	for _, item := range raw {
		token := strings.TrimSpace(item)
		if idx := strings.LastIndexAny(token, `/\`); idx >= 0 {
			token = token[idx+1:]
		}
		token = strings.TrimSuffix(token, ".desktop")
		if token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func isGNOMEDesktopToken(token string) bool {
	if _, ok := gnomeDesktopTokens[token]; ok {
		return true
	}
	for _, suffix := range []string{"-xorg", "-wayland", "-classic", "-flashback"} {
		base := strings.TrimSuffix(token, suffix)
		if base == token {
			continue
		}
		if _, ok := gnomeDesktopTokens[base]; ok {
			return true
		}
	}
	return false
}

func (g *gsettingsProxy) readSnapshot() (gnomeSnapshot, error) {
	mode, err := g.getString(schemaProxy, keyMode)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	if mode != "none" && mode != "manual" && mode != "auto" {
		return gnomeSnapshot{}, fmt.Errorf(
			"系统代理：读取 %s %s 得到不支持的代理模式 %q",
			schemaProxy,
			keyMode,
			mode,
		)
	}
	autoConfigURL, err := g.getString(schemaProxy, keyAutoConfigURL)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	ignoreHosts, err := g.getStringArray(schemaProxy, keyIgnoreHosts)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	useSameProxy, err := g.getBool(schemaProxy, keyUseSameProxy)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	httpHost, httpPort, err := g.readHostPort(schemaProxyHTTP)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	httpsHost, httpsPort, err := g.readHostPort(schemaProxyHTTPS)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	ftpHost, ftpPort, err := g.readHostPort(schemaProxyFTP)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	socksHost, socksPort, err := g.readHostPort(schemaProxySOCKS)
	if err != nil {
		return gnomeSnapshot{}, err
	}
	return gnomeSnapshot{
		Mode:          mode,
		AutoConfigURL: autoConfigURL,
		IgnoreHosts:   ignoreHosts,
		UseSameProxy:  useSameProxy,
		HTTPHost:      httpHost,
		HTTPPort:      httpPort,
		HTTPSHost:     httpsHost,
		HTTPSPort:     httpsPort,
		FTPHost:       ftpHost,
		FTPPort:       ftpPort,
		SOCKSHost:     socksHost,
		SOCKSPort:     socksPort,
	}, nil
}

func (g *gsettingsProxy) readHostPort(schema string) (string, int, error) {
	host, err := g.getString(schema, keyHost)
	if err != nil {
		return "", 0, err
	}
	port, err := g.getPort(schema, keyPort)
	if err != nil {
		return "", 0, err
	}
	return host, port, nil
}

func previousFromSnapshot(snapshot gnomeSnapshot) (Previous, error) {
	if snapshot.IgnoreHosts == nil {
		snapshot.IgnoreHosts = []string{}
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return Previous{}, fmt.Errorf("系统代理：序列化恢复快照失败：%w", err)
	}
	address := ""
	if snapshot.HTTPHost != "" {
		address = net.JoinHostPort(snapshot.HTTPHost, strconv.Itoa(snapshot.HTTPPort))
	}
	return Previous{
		Enabled: snapshot.Mode != "none",
		Address: address,
		Bypass:  strings.Join(snapshot.IgnoreHosts, ";"),
		Extra:   string(raw),
	}, nil
}

func snapshotFromPrevious(prev Previous) (gnomeSnapshot, error) {
	if prev.Extra != "" {
		var snapshot gnomeSnapshot
		if err := json.Unmarshal([]byte(prev.Extra), &snapshot); err != nil {
			return gnomeSnapshot{}, fmt.Errorf("Extra 不是有效的 JSON：%w", err)
		}
		if err := validateSnapshot(&snapshot); err != nil {
			return gnomeSnapshot{}, err
		}
		return snapshot, nil
	}

	snapshot := gnomeSnapshot{
		Mode:         "none",
		IgnoreHosts:  []string{},
		UseSameProxy: true,
	}
	if prev.Enabled {
		snapshot.Mode = "manual"
	}
	if prev.Bypass != "" {
		snapshot.IgnoreHosts = splitSemicolonList(prev.Bypass)
	}
	if prev.Address != "" {
		host, portText, err := net.SplitHostPort(prev.Address)
		if err != nil {
			return gnomeSnapshot{}, fmt.Errorf("Address %q 不是有效的 host:port：%w", prev.Address, err)
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			return gnomeSnapshot{}, fmt.Errorf("Address %q 的端口无效：%w", prev.Address, err)
		}
		snapshot.HTTPHost = host
		snapshot.HTTPPort = port
	}
	if err := validateSnapshot(&snapshot); err != nil {
		return gnomeSnapshot{}, err
	}
	return snapshot, nil
}

func validateSnapshot(snapshot *gnomeSnapshot) error {
	if snapshot.IgnoreHosts == nil {
		snapshot.IgnoreHosts = []string{}
	}
	switch snapshot.Mode {
	case "none", "manual", "auto":
	default:
		return fmt.Errorf("恢复快照中的代理模式 %q 无效", snapshot.Mode)
	}
	ports := []struct {
		name  string
		value int
	}{
		{name: "http", value: snapshot.HTTPPort},
		{name: "https", value: snapshot.HTTPSPort},
		{name: "ftp", value: snapshot.FTPPort},
		{name: "socks", value: snapshot.SOCKSPort},
	}
	for _, port := range ports {
		if port.value < 0 || port.value > 65535 {
			return fmt.Errorf("恢复快照中的 %s 端口 %d 超出范围", port.name, port.value)
		}
	}
	return nil
}

func splitSemicolonList(value string) []string {
	items := []string{}
	for _, raw := range strings.Split(value, ";") {
		if item := strings.TrimSpace(raw); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func translateBypass(value string) []string {
	result := []string{}
	seen := map[string]struct{}{}
	appendUnique := func(item string) {
		item = strings.TrimSpace(item)
		if item == "" {
			return
		}
		if _, ok := seen[item]; ok {
			return
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}

	for _, raw := range strings.Split(value, ";") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		lower := strings.ToLower(entry)
		switch {
		case lower == "<local>":
			appendUnique("<local>")
		case lower == "localhost":
			appendUnique("localhost")
			appendUnique("::1")
		case strings.HasPrefix(entry, ".") && !strings.HasPrefix(entry, ".."):
			appendUnique("*" + entry)
		default:
			if cidr, ok := wildcardToCIDR(entry); ok {
				appendUnique(cidr)
				continue
			}
			appendUnique(entry)
		}
	}
	return result
}

func wildcardToCIDR(entry string) (string, bool) {
	if !strings.HasSuffix(entry, ".*") {
		return "", false
	}
	prefix := strings.TrimSuffix(entry, ".*")
	parts := strings.Split(prefix, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return "", false
	}
	octets := [4]int{}
	for idx, part := range parts {
		if part == "" {
			return "", false
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || value > 255 {
			return "", false
		}
		octets[idx] = value
	}
	return fmt.Sprintf(
		"%d.%d.%d.%d/%d",
		octets[0],
		octets[1],
		octets[2],
		octets[3],
		len(parts)*8,
	), true
}

func (g *gsettingsProxy) runGSettings(args ...string) (string, error) {
	output, err := g.runCommand("gsettings", args...)
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text != "" {
			return "", fmt.Errorf("执行 gsettings %s 失败：%w（%s）", strings.Join(args, " "), err, text)
		}
		return "", fmt.Errorf("执行 gsettings %s 失败：%w", strings.Join(args, " "), err)
	}
	return text, nil
}

func (g *gsettingsProxy) getRaw(schema, key string) (string, error) {
	raw, err := g.runGSettings("get", schema, key)
	if err != nil {
		return "", fmt.Errorf("读取 %s %s 失败：%w", schema, key, err)
	}
	return raw, nil
}

func (g *gsettingsProxy) getString(schema, key string) (string, error) {
	raw, err := g.getRaw(schema, key)
	if err != nil {
		return "", err
	}
	value, err := parseGVariantString(raw)
	if err != nil {
		return "", fmt.Errorf("解析 %s %s 失败：%w", schema, key, err)
	}
	return value, nil
}

func (g *gsettingsProxy) getStringArray(schema, key string) ([]string, error) {
	raw, err := g.getRaw(schema, key)
	if err != nil {
		return nil, err
	}
	value, err := parseGVariantStringArray(raw)
	if err != nil {
		return nil, fmt.Errorf("解析 %s %s 失败：%w", schema, key, err)
	}
	return value, nil
}

func (g *gsettingsProxy) getBool(schema, key string) (bool, error) {
	raw, err := g.getRaw(schema, key)
	if err != nil {
		return false, err
	}
	value, err := parseGVariantBool(raw)
	if err != nil {
		return false, fmt.Errorf("解析 %s %s 失败：%w", schema, key, err)
	}
	return value, nil
}

func (g *gsettingsProxy) getPort(schema, key string) (int, error) {
	raw, err := g.getRaw(schema, key)
	if err != nil {
		return 0, err
	}
	value, err := parseGVariantInt(raw)
	if err != nil {
		return 0, fmt.Errorf("解析 %s %s 失败：%w", schema, key, err)
	}
	if value < 0 || value > 65535 {
		return 0, fmt.Errorf("解析 %s %s 失败：端口 %d 超出范围", schema, key, value)
	}
	return value, nil
}

func (g *gsettingsProxy) setHostPort(schema, host string, port int) error {
	if err := g.setString(schema, keyHost, host); err != nil {
		return err
	}
	return g.setInt(schema, keyPort, port)
}

func (g *gsettingsProxy) setString(schema, key, value string) error {
	if _, err := g.runGSettings("set", schema, key, quoteGVariantString(value)); err != nil {
		return fmt.Errorf("设置 %s %s 失败：%w", schema, key, err)
	}
	return nil
}

func (g *gsettingsProxy) setStringArray(schema, key string, value []string) error {
	if _, err := g.runGSettings(
		"set",
		schema,
		key,
		quoteGVariantStringArray(value),
	); err != nil {
		return fmt.Errorf("设置 %s %s 失败：%w", schema, key, err)
	}
	return nil
}

func (g *gsettingsProxy) setBool(schema, key string, value bool) error {
	if _, err := g.runGSettings("set", schema, key, strconv.FormatBool(value)); err != nil {
		return fmt.Errorf("设置 %s %s 失败：%w", schema, key, err)
	}
	return nil
}

func (g *gsettingsProxy) setInt(schema, key string, value int) error {
	if _, err := g.runGSettings("set", schema, key, strconv.Itoa(value)); err != nil {
		return fmt.Errorf("设置 %s %s 失败：%w", schema, key, err)
	}
	return nil
}

func quoteGVariantString(value string) string {
	var builder strings.Builder
	builder.WriteByte('\'')
	for _, r := range value {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '\'':
			builder.WriteString(`\'`)
		case '\a':
			builder.WriteString(`\a`)
		case '\b':
			builder.WriteString(`\b`)
		case '\f':
			builder.WriteString(`\f`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		case '\v':
			builder.WriteString(`\v`)
		default:
			if r < 0x20 || r == 0x7f {
				builder.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				builder.WriteRune(r)
			}
		}
	}
	builder.WriteByte('\'')
	return builder.String()
}

func quoteGVariantStringArray(values []string) string {
	quoted := make([]string, len(values))
	for idx, value := range values {
		quoted[idx] = quoteGVariantString(value)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func parseGVariantString(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if len(value) < 2 {
		return "", fmt.Errorf("无效的 GVariant 字符串 %q", raw)
	}
	quote := value[0]
	if quote != '\'' && quote != '"' {
		return "", fmt.Errorf("无效的 GVariant 字符串 %q", raw)
	}
	var builder strings.Builder
	for idx := 1; idx < len(value); idx++ {
		switch value[idx] {
		case quote:
			if strings.TrimSpace(value[idx+1:]) != "" {
				return "", fmt.Errorf("GVariant 字符串末尾有多余内容 %q", raw)
			}
			return builder.String(), nil
		case '\\':
			decoded, next, err := decodeGVariantEscape(value, idx)
			if err != nil {
				return "", err
			}
			builder.WriteString(decoded)
			idx = next
		default:
			builder.WriteByte(value[idx])
		}
	}
	return "", fmt.Errorf("GVariant 字符串缺少结束引号 %q", raw)
}

func parseGVariantStringArray(raw string) ([]string, error) {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "@as ") {
		value = strings.TrimSpace(strings.TrimPrefix(value, "@as "))
	}
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return nil, fmt.Errorf("无效的 GVariant 字符串数组 %q", raw)
	}
	items := []string{}
	end := len(value) - 1
	idx := 1
	for {
		for idx < end && isGVariantSpace(value[idx]) {
			idx++
		}
		if idx == end {
			return items, nil
		}
		quote := value[idx]
		if quote != '\'' && quote != '"' {
			return nil, fmt.Errorf("无效的 GVariant 字符串数组 %q", raw)
		}
		idx++
		var builder strings.Builder
		closed := false
		for idx < end {
			switch value[idx] {
			case quote:
				idx++
				closed = true
			case '\\':
				decoded, next, err := decodeGVariantEscape(value[:end], idx)
				if err != nil {
					return nil, err
				}
				builder.WriteString(decoded)
				idx = next + 1
			default:
				builder.WriteByte(value[idx])
				idx++
			}
			if closed {
				break
			}
		}
		if !closed {
			return nil, fmt.Errorf("无效的 GVariant 字符串数组 %q", raw)
		}
		items = append(items, builder.String())
		for idx < end && isGVariantSpace(value[idx]) {
			idx++
		}
		if idx == end {
			return items, nil
		}
		if value[idx] != ',' {
			return nil, fmt.Errorf("无效的 GVariant 字符串数组 %q", raw)
		}
		idx++
	}
}

func parseGVariantBool(raw string) (bool, error) {
	switch strings.TrimSpace(raw) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("无效的 GVariant 布尔值 %q", raw)
	}
}

func parseGVariantInt(raw string) (int, error) {
	value := strings.TrimSpace(raw)
	for _, prefix := range []string{"int16 ", "uint16 ", "int32 ", "uint32 ", "int64 ", "uint64 ", "byte "} {
		if strings.HasPrefix(value, prefix) {
			value = strings.TrimSpace(strings.TrimPrefix(value, prefix))
			break
		}
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("无效的 GVariant 整数 %q：%w", raw, err)
	}
	return parsed, nil
}

func decodeGVariantEscape(value string, idx int) (string, int, error) {
	if idx+1 >= len(value) {
		return "", idx, fmt.Errorf("GVariant 转义不完整 %q", value)
	}
	switch value[idx+1] {
	case 'a':
		return "\a", idx + 1, nil
	case 'b':
		return "\b", idx + 1, nil
	case 'f':
		return "\f", idx + 1, nil
	case 'n':
		return "\n", idx + 1, nil
	case 'r':
		return "\r", idx + 1, nil
	case 't':
		return "\t", idx + 1, nil
	case 'v':
		return "\v", idx + 1, nil
	case '\\':
		return `\`, idx + 1, nil
	case '\'':
		return "'", idx + 1, nil
	case '"':
		return `"`, idx + 1, nil
	case 'x':
		if idx+3 >= len(value) {
			return "", idx, fmt.Errorf("GVariant 十六进制转义不完整 %q", value)
		}
		parsed, err := strconv.ParseUint(value[idx+2:idx+4], 16, 8)
		if err != nil {
			return "", idx, fmt.Errorf("无效的 GVariant 十六进制转义：%w", err)
		}
		return string([]byte{byte(parsed)}), idx + 3, nil
	case 'u':
		if idx+5 >= len(value) {
			return "", idx, fmt.Errorf("GVariant Unicode 转义不完整 %q", value)
		}
		parsed, err := strconv.ParseUint(value[idx+2:idx+6], 16, 32)
		if err != nil {
			return "", idx, fmt.Errorf("无效的 GVariant Unicode 转义：%w", err)
		}
		return string(rune(parsed)), idx + 5, nil
	case 'U':
		if idx+9 >= len(value) {
			return "", idx, fmt.Errorf("GVariant Unicode 转义不完整 %q", value)
		}
		parsed, err := strconv.ParseUint(value[idx+2:idx+10], 16, 32)
		if err != nil {
			return "", idx, fmt.Errorf("无效的 GVariant Unicode 转义：%w", err)
		}
		return string(rune(parsed)), idx + 9, nil
	default:
		next := value[idx+1]
		if next >= '0' && next <= '7' {
			end := idx + 2
			for end < len(value) && end < idx+4 && value[end] >= '0' && value[end] <= '7' {
				end++
			}
			parsed, err := strconv.ParseUint(value[idx+1:end], 8, 8)
			if err != nil {
				return "", idx, fmt.Errorf("无效的 GVariant 八进制转义：%w", err)
			}
			return string([]byte{byte(parsed)}), end - 1, nil
		}
		return "", idx, fmt.Errorf("不支持的 GVariant 转义 \\%c", next)
	}
}

func isGVariantSpace(value byte) bool {
	switch value {
	case ' ', '\t', '\n', '\r':
		return true
	default:
		return false
	}
}
