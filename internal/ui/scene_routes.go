package ui

import (
	"fmt"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

type nodeUsageTag struct {
	Name  string
	Color ui.Color
}

// nodeUsages 汇总每个节点当前被哪些场景分流、自定义规则或默认出口所使用，供节点列表「正在用」列展示。
func (r *Root) nodeUsages(c *ui.Context, snap app.Snapshot) map[string][]nodeUsageTag {
	t := c.Theme()
	out := map[string][]nodeUsageTag{}
	groupExit := make(map[string]string, len(snap.Groups))
	for _, g := range snap.Groups {
		pool := effectivePolicyMembers(snap, g)
		if eff := effectivePolicyExitNode(snap, g, pool); eff != "" {
			groupExit[g.ID] = eff
		}
	}
	add := func(nodeID, name string, color ui.Color) {
		if nodeID == "" || name == "" {
			return
		}
		for _, existing := range out[nodeID] {
			if existing.Name == name {
				return
			}
		}
		out[nodeID] = append(out[nodeID], nodeUsageTag{Name: name, Color: color})
	}

	for _, spec := range policy.SceneCatalog() {
		target := strings.TrimSpace(snap.Settings.SceneRoutes[spec.ID])
		if target == "" || target == "follow" {
			continue
		}
		color := ui.Hex(spec.ColorHex)
		if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok {
			add(nid, widget.Tr(c, spec.ShortName), color)
		} else if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok {
			add(groupExit[gid], widget.Tr(c, spec.ShortName), color)
		}
	}

	for _, rule := range snap.Rules {
		if !rule.Enabled || rule.Problem != "" {
			continue
		}
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = widget.Tr(c, "规则")
		}
		if nid, ok := strings.CutPrefix(rule.Outbound, configgen.NodeTargetPrefix); ok {
			add(nid, label, t.Accent)
		} else if gid, ok := strings.CutPrefix(rule.Outbound, configgen.PolicyTargetPrefix); ok {
			add(groupExit[gid], label, t.Accent)
		}
	}

	if snap.Settings.RoutingMode != "direct" {
		if snap.Settings.ActiveGroup != "" {
			add(groupExit[snap.Settings.ActiveGroup], widget.Tr(c, "其他流量"), t.Success)
		} else if snap.Phase == app.PhaseConnected && snap.Active != "" {
			add(snap.Active, widget.Tr(c, "其他流量"), t.Success)
		}
	}
	return out
}

type resolvedOutboundSummary struct {
	Text    string
	Country string
	Icon    string
	Ink     ui.Color
}

func resolveOutboundSummary(c *ui.Context, snap app.Snapshot, target string, isScene bool) resolvedOutboundSummary {
	t := c.Theme()
	accentInk := widget.AccentForeground(t)
	target = strings.TrimSpace(target)
	if target == "" || target == "follow" {
		if isScene {
			return resolvedOutboundSummary{Text: widget.Tr(c, "跟随其他流量"), Icon: "arrow-up-right", Ink: t.TextMuted}
		}
		target = configgen.TagProxy
	}
	switch target {
	case configgen.TagDirect:
		return resolvedOutboundSummary{Text: widget.Tr(c, "直连 DIRECT"), Icon: "globe", Ink: t.Success}
	case configgen.TagBlock:
		return resolvedOutboundSummary{Text: widget.Tr(c, "拦截 BLOCK"), Icon: "ban", Ink: t.Danger}
	case configgen.TagProxy:
		if snap.Settings.ActiveGroup != "" {
			for _, g := range snap.Groups {
				if g.ID == snap.Settings.ActiveGroup {
					country := g.ExitCountry
					if country == "" {
						pool := effectivePolicyMembers(snap, g)
						if eff := effectivePolicyExitNode(snap, g, pool); eff != "" {
							country = snap.NodeDetails[eff].Country
						}
					}
					return resolvedOutboundSummary{
						Text:    g.Name + " · " + policyType(c, g.Type),
						Country: country,
						Icon:    policyGlyph(g.Type),
						Ink:     accentInk,
					}
				}
			}
		}
		for _, p := range snap.Profiles {
			if p.ID == snap.Active || (snap.Active == "" && len(snap.Profiles) > 0 && p.ID == snap.Profiles[0].ID) {
				return resolvedOutboundSummary{
					Text:    p.Name,
					Country: snap.NodeDetails[p.ID].Country,
					Icon:    "server",
					Ink:     accentInk,
				}
			}
		}
		return resolvedOutboundSummary{Text: widget.Tr(c, "代理 PROXY"), Icon: "server", Ink: accentInk}
	}

	if gid, ok := strings.CutPrefix(target, configgen.PolicyTargetPrefix); ok {
		for _, g := range snap.Groups {
			if g.ID == gid {
				country := g.ExitCountry
				if country == "" {
					pool := effectivePolicyMembers(snap, g)
					if eff := effectivePolicyExitNode(snap, g, pool); eff != "" {
						country = snap.NodeDetails[eff].Country
					}
				}
				return resolvedOutboundSummary{
					Text:    g.Name + " · " + policyType(c, g.Type),
					Country: country,
					Icon:    policyGlyph(g.Type),
					Ink:     accentInk,
				}
			}
		}
		return resolvedOutboundSummary{Text: widget.Tr(c, "策略已移除（回退默认）"), Icon: "layers", Ink: t.Warning}
	}

	if nid, ok := strings.CutPrefix(target, configgen.NodeTargetPrefix); ok {
		for _, p := range snap.Profiles {
			if p.ID == nid {
				return resolvedOutboundSummary{
					Text:    widget.Tr(c, "固定：") + p.Name,
					Country: snap.NodeDetails[p.ID].Country,
					Icon:    "lock",
					Ink:     accentInk,
				}
			}
		}
		return resolvedOutboundSummary{Text: widget.Tr(c, "节点已移除（回退默认）"), Icon: "server", Ink: t.Warning}
	}
	return resolvedOutboundSummary{Text: target, Icon: "server", Ink: accentInk}
}

// sceneRoutesPanel 渲染灵感源自 Bowel 路由组的「场景出口分流」矩阵，复用 vRay 策略组与固定节点。
func (r *Root) sceneRoutesPanel(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	accentInk := widget.AccentForeground(t)
	scenes := policy.SceneCatalog()
	customCount := 0
	for _, spec := range scenes {
		if v := strings.TrimSpace(snap.Settings.SceneRoutes[spec.ID]); v != "" && v != "follow" {
			customCount++
		}
	}

	widget.Panel(c, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Route()).Size(15, 15).TextColor(accentInk)
				ui.Text(c, widget.Tr(c, "场景出口分流")).Bold().FontSize(13.5)
			})
			if customCount > 0 {
				widget.Badge(c, fmt.Sprintf(widget.Tr(c, "%d 个场景独立分流"), customCount), accentInk)
			} else {
				widget.Badge(c, "按场景指派策略或节点", t.TextMuted)
			}
			ui.Spacer(c)
			ui.Text(c, widget.Tr(c, "策略负责「怎么选节点」，此处负责「哪类服务走哪个策略或固定节点」")).
				FontSize(11).TextColor(t.TextMuted).SingleLine()
			if widget.Button(c, "管理策略", widget.WithIcon(lucide.Layers())).Height(26).FontSize(11).Clicked() {
				r.cur, r.route = PageGroups, pageRoutes[PageGroups].ID
			}
		})

		// 2×2 高频业务场景卡片
		cols := 1
		if w-r.sidebarWidth() >= 660 {
			cols = 2
		}
		ui.Grid(c).Columns(cols).Gap(10).FillWidth().Children(func() {
			for _, spec := range scenes {
				r.sceneRouteCard(c, snap, spec)
			}
		})

		// 底部兜底「其他流量」默认出口栏
		defaultTarget := configgen.TagProxy
		if snap.Settings.ActiveGroup != "" {
			defaultTarget = configgen.PolicyTargetPrefix + snap.Settings.ActiveGroup
		} else if snap.Active != "" {
			defaultTarget = configgen.NodeTargetPrefix + snap.Active
		}
		defSummary := resolveOutboundSummary(c, snap, configgen.TagProxy, false)
		ui.Row(c).FillWidth().Padding(9, 12).Radius(10).
			Background(t.Background.Alpha(0.46)).Border(1, t.Border.Alpha(0.75)).
			Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Box(c).Size(26, 26).Radius(7).Center().Shrink(0).Background(t.Success.Alpha(0.14)).Children(func() {
				ui.Icon(c, lucide.Compass()).Size(13.5, 13.5).TextColor(t.Success)
			})
			ui.Column(c).Grow(1).Basis(180).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, "其他流量")).Bold().FontSize(12.5)
					widget.Badge(c, "默认兜底", t.Success)
				})
				ui.Text(c, widget.Tr(c, "未命中上方自定义规则、场景分流与国内直连的所有流量（如最低延迟策略或主力节点）")).
					FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			})
			r.sceneExitButton(c, "default", "其他流量", defaultTarget, defSummary, true)
		})
	}).Padding(15, 18).Gap(10).Border(1, t.Border)
}

func (r *Root) sceneRouteCard(c *ui.Context, snap app.Snapshot, spec policy.SceneSpec) {
	t := c.Theme()
	brand := ui.Hex(spec.ColorHex)
	rawTarget := strings.TrimSpace(snap.Settings.SceneRoutes[spec.ID])
	customized := rawTarget != "" && rawTarget != "follow"
	summary := resolveOutboundSummary(c, snap, rawTarget, true)

	border := t.Border.Alpha(0.8)
	bg := t.Background.Alpha(0.38)
	if customized {
		border = brand.Alpha(0.45)
		bg = brand.Alpha(0.05)
	}

	ui.Row(c).FillWidth().MinWidth(0).Padding(10, 12).Radius(11).
		Background(bg).Border(1, border).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(30, 30).Radius(8).Center().Shrink(0).Background(brand.Alpha(0.14)).Children(func() {
			ui.Icon(c, widget.Icon(spec.Icon)).Size(15, 15).TextColor(brand)
		})
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(2).Background(brand)
				ui.Text(c, widget.Tr(c, spec.Name)).Bold().FontSize(12.5).SingleLine()
			})
			ui.Text(c, spec.Subtitle).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Tooltip(spec.Subtitle)
		})
		r.sceneExitButton(c, spec.ID, spec.Name, rawTarget, summary, customized)
	})
}

func (r *Root) sceneExitButton(
	c *ui.Context,
	sceneID, sceneName, rawTarget string,
	summary resolvedOutboundSummary,
	highlighted bool,
) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label("场景出口 "+sceneName).
		Tooltip(widget.Tr(c, "点击为此场景指派策略组、固定节点或直连/拦截")).
		Height(30).Padding(0, 10).Radius(8).Shrink(0)
	bg, border := t.Surface, t.Border
	if highlighted {
		bg = summary.Ink.Alpha(0.11)
		border = summary.Ink.Alpha(0.42)
	}
	if btn.Hovered() {
		bg = t.SurfaceHover
	}
	btn.Background(bg).Border(1, border)
	btn.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if summary.Country != "" {
				regions.Flag(c, summary.Country, 15, 10)
			} else {
				ui.Icon(c, widget.Icon(summary.Icon)).Size(12.5, 12.5).TextColor(summary.Ink)
			}
			txt := ui.Text(c, summary.Text).FontSize(11.5).SingleLine().MaxWidth(168).TextColor(summary.Ink)
			if highlighted {
				txt.Bold()
			}
			ui.Icon(c, lucide.ChevronDown()).Size(12, 12).TextColor(t.TextMuted)
		})
	})
	if btn.Clicked() {
		if r.scenePickerOpen && r.scenePickerID == sceneID {
			r.scenePickerOpen = false
		} else {
			r.scenePickerID = sceneID
			r.scenePickerQuery = ""
			r.scenePickerAnchor = btn
			r.scenePickerOpen = true
			r.languageOpen = false
			r.lookOpen = false
			r.quickSwitchOpen = false
		}
	}
	if r.scenePickerOpen && r.scenePickerID == sceneID {
		r.scenePickerAnchor = btn
	}
	_ = rawTarget
}

type quickScenePolicyPreset struct {
	label       string
	policyName  string
	kind        string
	exitCountry string
}

func quickPresetsForScene(sceneID string) []quickScenePolicyPreset {
	switch sceneID {
	case "ai":
		return []quickScenePolicyPreset{
			{label: "一键新建「美国固定出口」策略", policyName: "美国固定出口", kind: "fixed", exitCountry: "US"},
			{label: "一键新建「美国最低延迟」策略", policyName: "美国最低延迟", kind: "url-test", exitCountry: "US"},
		}
	case "streaming":
		return []quickScenePolicyPreset{
			{label: "一键新建「日本固定出口」策略", policyName: "日本固定出口", kind: "fixed", exitCountry: "JP"},
			{label: "一键新建「新加坡最低延迟」策略", policyName: "新加坡最低延迟", kind: "url-test", exitCountry: "SG"},
		}
	case "dev":
		return []quickScenePolicyPreset{
			{label: "一键新建「开发手动选择」策略", policyName: "开发手动选择", kind: "select", exitCountry: ""},
		}
	case "social":
		return []quickScenePolicyPreset{
			{label: "一键新建「社交最低延迟」策略", policyName: "社交最低延迟", kind: "url-test", exitCountry: ""},
		}
	case "default":
		return []quickScenePolicyPreset{
			{label: "一键新建「全局最低延迟」策略", policyName: "全局最低延迟", kind: "url-test", exitCountry: ""},
			{label: "一键新建「全局手动选择」策略", policyName: "全局手动选择", kind: "select", exitCountry: ""},
		}
	default:
		return nil
	}
}

func (r *Root) scenePickerPopover(c *ui.Context, snap app.Snapshot) {
	if !r.scenePickerOpen || r.scenePickerID == "" {
		return
	}
	t := c.Theme()
	accentInk := widget.AccentForeground(t)
	sceneID := r.scenePickerID
	isDefault := sceneID == "default"
	sceneTitle := widget.Tr(c, "其他流量")
	currentTarget := ""
	if isDefault {
		if snap.Settings.ActiveGroup != "" {
			currentTarget = configgen.PolicyTargetPrefix + snap.Settings.ActiveGroup
		} else if snap.Active != "" {
			currentTarget = configgen.NodeTargetPrefix + snap.Active
		}
	} else if spec, ok := policy.SceneByID(sceneID); ok {
		sceneTitle = widget.Tr(c, spec.Name)
		currentTarget = strings.TrimSpace(snap.Settings.SceneRoutes[sceneID])
	} else {
		r.scenePickerOpen = false
		return
	}
	latencies := r.svc.Latencies()

	r.popover(c, r.scenePickerAnchor, &r.scenePickerOpen, func() {
		ui.Column(c).Width(304).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "为「%s」选择出口"), sceneTitle)).Bold().FontSize(13.5)
				ui.Spacer(c)
				widget.Badge(c, "即时生效", accentInk)
			})

			r.scroll.Scroll(c).FillWidth().MaxHeight(348).Children(func() {
				ui.Column(c).FillWidth().Gap(7).Children(func() {
					if !isDefault {
						for _, opt := range []struct {
							value, label string
							icon         string
							ink          ui.Color
						}{
							{value: "", label: "跟随其他流量（默认）", icon: "arrow-up-right", ink: t.Text},
							{value: configgen.TagDirect, label: "直接连接 (DIRECT)", icon: "globe", ink: t.Success},
							{value: configgen.TagBlock, label: "拦截拒绝 (BLOCK)", icon: "ban", ink: t.Danger},
						} {
							active := currentTarget == opt.value || (opt.value == "" && currentTarget == "follow")
							if scenePickerItem(c, "", opt.icon, widget.Tr(c, opt.label), "", opt.ink, active) {
								r.svc.SetSceneOutbound(sceneID, opt.value)
								r.scenePickerOpen = false
							}
						}
					}

					// 策略组选择 + 一键快捷建组
					ui.Divider(c)
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "走策略组")).Bold().FontSize(11).TextColor(t.TextMuted)
						ui.Spacer(c)
						ui.Text(c, fmt.Sprintf("%d", len(snap.Groups))).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted)
					})
					for _, g := range snap.Groups {
						val := configgen.PolicyTargetPrefix + g.ID
						active := currentTarget == val
						country := g.ExitCountry
						if country == "" {
							pool := effectivePolicyMembers(snap, g)
							if eff := effectivePolicyExitNode(snap, g, pool); eff != "" {
								country = snap.NodeDetails[eff].Country
							}
						}
						if scenePickerItem(c, country, policyGlyph(g.Type), g.Name, policyType(c, g.Type), accentInk, active) {
							r.svc.SetSceneOutbound(sceneID, val)
							r.scenePickerOpen = false
						}
					}
					if len(snap.Profiles) > 0 {
						availCountries := regions.Available(snap, "")
						for _, preset := range quickPresetsForScene(sceneID) {
							if preset.exitCountry != "" {
								hasCountry := false
								for _, opt := range availCountries {
									if strings.EqualFold(opt.Code, preset.exitCountry) && opt.Count > 0 {
										hasCountry = true
										break
									}
								}
								if !hasCountry {
									continue
								}
							}
							alreadyExists := false
							for _, g := range snap.Groups {
								if g.Name == preset.policyName || (preset.exitCountry != "" && strings.EqualFold(g.ExitCountry, preset.exitCountry) && g.Type == preset.kind) {
									alreadyExists = true
									break
								}
							}
							if alreadyExists {
								continue
							}
							btn := ui.ButtonBase(c).Label(widget.Tr(c, preset.label)).FillWidth().Height(29).
								Padding(0, 9).Radius(7).Background(t.Accent.Alpha(0.08)).Border(1, t.Accent.Alpha(0.32))
							if btn.Hovered() {
								btn.Background(t.Accent.Alpha(0.15))
							}
							btn.Children(func() {
								ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, lucide.Plus()).Size(12, 12).TextColor(accentInk)
									if preset.exitCountry != "" {
										regions.Flag(c, preset.exitCountry, 14, 10)
									}
									ui.Text(c, widget.Tr(c, preset.label)).FontSize(11).SingleLine().TextColor(accentInk)
								})
							})
							if btn.Clicked() {
								r.svc.CreateAndBindScenePolicy(sceneID, preset.policyName, preset.kind, preset.exitCountry)
								r.scenePickerOpen = false
							}
						}
					}

					// 直接绑定单个固定节点
					if len(snap.Profiles) > 0 {
						ui.Divider(c)
						ui.Text(c, widget.Tr(c, "或直接固定到单个节点")).Bold().FontSize(11).TextColor(t.TextMuted)
						widget.SearchInput(c, "搜索分流节点", &r.scenePickerQuery, "搜索节点名、国家或出口 IP").Height(28)
						nodes := filterProfilesWithDetails(snap.Profiles, snap.NodeDetails, r.scenePickerQuery)
						for _, p := range nodes {
							val := configgen.NodeTargetPrefix + p.ID
							active := currentTarget == val
							info := snap.NodeDetails[p.ID]
							meta := strings.ToUpper(p.Protocol)
							if lat := probe.Label(latencies[p.ID]); lat != "" {
								meta = lat
							}
							if scenePickerItem(c, info.Country, "server", p.Name, meta, accentInk, active) {
								r.svc.SetSceneOutbound(sceneID, val)
								r.scenePickerOpen = false
							}
						}
						if len(nodes) == 0 {
							ui.Text(c, widget.Tr(c, "没有匹配的节点")).FontSize(11).TextColor(t.TextMuted)
						}
					}
				})
			})
		})
	})
}

func scenePickerItem(
	c *ui.Context,
	country, iconName, title, trailing string,
	activeInk ui.Color,
	active bool,
) bool {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label("选择出口 "+title).FillWidth().Height(32).Padding(0, 9).Radius(7)
	bg := ui.Transparent
	if active {
		bg = activeInk.Alpha(0.14)
	} else if btn.Hovered() {
		bg = t.SurfaceHover
	}
	btn.Background(bg)
	if active {
		btn.Border(1, activeInk.Alpha(0.4))
	}
	btn.Children(func() {
		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
			if country != "" {
				regions.Flag(c, country, 15, 10)
			} else {
				ink := t.TextMuted
				if active {
					ink = activeInk
				}
				ui.Icon(c, widget.Icon(iconName)).Size(13, 13).TextColor(ink).Shrink(0)
			}
			txt := ui.Text(c, title).FontSize(12).SingleLine().Grow(1).Basis(0)
			if active {
				txt.Bold().TextColor(activeInk)
			}
			if trailing != "" {
				ui.Text(c, trailing).FontSize(10.5).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted).Shrink(0)
			}
			if active {
				ui.Icon(c, lucide.Check()).Size(13, 13).TextColor(activeInk).Shrink(0)
			}
		})
	})
	return btn.Clicked()
}

var _ = store.PolicyGroup{}
