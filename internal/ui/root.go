// ui 包包含 vRay 的原生视图。
//
// 这里的每个函数都是一个视图：在主线程上每帧运行一次，
// 不得执行 IO 或阻塞。用户意图交由 app.Service 处理。
package ui

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/data"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/core/logs"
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
	scrollActiveUntil                   time.Time
	statusCopiedUntil                   time.Time
	quickSwitchOpen                     bool
	quickSwitchAnchor                   ui.Element
	connections                         connectionBrowser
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
	scenePickerOpen                     bool
	scenePickerID                       string
	scenePickerQuery                    string
	scenePickerAnchor                   ui.Element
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
	selectedGroup                       string
	groups                              policyBrowser
	policyEditor                        policyGroupEditor
	// 组页与编辑弹窗每帧各构建一次策略索引；索引只取决于已提交的状态，
	// 以状态版本号为键缓存后，空闲帧直接复用。
	policyIndexVer    uint64
	policyIndexCache  policyIndex
	sourceF           sourceForm
	sourceDeleting    string
	sourceRemoveNodes bool

	// search、nodeSel、importText 和日志筛选条件均为视图本地 UI 状态：
	// 输入时不会访问服务。
	search                                   string
	nodeSel                                  int
	importText                               string
	importOpen                               bool
	importName                               string
	importAttempted                          bool
	importSubmittedText, importSubmittedName string
	tunProblemOpen                           bool
	tunProblemSeen                           time.Time
	updateOpen                               bool
	legalOpen                                bool
	consentOpen                              bool
	consentSaving                            <-chan struct{}

	// 页面筛选只能收窄已配置的采集阈值。logRaw 用于在中文描述与
	// 保留的核心消息之间切换。
	logQuery       string
	logLevel       logs.Level
	logRaw         bool
	logCopiedUntil time.Time

	// 日志页的显示缓存：签名（条目数+最新一条）与过滤条件都不变时，
	// 每帧直接复用 logLines，跳过全量复制与逐行 Describe。
	logStampCount int
	logStampLast  logs.Entry
	logCacheQuery string
	logCacheLevel logs.Level
	logCacheRaw   bool
	logCacheLang  string
	logLines      []data.LogLine
	logFiltered   int
	logTotal      int

	// deleting 是等待确认删除的节点 ID；没有时为 ""。一次只处理一个，
	// 以免与另一行的确认混淆。
	deleting string

	// editF 是节点编辑对话框的状态；参见 edit.go。
	editF editForm
	// ruleF 是规则编辑器的状态；参见 rules.go。
	ruleF         ruleForm
	ruleFilter    string
	ruleSearch    string
	ruleSimTarget string
	// settingsF 是设置草稿；checks 是最近一次自检结果；configPreview 是实时配置预览弹窗状态。
	settingsF     settingsForm
	configPreview configPreviewState
	checks        []prefs.Check

	// 数据目录选择器只在工作 goroutine 中等待原生对话框，结果通过
	// dataRootResult 回到主线程，避免视图读取跨线程可变字段。
	dataRootBusy   atomic.Bool
	dataRootResult chan dataRootOutcome
	pickDirectory  func(parent *mygo.Window, current, title, button string) (string, error)
	relaunch       func()
	dataRoot       dataRootForm
}

// NewRoot 返回基于服务的根视图，初始位于首页。
func NewRoot(svc *app.Service) *Root {
	r := &Root{
		svc: svc, cur: PageHome, route: pageRoutes[PageHome].ID, nodeSel: -1, chartIndex: -1,
		consentOpen:    svc.State().Snapshot().ConsentRequired,
		dataRootResult: make(chan dataRootOutcome, 1),
		pickDirectory:  openDataDirectory,
		relaunch:       func() { mygo.App.Relaunch() },
	}
	return r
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
	r.bindRootScrollWatcher(c)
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
	r.pollDataRootOutcome()
	if r.cur == PageSettings {
		r.syncSettings(snap)
	}
	r.syncPolicyEditor(snap)
	r.consentOpen = snap.ConsentRequired
	if snap.Phase == app.PhaseFailed && snap.Problem != nil && snap.Problem.Code == "TUN_UNAVAILABLE" {
		if !r.tunProblemReported || !r.tunProblemSeen.Equal(snap.Since) {
			r.tunProblemSeen, r.tunProblemOpen = snap.Since, true
			r.tunProblemReported = true
		}
	}
	r.applyLanguage(c, snap)
	if r.cur == PageConnections {
		r.refreshConnections(c)
	} else {
		r.connections.next = time.Time{}
		r.connections.rows = nil
		r.connections.filtered = nil
	}
	if !r.sourceF.open && snap.SourceDraft != nil {
		r.svc.CloseSourceEditor()
		r.sourceF.draft.URL = ""
	}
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
				homeFitsViewport := r.cur == PageHome && w-r.sidebarWidth()-48 >= 830 && h >= 720 &&
					snap.Problem == nil && snap.Recovered == 0 && (snap.GeoReady || snap.GeoState == "ready")
				switch r.cur {
				case PageNodes, PageConnections, PageGroups, PageLogs, PageSettings:
					if r.cur == PageLogs {
						r.prepareLogs(snap)
					}
					ui.Column(c).Fill().MinHeight(0).Padding(14, 24, 10, 24).Gap(12).Children(func() {
						r.pageHeader(c, snap)
						switch r.cur {
						case PageConnections:
							r.connectionsPage(c, snap)
						case PageGroups:
							r.groupsPage(c, snap)
						case PageLogs:
							r.logsPage(c, snap)
						case PageSettings:
							r.settingsPage(c, snap)
						default:
							r.nodes(c, snap)
						}
					})
				case PageHome:
					if homeFitsViewport {
						ui.Column(c).Fill().MinHeight(0).Padding(14, 24, 14, 24).Gap(12).Children(func() {
							r.pageHeader(c, snap)
							r.home(c, snap, true)
						})
					} else {
						r.vScroll(c).Grow(1).Basis(0).FillWidth().Children(func() {
							ui.Column(c).FillWidth().Padding(16, 24).Children(func() {
								r.drawPage(c, snap)
							})
						})
					}
				default:
					r.vScroll(c).Grow(1).Basis(0).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Padding(16, 24).Children(func() {
							r.drawPage(c, snap)
						})
					})
				}
			})
		})
		r.statusBar(c, snap)
	})

	// 最后绘制，使对话框覆盖页面而不是位于其下方。
	r.quickSwitchPopover(c, snap)
	r.scenePickerPopover(c, snap)
	r.editDialog(c)
	r.nodeQRDialog(c)
	r.ruleDialog(c)
	r.policyGroupEditorDialog(c, snap)
	r.sourceDialog(c, snap)
	r.importDialog(c, snap)
	r.appearancePopover(c, snap)
	r.languagePopover(c, snap)
	r.tunProblemDialog(c, snap)
	r.updateDialog(c, snap)
	r.configPreviewDialog(c)
	r.legalDialog(c)
	r.consentDialog(c, snap)
	r.syncNativePopup(snap.Version)
}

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
				brandIcon(c, 19)
				ui.Text(c, "vRay").Bold()
			})
			ui.Spacer(c)
			if w >= 680 {
				r.titleStatusPill(c, snap, w >= 880)
			}
			r.updateTitleButton(c, snap)
			r.languageButton(c)
			r.lookAnchor = ui.ButtonBase(c).Label("外观设置").Tooltip(tr(c, "主题、材质与强调色")).Size(40, captionHeight).
				Background(ui.Transparent).Center().Children(func() {
				ui.Icon(c, lucide.Palette()).Size(17, 17).TextColor(t.TextMuted)
			})
			if r.lookAnchor.Hovered() {
				r.lookAnchor.Background(t.SurfaceHover)
			}
			if r.lookAnchor.Clicked() {
				if r.togglePopup("外观设置", &r.lookOpen) {
					r.languageOpen = false
					r.quickSwitchOpen = false
					r.scenePickerOpen = false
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
	node, hasNode := dashboardNode(snap)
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
	statusText := tr(c, phaseLabel(snap.Phase))
	if target != "" {
		statusText += " · " + target
	}

	pill := ui.ButtonBase(c).Label("顶部状态胶囊").Tooltip(tr(c, "点击返回首页仪表盘")).
		Height(24).Padding(0, 10).Margin(0, 6).Radius(12).
		Background(t.Surface).Border(1, t.Border)
	if pill.Hovered() {
		pill.Background(t.SurfaceHover)
	}
	pill.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(3.5).Background(dotColor)
			if snap.Settings.RoutingMode != "direct" && info.Country != "" {
				countryFlag(c, info.Country, 16, 11)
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
		ui.Icon(c, captionGlyphs[glyph]).Size(15, 15).TextColor(ink)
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
				entryText := fmt.Sprintf("127.0.0.1:%d (%s)", port, tr(c, modeLabel(snap.Mode)))
				if snap.Mode == "tun" {
					entryText = "TUN (utun7)"
				}
				proxyBtn := ui.ButtonBase(c).Label("状态栏复制代理地址").
					Tooltip(tr(c, "点击复制本地代理地址")).
					Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
				if proxyBtn.Hovered() && snap.Mode != "tun" {
					proxyBtn.Background(t.SurfaceHover)
				}
				proxyBtn.Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, entryText).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
						if snap.Mode != "tun" && port > 0 {
							tag := tr(c, "[复制]")
							if copied {
								tag = tr(c, "[已复制]")
							}
							ui.Text(c, tag).FontSize(10.5).SingleLine().TextColor(accentForeground(t))
						}
					})
				})
				if proxyBtn.Clicked() && snap.Mode != "tun" && port > 0 {
					c.WriteClipboard(fmt.Sprintf("127.0.0.1:%d", port))
					r.statusCopiedUntil = c.Now().Add(2 * time.Second)
				}

				if w >= 860 {
					ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
					geoStatus := tr(c, "Geo 未就绪")
					if snap.GeoReady {
						geoStatus = tr(c, "GeoIP / GeoSite 已就绪")
					} else if snap.GeoState == "downloading" {
						geoStatus = tr(c, "Geo 下载中")
					}
					ui.Text(c, geoStatus).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
				}

				ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
				devBtn := ui.ButtonBase(c).Label("状态栏开发者网络").
					Tooltip(tr(c, "点击配置开发者网络放行")).
					Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
				if devBtn.Hovered() {
					devBtn.Background(t.SurfaceHover)
				}
				devBtn.Children(func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "开发者网络：")).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
						stateText, ink := tr(c, "已放行"), t.Success
						if !snap.Settings.DevNet.Enabled {
							stateText, ink = tr(c, "已关闭"), t.TextMuted
						}
						ui.Text(c, stateText).FontSize(10.5).Bold().SingleLine().TextColor(ink)
					})
				})
				if devBtn.Clicked() {
					r.cur, r.route = PageSettings, pageRoutes[PageSettings].ID
					r.settingsF.tab = "devnet"
					r.settingsF.search = ""
				}

				if w >= 940 {
					ui.Text(c, "·").FontSize(10.5).TextColor(t.TextMuted)
					procBtn := ui.ButtonBase(c).Label("状态栏进程追踪").
						Tooltip(tr(c, "点击前往连接页查看进程追踪")).
						Height(22).Padding(0, 6).Radius(5).Background(ui.Transparent)
					if procBtn.Hovered() {
						procBtn.Background(t.SurfaceHover)
					}
					procBtn.Children(func() {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Text(c, tr(c, "进程追踪：")).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
							stateText, ink := tr(c, "未开启"), t.TextMuted
							if snap.Settings.TrackProcesses {
								stateText, ink = tr(c, "已开启"), t.Success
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
						mem := fmt.Sprintf("%s · Go %s", transferLabel(int64(ws)), transferLabel(int64(snap.Dashboard.Memory.HeapAllocBytes)))
						ui.Text(c, mem).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
					}
				}
			})
		})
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
			n = len(r.connections.rows)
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
			return tr(c, "实时连接")
		}
	}
	return tr(c, route.Label)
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
					ui.Text(c, tr(c, "导航菜单")).FontSize(10.5).TextColor(t.TextMuted).Grow(1)
				}
				name, glyph := "折叠导航栏", "panel-left-close"
				if r.navCollapsed {
					name, glyph = "展开导航栏", "panel-left-open"
				}
				toggle := ui.ButtonBase(c).Label(name).Tooltip(tr(c, name)).Size(32, 28).Center().
					Radius(8).Background(ui.Transparent).Expanded(!r.navCollapsed).Children(func() {
					ui.Icon(c, lucideSVG(glyph)).Size(16, 16).TextColor(t.TextMuted)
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
			r.vScroll(c).Grow(1).Basis(0).FillWidth().Children(func() {
				ui.Column(c).Label("主导航").FillWidth().Gap(10).FocusGroup(ui.Vertical).Children(func() {
					groupTitles := [2]string{"连接与分流", "观测与系统"}
					for grp := range 2 {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							if !r.navCollapsed {
								ui.Row(c).FillWidth().Padding(0, 8, 3, 8).Children(func() {
									ui.Text(c, tr(c, groupTitles[grp])).FontSize(10.5).TextColor(t.TextMuted)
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
									ink, iconInk, bg = t.Text, accentForeground(t), t.Accent.Alpha(0.14)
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
										ui.Icon(c, lucideSVG(route.Icon)).Size(16, 16).TextColor(iconInk)
										return
									}
									ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
										ui.Icon(c, lucideSVG(route.Icon)).Size(15, 15).TextColor(iconInk)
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
					brandIcon(c, 18)
				})
			} else {
				ui.Column(c).FillWidth().Padding(8, 9).Gap(4).Radius(10).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.75)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "代理方式")).FontSize(10.5).TextColor(t.TextMuted)
						ui.Spacer(c)
						ui.Text(c, tr(c, modeLabel(snap.Mode))).FontSize(10.5).Bold().SingleLine()
					})
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "监听入口")).FontSize(10.5).TextColor(t.TextMuted)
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

func (r *Root) sidebarWidth() float32 {
	if r.navCollapsed {
		return 64
	}
	return 176
}

// drawPage 绘制当前页面的内容。
func (r *Root) drawPage(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(t.Space(4)).Children(func() {
		r.pageHeader(c, snap)
		switch r.cur {
		case PageHome:
			r.home(c, snap, false)
		case PageNodes:
			r.nodes(c, snap)
		case PageConnections:
			r.connectionsPage(c, snap)
		case PageSources:
			r.sources(c, snap)
		case PageRules:
			r.rulesPage(c, snap)
		case PageSettings:
			r.settingsPage(c, snap)
		case PageLogs:
			r.logsPage(c, snap)
		case PageGroups:
			r.groupsPage(c, snap)
		}
	})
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
			ui.Text(c, tr(c, "地理数据就绪")).TextColor(t.TextMuted).FontSize(t.Rem(0.8))
		}
	case "downloading":
		ui.Text(c, tr(c, "正在下载规则库  ")+bytesLabel(snap.GeoDone, snap.GeoTotal)).
			TextColor(t.TextMuted).FontSize(t.Rem(0.8))
	case "failed":
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, snap.GeoError).TextColor(t.Warning).FontSize(t.Rem(0.8))
			if textButton(c, "重试").Clicked() {
				r.svc.RetryGeo()
			}
		})
	default:
		if !snap.GeoReady {
			ui.Text(c, tr(c, "规则库未就绪：geoip/geosite 规则暂不可用")).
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

// activeName 返回所选节点的显示名称（如有）。
func activeName(snap app.Snapshot) string {
	for _, p := range snap.Profiles {
		if p.ID == snap.Active {
			return p.Name
		}
	}
	if len(snap.Profiles) == 1 {
		return snap.Profiles[0].Name
	}
	return ""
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
