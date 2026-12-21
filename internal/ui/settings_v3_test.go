package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/store"
)

func TestSettingsV3TabsAndDirtySave(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 1120, 900)
	tr.Frame()

	// 1. 切换至抗审查页签并选择 Firefox 预设
	if err := tr.Click("设置分类 抗审查"); err != nil {
		t.Fatalf("click stealth tab: %v", err)
	}
	tr.Frame()
	if !tr.HasText("浏览器请求头伪装") || !tr.HasText("TLS 指纹、分片、ECH 与 UDP 噪声") {
		t.Fatal("stealth tab cards not visible")
	}
	if err := tr.Click("UA 预设 firefox-win"); err != nil {
		t.Fatalf("click firefox preset: %v", err)
	}
	tr.Frame()
	if !r.settingsF.isDirty(svc.State().Snapshot()) {
		t.Fatal("expected dirty state after changing stealth UA preset")
	}

	// 2. 切换至 DNS 与内核页签并切换 QueryStrategy
	if err := tr.Click("设置分类 DNS 与内核"); err != nil {
		t.Fatalf("click dns tab: %v", err)
	}
	tr.Frame()
	if !tr.HasText("DNS 分流与防泄漏策略") {
		t.Fatal("dns tab card not visible")
	}
	if err := tr.Click("QueryStrategy UseIPv4"); err != nil {
		t.Fatalf("click UseIPv4: %v", err)
	}
	tr.Frame()
	if err := tr.Click("保存"); err != nil {
		t.Fatalf("click save: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got := svc.State().Snapshot().Settings
		if got.Stealth.UAPreset == "firefox-win" && got.DNS.QueryStrategy == "UseIPv4" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("v3 settings were not persisted: %+v", svc.State().Snapshot().Settings)
}

func TestConfigPreviewModalRedactsByDefaultAndSwitches(t *testing.T) {
	r, svc := newRoot(t)
	const secretUUID = "11111111-2222-3333-4444-555555555555"
	if err := svc.AddTestProfile(store.Profile{
		ID: "p1", Name: "tokyo", Protocol: store.ProtoVLESS, Address: "jp.example.com", Port: 443,
	}, secretUUID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 1120, 900)
	tr.Frame()

	r.openConfigPreview()
	tr.Frame()
	if !r.configPreview.open || !r.configPreview.redact {
		t.Fatal("config preview should open redacted by default")
	}
	if strings.Contains(r.configPreview.content, secretUUID) {
		t.Fatalf("default config preview leaked UUID: %s", r.configPreview.content)
	}
	if !strings.Contains(r.configPreview.content, "<REDACTED:UUID>") {
		t.Fatalf("default config preview missing redacted placeholder: %s", r.configPreview.content)
	}

	// 切换至明文模式
	if err := tr.Click("切换配置脱敏"); err != nil {
		t.Fatalf("toggle redact: %v", err)
	}
	tr.Frame()
	if r.configPreview.redact || !strings.Contains(r.configPreview.content, secretUUID) {
		t.Fatalf("plaintext preview did not show UUID: redact=%v content=%s", r.configPreview.redact, r.configPreview.content)
	}

	// 切换到 DNS 分段
	if err := tr.Click("预览分段 DNS"); err != nil {
		t.Fatalf("click DNS section: %v", err)
	}
	tr.Frame()
	if r.configPreview.section != "dns" || !strings.Contains(r.configPreview.content, `"dns"`) {
		t.Fatalf("unexpected dns section content: %s", r.configPreview.content)
	}
}
