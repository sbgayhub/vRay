package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (r *Root) visibleProfilesForNodes(snap app.Snapshot) []app.ProfileView {
	profiles := filterProfilesWithDetails(snap.Profiles, snap.NodeDetails, r.search)
	if r.nodeSource == "fav" {
		favs := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if p.Favorite {
				favs = append(favs, p)
			}
		}
		profiles = favs
	} else if r.nodeSource != "" {
		scoped := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			id := p.SourceID
			if id == "" || sourceName(snap, p) == "手动导入" {
				id = "manual"
			}
			if id == r.nodeSource {
				scoped = append(scoped, p)
			}
		}
		profiles = scoped
	}
	if r.nodeProtoFilter != "" {
		matched := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if strings.EqualFold(p.Protocol, r.nodeProtoFilter) {
				matched = append(matched, p)
			}
		}
		profiles = matched
	}
	if r.nodeCountryFilter != "" {
		matched := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if policy.MatchExitCountry(r.nodeCountryFilter, snap.NodeDetails[p.ID].Country) {
				matched = append(matched, p)
			}
		}
		profiles = matched
	}
	return profiles
}

func (r *Root) sortNodeProfiles(profiles []app.ProfileView, snap app.Snapshot, latencies map[string]probe.Latency) []app.ProfileView {
	if r.nodeSort != "ping" && r.nodeSort != "speed" {
		return profiles
	}
	sorted := append([]app.ProfileView(nil), profiles...)
	if r.nodeSort == "ping" {
		slices.SortStableFunc(sorted, func(a, b app.ProfileView) int {
			la, lb := latencies[a.ID], latencies[b.ID]
			aok, bok := la.State == probe.OK, lb.State == probe.OK
			if aok != bok {
				if aok {
					return -1
				}
				return 1
			}
			if !aok {
				return 0
			}
			if la.MS < lb.MS {
				return -1
			}
			if la.MS > lb.MS {
				return 1
			}
			return 0
		})
	} else if r.nodeSort == "speed" {
		slices.SortStableFunc(sorted, func(a, b app.ProfileView) int {
			sa, sb := snap.NodeSpeeds[a.ID].BytesPerSecond, snap.NodeSpeeds[b.ID].BytesPerSecond
			if sa > sb {
				return -1
			}
			if sa < sb {
				return 1
			}
			return 0
		})
	}
	return sorted
}

func (r *Root) nodes(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	latencies := r.svc.Latencies()
	history := r.svc.LatencyHistory()
	usages := r.nodeUsages(c, snap)
	filteredAll := filterProfilesWithDetails(snap.Profiles, snap.NodeDetails, r.search)
	profiles := r.sortNodeProfiles(r.visibleProfilesForNodes(snap), snap, latencies)
	sourceScope := r.nodeSource
	if sourceScope == "fav" {
		sourceScope = ""
	}
	groups := groupProfiles(snap, profiles, sourceScope)
	if r.nodeCollapsed == nil {
		r.nodeCollapsed = make(map[string]bool, len(groups))
	}
	rows := make([]nodeListRow, 0, len(profiles)+len(groups))
	for _, group := range groups {
		collapsed := r.nodeCollapsed[group.id]
		rows = append(rows, nodeListRow{group: &group, collapsed: collapsed})
		if !collapsed {
			for i := range group.profiles {
				p := group.profiles[i]
				rows = append(rows, nodeListRow{profile: &p})
			}
		}
	}
	if r.nodeDrawerOpen {
		exists := false
		for _, p := range snap.Profiles {
			if p.ID == r.selectedNode {
				exists = true
				break
			}
		}
		if !exists {
			r.nodeDrawerOpen = false
			r.selectedNode = ""
		}
	}
	if r.nodeDrawerOpen && !r.nodeMore && !r.editF.open && !r.sources.ImportOpen && c.Shortcut(0, ui.KeyEscape) {
		r.nodeDrawerOpen = false
	}

	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		r.nodeFilterToolbar(c, snap, filteredAll)

		if len(profiles) == 0 {
			title, hint := "没有匹配的节点", "换个关键词试试，或者清空搜索框。"
			if len(snap.Profiles) == 0 {
				title, hint = "还没有节点", "在「订阅」页粘贴分享链接或订阅地址即可导入。"
			} else if r.nodeSource == "fav" {
				title, hint = "还没有收藏节点", "点击节点列表左侧的星标即可将常用节点加入收藏。"
			} else if r.nodeSource != "" {
				title, hint = "此来源暂无节点", "可以选择其他订阅，或查看全部节点。"
			}
			widget.EmptyState(c, title, hint)
			return
		}

		drawerWidth := float32(364)
		if w < 1020 {
			drawerWidth = 304
		}

		// 全宽节点表格舞台 + 右侧按需滑出的详情抽屉（默认隐藏，点击节点展开，双击直接切换连接）。
		stage := ui.Box(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Clip().
			Radius(widget.CardRadius).Background(t.Surface).Border(1, t.Border)
		stage.Children(func() {
			ui.Column(c).Fill().MinHeight(0).Children(func() {
				if w >= 980 {
					nodeTableHeader(c)
				}
				r.nodeListState.Key = func(i int) any {
					if rows[i].group != nil {
						return "group:" + rows[i].group.id
					}
					return "node:" + rows[i].profile.ID
				}
				r.nodeListState.Label = func(i int) string {
					if rows[i].group != nil {
						return widget.Tr(c, rows[i].group.name)
					}
					return rows[i].profile.Name
				}
				r.scroll.List(c, &r.nodeListState, len(rows), func(i int) {
					entry := rows[i]
					if entry.group != nil {
						r.nodeGroupRow(c, *entry.group, entry.collapsed)
						return
					}
					p := *entry.profile
					r.nodeRow(c, snap, p, latencies[p.ID], history[p.ID], usages[p.ID])
				}).Label("节点列表").Grow(1).Basis(0).Padding(6, 8)
			})

			if r.nodeDrawerOpen && r.selectedNode != "" {
				r.nodeDetailDrawer(c, snap, latencies, usages[r.selectedNode], drawerWidth)
			}
		})
	})
}

func (r *Root) nodeFilterToolbar(c *ui.Context, snap app.Snapshot, filteredAll []app.ProfileView) {
	t := c.Theme()
	favCount := 0
	manualCount := 0
	for _, p := range filteredAll {
		if p.Favorite {
			favCount++
		}
		if p.SourceID == "" || sourceName(snap, p) == "手动导入" {
			manualCount++
		}
	}

	ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		allOpts := []widget.ButtonOption{}
		if r.nodeSource == "" {
			allOpts = append(allOpts, widget.Tinted())
		}
		if widget.Button(c, fmt.Sprintf(widget.Tr(c, "全部 (%d)"), len(filteredAll)), allOpts...).
			Label("筛选来源 全部").Height(28).FontSize(11).Clicked() {
			r.nodeSource = ""
			r.nodeListState.ScrollTo(0, ui.Start)
		}

		favOpts := []widget.ButtonOption{widget.WithIcon(lucide.Star())}
		if r.nodeSource == "fav" {
			favOpts = append(favOpts, widget.Tinted())
		}
		if widget.Button(c, fmt.Sprintf(widget.Tr(c, "收藏 (%d)"), favCount), favOpts...).
			Label("筛选来源 收藏").Height(28).FontSize(11).Clicked() {
			r.nodeSource = "fav"
			r.nodeListState.ScrollTo(0, ui.Start)
		}

		for _, src := range snap.Sources {
			opts := []widget.ButtonOption{}
			if r.nodeSource == src.ID {
				opts = append(opts, widget.Tinted())
			}
			if widget.Button(c, fmt.Sprintf("%s (%d)", src.Name, src.NodeCount), opts...).
				Label("筛选来源 " + src.Name).Height(28).FontSize(11).Clicked() {
				r.nodeSource = src.ID
				r.nodeListState.ScrollTo(0, ui.Start)
			}
		}

		if manualCount > 0 {
			opts := []widget.ButtonOption{}
			if r.nodeSource == "manual" {
				opts = append(opts, widget.Tinted())
			}
			if widget.Button(c, fmt.Sprintf("%s (%d)", widget.Tr(c, "手动导入"), manualCount), opts...).
				Label("筛选来源 " + widget.Tr(c, "手动导入")).Height(28).FontSize(11).Clicked() {
				r.nodeSource = "manual"
				r.nodeListState.ScrollTo(0, ui.Start)
			}
		}

		ui.Spacer(c)
		if r.nodeDedupeMsg != "" && c.Now().Before(r.nodeDedupeUntil) {
			widget.Badge(c, r.nodeDedupeMsg, t.Success)
		}
		if len(snap.Profiles) > 1 {
			if widget.Button(c, "清理去重", widget.WithIcon(lucide.Eraser())).Label("清理重复节点").
				Tooltip(widget.Tr(c, "按协议与地址端口清理重复节点（保护当前连接节点）")).Height(28).FontSize(11).Clicked() {
				removed, err := r.svc.CleanAndDedupeProfiles()
				if err != nil {
					r.nodeDedupeMsg = err.Error()
				} else if removed > 0 {
					r.nodeDedupeMsg = fmt.Sprintf(widget.Tr(c, "已清理 %d 个重复节点"), removed)
				} else {
					r.nodeDedupeMsg = widget.Tr(c, "无重复节点")
				}
				r.nodeDedupeUntil = c.Now().Add(3 * time.Second)
			}
		}
		ui.Row(c).Height(28).Gap(2).Padding(2).Radius(8).AlignItems(ui.Center).
			Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
			for _, item := range []struct{ label, mode string }{
				{"默认顺序", ""},
				{"按延迟 ↑", "ping"},
				{"按速度 ↓", "speed"},
			} {
				active := r.nodeSort == item.mode
				bg, ink := ui.Transparent, t.TextMuted
				if active {
					bg, ink = t.Surface, t.Text
				}
				seg := ui.ButtonBase(c).Label("节点排序 "+item.label).Height(22).Padding(0, 9).
					Radius(6).Background(bg)
				if seg.Hovered() && !active {
					seg.Background(t.SurfaceHover)
				}
				seg.Children(func() {
					txt := ui.Text(c, widget.Tr(c, item.label)).FontSize(11).SingleLine().TextColor(ink)
					if active {
						txt.Bold()
					}
				})
				if seg.Clicked() {
					r.nodeSort = item.mode
				}
			}
		})
	})

	// 协议与实测出口国家次级筛选栏（仅在节点池存在多个协议或已测出口国家时显示，避免空占位）。
	var protos []string
	seenProto := map[string]bool{}
	for _, p := range filteredAll {
		pr := strings.ToLower(strings.TrimSpace(p.Protocol))
		if pr != "" && !seenProto[pr] {
			seenProto[pr] = true
			protos = append(protos, pr)
		}
	}
	slices.Sort(protos)
	countries := regions.Available(snap, r.nodeCountryFilter)
	if len(protos) > 1 || len(countries) > 0 || r.nodeProtoFilter != "" || r.nodeCountryFilter != "" {
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if len(protos) > 1 || r.nodeProtoFilter != "" {
				ui.Text(c, widget.Tr(c, "协议")).FontSize(10.5).TextColor(t.TextMuted)
				allProtoOpts := []widget.ButtonOption{}
				if r.nodeProtoFilter == "" {
					allProtoOpts = append(allProtoOpts, widget.Tinted())
				}
				if widget.Button(c, "全部", allProtoOpts...).Label("筛选协议 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					r.nodeProtoFilter = ""
					r.nodeListState.ScrollTo(0, ui.Start)
				}
				for _, pr := range protos {
					opts := []widget.ButtonOption{}
					if strings.EqualFold(r.nodeProtoFilter, pr) {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, strings.ToUpper(pr), opts...).Label("筛选协议 "+pr).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
						if strings.EqualFold(r.nodeProtoFilter, pr) {
							r.nodeProtoFilter = ""
						} else {
							r.nodeProtoFilter = pr
						}
						r.nodeListState.ScrollTo(0, ui.Start)
					}
				}
			}
			if len(countries) > 0 || r.nodeCountryFilter != "" {
				ui.Text(c, widget.Tr(c, "出口")).FontSize(10.5).TextColor(t.TextMuted)
				allCCOpts := []widget.ButtonOption{}
				if r.nodeCountryFilter == "" {
					allCCOpts = append(allCCOpts, widget.Tinted())
				}
				if widget.Button(c, "全部", allCCOpts...).Label("筛选出口 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					r.nodeCountryFilter = ""
					r.nodeListState.ScrollTo(0, ui.Start)
				}
				for _, cc := range countries {
					opts := []widget.ButtonOption{}
					if policy.MatchExitCountry(r.nodeCountryFilter, cc.Code) {
						opts = append(opts, widget.Tinted())
					}
					label := fmt.Sprintf("%s (%d)", regions.DisplayName(c, cc.Code), cc.Count)
					if widget.Button(c, label, opts...).Label("筛选出口 "+cc.Code).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
						if policy.MatchExitCountry(r.nodeCountryFilter, cc.Code) {
							r.nodeCountryFilter = ""
						} else {
							r.nodeCountryFilter = cc.Code
						}
						r.nodeListState.ScrollTo(0, ui.Start)
					}
				}
			}
		})
	}
}

type nodeGroup struct {
	id       string
	name     string
	profiles []app.ProfileView
	total    int
}

type nodeListRow struct {
	group     *nodeGroup
	profile   *app.ProfileView
	collapsed bool
}

func groupProfiles(snap app.Snapshot, profiles []app.ProfileView, sourceID string) []nodeGroup {
	byID := make(map[string][]app.ProfileView, len(snap.Sources)+1)
	for _, profile := range profiles {
		id := profile.SourceID
		if id == "" || sourceName(snap, profile) == "手动导入" {
			id = "manual"
		}
		if sourceID != "" && sourceID != id {
			continue
		}
		byID[id] = append(byID[id], profile)
	}

	groups := make([]nodeGroup, 0, len(byID))
	used := make(map[string]bool, len(byID))
	for _, source := range snap.Sources {
		members := byID[source.ID]
		if len(members) == 0 {
			continue
		}
		groups = append(groups, nodeGroup{id: source.ID, name: source.Name, profiles: members, total: source.NodeCount})
		used[source.ID] = true
	}
	if members := byID["manual"]; len(members) > 0 {
		groups = append(groups, nodeGroup{id: "manual", name: "手动导入", profiles: members, total: len(members)})
		used["manual"] = true
	}
	for id, members := range byID {
		if used[id] {
			continue
		}
		name := "其他来源"
		if len(members) > 0 {
			name = sourceName(snap, members[0])
		}
		groups = append(groups, nodeGroup{id: id, name: name, profiles: members, total: len(members)})
	}
	return groups
}

func sourceName(snap app.Snapshot, profile app.ProfileView) string {
	for _, source := range snap.Sources {
		if source.ID == profile.SourceID && source.ID != "" {
			return source.Name
		}
	}
	if profile.SourceName != "" {
		return profile.SourceName
	}
	return "手动导入"
}

func (r *Root) nodeGroupRow(c *ui.Context, group nodeGroup, collapsed bool) {
	t := c.Theme()
	name := widget.Tr(c, group.name)
	glyph, state := "chevron-down", "收起"
	if collapsed {
		glyph, state = "chevron-right", "展开"
	}
	button := ui.ButtonBase(c).Label(widget.Tr(c, state)+" "+name).FillWidth().Height(34).
		Margin(2, 0).Padding(0, 10).Radius(8).Background(t.SurfaceHover.Alpha(0.75)).TextColor(t.Text)
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, widget.Icon(glyph)).Size(14, 14).TextColor(t.TextMuted)
			ui.Text(c, name).Bold().FontSize(12).SingleLine().Grow(1).Basis(0)
			count := fmt.Sprintf("%d 个", group.total)
			if group.total != len(group.profiles) {
				count = fmt.Sprintf("%d / %d 个", len(group.profiles), group.total)
			}
			ui.Text(c, count).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
		})
	})
	if button.Clicked() {
		if r.nodeCollapsed == nil {
			r.nodeCollapsed = map[string]bool{}
		}
		r.nodeCollapsed[group.id] = !collapsed
		r.nodeSel = -1
		c.After(time.Millisecond)
	}
}

func nodeTableHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(36).Padding(0, 20, 0, 18).Gap(10).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Box(c).Width(24).Shrink(0)
		ui.Text(c, widget.Tr(c, "节点名称")).Grow(1).Basis(0).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "协议")).Width(88).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "出口地址 / 国家地区")).Width(188).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "最近 10 次")).Width(72).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "延迟")).Width(64).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "下载速度")).Width(78).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, widget.Tr(c, "正在用")).Width(92).FontSize(11).TextColor(t.TextMuted)
	})
}

func nodeSourceName(c *ui.Context, snap app.Snapshot, p app.ProfileView) string {
	for _, source := range snap.Sources {
		if source.ID == p.SourceID && source.ID != "" {
			return source.Name
		}
	}
	if p.SourceName != "" && p.SourceName != "手动导入" {
		return p.SourceName
	}
	return widget.Tr(c, "手动导入")
}

func (r *Root) nodeRow(
	c *ui.Context,
	snap app.Snapshot,
	p app.ProfileView,
	latency probe.Latency,
	hist []int64,
	usedBy []nodeUsageTag,
) {
	t := c.Theme()
	w, _ := c.Size()
	isActive := snap.Phase == app.PhaseConnected && snap.Settings.ActiveGroup == "" && snap.Active == p.ID
	isInspected := r.nodeDrawerOpen && p.ID == r.selectedNode
	background := ui.Transparent
	if isInspected {
		background = t.Accent.Alpha(0.13)
	} else if isActive {
		background = t.Success.Alpha(0.08)
	}
	info := snap.NodeDetails[p.ID]
	exitText := widget.Tr(c, nodeExitLabel(info))
	label := probe.Label(latency)
	speedResult := snap.NodeSpeeds[p.ID]
	speed := widget.Tr(c, nodeDownloadLabel(speedResult))
	if label == "" {
		label = "未测速"
	}

	wrap := ui.Row(c).FillWidth().Margin(1, 0).Padding(0, 10).Radius(9).
		Background(background).Gap(8).AlignItems(ui.Center)
	wrap.Children(func() {
		starLabel := "收藏节点 " + p.Name
		starText := "☆"
		starInk := t.TextMuted
		if p.Favorite {
			starLabel = "取消收藏 " + p.Name
			starText = "★"
			starInk = t.Warning
		}
		starBtn := ui.ButtonBase(c).Label(starLabel).Tooltip(widget.Tr(c, "收藏或取消收藏节点")).
			Size(24, 30).Shrink(0).Center().Radius(6).Background(ui.Transparent)
		if starBtn.Hovered() {
			starBtn.Background(t.SurfaceHover)
		}
		starBtn.Children(func() {
			ui.Text(c, starText).FontSize(13).TextColor(starInk)
		})
		if starBtn.Clicked() {
			r.svc.SetProfileFavorite(p.ID, !p.Favorite)
		}

		row := ui.ButtonBase(c).Label(p.Name).
			Tooltip(widget.Tr(c, "单击打开右侧节点详情抽屉 · 双击直接切换连接")).
			Grow(1).Basis(0).Padding(8, 2).Radius(8).Background(ui.Transparent).TextColor(t.Text)
		if row.Hovered() && !isInspected {
			wrap.Background(t.SurfaceHover)
		}
		row.Children(func() {
			if w >= 980 {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).Basis(0).Gap(7).AlignItems(ui.Center).Children(func() {
						if isActive {
							ui.Box(c).Size(7, 7).Shrink(0).Radius(3.5).Background(t.Success)
						}
						ui.Text(c, p.Name).Bold().FontSize(12.5).SingleLine().Tooltip(p.Name)
						if isActive {
							widget.Badge(c, "当前", t.Success)
						}
					})
					ui.Text(c, strings.ToUpper(p.Protocol)).Width(88).FontSize(10.5).Bold().FontFeatures("tnum").SingleLine().TextColor(widget.AccentForeground(t))
					ui.Row(c).Width(188).Gap(7).AlignItems(ui.Center).Children(func() {
						if info.IP != "" {
							regions.Flag(c, info.Country, 18, 12)
							if info.Country != "" {
								ui.Text(c, regions.DisplayName(c, info.Country)).FontSize(11).SingleLine().Shrink(0).TextColor(t.TextMuted)
							}
							ui.Text(c, info.IP).FontSize(11.5).FontFeatures("tnum").SingleLine().Grow(1).Basis(0).Tooltip(info.IP)
						} else {
							regions.Flag(c, "UN", 18, 12)
							ui.Text(c, exitText).FontSize(11.5).SingleLine().TextColor(t.TextMuted)
						}
					})
					ui.Box(c).Width(72).Shrink(0).Children(func() {
						nodeLatencyMiniBars(c, hist)
					})
					ui.Text(c, widget.Tr(c, label)).Width(64).FontSize(11.5).FontFeatures("tnum").SingleLine().TextColor(latencyColor(t, latency))
					speedColor := t.TextMuted
					if speedResult.Running {
						speedColor = widget.AccentForeground(t)
					} else if !speedResult.CheckedAt.IsZero() {
						speedColor = t.Text
					}
					ui.Text(c, speed).Width(78).FontSize(11.5).FontFeatures("tnum").SingleLine().TextColor(speedColor)
					ui.Box(c).Width(92).Shrink(0).Children(func() {
						nodeUsedByCell(c, usedBy)
					})
				})
			} else {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if isActive {
							ui.Box(c).Size(7, 7).Shrink(0).Radius(3.5).Background(t.Success)
						}
						ui.Text(c, p.Name).Bold().FontSize(12.5).SingleLine().Grow(1).Basis(0)
						ui.Text(c, strings.ToUpper(p.Protocol)).FontSize(10).Bold().TextColor(widget.AccentForeground(t))
						ui.Text(c, widget.Tr(c, label)).FontSize(10.5).FontFeatures("tnum").TextColor(latencyColor(t, latency))
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if info.IP != "" {
							regions.Flag(c, info.Country, 16, 11)
							if info.Country != "" {
								ui.Text(c, regions.DisplayName(c, info.Country)).FontSize(11).SingleLine().TextColor(t.TextMuted)
							}
							ui.Text(c, info.IP).FontSize(11).FontFeatures("tnum").SingleLine().Grow(1).Basis(0)
						} else {
							regions.Flag(c, "UN", 16, 11)
							ui.Text(c, exitText).FontSize(11).SingleLine().Grow(1).Basis(0).TextColor(t.TextMuted)
						}
						ui.Text(c, speed).FontSize(11).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
						if len(hist) > 0 {
							nodeLatencyMiniBars(c, hist)
						}
					})
				})
			}
		})

		if row.DoubleClicked() {
			r.selectedNode = p.ID
			if snap.Settings.ActiveGroup != "" {
				r.svc.SetPolicy("", "", false)
			}
			r.svc.UseProfile(p.ID)
		} else if row.Clicked() {
			if r.nodeDrawerOpen && r.selectedNode == p.ID {
				r.nodeDrawerOpen = false
			} else {
				r.selectedNode = p.ID
				r.nodeDrawerOpen = true
				r.svc.InspectSelectedNode(p.ID)
			}
		}
	})
}

func nodeDownloadLabel(result app.DownloadTest) string {
	if result.Running {
		if result.CurrentBytesPerSecond > 0 {
			return rateLabel(result.CurrentBytesPerSecond)
		}
		return "测速中…"
	}
	if !result.CheckedAt.IsZero() {
		return rateLabel(result.BytesPerSecond)
	}
	if result.Error != "" {
		return "未完成"
	}
	return "未测速"
}

func nodeExitLabel(info app.IPDetails) string {
	if info.IP != "" {
		return info.IP
	}
	if info.Loading {
		return "查询中…"
	}
	if info.Error != "" {
		return "查询失败"
	}
	return "未查询"
}

func latencyColor(t *ui.Theme, latency probe.Latency) ui.Color {
	if latency.State == probe.OK {
		if latency.MS >= 600 {
			return t.Danger
		}
		if latency.MS >= 220 {
			return t.Warning
		}
		return t.Success
	}
	if latency.State == probe.Failed {
		return t.Danger
	}
	return t.TextMuted
}

// nodeLatencyMiniBars 绘制参考 Bowel 的最近 10 次延迟测试迷你柱状图：
// 左侧淡色短横表示尚未填满的槽位，低延迟呈平稳短圆点/短柱，高延迟渐变为琥珀长柱，超时/失败呈红色满高警示柱。
func nodeLatencyMiniBars(c *ui.Context, hist []int64) {
	t := c.Theme()
	if len(hist) > store.MaxLatencyHistory {
		hist = hist[len(hist)-store.MaxLatencyHistory:]
	}
	tip := latencyHistorySummary(c, hist)
	ui.Row(c).Label("最近10次延迟图").Height(14).Gap(2).AlignItems(ui.End).Tooltip(tip).Children(func() {
		untested := store.MaxLatencyHistory - len(hist)
		for range untested {
			ui.Box(c).Size(3.5, 2).Radius(1).Background(t.TextMuted.Alpha(0.22))
		}
		for _, ms := range hist {
			h, col := latencyBarVisual(t, ms)
			ui.Box(c).Size(3.5, h).Radius(1.75).Background(col)
		}
	})
}

func latencyBarVisual(t *ui.Theme, ms int64) (float32, ui.Color) {
	if ms < 0 {
		return 14, t.Danger
	}
	// 低延迟（<= 90ms）呈低矮紧凑圆点，延迟越高柱体越长并过渡为琥珀/红色。
	switch {
	case ms < 90:
		return 3.5 + float32(ms)/90.0*2.0, t.Success.Alpha(0.88)
	case ms < 220:
		return 5.5 + float32(ms-90)/130.0*3.5, t.Success.Alpha(0.88)
	case ms < 500:
		return 9.0 + float32(ms-220)/280.0*3.5, t.Warning.Alpha(0.92)
	default:
		extra := min(float32(1.5), float32(ms-500)/500.0*1.5)
		return 12.5 + extra, t.Danger.Alpha(0.92)
	}
}

func latencyHistorySummary(c *ui.Context, hist []int64) string {
	if len(hist) == 0 {
		return widget.Tr(c, "最近 10 次：尚未测速")
	}
	var okCount, failCount int
	var sum, best int64
	for _, ms := range hist {
		if ms < 0 {
			failCount++
			continue
		}
		okCount++
		sum += ms
		if okCount == 1 || ms < best {
			best = ms
		}
	}
	if failCount == 0 {
		avg := sum / int64(max(1, okCount))
		return fmt.Sprintf(widget.Tr(c, "最近 %d 次：全部连通 · 平均 %d ms · 最快 %d ms"), len(hist), avg, best)
	}
	if okCount == 0 {
		return fmt.Sprintf(widget.Tr(c, "最近 %d 次：全部超时失败"), len(hist))
	}
	avg := sum / int64(okCount)
	return fmt.Sprintf(widget.Tr(c, "最近 %d 次：失败 %d 次 · 平均 %d ms"), len(hist), failCount, avg)
}

func nodeUsedByCell(c *ui.Context, tags []nodeUsageTag) {
	t := c.Theme()
	if len(tags) == 0 {
		ui.Text(c, "—").FontSize(11).TextColor(t.TextMuted.Alpha(0.5))
		return
	}
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = tag.Name
	}
	fullTip := strings.Join(names, "、")
	first := tags[0]
	ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Tooltip(fullTip).Children(func() {
		ui.Box(c).Size(7, 7).Radius(2).Shrink(0).Background(first.Color)
		ui.Text(c, first.Name).FontSize(11).SingleLine().Grow(1).Basis(0).TextColor(t.Text)
		if rest := len(tags) - 1; rest > 0 {
			ui.Box(c).Padding(1, 5).Radius(5).Shrink(0).Background(t.SurfaceHover).Children(func() {
				ui.Text(c, fmt.Sprintf("+%d", rest)).FontSize(10).Bold().FontFeatures("tnum").TextColor(t.TextMuted)
			})
		}
	})
}

// searchBox 是节点搜索框：只有一层外框，而非框中框。
//
// 边框由这一行绘制。TextInputBase 不绘制内边距、背景、边框或圆角，
// 因此唯一可见的边就是这里设置的边框（mygo 自带的 TextInput 会在其中再加一层边框）。
func (r *Root) searchBox(c *ui.Context) {
	widget.SearchInput(c, "搜索节点", &r.search, "搜索名称、地址或协议")
}

// countLabel 说明已显示的节点数与总数。
func countLabel(shown, total int) string {
	if shown == total {
		return fmt.Sprintf("共 %d 个节点", total)
	}
	return fmt.Sprintf("显示 %d / %d 个节点", shown, total)
}

// filterProfiles 返回匹配查询的节点，匹配名称、地址、协议和订阅来源。
// 查询为空时保留全部节点。
func filterProfiles(list []app.ProfileView, query string) []app.ProfileView {
	return filterProfilesWithDetails(list, nil, query)
}

// filterProfilesWithDetails 同时匹配节点名称、入口地址、协议、订阅来源以及已持久化的实测出口 IP 与国家地区。
func filterProfilesWithDetails(list []app.ProfileView, details map[string]app.IPDetails, query string) []app.ProfileView {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]app.ProfileView, len(list))
		copy(out, list)
		return out
	}
	out := make([]app.ProfileView, 0, len(list))
	for _, p := range list {
		hay := strings.ToLower(p.Name + " " + p.Address + " " + p.Protocol + " " + p.SourceName)
		if details != nil {
			info := details[p.ID]
			if info.IP != "" || info.Country != "" || info.Region != "" || info.City != "" {
				hay += " " + strings.ToLower(info.IP+" "+info.Country+" "+info.Region+" "+info.City)
			}
		}
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}
