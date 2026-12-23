package ui

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

type materialOption struct {
	value    string
	title    string
	subtitle string
}

// windowMaterialsForOS 按宿主系统去重并返回具备真实视觉差异的窗口背景材质。
// Windows 11 下 Liquid Glass 与 Acrylic 均映射为 DWM Acrylic；macOS 下 Mica 与 Mica Alt 均映射为 UnderWindow。
func windowMaterialsForOS(goos string) []materialOption {
	if goos == "darwin" {
		return []materialOption{
			{value: "none", title: "纯色", subtitle: "不透明纯色表面"},
			{value: "mica", title: "毛玻璃", subtitle: "融合桌面柔和透色"},
			{value: "acrylic", title: "亚克力", subtitle: "深邃高对比背景模糊"},
			{value: "liquidGlass", title: "液态玻璃", subtitle: "折射高光镜面质感"},
		}
	}
	return []materialOption{
		{value: "none", title: "纯色", subtitle: "不透明纯色表面"},
		{value: "mica", title: "云母 Mica", subtitle: "融合桌面壁纸色调"},
		{value: "micaAlt", title: "深层云母", subtitle: "层次更分明的云母"},
		{value: "acrylic", title: "亚克力", subtitle: "实时透视背景模糊"},
	}
}

func materialPlatformLabel(goos string) string {
	switch goos {
	case "windows":
		return "Windows 11"
	case "darwin":
		return "macOS"
	default:
		return ""
	}
}

func (r *Root) initAppearanceDraft(settings prefs.View) {
	r.lookTheme = settings.Theme
	if r.lookTheme == "" {
		r.lookTheme = "system"
	}
	r.lookMaterial = widget.NormalizeMaterialForOS(runtime.GOOS, settings.Material)
	r.lookOpacity = widget.ClampMaterialOpacity(settings.MaterialOpacity)
	r.lookOpacityF = float64(r.lookOpacity)
	r.lookAccent = settings.Accent
	if r.lookAccent == "" {
		r.lookAccent = "system"
	}
}

func (r *Root) appearancePopover(c *ui.Context, snap app.Snapshot) {
	if !r.lookOpen {
		return
	}
	if r.lookTheme == "" {
		r.lookTheme = snap.Settings.Theme
		if r.lookTheme == "" {
			r.lookTheme = "system"
		}
	}
	if r.lookMaterial == "" {
		r.lookMaterial = widget.NormalizeMaterialForOS(runtime.GOOS, snap.Settings.Material)
	}
	if r.lookOpacity <= 0 {
		r.lookOpacity = widget.ClampMaterialOpacity(snap.Settings.MaterialOpacity)
		r.lookOpacityF = float64(r.lookOpacity)
	} else if r.lookOpacityF < float64(store.MinMaterialOpacity) || r.lookOpacityF > float64(store.MaxMaterialOpacity) {
		r.lookOpacityF = float64(r.lookOpacity)
	}
	if r.lookAccent == "" {
		r.lookAccent = snap.Settings.Accent
		if r.lookAccent == "" {
			r.lookAccent = "system"
		}
	}
	r.flushDueLookSave(c)

	t := c.Theme()
	accentInk := widget.AccentForeground(t)
	_, height := c.Size()
	maxHeight := height - 76
	if r.renderingPopup {
		maxHeight = r.popupLayoutHeight - 32
	}
	selectedMat := widget.NormalizeMaterialForOS(runtime.GOOS, r.lookMaterial)
	materialEnabled := selectedMat != "none"

	r.popover(c, r.lookAnchor, &r.lookOpen, func() {
		r.scroll.Scroll(c).Width(272).MaxHeight(maxHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				// 顶部标题栏（实时切换自动生效，无冗余“完成”按钮）
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(24, 24).Radius(7).Center().Background(t.Accent.Alpha(0.14)).Children(func() {
						ui.Icon(c, lucide.Palette()).Size(14, 14).TextColor(accentInk)
					})
					ui.Text(c, widget.Tr(c, "个性化外观")).Bold().FontSize(14.5)
					ui.Spacer(c)
					widget.Badge(c, "实时生效", accentInk)
				})

				// 1. 主题模式
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, widget.Tr(c, "主题模式")).Bold().FontSize(11.5).TextColor(t.TextMuted)
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, mode := range []struct {
							value, label string
							icon         *ui.SVG
						}{
							{value: "system", label: "系统", icon: lucide.Laptop()},
							{value: "light", label: "浅色", icon: lucide.Sun()},
							{value: "dark", label: "深色", icon: lucide.Moon()},
						} {
							active := r.lookTheme == mode.value
							card := ui.ButtonBase(c).Label(widget.Tr(c, mode.label)).Grow(1).Basis(0).Height(34).Radius(8).Center()
							bg, border := t.SurfaceHover.Alpha(0.42), t.Border.Alpha(0.75)
							ink := t.Text
							if active {
								bg, border, ink = t.Accent.Alpha(0.15), t.Accent, accentInk
							} else if card.Pressed() {
								bg = t.SurfacePressed
							} else if card.Hovered() {
								bg = t.SurfaceHover
							}
							card.Background(bg).Border(1, border)
							card.Children(func() {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, mode.icon).Size(13.5, 13.5).TextColor(ink)
									txt := ui.Text(c, widget.Tr(c, mode.label)).FontSize(12).SingleLine().TextColor(ink)
									if active {
										txt.Bold()
									}
								})
							})
							if card.Clicked() && r.lookTheme != mode.value {
								r.lookTheme = mode.value
								r.saveLook()
							}
						}
					})
				})

				// 2. 窗口材质（2×2 平台去重卡片）
				materials := windowMaterialsForOS(runtime.GOOS)
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "窗口材质")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						if plat := materialPlatformLabel(runtime.GOOS); plat != "" {
							ui.Text(c, plat).FontSize(10.5).TextColor(t.TextMuted)
						}
					})
					for rowStart := 0; rowStart < len(materials); rowStart += 2 {
						ui.Row(c).FillWidth().Gap(6).Children(func() {
							for _, opt := range materials[rowStart:min(rowStart+2, len(materials))] {
								active := selectedMat == opt.value
								card := ui.ButtonBase(c).Label(widget.Tr(c, opt.title)).Grow(1).Basis(0).
									Height(46).Padding(6, 9).Radius(9)
								bg, border := t.SurfaceHover.Alpha(0.42), t.Border.Alpha(0.75)
								if active {
									bg, border = t.Accent.Alpha(0.15), t.Accent
								} else if card.Pressed() {
									bg = t.SurfacePressed
								} else if card.Hovered() {
									bg = t.SurfaceHover
								}
								card.Background(bg).Border(1, border)
								card.Children(func() {
									ui.Column(c).Fill().Justify(ui.SpaceBetween).Children(func() {
										ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
											title := ui.Text(c, widget.Tr(c, opt.title)).FontSize(12).SingleLine()
											if active {
												title.Bold().TextColor(accentInk)
											}
											ui.Spacer(c)
											if active {
												ui.Icon(c, lucide.Check()).Size(12, 12).TextColor(accentInk)
											}
										})
										ui.Text(c, widget.Tr(c, opt.subtitle)).FontSize(10).TextColor(t.TextMuted).SingleLine()
									})
								})
								if card.Clicked() && selectedMat != opt.value {
									r.lookMaterial = opt.value
									r.saveLook()
								}
							}
						})
					}
				})

				// 3. 应用内控件/面板通透度（有窗口材质时生效）
				ui.Column(c).FillWidth().Padding(8, 10).Radius(9).
					Background(t.SurfaceHover.Alpha(0.34)).Border(1, t.Border.Alpha(0.65)).Gap(5).Children(func() {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						iconInk := t.TextMuted
						if materialEnabled {
							iconInk = accentInk
						}
						ui.Icon(c, lucide.Droplets()).Size(12.5, 12.5).TextColor(iconInk)
						ui.Text(c, widget.Tr(c, "控件通透度")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						if materialEnabled {
							if r.lookOpacity != store.DefaultMaterialOpacity {
								resetBtn := ui.ButtonBase(c).Label(widget.Tr(c, "重置通透度")).Height(18).Padding(0, 6).Radius(4).
									Background(t.SurfaceHover).Center()
								resetBtn.Children(func() {
									ui.Text(c, widget.Tr(c, "默认")).FontSize(10).TextColor(t.TextMuted)
								})
								if resetBtn.Clicked() {
									r.lookOpacity = store.DefaultMaterialOpacity
									r.lookOpacityF = float64(r.lookOpacity)
									r.saveLook()
								}
							}
							ui.Text(c, fmt.Sprintf("%d%%", r.lookOpacity)).Bold().FontSize(11.5).
								FontFeatures("tnum").TextColor(accentInk)
						} else {
							ui.Text(c, widget.Tr(c, "纯色下不可用")).FontSize(10.5).TextColor(t.TextMuted)
						}
					})
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "沉稳")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						slider := ui.Slider(c, &r.lookOpacityF, store.MinMaterialOpacity, store.MaxMaterialOpacity).
							Step(1).Grow(1).Basis(0).Label("材质通透度").Disabled(!materialEnabled)
						ui.Text(c, widget.Tr(c, "通透")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						nextOpacity := widget.ClampMaterialOpacity(int(math.Round(r.lookOpacityF)))
						if materialEnabled && (slider.Changed() || nextOpacity != r.lookOpacity) {
							r.lookOpacity = nextOpacity
							r.lookOpacityF = float64(nextOpacity)
							r.queueLookSave(c)
						}
					})
				})

				// 4. 强调色
				colors := []struct{ name, value string }{
					{name: "蓝色", value: "#2563eb"}, {name: "紫色", value: "#7166c5"},
					{name: "绿色", value: "#187348"}, {name: "玫瑰色", value: "#b92b64"},
					{name: "青色", value: "#087f8c"}, {name: "蓝绿色", value: "#0f766e"},
					{name: "橙色", value: "#c75b12"}, {name: "琥珀色", value: "#a66b08"},
					{name: "红色", value: "#c93647"}, {name: "靛蓝色", value: "#5146be"},
					{name: "石板色", value: "#526477"}, {name: "洋红色", value: "#a02e9a"},
				}
				ui.Column(c).FillWidth().Gap(7).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "强调色")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						sysActive := r.lookAccent == "system"
						sysBtn := ui.ButtonBase(c).Label("系统强调色").Height(22).Padding(0, 8).Radius(6)
						sysBg, sysBorder, sysInk := t.SurfaceHover.Alpha(0.45), t.Border.Alpha(0.75), t.TextMuted
						if sysActive {
							sysBg, sysBorder, sysInk = t.Accent.Alpha(0.15), t.Accent, accentInk
						} else if sysBtn.Hovered() {
							sysBg, sysInk = t.SurfaceHover, t.Text
						}
						sysBtn.Background(sysBg).Border(1, sysBorder)
						sysBtn.Children(func() {
							ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, lucide.Sparkles()).Size(11, 11).TextColor(sysInk)
								txt := ui.Text(c, widget.Tr(c, "跟随系统")).FontSize(10.5).SingleLine().TextColor(sysInk)
								if sysActive {
									txt.Bold()
								}
							})
						})
						if sysBtn.Clicked() && !sysActive {
							r.lookAccent = "system"
							r.saveLook()
						}
					})
					for start := 0; start < len(colors); start += 6 {
						row := ui.Row(c).FillWidth().Justify(ui.SpaceBetween)
						if start+6 >= len(colors) {
							row.Label("外观强调色板")
						}
						row.Children(func() {
							for _, color := range colors[start:min(start+6, len(colors))] {
								swatch := ui.Hex(color.value)
								active := r.lookAccent == color.value
								b := ui.ButtonBase(c).Label(color.name).Tooltip(widget.Tr(c, color.name)).
									Size(28, 28).Radius(14).Background(swatch).Center()
								if active {
									b.Border(2, t.Text)
								} else if b.Hovered() {
									b.Border(2, swatch.Mix(t.Text, 0.35))
								}
								b.Children(func() {
									if active {
										ui.Icon(c, lucide.Check()).Size(14, 14).TextColor(ui.RGB(255, 255, 255))
									}
								})
								if b.Clicked() && !active {
									r.lookAccent = color.value
									r.saveLook()
								}
							}
						})
					}
				})

				if snap.Problem != nil && (snap.Problem.Code == "APPEARANCE_INVALID" || snap.Problem.Message == "无法保存外观") {
					ui.Text(c, snap.Problem.Message).TextColor(t.Danger).FontSize(11)
				}
			})
		})
	})
}

func (r *Root) saveLook() {
	r.lookSaveDirty = false
	r.lookSaveAfter = time.Time{}
	if r.lookSaving != nil {
		r.lookSaveDirty = true
	} else {
		r.lookSaving = r.svc.SaveAppearanceWithOpacity(
			r.lookTheme, r.lookMaterial, r.lookAccent, widget.ClampMaterialOpacity(r.lookOpacity),
		)
	}
	if r.win != nil {
		r.win.Invalidate()
	}
}

func (r *Root) queueLookSave(c *ui.Context) {
	r.lookSaveDirty = true
	r.lookSaveAfter = c.Now().Add(120 * time.Millisecond)
	c.After(130 * time.Millisecond)
	if r.win != nil {
		r.win.Invalidate()
	}
}

func (r *Root) flushDueLookSave(c *ui.Context) {
	if !r.lookSaveDirty {
		return
	}
	if !r.lookSaveAfter.IsZero() && c.Now().Before(r.lookSaveAfter) {
		c.After(r.lookSaveAfter.Sub(c.Now()) + 10*time.Millisecond)
		return
	}
	if r.lookSaving != nil {
		return
	}
	r.lookSaveDirty = false
	r.lookSaveAfter = time.Time{}
	r.lookSaving = r.svc.SaveAppearanceWithOpacity(
		r.lookTheme, r.lookMaterial, r.lookAccent, widget.ClampMaterialOpacity(r.lookOpacity),
	)
}

func (r *Root) flushLookSaveImmediate() {
	if !r.lookSaveDirty {
		return
	}
	r.lookSaveAfter = time.Time{}
	if r.lookSaving == nil {
		r.lookSaveDirty = false
		r.lookSaving = r.svc.SaveAppearanceWithOpacity(
			r.lookTheme, r.lookMaterial, r.lookAccent, widget.ClampMaterialOpacity(r.lookOpacity),
		)
	}
}

func (r *Root) appearanceTheme(c *ui.Context, snap app.Snapshot) (ui.Theme, string, string, int) {
	preference, material, accent := snap.Settings.Theme, snap.Settings.Material, snap.Settings.Accent
	opacity := snap.Settings.MaterialOpacity
	if r.lookOpen {
		preference, material, accent = r.lookTheme, r.lookMaterial, r.lookAccent
		if r.lookOpacity > 0 {
			opacity = r.lookOpacity
		}
	}
	if preference == "" {
		preference = "system"
	}
	opacity = widget.ClampMaterialOpacity(opacity)
	t := widget.ViewTheme(c.Theme(), preference)
	if len(accent) == 7 && accent[0] == '#' {
		widget.ApplyAccent(&t, ui.Hex(accent), ui.RGB(255, 255, 255))
	}
	t.ScrollbarWidth = widget.ScrollbarWidth
	t.Scrollbar = widget.ScrollbarColor(t.Dark, r.scroll.Alpha(c))
	if c.Preferences().HighContrast {
		t = *c.Theme()
		t.ScrollbarWidth = widget.ScrollbarWidth
		t.Scrollbar = widget.ScrollbarColor(t.Dark, r.scroll.Alpha(c))
		material = "none"
	}
	if r.win != nil {
		prefs := mygo.Theme.Preferences()
		if prefs.HighContrast {
			t = *c.Theme()
			t.ScrollbarWidth = widget.ScrollbarWidth
			t.Scrollbar = widget.ScrollbarColor(t.Dark, r.scroll.Alpha(c))
			material = "none"
		}
		if prefs.ReduceTransparency {
			material = "none"
		}
	}
	return t, preference, material, opacity
}

func (r *Root) applyAppearance(c *ui.Context, snap app.Snapshot) {
	t, preference, material, opacity := r.appearanceTheme(c, snap)
	if r.win != nil {
		if r.appearance != preference {
			r.appearance = preference
			mygo.Theme.SetSource(mygo.ThemeSource(preference))
		}
		if r.material != material {
			r.material = material
			r.win.SetVibrancy(widget.MaterialFor(material))
		}
	}
	r.materialVisible = widget.MaterialFor(material) != mygo.VibrancyNone && c.Vibrancy()
	if r.materialVisible {
		t = widget.MaterialTheme(t, opacity)
	}
	c.SetTheme(&t)
	if r.materialVisible {
		c.Root().Background(ui.Transparent)
	}
}
