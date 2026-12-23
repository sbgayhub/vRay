//go:build darwin

package sysproxy

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type fakeDarwinService struct {
	web       darwinProxy
	secureWeb darwinProxy
	socks     darwinProxy
	auto      darwinAutoProxy
	bypass    []string
}

type fakeDarwinNetworksetup struct {
	services   map[string]fakeDarwinService
	order      []string
	failOnce   string
	failAlways string
	failed     bool
}

func (f *fakeDarwinNetworksetup) run(args ...string) ([]byte, error) {
	if len(args) == 0 {
		return nil, errors.New("missing command")
	}
	if args[0] == f.failAlways {
		return []byte("persistent injected failure"), errors.New("persistent injected failure")
	}
	if args[0] == f.failOnce && !f.failed {
		f.failed = true
		return []byte("injected failure"), errors.New("injected failure")
	}
	if args[0] == "-listallnetworkservices" {
		var lines []string
		for index, name := range f.order {
			if index == 1 {
				name = "*" + name
			}
			lines = append(lines, name)
		}
		return []byte("An asterisk (*) denotes that a network service is disabled.\n" + strings.Join(lines, "\n")), nil
	}
	if len(args) < 2 {
		return nil, errors.New("missing service")
	}
	service, ok := f.services[args[1]]
	if !ok {
		return nil, errors.New("unknown service")
	}
	switch args[0] {
	case "-getwebproxy":
		return fakeDarwinProxyOutput(service.web), nil
	case "-getsecurewebproxy":
		return fakeDarwinProxyOutput(service.secureWeb), nil
	case "-getsocksfirewallproxy":
		return fakeDarwinProxyOutput(service.socks), nil
	case "-getautoproxyurl":
		return []byte("Enabled: " + yesNo(service.auto.Enabled) + "\nURL: " + service.auto.URL + "\n"), nil
	case "-getproxybypassdomains":
		return []byte("Bypassed Proxy Domains:\n" + strings.Join(service.bypass, "\n")), nil
	case "-setwebproxy":
		if len(args) < 5 || args[4] != "off" {
			return nil, errors.New("authenticated proxy flag was not disabled")
		}
		service.web.Server, service.web.Port = args[2], mustPort(args[3])
	case "-setwebproxystate":
		service.web.Enabled = args[2] == "on"
	case "-setsecurewebproxy":
		if len(args) < 5 || args[4] != "off" {
			return nil, errors.New("authenticated proxy flag was not disabled")
		}
		service.secureWeb.Server, service.secureWeb.Port = args[2], mustPort(args[3])
	case "-setsecurewebproxystate":
		service.secureWeb.Enabled = args[2] == "on"
	case "-setsocksfirewallproxy":
		if len(args) < 5 || args[4] != "off" {
			return nil, errors.New("authenticated proxy flag was not disabled")
		}
		service.socks.Server, service.socks.Port = args[2], mustPort(args[3])
	case "-setsocksfirewallproxystate":
		service.socks.Enabled = args[2] == "on"
	case "-setautoproxyurl":
		service.auto.URL = args[2]
	case "-setautoproxystate":
		service.auto.Enabled = args[2] == "on"
	case "-setproxybypassdomains":
		if len(args) == 3 && args[2] == "Empty" {
			service.bypass = nil
		} else {
			service.bypass = append([]string(nil), args[2:]...)
		}
	default:
		return nil, errors.New("unknown command")
	}
	f.services[args[1]] = service
	return nil, nil
}

func fakeDarwinProxyOutput(proxy darwinProxy) []byte {
	return []byte("Enabled: " + yesNo(proxy.Enabled) + "\nServer: " + proxy.Server + "\nPort: " + strconv.Itoa(proxy.Port) + "\nAuthenticated Proxy Enabled: " + yesNo(proxy.Authenticated) + "\n")
}

func yesNo(value bool) string {
	if value {
		return "Yes"
	}
	return "No"
}

func mustPort(value string) int {
	port, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return port
}

func seededDarwinBackend() (*darwin, *fakeDarwinNetworksetup, darwinSnapshot) {
	initial := darwinSnapshot{Services: []darwinService{
		{
			Name:      "Wi-Fi",
			Web:       darwinProxy{Enabled: true, Server: "old-http.example", Port: 3128},
			SecureWeb: darwinProxy{Enabled: false, Server: "old-https.example", Port: 4443},
			Socks:     darwinProxy{Enabled: true, Server: "old-socks.example", Port: 1080},
			Auto:      darwinAutoProxy{Enabled: true, URL: "https://proxy.example/pac"},
			Bypass:    []string{"localhost", "*.corp.example"},
		},
		{
			Name:      "USB 10/100/1000 LAN",
			Web:       darwinProxy{Server: "lan-http.example", Port: 8080},
			SecureWeb: darwinProxy{Server: "lan-https.example", Port: 8443},
			Bypass:    []string{"lan.local"},
		},
	}}
	fake := &fakeDarwinNetworksetup{services: make(map[string]fakeDarwinService), order: []string{"Wi-Fi", "USB 10/100/1000 LAN"}}
	for _, service := range initial.Services {
		fake.services[service.Name] = fakeDarwinService{web: service.Web, secureWeb: service.SecureWeb, socks: service.Socks, auto: service.Auto, bypass: append([]string(nil), service.Bypass...)}
	}
	return &darwin{run: fake.run}, fake, initial
}

func snapshotFakeState(fake *fakeDarwinNetworksetup, order []string) darwinSnapshot {
	snapshot := darwinSnapshot{Services: make([]darwinService, 0, len(order))}
	for _, name := range order {
		service := fake.services[name]
		snapshot.Services = append(snapshot.Services, darwinService{Name: name, Web: service.web, SecureWeb: service.secureWeb, Socks: service.socks, Auto: service.auto, Bypass: append([]string(nil), service.bypass...)})
	}
	return snapshot
}

func TestDarwinEnableRestoreRoundTrip(t *testing.T) {
	b, fake, initial := seededDarwinBackend()

	previous, err := b.Enable(Settings{Host: "127.0.0.1", Port: 2080, Bypass: "corp.local;*.internal"})
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !previous.Enabled || previous.Address != "old-http.example:3128" {
		t.Fatalf("unexpected previous state: %+v", previous)
	}
	for _, name := range fake.order {
		service := fake.services[name]
		for _, proxy := range []darwinProxy{service.web, service.secureWeb, service.socks} {
			if !proxy.Enabled || proxy.Server != "127.0.0.1" || proxy.Port != 2080 {
				t.Fatalf("service %q was not enabled consistently: %+v", name, service)
			}
		}
		if service.auto.Enabled || !reflect.DeepEqual(service.bypass, []string{"corp.local", "*.internal"}) {
			t.Fatalf("service %q has wrong PAC or bypass state: %+v", name, service)
		}
	}

	if err := b.Restore(previous); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got := snapshotFakeState(fake, fake.order)
	if !reflect.DeepEqual(got, initial) {
		t.Fatalf("restored state differs from initial state:\n got: %#v\nwant: %#v", got, initial)
	}
}

func TestDarwinEnableRollsBackPartialFailure(t *testing.T) {
	b, fake, initial := seededDarwinBackend()
	fake.failOnce = "-setsocksfirewallproxystate"

	_, err := b.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err == nil || !strings.Contains(err.Error(), "Wi-Fi") {
		t.Fatalf("Enable error = %v, want service context", err)
	}
	got := snapshotFakeState(fake, fake.order)
	if !reflect.DeepEqual(got, initial) {
		t.Fatalf("rollback did not restore initial state:\n got: %#v\nwant: %#v", got, initial)
	}
}

func TestDarwinEnableReportsRollbackFailure(t *testing.T) {
	b, fake, _ := seededDarwinBackend()
	fake.failAlways = "-setwebproxy"

	_, err := b.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err == nil || !strings.Contains(err.Error(), "回滚网络服务失败") || !strings.Contains(err.Error(), "persistent injected failure") {
		t.Fatalf("Enable error = %v, want explicit rollback failure", err)
	}
}

func TestDarwinEnableRejectsAuthenticatedProxyBeforeMutation(t *testing.T) {
	b, fake, initial := seededDarwinBackend()
	service := fake.services["Wi-Fi"]
	service.web.Authenticated = true
	fake.services["Wi-Fi"] = service
	initial.Services[0].Web.Authenticated = true

	_, err := b.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err == nil || !strings.Contains(err.Error(), "认证代理") {
		t.Fatalf("Enable error = %v, want authenticated proxy explanation", err)
	}
	got := snapshotFakeState(fake, fake.order)
	if !reflect.DeepEqual(got, initial) {
		t.Fatalf("authenticated proxy rejection mutated state:\n got: %#v\nwant: %#v", got, initial)
	}
}

func TestDarwinReadErrorsIncludeServiceAndOperation(t *testing.T) {
	b, fake, _ := seededDarwinBackend()
	fake.failOnce = "-getsecurewebproxy"

	_, err := b.Current()
	if err == nil || !strings.Contains(err.Error(), "Wi-Fi") || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("Current error = %v, want service and operation context", err)
	}
}

func TestParseDarwinBypassIgnoresTitleAndPreservesDomains(t *testing.T) {
	got := parseDarwinBypass("Bypassed Proxy Domains:\nlocalhost\n*.corp.example\n")
	want := []string{"localhost", "*.corp.example"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDarwinBypass() = %#v, want %#v", got, want)
	}
}

func TestDarwinRestoreRejectsInvalidSnapshot(t *testing.T) {
	b, _, _ := seededDarwinBackend()
	if err := b.Restore(Previous{Extra: "{"}); err == nil || !strings.Contains(err.Error(), "解析 macOS 恢复快照") {
		t.Fatalf("Restore error = %v, want invalid snapshot explanation", err)
	}
}

func TestDarwinRestoreRejectsEmptySnapshot(t *testing.T) {
	b, _, _ := seededDarwinBackend()
	if err := b.Restore(Previous{Extra: "{\"Services\":null}"}); err == nil || !strings.Contains(err.Error(), "没有网络服务") {
		t.Fatalf("Restore error = %v, want empty snapshot explanation", err)
	}
}

func TestDarwinBypassCommandClearsWithNativeEmptyToken(t *testing.T) {
	got := darwinBypassCommand("Wi-Fi", nil)
	want := []string{"-setproxybypassdomains", "Wi-Fi", "Empty"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("darwinBypassCommand() = %#v, want %#v", got, want)
	}
}

func TestDarwinCommandReportsUnavailableNetworksetup(t *testing.T) {
	b := &darwin{run: func(...string) ([]byte, error) {
		return nil, errors.New("executable not found")
	}}
	_, err := b.Current()
	if err == nil || !strings.Contains(err.Error(), "networksetup") || !strings.Contains(err.Error(), "executable not found") {
		t.Fatalf("Current error = %v, want networksetup availability details", err)
	}
}
