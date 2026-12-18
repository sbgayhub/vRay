package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
)

// 首页仅在已连接时显示速率：此前显示的零值没有意义，标题栏也从不显示速率。
func TestHomeShowsRatesWhenConnected(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(s *app.Snapshot) {
		s.Phase = app.PhaseConnected
		s.Traffic = app.Traffic{UpBps: 2048, DownBps: 3 * 1024 * 1024, TotalDown: 9000}
	})

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if !tr.HasText("↑ 2.0 KB/s") {
		t.Fatal("the uplink rate is not shown")
	}
	if !tr.HasText("↓ 3.00 MB/s") {
		t.Fatal("the downlink rate is not shown")
	}
	if !tr.HasText("累计") {
		t.Fatal("the total is not shown")
	}
}

// 断开连接时，页面不显示任何速率。
func TestHomeHidesRatesWhenIdle(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(s *app.Snapshot) { s.Phase = app.PhaseIdle })

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	if tr.HasText("KB/s") || tr.HasText("MB/s") || tr.HasText("B/s") {
		t.Fatal("rates are shown while disconnected")
	}
}

// 标题栏常驻状态胶囊在连接后展示当前状态与实时上下行速率，点击可跳回首页。
func TestTitleBarShowsLiveStatusPillAndNavigatesHome(t *testing.T) {
	r, svc := newRoot(t)
	svc.State().Update(func(s *app.Snapshot) {
		s.Phase = app.PhaseConnected
		s.Traffic = app.Traffic{UpBps: 2048, DownBps: 3 * 1024 * 1024}
	})
	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID

	tr := ui.NewTester(r.View, 960, 640)
	tr.Frame()
	pill, ok := tr.Find("顶部状态胶囊")
	if !ok {
		t.Fatal("the titlebar status pill is missing")
	}
	if pill.Y+pill.H > captionHeight+1 {
		t.Fatalf("status pill outside titlebar: %+v", pill)
	}
	if !tr.HasText("↓ 3.00 MB/s") || !tr.HasText("↑ 2.0 KB/s") {
		t.Fatal("titlebar status pill does not display live rates while connected")
	}
	if err := tr.Click("顶部状态胶囊"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if r.cur != PageHome {
		t.Fatalf("clicking titlebar status pill navigated to %v, want PageHome", r.cur)
	}
}

// rateLabel 按用户熟悉的单位格式化。
func TestRateLabel(t *testing.T) {
	cases := map[int64]string{
		0:               "0 B/s",
		-5:              "0 B/s",
		512:             "512 B/s",
		1023:            "1023 B/s",
		1024:            "1.0 KB/s",
		2048:            "2.0 KB/s",
		1024 * 1024:     "1.00 MB/s",
		3 * 1024 * 1024: "3.00 MB/s",
	}
	for bps, want := range cases {
		if got := rateLabel(bps); got != want {
			t.Fatalf("rateLabel(%d) = %q, want %q", bps, got, want)
		}
	}
}
