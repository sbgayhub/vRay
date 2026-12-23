package ui

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 按钮保留无障碍名称，因此屏幕阅读器和测试仍能区分它们。
func TestCaptionButtonKeepsAccessibleName(t *testing.T) {
	r := &Root{}
	view := func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			r.captionButton(c, "close", "关闭", true)
		})
	}
	tr := ui.NewTester(view, 60, 60)
	tr.Frame()
	if !tr.HasText("关闭") {
		t.Fatal("the accessible name was lost")
	}
}

// 悬停关闭按钮时，它像 Windows 一样填充红色；悬停其他按钮时，则填充主题的悬停色。
// 没有悬停反馈的标题栏按钮看起来像已禁用。
func TestCaptionButtonHoverFills(t *testing.T) {
	cases := []struct {
		name        string
		destructive bool
	}{
		{"close", true},
		{"minimise", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &Root{}
			// 预期颜色取自按钮使用的同一主题，因此测试不会固定为浅色模式常量。
			var want ui.Color
			view := func(c *ui.Context) {
				th := c.Theme()
				want = th.SurfaceHover
				if tc.destructive {
					want = closeHover
				}
				ui.Row(c).Fill().Background(th.Background).Children(func() {
					r.captionButton(c, tc.name, "button", tc.destructive)
				})
			}
			tr := ui.NewTester(view, 80, 60)
			tr.Frame()
			tr.Move(23, 18)
			tr.Frame()

			if !hasColor(tr.Image(), want) {
				t.Fatalf("hovering %q did not fill it with %v", tc.name, want)
			}
		})
	}
}

// hasColor 报告是否存在等于 c 的像素。
func hasColor(img image.Image, c ui.Color) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if sameColor(img.At(x, y), c) {
				return true
			}
		}
	}
	return false
}

// sameColor 将每通道 8 位的像素与主题颜色进行比较。
func sameColor(p color.Color, want ui.Color) bool {
	r, g, b, _ := p.RGBA()
	return uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(b>>8) == want.B
}

func TestBrowserSearchAndFiltersStayInPageHeader(t *testing.T) {
	for _, width := range []int{760, 960, 1120, 1440} {
		for _, page := range []Page{PageNodes, PageConnections} {
			t.Run(fmt.Sprintf("%d/%d", page, width), func(t *testing.T) {
				r, _ := newRoot(t)
				r.cur, r.route = page, pageRoutes[page].ID
				tr := ui.NewTester(r.View, width, 520)
				tr.Frame()
				header, ok := tr.Find("页面标题栏")
				if !ok || header.Y < captionHeight {
					t.Fatalf("missing page header: %+v", header)
				}
				labels := []string{"搜索节点", "延迟测速", "下载测速"}
				if page == PageConnections {
					labels = []string{"搜索连接", "全部", "TCP", "UDP"}
				}
				for _, label := range labels {
					bounds, found := tr.Find(label)
					if !found || bounds.W < 20 || bounds.X < header.X ||
						bounds.X+bounds.W > header.X+header.W+1 || bounds.Y < header.Y ||
						bounds.Y+bounds.H > header.Y+header.H+1 {
						t.Fatalf("%s outside page header: %+v header=%+v", label, bounds, header)
					}
				}
				if page == PageNodes {
					list, _ := tr.Find("节点列表")
					if list.Y < header.Y+header.H || list.Y+list.H > 520 || list.H < 200 {
						t.Fatalf("node list did not use remaining space: %+v", list)
					}
				}
			})
		}
	}
}
