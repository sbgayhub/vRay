package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// 浮动细滚动条默认完全隐藏（Alpha == 0），滚动时显现半透明细长条（4 DIP 宽），停止后自动淡出归零。
func TestFloatingScrollbarHiddenAtRestAndVisibleOnScroll(t *testing.T) {
	r, svc := newRoot(t)
	profiles := make([]app.ProfileView, 60)
	for i := range profiles {
		profiles[i] = app.ProfileView{
			ID: fmt.Sprintf("n-%d", i), Name: fmt.Sprintf("Node %02d", i),
			Protocol: "vless", Address: "jp.example.com", Port: 443,
		}
	}
	svc.State().SetProfiles(profiles)
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	var scrollbar ui.Color
	var barWidth float32
	tr := ui.NewTester(func(c *ui.Context) {
		r.View(c)
		scrollbar = c.Theme().Scrollbar
		barWidth = c.Theme().ScrollbarWidth
	}, 900, 560)
	tr.Frame()

	if barWidth != widget.ScrollbarWidth {
		t.Fatalf("scrollbar width = %v, want %v", barWidth, widget.ScrollbarWidth)
	}
	if scrollbar.A != 0 {
		t.Fatalf("resting scrollbar alpha = %d, want 0 (hidden at rest)", scrollbar.A)
	}

	list, ok := tr.Find("节点列表")
	if !ok {
		t.Fatal("missing node list")
	}
	tr.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 320)
	tr.Frame()
	if scrollbar.A == 0 || scrollbar.A > 140 {
		t.Fatalf("active scrolling scrollbar alpha = %d, want semi-transparent (1..140)", scrollbar.A)
	}

	tr.Advance(2 * time.Second)
	tr.Frame()
	if scrollbar.A != 0 {
		t.Fatalf("faded scrollbar alpha = %d, want 0 after idle fade-out", scrollbar.A)
	}
}

// 验证各个长列表页面在最小窗口（760×520）下均可真正向下滚动到达底部条目。
func TestAllLongListsScrollInCompactWindow(t *testing.T) {
	r, svc := newRoot(t)
	profiles := make([]app.ProfileView, 40)
	for i := range profiles {
		profiles[i] = app.ProfileView{
			ID: fmt.Sprintf("p-%d", i), Name: fmt.Sprintf("节点条目-%02d", i),
			Protocol: "vless", Address: "example.com", Port: 443,
		}
	}
	rules := make([]store.Rule, 20)
	for i := range rules {
		rules[i] = store.Rule{
			ID: fmt.Sprintf("r-%d", i), Name: fmt.Sprintf("规则条目-%02d", i),
			Enabled: true, Domains: []string{"example.com"}, Outbound: "proxy",
		}
	}
	sources := make([]app.SourceView, 12)
	for i := range sources {
		sources[i] = app.SourceView{
			ID: fmt.Sprintf("s-%d", i), Name: fmt.Sprintf("订阅卡片-%02d", i),
			Enabled: true, NodeCount: 3,
		}
	}
	svc.SaveRules(rules)
	waitRules(t, svc, len(rules))
	svc.State().SetProfiles(profiles)
	svc.State().SetSources(sources)

	tr := ui.NewTester(r.View, 760, 520)

	// 1. 节点列表滚动
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr.Frame()
	list, _ := tr.Find("节点列表")
	for range 20 {
		tr.Scroll(list.X+80, list.Y+80, 0, 260)
	}
	tr.Advance(500 * time.Millisecond)
	if !tr.HasText("节点条目-39") {
		f, l := r.nodes.ListState.Visible()
		t.Fatalf("nodes list did not scroll to the bottom item: list=%+v visible=%d..%d", list, f, l)
	}

	// 2. 订阅两列卡片网格滚动
	r.cur, r.route = PageSources, pageRoutes[PageSources].ID
	tr.Frame()
	tr.Scroll(500, 300, 0, 2400)
	tr.Advance(500 * time.Millisecond)
	if !tr.HasText("订阅卡片-11") {
		t.Fatal("sources page did not scroll to the last card")
	}

	// 3. 规则列表滚动
	r.cur, r.route = PageRules, pageRoutes[PageRules].ID
	tr.Frame()
	tr.Scroll(500, 350, 0, 2600)
	tr.Advance(500 * time.Millisecond)
	if !tr.HasText("规则条目-19") {
		t.Fatal("rules page did not scroll to the last rule")
	}

	// 4. 设置页（开发者网络多场景卡片）滚动
	r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
	tr.Frame()
	if err := tr.Click("设置分类 开发者网络"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	tr.Scroll(500, 350, 0, 2200)
	tr.Advance(500 * time.Millisecond)
	if !tr.HasText("补充放行项与终端环境变量") {
		t.Fatal("settings devnet tab did not scroll to bottom card")
	}
}
