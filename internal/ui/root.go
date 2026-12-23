// ui 包包含 vRay 的原生视图。
//
// 这里的每个函数都是一个视图：在主线程上每帧运行一次，
// 不得执行 IO 或阻塞。用户意图交由 app.Service 处理。
package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/connview"
	"github.com/sbgayhub/vray/internal/ui/logview"
	"github.com/sbgayhub/vray/internal/ui/policies"
	"github.com/sbgayhub/vray/internal/ui/rules"
	"github.com/sbgayhub/vray/internal/ui/settings"
	"github.com/sbgayhub/vray/internal/ui/sources"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Page 是侧边栏中的一项。
type Page int

// 主窗口页面，按侧边栏顺序排列。
const (
	PageHome Page = iota
	PageNodes
	PageGroups
	PageSources
	PageRules
	PageConnections
	PageLogs
	PageSettings
)

// pageRoutes 将页面映射到其侧边栏 ID、图标和标签。
var pageRoutes = []struct {
	ID    string
	Icon  string
	Label string
	Group int
}{
	{"home", "house", "首页", 0},
	{"nodes", "server", "节点", 0},
	{"groups", "layers", "策略", 0},
	{"sources", "download", "订阅", 0},
	{"rules", "git-branch", "规则", 0},
	{"connections", "network", "连接", 1},
	{"logs", "scroll-text", "日志", 1},
	{"settings", "settings", "设置", 1},
}

// Root 表示整个窗口：标题栏、侧边栏和当前页面。
type Root struct {
	languageOpen                        bool
	languageAnchor                      ui.Element
	languageSaving                      <-chan struct{}
	pendingLanguage                     string
	appliedLanguage                     string
	popupClosedKind                     string
	popupClosedAt                       time.Time
	scroll                              widget.Scroller
	statusCopiedUntil                   time.Time
	quickSwitchOpen                     bool
	quickSwitchAnchor                   ui.Element
	connections                         connview.Page
	win                                 *mygo.Window
	svc                                 *app.Service
	cur                                 Page
	route                               string
	appearance                          string
	material                            string
	materialVisible                     bool
	popupHost                           *nativePopup
	renderingPopup                      bool
	popupLayoutHeight                   float32
	lookOpen                            bool
	lookTheme, lookMaterial, lookAccent string
	lookOpacity                         int
	lookOpacityF                        float64
	lookSaveDirty                       bool
	lookSaveAfter                       time.Time
	lookAnchor                          ui.Element
	lookSaving                          <-chan struct{}
	selectedNode                        string
	nodeDrawerOpen                      bool
	nodeSort                            string
	nodeMore                            bool
	nodeSource                          string
	nodeProtoFilter                     string
	nodeCountryFilter                   string
	nodeDedupeMsg                       string
	nodeDedupeUntil                     time.Time
	nodeQR                              nodeQRState
	nodeCollapsed                       map[string]bool
	nodeListState                       ui.ListState
	shareLinkCh                         <-chan string
	shareLinkNodeID                     string
	shareCopiedUntil                    time.Time
	chartIndex                          int
	homeCopiedUntil                     time.Time
	homeInspectionID                    string
	tunProblemReported                  bool
	navCollapsed                        bool
	policies                            policies.Page
	sources                             sources.Page

	// search、nodeSel 和日志筛选条件均为视图本地 UI 状态：
	// 输入时不会访问服务。
	search         string
	nodeSel        int
	tunProblemOpen bool
	tunProblemSeen time.Time
	updateOpen     bool
	legalOpen      bool
	consentOpen    bool
	consentSaving  <-chan struct{}

	logPage logview.Page

	// deleting 是等待确认删除的节点 ID；没有时为 ""。一次只处理一个，
	// 以免与另一行的确认混淆。
	deleting string

	// editF 是节点编辑对话框的状态；参见 edit.go。
	editF editForm
	rules rules.Page
	// settingsF 是设置草稿；configPreview 是实时配置预览弹窗状态。
	settingsF     settings.Draft
	configPreview settings.ConfigPreview
	dataRoot      settings.DataRoot
}

// NewRoot 返回基于服务的根视图，初始位于首页。
func NewRoot(svc *app.Service) *Root {
	r := &Root{
		svc: svc, cur: PageHome, route: pageRoutes[PageHome].ID, nodeSel: -1, chartIndex: -1,
		consentOpen: svc.State().Snapshot().ConsentRequired,
		dataRoot:    settings.NewDataRoot(func() { mygo.App.Relaunch() }),
	}
	return r
}

// sourcesHost 汇集订阅页需要的弹窗、布局与导航回调。
func (r *Root) sourcesHost() sources.Host {
	return sources.Host{
		Modal:          r.modal,
		RenderingPopup: r.renderingPopup,
		PopupHeight:    r.popupLayoutHeight,
		SidebarWidth:   r.sidebarWidth(),
		OpenNodesForSource: func(sourceID string) {
			r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
			r.nodeSource = sourceID
			r.nodeSel = -1
			if r.nodeCollapsed != nil {
				r.nodeCollapsed[sourceID] = false
			}
		},
	}
}

// policiesHost 汇集策略页需要的滚动容器、弹窗与导航回调。
func (r *Root) policiesHost() policies.Host {
	return policies.Host{
		Scroll:       &r.scroll,
		SidebarWidth: r.sidebarWidth(),
		Modal:        r.modal,
		OpenSources: func() {
			r.cur, r.route = PageSources, pageRoutes[PageSources].ID
		},
		OpenNode: func(id string) {
			r.selectedNode = id
			r.nodeDrawerOpen = true
			r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
			r.svc.InspectSelectedNode(id)
		},
		ButtonLabel: buttonLabel,
	}
}

// rulesHost 汇集规则页与场景出口选择器需要的滚动容器、弹窗与导航回调。
func (r *Root) rulesHost() rules.Host {
	return rules.Host{
		Scroll:         &r.scroll,
		SidebarWidth:   r.sidebarWidth(),
		RenderingPopup: r.renderingPopup,
		PopupHeight:    r.popupLayoutHeight,
		Modal:          r.modal,
		Popover:        r.popover,
		OpenDevNetSettings: func() {
			r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
			r.settingsF.Tab = "devnet"
			r.settingsF.Search = ""
		},
		OpenPolicies: func() {
			r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
		},
		CloseOtherPopovers: func() {
			r.languageOpen = false
			r.lookOpen = false
			r.quickSwitchOpen = false
		},
		BytesLabel: bytesLabel,
	}
}

// togglePopup 在切换原生 Flyout 开关时忽略刚刚因失焦自动关闭后的同按钮穿透点击，避免“点一下关掉立刻又弹开”。
func (r *Root) togglePopup(kind string, open *bool) bool {
	if !*open && r.popupClosedKind == kind && time.Since(r.popupClosedAt) < 180*time.Millisecond {
		r.popupClosedKind = ""
		return false
	}
	*open = !*open
	return *open
}

// Attach 将视图要控制的窗口交给它，供标题栏按钮使用。
func (r *Root) Attach(w *mygo.Window) {
	r.win = w
	w.OnHide(func() { r.closeNativePopup() })
}

// View 绘制一帧。
func (r *Root) View(c *ui.Context) {
	r.scroll.Watch(c)
	if r.cur == PageHome {
		c.After(time.Second)
		r.svc.RefreshDashboard()
	}
	if r.shareLinkCh != nil {
		select {
		case link := <-r.shareLinkCh:
			r.shareLinkCh = nil
			if link != "" {
				c.WriteClipboard(link)
				r.shareCopiedUntil = c.Now().Add(2 * time.Second)
			}
		default:
			c.After(30 * time.Millisecond)
		}
	}
	snap := r.svc.State().Snapshot()
	r.dataRoot.Poll()
	if r.cur == PageSettings {
		r.settingsF.Sync(snap)
	}
	r.policies.SyncEditor(snap)
	r.consentOpen = snap.ConsentRequired
	if snap.Phase == app.PhaseFailed && snap.Problem != nil && snap.Problem.Code == "TUN_UNAVAILABLE" {
		if !r.tunProblemReported || !r.tunProblemSeen.Equal(snap.Since) {
			r.tunProblemSeen, r.tunProblemOpen = snap.Since, true
			r.tunProblemReported = true
		}
	}
	r.applyLanguage(c, snap)
	if r.cur == PageConnections {
		r.connections.Refresh(c, r.svc.Connections)
	} else {
		r.connections.Clear()
	}
	r.sources.Sync(r.svc, snap)
	if r.lookSaving != nil {
		select {
		case <-r.lookSaving:
			r.lookSaving = nil
			if r.lookSaveDirty {
				r.flushDueLookSave(c)
			}
		default:
			c.Invalidate()
		}
	}
	r.flushDueLookSave(c)
	r.applyAppearance(c, snap)

	ui.Column(c).Fill().Children(func() {
		r.titlebar(c, snap)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			r.sidebar(c, snap)
			ui.Column(c).Key(int(r.cur)).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Children(func() {
				w, h := c.Size()
				homeFits := r.cur == PageHome && w-r.sidebarWidth()-48 >= 830 && h >= 720 &&
					snap.Problem == nil && snap.Recovered == 0 && (snap.GeoReady || snap.GeoState == "ready")
				switch r.cur {
				case PageNodes, PageConnections, PageGroups, PageLogs, PageSettings:
					ui.Column(c).Fill().MinHeight(0).Padding(14, 24, 10, 24).Gap(12).Children(func() {
						r.drawPage(c, snap, false)
					})
				default:
					if homeFits {
						ui.Column(c).Fill().MinHeight(0).Padding(14, 24, 14, 24).Gap(12).Children(func() {
							r.drawPage(c, snap, true)
						})
						return
					}
					r.scroll.Scroll(c).Grow(1).Basis(0).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Padding(16, 24).Children(func() {
							ui.Column(c).FillWidth().Gap(c.Theme().Space(4)).Children(func() {
								r.drawPage(c, snap, false)
							})
						})
					})
				}
			})
		})
		r.statusBar(c, snap)
	})

	// 最后绘制，使对话框覆盖页面而不是位于其下方。
	r.quickSwitchPopover(c, snap)
	r.rules.ScenePickerPopover(c, snap, r.svc, r.rulesHost())
	r.editDialog(c)
	r.nodeQRDialog(c)
	r.rules.Dialog(c, snap, r.svc, r.rulesHost())
	r.policies.EditorDialog(c, snap, r.svc, r.policiesHost())
	r.sources.SourceDialog(c, snap, r.svc, &r.scroll, r.sourcesHost())
	r.sources.ImportDialog(c, snap, r.svc, &r.scroll, r.sourcesHost())
	r.appearancePopover(c, snap)
	r.languagePopover(c, snap)
	r.tunProblemDialog(c, snap)
	r.updateDialog(c, snap)
	r.configPreview.Dialog(c, r.svc, &r.scroll, r.renderingPopup, r.popupLayoutHeight, r.modal)
	r.legalDialog(c)
	r.consentDialog(c, snap)
	r.syncNativePopup(snap.Version)
}

func (r *Root) navBadgeCount(p Page, snap app.Snapshot) (int, bool) {
	switch p {
	case PageNodes:
		return len(snap.Profiles), len(snap.Profiles) > 0
	case PageGroups:
		return len(snap.Groups), len(snap.Groups) > 0
	case PageSources:
		return len(snap.Sources), len(snap.Sources) > 0
	case PageRules:
		return len(snap.Rules), len(snap.Rules) > 0
	case PageConnections:
		n := snap.Dashboard.Connections
		if r.cur == PageConnections {
			n = r.connections.Count()
		}
		return n, n > 0
	default:
		return 0, false
	}
}

func routeLabel(c *ui.Context, p Page) string {
	route := pageRoutes[p]
	if route.ID == "connections" {
		lang := *ui.Local(c.Root(), "vray.language", func() string { return "zh-Hans" })
		if lang == "en" {
			return widget.Tr(c, "实时连接")
		}
	}
	return widget.Tr(c, route.Label)
}

// sidebar 绘制导航。
func (r *Root) sidebar(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	ui.Column(c).Label("侧边导航栏").Width(r.sidebarWidth()).Shrink(0).FillHeight().
		MinHeight(0).Padding(10, 6).Children(func() {
		ui.Column(c).Fill().MinHeight(0).Radius(16).Background(t.Surface).Border(1, t.Border).
			Padding(10, 8).Gap(8).Children(func() {
			headerRow := ui.Row(c).FillWidth().AlignItems(ui.Center)
			if r.navCollapsed {
				headerRow.Center()
			} else {
				headerRow.Padding(0, 4)
			}
			headerRow.Children(func() {
				if !r.navCollapsed {
					ui.Text(c, widget.Tr(c, "导航菜单")).FontSize(10.5).TextColor(t.TextMuted).Grow(1)
				}
				name, glyph := "折叠导航栏", "panel-left-close"
				if r.navCollapsed {
					name, glyph = "展开导航栏", "panel-left-open"
				}
				toggle := ui.ButtonBase(c).Label(name).Tooltip(widget.Tr(c, name)).Size(32, 28).Center().
					Radius(8).Background(ui.Transparent).Expanded(!r.navCollapsed).Children(func() {
					ui.Icon(c, widget.Icon(glyph)).Size(16, 16).TextColor(t.TextMuted)
				})
				if toggle.Hovered() {
					toggle.Background(t.SurfaceHover)
				}
				if toggle.Clicked() {
					r.navCollapsed = !r.navCollapsed
					c.After(time.Millisecond)
				}
			})

			active := int(r.cur)
			r.scroll.Scroll(c).Grow(1).Basis(0).FillWidth().Children(func() {
				ui.Column(c).Label("主导航").FillWidth().Gap(10).FocusGroup(ui.Vertical).Children(func() {
					groupTitles := [2]string{"连接与分流", "观测与系统"}
					for grp := range 2 {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							if !r.navCollapsed {
								ui.Row(c).FillWidth().Padding(0, 8, 3, 8).Children(func() {
									ui.Text(c, widget.Tr(c, groupTitles[grp])).FontSize(10.5).TextColor(t.TextMuted)
								})
							}
							for i, route := range pageRoutes {
								if route.Group != grp {
									continue
								}
								c.Key(route.ID)
								isActive := i == active
								ink, iconInk, bg := t.TextMuted, t.TextMuted, ui.Transparent
								if isActive {
									ink, iconInk, bg = t.Text, widget.AccentForeground(t), t.Accent.Alpha(0.14)
								}
								label := routeLabel(c, Page(i))
								btn := ui.ButtonBase(c).Label(label).Checked(isActive).
									FillWidth().Height(33).Radius(8).Background(bg)
								if r.navCollapsed {
									btn.Tooltip(label).Center()
								} else {
									btn.Padding(0, 9)
								}
								if isActive && !r.navCollapsed {
									btn.Draw(func(p *ui.Painter, box ui.Rect) {
										p.Fill(ui.Rect{X: box.X, Y: box.Y + 7, W: 3, H: max(0, box.H-14)}, t.Accent, 1.5)
									})
								}
								btn.Children(func() {
									if r.navCollapsed {
										ui.Icon(c, widget.Icon(route.Icon)).Size(16, 16).TextColor(iconInk)
										return
									}
									ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
										ui.Icon(c, widget.Icon(route.Icon)).Size(15, 15).TextColor(iconInk)
										txt := ui.Text(c, label).FontSize(12.5).SingleLine().TextColor(ink)
										if isActive {
											txt.Bold()
										}
										ui.Spacer(c)
										if cnt, ok := r.navBadgeCount(Page(i), snap); ok {
											ui.Text(c, fmt.Sprint(cnt)).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted)
										}
									})
								})
								if btn.Hovered() && !isActive {
									btn.Background(t.SurfaceHover)
								}
								if btn.Clicked() {
									r.cur, r.route = Page(i), route.ID
								}
							}
						})
					}
				})
			})

			if r.navCollapsed {
				ui.Row(c).FillWidth().Padding(6, 0).Center().Children(func() {
					widget.Brand(c, 18)
				})
			} else {
				ui.Column(c).FillWidth().Padding(8, 9).Gap(4).Radius(10).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "代理方式")).FontSize(10.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						ui.Text(c, widget.Tr(c, modeLabel(snap.Mode))).FontSize(10.5).Bold().SingleLine()
					})
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "监听入口")).FontSize(10.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						listen := fmt.Sprintf("127.0.0.1:%d", snap.Settings.MixedPort)
						if snap.Mode == "tun" {
							listen = "utun7 (TUN)"
						}
						ui.Text(c, listen).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
					})
				})
			}
		})
	})
}

func (r *Root) setTrackProcesses(enabled bool) {
	r.svc.SetTrackProcesses(enabled)
	if r.settingsF.Loaded {
		r.settingsF.TrackProcesses = enabled
	}
}

func (r *Root) sidebarWidth() float32 {
	if r.navCollapsed {
		return 64
	}
	return 176
}

// drawPage 绘制当前页面的内容。
func (r *Root) drawPage(c *ui.Context, snap app.Snapshot, fitHome bool) {
	if r.cur == PageLogs {
		r.logPage.Prepare(snap, r.svc)
	}
	r.pageHeader(c, snap)
	switch r.cur {
	case PageHome:
		r.home(c, snap, fitHome)
	case PageNodes:
		r.nodes(c, snap)
	case PageConnections:
		r.connections.View(c, snap, &r.scroll, r.setTrackProcesses, r.rules.Form.LoadRule)
	case PageSources:
		r.sources.View(c, snap, r.svc, r.sourcesHost())
	case PageRules:
		r.rules.View(c, snap, r.svc, r.rulesHost())
	case PageSettings:
		r.settingsF.Page(c, snap, r.svc, &r.scroll, r.sidebarWidth(), settings.PageHooks{
			Win:               r.win,
			DataRoot:          &r.dataRoot,
			OpenConfigPreview: func() { r.configPreview.OpenPreview(r.svc) },
			Update:            r.updateSettingsSection,
			About:             r.aboutSettingsSection,
		})
	case PageLogs:
		r.logPage.View(c, snap, r.svc, &r.scroll)
	case PageGroups:
		r.policies.View(c, snap, r.svc, r.policiesHost())
	}
}

func pageDescription(p Page) string {
	switch p {
	case PageGroups:
		return "查看订阅策略组，选择默认出站或组内节点。"
	case PageHome:
		return "连接概览，一切尽在掌握。"
	case PageNodes:
		return "选择下一站，找到适合你的连接。"
	case PageConnections:
		return "查看正在经过 vRay 的 TCP 连接与 UDP 会话。"
	case PageSources:
		return "你的节点来源，在这里统一管理。"
	case PageRules:
		return "让每一次连接，都走合适的路线。"
	case PageSettings:
		return "按你的习惯，打造舒适的使用体验。"
	case PageLogs:
		return "查看运行记录，了解连接情况。"
	default:
		return ""
	}
}

// geoLine 显示地理数据的当前状态。下载大小为 26 MB，慢速连接下可能
// 需要十分钟，若没有提示会让人以为程序卡住。
func (r *Root) geoLine(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	switch snap.GeoState {
	case "ready":
		if !snap.GeoReady {
			ui.Text(c, widget.Tr(c, "地理数据就绪")).TextColor(t.TextMuted).FontSize(t.Rem(0.8))
		}
	case "downloading":
		ui.Text(c, widget.Tr(c, "正在下载规则库  ")+bytesLabel(snap.GeoDone, snap.GeoTotal)).
			TextColor(t.TextMuted).FontSize(t.Rem(0.8))
	case "failed":
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, snap.GeoError).TextColor(t.Warning).FontSize(t.Rem(0.8))
			if widget.Button(c, "重试").Clicked() {
				r.svc.RetryGeo()
			}
		})
	default:
		if !snap.GeoReady {
			ui.Text(c, widget.Tr(c, "规则库未就绪：geoip/geosite 规则暂不可用")).
				TextColor(t.TextMuted).FontSize(t.Rem(0.8))
		}
	}
}

// bytesLabel 以 MB 显示“已下载 / 总量”；总量未知时（服务器未发送
// Content-Length）只显示已下载部分。
func bytesLabel(done, total int64) string {
	const mb = 1024 * 1024
	if total <= 0 {
		return fmt.Sprintf("%.1f MB", float64(done)/mb)
	}
	return fmt.Sprintf("%.1f / %.1f MB", float64(done)/mb, float64(total)/mb)
}

// phaseLabel 返回人类可读的阶段名称。
func phaseLabel(p app.Phase) string {
	switch p {
	case app.PhaseConnecting:
		return "连接中…"
	case app.PhaseConnected:
		return "已连接"
	case app.PhaseDisconnecting:
		return "断开中…"
	case app.PhaseFailed:
		return "连接失败"
	default:
		return "未连接"
	}
}

// buttonLabel 返回主按钮在指定阶段显示的文本。
func buttonLabel(p app.Phase) string {
	switch p {
	case app.PhaseConnecting:
		return "正在连接…"
	case app.PhaseConnected:
		return "断开连接"
	case app.PhaseDisconnecting:
		return "正在断开…"
	default:
		return "连接"
	}
}

// modeLabel 返回代理模式的名称。
func modeLabel(mode string) string {
	switch mode {
	case "tun":
		return "TUN"
	case "local-proxy", "direct":
		return "仅代理"
	default:
		return "系统代理"
	}
}

// sinceLabel 渲染连接的持续时间。
func sinceLabel(since time.Time) string {
	if since.IsZero() {
		return ""
	}
	d := time.Since(since)
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分 %d 秒", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d 时 %d 分", int(d.Hours()), int(d.Minutes())%60)
}

// rateLabel 按人们阅读速率的方式渲染每秒字节数：B/s、KB/s、
// MB/s；数值较大时带小数。
func rateLabel(bps int64) string {
	switch {
	case bps <= 0:
		return "0 B/s"
	case bps < 1024:
		return fmt.Sprintf("%d B/s", bps)
	case bps < 1024*1024:
		return fmt.Sprintf("%.1f KB/s", float64(bps)/1024)
	default:
		return fmt.Sprintf("%.2f MB/s", float64(bps)/(1024*1024))
	}
}
