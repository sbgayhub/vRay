package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/geo"
	"github.com/sbgayhub/vray/internal/store"
)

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

func TestRuleSourcesRoundTrip(t *testing.T) {
	svc, _ := newTestService(t)
	rule := store.Rule{
		ID:       "r-src",
		Name:     "平板设备直连",
		Enabled:  true,
		Sources:  []string{"192.168.1.50", "10.0.0.0/24"},
		Outbound: configgen.TagDirect,
	}
	svc.SaveRule(rule)
	waitForCondition(t, "rule saved", func() bool {
		return len(svc.State().Snapshot().Rules) == 1
	})

	snap := svc.State().Snapshot()
	if len(snap.Rules) != 1 || len(snap.Rules[0].Sources) != 2 || snap.Rules[0].Sources[0] != "192.168.1.50" {
		t.Fatalf("Rules snapshot = %+v", snap.Rules)
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	compiled := configRules(d.Rules)
	if len(compiled) != 1 || len(compiled[0].Sources) != 2 || compiled[0].Sources[1] != "10.0.0.0/24" {
		t.Fatalf("compiled configRules = %+v", compiled)
	}
}

func TestPreviewXrayConfigAndStealthHelpers(t *testing.T) {
	svc, _ := newTestService(t)

	if _, err := svc.PreviewXrayConfig("all", true); err == nil {
		t.Fatal("expected error when no profile exists")
	}

	// 带 AllowInsecure 且未钉扎证书的节点也应能安全生成预览。
	rawOb, _ := json.Marshal(configgen.Outbound{
		Name:          "tls-insecure",
		Protocol:      "vless",
		Address:       "edge.example.com",
		Port:          443,
		Security:      "tls",
		SNI:           "edge.example.com",
		AllowInsecure: true,
	})
	p := store.Profile{
		ID:          "p-insecure",
		Name:        "tls-insecure",
		Protocol:    store.ProtoVLESS,
		Address:     "edge.example.com",
		Port:        443,
		RawOutbound: rawOb,
	}
	const uuidSecret = "11111111-2222-3333-4444-555555555555"
	if err := svc.AddTestProfile(p, uuidSecret); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	redacted, err := svc.PreviewXrayConfig("all", true)
	if err != nil {
		t.Fatalf("PreviewXrayConfig(redacted): %v", err)
	}
	if strings.Contains(redacted, uuidSecret) {
		t.Fatalf("redacted preview leaked UUID: %s", redacted)
	}
	if !strings.Contains(redacted, "<REDACTED:UUID>") {
		t.Fatalf("redacted preview missing placeholder: %s", redacted)
	}

	plain, err := svc.PreviewXrayConfig("outbounds", false)
	if err != nil {
		t.Fatalf("PreviewXrayConfig(plain outbounds): %v", err)
	}
	if !strings.Contains(plain, uuidSecret) || !strings.Contains(plain, `"outbounds"`) {
		t.Fatalf("plain outbounds preview missing expected content: %s", plain)
	}

	dnsSection, err := svc.PreviewXrayConfig("dns", true)
	if err != nil {
		t.Fatalf("PreviewXrayConfig(dns): %v", err)
	}
	if !strings.Contains(dnsSection, `"dns"`) {
		t.Fatalf("dns section unexpected: %s", dnsSection)
	}

	if snapText := svc.HeaderSnapshot(); !strings.Contains(strings.ToLower(snapText), "user-agent:") {
		t.Fatalf("HeaderSnapshot unexpected: %s", snapText)
	}
	if safe, issues := svc.AuditStealthRisk(); !safe || len(issues) != 0 {
		t.Fatalf("default stealth should be safe, got safe=%v issues=%v", safe, issues)
	}

	// 自定义 Go-http-client 应被风控自检识别。
	v := svc.State().Snapshot().Settings
	v.Stealth.UAPreset = "custom"
	v.Stealth.CustomUA = "Go-http-client/2.0"
	v.Stealth.AlignHeaders = false
	<-svc.SaveSettings(v)
	if safe, issues := svc.AuditStealthRisk(); safe || len(issues) == 0 {
		t.Fatalf("expected Go-http-client to fail audit, got safe=%v issues=%v", safe, issues)
	}
}

func TestShareLinkQRAndCleanDedupe(t *testing.T) {
	svc, _ := newTestService(t)
	p1 := testProfile()
	p2 := testProfile()
	p2.ID = "p2"
	p2.Name = "tokyo-active"
	p3 := store.Profile{
		ID: "p3", Name: "us", Protocol: store.ProtoTrojan, Address: "us.example.com", Port: 443,
	}
	if err := svc.AddTestProfile(p1, "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddTestProfile(p2, "22222222-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddTestProfile(p3, "trojan-pass"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	link, err := svc.ShareLink("p1")
	if err != nil || !strings.HasPrefix(link, "vless://") {
		t.Fatalf("ShareLink = %q, err=%v", link, err)
	}
	matrix, err := svc.ShareQRMatrix("p1")
	if err != nil || len(matrix) < 21 || len(matrix) != len(matrix[0]) {
		t.Fatalf("ShareQRMatrix invalid: len=%d err=%v", len(matrix), err)
	}

	// 连接 p2 后执行去重：应移除同地址端口的 p1，保护当前活跃节点 p2。
	if err := svc.connectForTest("p2"); err != nil {
		t.Fatalf("connectForTest(p2): %v", err)
	}
	removed, err := svc.CleanAndDedupeProfiles()
	if err != nil {
		t.Fatalf("CleanAndDedupeProfiles: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	snap := svc.State().Snapshot()
	if len(snap.Profiles) != 2 {
		t.Fatalf("remaining profiles = %+v", snap.Profiles)
	}
	hasP2 := false
	for _, p := range snap.Profiles {
		if p.ID == "p2" {
			hasP2 = true
		}
	}
	if !hasP2 {
		t.Fatalf("active profile p2 was dropped during dedupe: %+v", snap.Profiles)
	}
}

func TestSubscriptionRegexFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := strings.Join([]string{
			"vless://11111111-2222-3333-4444-555555555555@jp1.example.com:443?security=none#JP-Tokyo-01",
			"vless://22222222-2222-3333-4444-555555555555@jp2.example.com:443?security=none#JP-Expire-Notice",
			"vless://33333333-2222-3333-4444-555555555555@us1.example.com:443?security=none#US-LA-01",
		}, "\n")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	svc, _ := newTestService(t)
	svc.httpClient = srv.Client()
	src := managedSource(t, svc, srv.URL)
	srcID := src.ID

	svc.SaveSource(SourceEdit{
		ID:           srcID,
		Name:         "filter-sub",
		URL:          srv.URL,
		IncludeRegex: "^JP-",
		ExcludeRegex: "Expire",
		Enabled:      true,
	})
	waitSourceSaved(t, svc)

	svc.RefreshSource(srcID)
	waitSourceRefreshed(t, svc, srcID)

	snap := svc.State().Snapshot()
	if len(snap.Profiles) != 1 || snap.Profiles[0].Name != "JP-Tokyo-01" {
		t.Fatalf("filtered profiles = %+v, want only JP-Tokyo-01", snap.Profiles)
	}
	if snap.Sources[0].FilteredCount != 2 {
		t.Fatalf("FilteredCount = %d, want 2", snap.Sources[0].FilteredCount)
	}
}

func waitSourceSaved(t *testing.T, svc *Service) {
	t.Helper()
	waitForCondition(t, "source saved", func() bool {
		return svc.State().Snapshot().SourceResult == "订阅已保存"
	})
}

func waitSourceRefreshed(t *testing.T, svc *Service, srcID string) {
	t.Helper()
	waitForCondition(t, "source refreshed", func() bool {
		snap := svc.State().Snapshot()
		if snap.SourceResult == "" || snap.SourceResult == "订阅已保存" {
			return false
		}
		for _, s := range snap.Sources {
			if s.ID == srcID && !s.Updating {
				return true
			}
		}
		return false
	})
}

func TestBackupExportImportRoundTrip(t *testing.T) {
	svc, _ := newTestService(t)
	rawOb, _ := json.Marshal(configgen.Outbound{
		Name:           "wg-secret",
		Protocol:       "wireguard",
		Address:        "wg.example.com",
		Port:           51820,
		Secret:         "inline-secret-leak",
		PeerPublicKey:  "peer-pub-keep",
		PreSharedKey:   "wg-psk-leak",
		FinalMask:      "salamander",
		FinalMaskParam: "salamander-pass-leak",
		Headers: map[string]string{
			"Authorization": "Bearer auth-leak",
			"User-Agent":    "Mozilla/5.0",
		},
	})
	p := store.Profile{
		ID:          "p-wg",
		Name:        "wg-secret",
		Protocol:    store.ProtoWireGuard,
		Address:     "wg.example.com",
		Port:        51820,
		RawOutbound: rawOb,
	}
	if err := svc.AddTestProfile(p, "wg-privkey"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLANPassword("lan-pass-leak"); err != nil {
		t.Fatal(err)
	}
	svc.SaveRule(store.Rule{
		ID: "r1", Name: "来源规则", Enabled: true, Sources: []string{"192.168.1.9"}, Outbound: configgen.TagDirect,
	})
	waitForCondition(t, "backup rule saved", func() bool {
		return len(svc.State().Snapshot().Rules) == 1
	})
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	raw, err := svc.ExportBackup(true)
	if err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}
	text := string(raw)
	for _, leak := range []string{"inline-secret-leak", "wg-psk-leak", "salamander-pass-leak", "auth-leak", "lan-pass-leak", "lan-auth-pass"} {
		if strings.Contains(text, leak) {
			t.Fatalf("ExportBackup leaked %q:\n%s", leak, text)
		}
	}
	if !strings.Contains(text, "peer-pub-keep") || !strings.Contains(text, "192.168.1.9") {
		t.Fatalf("ExportBackup dropped non-secret fields:\n%s", text)
	}

	// 导入到新服务，验证设置、规则、节点恢复，且悬空 ActiveProfile 被清理。
	svc2, _ := newTestService(t)
	var payload BackupPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal backup: %v", err)
	}
	payload.Settings.ActiveProfile = "missing-node-id"
	modified, _ := json.Marshal(payload)
	if err := svc2.ImportBackup(modified); err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	d2, err := svc2.store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	if d2.Settings.ActiveProfile != "" {
		t.Fatalf("dangling ActiveProfile = %q, want empty", d2.Settings.ActiveProfile)
	}
	if len(d2.Rules) != 1 || len(d2.Profiles) != 1 {
		t.Fatalf("restored counts rules=%d profiles=%d", len(d2.Rules), len(d2.Profiles))
	}

	// 非法 JSON / 不支持版本 / 越界设置应被拒绝。
	for _, bad := range []string{
		`{`,
		`{"version": 99}`,
		`{"version": 1, "settings": {"mixedPort": 99999}}`,
		`{"version": 1, "settings": {"theme": "neon"}}`,
	} {
		if err := svc2.ImportBackup([]byte(bad)); err == nil {
			t.Errorf("ImportBackup accepted invalid payload %s", bad)
		}
	}
}

type stealthAwareEngine struct {
	*FakeEngine
	gotSet        configgen.Settings
	gotAllowProbe bool
	prepareCalled bool
}

func (e *stealthAwareEngine) PrepareNode(_ context.Context, node configgen.Outbound) (configgen.Outbound, error) {
	e.prepareCalled = true
	return node, nil
}

func (e *stealthAwareEngine) NodeHTTPClientWithSettings(_ context.Context, _ configgen.Outbound, set configgen.Settings, allowStdTLSProbe bool) (*http.Client, func(), error) {
	e.gotSet = set
	e.gotAllowProbe = allowStdTLSProbe
	return &http.Client{Timeout: time.Second}, func() {}, nil
}

func TestStealthGeoECHNodeDialerAndNoStdTLSProbe(t *testing.T) {
	svc, baseEngine := newTestService(t)
	eng := &stealthAwareEngine{FakeEngine: baseEngine}
	svc.engine = eng

	rawOb, _ := json.Marshal(configgen.Outbound{
		Name:          "ws-tls-insecure",
		Protocol:      "vless",
		Address:       "edge.example.com",
		Port:          443,
		Network:       "ws",
		Security:      "tls",
		AllowInsecure: true,
	})
	p := store.Profile{
		ID:          "p-ech",
		Name:        "ws-tls-insecure",
		Protocol:    store.ProtoVLESS,
		Address:     "edge.example.com",
		Port:        443,
		RawOutbound: rawOb,
	}
	if err := svc.AddTestProfile(p, "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	v := svc.State().Snapshot().Settings
	v.Stealth = store.DefaultStealthConfig()
	v.Stealth.ECHEnabled = true
	v.Stealth.ECHDoH = "https://1.1.1.1/dns-query"
	v.Stealth.NoStdTLSProbe = true
	<-svc.SaveSettings(v)

	// 1) AttachGeo 应自动注入浏览器请求头（ScopeGeo）。
	var gotGeoUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotGeoUA = r.Header.Get("User-Agent")
		http.NotFound(w, r)
	}))
	defer srv.Close()

	dl := geo.New(t.TempDir())
	dl.Source = srv.URL
	dl.Files = []string{"a.dat"}
	dl.Client = srv.Client()
	svc.AttachGeo(dl)
	if dl.PrepareRequest == nil {
		t.Fatal("AttachGeo did not wire PrepareRequest")
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/a.dat", nil)
	dl.PrepareRequest(req)
	resp, err := srv.Client().Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	if gotGeoUA == "" || strings.Contains(strings.ToLower(gotGeoUA), "go-http-client") {
		t.Fatalf("geo download UA = %q, want browser UA", gotGeoUA)
	}

	// 2) buildInputWithRules 应映射 DefaultECHConfigList 与区分 WS/XHTTP 请求头。
	d, err := svc.store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	in := svc.buildInputWithRules(d.Profiles[0], "11111111-2222-3333-4444-555555555555", d.Settings, d.Rules)
	if in.Settings.DefaultECHConfigList != "https://1.1.1.1/dns-query" {
		t.Fatalf("DefaultECHConfigList = %q, want https://1.1.1.1/dns-query", in.Settings.DefaultECHConfigList)
	}
	if in.Settings.TransportHeaders["Sec-Fetch-Mode"] != "websocket" {
		t.Fatalf("TransportHeaders Sec-Fetch-Mode = %q, want websocket", in.Settings.TransportHeaders["Sec-Fetch-Mode"])
	}
	if in.Settings.XHTTPHeaders["Sec-Fetch-Mode"] != "cors" {
		t.Fatalf("XHTTPHeaders Sec-Fetch-Mode = %q, want cors", in.Settings.XHTTPHeaders["Sec-Fetch-Mode"])
	}

	// 3) NoStdTLSProbe=true 时连接 AllowInsecure 且未固定指纹的节点应拒绝调用 PrepareNode。
	svc.Connect("p-ech")
	waitPhase(t, svc, PhaseFailed)
	if eng.prepareCalled {
		t.Fatal("PrepareNode must not be called when NoStdTLSProbe is enabled")
	}
	if prob := svc.State().Snapshot().Problem; prob == nil || prob.Code != "NODE_TLS_FAILED" {
		t.Fatalf("Problem = %+v, want NODE_TLS_FAILED", prob)
	}

	// 4) clientForNode 应把 Stealth 设置与 allowStdTLSProbe=false 传入 NodeHTTPClientWithSettings，
	//    并继承全局 HappyEyeballs / TCPFastOpen / TCPMPTCP，与活动主引擎一致。
	snap := svc.State().Snapshot()
	client, cleanup, err := svc.clientForNode(context.Background(), snap.Profiles[0])
	if err != nil {
		t.Fatalf("clientForNode: %v", err)
	}
	cleanup()
	if client == nil {
		t.Fatal("clientForNode returned nil client")
	}
	if eng.gotAllowProbe {
		t.Fatal("NodeHTTPClientWithSettings allowStdTLSProbe = true, want false")
	}
	if eng.gotSet.DefaultFingerprint != "chrome" || eng.gotSet.DefaultECHConfigList != "https://1.1.1.1/dns-query" {
		t.Fatalf("NodeHTTPClientWithSettings did not receive Stealth settings: %+v", eng.gotSet)
	}
	if eng.gotSet.HappyEyeballs || eng.gotSet.TCPFastOpen || eng.gotSet.TCPMPTCP {
		t.Fatalf("default TCP tuning settings should remain disabled: %+v", eng.gotSet)
	}

	v = svc.State().Snapshot().Settings
	v.DNS.HappyEyeballs = true
	v.DNS.TCPFastOpen = true
	v.DNS.TCPMPTCP = true
	<-svc.SaveSettings(v)

	snap = svc.State().Snapshot()
	client, cleanup, err = svc.clientForNode(context.Background(), snap.Profiles[0])
	if err != nil {
		t.Fatalf("clientForNode with TCP tuning: %v", err)
	}
	cleanup()
	if client == nil {
		t.Fatal("clientForNode with TCP tuning returned nil client")
	}
	if !eng.gotSet.HappyEyeballs || !eng.gotSet.TCPFastOpen || !eng.gotSet.TCPMPTCP {
		t.Fatalf("NodeHTTPClientWithSettings did not receive global TCP tuning settings: %+v", eng.gotSet)
	}
}
