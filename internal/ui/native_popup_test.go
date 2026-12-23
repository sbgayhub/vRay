package ui

import (
	"fmt"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/sources"
)

func TestNativePopupContentLeavesSystemMaterialVisible(t *testing.T) {
	for _, material := range []string{"none", "mica", "micaAlt", "acrylic", "liquidGlass"} {
		for _, available := range []bool{false, true} {
			for _, kind := range []string{"外观设置", "编辑订阅"} {
				t.Run(fmt.Sprintf("%s/%s/available=%t", kind, material, available), func(t *testing.T) {
					r, svc := newRoot(t)
					svc.State().Update(func(sn *app.Snapshot) { sn.Settings.Material = material })
					r.lookOpen = kind == "外观设置"
					r.lookTheme, r.lookMaterial, r.lookAccent = "light", material, "system"
					r.sources.Form = sources.Form{Open: kind == "编辑订阅", Draft: app.SourceEdit{Name: "测试订阅", URL: "https://example.com/sub"}, Interval: "180"}
					host := &nativePopup{kind: kind, material: material, modal: kind == "编辑订阅"}
					tr := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, 440, 440)
					tr.SetVibrancy(available)
					tr.Advance(time.Second)
					_, _, _, alpha := tr.Image().At(4, 4).RGBA()
					if available && material != "none" {
						if alpha != 0 {
							t.Fatalf("native system material covered by content: alpha=%d", alpha)
						}
					} else if alpha != 65535 {
						t.Fatalf("fallback is not opaque: alpha=%d", alpha)
					}
					if kind == "外观设置" {
						if tr.HasText("完成") {
							t.Fatal("appearance popup should not display a redundant completion button")
						}
						tr.Key(0, ui.KeyEscape)
						if r.lookOpen {
							t.Fatal("Escape did not dismiss the appearance popup")
						}
					} else {
						if !tr.HasText("订阅链接") {
							t.Fatal("native editor content is absent")
						}
						tr.Key(0, ui.KeyEscape)
						if r.sources.Form.Open || r.sources.Form.Draft.URL != "" {
							t.Fatal("Escape did not dismiss and clear the editor")
						}
					}
				})
			}
		}
	}
}

func TestNativeGeoEditorKeepsSaveWithinSmallWindow(t *testing.T) {
	r, _ := newRoot(t)
	r.rules.Form.BlankRule()
	r.rules.Form.Name, r.rules.Form.Domains = "广告拦截", "geosite:category-ads-all"
	host := &nativePopup{kind: "新建规则", modal: true}
	tr := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, 440, 472)
	tr.Advance(time.Second)
	bounds, found := tr.Find("保存")
	if !found || bounds.Y < 0 || bounds.Y+bounds.H > 472 {
		t.Fatalf("native editor save is clipped: %+v", bounds)
	}
}

func fitPopupTester(tr *ui.Tester, host *nativePopup, width int) {
	for range 6 {
		tr.Frame()
		tr.Advance(50 * time.Millisecond)
		if host.height > 0 {
			tr.SetSize(width, host.height)
		}
	}
}

func TestNativePopupsFitTheirContent(t *testing.T) {
	for _, tc := range []struct {
		kind, footer            string
		width, initial, padding int
	}{
		{"语言设置", "English", 216, 164, 12},
		{"外观设置", "外观强调色板", 304, 416, 16},
		{"添加订阅", "清空", 440, 360, 20},
		{"编辑订阅", "取消", 440, 440, 20},
		{"删除订阅", "取消", 440, 240, 20},
		{"编辑节点", "取消", 440, 440, 20},
		{"新建规则", "取消", 440, 560, 20},
		{"节点操作", "删除节点", 192, 112, 16},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r, _ := newRoot(t)
			switch tc.kind {
			case "语言设置":
				r.languageOpen = true
			case "外观设置":
				r.lookOpen, r.lookTheme, r.lookMaterial, r.lookAccent = true, "light", "none", "system"
			case "添加订阅":
				r.sources.ImportOpen = true
			case "编辑订阅":
				r.sources.Form = sources.Form{Open: true, Interval: "180", Draft: app.SourceEdit{Name: "订阅", URL: "https://example.com/sub"}}
			case "删除订阅":
				r.sources.Deleting = "s1"
			case "编辑节点":
				r.nodes.Edit.Load(profileForTest())
			case "新建规则":
				r.rules.Form.BlankRule()
			case "节点操作":
				r.nodes.More, r.nodes.Selected = true, r.svc.State().Snapshot().Profiles[0].ID
			}
			host := &nativePopup{kind: tc.kind, modal: tc.padding == 20, height: tc.initial, maxHeight: 712}
			tr := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, tc.width, tc.initial)
			fitPopupTester(tr, host, tc.width)
			footer, ok := tr.Find(tc.footer)
			gap := float32(host.height) - footer.Y - footer.H
			if !ok || gap < float32(tc.padding-2) || gap > float32(tc.padding+6) {
				t.Fatalf("bottom gap %.1f, height=%d, footer=%+v", gap, host.height, footer)
			}
		})
	}
}

func TestNativePopupGrowsAfterAsyncLoadAndShrinksAfterError(t *testing.T) {
	r, svc := newRoot(t)
	r.sources.Form = sources.Form{Open: true, Waiting: "s1"}
	host := &nativePopup{kind: "编辑订阅", modal: true, height: 440, maxHeight: 472}
	tr := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, 440, 440)
	fitPopupTester(tr, host, 440)
	loadingHeight := host.height
	svc.State().Update(func(sn *app.Snapshot) {
		sn.SourceDraft = &app.SourceEdit{ID: "s1", Name: "订阅", URL: "https://example.com/sub", IntervalMinutes: 180}
	})
	fitPopupTester(tr, host, 440)
	formHeight := host.height
	if formHeight <= loadingHeight+100 {
		t.Fatalf("form failed to grow: loading=%d, form=%d", loadingHeight, formHeight)
	}
	svc.State().Update(func(sn *app.Snapshot) { sn.SourceResult = "订阅链接格式错误，请检查后重新保存。" })
	fitPopupTester(tr, host, 440)
	if host.height <= formHeight || host.height > host.maxHeight {
		t.Fatalf("error size invalid: %d, form=%d", host.height, formHeight)
	}
	svc.State().Update(func(sn *app.Snapshot) { sn.SourceResult = "" })
	fitPopupTester(tr, host, 440)
	if host.height != formHeight {
		t.Fatalf("empty error left extra space: %d vs %d", host.height, formHeight)
	}
}

func TestNativeSourceEditorShowsFieldsWhenRoomIsAvailable(t *testing.T) {
	r, _ := newRoot(t)
	r.sources.Form = sources.Form{Open: true, Interval: "180", Draft: app.SourceEdit{Name: "订阅", URL: "https://example.com/sub"}}
	host := &nativePopup{kind: "编辑订阅", modal: true, height: 440, maxHeight: 712}
	tr := ui.NewTester(func(c *ui.Context) { r.nativePopupView(c, host) }, 440, 440)
	fitPopupTester(tr, host, 440)
	checkbox, found := tr.Find("启用订阅")
	save, _ := tr.Find("保存订阅")
	if !found || checkbox.Y+checkbox.H > save.Y {
		t.Fatalf("fields remain clipped despite room: checkbox=%+v, save=%+v", checkbox, save)
	}
}

func TestPopupRemainsReadableOverTranslucentWindow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, stripes := range []bool{false, true} {
			t.Run(fmt.Sprintf("dark=%t/stripes=%t", dark, stripes), func(t *testing.T) {
				root := &Root{materialVisible: true}
				palette := *viewThemeForPopupTest(dark)
				base := palette.Surface
				palette.Surface = palette.Surface.Alpha(0.28)
				tr := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(&palette)
					c.Root().Background(ui.Transparent)
					if stripes {
						ui.Row(c).Size(128, 128).Children(func() {
							for i := range 32 {
								ink := ui.Transparent
								if i%2 == 0 {
									ink = palette.Text
								}
								ui.Box(c).Width(4).FillHeight().Background(ink)
							}
						})
					}
					ui.Overlay(c, func() {
						panel := ui.Box(c).Absolute().Left(0).Top(0).Size(128, 128)
						root.popupSurface(c, panel)
					})
				}, 128, 128)
				tr.Frame()
				a, b := tr.Image().At(62, 64), tr.Image().At(66, 64)
				if !stripes {
					_, _, _, alpha := a.RGBA()
					if alpha < 59000 || alpha == 65535 {
						t.Fatalf("popup must provide a dense translucent surface, alpha=%d", alpha)
					}
					return
				}
				composite := func(pixel color.Color) [3]float64 {
					r, g, b, a := pixel.RGBA()
					remaining := 1 - float64(a)/65535
					return [3]float64{
						float64(r)/257 + float64(base.R)*remaining,
						float64(g)/257 + float64(base.G)*remaining,
						float64(b)/257 + float64(base.B)*remaining,
					}
				}
				left, right := composite(a), composite(b)
				for channel := range 3 {
					if math.Abs(left[channel]-right[channel]) > 8 {
						t.Fatalf("lower-layer strokes remain sharp: %v vs %v", left, right)
					}
				}
			})
		}
	}
}

func viewThemeForPopupTest(dark bool) *ui.Theme {
	if dark {
		return ui.DarkTheme()
	}
	return ui.LightTheme()
}
