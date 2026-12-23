package policies

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Page 收拢策略页与策略组编辑弹窗的本地状态。
type Page struct {
	SelectedGroup string
	Browser       Browser
	Editor        Editor
	// 组页与编辑弹窗每帧各构建一次策略索引；索引只取决于已提交的状态，
	// 以状态版本号为键缓存后，空闲帧直接复用。
	indexVer   uint64
	indexCache policyIndex
}

// Host 汇集策略页需要宿主提供的滚动容器、弹窗与导航能力。
type Host struct {
	Scroll       *widget.Scroller
	SidebarWidth float32
	Modal        func(*ui.Context, string, *bool, func())
	OpenSources  func()
	OpenNode     func(id string)
	ButtonLabel  func(app.Phase) string
}

// HasActivePopup 报告策略组编辑弹窗是否打开。
func (p *Page) HasActivePopup() bool {
	return p.Editor.Open
}

// ClosePopups 关闭并清空策略组编辑弹窗的本地状态。
func (p *Page) ClosePopups() {
	p.Editor = Editor{}
}

// TypeLabel 返回策略组类型的显示名称。
func TypeLabel(c *ui.Context, kind string) string {
	switch kind {
	case "fixed":
		return widget.Tr(c, "固定节点")
	case "select":
		return widget.Tr(c, "手动选择")
	case "url-test":
		return widget.Tr(c, "自动测速")
	case "least-load":
		return widget.Tr(c, "最稳负载")
	case "fallback":
		return widget.Tr(c, "故障转移")
	case "load-balance":
		return widget.Tr(c, "负载均衡")
	}
	return kind
}

// TypeGlyph 返回策略组类型对应的图标名称。
func TypeGlyph(kind string) string {
	switch kind {
	case "fixed":
		return "lock"
	case "select":
		return "mouse-pointer-2"
	case "url-test":
		return "gauge"
	case "least-load":
		return "activity"
	case "fallback":
		return "shield"
	case "load-balance":
		return "network"
	}
	return "layers"
}

func policyDescription(kind string) string {
	switch kind {
	case "fixed":
		return "在符合出口条件的节点池中锁定唯一指定节点，保证出口恒定不变。"
	case "select":
		return "点击成员即可选择并保存；组内箭头可进入下级分组。"
	case "url-test":
		return "按 HTTP 健康检测的延迟自动选择节点，无需手动切换。"
	case "least-load":
		return "综合多次测速延迟方差与丢包率，自动挑选最稳定的低负载节点。"
	case "fallback":
		return "优先使用靠前的健康节点；延迟排序仅改变显示顺序。"
	case "load-balance":
		return "新连接按成员轮询分配，适合同时使用多条线路。"
	}
	return ""
}

func policyBadge(c *ui.Context, label string, ink ui.Color) {
	ui.Box(c).Padding(3, 7).Radius(6).Background(ink.Alpha(.10)).Shrink(0).Children(func() {
		ui.Text(c, widget.Tr(c, label)).FontSize(10).SingleLine().TextColor(ink)
	})
}

func policyIconButton(c *ui.Context, options widget.Action) bool {
	t := c.Theme()
	ink, bg := t.TextMuted, ui.Transparent
	if options.Active {
		ink, bg = widget.AccentForeground(t), t.Accent.Alpha(.10)
	}
	b := ui.ButtonBase(c).Label(options.Label).Tooltip(widget.Tr(c, options.Hint)).
		Size(28, 28).Radius(8).Center().Background(bg).Disabled(options.Disabled).
		Children(func() { ui.Icon(c, widget.Icon(options.Glyph)).Size(14, 14).TextColor(ink) })
	if b.Hovered() && !options.Disabled {
		b.Background(t.SurfaceHover)
	}
	return b.Clicked()
}

// EffectiveSelection 返回手动选择 / 固定节点模式下的当前选中成员（兼容按国家动态筛选的成员池）。
func EffectiveSelection(g store.PolicyGroup, pool []string) string {
	if g.Selected != "" && (len(pool) == 0 || slices.Contains(pool, g.Selected)) {
		return g.Selected
	}
	if len(pool) > 0 {
		return pool[0]
	}
	return Selection(g)
}

// EffectiveExitNode 推导策略组当前生效或首选展示的代表出口节点 ID。
func EffectiveExitNode(snap app.Snapshot, g store.PolicyGroup, pool []string) string {
	if exits := DashboardExits(snap); exits.GroupID == g.ID && len(exits.Nodes) > 0 && slices.Contains(pool, exits.Nodes[0].ID) {
		return exits.Nodes[0].ID
	}
	if g.Pinned != "" && slices.Contains(pool, g.Pinned) {
		return g.Pinned
	}
	if sel := EffectiveSelection(g, pool); sel != "" && slices.Contains(pool, sel) {
		return sel
	}
	if len(pool) > 0 {
		return pool[0]
	}
	return ""
}

func (p *Page) quickSaveOwnedPolicy(svc *app.Service, snap app.Snapshot, g store.PolicyGroup, exitCountry, strategy string) {
	pool := append([]string(nil), g.Members...)
	if strings.TrimSpace(exitCountry) == "" && len(pool) == 0 {
		for _, profile := range snap.Profiles {
			pool = append(pool, profile.ID)
		}
	}
	selected := g.Selected
	if (strategy == "select" || strategy == "fixed") && selected == "" && len(pool) > 0 {
		selected = pool[0]
	}
	interval := g.Interval
	if strategy != "select" && strategy != "fixed" && interval < 30 {
		interval = 180
	}
	svc.SavePolicyGroup(app.PolicyGroupEdit{
		ID:          g.ID,
		Name:        g.Name,
		Type:        strategy,
		ExitCountry: exitCountry,
		URL:         g.URL,
		Interval:    interval,
		Members:     pool,
		Selected:    selected,
	})
}

// View 绘制策略页。
func (p *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	if len(snap.Groups) == 0 {
		widget.EmptyState(c, "暂无策略", "可新建自定义固定出口国家策略，或导入包含 proxy-groups 的 Clash 订阅。")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if widget.Button(c, "前往订阅", widget.WithIcon(lucide.Download())).Clicked() {
				if host.OpenSources != nil {
					host.OpenSources()
				}
			}
			ui.Spacer(c)
		})
		return
	}
	p.refreshPolicyHealth(c, snap, svc)
	index := p.index(svc, snap)
	g, ok := index.groups[p.SelectedGroup]
	if !ok {
		p.SelectedGroup = snap.Settings.ActiveGroup
		g, ok = index.groups[p.SelectedGroup]
		if !ok {
			g = snap.Groups[0]
			p.SelectedGroup = g.ID
		}
		p.Browser.Trail = nil
	}
	width, _ := c.Size()
	listWidth := float32(264)
	if width-host.SidebarWidth < 820 {
		listWidth = 188
	}
	latencies := svc.Latencies()
	ui.Row(c).Label("策略组工作区").FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(14).
		AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(listWidth).Shrink(0).MinHeight(0).Children(func() {
			p.policyNavigation(c, snap, index, host)
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Children(func() {
			p.policyDetail(c, snap, svc, index, g, latencies, host)
		})
	})
}

func (p *Page) policyNavigation(c *ui.Context, snap app.Snapshot, index policyIndex, host Host) {
	t := c.Theme()
	widget.Panel(c, func() {
		widget.SearchInput(c, "搜索策略组", &p.Browser.GroupQuery, "分组 / 订阅")
		groups := index.filterGroups(snap.Groups, p.Browser.GroupQuery)
		queryChanged := p.Browser.LastGroupQuery != p.Browser.GroupQuery
		if queryChanged {
			p.Browser.Navigation.ScrollTo(0, ui.Start)
			p.Browser.LastGroupQuery = p.Browser.GroupQuery
		}
		if queryChanged || p.Browser.NavigationGroup != p.SelectedGroup {
			for i, g := range groups {
				if g.ID == p.SelectedGroup {
					p.Browser.Navigation.ScrollIntoView(i)
					break
				}
			}
			p.Browser.NavigationGroup = p.SelectedGroup
		}
		p.Browser.Navigation.Key = func(i int) any { return groups[i].ID }
		p.Browser.Navigation.Label = func(i int) string { return groups[i].Name }
		host.Scroll.List(c, &p.Browser.Navigation, len(groups), func(i int) {
			g := groups[i]
			pool := EffectiveMembers(snap, g)
			effID := EffectiveExitNode(snap, g, pool)
			effNode, hasEffNode := index.nodes[effID]
			effInfo := snap.NodeDetails[effID]
			selected := p.SelectedGroup == g.ID
			isDefault := snap.Settings.ActiveGroup == g.ID
			bg, border := ui.Transparent, ui.Transparent
			if selected {
				bg, border = t.Accent.Alpha(.10), t.Accent.Alpha(.45)
			}
			b := ui.ButtonBase(c).Label("查看策略组 "+g.Name).FillWidth().Height(76).
				Margin(0, 0, 6, 0).Padding(10, 11).Radius(11).Background(bg).Border(1, border).
				Checked(selected).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, g.Name).Grow(1).Basis(0).FontSize(13).Bold().
							SingleLine().Tooltip(g.Name)
						if isDefault {
							policyBadge(c, "使用中", t.Success)
						} else if g.ExitCountry != "" {
							policyBadge(c, fmt.Sprintf(widget.Tr(c, "仅%s"), regions.DisplayName(c, g.ExitCountry)), t.Warning)
						}
					})
					ui.Row(c).FillWidth().Children(func() {
						subText := TypeLabel(c, g.Type)
						if g.ExitCountry != "" {
							subText = fmt.Sprintf(widget.Tr(c, "锁定%s出口 · %s"), regions.DisplayName(c, g.ExitCountry), subText)
						}
						ui.Text(c, subText).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
						ui.Spacer(c)
						ui.Text(c, fmt.Sprint(len(pool))).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted).
							Tooltip(fmt.Sprintf(widget.Tr(c, "%d 个成员"), len(pool)))
					})
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						switch {
						case len(pool) == 0:
							ui.Text(c, widget.Tr(c, "暂无匹配出口节点")).FontSize(10.5).SingleLine().TextColor(t.TextMuted)
						case hasEffNode:
							flagCountry := effInfo.Country
							if flagCountry == "" && g.ExitCountry != "" {
								flagCountry = g.ExitCountry
							}
							regions.Flag(c, flagCountry, 15, 10)
							targetLabel := effNode.Name
							if g.Pinned != "" && g.Pinned == effID {
								targetLabel = widget.Tr(c, "已锁定：") + effNode.Name
							}
							ui.Text(c, targetLabel).FontSize(10.5).SingleLine().Grow(1).Basis(0).TextColor(t.TextMuted).Tooltip(targetLabel)
						default:
							ui.Icon(c, widget.Icon(TypeGlyph(g.Type))).Size(12, 12).TextColor(t.TextMuted)
							targetLabel := index.name(effID)
							ui.Text(c, targetLabel).FontSize(10.5).SingleLine().Grow(1).Basis(0).TextColor(t.TextMuted).Tooltip(targetLabel)
						}
					})
				})
			})
			if b.Hovered() && !selected {
				b.Background(t.SurfaceHover)
			}
			if b.Clicked() {
				p.openPolicy(g.ID, false)
			}
		}).Label("策略组列表").Grow(1).Basis(0)
		if len(groups) == 0 {
			ui.Text(c, widget.Tr(c, "没有匹配的分组")).FontSize(11).TextColor(t.TextMuted)
		}
		ui.Row(c).FillWidth().Padding(8, 2, 0, 2).Gap(6).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.75)).Children(func() {
			ui.Text(c, widget.Tr(c, "当前默认出站")).FontSize(10.5).TextColor(t.TextMuted).Shrink(0)
			ui.Spacer(c)
			label := widget.Tr(c, "单节点出站")
			if active, ok := index.groups[snap.Settings.ActiveGroup]; ok {
				label = active.Name
			}
			ui.Text(c, widget.Tr(c, label)).FontSize(10.5).Bold().SingleLine().TextColor(t.Text).
				Tooltip(widget.Tr(c, "当前默认出站") + " · " + label)
		})
	}).FillHeight().MinHeight(0).Padding(12).Gap(10).Radius(18).Border(1, t.Border)
}

func (p *Page) policyDetail(
	c *ui.Context,
	snap app.Snapshot,
	svc *app.Service,
	index policyIndex,
	g store.PolicyGroup,
	latencies map[string]probe.Latency,
	host Host,
) {
	t := c.Theme()
	_, windowHeight := c.Size()
	compact := windowHeight < 640
	pool := EffectiveMembers(snap, g)
	isAuto := g.Type == "url-test" || g.Type == "least-load" || g.Type == "fallback" || g.Type == "load-balance"
	drifted := excludedDriftNodes(snap, g)
	effID := EffectiveExitNode(snap, g, pool)
	effNode, hasEffNode := index.nodes[effID]
	effInfo := snap.NodeDetails[effID]
	owned := policy.Editable(g)

	widget.Panel(c, func() {
		if n := len(p.Browser.Trail); n > 0 {
			parent := p.Browser.Trail[n-1]
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				if policyIconButton(c, widget.Action{Label: "返回上级分组", Glyph: "arrow-left", Hint: "返回上级分组"}) {
					p.openPolicy(parent, true)
				}
				ui.Text(c, index.name(parent)).FontSize(11).SingleLine().TextColor(t.TextMuted)
			})
		}

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Wrap().Children(func() {
			ui.Column(c).Grow(1).Basis(240).Gap(5).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if g.ExitCountry != "" {
						regions.Flag(c, g.ExitCountry, 20, 14)
					} else {
						ui.Icon(c, widget.Icon(TypeGlyph(g.Type))).Size(16, 16).TextColor(widget.AccentForeground(t))
					}
					ui.Text(c, g.Name).FontSize(17).Bold().SingleLine().Tooltip(g.Name)
					if g.ExitCountry != "" {
						policyBadge(c, fmt.Sprintf(widget.Tr(c, "固定出口：%s"), regions.DisplayName(c, g.ExitCountry)), t.Warning)
					}
					policyBadge(c, TypeLabel(c, g.Type), widget.AccentForeground(t))
					policyBadge(c, policySourceName(c, index, g), t.TextMuted)
					if snap.Settings.ActiveGroup == g.ID {
						label := "默认"
						if snap.Phase == app.PhaseConnected && snap.Settings.RoutingMode != "direct" {
							label = "使用中"
						}
						policyBadge(c, label, t.Success)
					} else if index.used[g.ID] && snap.Phase == app.PhaseConnected && snap.Settings.RoutingMode != "direct" {
						policyBadge(c, "关联出站", widget.AccentForeground(t))
					}
				})
				description := widget.Tr(c, policyDescription(g.Type))
				ink := t.TextMuted
				if snap.GroupBusy {
					description, ink = widget.Tr(c, "正在应用策略…"), widget.AccentForeground(t)
				} else if snap.GroupResult != "" {
					description, ink = widget.Tr(c, snap.GroupResult), t.Warning
				}
				if !compact || snap.GroupResult != "" {
					ui.Text(c, description).FontSize(11.5).SingleLine().TextColor(ink).Tooltip(description)
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if isAuto && len(pool) > 1 {
					if g.Pinned != "" {
						if widget.Button(c, "解除固定", widget.Warning(), widget.WithIcon(lucide.PinOff())).Disabled(snap.GroupBusy).Height(28).FontSize(10.5).
							Tooltip(widget.Tr(c, "解除当前临时锁定，恢复自动选路")).Clicked() {
							svc.PinPolicyGroup(g.ID, "")
						}
					} else if hasEffNode {
						if widget.Button(c, "锁定当前节点", widget.Tinted(), widget.WithIcon(lucide.Pin())).Disabled(snap.GroupBusy).Height(28).FontSize(10.5).
							Tooltip(widget.Tr(c, "零重启热锁定当前组出口节点")).Clicked() {
							svc.PinPolicyGroup(g.ID, effID)
						}
					}
				}

				active := snap.Settings.ActiveGroup == g.ID
				buttonLabel := "使用策略组"
				opts := []widget.ButtonOption{widget.Primary()}
				if active {
					buttonLabel = "已设为默认"
					opts = []widget.ButtonOption{widget.Tinted(), widget.Disabled()}
				}
				if snap.GroupBusy {
					buttonLabel = "应用中…"
					opts = append(opts, widget.Disabled())
				}
				if len(pool) == 0 {
					opts = append(opts, widget.Disabled())
				}
				opts = append(opts, widget.WithIcon(lucide.Check()))
				if widget.Button(c, buttonLabel, opts...).Height(28).FontSize(11).
					Tooltip(widget.Tr(c, "修改当前出站会重新连接；未连接时只保存选择")).Clicked() {
					svc.SetPolicy(g.ID, "", true)
				}

				if owned {
					if widget.Button(c, "编辑", widget.WithIcon(lucide.SquarePen())).Label("编辑策略组").
						Disabled(snap.GroupBusy).Height(28).FontSize(10.5).
						Tooltip(widget.Tr(c, "修改名称、类型、成员顺序或按出口信息重新组合节点")).Clicked() {
						p.openEdit(g)
					}
				}
			})
		})

		if owned && !compact {
			ui.Column(c).FillWidth().Padding(9, 12).Radius(10).
				Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Gap(7).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, widget.Tr(c, "1. 锁定出口国家：")).Bold().FontSize(11.5).TextColor(t.TextMuted)
					ui.Spacer(c)
					anyOpts := []widget.ButtonOption{}
					if strings.TrimSpace(g.ExitCountry) == "" {
						anyOpts = append(anyOpts, widget.Tinted())
					}
					if snap.GroupBusy {
						anyOpts = append(anyOpts, widget.Disabled())
					}
					if widget.Button(c, "不限国家", anyOpts...).Height(26).Padding(0, 8).FontSize(10.5).Clicked() && g.ExitCountry != "" {
						p.quickSaveOwnedPolicy(svc, snap, g, "", g.Type)
					}
					countryOpts := regions.Available(snap, g.ExitCountry)
					for _, opt := range countryOpts {
						chosen := policy.MatchExitCountry(g.ExitCountry, opt.Code)
						bg, border, ink := t.Surface, t.Border, t.TextMuted
						if chosen {
							bg, border, ink = t.Accent.Alpha(0.14), t.Accent, widget.AccentForeground(t)
						}
						pill := ui.ButtonBase(c).Label("策略切换出口国家 "+opt.Code).Disabled(snap.GroupBusy).
							Tooltip(fmt.Sprintf(widget.Tr(c, "%s · %d 个节点"), regions.DisplayName(c, opt.Code), opt.Count)).
							Height(26).Padding(0, 8).Radius(6).Background(bg).Border(1, border)
						if pill.Hovered() && !chosen && !snap.GroupBusy {
							pill.Background(t.SurfaceHover)
						}
						pill.Children(func() {
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								regions.Flag(c, opt.Code, 14, 10)
								txt := ui.Text(c, regions.DisplayName(c, opt.Code)).FontSize(10.5).SingleLine().TextColor(ink)
								if chosen {
									txt.Bold()
								}
							})
						})
						if pill.Clicked() && !chosen {
							p.quickSaveOwnedPolicy(svc, snap, g, opt.Code, g.Type)
						}
					}
				})

				ui.Row(c).FillWidth().Padding(6, 0, 0, 0).Gap(8).AlignItems(ui.Center).Wrap().
					BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.65)).Children(func() {
					step2Title := widget.Tr(c, "2. 组内选路方式：")
					if g.ExitCountry != "" {
						step2Title = fmt.Sprintf(widget.Tr(c, "2. %s出口池内选路方式："), regions.DisplayName(c, g.ExitCountry))
					}
					ui.Text(c, step2Title).Bold().FontSize(11.5).TextColor(t.TextMuted)
					ui.Spacer(c)
					ui.Row(c).Height(26).Gap(2).Padding(2).Radius(7).AlignItems(ui.Center).
						Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
						for _, tp := range []string{"fixed", "url-test", "least-load", "load-balance", "fallback", "select"} {
							if g.ExitCountry == "" && len(g.Members) < 2 && tp != "fixed" && tp != "select" {
								continue
							}
							active := g.Type == tp
							bg, ink := ui.Transparent, t.TextMuted
							if active {
								bg, ink = t.Surface, t.Text
							}
							seg := ui.ButtonBase(c).Label("策略切换调度 "+tp).Disabled(snap.GroupBusy).
								Height(20).Padding(0, 9).Radius(5).Background(bg)
							if seg.Hovered() && !active && !snap.GroupBusy {
								seg.Background(t.SurfaceHover)
							}
							seg.Children(func() {
								txt := ui.Text(c, TypeLabel(c, tp)).FontSize(10.5).SingleLine().TextColor(ink)
								if active {
									txt.Bold()
								}
							})
							if seg.Clicked() && !active {
								p.quickSaveOwnedPolicy(svc, snap, g, g.ExitCountry, tp)
							}
						}
					})
				})
			})
		}

		ui.Row(c).FillWidth().Padding(8, 12).Radius(10).Gap(8).AlignItems(ui.Center).
			Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Children(func() {
			ui.Text(c, widget.Tr(c, "当前生效出口：")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
			switch {
			case len(pool) == 0:
				ui.Text(c, widget.Tr(c, "暂无符合该国实测出口的节点")).Bold().FontSize(12).SingleLine().Grow(1).Basis(0).TextColor(t.Warning)
			case hasEffNode:
				flagC := effInfo.Country
				if flagC == "" && g.ExitCountry != "" {
					flagC = g.ExitCountry
				}
				regions.Flag(c, flagC, 17, 11)
				effTitle := effNode.Name
				if g.Pinned != "" && g.Pinned == effID {
					effTitle += " (" + widget.Tr(c, "已热锁定") + ")"
				}
				ui.Text(c, effTitle).Bold().FontSize(12).SingleLine().Tooltip(effTitle)
				if effInfo.IP != "" {
					ui.Text(c, effInfo.IP).FontSize(11.5).FontFeatures("tnum").SingleLine().TextColor(widget.AccentForeground(t))
				}
				ui.Spacer(c)
			default:
				pathStr := strings.Join(index.path(g.ID), "  →  ")
				if pathStr == "" {
					pathStr = index.name(effID)
				}
				ui.Text(c, pathStr).Bold().FontSize(12).SingleLine().Grow(1).Basis(0).Tooltip(pathStr)
			}
			rightHint := TypeLabel(c, g.Type)
			if g.ExitCountry != "" {
				rightHint = fmt.Sprintf(widget.Tr(c, "仅限%s实测出口 · %s"), regions.DisplayName(c, g.ExitCountry), rightHint)
			}
			ui.Text(c, rightHint).FontSize(10.5).SingleLine().Shrink(0).TextColor(t.TextMuted)
		})

		if !compact && len(drifted) > 0 {
			info := snap.NodeDetails[drifted[0].ID]
			msg := fmt.Sprintf(widget.Tr(c, "已自动剔除 %d 个实测出口不在%s的漂移节点（如 %s → %s %s）"),
				len(drifted), regions.DisplayName(c, g.ExitCountry), drifted[0].Name, info.Country, info.IP)
			ui.Row(c).FillWidth().Padding(6, 10).Radius(8).Gap(6).AlignItems(ui.Center).
				Background(t.Warning.Alpha(0.12)).Children(func() {
				ui.Icon(c, lucide.Shield()).Size(13, 13).TextColor(t.Warning).Shrink(0)
				ui.Text(c, msg).FontSize(10.5).SingleLine().Grow(1).Basis(0).TextColor(t.Warning).Tooltip(msg)
			})
		}

		p.policyMemberToolbar(c, snap, svc, g, pool)
		ids := p.Browser.filterMembers(snap, index, g, latencies)
		if p.Browser.LastMemberQuery != p.Browser.MemberQuery || p.Browser.LastMemberKind != p.Browser.MemberKind {
			p.Browser.Members.ScrollTo(0, ui.Start)
			p.Browser.LastMemberQuery, p.Browser.LastMemberKind = p.Browser.MemberQuery, p.Browser.MemberKind
		}
		p.Browser.Members.Key = func(i int) any { return ids[i] }
		p.Browser.Members.Label = func(i int) string { return index.name(ids[i]) }
		host.Scroll.List(c, &p.Browser.Members, len(ids), func(i int) {
			p.policyMemberRow(c, snap, svc, index, g, pool, ids[i], latencies, host)
		}).Label("策略组成员").Grow(1).Basis(0)
		if len(ids) == 0 {
			emptyMsg := "没有匹配的成员，请调整搜索或筛选。"
			if g.ExitCountry != "" && len(pool) == 0 {
				emptyMsg = "当前暂无实测出口位于该国家/地区的节点，请先在节点页检测出口 IP。"
			}
			ui.Text(c, widget.Tr(c, emptyMsg)).FontSize(11).TextColor(t.TextMuted)
		}
	}).FillHeight().MinHeight(0).Padding(13, 16, 10, 16).Gap(7).Radius(18).Border(1, t.Border)
}

func policySourceName(c *ui.Context, index policyIndex, g store.PolicyGroup) string {
	if strings.HasPrefix(g.ID, "custom:") || strings.HasPrefix(g.SourceID, "custom:") || strings.HasPrefix(g.SourceID, "local:") {
		return widget.Tr(c, "自定义策略组")
	}
	if name := index.sources[g.SourceID]; name != "" {
		return name
	}
	return widget.Tr(c, "本地分组")
}

func (p *Page) policyMemberToolbar(c *ui.Context, snap app.Snapshot, svc *app.Service, g store.PolicyGroup, pool []string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		poolTitle := fmt.Sprintf(widget.Tr(c, "组内候选节点（%d）"), len(pool))
		if g.ExitCountry != "" {
			poolTitle = fmt.Sprintf(widget.Tr(c, "实测出口为「%s」的节点池（%d）"), regions.DisplayName(c, g.ExitCountry), len(pool))
		}
		ui.Text(c, poolTitle).Bold().FontSize(11.5).TextColor(t.TextMuted).Shrink(0)

		for _, filter := range []struct{ name, kind string }{
			{name: "全部", kind: ""}, {name: "节点", kind: "nodes"}, {name: "分组", kind: "groups"},
		} {
			opts := []widget.ButtonOption{}
			if p.Browser.MemberKind == filter.kind {
				opts = append(opts, widget.Tinted())
			}
			if widget.Button(c, filter.name, opts...).Label("筛选成员 "+filter.kind).Height(28).Padding(0, 9).FontSize(10.5).Clicked() {
				p.Browser.MemberKind = filter.kind
			}
		}

		ui.Spacer(c)
		ui.Box(c).Width(200).Children(func() {
			widget.SearchInput(c, "搜索策略组成员", &p.Browser.MemberQuery, "搜索成员或协议").Height(28)
		})
		if policyIconButton(c, widget.Action{
			Label: "按延迟排序", Glyph: "arrow-down-up", Hint: "按延迟排序；再次点击恢复订阅顺序",
			Active: p.Browser.SortLatency,
		}) {
			p.Browser.SortLatency = !p.Browser.SortLatency
		}
		if svc.Testing() {
			if widget.Button(c, "停止检测", widget.Warning(), widget.WithIcon(lucide.Square())).
				Label("停止组内检测").Height(28).FontSize(10.5).Clicked() {
				svc.CancelTest()
			}
		} else if widget.Button(c, "检测组内节点", widget.WithIcon(lucide.Zap())).
			Disabled(snap.GroupBusy).Height(28).FontSize(10.5).
			Tooltip(widget.Tr(c, "检测本组及下级分组的节点，不切换出站")).Clicked() {
			svc.TestPolicy(g.ID)
		}
	})
}

func (p *Page) policyMemberRow(
	c *ui.Context,
	snap app.Snapshot,
	svc *app.Service,
	index policyIndex,
	g store.PolicyGroup,
	pool []string,
	id string,
	latencies map[string]probe.Latency,
	host Host,
) {
	t := c.Theme()
	profile, isNode := index.nodes[id]
	child, isGroup := index.groups[id]
	name := index.name(id)
	info := snap.NodeDetails[id]
	selectable := isNode || isGroup || id == "DIRECT" || id == "REJECT" || id == "REJECT-DROP"
	canChoose := g.Type == "select" || g.Type == "fixed"
	isAuto := g.Type == "url-test" || g.Type == "least-load" || g.Type == "fallback" || g.Type == "load-balance"
	selected := canChoose && EffectiveSelection(g, pool) == id
	pinned := (g.Type == "fixed" && selected) || (isAuto && g.Pinned == id)
	bg, border := t.Background.Alpha(0.45), t.Border.Alpha(0.75)
	if pinned {
		bg, border = t.Warning.Alpha(.12), t.Warning.Alpha(.48)
	} else if selected {
		bg, border = t.Accent.Alpha(.11), t.Accent.Alpha(.45)
	}
	ui.Row(c).FillWidth().Height(46).Margin(0, 0, 5, 0).Padding(0, 8, 0, 4).
		Radius(10).Background(bg).Border(1, border).AlignItems(ui.Center).Gap(6).Children(func() {
		label := "选择成员 " + name
		if !canChoose {
			label = "查看成员 " + name
		}
		b := ui.ButtonBase(c).Label(label).Grow(1).Basis(0).FillHeight().Padding(0, 8).
			Radius(8).Background(ui.Transparent).Disabled(!selectable || snap.GroupBusy).
			Checked(selected).Children(func() {
			ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
				switch {
				case isNode:
					flagC := info.Country
					if flagC == "" && g.ExitCountry != "" {
						flagC = g.ExitCountry
					}
					regions.Flag(c, flagC, 18, 12)
				case isGroup:
					ui.Icon(c, lucide.Layers()).Size(15, 15).TextColor(widget.AccentForeground(t)).Shrink(0)
				default:
					ui.Icon(c, lucide.Network()).Size(15, 15).TextColor(widget.AccentForeground(t)).Shrink(0)
				}
				ui.Text(c, name).Bold().FontSize(12.5).SingleLine().Tooltip(name)
				if isNode {
					ui.Text(c, strings.ToUpper(profile.Protocol)).FontSize(10.5).Bold().FontFeatures("tnum").
						SingleLine().Shrink(0).TextColor(widget.AccentForeground(t))
					exitStr := info.IP
					if exitStr == "" {
						exitStr = widget.Tr(c, "未查询")
					}
					ui.Text(c, exitStr).FontSize(11).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
				} else if isGroup {
					meta := TypeLabel(c, child.Type) + " · " + fmt.Sprintf(widget.Tr(c, "%d 个成员"), len(child.Members))
					ui.Text(c, meta).FontSize(11).SingleLine().TextColor(t.TextMuted)
				} else if id == "DIRECT" {
					ui.Text(c, widget.Tr(c, "直连")).FontSize(11).SingleLine().TextColor(t.Success)
				} else {
					ui.Text(c, widget.Tr(c, "拦截")).FontSize(11).SingleLine().TextColor(t.Danger)
				}
				ui.Spacer(c)
				if isNode {
					p.policyLatencyInline(c, id, latencies)
				}
			})
		})
		if canChoose {
			hint := "仅保存选择，不影响当前连接"
			if index.used[g.ID] && snap.Phase == app.PhaseConnected && snap.Settings.RoutingMode != "direct" {
				hint = "此分组参与当前出站，切换成员会重新连接"
			}
			b.Tooltip(widget.Tr(c, hint))
		}
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		if b.Clicked() {
			switch {
			case canChoose && !selected:
				svc.SetPolicy(g.ID, id, false)
			case !canChoose && isGroup:
				p.openPolicy(id, true)
			case !canChoose && isNode:
				if host.OpenNode != nil {
					host.OpenNode(id)
				}
			}
		}
		switch {
		case g.Type == "fixed":
			if selected {
				policyBadge(c, "已固定此节点", t.Warning)
			} else if selectable {
				if widget.Button(c, "固定此节点", widget.WithIcon(lucide.Lock())).Disabled(snap.GroupBusy).Height(28).Padding(0, 9).FontSize(10.5).Clicked() {
					svc.SetPolicy(g.ID, id, false)
				}
			}
		case g.Type == "select":
			if selected {
				policyBadge(c, "✓ 当前选中", widget.AccentForeground(t))
			} else if selectable {
				if widget.Button(c, "选择").Disabled(snap.GroupBusy).Height(28).Padding(0, 10).FontSize(10.5).Clicked() {
					svc.SetPolicy(g.ID, id, false)
				}
			}
		case isAuto && isNode:
			if g.Pinned == id {
				if widget.Button(c, "已锁定 · 解除", widget.Warning(), widget.WithIcon(lucide.PinOff())).
					Label("锁定成员 "+name).Disabled(snap.GroupBusy).Height(28).Padding(0, 9).FontSize(10.5).Clicked() {
					svc.PinPolicyGroup(g.ID, "")
				}
			} else {
				if widget.Button(c, "锁定此节点", widget.WithIcon(lucide.Pin())).
					Label("锁定成员 "+name).Disabled(snap.GroupBusy).Height(28).Padding(0, 9).FontSize(10.5).Clicked() {
					svc.PinPolicyGroup(g.ID, id)
				}
			}
		}
		if isGroup {
			if policyIconButton(c, widget.Action{Label: "打开分组 " + name, Glyph: "chevron-right", Hint: "进入分组查看成员"}) {
				p.openPolicy(id, true)
			}
		} else if isNode {
			if policyIconButton(c, widget.Action{Label: "查看节点 " + name, Glyph: "arrow-up-right", Hint: "查看节点详情"}) {
				if host.OpenNode != nil {
					host.OpenNode(id)
				}
			}
		}
	})
}

func (p *Page) policyLatencyInline(c *ui.Context, id string, latencies map[string]probe.Latency) {
	t := c.Theme()
	value, ink := widget.Tr(c, "未检测"), t.TextMuted
	if health, ok := p.Browser.Health[id]; ok {
		value, ink = widget.Tr(c, "不可用"), t.Warning
		if health.Alive {
			value, ink = fmt.Sprintf("%d ms", health.Delay), t.Success
		}
	} else {
		result := latencies[id]
		switch result.State {
		case probe.OK:
			value, ink = fmt.Sprintf("%d ms", result.MS), t.Success
		case probe.Pending:
			value = widget.Tr(c, "检测中…")
		case probe.Failed:
			value = widget.Tr(c, "连接失败")
		case probe.Skipped:
			value = widget.Tr(c, "已取消")
		}
	}
	ui.Text(c, widget.Tr(c, value)).FontSize(11.5).FontFeatures("tnum").SingleLine().Shrink(0).TextColor(ink)
}
