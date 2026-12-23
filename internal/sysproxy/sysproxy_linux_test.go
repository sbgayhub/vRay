//go:build linux

package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type gsettingsCall struct {
	name string
	args []string
}

type fakeGSettings struct {
	values  map[string]string
	schemas []string
	env     map[string]string
	calls   []gsettingsCall
	fail    func(args []string, seq int) error
	seq     int
}

func newFakeGSettings(values map[string]string) *fakeGSettings {
	if values == nil {
		values = cleanGNOMEState()
	}
	return &fakeGSettings{
		values:  values,
		schemas: append([]string(nil), requiredGNOMESchemas...),
		env:     map[string]string{"XDG_CURRENT_DESKTOP": "GNOME"},
	}
}

func cleanGNOMEState() map[string]string {
	return map[string]string{
		schemaProxy + " " + keyMode:          "'none'",
		schemaProxy + " " + keyAutoConfigURL: "''",
		schemaProxy + " " + keyIgnoreHosts:   "['localhost', '127.0.0.0/8', '::1']",
		schemaProxy + " " + keyUseSameProxy:  "true",
		schemaProxyHTTP + " " + keyHost:      "''",
		schemaProxyHTTP + " " + keyPort:      "8080",
		schemaProxyHTTPS + " " + keyHost:     "''",
		schemaProxyHTTPS + " " + keyPort:     "0",
		schemaProxyFTP + " " + keyHost:       "''",
		schemaProxyFTP + " " + keyPort:       "0",
		schemaProxySOCKS + " " + keyHost:     "''",
		schemaProxySOCKS + " " + keyPort:     "0",
	}
}

func originalGNOMEState() map[string]string {
	return map[string]string{
		schemaProxy + " " + keyMode:          "'auto'",
		schemaProxy + " " + keyAutoConfigURL: "'http://corp.example.com/proxy.pac'",
		schemaProxy + " " + keyIgnoreHosts:   `['localhost', '*.corp.local', 'quote\'s', 'back\\slash']`,
		schemaProxy + " " + keyUseSameProxy:  "false",
		schemaProxyHTTP + " " + keyHost:      "'proxy.corp.example'",
		schemaProxyHTTP + " " + keyPort:      "3128",
		schemaProxyHTTPS + " " + keyHost:     "'secure.corp.example'",
		schemaProxyHTTPS + " " + keyPort:     "8443",
		schemaProxyFTP + " " + keyHost:       "'ftp.corp.example'",
		schemaProxyFTP + " " + keyPort:       "2121",
		schemaProxySOCKS + " " + keyHost:     "'socks.corp.example'",
		schemaProxySOCKS + " " + keyPort:     "1080",
	}
}

func (f *fakeGSettings) run(name string, args ...string) ([]byte, error) {
	f.seq++
	f.calls = append(f.calls, gsettingsCall{
		name: name,
		args: append([]string(nil), args...),
	})
	if f.fail != nil {
		if err := f.fail(args, f.seq); err != nil {
			return []byte("fake gsettings failure"), err
		}
	}
	if name != "gsettings" {
		return nil, fmt.Errorf("unexpected command %q", name)
	}
	if len(args) == 0 {
		return nil, errors.New("missing gsettings action")
	}
	switch args[0] {
	case "list-schemas":
		return []byte(strings.Join(f.schemas, "\n") + "\n"), nil
	case "get":
		if len(args) != 3 {
			return nil, fmt.Errorf("unexpected get args %v", args)
		}
		value, ok := f.values[args[1]+" "+args[2]]
		if !ok {
			return nil, fmt.Errorf("No such key %q", args[2])
		}
		return []byte(value + "\n"), nil
	case "set":
		if len(args) != 4 {
			return nil, fmt.Errorf("unexpected set args %v", args)
		}
		f.values[args[1]+" "+args[2]] = args[3]
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected gsettings action %q", args[0])
	}
}

func (f *fakeGSettings) getenv(key string) string {
	return f.env[key]
}

func (f *fakeGSettings) backend() *gsettingsProxy {
	return &gsettingsProxy{
		runCommand: f.run,
		getenv:     f.getenv,
	}
}

func decodeFakeSnapshot(t *testing.T, fake *fakeGSettings) gnomeSnapshot {
	t.Helper()
	snapshot, err := fake.backend().readSnapshot()
	if err != nil {
		t.Fatalf("readSnapshot: %v", err)
	}
	return snapshot
}

func setArguments(fake *fakeGSettings) map[string]string {
	sets := map[string]string{}
	for _, call := range fake.calls {
		if len(call.args) == 4 && call.args[0] == "set" {
			sets[call.args[1]+" "+call.args[2]] = call.args[3]
		}
	}
	return sets
}

func TestGNOMECurrentReadsSnapshot(t *testing.T) {
	fake := newFakeGSettings(originalGNOMEState())
	prev, err := fake.backend().Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if !prev.Enabled {
		t.Fatal("auto mode should report the proxy as enabled")
	}
	if prev.Address != "proxy.corp.example:3128" {
		t.Fatalf("Address = %q, want proxy.corp.example:3128", prev.Address)
	}
	if want := `localhost;*.corp.local;quote's;back\slash`; prev.Bypass != want {
		t.Fatalf("Bypass = %q, want %q", prev.Bypass, want)
	}

	var got gnomeSnapshot
	if err := json.Unmarshal([]byte(prev.Extra), &got); err != nil {
		t.Fatalf("unmarshal Extra: %v", err)
	}
	want := gnomeSnapshot{
		Mode:          "auto",
		AutoConfigURL: "http://corp.example.com/proxy.pac",
		IgnoreHosts:   []string{"localhost", "*.corp.local", "quote's", `back\slash`},
		UseSameProxy:  false,
		HTTPHost:      "proxy.corp.example",
		HTTPPort:      3128,
		HTTPSHost:     "secure.corp.example",
		HTTPSPort:     8443,
		FTPHost:       "ftp.corp.example",
		FTPPort:       2121,
		SOCKSHost:     "socks.corp.example",
		SOCKSPort:     1080,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Extra snapshot = %+v, want %+v", got, want)
	}
}

func TestGNOMECurrentCleanState(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	prev, err := fake.backend().Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if prev.Enabled {
		t.Fatal("clean state should report the proxy as disabled")
	}
	if prev.Address != "" {
		t.Fatalf("Address = %q, want empty", prev.Address)
	}
	if want := "localhost;127.0.0.0/8;::1"; prev.Bypass != want {
		t.Fatalf("Bypass = %q, want %q", prev.Bypass, want)
	}
	if prev.Extra == "" {
		t.Fatal("clean state should still carry a restorable snapshot")
	}
}

func TestGNOMEEnableAndRestoreRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		state map[string]string
	}{
		{name: "preconfigured-auto", state: originalGNOMEState()},
		{name: "clean", state: cleanGNOMEState()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeGSettings(tc.state)
			backend := fake.backend()
			original := decodeFakeSnapshot(t, fake)

			prev, err := backend.Enable(Settings{
				Host:   "127.0.0.1",
				Port:   2080,
				Bypass: "localhost;127.*;10.*;172.16.*;192.168.*;*.corp.local;.internal;intranet;<local>",
			})
			if err != nil {
				t.Fatalf("Enable: %v", err)
			}
			if prev.Enabled != (original.Mode != "none") {
				t.Fatalf("prev.Enabled = %v, original mode = %q", prev.Enabled, original.Mode)
			}
			if original.HTTPHost != "" {
				wantAddress := fmt.Sprintf("%s:%d", original.HTTPHost, original.HTTPPort)
				if prev.Address != wantAddress {
					t.Fatalf("prev.Address = %q, want %q", prev.Address, wantAddress)
				}
			}

			active := decodeFakeSnapshot(t, fake)
			wantActive := gnomeSnapshot{
				Mode:          "manual",
				AutoConfigURL: original.AutoConfigURL,
				IgnoreHosts: []string{
					"localhost",
					"::1",
					"127.0.0.0/8",
					"10.0.0.0/8",
					"172.16.0.0/16",
					"192.168.0.0/16",
					"*.corp.local",
					"*.internal",
					"intranet",
					"<local>",
				},
				UseSameProxy: true,
				HTTPHost:     "127.0.0.1",
				HTTPPort:     2080,
				HTTPSHost:    "127.0.0.1",
				HTTPSPort:    2080,
				FTPHost:      "127.0.0.1",
				FTPPort:      2080,
				SOCKSHost:    "127.0.0.1",
				SOCKSPort:    2080,
			}
			if !reflect.DeepEqual(active, wantActive) {
				t.Fatalf("active snapshot = %+v, want %+v", active, wantActive)
			}

			var lastSet []string
			for _, call := range fake.calls {
				if len(call.args) == 4 && call.args[0] == "set" {
					lastSet = call.args
				}
			}
			wantLastSet := []string{"set", schemaProxy, keyMode, "'manual'"}
			if !reflect.DeepEqual(lastSet, wantLastSet) {
				t.Fatalf("last set call = %v, want %v", lastSet, wantLastSet)
			}

			current, err := backend.Current()
			if err != nil {
				t.Fatalf("Current after Enable: %v", err)
			}
			if !current.Enabled || current.Address != "127.0.0.1:2080" {
				t.Fatalf("Current after Enable = %+v", current)
			}

			if err := backend.Restore(prev); err != nil {
				t.Fatalf("Restore: %v", err)
			}
			restored := decodeFakeSnapshot(t, fake)
			if !reflect.DeepEqual(restored, original) {
				t.Fatalf("restored snapshot = %+v, want %+v", restored, original)
			}
		})
	}
}

func TestGNOMEEnableUsesDefaultBypass(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	backend := fake.backend()
	original := decodeFakeSnapshot(t, fake)
	prev, err := backend.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	wantIgnoreHosts := []string{
		"localhost",
		"::1",
		"127.0.0.0/8",
		"10.0.0.0/8",
	}
	for octet := 16; octet <= 31; octet++ {
		wantIgnoreHosts = append(wantIgnoreHosts, fmt.Sprintf("172.%d.0.0/16", octet))
	}
	wantIgnoreHosts = append(wantIgnoreHosts, "192.168.0.0/16", "<local>")
	wantArg := quoteGVariantStringArray(wantIgnoreHosts)
	if got := setArguments(fake)[schemaProxy+" "+keyIgnoreHosts]; got != wantArg {
		t.Fatalf("ignore-hosts gsettings argument = %q, want %q", got, wantArg)
	}
	ignoreHosts := decodeFakeSnapshot(t, fake).IgnoreHosts
	for _, host := range []string{"intranet", "nas"} {
		if !libproxyLocalBypassMatches(ignoreHosts, host) {
			t.Fatalf("libproxy <local> should match single-label host %q", host)
		}
	}
	for _, host := range []string{"printer.local", "intranet.corp", "8.8.8.8", "2001:4860:4860::8888"} {
		if libproxyLocalBypassMatches(ignoreHosts, host) {
			t.Fatalf("libproxy <local> should not match %q", host)
		}
	}
	if err := backend.Restore(prev); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restored := decodeFakeSnapshot(t, fake); !reflect.DeepEqual(restored, original) {
		t.Fatalf("restored snapshot = %+v, want %+v", restored, original)
	}
}

func libproxyLocalBypassMatches(entries []string, host string) bool {
	return slices.Contains(entries, "<local>") && host != "" && !strings.ContainsAny(host, ".:")
}

func TestGNOMEEnableRollsBackPartialFailure(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		key    string
	}{
		{name: "ignore-hosts", schema: schemaProxy, key: keyIgnoreHosts},
		{name: "socks-port", schema: schemaProxySOCKS, key: keyPort},
		{name: "mode", schema: schemaProxy, key: keyMode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeGSettings(originalGNOMEState())
			backend := fake.backend()
			original := decodeFakeSnapshot(t, fake)
			failed := false
			fake.fail = func(args []string, _ int) error {
				if failed || len(args) != 4 || args[0] != "set" {
					return nil
				}
				if args[1] == tc.schema && args[2] == tc.key {
					failed = true
					return errors.New("simulated gsettings failure")
				}
				return nil
			}

			_, err := backend.Enable(Settings{
				Host:   "127.0.0.1",
				Port:   2080,
				Bypass: "localhost",
			})
			if err == nil {
				t.Fatal("Enable reported success after a partial write failure")
			}
			if !failed {
				t.Fatal("the simulated failure was never injected")
			}
			if !strings.Contains(err.Error(), "已恢复原设置") {
				t.Fatalf("Enable error did not report rollback: %v", err)
			}
			after := decodeFakeSnapshot(t, fake)
			if !reflect.DeepEqual(after, original) {
				t.Fatalf("state after rollback = %+v, want %+v", after, original)
			}
		})
	}
}

func TestGNOMEEnableRollbackFailureKeepsBothErrors(t *testing.T) {
	fake := newFakeGSettings(originalGNOMEState())
	backend := fake.backend()
	enableFailed := false
	fake.fail = func(args []string, _ int) error {
		if len(args) != 4 || args[0] != "set" || args[1] != schemaProxy || args[2] != keyMode {
			return nil
		}
		if args[3] == "'manual'" {
			enableFailed = true
			return errors.New("enable mode failed")
		}
		if enableFailed && args[3] == "'auto'" {
			return errors.New("rollback mode failed")
		}
		return nil
	}

	_, err := backend.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err == nil {
		t.Fatal("Enable reported success when both enable and rollback failed")
	}
	message := err.Error()
	if !strings.Contains(message, "启用失败") || !strings.Contains(message, "回滚原设置失败") {
		t.Fatalf("error did not preserve both failures: %v", err)
	}
}

func TestGNOMERestoreFailureReturnsError(t *testing.T) {
	fake := newFakeGSettings(originalGNOMEState())
	backend := fake.backend()
	prev, err := backend.Enable(Settings{Host: "127.0.0.1", Port: 2080})
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	fake.fail = func(args []string, _ int) error {
		if len(args) == 4 && args[0] == "set" &&
			args[1] == schemaProxyHTTP && args[2] == keyHost {
			return errors.New("simulated restore failure")
		}
		return nil
	}
	if err := backend.Restore(prev); err == nil {
		t.Fatal("Restore reported success after gsettings failed")
	}
}

func TestGNOMEUnsupportedDesktop(t *testing.T) {
	fake := newFakeGSettings(originalGNOMEState())
	fake.env = map[string]string{
		"XDG_CURRENT_DESKTOP": "KDE",
		"DESKTOP_SESSION":     "gnome",
	}
	backend := fake.backend()

	if _, err := backend.Current(); !errors.Is(err, errGNOMEUnsupported) {
		t.Fatalf("Current error = %v, want unsupported", err)
	}
	if _, err := backend.Enable(Settings{Host: "127.0.0.1", Port: 2080}); !errors.Is(err, errGNOMEUnsupported) {
		t.Fatalf("Enable error = %v, want unsupported", err)
	}
	if err := backend.Restore(Previous{}); !errors.Is(err, errGNOMEUnsupported) {
		t.Fatalf("Restore error = %v, want unsupported", err)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("gsettings was invoked in an unsupported desktop: %v", fake.calls)
	}
}

func TestGNOMEDesktopDetection(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "gnome", env: map[string]string{"XDG_CURRENT_DESKTOP": "GNOME"}, want: true},
		{name: "ubuntu-gnome", env: map[string]string{"XDG_CURRENT_DESKTOP": "ubuntu:GNOME"}, want: true},
		{name: "cinnamon", env: map[string]string{"XDG_CURRENT_DESKTOP": "X-Cinnamon"}, want: true},
		{name: "mate", env: map[string]string{"XDG_CURRENT_DESKTOP": "MATE"}, want: true},
		{
			name: "session-fallback",
			env:  map[string]string{"DESKTOP_SESSION": "/usr/share/xsessions/gnome-xorg.desktop"},
			want: true,
		},
		{name: "gnome-session-id", env: map[string]string{"GNOME_DESKTOP_SESSION_ID": "this-is-deprecated"}, want: true},
		{name: "kde", env: map[string]string{"XDG_CURRENT_DESKTOP": "KDE"}, want: false},
		{name: "xfce", env: map[string]string{"XDG_CURRENT_DESKTOP": "XFCE"}, want: false},
		{name: "empty", env: map[string]string{}, want: false},
		{
			name: "xdg-takes-precedence",
			env: map[string]string{
				"XDG_CURRENT_DESKTOP": "KDE",
				"DESKTOP_SESSION":     "gnome",
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isGNOMEDesktop(func(key string) string { return tc.env[key] })
			if got != tc.want {
				t.Fatalf("isGNOMEDesktop = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGNOMEMissingSchemaIsUnsupported(t *testing.T) {
	methods := []struct {
		name string
		call func(*gsettingsProxy) error
	}{
		{
			name: "Current",
			call: func(backend *gsettingsProxy) error {
				_, err := backend.Current()
				return err
			},
		},
		{
			name: "Enable",
			call: func(backend *gsettingsProxy) error {
				_, err := backend.Enable(Settings{Host: "127.0.0.1", Port: 2080})
				return err
			},
		},
		{
			name: "Restore",
			call: func(backend *gsettingsProxy) error {
				return backend.Restore(Previous{})
			},
		},
	}
	for _, schema := range []string{schemaProxy, schemaProxySOCKS} {
		t.Run(schema, func(t *testing.T) {
			for _, method := range methods {
				t.Run(method.name, func(t *testing.T) {
					fake := newFakeGSettings(originalGNOMEState())
					kept := fake.schemas[:0]
					for _, item := range fake.schemas {
						if item != schema {
							kept = append(kept, item)
						}
					}
					fake.schemas = kept
					err := method.call(fake.backend())
					if !errors.Is(err, errGNOMEUnsupported) {
						t.Fatalf("error = %v, want unsupported", err)
					}
					if !strings.Contains(err.Error(), "缺少 gsettings schema") ||
						!strings.Contains(err.Error(), schema) {
						t.Fatalf("error should name missing schema %s: %v", schema, err)
					}
					if len(fake.calls) != 1 || len(fake.calls[0].args) == 0 ||
						fake.calls[0].args[0] != "list-schemas" {
						t.Fatalf("unexpected gsettings calls: %v", fake.calls)
					}
				})
			}
		})
	}
}

func TestGNOMESchemaCheckCommandFailureIsUnsupported(t *testing.T) {
	fake := newFakeGSettings(originalGNOMEState())
	fake.fail = func(args []string, _ int) error {
		if len(args) > 0 && args[0] == "list-schemas" {
			return errors.New("gsettings not found")
		}
		return nil
	}
	if _, err := fake.backend().Current(); !errors.Is(err, errGNOMEUnsupported) {
		t.Fatalf("Current error = %v, want unsupported", err)
	}
}

func TestGNOMEEnablePassesExpectedGSettingsArguments(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	if _, err := fake.backend().Enable(Settings{
		Host:   "127.0.0.1",
		Port:   2080,
		Bypass: `localhost;*.corp.local;*.local;intranet;10.0.0.0/8;.internal; <LoCaL> ;<local>;quote's;back\slash`,
	}); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if len(fake.calls) == 0 || len(fake.calls[0].args) == 0 || fake.calls[0].args[0] != "list-schemas" {
		t.Fatalf("first gsettings call = %+v, want list-schemas", fake.calls)
	}
	got := setArguments(fake)
	want := map[string]string{
		schemaProxyHTTP + " " + keyHost:     "'127.0.0.1'",
		schemaProxyHTTP + " " + keyPort:     "2080",
		schemaProxyHTTPS + " " + keyHost:    "'127.0.0.1'",
		schemaProxyHTTPS + " " + keyPort:    "2080",
		schemaProxyFTP + " " + keyHost:      "'127.0.0.1'",
		schemaProxyFTP + " " + keyPort:      "2080",
		schemaProxySOCKS + " " + keyHost:    "'127.0.0.1'",
		schemaProxySOCKS + " " + keyPort:    "2080",
		schemaProxy + " " + keyIgnoreHosts:  `['localhost', '::1', '*.corp.local', '*.local', 'intranet', '10.0.0.0/8', '*.internal', '<local>', 'quote\'s', 'back\\slash']`,
		schemaProxy + " " + keyUseSameProxy: "true",
		schemaProxy + " " + keyMode:         "'manual'",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("set arguments = %#v, want %#v", got, want)
	}
}

func TestGNOMEEnableDoesNotInsertLocalMarkerIntoCustomBypass(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	if _, err := fake.backend().Enable(Settings{
		Host:   "127.0.0.1",
		Port:   2080,
		Bypass: "intranet;*.local",
	}); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	got := setArguments(fake)[schemaProxy+" "+keyIgnoreHosts]
	if want := `['intranet', '*.local']`; got != want {
		t.Fatalf("ignore-hosts gsettings argument = %q, want %q", got, want)
	}
}

func TestGVariantQuoteParseRoundTrip(t *testing.T) {
	values := []string{
		"",
		"localhost",
		"quote's",
		`back\slash`,
		"tab\tnewline\n",
		"中文",
		"control\x01",
	}
	for _, value := range values {
		quoted := quoteGVariantString(value)
		parsed, err := parseGVariantString(quoted)
		if err != nil {
			t.Fatalf("parseGVariantString(%q): %v", quoted, err)
		}
		if parsed != value {
			t.Fatalf("round trip = %q, want %q (quoted %q)", parsed, value, quoted)
		}
	}

	array := []string{"localhost", "*.corp.local", "quote's", `back\slash`, ""}
	quotedArray := quoteGVariantStringArray(array)
	parsedArray, err := parseGVariantStringArray(quotedArray)
	if err != nil {
		t.Fatalf("parseGVariantStringArray(%q): %v", quotedArray, err)
	}
	if !reflect.DeepEqual(parsedArray, array) {
		t.Fatalf("array round trip = %#v, want %#v", parsedArray, array)
	}

	for _, raw := range []string{"[]", "@as []", "['a', \"b\"]"} {
		if _, err := parseGVariantStringArray(raw); err != nil {
			t.Fatalf("parseGVariantStringArray(%q): %v", raw, err)
		}
	}
	if value, err := parseGVariantInt("uint32 2080"); err != nil || value != 2080 {
		t.Fatalf("parseGVariantInt = %d, %v; want 2080", value, err)
	}
	if value, err := parseGVariantBool("true"); err != nil || !value {
		t.Fatalf("parseGVariantBool = %v, %v; want true", value, err)
	}
	if _, err := parseGVariantStringArray("not-an-array"); err == nil {
		t.Fatal("parseGVariantStringArray accepted malformed input")
	}
}

func TestGNOMERestoreRejectsMalformedExtra(t *testing.T) {
	cases := []struct {
		name  string
		extra string
	}{
		{name: "invalid-json", extra: "{"},
		{name: "unknown-mode", extra: `{"mode":"bogus"}`},
		{name: "invalid-port", extra: `{"mode":"manual","httpPort":70000}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeGSettings(originalGNOMEState())
			err := fake.backend().Restore(Previous{Extra: tc.extra})
			if err == nil {
				t.Fatal("Restore accepted a malformed snapshot")
			}
			if !strings.Contains(err.Error(), "解析原设置快照失败") {
				t.Fatalf("Restore error = %v", err)
			}
			for _, call := range fake.calls {
				if len(call.args) > 0 && call.args[0] == "set" {
					t.Fatalf("Restore wrote settings despite malformed snapshot: %v", call.args)
				}
			}
		})
	}
}

func TestGNOMERestoreFallbackFromGenericPrevious(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	err := fake.backend().Restore(Previous{
		Enabled: true,
		Address: "old.example.com:1080",
		Bypass:  "localhost; *.corp.local",
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got := decodeFakeSnapshot(t, fake)
	want := gnomeSnapshot{
		Mode:         "manual",
		IgnoreHosts:  []string{"localhost", "*.corp.local"},
		UseSameProxy: true,
		HTTPHost:     "old.example.com",
		HTTPPort:     1080,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored snapshot = %+v, want %+v", got, want)
	}
}

func TestGNOMEEnableRejectsInvalidSettings(t *testing.T) {
	cases := []Settings{
		{},
		{Host: "127.0.0.1", Port: 0},
		{Host: "127.0.0.1", Port: 65536},
		{Host: "   ", Port: 2080},
	}
	for _, settings := range cases {
		fake := newFakeGSettings(cleanGNOMEState())
		if _, err := fake.backend().Enable(settings); err == nil {
			t.Fatalf("Enable(%+v) reported success", settings)
		}
		if len(fake.calls) != 0 {
			t.Fatalf("Enable(%+v) invoked gsettings before validation: %v", settings, fake.calls)
		}
	}
}

func TestGNOMECurrentRejectsUnknownMode(t *testing.T) {
	fake := newFakeGSettings(cleanGNOMEState())
	fake.values[schemaProxy+" "+keyMode] = "'bogus'"
	if _, err := fake.backend().Current(); err == nil {
		t.Fatal("Current accepted an unknown proxy mode")
	}
}
