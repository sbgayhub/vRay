package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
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
			if app.MatchExitCountry(r.nodeCountryFilter, snap.NodeDetails[p.ID].Country) {
				matched = append(matched, p)
			}
		}
		profiles = matched
	}
	return profiles
}

func (r *Root) sortNodeProfiles(profiles []app.ProfileView, snap app.Snapshot, latencies map[string]app.Latency) []app.ProfileView {
	if r.nodeSort != "ping" && r.nodeSort != "speed" {
		return profiles
	}
	sorted := append([]app.ProfileView(nil), profiles...)
	if r.nodeSort == "ping" {
		slices.SortStableFunc(sorted, func(a, b app.ProfileView) int {
			la, lb := latencies[a.ID], latencies[b.ID]
			aok, bok := la.State == app.LatencyOK, lb.State == app.LatencyOK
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
	if r.nodeDrawerOpen && !r.nodeMore && !r.editF.open && !r.importOpen && c.Shortcut(0, ui.KeyEscape) {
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
			r.emptyState(c, title, hint)
			return
		}

		drawerWidth := float32(364)
		if w < 1020 {
			drawerWidth = 304
		}

		// 全宽节点表格舞台 + 右侧按需滑出的详情抽屉（默认隐藏，点击节点展开，双击直接切换连接）。
		stage := ui.Box(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Clip().
			Radius(cardRadius).Background(t.Surface).Border(1, t.Border)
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
						return tr(c, rows[i].group.name)
					}
					return rows[i].profile.Name
				}
				r.vList(c, &r.nodeListState, len(rows), func(i int) {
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
		allOpts := []buttonOption{}
		if r.nodeSource == "" {
			allOpts = append(allOpts, tinted())
		}
		if textButton(c, fmt.Sprintf(tr(c, "全部 (%d)"), len(filteredAll)), allOpts...).
			Label("筛选来源 全部").Height(28).FontSize(11).Clicked() {
			r.nodeSource = ""
			r.nodeListState.ScrollTo(0, ui.Start)
		}

		favOpts := []buttonOption{withIcon(lucide.Star())}
		if r.nodeSource == "fav" {
			favOpts = append(favOpts, tinted())
		}
		if textButton(c, fmt.Sprintf(tr(c, "收藏 (%d)"), favCount), favOpts...).
			Label("筛选来源 收藏").Height(28).FontSize(11).Clicked() {
			r.nodeSource = "fav"
			r.nodeListState.ScrollTo(0, ui.Start)
		}

		for _, src := range snap.Sources {
			opts := []buttonOption{}
			if r.nodeSource == src.ID {
				opts = append(opts, tinted())
			}
			if textButton(c, fmt.Sprintf("%s (%d)", src.Name, src.NodeCount), opts...).
				Label("筛选来源 " + src.Name).Height(28).FontSize(11).Clicked() {
				r.nodeSource = src.ID
				r.nodeListState.ScrollTo(0, ui.Start)
			}
		}

		if manualCount > 0 {
			opts := []buttonOption{}
			if r.nodeSource == "manual" {
				opts = append(opts, tinted())
			}
			if textButton(c, fmt.Sprintf("%s (%d)", tr(c, "手动导入"), manualCount), opts...).
				Label("筛选来源 " + tr(c, "手动导入")).Height(28).FontSize(11).Clicked() {
				r.nodeSource = "manual"
				r.nodeListState.ScrollTo(0, ui.Start)
			}
		}

		ui.Spacer(c)
		if r.nodeDedupeMsg != "" && c.Now().Before(r.nodeDedupeUntil) {
			pillBadge(c, r.nodeDedupeMsg, t.Success)
		}
		if len(snap.Profiles) > 1 {
			if textButton(c, "清理去重", withIcon(lucide.Eraser())).Label("清理重复节点").
				Tooltip(tr(c, "按协议与地址端口清理重复节点（保护当前连接节点）")).Height(28).FontSize(11).Clicked() {
				removed, err := r.svc.CleanAndDedupeProfiles()
				if err != nil {
					r.nodeDedupeMsg = err.Error()
				} else if removed > 0 {
					r.nodeDedupeMsg = fmt.Sprintf(tr(c, "已清理 %d 个重复节点"), removed)
				} else {
					r.nodeDedupeMsg = tr(c, "无重复节点")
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
					txt := ui.Text(c, tr(c, item.label)).FontSize(11).SingleLine().TextColor(ink)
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
	countries := availableExitCountries(snap, r.nodeCountryFilter)
	if len(protos) > 1 || len(countries) > 0 || r.nodeProtoFilter != "" || r.nodeCountryFilter != "" {
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if len(protos) > 1 || r.nodeProtoFilter != "" {
				ui.Text(c, tr(c, "协议")).FontSize(10.5).TextColor(t.TextMuted)
				allProtoOpts := []buttonOption{}
				if r.nodeProtoFilter == "" {
					allProtoOpts = append(allProtoOpts, tinted())
				}
				if textButton(c, "全部", allProtoOpts...).Label("筛选协议 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					r.nodeProtoFilter = ""
					r.nodeListState.ScrollTo(0, ui.Start)
				}
				for _, pr := range protos {
					opts := []buttonOption{}
					if strings.EqualFold(r.nodeProtoFilter, pr) {
						opts = append(opts, tinted())
					}
					if textButton(c, strings.ToUpper(pr), opts...).Label("筛选协议 "+pr).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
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
				ui.Text(c, tr(c, "出口")).FontSize(10.5).TextColor(t.TextMuted)
				allCCOpts := []buttonOption{}
				if r.nodeCountryFilter == "" {
					allCCOpts = append(allCCOpts, tinted())
				}
				if textButton(c, "全部", allCCOpts...).Label("筛选出口 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					r.nodeCountryFilter = ""
					r.nodeListState.ScrollTo(0, ui.Start)
				}
				for _, cc := range countries {
					opts := []buttonOption{}
					if app.MatchExitCountry(r.nodeCountryFilter, cc.Code) {
						opts = append(opts, tinted())
					}
					label := fmt.Sprintf("%s (%d)", countryDisplayName(c, cc.Code), cc.Count)
					if textButton(c, label, opts...).Label("筛选出口 "+cc.Code).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
						if app.MatchExitCountry(r.nodeCountryFilter, cc.Code) {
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
	name := tr(c, group.name)
	glyph, state := "chevron-down", "收起"
	if collapsed {
		glyph, state = "chevron-right", "展开"
	}
	button := ui.ButtonBase(c).Label(tr(c, state)+" "+name).FillWidth().Height(34).
		Margin(2, 0).Padding(0, 10).Radius(8).Background(t.SurfaceHover.Alpha(0.75)).TextColor(t.Text)
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucideSVG(glyph)).Size(14, 14).TextColor(t.TextMuted)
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
		ui.Text(c, tr(c, "节点名称")).Grow(1).Basis(0).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "协议")).Width(88).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "出口地址 / 国家地区")).Width(188).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "最近 10 次")).Width(72).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "延迟")).Width(64).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "下载速度")).Width(78).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, tr(c, "正在用")).Width(92).FontSize(11).TextColor(t.TextMuted)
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
	return tr(c, "手动导入")
}

func (r *Root) nodeRow(
	c *ui.Context,
	snap app.Snapshot,
	p app.ProfileView,
	latency app.Latency,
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
	exitText := tr(c, nodeExitLabel(info))
	label := app.LatencyLabel(latency)
	speedResult := snap.NodeSpeeds[p.ID]
	speed := tr(c, nodeDownloadLabel(speedResult))
	if label == "" {
		if strings.EqualFold(p.Protocol, "hysteria2") || strings.EqualFold(p.Protocol, "hysteria") {
			label = "QUIC"
		} else {
			label = "未测速"
		}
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
		starBtn := ui.ButtonBase(c).Label(starLabel).Tooltip(tr(c, "收藏或取消收藏节点")).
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
			Tooltip(tr(c, "单击打开右侧节点详情抽屉 · 双击直接切换连接")).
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
							pillBadge(c, "当前", t.Success)
						}
					})
					ui.Text(c, strings.ToUpper(p.Protocol)).Width(88).FontSize(10.5).Bold().FontFeatures("tnum").SingleLine().TextColor(accentForeground(t))
					ui.Row(c).Width(188).Gap(7).AlignItems(ui.Center).Children(func() {
						if info.IP != "" {
							countryFlag(c, info.Country, 18, 12)
							if info.Country != "" {
								ui.Text(c, countryDisplayName(c, info.Country)).FontSize(11).SingleLine().Shrink(0).TextColor(t.TextMuted)
							}
							ui.Text(c, info.IP).FontSize(11.5).FontFeatures("tnum").SingleLine().Grow(1).Basis(0).Tooltip(info.IP)
						} else {
							countryFlag(c, "UN", 18, 12)
							ui.Text(c, exitText).FontSize(11.5).SingleLine().TextColor(t.TextMuted)
						}
					})
					ui.Box(c).Width(72).Shrink(0).Children(func() {
						isQUIC := strings.EqualFold(p.Protocol, "hysteria2") || strings.EqualFold(p.Protocol, "hysteria")
						nodeLatencyMiniBars(c, hist, isQUIC)
					})
					ui.Text(c, tr(c, label)).Width(64).FontSize(11.5).FontFeatures("tnum").SingleLine().TextColor(latencyColor(t, latency))
					speedColor := t.TextMuted
					if speedResult.Running {
						speedColor = accentForeground(t)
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
						ui.Text(c, strings.ToUpper(p.Protocol)).FontSize(10).Bold().TextColor(accentForeground(t))
						ui.Text(c, tr(c, label)).FontSize(10.5).FontFeatures("tnum").TextColor(latencyColor(t, latency))
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if info.IP != "" {
							countryFlag(c, info.Country, 16, 11)
							if info.Country != "" {
								ui.Text(c, countryDisplayName(c, info.Country)).FontSize(11).SingleLine().TextColor(t.TextMuted)
							}
							ui.Text(c, info.IP).FontSize(11).FontFeatures("tnum").SingleLine().Grow(1).Basis(0)
						} else {
							countryFlag(c, "UN", 16, 11)
							ui.Text(c, exitText).FontSize(11).SingleLine().Grow(1).Basis(0).TextColor(t.TextMuted)
						}
						ui.Text(c, speed).FontSize(11).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
						if len(hist) > 0 {
							nodeLatencyMiniBars(c, hist, false)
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

func latencyColor(t *ui.Theme, latency app.Latency) ui.Color {
	if latency.State == app.LatencyOK {
		if latency.MS >= 600 {
			return t.Danger
		}
		if latency.MS >= 220 {
			return t.Warning
		}
		return t.Success
	}
	if latency.State == app.LatencyFailed {
		return t.Danger
	}
	return t.TextMuted
}

// nodeLatencyMiniBars 绘制参考 Bowel 的最近 10 次延迟测试迷你柱状图：
// 左侧淡色短横表示尚未填满的槽位，低延迟呈平稳短圆点/短柱，高延迟渐变为琥珀长柱，超时/失败呈红色满高警示柱。
func nodeLatencyMiniBars(c *ui.Context, hist []int64, isQUIC bool) {
	t := c.Theme()
	if isQUIC && len(hist) == 0 {
		ui.Text(c, "—").FontSize(11).TextColor(t.TextMuted.Alpha(0.55)).
			Tooltip(tr(c, "QUIC 节点跳过 TCP 握手测速"))
		return
	}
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
		return tr(c, "最近 10 次：尚未测速")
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
		return fmt.Sprintf(tr(c, "最近 %d 次：全部连通 · 平均 %d ms · 最快 %d ms"), len(hist), avg, best)
	}
	if okCount == 0 {
		return fmt.Sprintf(tr(c, "最近 %d 次：全部超时失败"), len(hist))
	}
	avg := sum / int64(okCount)
	return fmt.Sprintf(tr(c, "最近 %d 次：失败 %d 次 · 平均 %d ms"), len(hist), failCount, avg)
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

func (r *Root) nodeDetailDrawer(
	c *ui.Context,
	snap app.Snapshot,
	latencies map[string]app.Latency,
	usedBy []nodeUsageTag,
	width float32,
) {
	t := c.Theme()
	var selected *app.ProfileView
	for i := range snap.Profiles {
		if snap.Profiles[i].ID == r.selectedNode {
			selected = &snap.Profiles[i]
			break
		}
	}
	if selected == nil {
		r.nodeDrawerOpen = false
		return
	}
	p := *selected
	info := snap.NodeDetails[p.ID]
	connected := snap.Phase == app.PhaseConnected && snap.Settings.ActiveGroup == "" && snap.Active == p.ID
	busy := snap.Phase == app.PhaseConnecting || snap.Phase == app.PhaseDisconnecting
	protoBadge := p.ProtocolDetail
	if protoBadge == "" {
		protoBadge = strings.ToUpper(p.Protocol)
	}

	drawerBg := t.Surface.Over(t.Background)
	drawer := ui.Column(c).Label("节点详情抽屉").Absolute().Top(0).Right(0).Bottom(0).
		Width(width).Background(drawerBg).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).
		Shadow(-16, 0, 40, 0, ui.RGB(0, 0, 0).Alpha(0.36))

	drawer.Children(func() {
		ui.Row(c).FillWidth().Padding(12, 16, 10, 16).Gap(8).AlignItems(ui.Start).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					countryFlag(c, info.Country, 20, 13)
					pillBadge(c, protoBadge, accentForeground(t))
					if connected {
						pillBadge(c, "当前连接", t.Success)
					}
				})
				ui.Text(c, p.Name).Bold().FontSize(15.5).MaxLines(2).Tooltip(p.Name)
			})
			starGlyph, starHint := "star", "收藏此节点"
			if p.Favorite {
				starHint = "取消收藏此节点"
			}
			if homeIconButton(c, homeActionOptions{
				label: "抽屉收藏节点", glyph: starGlyph, hint: starHint, active: p.Favorite,
			}) {
				r.svc.SetProfileFavorite(p.ID, !p.Favorite)
			}
			if homeIconButton(c, homeActionOptions{
				label: "收起节点详情", glyph: "x", hint: "收起节点详情抽屉 (Esc)",
			}) {
				r.nodeDrawerOpen = false
				r.deleting = ""
			}
		})

		r.vScroll(c).Grow(1).Basis(0).FillWidth().Padding(11, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(9).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr(c, "出口 IP 信息")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
						ui.Spacer(c)
						if info.Loading {
							textButton(c, "查询中…", disabled(), withIcon(lucide.RefreshCw())).Height(23).FontSize(10.5)
						} else {
							btnLabel := "查询出口 IP"
							if info.IP != "" {
								btnLabel = "更新出口 IP 信息"
							}
							if textButton(c, btnLabel, withIcon(lucide.RefreshCw())).Height(23).FontSize(10.5).Clicked() {
								r.svc.InspectNode(p.ID)
							}
						}
					})
					exitVal := info.IP
					if exitVal == "" {
						exitVal = tr(c, "未查询")
					}
					drawerKV(c, "出口地址", exitVal, t.Text, true)

					var regionParts []string
					if info.Country != "" {
						regionParts = append(regionParts, countryDisplayName(c, info.Country))
					}
					if info.City != "" {
						regionParts = append(regionParts, info.City)
					} else if info.Region != "" && info.Region != info.Country {
						regionParts = append(regionParts, info.Region)
					}
					drawerKV(c, "国家 / 地区", strings.Join(regionParts, " · "), t.Text, false)

					asnProvider := strings.TrimSpace(strings.Join(nonEmptySlice(info.ASN, info.Provider), " · "))
					drawerKV(c, "ASN / 运营商", asnProvider, t.Text, false)

					riskParts := nonEmptySlice(info.Type, info.Score)
					riskText := strings.Join(riskParts, " · ")
					if riskText == "" && info.IP != "" {
						riskText = tr(c, "数据源未提供")
					}
					drawerKV(c, "网络类型与评分", riskText, t.Text, false)

					if !info.CheckedAt.IsZero() {
						drawerKV(c, "上次更新", info.CheckedAt.Local().Format("01-02 15:04"), t.TextMuted, true)
					}
					if info.Error != "" {
						ui.Text(c, info.Error).FontSize(11).TextColor(t.Warning).MaxLines(3)
						if info.IP != "" {
							ui.Text(c, tr(c, "已保留上次成功查询的记录")).FontSize(10).TextColor(t.TextMuted)
						}
					}
				})

				ui.Divider(c)

				r.nodeDownloadDetails(c, snap, p, latencies[p.ID])

				ui.Divider(c)

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, tr(c, "连接参数与流量累计")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
					hostEntry := fmt.Sprintf("%s:%d", p.Address, p.Port)
					drawerKV(c, "服务器入口", hostEntry, t.Text, true)
					if p.IP != "" {
						drawerKV(c, "服务器 IP", p.IP, t.TextMuted, true)
					}
					secText := p.SecuritySummary
					if secText == "" {
						secText = strings.ToUpper(p.Protocol)
					}
					drawerKV(c, "安全传输", secText, t.Text, true)
					drawerKV(c, "所属订阅", nodeSourceName(c, snap, p), t.Text, false)
					usage := snap.Usage[p.ID]
					usageText := fmt.Sprintf("↑ %s / ↓ %s", transferLabel(usage.Upload), transferLabel(usage.Download))
					drawerKV(c, "累计消耗", usageText, t.Text, true)
					if len(usedBy) > 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, tr(c, "正在用")).FontSize(12).TextColor(t.TextMuted).Shrink(0)
							ui.Spacer(c)
							ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
								for _, tag := range usedBy {
									ui.Row(c).Padding(2, 7).Radius(5).Gap(4).AlignItems(ui.Center).
										Background(tag.Color.Alpha(0.12)).Children(func() {
										ui.Box(c).Size(6, 6).Radius(2).Background(tag.Color)
										ui.Text(c, tag.Name).FontSize(10.5).Bold().SingleLine().TextColor(tag.Color)
									})
								}
							})
						})
					}
				})

				if r.deleting == p.ID {
					ui.Column(c).FillWidth().Padding(10).Radius(10).Background(t.Danger.Alpha(0.08)).
						Border(1, t.Danger.Alpha(0.3)).Gap(8).Children(func() {
						ui.Text(c, tr(c, "确定删除此节点？")).Bold().TextColor(t.Danger).FontSize(12)
						ui.Row(c).Gap(8).Children(func() {
							if textButton(c, "确认删除", dangerous(), withIcon(lucide.Trash2())).Height(28).FontSize(11).Clicked() {
								r.svc.DeleteProfiles([]string{p.ID})
								r.deleting = ""
								r.selectedNode = ""
								r.nodeDrawerOpen = false
							}
							if textButton(c, "取消").Height(28).FontSize(11).Clicked() {
								r.deleting = ""
							}
						})
					})
				}
			})
		})

		shareCopied := r.shareLinkNodeID == p.ID && c.Now().Before(r.shareCopiedUntil)
		ui.Row(c).FillWidth().Padding(11, 14, 13, 14).Gap(6).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			if connected {
				if textButton(c, "断开连接", withIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5).Clicked() {
					r.svc.Disconnect()
				}
			} else if busy {
				textButton(c, "连接处理中…", disabled(), withIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5)
			} else if textButton(c, "连接此节点", primary(), withIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5).Clicked() {
				if snap.Settings.ActiveGroup != "" {
					r.svc.SetPolicy("", "", false)
				}
				r.svc.UseProfile(p.ID)
			}
			shareLabel := "分享链接"
			shareIcon := lucide.Share2()
			shareOpts := []buttonOption{}
			if shareCopied {
				shareLabel = "已复制"
				shareIcon = lucide.Check()
				shareOpts = append(shareOpts, tinted())
			}
			shareOpts = append(shareOpts, withIcon(shareIcon))
			if textButton(c, shareLabel, shareOpts...).Label("复制节点分享链接").
				Tooltip(tr(c, "复制节点通用分享链接到剪贴板")).Height(32).Padding(0, 10).FontSize(11).Clicked() {
				r.shareLinkNodeID = p.ID
				r.shareLinkCh = r.svc.ProfileShareLink(p.ID)
			}
			if textButton(c, "", withIcon(lucide.QRCode())).Label("节点二维码分享").
				Tooltip(tr(c, "显示节点二维码")).Size(32, 32).Padding(0).Clicked() {
				r.openNodeQR(p.ID, p.Name)
			}
			if textButton(c, "", withIcon(lucide.SquarePen())).Label("编辑当前节点").
				Tooltip(tr(c, "编辑")).Size(32, 32).Padding(0).Clicked() {
				r.openEdit(p.ID)
			}
			delOpts := []buttonOption{dangerous(), withIcon(lucide.Trash2())}
			if connected {
				delOpts = append(delOpts, disabled())
			}
			delTip := tr(c, "删除")
			if connected {
				delTip = tr(c, "正在使用的节点需先断开")
			}
			if textButton(c, "", delOpts...).Label("删除当前节点").Size(32, 32).Padding(0).
				Tooltip(delTip).Clicked() {
				r.deleting = p.ID
			}
		})
	})
}

func drawerKV(c *ui.Context, key, val string, valInk ui.Color, tabular bool) {
	t := c.Theme()
	if strings.TrimSpace(val) == "" {
		val = "—"
		valInk = t.TextMuted
	}
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tr(c, key)).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		ui.Spacer(c)
		txt := ui.Text(c, val).FontSize(12).SingleLine().TextColor(valInk).Tooltip(val)
		if tabular {
			txt.FontFeatures("tnum")
		}
	})
}

func nonEmptySlice(items ...string) []string {
	var out []string
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (r *Root) nodeDownloadDetails(c *ui.Context, snap app.Snapshot, p app.ProfileView, lat app.Latency) {
	t := c.Theme()
	id := p.ID
	result := snap.NodeSpeeds[id]
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr(c, "节点延迟与下载测速")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
			ui.Spacer(c)
			isQUIC := strings.EqualFold(p.Protocol, "hysteria2") || strings.EqualFold(p.Protocol, "hysteria")
			if !isQUIC {
				pingOpts := []buttonOption{withIcon(lucide.Zap())}
				if lat.State == app.LatencyPending {
					pingOpts = append(pingOpts, disabled())
				}
				if textButton(c, "测延迟", pingOpts...).Height(23).Padding(0, 7).FontSize(10.5).Clicked() {
					r.svc.TestNode(id)
				}
			}
			if result.Running {
				if textButton(c, "停止本次测速", warningTone(), withIcon(lucide.Square())).Height(23).FontSize(10.5).Clicked() {
					r.svc.CancelDownload()
				}
			} else {
				label := "开始下载测速"
				if !result.CheckedAt.IsZero() {
					label = "重新测试下载速度"
				}
				if textButton(c, label, withIcon(lucide.Download())).Height(23).FontSize(10.5).Clicked() {
					r.svc.TestDownload(id)
				}
			}
		})
		latencyText := app.LatencyLabel(lat)
		latInk := latencyColor(t, lat)
		if latencyText == "" {
			if strings.EqualFold(p.Protocol, "hysteria2") || strings.EqualFold(p.Protocol, "hysteria") {
				latencyText = tr(c, "QUIC (跳过 TCP 测速)")
			} else {
				latencyText = tr(c, "未测速")
			}
		}
		drawerKV(c, "建连延迟", tr(c, latencyText), latInk, true)
		if hist := r.svc.LatencyHistoryOf(id); len(hist) > 0 {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr(c, "最近 10 次")).FontSize(12).TextColor(t.TextMuted).Shrink(0)
				ui.Spacer(c)
				nodeLatencyMiniBars(c, hist, false)
			})
		}

		speedVal := tr(c, nodeDownloadLabel(result))
		speedInk := t.TextMuted
		if result.Running {
			speedInk = accentForeground(t)
		} else if !result.CheckedAt.IsZero() {
			mbps := float64(result.BytesPerSecond) * 8 / 1e6
			speedVal = fmt.Sprintf("%s (%.0f Mbps)", rateLabel(result.BytesPerSecond), mbps)
			speedInk = accentForeground(t)
		}
		drawerKV(c, "下载速度", speedVal, speedInk, true)

		if result.Running {
			ui.Progress(c, min(1, float64(result.CurrentBytes)/float64(app.DownloadTestMaxBytes))).FillWidth().Height(5)
			drawerKV(c, "已下载", transferLabel(result.CurrentBytes), t.TextMuted, true)
		}
		if result.Error != "" {
			ui.Text(c, result.Error).FontSize(11).TextColor(t.Warning).MaxLines(3)
			if !result.CheckedAt.IsZero() {
				ui.Text(c, tr(c, "已保留上次成功测速结果")).FontSize(10).TextColor(t.TextMuted)
			}
		}
	})
}

func (r *Root) nodeActions(c *ui.Context, snap app.Snapshot, p app.ProfileView) {
	if textButton(c, "编辑节点").FillWidth().Clicked() {
		r.openEdit(p.ID)
		r.nodeMore = false
	}
	opts := []buttonOption{dangerous()}
	if snap.Phase == app.PhaseConnected && snap.Active == p.ID {
		opts = append(opts, disabled())
	}
	if textButton(c, "删除节点", opts...).FillWidth().Tooltip(tr(c, "正在使用的节点需先断开")).Clicked() {
		r.deleting = p.ID
		r.nodeMore = false
	}
}
