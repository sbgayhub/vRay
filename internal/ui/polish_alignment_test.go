package ui

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
)

// 首页仪表盘在桌面窗口下应自适应撑满至底部状态栏上方，不留大片空白。
func TestHomeDashboardFillsDesktopViewportWithoutBottomBlankGap(t *testing.T) {
	for _, size := range [][2]int{{1140, 760}, {1120, 760}} {
		r, _ := homeDashboardFixture(t)
		tr := ui.NewTester(r.View, size[0], size[1])
		tr.Frame()
		tr.Advance(time.Second)

		overview, ok1 := tr.Find("首页运行概览")
		traffic, ok2 := tr.Find("首页累计流量")
		bar, ok3 := tr.Find("底部状态栏")
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("missing home bottom cards or status bar at %v", size)
		}
		gapOverview := bar.Y - (overview.Y + overview.H)
		gapTraffic := bar.Y - (traffic.Y + traffic.H)
		if gapOverview < 10 || gapOverview > 20 || math.Abs(float64(gapOverview-gapTraffic)) > 1 {
			t.Fatalf("unexpected blank gap above status bar at %v: overviewGap=%.2f trafficGap=%.2f (overview=%+v bar=%+v)",
				size, gapOverview, gapTraffic, overview, bar)
		}
	}
}

// 节点列表不再显示冗余的“所属订阅”列，而点击节点打开的抽屉包含所属订阅及可复制的分享链接。
func TestNodesTableOmitsSubscriptionColumnAndDrawerCopiesShareLink(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 1140, 760)
	tr.Frame()

	if tr.HasText("所属订阅") {
		t.Fatal("nodes table header still renders the redundant '所属订阅' column")
	}
	if err := tr.Click("tokyo"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, want := range []string{"所属订阅", "服务器入口", "安全传输", "累计消耗", "分享链接"} {
		if !tr.HasText(want) {
			t.Fatalf("opened node drawer is missing %q", want)
		}
	}
	if err := tr.Click("复制节点分享链接"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !strings.HasPrefix(tr.Clipboard(), "vless://") {
		tr.Advance(20 * time.Millisecond)
		time.Sleep(2 * time.Millisecond)
	}
	if got := tr.Clipboard(); !strings.HasPrefix(got, "vless://") {
		t.Fatalf("share link clipboard = %q, want vless://...", got)
	}
}

// 规则页路由模拟测试栏中的输入框与示例按钮必须在垂直位置和高度上像素级对齐。
func TestRulesRouteSimulatorControlsAlignInHeightAndBaseline(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageRules, pageRoutes[PageRules].ID
	tr := ui.NewTester(r.View, 1140, 760)
	tr.Frame()

	inputBox, ok := tr.Find("路由模拟目标")
	if !ok {
		t.Fatal("missing route simulator input box")
	}
	for _, sample := range []string{"EasyTier IP", "claude.ai", "bilibili.com"} {
		btn, found := tr.Find(sample)
		if !found {
			t.Fatalf("missing sample button %q", sample)
		}
		if math.Abs(float64(btn.Y-inputBox.Y)) > 1 || math.Abs(float64(btn.H-inputBox.H)) > 1 {
			t.Fatalf("route simulator %q misaligned with input: btn=%+v input=%+v", sample, btn, inputBox)
		}
	}
}

// 自定义策略组详情页展示与原型一致的两步内联出口国家与选路方式控制栏及生效出口横幅。
func TestPolicyDetailShowsInlineCountryAndStrategyControls(t *testing.T) {
	r, svc := newRoot(t)
	<-svc.SavePolicyGroup(app.PolicyGroupEdit{
		Name: "日本固定出口组", Type: "fixed", ExitCountry: "JP",
	})
	svc.State().Update(func(sn *app.Snapshot) {
		sn.NodeDetails = map[string]app.IPDetails{
			"p1": {IP: "103.152.220.41", Country: "日本", City: "东京"},
		}
	})
	r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
	tr := ui.NewTester(r.View, 1140, 760)
	tr.Frame()

	for _, want := range []string{"1. 锁定出口国家：", "当前生效出口：", "103.152.220.41", "已固定此节点"} {
		if !tr.HasText(want) {
			t.Fatalf("policy detail missing prototype element %q", want)
		}
	}
	_ = store.PolicyGroup{}
}

// 验证节点列表「最近 10 次」延迟迷你图、「正在用」场景标识，以及规则页「场景出口分流」与控件通透度弹窗。
func TestNodesMiniChartInUseAndSceneExitRoutingUI(t *testing.T) {
	r, svc := homeDashboardFixture(t)
	svc.Prober().OverwriteHistoryForTest(map[string][]int64{
		"p1": {44, 48, 45, 47, 51, 46, 45, 49, 44, 46},
	})
	svc.Prober().SeedHistory(map[string][]int64{
		"p1": {58, 62, 59, 64, 71, 60, 285, -1, 66, 61},
	})
	<-svc.CreateAndBindScenePolicy("ai", "美国固定出口", "fixed", "")
	<-svc.SetSceneOutbound("streaming", "node:p1")
	<-svc.CreateAndBindScenePolicy("dev", "开发手动选择", "select", "")
	<-svc.CreateAndBindScenePolicy("default", "全局最低延迟", "url-test", "")
	<-svc.SaveAppearanceWithOpacity("dark", "acrylic", "#2563eb", 80)

	// 1. 节点页包含「最近 10 次」和「正在用」列以及关联场景徽章
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 1140, 760)
	tr.Frame()
	for _, want := range []string{"最近 10 次", "正在用", "AI 服务"} {
		if !tr.HasText(want) {
			t.Fatalf("nodes page missing %q", want)
		}
	}
	if _, ok := tr.Find("最近10次延迟图"); !ok {
		t.Fatal("nodes page did not render 10-sample latency mini-chart")
	}

	// 2. 规则页包含「场景出口分流」面板，且路由模拟器识别场景分流去向
	r.cur, r.route = PageRules, pageRoutes[PageRules].ID
	r.rules.SimTarget = "api.claude.ai"
	tr.Frame()
	for _, want := range []string{"场景出口分流", "AI 服务", "流媒体", "开发服务", "通讯社交", "其他流量", "美国固定出口", "全局最低延迟"} {
		if !tr.HasText(want) {
			t.Fatalf("rules page scene routing panel missing %q", want)
		}
	}
	if err := tr.Click("场景出口 AI 服务"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("为「AI 服务」选择出口") || !tr.HasText("或直接固定到单个节点") {
		t.Fatal("scene exit picker popover did not open with policy & single-node sections")
	}
	r.rules.ScenePickerOpen = false

	// 3. 个性化外观弹窗仅展示「控件通透度」，不再包含整窗通透度控件
	if err := tr.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, want := range []string{"控件通透度", "80%"} {
		if !tr.HasText(want) {
			t.Fatalf("appearance popover missing %q", want)
		}
	}
	if tr.HasText("窗口通透度") {
		t.Fatal("appearance popover still renders removed '窗口通透度' control")
	}

	if dir := os.Getenv("VRAY_FEATURE_PREVIEW"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		save := func(name string, tester *ui.Tester) {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tester.Image()); err != nil {
				t.Fatal(err)
			}
		}
		svc.State().Update(func(sn *app.Snapshot) {
			sn.Profiles = []app.ProfileView{
				{ID: "p1", Name: "【亚洲】日本01 | VLESS Reality", Protocol: "vless", ProtocolDetail: "VLESS · REALITY", SecuritySummary: "REALITY · Vision · TLS 1.3", IP: "103.152.220.41", Address: "jp-tyo-01.example.net", Port: 443, SourceID: "sub1", SourceName: "主力订阅"},
				{ID: "p2", Name: "【北美洲】美国01原生 | 住宅静态", Protocol: "trojan", ProtocolDetail: "TROJAN · TLS", SecuritySummary: "TLS · SNI", Address: "us.example.com", Port: 443, SourceID: "sub1", SourceName: "主力订阅"},
				{ID: "p3", Name: "【亚洲】新加坡01 | 开发低延迟", Protocol: "vless", Address: "sg.example.com", Port: 443, SourceID: "sub1", SourceName: "主力订阅"},
				{ID: "p4", Name: "【亚洲】香港02 | 高峰波动", Protocol: "shadowsocks", Address: "hk.example.com", Port: 8388, SourceID: "sub1", SourceName: "主力订阅"},
			}
			sn.NodeDetails = map[string]app.IPDetails{
				"p1": {IP: "103.152.220.41", Country: "JP", City: "东京", ASN: "AS2497", Provider: "IIJ Internet Initiative", Type: "ISP 原生", Score: "低风险 (12/100)", CheckedAt: time.Date(2026, 12, 18, 16, 42, 0, 0, time.Local)},
				"p2": {IP: "142.171.92.18", Country: "US", City: "洛杉矶"},
				"p3": {IP: "138.2.77.105", Country: "SG", City: "新加坡"},
				"p4": {IP: "45.207.44.19", Country: "HK", City: "香港"},
			}
			sn.NodeSpeeds = map[string]app.DownloadTest{
				"p1": {DownloadSpeed: store.DownloadSpeed{BytesPerSecond: 34 * 1024 * 1024, Bytes: 50 * 1024 * 1024, CheckedAt: time.Now()}},
			}
			sn.Usage = map[string]store.Transfer{
				"p1": {Upload: 382 * 1024 * 1024, Download: 4920 * 1024 * 1024},
			}
			sn.Groups = []store.PolicyGroup{
				{ID: "g-us", SourceID: "custom:1", Name: "美国固定 IP", Type: "fixed", ExitCountry: "US", Members: []string{"p2"}, Selected: "p2"},
				{ID: "g-dev", SourceID: "custom:2", Name: "开发手动选择", Type: "select", Members: []string{"p3", "p1"}, Selected: "p3"},
				{ID: "g-auto", SourceID: "custom:3", Name: "全局最低延迟", Type: "url-test", Members: []string{"p1", "p3", "p4"}},
			}
			sn.Settings.ActiveGroup = "g-auto"
			sn.Settings.SceneRoutes = map[string]string{
				"ai":        "policy:g-us",
				"streaming": "node:p1",
				"dev":       "policy:g-dev",
			}
		})
		svc.Prober().SeedHistory(map[string][]int64{
			"p1": {44, 48, 45, 47, 51, 46, 45, 49, 44, 46},
			"p2": {168, 174, 171, 180, 169, 175, 172, 167, 173, 170},
			"p3": {56, 58, 55, 61, 59, 57, 60, 58, 56, 58},
			"p4": {260, 340, -1, 410, 295, -1, 380, 272, 315, -1},
		})
		r.lookOpen = false
		r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
		tr.Frame()
		save("nodes-minichart", tr)

		r.nodes.Selected = "p1"
		r.nodes.DrawerOpen = true
		tr.Frame()
		save("nodes-detail-drawer-dark", tr)

		<-svc.SaveAppearanceWithOpacity("light", "none", "#2563eb", 72)
		tr.Frame()
		save("nodes-detail-drawer-light", tr)

		r.cur, r.route = PageRules, pageRoutes[PageRules].ID
		r.rules.SimTarget = "api.openai.com"
		tr.Frame()
		save("rules-scenes", tr)

		r.lookOpen = true
		r.lookTheme, r.lookMaterial, r.lookAccent = "dark", "acrylic", "#2563eb"
		r.lookOpacity, r.lookOpacityF = 78, 78
		host := &nativePopup{kind: "外观设置", material: "acrylic", height: 416, maxHeight: 650}
		trPopup := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, 304, 416)
		fitPopupTester(trPopup, host, 304)
		save("appearance-control-slider", trPopup)
	}
}

// 验证开发者网络已合并本机回环与泛解析，且所有两列网格卡片（含企业 VPN 与环境自检奇数尾卡）宽度像素级一致。
func TestDevNetMergedLoopbackAndExactEqualCardWidths(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	r.settingsF.Tab = "devnet"
	tr := ui.NewTester(r.View, 1140, 1080)
	tr.Frame()

	if tr.HasText("本地回环公共泛域名") {
		t.Fatal("separate '本地回环公共泛域名' card should be merged into '本机回环与泛解析'")
	}
	titles := []string{
		"本机回环与泛解析",
		"局域网与内网域名",
		"本地开发专用后缀",
		"容器与集群环境",
		"Tailscale / Headscale",
		"EasyTier / Astral 异地组网",
		"ZeroTier 异地组网",
		"企业 VPN 与其他专网",
	}
	var firstW float32
	for i, title := range titles {
		box, ok := tr.Find("放行场景卡片 " + title)
		if !ok {
			t.Fatalf("missing devnet scenario card %q", title)
		}
		if i == 0 {
			firstW = box.W
		} else if math.Abs(float64(box.W-firstW)) > 0.5 {
			t.Fatalf("card %q width = %.2f, want %.2f (must match all sibling cards)", title, box.W, firstW)
		}
	}

	// 验证奇数项（7 项）的「环境自检」两列网格尾卡宽度也与首卡完全一致
	r.settingsF.Tab = "storage"
	r.settingsF.Checks = svc.SelfCheck()
	tr.Frame()
	var checkW float32
	for i, chk := range r.settingsF.Checks {
		box, ok := tr.Find("自检项卡片 " + chk.Name)
		if !ok {
			t.Fatalf("missing self-check card %q", chk.Name)
		}
		if i == 0 {
			checkW = box.W
		} else if math.Abs(float64(box.W-checkW)) > 0.5 {
			t.Fatalf("odd-count self-check card %q width = %.2f, want %.2f", chk.Name, box.W, checkW)
		}
	}

	if dir := os.Getenv("VRAY_DEVNET_PREVIEW"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		save := func(name string, tester *ui.Tester) {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tester.Image()); err != nil {
				t.Fatal(err)
			}
		}
		<-svc.SaveAppearanceWithOpacity("dark", "none", "#2563eb", 72)
		r.settingsF.Tab = "devnet"
		tr.SetSize(1140, 880)
		tr.Frame()
		save("settings-devnet", tr)

		r.settingsF.Tab = "telemetry"
		tr.SetSize(1140, 760)
		tr.Frame()
		save("settings-telemetry", tr)

		svc.State().Update(func(sn *app.Snapshot) {
			sn.Profiles = []app.ProfileView{
				{ID: "hk1", Name: "【亚洲】香港 01 | IEPL", Protocol: "vless", Address: "hk.example.com", Port: 443},
				{ID: "jp1", Name: "【亚洲】日本 01 | VLESS", Protocol: "vless", Address: "jp.example.com", Port: 443},
				{ID: "us1", Name: "【北美洲】美国 01 | 原生", Protocol: "trojan", Address: "us.example.com", Port: 443},
			}
			sn.NodeDetails = map[string]app.IPDetails{
				"hk1": {IP: "45.207.44.19", Country: "HK", City: "香港"},
				"jp1": {IP: "103.152.220.41", Country: "JP", City: "东京"},
				"us1": {IP: "142.171.92.18", Country: "US", City: "洛杉矶"},
			}
			sn.Groups = []store.PolicyGroup{
				{ID: "custom:g1", SourceID: "custom:g1", Name: "流媒体日本专线", Type: "url-test", ExitCountry: "JP"},
			}
		})
		r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
		tr.SetSize(1140, 760)
		tr.Frame()
		save("policies-dynamic-countries", tr)
	}
}

// 验证策略组出口国家仅展示当前已有节点所属的国家/地区（如仅有香港、日本、美国时，不显示台湾、德国等无关国家）。
func TestPolicyExitCountryOnlyShowsCountriesPresentInNodes(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(sn *app.Snapshot) {
		sn.Profiles = []app.ProfileView{
			{ID: "hk1", Name: "香港 01", Protocol: "vless", Address: "hk.example.com", Port: 443},
			{ID: "jp1", Name: "日本 01", Protocol: "vless", Address: "jp.example.com", Port: 443},
			{ID: "us1", Name: "美国 01", Protocol: "trojan", Address: "us.example.com", Port: 443},
		}
		sn.NodeDetails = map[string]app.IPDetails{
			"hk1": {IP: "45.207.44.19", Country: "HK"},
			"jp1": {IP: "103.152.220.41", Country: "JP"},
			// us1 模拟尚未查询出口 IP、仅凭名称识别为美国的节点
		}
		sn.Groups = []store.PolicyGroup{
			{ID: "custom:g1", SourceID: "custom:g1", Name: "智能选路组", Type: "url-test", Members: []string{"hk1", "jp1", "us1"}},
		}
	})
	r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
	tr := ui.NewTester(r.View, 1140, 760)
	tr.Frame()

	for _, present := range []string{"HK", "JP", "US"} {
		if _, ok := tr.Find("策略切换出口国家 " + present); !ok {
			t.Fatalf("policy detail missing present country pill %s", present)
		}
	}
	for _, absent := range []string{"TW", "DE", "SG", "KR", "GB"} {
		if _, ok := tr.Find("策略切换出口国家 " + absent); ok {
			t.Fatalf("policy detail rendered absent country pill %s when no nodes belong to it", absent)
		}
	}

	// 打开策略组编辑弹窗，同样只展示已有国家 HK / JP / US
	if err := tr.Click("新建策略组"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, present := range []string{"HK", "JP", "US"} {
		if _, ok := tr.Find("锁定出口国家 " + present); !ok {
			t.Fatalf("policy editor missing present country pill %s", present)
		}
	}
	for _, absent := range []string{"TW", "DE", "SG", "KR", "GB"} {
		if _, ok := tr.Find("锁定出口国家 " + absent); ok {
			t.Fatalf("policy editor rendered absent country pill %s", absent)
		}
	}
}

// 验证设置页定时自动延迟测速默认开启（5 分钟）及分钟单位输入校验。
func TestSettingsAutoLatencyIntervalDefault5MinAndValidation(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	r.settingsF.Tab = "telemetry"
	tr := ui.NewTester(r.View, 1140, 900)
	tr.Frame()

	if !r.settingsF.AutoLatency || r.settingsF.LatencyIntervalMin != "5" {
		t.Fatalf("initial autoLatency draft = (%v, %q), want (true, \"5\")",
			r.settingsF.AutoLatency, r.settingsF.LatencyIntervalMin)
	}
	for _, bad := range []string{"", "abc", "0", "1441"} {
		r.settingsF.LatencyIntervalMin = bad
		if r.settingsF.LatencyIntervalProblem() == "" {
			t.Fatalf("invalid interval %q was accepted", bad)
		}
	}
	if err := tr.Click("测速间隔预设 10 分钟"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if r.settingsF.LatencyIntervalMin != "10" || r.settingsF.LatencyIntervalProblem() != "" {
		t.Fatalf("preset click resulted in %q (%s)", r.settingsF.LatencyIntervalMin, r.settingsF.LatencyIntervalProblem())
	}
	<-svc.SaveSettings(r.settingsF.View())
	got := svc.State().Snapshot().Settings
	if !got.AutoLatencyTest || got.LatencyIntervalMinutes != 10 {
		t.Fatalf("saved auto latency settings = (%v, %d), want (true, 10)",
			got.AutoLatencyTest, got.LatencyIntervalMinutes)
	}
}

// 全站控件与按钮几何对齐巡检：校验全部 8 个主页面、设置子标签页及规则行的同行控件等高与垂直中线对齐。
func TestAllPagesControlAlignmentAndVisualSweep(t *testing.T) {
	r, svc := homeDashboardFixture(t)
	svc.Prober().OverwriteHistoryForTest(map[string][]int64{
		"p1": {44, 48, 45, 47, 51, 46, 45, 49, 44, 46},
	})
	<-svc.CreateAndBindScenePolicy("ai", "美国固定 IP", "fixed", "")
	<-svc.SetSceneOutbound("streaming", "node:p1")
	<-svc.CreateAndBindScenePolicy("default", "全局最低延迟", "url-test", "")
	svc.State().Update(func(sn *app.Snapshot) {
		// 巡检只依赖页面快照，不让异步保存、重载或重连改变测量时的规则和订阅。
		sn.Rules = []app.RuleView{
			{ID: "r1", Name: "跳板机直连", Enabled: true, Domains: []string{"domain:corp.example.com"}, IPs: []string{"10.20.0.0/16"}, Outbound: "direct"},
			{ID: "r2", Name: "广告域名拦截", Enabled: true, Domains: []string{"geosite:category-ads-all"}, Outbound: "block"},
		}
		sn.Sources = []app.SourceView{
			{
				ID: "sub1", Name: "主力高速订阅", Host: "sub.alpha.example", Enabled: true, NodeCount: 24,
				Upload: 14 * 1024 * 1024 * 1024, Download: 86 * 1024 * 1024 * 1024, Total: 200 * 1024 * 1024 * 1024,
				IntervalMinutes: 180, ExpireAt: time.Now().Add(45 * 24 * time.Hour), LastFetchedAt: time.Now().Add(-20 * time.Minute),
			},
			{
				ID: "sub2", Name: "备用流媒体订阅", Host: "media.beta.example", Enabled: true, NodeCount: 12,
				Upload: 5 * 1024 * 1024 * 1024, Download: 79 * 1024 * 1024 * 1024, Total: 100 * 1024 * 1024 * 1024,
				IntervalMinutes: 360, ExpireAt: time.Now().Add(5 * 24 * time.Hour), LastFetchedAt: time.Now().Add(-2 * time.Hour),
			},
		}
		sn.Settings.TrackProcesses = true
	})

	tr := ui.NewTester(r.View, 1140, 760)
	saveAudit := func(name string) {
		dir := os.Getenv("VRAY_AUDIT_PREVIEW")
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tr.Image()); err != nil {
			t.Fatal(err)
		}
	}
	type controlBox struct {
		label string
		ui.Rect
	}
	// 一处几何异常不能遮住后续页面的失败；只对有效矩形继续做同行比较。
	controlBoxes := func(page string, wantH float32, labels ...string) []controlBox {
		t.Helper()
		boxes := make([]controlBox, 0, len(labels))
		for _, label := range labels {
			rect, ok := tr.Find(label)
			if !ok || rect.W <= 0 || rect.H <= 0 {
				t.Errorf("[%s] control %q not found or not visible (rect=%+v)", page, label, rect)
				continue
			}
			if wantH > 0 && math.Abs(float64(rect.H-wantH)) > 1.2 {
				t.Errorf("[%s] %q height = %.2f, want %.2f (rect=%+v)", page, label, rect.H, wantH, rect)
				continue
			}
			boxes = append(boxes, controlBox{label, rect})
		}
		return boxes
	}
	assertSameRowAndHeight := func(page string, wantH float32, labels ...string) []controlBox {
		t.Helper()
		boxes := controlBoxes(page, wantH, labels...)
		if len(boxes) < 2 {
			return boxes
		}
		base := boxes[0]
		for _, box := range boxes[1:] {
			if math.Abs(float64(box.Y-base.Y)) > 1.2 || math.Abs(float64(box.H-base.H)) > 1.2 {
				t.Errorf("[%s] %q (%+v) misaligned with %q (%+v)", page, box.label, box.Rect, base.label, base.Rect)
			}
		}
		return boxes
	}
	assertSameMidline := func(page string, boxes ...controlBox) {
		t.Helper()
		if len(boxes) < 2 {
			return
		}
		base := boxes[0]
		baseMid := base.Y + base.H/2
		for _, box := range boxes[1:] {
			mid := box.Y + box.H/2
			if math.Abs(float64(mid-baseMid)) > 1.5 {
				t.Errorf("[%s] %q centerY=%.2f (rect=%+v) misaligned with %q centerY=%.2f",
					page, box.label, mid, box.Rect, base.label, baseMid)
			}
		}
	}
	assertWrapRows := func(page string, boxes ...controlBox) int {
		t.Helper()
		if len(boxes) == 0 {
			return 0
		}
		const tolerance = 1.2
		rows := 1
		row, prev := boxes[0], boxes[0]
		rowBottom := row.Y + row.H
		for _, box := range boxes[1:] {
			mid := box.Y + box.H/2
			rowMid := row.Y + row.H/2
			if math.Abs(float64(mid-rowMid)) <= tolerance {
				if box.X < prev.X+prev.W-tolerance {
					t.Errorf("[%s] %q (%+v) overlaps or precedes %q (%+v) on the same row", page, box.label, box.Rect, prev.label, prev.Rect)
					return 0
				}
				rowBottom = max(rowBottom, box.Y+box.H)
			} else {
				if box.Y < rowBottom-tolerance {
					t.Errorf("[%s] %q (%+v) is misaligned with row starting at %q (%+v) and does not wrap below it (bottom %.2f)",
						page, box.label, box.Rect, row.label, row.Rect, rowBottom)
					return 0
				}
				row, rowBottom = box, box.Y+box.H
				rows++
			}
			prev = box
		}
		return rows
	}
	assertWrapRowAndHeight := func(page string, wantH float32, labels ...string) int {
		t.Helper()
		boxes := controlBoxes(page, wantH, labels...)
		rows := assertWrapRows(page, boxes...)
		if len(boxes) != len(labels) {
			return 0
		}
		return rows
	}
	// 内层分段控件作为一个外层 Wrap 子项；用各按钮的外接矩形取它的中线。
	groupBox := func(label string, boxes []controlBox) controlBox {
		first := boxes[0]
		left, top, right, bottom := first.X, first.Y, first.X+first.W, first.Y+first.H
		for _, box := range boxes[1:] {
			left, top = min(left, box.X), min(top, box.Y)
			right, bottom = max(right, box.X+box.W), max(bottom, box.Y+box.H)
		}
		return controlBox{label, ui.Rect{X: left, Y: top, W: right - left, H: bottom - top}}
	}

	// 1. 首页：出站方式 / 代理方式同行胶囊等高对齐
	r.cur, r.route = PageHome, pageRoutes[PageHome].ID
	tr.Frame()
	tr.Advance(time.Second)
	assertSameRowAndHeight("Home/controls", 28, "全局", "直连", "仅代理", "TUN", "代理设置")
	saveAudit("01-home")

	// 2. 节点页：顶栏搜索框 + 4 个按钮全部 32 DIP 对齐，筛选栏全部 28 DIP 对齐
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr.Frame()
	assertSameRowAndHeight("Nodes/header", 32, "搜索节点", "延迟测速", "下载测速", "补齐出口", "+ 导入")
	nodeFilters := controlBoxes("Nodes/filters+sort", 28, "筛选来源 全部", "筛选来源 收藏", "筛选来源 主力高速订阅", "筛选来源 备用流媒体订阅")
	nodeSort := assertSameRowAndHeight("Nodes/sort", 22, "节点排序 默认顺序", "节点排序 按延迟 ↑", "节点排序 按速度 ↓")
	if len(nodeSort) > 0 {
		nodeFilters = append(nodeFilters, groupBox("节点排序", nodeSort))
	}
	assertWrapRows("Nodes/filters+sort", nodeFilters...)
	saveAudit("02-nodes")

	// 3. 策略页：顶栏固定一行，成员工具栏的筛选、搜索、排序、检测分别参与 Wrap。
	r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
	r.policies.SelectedGroup = ""
	tr.Frame()
	assertSameRowAndHeight("Policies/header", 32, "使用单节点", "新建策略组")
	memberLabels := []string{"筛选成员 ", "筛选成员 nodes", "筛选成员 groups", "搜索策略组成员", "按延迟排序", "检测组内节点"}
	assertWrapRowAndHeight("Policies/memberToolbar", 28, memberLabels...)
	saveAudit("03-policies")
	// 宽窄验证用独立的 Tester，巡检窗口保持原尺寸和布局状态。
	sweepTester := tr
	for _, tc := range []struct {
		width    int
		wantWrap bool
	}{{760, true}, {1440, false}} {
		tr = ui.NewTester(r.View, tc.width, 760)
		page := fmt.Sprintf("Policies/memberToolbar/%d", tc.width)
		rows := assertWrapRowAndHeight(page, 28, memberLabels...)
		if rows > 0 && (rows > 1) != tc.wantWrap {
			t.Errorf("[%s] got %d rows, want wrap=%t", page, rows, tc.wantWrap)
		}
	}
	tr = sweepTester

	// 4. 订阅页：顶栏按钮 32 DIP 对齐，卡片底部 4 个操作按钮 28 DIP 对齐
	r.cur, r.route = PageSources, pageRoutes[PageSources].ID
	tr.Frame()
	assertSameRowAndHeight("Sources/header", 32, "全部更新", "添加订阅")
	assertSameRowAndHeight("Sources/cardFooter", 28,
		"查看订阅节点 主力高速订阅", "更新订阅 主力高速订阅", "编辑订阅 主力高速订阅", "删除订阅 主力高速订阅")
	saveAudit("04-sources")

	scrollToBottom := func() {
		tr.Scroll(600, 420, 0, 2000)
		tr.Frame()
	}
	// 5. 规则页：保留顶部预览，再滚到场景及 Geo 面板下方，测量完整可见的筛选栏及两条规则。
	// Tester.Find 返回经过裁剪的矩形，不能用视口底部露出的一截校验控件高度。
	r.cur, r.route = PageRules, pageRoutes[PageRules].ID
	tr.Frame()
	saveAudit("05-rules")
	scrollToBottom()
	assertWrapRowAndHeight("Rules/filterBar", 30, "筛选规则 全部", "筛选规则 代理", "筛选规则 直连", "筛选规则 拦截", "搜索规则")
	ruleToggle := controlBoxes("Rules/rowActions", 20, "启用规则 跳板机直连")
	ruleActions := controlBoxes("Rules/rowActions", 28, "↑", "↓", "编辑", "删除")
	assertSameMidline("Rules/rowActions", append(ruleToggle, ruleActions...)...)

	// 6. 连接页：顶栏搜索框 + 协议筛选 + 暂停刷新全部 32 DIP 对齐
	r.cur, r.route = PageConnections, pageRoutes[PageConnections].ID
	tr.Frame()
	assertSameRowAndHeight("Connections/header", 32, "搜索连接", "全部", "TCP", "UDP", "暂停刷新")
	saveAudit("06-connections")

	// 7. 日志页：顶栏 3 个操作按钮 32 DIP 对齐，级别筛选与搜索框 32 DIP 对齐
	r.cur, r.route = PageLogs, pageRoutes[PageLogs].ID
	tr.Frame()
	assertSameRowAndHeight("Logs/header", 32, "复制日志", "清空", "导出诊断包")
	assertWrapRowAndHeight("Logs/toolbar", 32, "调试", "信息", "警告", "错误", "搜索日志")
	saveAudit("07-logs")

	// 8. 设置页（全部 5 个分页）：顶栏保存/还原 32 DIP 对齐，输入框与同行操作按钮 32 DIP 对齐
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	r.settingsF.Tab = "general"
	tr.Frame()
	assertSameRowAndHeight("Settings/header", 32, "保存", "取消")
	settingsTabs := controlBoxes("Settings/tabs", 26, "设置分类 常规与代理", "设置分类 抗审查", "设置分类 DNS 与内核",
		"设置分类 开发者网络", "设置分类 观测与测速", "设置分类 存储与自检", "设置分类 更新与关于")
	assertWrapRows("Settings/tabs", settingsTabs...)
	settingsSearch := controlBoxes("Settings/tabs+search", 32, "搜索设置")
	if len(settingsTabs) > 0 && len(settingsSearch) > 0 {
		assertWrapRows("Settings/tabs+search", groupBox("设置分类", settingsTabs), settingsSearch[0])
	}
	saveAudit("08-settings-general")

	r.settingsF.Tab = "devnet"
	tr.Frame()
	saveAudit("09a-settings-devnet-top")
	scrollToBottom()
	assertSameRowAndHeight("Settings/devnetExtra", 32, "补充放行项", "添加放行项")
	shellPicker := assertSameRowAndHeight("Settings/devnetShell", 22, "切换终端类型 PowerShell", "切换终端类型 Bash / Zsh", "切换终端类型 CMD")
	copyCommand := controlBoxes("Settings/devnetShell", 28, "复制命令")
	if len(shellPicker) > 0 && len(copyCommand) > 0 {
		assertWrapRows("Settings/devnetShell", groupBox("切换终端类型", shellPicker), copyCommand[0])
	}
	saveAudit("09b-settings-devnet-bottom")

	r.settingsF.Tab = "telemetry"
	tr.Frame()
	assertWrapRowAndHeight("Settings/lookupKey", 32, "IP 查询密钥", "保存查询密钥")
	saveAudit("10-settings-telemetry")

	r.settingsF.Tab = "storage"
	tr.Frame()
	saveAudit("11-settings-storage")

	r.settingsF.Tab = "about"
	tr.Frame()
	saveAudit("12-settings-about")
	scrollToBottom()
	assertWrapRowAndHeight("Settings/aboutActions", 30, "导出诊断包", "免责声明与使用协议", "GitHub")

	// 9. 策略组编辑弹窗
	r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
	r.policies.OpenNewGroup(svc.State().Snapshot())
	tr.Frame()
	tr.Advance(350 * time.Millisecond)
	assertSameRowAndHeight("PolicyEditor/memberSearch", 30, "搜索可选成员", "成员类型 ", "成员类型 nodes", "成员类型 groups")
	assertSameRowAndHeight("PolicyEditor/footer", 32, "取消", "保存策略组")
	saveAudit("13-policy-editor")
}
