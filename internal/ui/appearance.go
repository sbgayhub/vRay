package ui

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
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

func (r *Root) initAppearanceDraft(settings app.SettingsView) {
	r.lookTheme = settings.Theme
	if r.lookTheme == "" {
		r.lookTheme = "system"
	}
	r.lookMaterial = normalizeMaterialForOS(runtime.GOOS, settings.Material)
	r.lookOpacity = clampMaterialOpacity(settings.MaterialOpacity)
	r.lookOpacityF = float64(r.lookOpacity)
	r.lookWinTranslucency = clampWindowTranslucency(settings.WindowTranslucency)
	r.lookWinTranslucencyF = float64(r.lookWinTranslucency)
	r.lookWinInit = true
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
		r.lookMaterial = normalizeMaterialForOS(runtime.GOOS, snap.Settings.Material)
	}
	if r.lookOpacity <= 0 {
		r.lookOpacity = clampMaterialOpacity(snap.Settings.MaterialOpacity)
		r.lookOpacityF = float64(r.lookOpacity)
	} else if r.lookOpacityF < float64(store.MinMaterialOpacity) || r.lookOpacityF > float64(store.MaxMaterialOpacity) {
		r.lookOpacityF = float64(r.lookOpacity)
	}
	if !r.lookWinInit {
		r.lookWinTranslucency = clampWindowTranslucency(snap.Settings.WindowTranslucency)
		r.lookWinTranslucencyF = float64(r.lookWinTranslucency)
		r.lookWinInit = true
	} else if r.lookWinTranslucencyF < float64(store.MinWindowTranslucency) || r.lookWinTranslucencyF > float64(store.MaxWindowTranslucency) {
		r.lookWinTranslucencyF = float64(r.lookWinTranslucency)
	}
	if r.lookAccent == "" {
		r.lookAccent = snap.Settings.Accent
		if r.lookAccent == "" {
			r.lookAccent = "system"
		}
	}
	r.flushDueLookSave(c)

	t := c.Theme()
	accentInk := accentForeground(t)
	_, height := c.Size()
	maxHeight := height - 76
	if r.renderingPopup {
		maxHeight = r.popupLayoutHeight - 32
	}
	selectedMat := normalizeMaterialForOS(runtime.GOOS, r.lookMaterial)
	materialEnabled := selectedMat != "none"

	r.popover(c, r.lookAnchor, &r.lookOpen, func() {
		r.vScroll(c).Width(272).MaxHeight(maxHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				// 顶部标题栏（实时切换自动生效，无冗余“完成”按钮）
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(24, 24).Radius(7).Center().Background(t.Accent.Alpha(0.14)).Children(func() {
						ui.Icon(c, lucide.Palette()).Size(14, 14).TextColor(accentInk)
					})
					ui.Text(c, tr(c, "个性化外观")).Bold().FontSize(14.5)
					ui.Spacer(c)
					pillBadge(c, "实时生效", accentInk)
				})

				// 1. 主题模式
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, tr(c, "主题模式")).Bold().FontSize(11.5).TextColor(t.TextMuted)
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
							card := ui.ButtonBase(c).Label(tr(c, mode.label)).Grow(1).Basis(0).Height(34).Radius(8).Center()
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
									txt := ui.Text(c, tr(c, mode.label)).FontSize(12).SingleLine().TextColor(ink)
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
						ui.Text(c, tr(c, "窗口材质")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						if plat := materialPlatformLabel(runtime.GOOS); plat != "" {
							ui.Text(c, plat).FontSize(10.5).TextColor(t.TextMuted)
						}
					})
					for rowStart := 0; rowStart < len(materials); rowStart += 2 {
						ui.Row(c).FillWidth().Gap(6).Children(func() {
							for _, opt := range materials[rowStart:min(rowStart+2, len(materials))] {
								active := selectedMat == opt.value
								card := ui.ButtonBase(c).Label(tr(c, opt.title)).Grow(1).Basis(0).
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
											title := ui.Text(c, tr(c, opt.title)).FontSize(12).SingleLine()
											if active {
												title.Bold().TextColor(accentInk)
											}
											ui.Spacer(c)
											if active {
												ui.Icon(c, lucide.Check()).Size(12, 12).TextColor(accentInk)
											}
										})
										ui.Text(c, tr(c, opt.subtitle)).FontSize(10).TextColor(t.TextMuted).SingleLine()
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

				// 3. 整窗通透度 + 应用内控件通透度双滑块
				ui.Column(c).FillWidth().Padding(8, 10).Radius(9).
					Background(t.SurfaceHover.Alpha(0.34)).Border(1, t.Border.Alpha(0.65)).Gap(6).Children(func() {
					// 3a. 整个应用窗口通透度（纯色与材质模式下均生效）
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AppWindow()).Size(12.5, 12.5).TextColor(accentInk)
						ui.Text(c, tr(c, "窗口通透度")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						if r.lookWinTranslucency != store.DefaultWindowTranslucency {
							resetWinBtn := ui.ButtonBase(c).Label(tr(c, "重置窗口通透度")).Height(18).Padding(0, 6).Radius(4).
								Background(t.SurfaceHover).Center()
							resetWinBtn.Children(func() {
								ui.Text(c, tr(c, "默认")).FontSize(10).TextColor(t.TextMuted)
							})
							if resetWinBtn.Clicked() {
								r.lookWinTranslucency = store.DefaultWindowTranslucency
								r.lookWinTranslucencyF = float64(r.lookWinTranslucency)
								r.saveLook()
							}
						}
						ui.Text(c, fmt.Sprintf("%d%%", r.lookWinTranslucency)).Bold().FontSize(11.5).
							FontFeatures("tnum").TextColor(accentInk)
					})
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "不透")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						winSlider := ui.Slider(c, &r.lookWinTranslucencyF, store.MinWindowTranslucency, store.MaxWindowTranslucency).
							Step(1).Grow(1).Basis(0).Label("窗口通透度")
						ui.Text(c, tr(c, "通透")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						nextWin := clampWindowTranslucency(int(math.Round(r.lookWinTranslucencyF)))
						if winSlider.Changed() || nextWin != r.lookWinTranslucency {
							r.lookWinTranslucency = nextWin
							r.lookWinTranslucencyF = float64(nextWin)
							r.queueLookSave(c)
						}
					})

					ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.5))

					// 3b. 应用内控件/面板通透度（有窗口材质时生效）
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						iconInk := t.TextMuted
						if materialEnabled {
							iconInk = accentInk
						}
						ui.Icon(c, lucide.Droplets()).Size(12.5, 12.5).TextColor(iconInk)
						ui.Text(c, tr(c, "控件通透度")).Bold().FontSize(11.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						if materialEnabled {
							if r.lookOpacity != store.DefaultMaterialOpacity {
								resetBtn := ui.ButtonBase(c).Label(tr(c, "重置通透度")).Height(18).Padding(0, 6).Radius(4).
									Background(t.SurfaceHover).Center()
								resetBtn.Children(func() {
									ui.Text(c, tr(c, "默认")).FontSize(10).TextColor(t.TextMuted)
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
							ui.Text(c, tr(c, "纯色下不可用")).FontSize(10.5).TextColor(t.TextMuted)
						}
					})
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "沉稳")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						slider := ui.Slider(c, &r.lookOpacityF, store.MinMaterialOpacity, store.MaxMaterialOpacity).
							Step(1).Grow(1).Basis(0).Label("材质通透度").Disabled(!materialEnabled)
						ui.Text(c, tr(c, "通透")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
						nextOpacity := clampMaterialOpacity(int(math.Round(r.lookOpacityF)))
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
						ui.Text(c, tr(c, "强调色")).Bold().FontSize(11.5).TextColor(t.TextMuted)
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
								txt := ui.Text(c, tr(c, "跟随系统")).FontSize(10.5).SingleLine().TextColor(sysInk)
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
								b := ui.ButtonBase(c).Label(color.name).Tooltip(tr(c, color.name)).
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
		r.lookSaving = r.svc.SaveAppearanceFull(
			r.lookTheme, r.lookMaterial, r.lookAccent,
			clampMaterialOpacity(r.lookOpacity), clampWindowTranslucency(r.lookWinTranslucency),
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
	r.lookSaving = r.svc.SaveAppearanceFull(
		r.lookTheme, r.lookMaterial, r.lookAccent,
		clampMaterialOpacity(r.lookOpacity), clampWindowTranslucency(r.lookWinTranslucency),
	)
}

func (r *Root) flushLookSaveImmediate() {
	if !r.lookSaveDirty {
		return
	}
	r.lookSaveAfter = time.Time{}
	if r.lookSaving == nil {
		r.lookSaveDirty = false
		r.lookSaving = r.svc.SaveAppearanceFull(
			r.lookTheme, r.lookMaterial, r.lookAccent,
			clampMaterialOpacity(r.lookOpacity), clampWindowTranslucency(r.lookWinTranslucency),
		)
	}
}

func (r *Root) pageHeader(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	browser := r.cur == PageNodes || r.cur == PageConnections
	compact := w < 1100
	header := ui.Column(c).FillWidth().Shrink(0).Gap(5).Label("页面标题栏")
	if browser {
		header.Height(browserHeaderHeight(w))
	} else if r.cur == PageGroups || r.cur == PageSettings {
		header.Height(56)
	}
	header.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, routeLabel(c, r.cur)).Bold().FontSize(t.Rem(1.5)).SingleLine().Shrink(0)
			switch r.cur {
			case PageConnections:
				ui.Text(c, fmt.Sprintf(tr(c, "共 %d 条连接"), len(r.connections.rows))).FontSize(12).TextColor(t.TextMuted)
			case PageNodes:
				ui.Text(c, tr(c, countLabel(len(r.visibleProfilesForNodes(snap)), len(snap.Profiles)))).FontSize(12).TextColor(t.TextMuted).SingleLine()
			case PageSources:
				enabledCnt := 0
				for _, s := range snap.Sources {
					if s.Enabled {
						enabledCnt++
					}
				}
				ui.Text(c, fmt.Sprintf(tr(c, "共 %d 个订阅 · %d 个已启用"), len(snap.Sources), enabledCnt)).FontSize(12).TextColor(t.TextMuted)
			case PageGroups:
				ui.Text(c, fmt.Sprintf(tr(c, "共 %d 个策略"), len(snap.Groups))).FontSize(12).TextColor(t.TextMuted)
			case PageRules:
				ui.Text(c, fmt.Sprintf(tr(c, "共 %d 条规则"), len(snap.Rules))).FontSize(12).TextColor(t.TextMuted)
			}
			ui.Spacer(c)
			c.Key(int(r.cur))
			if browser && !compact {
				searchW := float32(224)
				if r.cur == PageConnections {
					searchW = 240
				}
				ui.Box(c).Width(searchW).Shrink(0).Children(func() { r.browserSearch(c) })
			}
			switch r.cur {
			case PageGroups:
				if snap.Settings.ActiveGroup != "" && textButton(c, "切回单节点出站", withIcon(lucide.Server())).
					Label("使用单节点").Disabled(snap.GroupBusy).
					Tooltip(tr(c, "切回单节点直接出站")).Clicked() {
					r.svc.SetPolicy("", "", true)
				}
				if textButton(c, "新建策略", primary(), withIcon(lucide.Plus())).
					Label("新建策略组").Disabled(snap.GroupBusy).
					Tooltip(tr(c, "支持锁定固定出口国家，并配置固定节点、最低延迟、负载均衡或故障转移")).Clicked() {
					r.openNewPolicyGroup(snap)
				}
			case PageSettings:
				f := &r.settingsF
				dirty := f.isDirty(snap)
				if !dirty && !snap.SettingsSaving && !f.pending {
					pillBadge(c, "✓ 已同步", t.TextMuted)
				} else if dirty {
					pillBadge(c, "● 未保存", t.Warning)
				}
				if snap.SettingsSaving || f.pending {
					textButton(c, "保存中…", disabled(), withIcon(lucide.Save()))
				} else if prob := f.firstProblem(); prob != "" {
					textButton(c, "保存", disabled(), withIcon(lucide.Save())).Tooltip(prob)
				} else if textButton(c, "保存", primary(), withIcon(lucide.Save())).
					Tooltip(tr(c, "改模式或端口后需要重新连接才生效")).Clicked() {
					r.settingsSave()
				}
				if textButton(c, "还原", withIcon(lucide.RotateCcw())).Label("取消").
					Disabled(snap.SettingsSaving || f.pending).Clicked() {
					r.settingsCancel(snap)
				}
			case PageConnections:
				if !compact {
					r.connectionFilters(c)
				}
				pauseLabel := "暂停刷新"
				pauseIcon := lucide.Pause()
				pauseOpts := []buttonOption{}
				if r.connections.paused {
					pauseLabel = "继续刷新"
					pauseIcon = lucide.Play()
					pauseOpts = append(pauseOpts, warningTone())
				}
				pauseOpts = append(pauseOpts, withIcon(pauseIcon))
				if textButton(c, pauseLabel, pauseOpts...).Height(32).Clicked() {
					r.connections.paused = !r.connections.paused
				}
			case PageNodes:
				if r.svc.Testing() {
					if textButton(c, "取消延迟测速", warningTone(), withIcon(lucide.Square())).Clicked() {
						r.svc.CancelTest()
					}
				} else if textButton(c, "延迟测速", withIcon(lucide.Zap())).Clicked() {
					r.svc.TestAll()
				}
				running := false
				for _, test := range snap.NodeSpeeds {
					running = running || test.Running
				}
				if running {
					if textButton(c, "停止下载测速", warningTone(), withIcon(lucide.Square())).Clicked() {
						r.svc.CancelDownload()
					}
				} else {
					visible := r.visibleProfilesForNodes(snap)
					opts := []buttonOption{withIcon(lucide.Download())}
					if len(visible) == 0 {
						opts = append(opts, disabled())
					}
					if textButton(c, "下载测速", opts...).
						Tooltip(tr(c, "顺序测试当前列表节点的单连接下载速度，可随时点击停止")).Clicked() {
						if r.nodeDrawerOpen && r.selectedNode != "" {
							r.svc.TestDownload(r.selectedNode)
						} else if len(visible) == 1 {
							r.svc.TestDownload(visible[0].ID)
						} else {
							ids := make([]string, len(visible))
							for i := range visible {
								ids[i] = visible[i].ID
							}
							r.svc.TestDownloads(ids)
						}
					}
				}
				if !compact {
					inspecting := false
					for _, d := range snap.NodeDetails {
						if d.Loading {
							inspecting = true
							break
						}
					}
					if inspecting {
						if textButton(c, "停止查询", warningTone(), withIcon(lucide.Square())).Clicked() {
							r.svc.CancelNodeLookup()
						}
					} else {
						visible := r.visibleProfilesForNodes(snap)
						var missing []string
						for _, p := range visible {
							if snap.NodeDetails[p.ID].IP == "" {
								missing = append(missing, p.ID)
							}
						}
						opts := []buttonOption{withIcon(lucide.Globe())}
						if len(missing) == 0 {
							opts = append(opts, disabled())
						}
						if textButton(c, "补齐出口 IP", opts...).Label("补齐出口").
							Tooltip(tr(c, "顺序查询当前列表中尚未获取出口 IP 与国旗的节点")).Clicked() {
							r.svc.InspectNodes(missing)
						}
					}
					if textButton(c, "导入", primary(), withIcon(lucide.Plus())).Label("+ 导入").Clicked() {
						r.importOpen = true
						r.importAttempted = false
					}
				}
			case PageSources:
				anyUpdating := false
				anyEnabled := false
				for _, s := range snap.Sources {
					anyUpdating = anyUpdating || s.Updating
					anyEnabled = anyEnabled || s.Enabled
				}
				if len(snap.Sources) > 0 {
					opts := []buttonOption{withIcon(lucide.RefreshCw())}
					if anyUpdating || !anyEnabled {
						opts = append(opts, disabled())
					}
					if textButton(c, "全部更新", opts...).Clicked() {
						r.svc.RefreshAllSources()
					}
				}
				if textButton(c, "添加订阅", primary(), withIcon(lucide.Plus())).Clicked() {
					r.importOpen = true
					r.importAttempted = false
				}
			case PageRules:
				if textButton(c, "新建规则", primary(), withIcon(lucide.Plus())).Clicked() {
					r.ruleF.blankRule()
				}
			case PageLogs:
				copied := c.Now().Before(r.logCopiedUntil)
				copyLabel := "复制日志"
				copyIcon := lucide.Copy()
				if copied {
					copyLabel = "已复制"
					copyIcon = lucide.Check()
				}
				opts := []buttonOption{withIcon(copyIcon)}
				if len(r.logLines) == 0 {
					opts = append(opts, disabled())
				}
				if textButton(c, copyLabel, opts...).Clicked() {
					r.copyVisibleLogs(c)
				}
				if textButton(c, "清空", withIcon(lucide.Eraser())).Clicked() {
					r.svc.ClearLogs()
				}
				if snap.DiagnosticSaving {
					textButton(c, "正在导出…", disabled(), withIcon(lucide.FileArchive()))
				} else if textButton(c, "导出诊断包", primary(), withIcon(lucide.FileArchive())).Clicked() {
					r.svc.ExportDiagnosticsAsync()
				}
			}
		})
		if browser && compact {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() { r.browserSearch(c) })
				if r.cur == PageConnections {
					r.connectionFilters(c)
				} else if r.cur == PageNodes {
					if textButton(c, "导入", primary(), withIcon(lucide.Plus())).Label("+ 导入").Height(32).Clicked() {
						r.importOpen = true
						r.importAttempted = false
					}
				}
			})
		}
		description := tr(c, pageDescription(r.cur))
		descriptionColor := t.TextMuted
		if r.cur == PageSettings && r.settingsF.result != "" {
			description = tr(c, r.settingsF.result)
			descriptionColor = t.Success
			if snap.SettingsError != "" {
				descriptionColor = t.Danger
			}
		}
		ui.Text(c, description).TextColor(descriptionColor).FontSize(12).SingleLine().
			Tooltip(description)
	})
}

// 第二行标题栏让控件在最小窗口宽度下仍可使用。
func browserHeaderHeight(width float32) float32 {
	if width < 1100 {
		return 104
	}
	return 60
}

func (r *Root) browserSearch(c *ui.Context) {
	if r.cur == PageNodes {
		r.searchBox(c)
		return
	}
	searchInput(c, "搜索连接", &r.connections.query, "搜索目标、来源或协议")
}

func (r *Root) connectionFilters(c *ui.Context) {
	for _, mode := range []struct{ label, value string }{{"全部", ""}, {"TCP", "tcp"}, {"UDP", "udp"}} {
		opts := []buttonOption{}
		if r.connections.network == mode.value {
			opts = append(opts, tinted())
		}
		if textButton(c, mode.label, opts...).Height(32).Clicked() {
			r.connections.network = mode.value
		}
	}
}
