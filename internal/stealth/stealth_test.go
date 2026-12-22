package stealth

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sbgayhub/vray/internal/store"
)

func TestPresetsAndLookup(t *testing.T) {
	all := Presets()
	wantIDs := []string{"chrome-win", "edge-win", "firefox-win", "safari-mac", "rotate", "custom"}
	if len(all) != len(wantIDs) {
		t.Fatalf("Presets() len = %d, want %d", len(all), len(wantIDs))
	}
	for i, id := range wantIDs {
		if all[i].ID != id {
			t.Errorf("Presets()[%d].ID = %q, want %q", i, all[i].ID, id)
		}
		got := LookupPreset(strings.ToUpper(id))
		if got.ID != id {
			t.Errorf("LookupPreset(%q).ID = %q, want %q", id, got.ID, id)
		}
	}

	// 验证返回副本不被外部修改污染。
	all[0].ID = "mutated"
	if LookupPreset("chrome-win").ID != "chrome-win" {
		t.Fatalf("Presets() slice mutation leaked into builtinPresets")
	}

	// 未知与空 ID 回退到 chrome-win。
	for _, unknown := range []string{"", "   ", "nonexistent"} {
		if got := LookupPreset(unknown); got.ID != "chrome-win" {
			t.Errorf("LookupPreset(%q).ID = %q, want chrome-win", unknown, got.ID)
		}
	}
}

func TestResolveUA(t *testing.T) {
	// 默认配置不应包含 Go-http-client。
	defUA := ResolveUA(store.DefaultStealthConfig())
	if defUA == "" || strings.Contains(strings.ToLower(defUA), "go-http-client") {
		t.Fatalf("default ResolveUA = %q, must be browser UA without Go-http-client", defUA)
	}
	if defUA != LookupPreset("chrome-win").UserAgent {
		t.Errorf("default ResolveUA = %q, want chrome-win UA", defUA)
	}

	// 各固定预设。
	for _, id := range []string{"chrome-win", "edge-win", "firefox-win", "safari-mac"} {
		ua := ResolveUA(store.StealthConfig{UAPreset: id})
		if ua != LookupPreset(id).UserAgent {
			t.Errorf("ResolveUA(%s) = %q, want %q", id, ua, LookupPreset(id).UserAgent)
		}
	}

	// custom 有值与空值回退。
	customUA := "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/135.0.0.0 Safari/537.36"
	if got := ResolveUA(store.StealthConfig{UAPreset: "custom", CustomUA: "  " + customUA + "  "}); got != customUA {
		t.Errorf("ResolveUA(custom) = %q, want %q", got, customUA)
	}
	if got := ResolveUA(store.StealthConfig{UAPreset: "custom", CustomUA: "   "}); got != LookupPreset("chrome-win").UserAgent {
		t.Errorf("ResolveUA(empty custom) = %q, want chrome-win fallback", got)
	}

	// rotate 模式应轮换覆盖全部 4 个主流浏览器 UA。
	seen := make(map[string]bool)
	for i := 0; i < len(rotatePool); i++ {
		ua := ResolveUA(store.StealthConfig{UAPreset: "rotate"})
		if ua == "" {
			t.Fatalf("rotate ResolveUA returned empty string at step %d", i)
		}
		seen[ua] = true
	}
	if len(seen) != len(rotatePool) {
		t.Errorf("rotate ResolveUA covered %d distinct UAs, want %d", len(seen), len(rotatePool))
	}
}

func TestResolveUTLS(t *testing.T) {
	tests := []struct {
		name string
		cfg  store.StealthConfig
		want string
	}{
		{
			name: "sync chrome-win",
			cfg:  store.StealthConfig{UAPreset: "chrome-win", SyncUTLS: true, UTLS: "firefox"},
			want: "chrome",
		},
		{
			name: "sync edge-win",
			cfg:  store.StealthConfig{UAPreset: "edge-win", SyncUTLS: true},
			want: "edge",
		},
		{
			name: "sync firefox-win",
			cfg:  store.StealthConfig{UAPreset: "firefox-win", SyncUTLS: true},
			want: "firefox",
		},
		{
			name: "sync safari-mac",
			cfg:  store.StealthConfig{UAPreset: "safari-mac", SyncUTLS: true},
			want: "safari",
		},
		{
			name: "sync rotate",
			cfg:  store.StealthConfig{UAPreset: "rotate", SyncUTLS: true},
			want: "random",
		},
		{
			name: "sync custom uses explicit utls",
			cfg:  store.StealthConfig{UAPreset: "custom", SyncUTLS: true, UTLS: "ios"},
			want: "ios",
		},
		{
			name: "sync custom empty fallback",
			cfg:  store.StealthConfig{UAPreset: "custom", SyncUTLS: true},
			want: "chrome",
		},
		{
			name: "manual utls",
			cfg:  store.StealthConfig{UAPreset: "chrome-win", SyncUTLS: false, UTLS: "firefox"},
			want: "firefox",
		},
		{
			name: "manual empty fallback",
			cfg:  store.StealthConfig{UAPreset: "firefox-win", SyncUTLS: false},
			want: "chrome",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveUTLS(tc.cfg); got != tc.want {
				t.Errorf("ResolveUTLS() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScopeEnabled(t *testing.T) {
	// Scopes 为 nil 时默认全部开启。
	nilCfg := store.StealthConfig{Scopes: nil}
	for _, sc := range []string{ScopeSub, ScopeProbe, ScopeSpeed, ScopeExitIP, ScopeGeo, ScopeTransport} {
		if !ScopeEnabled(nilCfg, sc) {
			t.Errorf("ScopeEnabled(nil, %q) = false, want true", sc)
		}
	}

	cfg := store.StealthConfig{
		Scopes: map[string]bool{
			ScopeSub:       true,
			ScopeProbe:     false,
			ScopeTransport: true,
		},
	}
	if !ScopeEnabled(cfg, "SUB") {
		t.Error("ScopeEnabled should be case-insensitive")
	}
	if ScopeEnabled(cfg, ScopeProbe) {
		t.Error("ScopeEnabled(probe) = true, want false")
	}
	if ScopeEnabled(cfg, ScopeSpeed) {
		t.Error("ScopeEnabled(missing scope) = true, want false")
	}
	if ScopeEnabled(cfg, "") {
		t.Error("ScopeEnabled(empty) = true, want false")
	}
}

func TestApplyHTTPHeaders(t *testing.T) {
	// nil 请求不 panic。
	ApplyHTTPHeaders(nil, store.DefaultStealthConfig(), ScopeSub)

	// 作用域关闭时不写入任何头。
	reqDisabled, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	ApplyHTTPHeaders(reqDisabled, store.StealthConfig{
		UAPreset:     "chrome-win",
		AlignHeaders: true,
		Scopes:       map[string]bool{ScopeSub: false},
	}, ScopeSub)
	if len(reqDisabled.Header) != 0 {
		t.Fatalf("expected no headers when scope disabled, got %v", reqDisabled.Header)
	}

	// Chromium 预设 + AlignHeaders=true：写入 UA、Sec-CH-UA*、Accept*、Sec-Fetch-*。
	reqChrome, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	ApplyHTTPHeaders(reqChrome, store.DefaultStealthConfig(), ScopeSub)
	wantHeaders := []string{
		"User-Agent",
		"Sec-CH-UA",
		"Sec-CH-UA-Mobile",
		"Sec-CH-UA-Platform",
		"Accept",
		"Accept-Language",
		"Sec-Fetch-Dest",
		"Sec-Fetch-Mode",
		"Sec-Fetch-Site",
	}
	for _, h := range wantHeaders {
		if reqChrome.Header.Get(h) == "" {
			t.Errorf("chrome-win missing header %q", h)
		}
	}
	if got := reqChrome.Header.Get("Sec-CH-UA-Platform"); got != `"Windows"` {
		t.Errorf("Sec-CH-UA-Platform = %q, want %q", got, `"Windows"`)
	}

	// Firefox 预设：不发送 Sec-CH-UA。
	reqFF, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	ApplyHTTPHeaders(reqFF, store.StealthConfig{
		UAPreset:     "firefox-win",
		AlignHeaders: true,
	}, ScopeProbe)
	if reqFF.Header.Get("Sec-CH-UA") != "" {
		t.Errorf("firefox-win should not set Sec-CH-UA, got %q", reqFF.Header.Get("Sec-CH-UA"))
	}
	if reqFF.Header.Get("Accept-Language") == "" {
		t.Error("firefox-win should still set Accept-Language")
	}

	// AlignHeaders=false：仅写入 User-Agent。
	reqUAOnly, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	ApplyHTTPHeaders(reqUAOnly, store.StealthConfig{
		UAPreset:     "edge-win",
		AlignHeaders: false,
	}, ScopeExitIP)
	if reqUAOnly.Header.Get("User-Agent") == "" {
		t.Error("expected User-Agent to be set")
	}
	if reqUAOnly.Header.Get("Sec-CH-UA") != "" || reqUAOnly.Header.Get("Accept-Language") != "" {
		t.Errorf("AlignHeaders=false should only set User-Agent, got %v", reqUAOnly.Header)
	}
}

func TestTransportHeaders(t *testing.T) {
	// transport 作用域关闭时返回 nil。
	disabled := store.DefaultStealthConfig()
	disabled.Scopes[ScopeTransport] = false
	if got := TransportHeaders(disabled); got != nil {
		t.Fatalf("TransportHeaders(disabled) = %v, want nil", got)
	}

	// 开启时返回 WS 语义伪装头，不含页面导航头与 Host。
	hdrs := TransportHeaders(store.DefaultStealthConfig())
	if hdrs["User-Agent"] == "" {
		t.Fatal("TransportHeaders missing User-Agent")
	}
	if hdrs["Accept-Language"] == "" || hdrs["Sec-CH-UA"] == "" {
		t.Errorf("TransportHeaders missing aligned headers: %v", hdrs)
	}
	if hdrs["Sec-Fetch-Mode"] != "websocket" || hdrs["Sec-Fetch-Dest"] != "empty" || hdrs["Sec-Fetch-Site"] != "same-origin" || hdrs["Accept"] != "*/*" {
		t.Errorf("WS TransportHeaders must use websocket fetch metadata, got %v", hdrs)
	}
	for k := range hdrs {
		if strings.EqualFold(k, "host") {
			t.Fatalf("TransportHeaders must not include Host header, found %q", k)
		}
	}

	// XHTTP 传输层应使用 fetch/cors 语义头。
	xhttpHdrs := TransportHeadersFor(store.DefaultStealthConfig(), "xhttp")
	if xhttpHdrs["Sec-Fetch-Mode"] != "cors" || xhttpHdrs["Sec-Fetch-Dest"] != "empty" || xhttpHdrs["Accept"] != "*/*" {
		t.Errorf("XHTTP TransportHeadersFor got %v", xhttpHdrs)
	}

	// Edge 预设 UA 应在 Safari/537.36 与 Edg/ 之间保留空格。
	edgeUA := LookupPreset("edge-win").UserAgent
	if !strings.Contains(edgeUA, "Safari/537.36 Edg/") {
		t.Errorf("edge-win UA missing space before Edg/: %q", edgeUA)
	}
}

func TestHeaderSnapshot(t *testing.T) {
	cfg := store.DefaultStealthConfig()
	cfg.TLSFragment = true
	cfg.ECHEnabled = true
	cfg.UDPNoise = true

	snap := HeaderSnapshot(cfg, "cdn.example.net")
	for _, want := range []string{
		":authority: cdn.example.net",
		"user-agent: Mozilla/5.0",
		"sec-ch-ua:",
		"uTLS fingerprint: chrome",
		"TLS Fragment: enabled",
		"ECH: enabled",
		"UDP Noise: enabled",
	} {
		if !strings.Contains(snap, want) {
			t.Errorf("HeaderSnapshot missing %q\nfull snapshot:\n%s", want, snap)
		}
	}

	// 空 host 回退到 example.com。
	if !strings.Contains(HeaderSnapshot(store.DefaultStealthConfig(), ""), ":authority: example.com") {
		t.Error("HeaderSnapshot with empty host should fallback to example.com")
	}
}

func TestAuditGatewayRisk(t *testing.T) {
	// 默认推荐配置应通过风控自检。
	if safe, issues := AuditGatewayRisk(store.DefaultStealthConfig()); !safe || len(issues) != 0 {
		t.Fatalf("AuditGatewayRisk(default) = (%v, %v), want (true, nil)", safe, issues)
	}

	// 检测 Go-http-client / curl / python。
	for _, badUA := range []string{
		"Go-http-client/2.0",
		"curl/8.7.1",
		"python-requests/2.32.3",
	} {
		cfg := store.DefaultStealthConfig()
		cfg.UAPreset = "custom"
		cfg.CustomUA = badUA
		safe, issues := AuditGatewayRisk(cfg)
		if safe || len(issues) == 0 {
			t.Errorf("AuditGatewayRisk(%q) = (%v, %v), want unsafe", badUA, safe, issues)
		}
	}

	// 过短 UA + 关闭对齐头 + 无 uTLS。
	risky := store.StealthConfig{
		UAPreset:     "custom",
		CustomUA:     "my-bot",
		AlignHeaders: false,
		SyncUTLS:     false,
		UTLS:         "",
	}
	safe, issues := AuditGatewayRisk(risky)
	if safe {
		t.Fatal("expected risky config to be unsafe")
	}
	if len(issues) < 3 {
		t.Errorf("expected at least 3 risk issues (short UA, AlignHeaders, uTLS), got %d: %v", len(issues), issues)
	}
}
