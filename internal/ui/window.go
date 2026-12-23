package ui

import (
	"fmt"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/home"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// titlebar 包含品牌、跨页面常驻状态与实时网速胶囊、更新入口、语言切换、外观选择器和窗口控件。
func (r *Root) titlebar(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	// 按钮延伸到窗口右上角，与系统标题栏按钮一致，因此这一行只在左侧留白，
	// 按钮高度等于整个标题栏。
	ui.Row(c).
		Height(captionHeight).
		FillWidth().
		Padding(0, 0).
		AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border.Alpha(0.65)).
		DragWindow().
		Children(func() {
			ui.Row(c).Padding(0, t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				widget.Brand(c, 19)
				ui.Text(c, "vRay").Bold()
			})
			ui.Spacer(c)
			if w >= 680 {
				r.titleStatusPill(c, snap, w >= 880)
			}
			r.updateTitleButton(c, snap)
			r.languageButton(c)
			r.lookAnchor = ui.ButtonBase(c).Label("外观设置").Tooltip(widget.Tr(c, "主题、材质与强调色")).Size(40, captionHeight).
				Background(ui.Transparent).Center().Children(func() {
				ui.Icon(c, lucide.Palette()).Size(17, 17).TextColor(t.TextMuted)
			})
			if r.lookAnchor.Hovered() {
				r.lookAnchor.Background(t.SurfaceHover)
			}
			if r.lookAnchor.Clicked() {
				if r.togglePopup("外观设置", &r.lookOpen) {
					r.languageOpen = false
					r.home.QuickSwitchOpen = false
					r.rules.ScenePickerOpen = false
					r.initAppearanceDraft(r.svc.State().Snapshot().Settings)
				} else {
					r.flushLookSaveImmediate()
				}
			}
			r.windowButtons(c, snap)
		})
}

func (r *Root) titleStatusPill(c *ui.Context, snap app.Snapshot, showRates bool) {
	t := c.Theme()
	node, hasNode := home.DashboardNode(snap)
	info := snap.NodeDetails[node.ID]
	groupName := ""
	for _, g := range snap.Groups {
		if g.ID == snap.Settings.ActiveGroup {
			groupName = g.Name
			break
		}
	}
	dotColor := t.TextMuted.Alpha(0.6)
	if snap.Phase == app.PhaseConnected {
		dotColor = t.Success
	} else if snap.Phase == app.PhaseConnecting {
		dotColor = t.Accent
	} else if snap.Phase == app.PhaseFailed {
		dotColor = t.Danger
	}
	target := node.Name
	if groupName != "" {
		if hasNode && node.Name != "" {
			target = groupName + " · " + node.Name
		} else {
			target = groupName
		}
	}
	statusText := widget.Tr(c, phaseLabel(snap.Phase))
	if target != "" {
		statusText += " · " + target
	}

	pill := ui.ButtonBase(c).Label("顶部状态胶囊").Tooltip(widget.Tr(c, "点击返回首页仪表盘")).
		Height(24).Padding(0, 10).Margin(0, 6).Radius(12).
		Background(t.Surface).Border(1, t.Border)
	if pill.Hovered() {
		pill.Background(t.SurfaceHover)
	}
	pill.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(3.5).Background(dotColor)
			if snap.Settings.RoutingMode != "direct" && info.Country != "" {
				regions.Flag(c, info.Country, 16, 11)
			}
			ui.Text(c, statusText).FontSize(11).SingleLine().MaxWidth(210).TextColor(t.TextMuted)
			if showRates && snap.Phase == app.PhaseConnected {
				ui.Box(c).Width(1).Height(12).Background(t.Border)
				ui.Text(c, "↓ "+rateLabel(snap.Traffic.DownBps)).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
				ui.Text(c, "↑ "+rateLabel(snap.Traffic.UpBps)).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
			}
		})
	})
	if pill.Clicked() {
		r.cur, r.route = PageHome, pageRoutes[PageHome].ID
	}
}

// windowButtons 绘制最小化、最大化或还原，以及关闭按钮。
//
// 图标使用 ui.SVG 而非文本：Unicode 方框绘制字符有各自的字重和基线，
// 导致三者始终无法对齐，也无法匹配 Windows 绘制的细一像素线条。参见 captions.go。
//
// snap 由 titlebar 传入：Snapshot 是全量深拷贝，每帧为读一个布尔再做一次
// 会让重绘成本翻倍。
func (r *Root) windowButtons(c *ui.Context, snap app.Snapshot) {
	if r.win == nil {
		return
	}

	if r.captionButton(c, "minimise", "最小化", false) {
		r.win.Minimize()
	}

	glyph, name := "maximise", "最大化"
	if r.win.IsMaximized() {
		glyph, name = "restore", "还原"
	}
	if r.captionButton(c, glyph, name, false) {
		r.win.ToggleMaximize()
	}

	// 关闭是唯一在悬停时变红的按钮，与 Windows 的行为一致：
	// 它执行破坏性操作，用户也期待这一警示。
	if r.captionButton(c, "close", "关闭", true) {
		if snap.ConsentRequired {
			mygo.App.Quit()
		} else {
			r.win.Close()
		}
	}
}

// captionButton 的尺寸取自 Windows 自带的标题栏按钮：宽 46，
// 高度等于整个标题栏，无圆角，因此悬停填充是直达窗口边缘的
// 普通矩形。
const (
	captionWidth  = 46
	captionHeight = 36
)

// captionButton 是一个标题栏按钮：包含图标、供辅助技术读取的名称、
// 悬停填充，关闭按钮还使用红色填充。
func (r *Root) captionButton(c *ui.Context, glyph, name string, destructive bool) bool {
	t := c.Theme()
	btn := ui.ButtonBase(c).
		Label(name).
		Width(captionWidth).
		Height(captionHeight).
		Background(ui.Color{})

	clicked := false
	btn.Children(func() {
		clicked = btn.Clicked()
		ink := t.Text
		if btn.Hovered() && destructive {
			ink = ui.RGB(255, 255, 255)
		}
		ui.Icon(c, widget.Caption(glyph)).Size(15, 15).TextColor(ink)
	})

	switch {
	case btn.Hovered() && destructive:
		btn.Background(closeHover)
	case btn.Hovered():
		btn.Background(t.SurfaceHover)
	}
	return clicked
}

// closeHover 是 Windows 关闭按钮背后的红色。它固定不变而不是
// 取自主题，因为在浅色和深色模式下都必须传达“破坏性”，
// 而主题中没有对应颜色。
var closeHover = ui.RGB(196, 43, 28)

const statusBarHeight = 28

// statusBar 绘制底部技术状态栏：监听入口复制、Geo 状态、开发者网络与进程追踪快捷跳转、内核版本与内存占用。
func (r *Root) statusBar(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	copied := c.Now().Before(r.statusCopiedUntil)
	port := snap.Settings.MixedPort

	ui.Row(c).Label("底部状态栏").FillWidth().Height(statusBarHeight).Shrink(0).
		Padding(0, 14).AlignItems(ui.Center).
		Background(t.Surface.Alpha(0.72)).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.65)).
		Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				entryText := fmt.Sprintf("127.0.0.1:%d (%s)", port, widget.Tr(c, modeLabel(snap.Mode)))
				if snap.Mode == "tun" {
					entryText = "TUN (utun7)"
				}
				proxyBtn := ui.ButtonBase(c).Label("状态栏复制代理地址").
					Tooltip(widget.Tr(c, "点击复制本地代理地址")).
					Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
				if proxyBtn.Hovered() && snap.Mode != "tun" {
					proxyBtn.Background(t.SurfaceHover)
				}
				proxyBtn.Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, entryText).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
						if snap.Mode != "tun" && port > 0 {
							tag := widget.Tr(c, "[复制]")
							if copied {
								tag = widget.Tr(c, "[已复制]")
							}
							ui.Text(c, tag).FontSize(10.5).SingleLine().TextColor(widget.AccentForeground(t))
						}
					})
				})
				if proxyBtn.Clicked() && snap.Mode != "tun" && port > 0 {
					c.WriteClipboard(fmt.Sprintf("127.0.0.1:%d", port))
					r.statusCopiedUntil = c.Now().Add(2 * time.Second)
				}

				if w >= 860 {
					ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
					geoStatus := widget.Tr(c, "Geo 未就绪")
					if snap.GeoReady {
						geoStatus = widget.Tr(c, "GeoIP / GeoSite 已就绪")
					} else if snap.GeoState == "downloading" {
						geoStatus = widget.Tr(c, "Geo 下载中")
					}
					ui.Text(c, geoStatus).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
				}

				ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
				devBtn := ui.ButtonBase(c).Label("状态栏开发者网络").
					Tooltip(widget.Tr(c, "点击配置开发者网络放行")).
					Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
				if devBtn.Hovered() {
					devBtn.Background(t.SurfaceHover)
				}
				devBtn.Children(func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "开发者网络：")).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
						stateText, ink := widget.Tr(c, "已放行"), t.Success
						if !snap.Settings.DevNet.Enabled {
							stateText, ink = widget.Tr(c, "已关闭"), t.TextMuted
						}
						ui.Text(c, stateText).FontSize(10.5).Bold().SingleLine().TextColor(ink)
					})
				})
				if devBtn.Clicked() {
					r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
					r.settingsF.Tab = "devnet"
					r.settingsF.Search = ""
				}

				if w >= 940 {
					ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
					procBtn := ui.ButtonBase(c).Label("状态栏进程追踪").
						Tooltip(widget.Tr(c, "点击前往连接页查看进程追踪")).
						Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
					if procBtn.Hovered() {
						procBtn.Background(t.SurfaceHover)
					}
					procBtn.Children(func() {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Text(c, widget.Tr(c, "进程追踪：")).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
							stateText, ink := widget.Tr(c, "未开启"), t.TextMuted
							if snap.Settings.TrackProcesses {
								stateText, ink = widget.Tr(c, "已开启"), t.Success
							}
							ui.Text(c, stateText).FontSize(10.5).Bold().SingleLine().TextColor(ink)
						})
					})
					if procBtn.Clicked() {
						r.cur, r.route = PageConnections, pageRoutes[PageConnections].ID
					}
				}
			})

			ui.Spacer(c)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				coreVer := snap.CoreVer
				if coreVer == "" {
					coreVer = "core"
				}
				ui.Text(c, "Xray "+coreVer).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
				if w >= 780 && !snap.Dashboard.At.IsZero() {
					ws := snap.Dashboard.Memory.PrivateWorkingSetBytes
					if ws == 0 {
						ws = snap.Dashboard.Memory.WorkingSetBytes
					}
					if ws > 0 {
						ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
						mem := fmt.Sprintf("%s · Go %s", widget.TransferLabel(int64(ws)), widget.TransferLabel(int64(snap.Dashboard.Memory.HeapAllocBytes)))
						ui.Text(c, mem).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
					}
				}
			})
		})
}

func (r *Root) languageButton(c *ui.Context) {
	t := c.Theme()
	r.languageAnchor = ui.ButtonBase(c).Label("切换语言").Tooltip(widget.Tr(c, "切换语言")).
		Size(40, captionHeight).Background(ui.Transparent).Center().Children(func() {
		ui.Icon(c, lucide.Languages()).Size(17, 17).TextColor(t.TextMuted)
	})
	if r.languageAnchor.Hovered() {
		r.languageAnchor.Background(t.SurfaceHover)
	}
	if r.languageAnchor.Clicked() {
		if r.togglePopup("语言设置", &r.languageOpen) {
			r.lookOpen = false
			r.home.QuickSwitchOpen = false
		}
	}
}

func (r *Root) activeLanguage(snap app.Snapshot) string {
	if r.pendingLanguage != "" {
		return r.pendingLanguage
	}
	if snap.Settings.Language != "" {
		return snap.Settings.Language
	}
	return "zh-Hans"
}

func (r *Root) languagePopover(c *ui.Context, snap app.Snapshot) {
	if !r.languageOpen {
		return
	}
	t := c.Theme()
	current := r.activeLanguage(snap)
	r.popover(c, r.languageAnchor, &r.languageOpen, func() {
		ui.Column(c).FillWidth().Gap(4).Label("语言菜单列表").Children(func() {
			ui.Row(c).FillWidth().Padding(2, 6, 4, 6).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Languages()).Size(13.5, 13.5).TextColor(t.TextMuted)
				ui.Text(c, widget.Tr(c, "界面语言")).Bold().FontSize(11.5).TextColor(t.TextMuted)
			})
			for _, language := range []struct{ code, flag, name string }{
				{code: "zh-Hans", flag: "cn", name: "简体中文"},
				{code: "zh-Hant", flag: "hk", name: "繁體中文"},
				{code: "en", flag: "us", name: "English"},
			} {
				active := current == language.code
				item := ui.ButtonBase(c).Label(language.name).FillWidth().Height(34).
					Padding(0, 10).Radius(8)
				bg := ui.Transparent
				if active {
					bg = t.Accent.Alpha(0.14)
				} else if item.Pressed() {
					bg = t.SurfacePressed
				} else if item.Hovered() {
					bg = t.SurfaceHover
				}
				item.Background(bg)
				if active {
					item.Border(1, t.Accent.Alpha(0.38))
				}
				item.Children(func() {
					ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
						regions.Flag(c, language.flag, 18, 13)
						// 语言选项始终展示各语种原生自称（Autonym），不随当前界面语言二次翻译。
						txt := ui.Text(c, language.name).FontSize(13).SingleLine().Grow(1).Basis(0)
						if active {
							txt.Bold().TextColor(widget.AccentForeground(t))
							ui.Icon(c, lucide.Check()).Size(14, 14).TextColor(widget.AccentForeground(t)).Shrink(0)
						}
					})
				})
				if item.Clicked() {
					r.pendingLanguage = language.code
					widget.SetLanguage(c, language.code)
					r.languageSaving = r.svc.SaveLanguage(language.code)
					r.languageOpen = false
					if r.win != nil {
						r.win.Invalidate()
					}
				}
			}
		})
	})
}

func (r *Root) applyLanguage(c *ui.Context, snap app.Snapshot) {
	if r.languageSaving != nil {
		select {
		case <-r.languageSaving:
			r.languageSaving = nil
			latest := r.svc.State().Snapshot().Settings.Language
			if latest == r.pendingLanguage || latest != "" {
				snap.Settings.Language = latest
				r.pendingLanguage = ""
			}
		default:
			c.Invalidate()
		}
	} else if r.pendingLanguage != "" && snap.Settings.Language == r.pendingLanguage {
		r.pendingLanguage = ""
	}
	language := r.activeLanguage(snap)
	widget.SetLanguage(c, language)
	if r.win != nil && r.appliedLanguage != language {
		r.appliedLanguage = language
		mygo.App.SetLocale(language)
	}
}
