package home

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"
	mc "github.com/egoist/mygo/ui/chart"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/ui/policies"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Page 收拢首页仪表盘与快捷切换弹层的本地状态。
type Page struct {
	QuickSwitchOpen   bool
	QuickSwitchAnchor ui.Element
	CopiedUntil       time.Time
	InspectionID      string
}

// Host 汇集首页仪表盘需要宿主提供的滚动容器、弹窗、导航与标签能力。
type Host struct {
	Scroll             *widget.Scroller
	SidebarWidth       float32
	TogglePopup        func(kind string, open *bool) bool
	Popover            func(*ui.Context, ui.Element, *bool, func())
	CloseOtherPopovers func()
	GeoLine            func(c *ui.Context, snap app.Snapshot)
	OpenPage           func(routeID string)
	PhaseLabel         func(app.Phase) string
	ButtonLabel        func(app.Phase) string
	ModeLabel          func(string) string
	SinceLabel         func(time.Time) string
	RateLabel          func(int64) string
}

// HasActivePopup 报告首页快捷切换弹层是否打开。
func (pg *Page) HasActivePopup() bool {
	return pg.QuickSwitchOpen
}

// ClosePopups 关闭首页快捷切换弹层的本地状态。
func (pg *Page) ClosePopups() {
	pg.QuickSwitchOpen = false
}

func homeCard(c *ui.Context, label string, height float32, content func()) ui.Element {
	card := widget.Panel(c, content).Label(label).Padding(16).Gap(10).Radius(18)
	if height > 0 {
		card.Height(height)
	} else {
		card.FillHeight()
	}
	return card
}

const homeInfoCardHeight = 150

func homeHeading(c *ui.Context, title, glyph string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(22).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, widget.Icon(glyph)).Size(14, 14).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, title)).FontSize(12).TextColor(t.TextMuted)
	})
}
func (pg *Page) homeLink(c *ui.Context, host Host, title, glyph, route string) {
	pg.homeLinkAction(c, host, title, glyph, route, nil)
}
func (pg *Page) homeLinkAction(c *ui.Context, host Host, title, glyph, route string, action func()) {
	t := c.Theme()
	ui.Row(c).Label(title + "卡片标题").FillWidth().Height(22).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, widget.Icon(glyph)).Size(14, 14).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, title)).Grow(1).FontSize(12).TextColor(t.TextMuted)
		if action != nil {
			action()
		}
		if widget.IconButton(c, widget.Action{
			Label: "打开" + title, Glyph: "arrow-up-right", Hint: "打开" + title,
		}) {
			host.OpenPage(route)
		}
	})
}
func DashboardNode(snap app.Snapshot) (app.ProfileView, bool) {
	if snap.Settings.ActiveGroup != "" {
		if exits := policies.DashboardExits(snap); len(exits.Nodes) > 0 {
			for _, p := range snap.Profiles {
				if p.ID == exits.Nodes[0].ID {
					return p, true
				}
			}
		}
		groups := map[string]appGroupRef{}
		for _, g := range snap.Groups {
			groups[g.ID] = appGroupRef{source: g.SourceID, kind: g.Type, selected: policies.Selection(g)}
		}
		root := groups[snap.Settings.ActiveGroup]
		id := snap.Settings.ActiveGroup
		for range 64 {
			if g, ok := groups[id]; ok {
				if g.kind != "select" {
					break
				}
				id = g.selected
				continue
			}
			for _, p := range snap.Profiles {
				if p.ID == id {
					return p, true
				}
			}
			break
		}
		return app.ProfileView{SourceID: root.source}, false
	}
	for _, p := range snap.Profiles {
		if p.ID == snap.Active {
			return p, true
		}
	}
	if len(snap.Profiles) == 1 {
		return snap.Profiles[0], true
	}
	return app.ProfileView{}, false
}

type appGroupRef struct{ source, kind, selected string }

func (pg *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, fit bool, host Host) {
	if exits := policies.DashboardExits(snap); len(exits.Nodes) > 0 && pg.InspectionID != exits.Nodes[0].ID {
		loading := false
		for _, info := range snap.NodeDetails {
			if info.Loading {
				loading = true
				break
			}
		}
		if !loading {
			pg.InspectionID = exits.Nodes[0].ID
			if snap.NodeDetails[pg.InspectionID].IP == "" {
				svc.InspectSelectedNode(pg.InspectionID)
			}
		}
	}
	width, _ := c.Size()
	wide := width-host.SidebarWidth-48 >= 830
	topH, ctrlH, infoH, botH := float32(172), float32(84), float32(homeInfoCardHeight), float32(124)
	if fit {
		topH, ctrlH, infoH, botH = 0, 86, 0, 0
	}
	col := ui.Column(c).FillWidth().Gap(12)
	if fit {
		col.Grow(1).Basis(0).MinHeight(0)
	}
	col.Children(func() {
		if wide {
			topRow := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch)
			if fit {
				topRow.Grow(1.38).Basis(0).MinHeight(164)
			}
			topRow.Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() { pg.connectionCard(c, snap, svc, host, topH) })
				ui.Box(c).Grow(1).Basis(0).Children(func() {
					sr := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch)
					if fit {
						sr.FillHeight()
					}
					sr.Children(func() {
						ui.Box(c).Grow(1).Basis(0).Children(func() { pg.speedCard(c, snap, true, topH, host) })
						ui.Box(c).Grow(1).Basis(0).Children(func() { pg.speedCard(c, snap, false, topH, host) })
					})
				})
			})
		} else {
			pg.connectionCard(c, snap, svc, host, topH)
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() { pg.speedCard(c, snap, true, topH, host) })
				ui.Box(c).Grow(1).Basis(0).Children(func() { pg.speedCard(c, snap, false, topH, host) })
			})
		}
		pg.homeControls(c, snap, svc, host, ctrlH)
		cards := []func(){
			func() { pg.localProxyCard(c, snap, host, infoH) },
			func() { pg.subscriptionCard(c, snap, svc, host, infoH) },
			func() { pg.qualityCard(c, snap, svc, host, infoH) },
			func() { pg.memoryCard(c, snap, svc, host, infoH) },
		}
		columns := 4
		if !wide {
			columns = 2
		}
		for start := 0; start < len(cards); start += columns {
			midRow := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch)
			if fit {
				midRow.Grow(1.18).Basis(0).MinHeight(140)
			}
			midRow.Children(func() {
				for _, draw := range cards[start:min(start+columns, len(cards))] {
					ui.Box(c).Grow(1).Basis(0).Children(draw)
				}
			})
		}
		botRow := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch)
		if fit {
			botRow.Grow(1.0).Basis(0).MinHeight(118)
		}
		botRow.Children(func() {
			ui.Box(c).Grow(1).Basis(0).Children(func() { pg.homeOverview(c, snap, host, botH) })
			ui.Box(c).Grow(1).Basis(0).Children(func() { pg.trafficSummary(c, snap, botH) })
		})
		if snap.Recovered > 0 {
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "上次没有正常退出，已还原 %d 处系统设置"), snap.Recovered)).FontSize(12).TextColor(c.Theme().Warning)
		}
		if snap.Problem != nil {
			ui.Text(c, "[ "+snap.Problem.Code+" ] "+snap.Problem.Message).FontSize(12).TextColor(c.Theme().Danger)
			if snap.Problem.Detail != "" {
				ui.Text(c, snap.Problem.Detail).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2)
			}
		}
		host.GeoLine(c, snap)
	})
}
func (pg *Page) connectionCard(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, height float32) {
	t := c.Theme()
	p, hasNode := DashboardNode(snap)
	exits := policies.DashboardExits(snap)
	info := snap.NodeDetails[p.ID]
	groupName, groupType := "", ""
	for _, g := range snap.Groups {
		if g.ID == snap.Settings.ActiveGroup {
			groupName, groupType = g.Name, g.Type
		}
	}
	busy := snap.Phase == app.PhaseConnecting || snap.Phase == app.PhaseDisconnecting
	showFlag := snap.Settings.RoutingMode != "direct" && exits.Source != "direct" && exits.Source != "block" && (hasNode || info.Country != "")
	homeCard(c, "首页连接状态", height, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			homeHeading(c, "连接状态", "shield")
			ui.Spacer(c)
			ink := t.TextMuted
			if snap.Phase == app.PhaseConnected {
				ink = t.Success
			} else if snap.Phase == app.PhaseFailed {
				ink = t.Danger
			}
			ui.Text(c, widget.Tr(c, host.PhaseLabel(snap.Phase))).FontSize(11).TextColor(ink).SingleLine().Shrink(0)
		})
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				name := p.Name
				if !hasNode {
					name = "选择节点，开始连接"
				}
				if info.IP != "" {
					name = info.IP
				}
				if groupName != "" && !hasNode {
					name = groupName
				}
				if snap.Settings.RoutingMode == "direct" || exits.Source == "direct" {
					name = "直连出站"
				}
				if exits.Source == "block" {
					name = "连接已拦截"
				}
				ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
					if showFlag {
						regions.Flag(c, info.Country, 24, 16)
					}
					ui.Text(c, widget.Tr(c, name)).Bold().FontSize(23).SingleLine().Grow(1).Basis(0).Tooltip(name)
				})
				subtitle := "还没有节点，请先导入订阅或分享链接"
				if hasNode {
					subtitle = strings.ToUpper(p.Protocol) + " · " + p.Name
				}
				if info.Country != "" {
					subtitle = info.Country + " · " + p.Name
				}
				if snap.Settings.RoutingMode == "direct" {
					subtitle = widget.Tr(c, "流量直接连接目标 · 当前节点 ") + p.Name
				}
				if groupName != "" && snap.Settings.RoutingMode != "direct" {
					if hasNode {
						subtitle = groupName + " · " + strings.ToUpper(p.Protocol) + " · " + p.Name
						if info.Country != "" {
							subtitle = info.Country + " · " + subtitle
						}
					} else {
						subtitle = groupName + " · " + policies.TypeLabel(c, groupType)
					}
					if exits.Source == "waiting" {
						subtitle = groupName + " · " + widget.Tr(c, "等待业务连接")
					}
				}
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, subtitle)).FontSize(11).SingleLine().TextColor(t.TextMuted).Tooltip(subtitle)
					if len(snap.Profiles) > 0 || len(snap.Groups) > 0 {
						pg.QuickSwitchAnchor = widget.Button(c, "切换", widget.WithTrailingIcon(lucide.ChevronDown())).
							Label("快捷切换线路").Height(22).Padding(0, 8).Radius(11).FontSize(10.5)
						if pg.QuickSwitchAnchor.Clicked() {
							if host.TogglePopup("快捷切换", &pg.QuickSwitchOpen) {
								host.CloseOtherPopovers()
							}
						}
					}
				})
			})
			opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.Power())}
			if busy {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, host.ButtonLabel(snap.Phase), opts...).Height(38).Radius(19).Clicked() {
				svc.Toggle()
			}
		})
		ui.Spacer(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			label := "出口信息尚未查询"
			if info.Provider != "" {
				label = info.Provider
			} else if info.ASN != "" {
				label = info.ASN
			}
			if info.Loading {
				label = "正在查询出口信息…"
			}
			if groupName != "" && !hasNode {
				label = "按策略组分配出站"
			}
			if len(exits.Nodes) > 1 {
				label = fmt.Sprintf(widget.Tr(c, "%d 个活动节点 · %s"), len(exits.Nodes), label)
			} else if exits.Source == "recent" {
				label = widget.Tr(c, "最近使用 · ") + label
			}
			ink, tip := t.TextMuted, label
			if info.IP != "" {
				tip = strings.TrimSpace(strings.Join([]string{info.IP, info.Country, info.Region, info.City, info.ASN, info.Provider, info.Type, info.Score}, " "))
			}
			if info.Error != "" && !info.Loading {
				label, ink, tip = "出口信息查询失败", t.Warning, info.Error
			}
			ui.Text(c, widget.Tr(c, label)).FontSize(11).SingleLine().Grow(1).Basis(0).TextColor(ink).Tooltip(tip)
			if snap.Phase == app.PhaseConnected {
				ui.Text(c, widget.Tr(c, host.SinceLabel(snap.Since))).FontSize(11).TextColor(t.TextMuted)
			}
			opts := []widget.ButtonOption{}
			if (!hasNode && groupName == "") || info.Loading {
				opts = append(opts, widget.Disabled())
			}
			button := "查询出口"
			btnIcon := lucide.Globe()
			if info.IP != "" {
				button = "更新出口"
				btnIcon = lucide.RefreshCw()
			}
			if groupName != "" && !hasNode {
				button = "策略"
				btnIcon = lucide.Layers()
			}
			if len(exits.Nodes) > 1 {
				button = "查看连接"
				btnIcon = lucide.Activity()
			}
			opts = append(opts, widget.WithIcon(btnIcon))
			if widget.Button(c, button, opts...).Height(26).FontSize(10).Clicked() {
				if len(exits.Nodes) > 1 {
					host.OpenPage("connections")
				} else if groupName != "" && !hasNode {
					host.OpenPage("groups")
				} else {
					svc.InspectNode(p.ID)
				}
			}
		})
	})
}

func (pg *Page) QuickSwitchPopover(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	if !pg.QuickSwitchOpen {
		return
	}
	t := c.Theme()
	host.Popover(c, pg.QuickSwitchAnchor, &pg.QuickSwitchOpen, func() {
		host.Scroll.Scroll(c).FillWidth().MaxHeight(310).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				if len(snap.Groups) > 0 {
					ui.Text(c, widget.Tr(c, "按策略出站")).FontSize(10.5).Bold().TextColor(t.TextMuted)
					for _, g := range snap.Groups {
						active := snap.Settings.ActiveGroup == g.ID
						bg := ui.Transparent
						if active {
							bg = t.Accent.Alpha(0.14)
						}
						btn := ui.ButtonBase(c).Label("快捷切换策略 "+g.Name).FillWidth().Height(30).
							Padding(0, 8).Radius(8).Background(bg)
						if btn.Hovered() && !active {
							btn.Background(t.SurfaceHover)
						}
						btn.Children(func() {
							ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
								if g.ExitCountry != "" {
									regions.Flag(c, g.ExitCountry, 16, 11)
								} else {
									ui.Icon(c, widget.Icon(policies.TypeGlyph(g.Type))).Size(13, 13).TextColor(widget.AccentForeground(t))
								}
								ui.Text(c, g.Name).FontSize(12).SingleLine().Grow(1).Basis(0)
								ui.Text(c, policies.TypeLabel(c, g.Type)).FontSize(10).TextColor(t.TextMuted)
							})
						})
						if btn.Clicked() {
							pg.QuickSwitchOpen = false
							svc.SetPolicy(g.ID, "", true)
						}
					}
				}
				if len(snap.Profiles) > 0 {
					if len(snap.Groups) > 0 {
						ui.Divider(c)
					}
					ui.Text(c, widget.Tr(c, "常用单节点直接出站")).FontSize(10.5).Bold().TextColor(t.TextMuted)
					candidates := make([]app.ProfileView, 0, min(8, len(snap.Profiles)))
					for _, p := range snap.Profiles {
						if p.Favorite && len(candidates) < 8 {
							candidates = append(candidates, p)
						}
					}
					for _, p := range snap.Profiles {
						if !p.Favorite && len(candidates) < 8 {
							candidates = append(candidates, p)
						}
					}
					latencies := svc.Latencies()
					for _, p := range candidates {
						active := snap.Settings.ActiveGroup == "" && snap.Active == p.ID
						bg := ui.Transparent
						if active {
							bg = t.Accent.Alpha(0.14)
						}
						info := snap.NodeDetails[p.ID]
						btn := ui.ButtonBase(c).Label("快捷切换节点 "+p.Name).FillWidth().Height(30).
							Padding(0, 8).Radius(8).Background(bg)
						if btn.Hovered() && !active {
							btn.Background(t.SurfaceHover)
						}
						btn.Children(func() {
							ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
								regions.Flag(c, info.Country, 16, 11)
								ui.Text(c, p.Name).FontSize(12).SingleLine().Grow(1).Basis(0)
								if lat := probe.Label(latencies[p.ID]); lat != "" {
									ui.Text(c, lat).FontSize(10.5).FontFeatures("tnum").TextColor(widget.LatencyColor(t, latencies[p.ID]))
								}
							})
						})
						if btn.Clicked() {
							pg.QuickSwitchOpen = false
							if snap.Settings.ActiveGroup != "" {
								svc.SetPolicy("", "", false)
							}
							svc.UseProfile(p.ID)
						}
					}
				}
			})
		})
	})
}

func (pg *Page) speedCard(c *ui.Context, snap app.Snapshot, upload bool, height float32, host Host) {
	t := c.Theme()
	label, glyph, prefix, ink := "下载", "arrow-down", "↓ ", t.Accent
	rate, total := snap.Traffic.DownBps, snap.Traffic.TotalDown
	if upload {
		label, glyph, prefix, ink = "上传", "arrow-up", "↑ ", t.Success
		rate, total = snap.Traffic.UpBps, snap.Traffic.TotalUp
	}
	points := RecentTraffic(snap.History)
	values := make([]float64, len(points))
	var peak int64
	for i, p := range points {
		v := p.DownBps
		if upload {
			v = p.UpBps
		}
		peak = max(peak, v)
		values[i] = float64(max(0, v))
	}
	homeCard(c, "首页"+label+"速度", height, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, widget.Icon(glyph)).Size(14, 14).TextColor(ink)
			ui.Text(c, widget.Tr(c, label)).FontSize(12).Grow(1).TextColor(t.TextMuted)
			peakText := "峰值 —"
			if snap.Phase == app.PhaseConnected {
				peakText = widget.Tr(c, "峰值 ") + host.RateLabel(peak)
			}
			ui.Text(c, widget.Tr(c, peakText)).FontSize(9).SingleLine().TextColor(t.TextMuted).Tooltip(widget.Tr(c, "最近 30 秒的实测峰值"))
		})
		value := "—"
		if snap.Phase == app.PhaseConnected {
			value = prefix + host.RateLabel(rate)
		}
		ui.Text(c, widget.Tr(c, value)).Bold().FontSize(23).SingleLine().Tooltip(value)
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, widget.Tr(c, "本次 ")+widget.TransferLabel(total)).Grow(1).FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, "30 s").FontSize(9).TextColor(t.TextMuted).Tooltip(widget.Tr(c, "最近 30 秒，每秒更新"))
		})
		ui.Spacer(c)
		ui.Box(c).FillWidth().Height(42).Label(label + "实时曲线").Draw(func(p *ui.Painter, rect ui.Rect) {
			if len(values) < 2 {
				path := new(ui.Path).MoveTo(rect.X, rect.Y+rect.H-1).LineTo(rect.X+rect.W, rect.Y+rect.H-1)
				p.StrokePath(path, 1, ink.Alpha(0.25))
				return
			}
			xs, ys := make([]float32, len(values)), make([]float32, len(values))
			for i, v := range values {
				end := points[len(points)-1].At
				xs[i] = 1 - float32(end.Sub(points[i].At))/float32(app.TrafficHistoryWindow)
				ys[i] = float32(v/math.Max(1, float64(peak))) * 0.9
			}
			p.FillPath(mc.Area(rect, xs, nil, ys, mc.CurveMonotone), ink.Alpha(0.12))
			p.StrokePath(mc.Line(rect, xs, ys, mc.CurveMonotone), 1.6, ink)
		})
	})
}

func RecentTraffic(points []app.TrafficPoint) []app.TrafficPoint {
	if len(points) == 0 {
		return points
	}
	cutoff := points[len(points)-1].At.Add(-app.TrafficHistoryWindow)
	first := 0
	for first < len(points) && points[first].At.Before(cutoff) {
		first++
	}
	return points[first:]
}
func (pg *Page) homeControls(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, height float32) {
	t := c.Theme()
	busy := snap.RoutingSaving || snap.Phase == app.PhaseConnecting || snap.Phase == app.PhaseDisconnecting
	routingMode := snap.Settings.RoutingMode
	if routingMode == "" {
		routingMode = "rule"
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
		ui.Box(c).Grow(1).Basis(0).Children(func() {
			homeCard(c, "首页出站方式", height, func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					homeHeading(c, "出站方式", "git-branch")
					if snap.RoutingSaving {
						ui.Text(c, widget.Tr(c, "切换中…")).FontSize(10).SingleLine().Shrink(0).TextColor(t.TextMuted)
					}
				})
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					for _, mode := range []struct{ label, value, hint string }{
						{"规则", "rule", "按用户规则和 Geo 规则分流，未匹配的流量使用当前节点"},
						{"全局", "global", "除本地网络外，全部流量使用当前节点"},
						{"直连", "direct", "流量直接连接目标；保留代理入口和当前节点配置"},
					} {
						opts := []widget.ButtonOption{}
						if routingMode == mode.value {
							opts = append(opts, widget.Tinted())
						}
						if busy {
							opts = append(opts, widget.Disabled())
						}
						if widget.Button(c, mode.label, opts...).Height(28).Radius(14).FontSize(11).
							Tooltip(mode.hint+"；连接中切换将重新连接").Clicked() && routingMode != mode.value {
							svc.SetRoutingMode(mode.value)
						}
					}
				})
			}).Padding(12, 16).Gap(8)
		})
		ui.Box(c).Grow(1).Basis(0).Children(func() {
			homeCard(c, "首页代理方式", height, func() {
				homeHeading(c, "代理方式", "network")
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					for _, mode := range []struct{ name, value, hint string }{
						{"系统代理", "system-proxy", "启动本地代理并自动接管操作系统代理"},
						{"仅代理", "local-proxy", "仅启动本地 HTTP / SOCKS 代理入口供其他软件接入，不修改系统代理也不开启 TUN"},
						{"TUN", "tun", "通过虚拟网卡透明接管全局应用流量"},
					} {
						opts := []widget.ButtonOption{}
						if snap.Mode == mode.value {
							opts = append(opts, widget.Tinted())
						}
						if busy {
							opts = append(opts, widget.Disabled())
						}
						if widget.Button(c, mode.name, opts...).Height(28).Radius(14).FontSize(11).
							Tooltip(widget.Tr(c, mode.hint)).Clicked() && snap.Mode != mode.value {
							svc.SetMode(mode.value)
						}
					}
					ui.Spacer(c)
					if widget.Button(c, "代理设置", widget.WithIcon(lucide.SlidersHorizontal())).Height(28).Radius(14).FontSize(11).Clicked() {
						host.OpenPage("settings")
					}
				})
			}).Padding(12, 16).Gap(8)
		})
	})
}
func (pg *Page) localProxyCard(c *ui.Context, snap app.Snapshot, host Host, height float32) {
	t := c.Theme()
	homeCard(c, "首页本地代理", height, func() {
		if snap.Mode == "tun" {
			pg.homeLink(c, host, "虚拟网卡", "network", "settings")
			ui.Text(c, "TUN").Label("本地代理主要信息").Bold().FontSize(22).Height(30).SingleLine()
			ui.Text(c, widget.Tr(c, "通过虚拟网卡接管流量")).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
			ui.Spacer(c)
			state := "未运行"
			if snap.Phase == app.PhaseConnected {
				state = "虚拟网卡运行中"
			}
			ui.Text(c, widget.Tr(c, state)).Height(14).FontSize(10).SingleLine().TextColor(t.TextMuted)
			return
		}
		port := snap.Settings.MixedPort
		copied := c.Now().Before(pg.CopiedUntil)
		pg.homeLinkAction(c, host, "本地代理", "wifi", "settings", func() {
			glyph, hint := "copy", "复制本地 HTTP / SOCKS 代理地址"
			if copied {
				glyph, hint = "check", "已复制代理地址"
			}
			if widget.IconButton(c, widget.Action{
				Label: "复制地址", Glyph: glyph, Hint: hint, Disabled: port <= 0, Active: copied,
			}) {
				c.WriteClipboard(fmt.Sprintf("127.0.0.1:%d", port))
				pg.CopiedUntil = c.Now().Add(2 * time.Second)
			}
		})
		ui.Text(c, "127.0.0.1").Label("本地代理主要信息").Bold().FontSize(22).Height(30).SingleLine()
		if port == 0 {
			ui.Text(c, widget.Tr(c, "端口未设置")).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
		} else {
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "HTTP / SOCKS 端口 %d"), port)).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
		}
		ui.Spacer(c)
		ui.Row(c).FillWidth().Height(14).AlignItems(ui.Center).Children(func() {
			state := "未监听"
			if snap.Phase == app.PhaseConnected {
				if snap.Mode == "local-proxy" || snap.Mode == "direct" {
					state = widget.Tr(c, "仅监听入口 · 未接管系统代理")
				} else {
					state = widget.Tr(c, "已运行 · ") + widget.Tr(c, host.ModeLabel(snap.Mode))
				}
			}
			ui.Text(c, widget.Tr(c, state)).FontSize(10).Grow(1).SingleLine().TextColor(t.TextMuted)
			if copied {
				ui.Text(c, widget.Tr(c, "已复制")).FontSize(10).TextColor(widget.AccentForeground(t))
			}
		})
	}).Gap(8)
}
func (pg *Page) subscriptionCard(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, height float32) {
	t := c.Theme()
	node, hasNode := DashboardNode(snap)
	var source *app.SourceView
	for i := range snap.Sources {
		if snap.Sources[i].ID == node.SourceID {
			source = &snap.Sources[i]
			break
		}
	}
	homeCard(c, "首页订阅概览", height, func() {
		pg.homeLinkAction(c, host, "当前订阅", "file-text", "sources", func() {
			updating := source != nil && source.Updating
			hint := "更新当前节点所属的订阅"
			if source != nil {
				if !source.LastFetchedAt.IsZero() {
					hint += "\n上次更新于 " + source.LastFetchedAt.Local().Format("01-02 15:04")
				}
				if source.LastError != "" {
					hint += "\n上次更新失败：" + source.LastError
				}
			}
			if widget.IconButton(c, widget.Action{
				Label: "更新当前订阅", Glyph: "refresh-cw", Hint: hint,
				Disabled: source == nil || updating, Active: updating,
			}) && source != nil {
				svc.RefreshSource(source.ID)
			}
		})
		if source == nil {
			label := "本地节点"
			if !hasNode {
				label = "尚未选择节点"
			}
			if len(snap.Profiles) == 0 {
				label = "尚未添加订阅"
			}
			ui.Text(c, widget.Tr(c, label)).Bold().FontSize(22).Height(30).SingleLine().Tooltip(label)
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 个订阅来源"), len(snap.Sources))).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
			ui.Spacer(c)
			hint := "当前节点为手动导入"
			if !hasNode {
				hint = "在订阅页添加订阅或选择节点"
			}
			ui.Text(c, widget.Tr(c, hint)).FontSize(10).Height(14).SingleLine().TextColor(t.TextMuted)
			return
		}
		ui.Text(c, source.Name).Bold().FontSize(22).Height(30).SingleLine().Tooltip(source.Name)
		expiry := "未提供到期时间"
		if !source.ExpireAt.IsZero() {
			days := int(math.Ceil(source.ExpireAt.Sub(c.Now()).Hours() / 24))
			expiry = fmt.Sprintf(widget.Tr(c, "剩余 %d 天"), max(0, days))
			if days <= 0 {
				expiry = "已到期"
			}
		}
		ui.Text(c, widget.Tr(c, expiry)).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
		ui.Spacer(c)
		quota := "订阅未提供流量信息"
		if source.Total > 0 {
			used := max(0, source.Upload) + max(0, source.Download)
			fraction := float64(used) / float64(source.Total)
			quota = fmt.Sprintf(widget.Tr(c, "%.0f%% 已用 · %s / %s"), fraction*100, widget.TransferLabel(used), widget.TransferLabel(source.Total))
		}
		status, detail, ink := quota, quota, t.TextMuted
		if source.Updating {
			status = "正在更新订阅…"
		} else if source.LastError != "" {
			status, detail, ink = "订阅更新失败", source.LastError+"\n"+quota, t.Warning
		}
		ui.Text(c, widget.Tr(c, status)).FontSize(10).Height(14).SingleLine().TextColor(ink).Tooltip(detail)
	}).Gap(8)
}
func (pg *Page) qualityCard(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, height float32) {
	t := c.Theme()
	node, hasNode := DashboardNode(snap)
	latency := svc.Latency(node.ID)
	probeHint, probeTooltip, probeLabel := LatencyTexts(node.Protocol)
	homeCard(c, "首页节点质量", height, func() {
		pg.homeLinkAction(c, host, "节点质量", "gauge", "nodes", func() {
			if widget.IconButton(c, widget.Action{
				Label: "检测节点", Glyph: "activity", Hint: probeHint,
				Disabled: !hasNode || svc.Testing(), Active: latency.State == probe.Pending,
			}) {
				svc.TestNode(node.ID)
			}
		})
		value := probe.Label(latency)
		if value == "" {
			value = "未测速"
		}
		if latency.State == probe.Pending {
			value = "检测中…"
		}
		ui.Text(c, widget.Tr(c, value)).Bold().FontSize(22).Height(30).FontFeatures("tnum").SingleLine().Tooltip(widget.Tr(c, probeTooltip))
		ui.Text(c, widget.Tr(c, probeLabel)).FontSize(11).Height(16).SingleLine().TextColor(t.TextMuted)
		ui.Spacer(c)
		speed := snap.NodeSpeeds[node.ID]
		label := "下载速度未测试"
		if !speed.CheckedAt.IsZero() {
			label = widget.Tr(c, "下载 ") + host.RateLabel(speed.BytesPerSecond)
		}
		if speed.Running {
			label = "正在测试下载速度…"
		}
		ui.Text(c, widget.Tr(c, label)).FontSize(10).Height(14).SingleLine().TextColor(t.TextMuted)
	}).Gap(8)
}

func LatencyTexts(protocol string) (hint, tooltip, label string) {
	if strings.EqualFold(protocol, "hysteria2") || strings.EqualFold(protocol, "hysteria") {
		return "检测当前节点的代理延迟 (HTTP TTFB)",
			"当前节点的代理延迟 (HTTP TTFB)",
			"代理延迟 (HTTP TTFB)"
	}
	return "检测当前节点的 TCP 建连延迟",
		"当前节点的 TCP 建连耗时",
		"TCP 建连延迟"
}

func (pg *Page) memoryCard(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, height float32) {
	t := c.Theme()
	data := snap.Dashboard
	ready := !data.At.IsZero()
	bytes, label := data.Memory.PrivateWorkingSetBytes, "私有工作集"
	if bytes == 0 {
		bytes, label = data.Memory.WorkingSetBytes, "进程工作集"
	}
	if bytes == 0 {
		bytes, label = data.Memory.RuntimeUsedBytes, "Go 运行时内存"
	}
	released := !data.MemoryReleasedAt.IsZero() && c.Now().Sub(data.MemoryReleasedAt) < 2*time.Second
	homeCard(c, "首页运行内存", height, func() {
		pg.homeLinkAction(c, host, "运行内存", "memory-stick", "logs", func() {
			glyph, hint := "eraser", "执行 GC 并将空闲 Go 堆内存归还系统；仍在使用的内存会保留"
			if data.MemoryReleasing {
				glyph, hint = "refresh-cw", "正在释放内存…"
			} else if released {
				glyph, hint = "check", "已完成内存释放"
			}
			if widget.IconButton(c, widget.Action{
				Label: "释放内存", Glyph: glyph, Hint: hint,
				Disabled: data.MemoryReleasing, Active: data.MemoryReleasing || released,
			}) {
				svc.ReleaseMemory()
			}
		})
		value := "—"
		if ready {
			value = widget.TransferLabel(int64(bytes))
		}
		ui.Text(c, widget.Tr(c, value)).Bold().FontSize(22).Height(30).FontFeatures("tnum").SingleLine()
		ui.Row(c).FillWidth().Height(16).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, widget.Tr(c, label)).Grow(1).SingleLine().FontSize(11).TextColor(t.TextMuted)
			if data.MemoryReleasing {
				ui.Text(c, widget.Tr(c, "释放中…")).FontSize(10).TextColor(widget.AccentForeground(t))
			} else if released {
				ui.Text(c, widget.Tr(c, "已释放")).FontSize(10).TextColor(widget.AccentForeground(t))
			}
		})
		ui.Spacer(c)
		if ready {
			ui.Row(c).FillWidth().Height(14).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, widget.Tr(c, "Go 堆 ")+widget.TransferLabel(int64(data.Memory.HeapAllocBytes))).FontSize(10).TextColor(t.TextMuted)
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "%d 个协程"), data.Memory.Goroutines)).FontSize(10).TextColor(t.TextMuted)
			})
		} else {
			ui.Text(c, widget.Tr(c, "正在读取运行状态…")).FontSize(10).Height(14).SingleLine().TextColor(t.TextMuted)
		}
	}).Gap(8)
}
func (pg *Page) homeOverview(c *ui.Context, snap app.Snapshot, host Host, height float32) {
	t := c.Theme()
	rules := 0
	for _, rule := range snap.Rules {
		if rule.Enabled {
			rules++
		}
	}
	homeCard(c, "首页运行概览", height, func() {
		homeHeading(c, "运行概览", "activity")
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			for _, stat := range []struct {
				title string
				value int
				route string
			}{{"实时连接", snap.Dashboard.Connections, "connections"}, {"节点总数", len(snap.Profiles), "nodes"}, {"启用规则", rules, "rules"}} {
				button := ui.ButtonBase(c).Label("查看" + stat.title).Grow(1).Basis(0).Padding(8).Radius(10).Background(ui.Transparent).Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						value := fmt.Sprint(stat.value)
						if stat.route == "connections" && snap.Dashboard.At.IsZero() {
							value = "—"
						}
						ui.Text(c, widget.Tr(c, value)).FontSize(23).Bold()
						ui.Text(c, widget.Tr(c, stat.title)).FontSize(10).SingleLine().TextColor(t.TextMuted)
					})
				})
				if button.Hovered() {
					button.Background(t.SurfaceHover)
				}
				if button.Clicked() {
					host.OpenPage(stat.route)
				}
			}
		})
	})
}
func (pg *Page) trafficSummary(c *ui.Context, snap app.Snapshot, height float32) {
	t := c.Theme()
	var upload, download int64
	for _, u := range snap.Usage {
		upload += u.Upload
		download += u.Download
	}
	homeCard(c, "首页累计流量", height, func() {
		homeHeading(c, "流量统计", "layers")
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			for _, v := range []struct {
				label string
				value int64
			}{{"累计上传", upload}, {"累计下载", download}} {
				ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, v.label)).FontSize(10).TextColor(t.TextMuted)
					ui.Text(c, widget.TransferLabel(v.value)).FontSize(19).Bold().SingleLine()
				})
			}
		})
		ui.Text(c, widget.Tr(c, "本次连接 ")+widget.TransferLabel(snap.Traffic.TotalUp+snap.Traffic.TotalDown)).FontSize(10).TextColor(t.TextMuted)
	})
}
