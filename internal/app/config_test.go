package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/geo"
	"github.com/sbgayhub/vray/internal/store"
)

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
