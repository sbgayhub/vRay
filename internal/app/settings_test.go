package app

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// reservePort 在测试期间保持端口打开并返回它，以便需要占用端口的测试使用。
func reservePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().(*net.TCPAddr).Port
}

// itoa 是本地保留的 strconv.Itoa 封装，便于测试中直接调用。
func itoa(n int) string { return strconv.Itoa(n) }

// waitSettings 轮询直到存储的设置满足 predicate。
func waitSettings(t *testing.T, svc *Service, ok func(prefs.View) bool) prefs.View {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := svc.State().Snapshot().Settings; ok(got) {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("settings = %+v", svc.State().Snapshot().Settings)
	return prefs.View{}
}

// 保存设置会写入它们，快照会反映结果。
func TestSaveSettingsPersists(t *testing.T) {
	svc, _ := newTestService(t)
	v := svc.State().Snapshot().Settings
	v.MixedPort = 12345
	v.LogLevel = "info"
	v.ProbeURL = "https://example.com/generate_204"
	v.LatencyConcurrency = 17
	v.LatencyTimeoutMS = 2750
	v.AutoReconnect = false
	svc.SaveSettings(v)

	got := waitSettings(t, svc, func(s prefs.View) bool { return s.MixedPort == 12345 })
	if got.LogLevel != "info" ||
		got.ProbeURL != "https://example.com/generate_204" ||
		got.LatencyConcurrency != 17 ||
		got.LatencyTimeoutMS != 2750 ||
		got.AutoReconnect {
		t.Fatalf("settings = %+v", got)
	}
}

func TestAutomaticUpdatePreferencePersists(t *testing.T) {
	svc, _ := newTestService(t)
	view := svc.State().Snapshot().Settings
	view.AutoUpdateChecks = false
	select {
	case <-svc.SaveSettings(view):
	case <-time.After(3 * time.Second):
		t.Fatal("settings save did not finish")
	}

	d, err := svc.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings.AutoUpdateChecks {
		t.Fatal("disabled daily update checks were not persisted")
	}
	if svc.State().Snapshot().Settings.AutoUpdateChecks {
		t.Fatal("snapshot still shows daily update checks enabled")
	}
}

// 超出范围的端口会被拒绝而不是截断：静默改变用户输入会让代理监听在意料之外的位置。
func TestSaveSettingsRefusesBadPort(t *testing.T) {
	svc, _ := newTestService(t)
	before := svc.State().Snapshot().Settings

	v := before
	v.MixedPort = 70000
	svc.SaveSettings(v)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if p := svc.State().Snapshot().Problem; p != nil && p.Code == "SETTINGS_INVALID" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if p := svc.State().Snapshot().Problem; p == nil || p.Code != "SETTINGS_INVALID" {
		t.Fatalf("problem = %+v, want SETTINGS_INVALID", p)
	}
	if got := svc.State().Snapshot().Settings.MixedPort; got != before.MixedPort {
		t.Fatalf("port changed to %d despite the refusal", got)
	}
}

// 未知模式或日志级别会被拒绝：两者都会进入生成的配置，存储它们只会把失败推迟到连接时。
func TestSaveSettingsRefusesBadEnums(t *testing.T) {
	cases := []struct {
		name  string
		apply func(*prefs.View)
	}{
		{"mode", func(v *prefs.View) { v.Mode = "nonsense" }},
		{"log level", func(v *prefs.View) { v.LogLevel = "verbose" }},
		{"probe url", func(v *prefs.View) { v.ProbeURL = "ftp://example.com" }},
		{"missing probe host", func(v *prefs.View) { v.ProbeURL = "https://?missing-host" }},
		{"latency concurrency", func(v *prefs.View) { v.LatencyConcurrency = 0 }},
		{"latency timeout", func(v *prefs.View) { v.LatencyTimeoutMS = 60001 }},
		{"theme", func(v *prefs.View) { v.Theme = "unknown" }},
		{"material", func(v *prefs.View) { v.Material = "unknown" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			v := svc.State().Snapshot().Settings
			tc.apply(&v)
			svc.SaveSettings(v)

			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if p := svc.State().Snapshot().Problem; p != nil && p.Code == "SETTINGS_INVALID" {
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatalf("problem = %+v, want SETTINGS_INVALID", svc.State().Snapshot().Problem)
		})
	}
}

// 保存后的并发数与超时在下一次延迟测试开始时生效。
func TestLatencyTestUsesSavedLimits(t *testing.T) {
	svc, _ := newTestService(t)
	view := svc.State().Snapshot().Settings
	view.LatencyConcurrency = 3
	view.LatencyTimeoutMS = 250
	<-svc.SaveSettings(view)

	svc.TestAll()
	prober := svc.Prober()
	if prober.Concurrency != 3 || prober.Timeout != 250*time.Millisecond {
		t.Fatalf("prober limits = %d/%s, want 3/250ms", prober.Concurrency, prober.Timeout)
	}
	prober.Wait()
}

func TestAppearanceSettingsSurviveReload(t *testing.T) {
	for _, material := range []string{"none", "mica", "micaAlt", "acrylic", "liquidGlass"} {
		t.Run(material, func(t *testing.T) {
			svc, _ := newTestService(t)
			v := svc.State().Snapshot().Settings
			v.Theme, v.Material = "dark", material
			select {
			case <-svc.SaveSettings(v):
			case <-time.After(3 * time.Second):
				t.Fatal("settings save did not finish")
			}
			if err := svc.Load(); err != nil {
				t.Fatal(err)
			}
			got := svc.State().Snapshot()
			if got.Settings.Theme != "dark" || got.Settings.Material != material || got.SettingsSaving || got.SettingsError != "" {
				t.Fatalf("saved preferences = %+v, saving=%t, error=%q", got.Settings, got.SettingsSaving, got.SettingsError)
			}
		})
	}
}

func TestGeneralSettingsPreserveTitlebarAppearance(t *testing.T) {
	svc, _ := newTestService(t)
	value := svc.State().Snapshot().Settings
	value.Theme, value.Material, value.Accent = "", "", ""
	<-svc.SaveAppearance("dark", "acrylic", "system")
	value.MixedPort = 34567
	<-svc.SaveSettings(value)
	got := svc.State().Snapshot().Settings
	if got.Theme != "dark" || got.Material != "acrylic" || got.MixedPort != 34567 {
		t.Fatalf("settings overwrote appearance: %+v", got)
	}
}

func TestSaveSettingsAppliesLoginPreference(t *testing.T) {
	for _, fails := range []bool{false, true} {
		name := "success"
		if fails {
			name = "platform failure"
		}
		t.Run(name, func(t *testing.T) {
			svc, _ := newTestService(t)
			called := false
			svc.AttachLoginSetter(func(enabled bool) error {
				called = enabled
				if fails {
					return errors.New("platform refused")
				}
				return nil
			})
			v := svc.State().Snapshot().Settings
			v.OpenAtLogin = true
			<-svc.SaveSettings(v)
			snap := svc.State().Snapshot()
			if !called || snap.Settings.OpenAtLogin == fails {
				t.Fatalf("called=%t stored=%t fails=%t", called, snap.Settings.OpenAtLogin, fails)
			}
			if fails && snap.SettingsError == "" {
				t.Fatal("platform failure was hidden")
			}
		})
	}
}

// 有效端口仍可保存。
func TestSaveSettingsAcceptsPortRange(t *testing.T) {
	for _, port := range []int{1, 65535, 2080} {
		svc, _ := newTestService(t)
		v := svc.State().Snapshot().Settings
		v.MixedPort = port
		<-svc.SaveSettings(v)
		waitSettings(t, svc, func(s prefs.View) bool { return s.MixedPort == port })
	}
}

// 自检始终会给出平台和数据目录，且绝不会返回零行。
func TestSelfCheckHasTheBasics(t *testing.T) {
	svc, _ := newTestService(t)
	checks := svc.SelfCheck()
	if len(checks) < 3 {
		t.Fatalf("checks = %d (%+v), want at least 3", len(checks), checks)
	}
	var sawPlatform, sawData, sawTun bool
	for _, c := range checks {
		if c.Name == "" {
			t.Fatalf("a check has no name: %+v", c)
		}
		switch c.State {
		case prefs.CheckOK, prefs.CheckWarn, prefs.CheckFail:
		default:
			t.Fatalf("check %q has state %q", c.Name, c.State)
		}
		switch c.Name {
		case "运行平台":
			sawPlatform = true
			if c.Detail == "" {
				t.Fatal("the platform check has no detail")
			}
		case "数据目录":
			sawData = true
		case "TUN 模式":
			sawTun = true
		}
	}
	if !sawPlatform || !sawData || !sawTun {
		t.Fatalf("missing checks: platform=%v data=%v tun=%v", sawPlatform, sawData, sawTun)
	}
}

// 端口被占用会报告为警告，因此连接失败不会令人意外。
func TestSelfCheckFlagsBusyPort(t *testing.T) {
	svc, _ := newTestService(t)
	port := reservePort(t)
	v := svc.State().Snapshot().Settings
	v.MixedPort = port
	svc.SaveSettings(v)
	waitSettings(t, svc, func(s prefs.View) bool { return s.MixedPort == port })

	checks := svc.SelfCheck()
	for _, c := range checks {
		if c.Name == "本地端口 "+itoa(port) {
			if c.State != prefs.CheckWarn {
				t.Fatalf("busy port check = %+v, want warn", c)
			}
			return
		}
	}
	t.Fatalf("no check for port %d: %+v", port, checks)
}

// portInUse 的结果与实际监听器一致。
func TestPortInUse(t *testing.T) {
	port := reservePort(t)
	if !prefs.PortInUse(port) {
		t.Fatalf("port %d is bound but reported free", port)
	}
	if prefs.PortInUse(0) || prefs.PortInUse(99999) {
		t.Fatal("an invalid port was reported in use")
	}
}

func TestSaveSettingsLANPasswordAndBuildInput(t *testing.T) {
	svc, engine := newTestService(t)
	if err := svc.AddTestProfile(testProfile(), "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	v := svc.State().Snapshot().Settings
	v.Mode = "tun"
	v.AllowLAN = true
	v.LANAuth = true
	v.LANUser = "lan-user"
	v.Tun = store.TunSettings{
		WFPBlockLeak: true,
		AutoDNS:      true,
		MTU:          1400,
		OutInterface: "auto",
		RouteTable:   "ipv4-only",
	}
	v.Stealth = store.StealthConfig{
		UAPreset:     "firefox-win",
		AlignHeaders: true,
		Scopes:       map[string]bool{"sub": true, "transport": true},
		UTLS:         "firefox",
		SyncUTLS:     true,
		TLSFragment:  true,
		FragMode:     "tlshello",
		FragLen:      "10-20",
		FragInterval: "10-15",
		UDPNoise:     true,
		NoiseType:    "rand",
		NoisePacket:  "16-32",
	}
	v.DNS = store.DNSKernelConfig{
		Mode:                "fakedns",
		DomainStrategy:      "IPIfNonMatch",
		QueryStrategy:       "UseIPv4",
		EnableParallelQuery: true,
		DomesticDNS:         "https://223.5.5.5/dns-query",
		RemoteDNS:           "https://1.1.1.1/dns-query",
		ExpectIPs:           true,
		ServeStale:          true,
		RouteOnly:           true,
		SniffExcluded:       []string{"push.apple.com"},
		Hosts:               []store.StaticHost{{Domain: "api.local", IP: "127.0.0.1"}},
		BlockQUIC:           true,
		MuxEnabled:          true,
		MuxConcurrency:      8,
		XUDPEnabled:         true,
		XUDPConcurrency:     16,
		XUDPProxyUDP443:     "reject",
		TCPFastOpen:         true,
		TCPMPTCP:            true,
		HappyEyeballs:       true,
	}
	<-svc.SaveSettings(v)

	got := svc.State().Snapshot().Settings
	if !got.AllowLAN || !got.LANAuth || got.LANUser != "lan-user" || got.LANPassConfigured {
		t.Fatalf("unexpected LAN settings: %+v", got)
	}
	if !got.Tun.WFPBlockLeak || got.Tun.MTU != 1400 || got.Stealth.UAPreset != "firefox-win" || got.DNS.QueryStrategy != "UseIPv4" {
		t.Fatalf("extended settings did not persist: tun=%+v stealth=%+v dns=%+v", got.Tun, got.Stealth, got.DNS)
	}

	// 连接后再设置局域网密码，验证密码不落盘到 db.json 且触发内核重连生效。
	if err := svc.connectForTest("p1"); err != nil {
		t.Fatalf("connectForTest: %v", err)
	}
	if err := svc.SaveLANPassword("s3cr3t-lan-pass"); err != nil {
		t.Fatalf("SaveLANPassword: %v", err)
	}
	if !svc.State().Snapshot().Settings.LANPassConfigured {
		t.Fatal("LANPassConfigured = false, want true")
	}
	dbBytes, err := os.ReadFile(svc.paths.DB())
	if err != nil {
		t.Fatalf("read db.json: %v", err)
	}
	if strings.Contains(string(dbBytes), "s3cr3t-lan-pass") {
		t.Fatalf("plaintext LAN password leaked to db.json")
	}

	// 验证 buildInputWithRules 映射出的配置可通过 configgen.Build 且携带完整 v3 字段。
	d, err := svc.store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	in := svc.buildInputWithRules(d.Profiles[0], "11111111-2222-3333-4444-555555555555", d.Settings, d.Rules)
	if in.Settings.LANPass != "s3cr3t-lan-pass" {
		t.Fatalf("LANPass = %q, want dereferenced password", in.Settings.LANPass)
	}
	if !in.Settings.FakeDNS || !in.Settings.BlockQUIC || in.Settings.DNSQueryStrategy != "UseIPv4" || !in.Settings.TLSFragment {
		t.Fatalf("v3 fields missing from buildInputWithRules: %+v", in.Settings)
	}
	if len(in.Settings.TunWFPBlockLeak) == 0 || in.Settings.TunMTU != 1400 {
		t.Fatalf("TUN v3 fields missing: %+v", in.Settings)
	}
	rawCfg, diags, err := configgen.Build(in)
	if err != nil {
		t.Fatalf("configgen.Build failed: %v (diags=%+v)", err, diags)
	}
	if !strings.Contains(string(rawCfg), "autoSystemWfpBlockLeak") || !strings.Contains(string(rawCfg), "block-quic") {
		t.Fatalf("generated config missing expected v3 fields: %s", rawCfg)
	}
	if !strings.Contains(string(engine.Config()), "autoSystemWfpBlockLeak") {
		t.Fatalf("connected engine did not receive v3 config: %s", engine.Config())
	}

	// 清除密码后 LANPassConfigured 归零。
	if err := svc.SaveLANPassword(""); err != nil {
		t.Fatalf("clear LAN password: %v", err)
	}
	if svc.State().Snapshot().Settings.LANPassConfigured {
		t.Fatal("LANPassConfigured remained true after clearing password")
	}
}
