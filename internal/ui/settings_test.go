package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
)

// 设置页显示它可编辑的每个已存储值。
func TestSettingsPageShowsStoredValues(t *testing.T) {
	r, svc := newRoot(t)
	v := svc.State().Snapshot().Settings
	v.MixedPort = 17890
	v.LogLevel = "info"
	v.LatencyConcurrency = 17
	v.LatencyTimeoutMS = 2750
	svc.SaveSettings(v)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && svc.State().Snapshot().Settings.MixedPort != 17890 {
		time.Sleep(5 * time.Millisecond)
	}

	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	for _, want := range []string{
		"常规与代理", "开发者网络", "观测与测速", "存储与自检", "更新与关于",
		"代理模式", "系统代理", "仅代理", "TUN", "本地端口", "桌面窗口与开机启动", "保存",
	} {
		if !tr.HasText(want) {
			t.Fatalf("%q is not on screen", want)
		}
	}
	if err := tr.Click("设置分类 观测与测速"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, want := range []string{
		"追踪实时连接所属应用 / 进程", "并行数量", "单节点超时（毫秒）", "日志级别",
		"普通协议测 TCP 端口建连耗时，Hysteria2 测经节点请求探测地址的代理延迟 (HTTP TTFB)",
	} {
		if !tr.HasText(want) {
			t.Fatalf("%q is not on telemetry tab", want)
		}
	}
	if tr.HasText("全部节点的 TCP 建连延迟") {
		t.Fatal("auto latency description still claims every node is a TCP connection probe")
	}
	if err := tr.Click("设置分类 存储与自检"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, want := range []string{"数据目录", "选择数据目录", "环境自检"} {
		if !tr.HasText(want) {
			t.Fatalf("%q is not on storage tab", want)
		}
	}
	// 用户将看到的端口是已存储的端口。
	if got := r.settingsF.Port; got != "17890" {
		t.Fatalf("draft port = %q, want 17890", got)
	}
	if got := r.settingsF.LatencyConcurrency; got != "17" {
		t.Fatalf("draft concurrency = %q, want 17", got)
	}
	if got := r.settingsF.LatencyTimeoutMS; got != "2750" {
		t.Fatalf("draft timeout = %q, want 2750", got)
	}
}

// 非法端口会在对应字段上报错，并阻止保存。
func TestSettingsPageBlocksBadPort(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	r.settingsF.Port = "70000"
	tr.Frame()
	if r.settingsF.PortProblem() == "" {
		t.Fatal("an out-of-range port was accepted")
	}
	if !tr.HasText("端口需在 1–65535 之间") {
		t.Fatal("the port error is not shown")
	}

	r.settingsF.Port = "abc"
	if !strings.Contains(r.settingsF.PortProblem(), "数字") {
		t.Fatalf("non-numeric port = %q", r.settingsF.PortProblem())
	}

	r.settingsF.Port = ""
	if r.settingsF.PortProblem() == "" {
		t.Fatal("an empty port was accepted")
	}

	r.settingsF.Port = "2080"
	if r.settingsF.PortProblem() != "" {
		t.Fatalf("a valid port was rejected: %q", r.settingsF.PortProblem())
	}
}

// 延迟测试配置会逐字段校验，非法值不能进入保存流程。
func TestSettingsPageBlocksBadLatencySettings(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	for _, value := range []string{"", "abc", "0", "65"} {
		r.settingsF.LatencyConcurrency = value
		if r.settingsF.LatencyConcurrencyProblem() == "" {
			t.Fatalf("concurrency %q was accepted", value)
		}
	}
	r.settingsF.LatencyConcurrency = "16"
	if problem := r.settingsF.LatencyConcurrencyProblem(); problem != "" {
		t.Fatalf("valid concurrency rejected: %s", problem)
	}

	for _, value := range []string{"", "abc", "0", "60001"} {
		r.settingsF.LatencyTimeoutMS = value
		if r.settingsF.LatencyTimeoutProblem() == "" {
			t.Fatalf("timeout %q was accepted", value)
		}
	}
	r.settingsF.LatencyTimeoutMS = "2500"
	if problem := r.settingsF.LatencyTimeoutProblem(); problem != "" {
		t.Fatalf("valid timeout rejected: %s", problem)
	}
}

// 从页面保存会写入用户输入的端口。
func TestSettingsPageSavesPort(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	r.settingsF.Port = "18999"
	if r.settingsF.PortProblem() != "" {
		t.Fatalf("port rejected: %q", r.settingsF.PortProblem())
	}
	svc.SaveSettings(r.settingsF.View())

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if svc.State().Snapshot().Settings.MixedPort == 18999 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("settings = %+v", svc.State().Snapshot().Settings)
}

// 从页面保存会把延迟测试参数写入持久设置。
func TestSettingsPageSavesLatencySettings(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	r.settingsF.LatencyConcurrency = "12"
	r.settingsF.LatencyTimeoutMS = "1750"
	svc.SaveSettings(r.settingsF.View())

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got := svc.State().Snapshot().Settings
		if got.LatencyConcurrency == 12 && got.LatencyTimeoutMS == 1750 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("settings = %+v", svc.State().Snapshot().Settings)
}

// 草稿不会跟随快照，Reload 是返回已存储值的方式。
//
// 这里过去断言的是相反行为，而正是该断言放过了真实缺陷：
// 每次快照版本变化都重新同步草稿，导致任何状态变化（例如流量计时刷新、托盘刷新）
// 都会静默丢弃用户的点击。
// 用户的编辑优先；采用别处所做的更改必须是显式操作。
func TestSettingsDraftIsNotResetBySnapshotChanges(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	if got := r.settingsF.Mode; got != "system-proxy" {
		t.Fatalf("mode = %q", got)
	}

	// 页面背后的已存储设置发生了变化。
	svc.SetMode("tun")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && svc.State().Snapshot().Settings.Mode != "tun" {
		time.Sleep(5 * time.Millisecond)
	}
	tr.Frame()
	if got := r.settingsF.Mode; got != "system-proxy" {
		t.Fatalf("the draft was reset to %q, want the user's draft to stand", got)
	}

	// Reload 是采用已存储值的显式方式。
	r.settingsF.Reload(svc.State().Snapshot())
	if got := r.settingsF.Mode; got != "tun" {
		t.Fatalf("after Reload the draft is %q, want tun", got)
	}
}

// 自检为每一行渲染文字，而不仅依赖颜色。
func TestSelfCheckRendersWords(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	r.settingsF.Tab = "storage"
	r.settingsF.Checks = svc.SelfCheck()

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	r.settingsF.Tab = "storage"
	tr.Frame()
	if !tr.HasText("运行平台") {
		t.Fatal("the platform check is missing")
	}
	// 至少有一项检查正常或需要注意；文字才是承载含义的部分。
	if !tr.HasText("正常") && !tr.HasText("注意") && !tr.HasText("失败") {
		t.Fatal("no check state word is drawn")
	}
}

func TestSettingsHeaderAndActionsStayFixedWhileBodyScrolls(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tester := ui.NewTester(r.View, 760, 520)
	tester.Frame()

	header, ok := tester.Find("页面标题栏")
	if !ok || header.H < 50 {
		t.Fatalf("settings header = %+v", header)
	}
	saveBefore, ok := tester.Find("保存")
	if !ok {
		t.Fatal("Save is not in the settings page header")
	}
	cancelBefore, ok := tester.Find("取消")
	if !ok {
		t.Fatal("Cancel is not in the settings page header")
	}
	for label, bounds := range map[string]ui.Rect{"保存": saveBefore, "取消": cancelBefore} {
		if bounds.X < header.X || bounds.X+bounds.W > header.X+header.W+1 ||
			bounds.Y < header.Y || bounds.Y+bounds.H > header.Y+header.H+1 {
			t.Fatalf("%s is outside the settings header: %+v header=%+v", label, bounds, header)
		}
	}

	tester.Scroll(480, 360, 0, 600)
	tester.Frame()
	saveAfter, _ := tester.Find("保存")
	cancelAfter, _ := tester.Find("取消")
	if saveAfter != saveBefore || cancelAfter != cancelBefore {
		t.Fatalf("header actions moved with body scroll: save %+v -> %+v, cancel %+v -> %+v",
			saveBefore, saveAfter, cancelBefore, cancelAfter)
	}
}

// 选择目录后服务写入待迁移状态，并请求应用重启。
func TestChoosingDataDirectoryPersistsAndRequestsRestart(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	target := filepath.Join(t.TempDir(), "new-data")
	relaunched := make(chan struct{}, 1)
	r.dataRoot.PickDirectory = func(_ *mygo.Window, _, _, _ string) (string, error) {
		return target, nil
	}
	r.dataRoot.Relaunch = func() {
		relaunched <- struct{}{}
	}

	r.dataRoot.Choose(svc, r.win)
	select {
	case <-relaunched:
	case <-time.After(3 * time.Second):
		t.Fatal("选择数据目录后没有请求重启")
	}
	if !svc.State().Snapshot().DataRootPending {
		t.Fatal("选择数据目录后没有进入待迁移状态")
	}

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	r.settingsF.Tab = "storage"
	tr.Frame()
	if !tr.HasText("数据目录已设置，正在重启并迁移文件…") {
		t.Fatal("设置页没有说明数据目录正在等待迁移")
	}
}

// 固定模式会明确说明为什么不能修改，而不是留下一个无响应的按钮。
func TestDataDirectorySectionExplainsFixedMode(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(sn *app.Snapshot) {
		sn.DataRootEditable = false
		sn.DataRootNotice = "当前数据目录由环境变量 VRAY_DATA 固定，无法在应用内修改"
	})
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	r.settingsF.Tab = "storage"
	tr.Frame()
	if !tr.HasText("VRAY_DATA") {
		t.Fatal("固定模式的原因没有显示")
	}
}

// 点击设置页中的模式按钮后，选择会保留。
//
// 这正是过去缺失的测试：此前所有设置测试都断言草稿字段而不是执行点击，
// 因此“每帧都把草稿重置为已存储值”的缺陷全部通过，而页面按钮毫无作用。
// 该测试通过 Tester 点击，与用户操作一致。
func TestSettingsModeButtonKeepsTheChoice(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()

	if got := r.settingsF.Mode; got != "system-proxy" {
		t.Fatalf("mode starts as %q", got)
	}

	if err := tr.Click("TUN"); err != nil {
		t.Fatalf("click TUN: %v", err)
	}
	if got := r.settingsF.Mode; got != "tun" {
		t.Fatalf("mode after clicking TUN = %q, want tun", got)
	}

	// 状态变化不得撤销该选择：过去正是如此，因为每次版本号增加都会重新同步草稿。
	r.svc.State().Update(func(sn *app.Snapshot) { sn.Traffic.UpBps = 1234 })
	tr.Frame()
	if got := r.settingsF.Mode; got != "tun" {
		t.Fatalf("mode after a state change = %q, want tun still", got)
	}
}

// 点击日志级别按钮也会保留选择。
func TestSettingsLogLevelButtonKeepsTheChoice(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	if err := tr.Click("设置分类 观测与测速"); err != nil {
		t.Fatalf("open telemetry tab: %v", err)
	}
	tr.Frame()
	tr.Scroll(480, 700, 0, 600)
	tr.Frame()
	if got := r.settingsF.LogLevel; got != "warning" {
		t.Fatalf("log level starts as %q", got)
	}

	if err := tr.Click("调试"); err != nil {
		t.Fatalf("click 调试: %v", err)
	}
	if got := r.settingsF.LogLevel; got != "debug" {
		t.Fatalf("log level after click = %q, want debug", got)
	}
}

// 设置页上的复选框点击后会切换状态。
func TestSettingsCheckboxToggles(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	before := r.settingsF.CloseTray
	tr.Scroll(700, 450, 0, 500)
	tr.Frame()

	if err := tr.Click("关闭窗口时留在托盘继续运行"); err != nil {
		t.Fatalf("click the tray checkbox: %v", err)
	}
	if r.settingsF.CloseTray == before {
		t.Fatalf("the tray checkbox did not toggle (still %v)", before)
	}
}

// 保存会写入草稿，且已保存的值在重新加载后仍然存在。
func TestSettingsSaveWritesTheDraft(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID

	tr := ui.NewTester(r.View, 960, 900)
	tr.Frame()
	if err := tr.Click("设置分类 观测与测速"); err != nil {
		t.Fatalf("open telemetry tab: %v", err)
	}
	tr.Frame()
	tr.Scroll(480, 700, 0, 600)
	tr.Frame()
	if err := tr.Click("调试"); err != nil {
		t.Fatalf("click 调试: %v", err)
	}
	if err := tr.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}

	deadline := 0
	for deadline < 600 {
		if svc.State().Snapshot().Settings.LogLevel == "debug" {
			return
		}
		deadline++
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("settings = %+v, want logLevel debug", svc.State().Snapshot().Settings)
}

func TestSettingsReportsRejectedSave(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr := ui.NewTester(r.View, 760, 520)
	tr.Frame()
	r.settingsF.ProbeURL = "https://?missing-host"
	if err := tr.Click("保存"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snap := svc.State().Snapshot()
		if !snap.SettingsSaving && snap.SettingsError != "" {
			tr.Frame()
			if tr.HasText("已保存") || !tr.HasText(snap.SettingsError) {
				t.Fatal("rejected settings save was not reported accurately")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("settings failure was not published")
}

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
	if !r.settingsF.IsDirty(svc.State().Snapshot()) {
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

	r.configPreview.OpenPreview(svc)
	tr.Frame()
	if !r.configPreview.Open || !r.configPreview.Redact {
		t.Fatal("config preview should open redacted by default")
	}
	if strings.Contains(r.configPreview.Content, secretUUID) {
		t.Fatalf("default config preview leaked UUID: %s", r.configPreview.Content)
	}
	if !strings.Contains(r.configPreview.Content, "<REDACTED:UUID>") {
		t.Fatalf("default config preview missing redacted placeholder: %s", r.configPreview.Content)
	}

	// 切换至明文模式
	if err := tr.Click("切换配置脱敏"); err != nil {
		t.Fatalf("toggle redact: %v", err)
	}
	tr.Frame()
	if r.configPreview.Redact || !strings.Contains(r.configPreview.Content, secretUUID) {
		t.Fatalf("plaintext preview did not show UUID: redact=%v content=%s", r.configPreview.Redact, r.configPreview.Content)
	}

	// 切换到 DNS 分段
	if err := tr.Click("预览分段 DNS"); err != nil {
		t.Fatalf("click DNS section: %v", err)
	}
	tr.Frame()
	if r.configPreview.Section != "dns" || !strings.Contains(r.configPreview.Content, `"dns"`) {
		t.Fatalf("unexpected dns section content: %s", r.configPreview.Content)
	}
}
