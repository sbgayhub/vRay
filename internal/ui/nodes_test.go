package ui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/nodes"
)

// 节点页默认全宽列出节点，右侧详情抽屉默认收起，点击节点后滑出显示服务器地址等详情。
func TestNodesListsProfiles(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()

	if !tr.HasText("tokyo") {
		t.Fatal("the node name is not listed")
	}
	if !tr.HasText("共 1 个节点") {
		t.Fatal("the count is missing")
	}
	if _, open := tr.Find("节点详情抽屉"); open {
		t.Fatal("node detail drawer should be hidden by default before clicking a node")
	}
	if err := tr.Click("tokyo"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !tr.HasText("jp.example.com") {
		t.Fatal("the node address is not shown in the opened detail drawer")
	}
}

func TestNodeListSeparatesExitFromServerAndShowsUnqueriedState(t *testing.T) {
	r, svc := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	svc.State().SetProfiles([]app.ProfileView{{ID: "p1", Name: "Relay node", Protocol: "vless", Address: "entry.example.com", IP: "203.0.113.1", Port: 443}})
	tr := ui.NewTester(r.View, 1280, 1000)
	tr.Frame()
	if tr.HasText("203.0.113.1") || !tr.HasText("未查询") {
		t.Fatal("server entry IP must not appear in the node list before opening the drawer")
	}
	if err := tr.Click("Relay node"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	list, _ := tr.Find("节点列表")
	drawer, ok := tr.Find("节点详情抽屉")
	entry, found := tr.Find("203.0.113.1")
	if !ok || !found || entry.X < drawer.X {
		t.Fatal("server IP should only appear in the inspector, not as a list exit")
	}
	if !tr.HasText("未查询") || !tr.HasText("服务器 IP") || !tr.HasText("出口 IP 信息") {
		t.Fatal("entry/exit labels or unqueried state are missing")
	}
	svc.State().Update(func(sn *app.Snapshot) {
		sn.NodeDetails = map[string]app.IPDetails{"p1": {IP: "198.51.100.20"}}
	})
	tr.Frame()
	exit, found := tr.Find("198.51.100.20")
	if !found || exit.X >= drawer.X || exit.X < list.X {
		t.Fatal("measured exit is not shown in the node list")
	}
	svc.State().Update(func(sn *app.Snapshot) { sn.NodeDetails["p1"] = app.IPDetails{Error: "查询失败"} })
	tr.Frame()
	if tr.HasText("198.51.100.20") || !tr.HasText("查询失败") {
		t.Fatal("failed lookup still shows a stale or invented exit")
	}
	svc.State().Update(func(sn *app.Snapshot) {
		sn.NodeDetails["p1"] = app.IPDetails{IP: "198.51.100.20", Error: "更新失败"}
	})
	tr.Frame()
	if !tr.HasText("198.51.100.20") || !tr.HasText("更新出口 IP 信息") || !tr.HasText("已保留上次成功查询的记录") {
		t.Fatal("failed manual refresh did not explain and retain the previous observation")
	}
}

func TestNodesDoubleClickSwitchesActiveProfile(t *testing.T) {
	r, svc := newRoot(t)
	p2 := profileForTest()
	p2.ID, p2.Name = "p2", "Osaka Direct"
	if err := svc.AddTestProfile(p2, "uuid-2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 1120, 760)
	tr.Frame()
	row, ok := tr.Find("Osaka Direct")
	if !ok {
		t.Fatal("target node row not found")
	}
	cx, cy := row.X+row.W/2, row.Y+row.H/2
	tr.ClickAt(cx, cy)
	tr.ClickAt(cx, cy)
	tr.Frame()
	if !waitPhaseIn(svc, app.PhaseConnected) {
		t.Fatalf("double-click did not connect: phase=%s", svc.State().Snapshot().Phase)
	}
	if got := svc.State().Snapshot().Active; got != "p2" {
		t.Fatalf("active profile = %q, want p2", got)
	}
}

// 空数据库会说明如何填充，而不是显示空框。
func TestNodesEmptyState(t *testing.T) {
	svc, _ := app.NewFake(t.TempDir())
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	r := NewRoot(svc)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("还没有节点") {
		t.Fatal("the empty state does not explain what to do")
	}
}

// 搜索无匹配时会明确提示，同时仍提供计数。
func TestNodesSearchNoMatch(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	r.nodes.Search = "osaka"

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("没有匹配的节点") {
		t.Fatal("an empty result is not explained")
	}
	// 搜索缩小列表时，检查器可能保留当前选择。
	if !tr.HasText("显示 0 / 1 个节点") {
		t.Fatal("the filtered list count is wrong")
	}
}

// nodes.FilterProfiles 以不区分大小写的方式匹配名称、地址和协议。
func TestFilterProfiles(t *testing.T) {
	list := []app.ProfileView{
		{ID: "a", Name: "Tokyo 01", Address: "jp.example.com", Protocol: "vless", SourceName: "Sub Alpha"},
		{ID: "b", Name: "Osaka", Address: "os.example.com", Protocol: "trojan"},
	}

	cases := []struct {
		query string
		want  int
	}{
		{"", 2},
		{"  ", 2},
		{"tokyo", 1},
		{"TOKYO", 1},
		{"example.com", 2},
		{"trojan", 1},
		{"sub alpha", 1},
		{"nowhere", 0},
	}
	for _, c := range cases {
		if got := len(nodes.FilterProfiles(list, c.query)); got != c.want {
			t.Fatalf("nodes.FilterProfiles(%q) = %d rows, want %d", c.query, got, c.want)
		}
	}
}

func TestNodesCanCollapseSubscriptionGroup(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(sn *app.Snapshot) {
		sn.Sources = []app.SourceView{{ID: "s1", Name: "机场A", NodeCount: 2}}
		sn.Profiles = []app.ProfileView{
			{ID: "a", SourceID: "s1", SourceName: "机场A", Name: "东京节点"},
			{ID: "b", SourceID: "s1", SourceName: "机场A", Name: "大阪节点"},
		}
	})
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	list, _ := tr.Find("节点列表")
	for _, name := range []string{"东京节点", "大阪节点"} {
		bounds, found := tr.Find(name)
		if !found || bounds.X >= list.X+list.W {
			t.Fatalf("expanded group node %q is not in the list", name)
		}
	}
	if err := tr.Click("收起 机场A"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	for _, name := range []string{"东京节点", "大阪节点"} {
		bounds, found := tr.Find(name)
		if found && bounds.X < list.X+list.W {
			t.Fatalf("collapsed node %q is still shown in the list", name)
		}
	}
	if !tr.HasText("机场A") || !tr.HasText("2 个") {
		t.Fatal("collapsed group identity or count is missing")
	}
}

func TestGroupProfilesSeparatesSubscriptionsAndManualNodes(t *testing.T) {
	snap := app.Snapshot{
		Sources: []app.SourceView{
			{ID: "s1", Name: "订阅一", NodeCount: 2},
			{ID: "s2", Name: "订阅二", NodeCount: 1},
		},
	}
	profiles := []app.ProfileView{
		{ID: "a", SourceID: "s1", SourceName: "订阅一"},
		{ID: "b", SourceID: "s2", SourceName: "订阅二"},
		{ID: "c", SourceID: "s1", SourceName: "订阅一"},
		{ID: "d", SourceName: "手动导入"},
	}
	groups := nodes.GroupProfiles(snap, profiles, "")
	if len(groups) != 3 || groups[0].ID != "s1" || groups[1].ID != "s2" || groups[2].ID != "manual" {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	if len(groups[0].Profiles) != 2 || groups[0].Total != 2 || len(groups[2].Profiles) != 1 {
		t.Fatalf("source counts are wrong: %+v", groups)
	}
	filtered := nodes.GroupProfiles(snap, profiles, "s2")
	if len(filtered) != 1 || filtered[0].ID != "s2" || len(filtered[0].Profiles) != 1 {
		t.Fatalf("source-scoped groups = %+v", filtered)
	}
}

// nodes.FilterProfiles 绝不返回调用方的切片，因此视图不会意外修改快照。
func TestFilterProfilesCopies(t *testing.T) {
	list := []app.ProfileView{{ID: "a", Name: "tokyo"}}
	got := nodes.FilterProfiles(list, "")
	got[0].Name = "changed"
	if list[0].Name != "tokyo" {
		t.Fatal("filterProfiles returned the caller's slice")
	}
}

// 虚拟化限制渲染的行数；过滤不得隐藏后续匹配项。
func TestFilterProfilesKeepsAllMatches(t *testing.T) {
	list := make([]app.ProfileView, 1050)
	for i := range list {
		list[i] = app.ProfileView{ID: fmt.Sprint(i), Name: "node"}
	}
	if got := len(nodes.FilterProfiles(list, "node")); got != len(list) {
		t.Fatalf("filtered length = %d, want %d", got, len(list))
	}
}

// 1000 行绘制不会 panic：列表已虚拟化（S7-2 要求保持流畅，而单元测试只能验证正确性）。
func TestNodesHandlesManyRows(t *testing.T) {
	r, svc := newRoot(t)
	views := make([]app.ProfileView, 1000)
	for i := range views {
		views[i] = app.ProfileView{
			ID: fmt.Sprintf("id-%d", i), Name: fmt.Sprintf("node-%d", i),
			Protocol: "vless", Address: "example.com", Port: 443,
		}
	}
	svc.State().SetProfiles(views)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("共 1000 个节点") {
		t.Fatal("the count is wrong for a large list")
	}
}

// nodes.CountLabel 指明哪些数字重要：未过滤时显示总数，过滤时两者都显示。
func TestCountLabel(t *testing.T) {
	if got := nodes.CountLabel(3, 3); got != "共 3 个节点" {
		t.Fatalf("nodes.CountLabel(3,3) = %q", got)
	}
	if got := nodes.CountLabel(2, 5); got != "显示 2 / 5 个节点" {
		t.Fatalf("nodes.CountLabel(2,5) = %q", got)
	}
}

// 节点搜索框必须可输入：这是缩小长订阅范围的唯一方式。
func TestNodeSearchAcceptsTyping(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()

	count, ok := tr.Find("搜索节点")
	if !ok {
		t.Fatal("the count row is missing")
	}
	tr.ClickAt(count.X+count.W/2, count.Y+count.H/2)
	tr.Frame()
	tr.Type("zo")
	tr.Frame()

	if r.nodes.Search != "zo" {
		t.Fatalf("search = %q, want the typed text", r.nodes.Search)
	}
}

// 该框必须在其大部分高度上响应点击，而不只是文字所在的一行：
// 一个 36px 高的控件只有 20px 内可响应，会让人觉得坏了。
//
// 它还守护外观：input.SearchInput 原本没有高度，并将行左侧内边距设为零，
// 导致图标贴着边框，输入框看起来像页面中的空隙，而不是控件。
// 正因如此，这个输入框由本包自行构建；该测试确保它仍是真实可点击的表面。
func TestNodeSearchBoxLooksLikeAControl(t *testing.T) {
	r, _ := newRoot(t)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()

	count, ok := tr.Find("搜索节点")
	if !ok {
		t.Fatal("the count row is missing")
	}
	if count.Y < 20 {
		t.Fatalf("the toolbar sits at y=%.0f, so it has no room above it", count.Y)
	}

	hits, total := 0, 0
	for dy := float32(2); dy < count.H-2; dy += 2 {
		total++
		r.nodes.Search = ""
		tr.ClickAt(count.X+count.W/2, count.Y+dy)
		tr.Frame()
		tr.Type("x")
		tr.Frame()
		if r.nodes.Search == "x" {
			hits++
		}
	}
	if hits*2 < total {
		t.Fatalf("only %d of %d rows of the search box accept a click", hits, total)
	}
}

func TestDownloadSpeedUIShowsSavedResultAndManualControls(t *testing.T) {
	for _, width := range []int{760, 1120} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(fmt.Sprintf("%d/%s", width, theme), func(t *testing.T) {
				r, svc := newRoot(t)
				r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
				svc.State().Update(func(sn *app.Snapshot) {
					sn.Settings.Theme = theme
					sn.NodeSpeeds = map[string]app.DownloadTest{"p1": {DownloadSpeed: store.DownloadSpeed{
						BytesPerSecond: 6553600, Bytes: 32 << 20, Duration: 5 * time.Second, CheckedAt: time.Now().UTC(),
					}}}
				})
				tr := ui.NewTester(r.View, width, 820)
				tr.Advance(time.Second)
				button, found := tr.Find("下载测速")
				if !found || button.Y < captionHeight || button.Y > 100 || button.X+button.W > float32(width) {
					t.Fatalf("download action is not in page heading: %+v", button)
				}
				if !tr.HasText("6.25 MB/s") || !tr.HasText("延迟测速") {
					t.Fatal("saved speed or manual measurement controls are missing")
				}
				if err := tr.Click("tokyo"); err != nil {
					t.Fatal(err)
				}
				tr.Frame()
				if !tr.HasText("重新测试下载速度") {
					t.Fatal("drawer manual speed retest control is missing")
				}
				if out := os.Getenv("VRAY_DOWNLOAD_PREVIEW"); out != "" {
					if err := os.MkdirAll(out, 0o755); err != nil {
						t.Fatal(err)
					}
					file, err := os.Create(filepath.Join(out, fmt.Sprintf("%s-%d.png", theme, width)))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(file, tr.Image()); err != nil {
						file.Close()
						t.Fatal(err)
					}
					file.Close()
				}
				// 模拟引擎无法打开隧道，但实际按钮必须到达 worker，
				// 并在失败时保留已保存的速度。
				if err := tr.Click("下载测速"); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(2 * time.Second)
				for svc.State().Snapshot().NodeSpeeds["p1"].Running && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				result := svc.State().Snapshot().NodeSpeeds["p1"]
				if result.Running || result.Error == "" || result.BytesPerSecond != 6553600 {
					t.Fatalf("manual action/failure handling failed: %+v", result)
				}
			})
		}
	}
}
