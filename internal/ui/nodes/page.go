package nodes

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
	"github.com/sbgayhub/vray/internal/ui/rules"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Page 收拢节点列表、右侧详情抽屉与节点弹窗的本地状态。
type Page struct {
	Search           string
	Sel              int
	Selected         string
	DrawerOpen       bool
	Sort             string
	More             bool
	Source           string
	ProtoFilter      string
	CountryFilter    string
	DedupeMsg        string
	DedupeUntil      time.Time
	QR               QRState
	Collapsed        map[string]bool
	ListState        ui.ListState
	ShareLinkCh      <-chan string
	ShareLinkNodeID  string
	ShareCopiedUntil time.Time
	Deleting         string
	Edit             EditForm
}

// Host 汇集节点页需要宿主提供的滚动容器、弹窗与标签能力。
type Host struct {
	Scroll         *widget.Scroller
	RenderingPopup bool
	PopupHeight    float32
	ImportOpen     bool
	Modal          func(*ui.Context, string, *bool, func())
	RateLabel      func(int64) string
	BytesLabel     func(done, total int64) string
}

func (pg *Page) VisibleProfiles(snap app.Snapshot) []app.ProfileView {
	profiles := rules.FilterProfilesWithDetails(snap.Profiles, snap.NodeDetails, pg.Search)
	if pg.Source == "fav" {
		favs := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if p.Favorite {
				favs = append(favs, p)
			}
		}
		profiles = favs
	} else if pg.Source != "" {
		scoped := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			id := p.SourceID
			if id == "" || sourceName(snap, p) == "手动导入" {
				id = "manual"
			}
			if id == pg.Source {
				scoped = append(scoped, p)
			}
		}
		profiles = scoped
	}
	if pg.ProtoFilter != "" {
		matched := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if strings.EqualFold(p.Protocol, pg.ProtoFilter) {
				matched = append(matched, p)
			}
		}
		profiles = matched
	}
	if pg.CountryFilter != "" {
		matched := make([]app.ProfileView, 0, len(profiles))
		for _, p := range profiles {
			if policy.MatchExitCountry(pg.CountryFilter, snap.NodeDetails[p.ID].Country) {
				matched = append(matched, p)
			}
		}
		profiles = matched
	}
	return profiles
}

func (pg *Page) sortNodeProfiles(profiles []app.ProfileView, snap app.Snapshot, latencies map[string]probe.Latency) []app.ProfileView {
	if pg.Sort != "ping" && pg.Sort != "speed" {
		return profiles
	}
	sorted := append([]app.ProfileView(nil), profiles...)
	if pg.Sort == "ping" {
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
	} else if pg.Sort == "speed" {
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

func (pg *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	t := c.Theme()
	w, _ := c.Size()
	latencies := svc.Latencies()
	history := svc.LatencyHistory()
	usages := rules.NodeUsages(c, snap)
	filteredAll := rules.FilterProfilesWithDetails(snap.Profiles, snap.NodeDetails, pg.Search)
	profiles := pg.sortNodeProfiles(pg.VisibleProfiles(snap), snap, latencies)
	sourceScope := pg.Source
	if sourceScope == "fav" {
		sourceScope = ""
	}
	groups := GroupProfiles(snap, profiles, sourceScope)
	if pg.Collapsed == nil {
		pg.Collapsed = make(map[string]bool, len(groups))
	}
	rows := make([]nodeListRow, 0, len(profiles)+len(groups))
	for _, group := range groups {
		collapsed := pg.Collapsed[group.ID]
		rows = append(rows, nodeListRow{group: &group, collapsed: collapsed})
		if !collapsed {
			for i := range group.Profiles {
				p := group.Profiles[i]
				rows = append(rows, nodeListRow{profile: &p})
			}
		}
	}
	if pg.DrawerOpen {
		exists := false
		for _, p := range snap.Profiles {
			if p.ID == pg.Selected {
				exists = true
				break
			}
		}
		if !exists {
			pg.DrawerOpen = false
			pg.Selected = ""
		}
	}
	if pg.DrawerOpen && !pg.More && !pg.Edit.Open && !host.ImportOpen && c.Shortcut(0, ui.KeyEscape) {
		pg.DrawerOpen = false
	}

	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		pg.nodeFilterToolbar(c, snap, filteredAll, svc)

		if len(profiles) == 0 {
			title, hint := "没有匹配的节点", "换个关键词试试，或者清空搜索框。"
			if len(snap.Profiles) == 0 {
				title, hint = "还没有节点", "在「订阅」页粘贴分享链接或订阅地址即可导入。"
			} else if pg.Source == "fav" {
				title, hint = "还没有收藏节点", "点击节点列表左侧的星标即可将常用节点加入收藏。"
			} else if pg.Source != "" {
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
				pg.ListState.Key = func(i int) any {
					if rows[i].group != nil {
						return "group:" + rows[i].group.ID
					}
					return "node:" + rows[i].profile.ID
				}
				pg.ListState.Label = func(i int) string {
					if rows[i].group != nil {
						return widget.Tr(c, rows[i].group.Name)
					}
					return rows[i].profile.Name
				}
				host.Scroll.List(c, &pg.ListState, len(rows), func(i int) {
					entry := rows[i]
					if entry.group != nil {
						pg.nodeGroupRow(c, *entry.group, entry.collapsed)
						return
					}
					p := *entry.profile
					pg.nodeRow(c, snap, svc, host, p, latencies[p.ID], history[p.ID], usages[p.ID])
				}).Label("节点列表").Grow(1).Basis(0).Padding(6, 8)
			})

			if pg.DrawerOpen && pg.Selected != "" {
				pg.nodeDetailDrawer(c, snap, svc, host, latencies, usages[pg.Selected], drawerWidth)
			}
		})
	})
}

func (pg *Page) nodeFilterToolbar(c *ui.Context, snap app.Snapshot, filteredAll []app.ProfileView, svc *app.Service) {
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
		if pg.Source == "" {
			allOpts = append(allOpts, widget.Tinted())
		}
		if widget.Button(c, fmt.Sprintf(widget.Tr(c, "全部 (%d)"), len(filteredAll)), allOpts...).
			Label("筛选来源 全部").Height(28).FontSize(11).Clicked() {
			pg.Source = ""
			pg.ListState.ScrollTo(0, ui.Start)
		}

		favOpts := []widget.ButtonOption{widget.WithIcon(lucide.Star())}
		if pg.Source == "fav" {
			favOpts = append(favOpts, widget.Tinted())
		}
		if widget.Button(c, fmt.Sprintf(widget.Tr(c, "收藏 (%d)"), favCount), favOpts...).
			Label("筛选来源 收藏").Height(28).FontSize(11).Clicked() {
			pg.Source = "fav"
			pg.ListState.ScrollTo(0, ui.Start)
		}

		for _, src := range snap.Sources {
			opts := []widget.ButtonOption{}
			if pg.Source == src.ID {
				opts = append(opts, widget.Tinted())
			}
			if widget.Button(c, fmt.Sprintf("%s (%d)", src.Name, src.NodeCount), opts...).
				Label("筛选来源 " + src.Name).Height(28).FontSize(11).Clicked() {
				pg.Source = src.ID
				pg.ListState.ScrollTo(0, ui.Start)
			}
		}

		if manualCount > 0 {
			opts := []widget.ButtonOption{}
			if pg.Source == "manual" {
				opts = append(opts, widget.Tinted())
			}
			if widget.Button(c, fmt.Sprintf("%s (%d)", widget.Tr(c, "手动导入"), manualCount), opts...).
				Label("筛选来源 " + widget.Tr(c, "手动导入")).Height(28).FontSize(11).Clicked() {
				pg.Source = "manual"
				pg.ListState.ScrollTo(0, ui.Start)
			}
		}

		ui.Spacer(c)
		if pg.DedupeMsg != "" && c.Now().Before(pg.DedupeUntil) {
			widget.Badge(c, pg.DedupeMsg, t.Success)
		}
		if len(snap.Profiles) > 1 {
			if widget.Button(c, "清理去重", widget.WithIcon(lucide.Eraser())).Label("清理重复节点").
				Tooltip(widget.Tr(c, "按协议与地址端口清理重复节点（保护当前连接节点）")).Height(28).FontSize(11).Clicked() {
				removed, err := svc.CleanAndDedupeProfiles()
				if err != nil {
					pg.DedupeMsg = err.Error()
				} else if removed > 0 {
					pg.DedupeMsg = fmt.Sprintf(widget.Tr(c, "已清理 %d 个重复节点"), removed)
				} else {
					pg.DedupeMsg = widget.Tr(c, "无重复节点")
				}
				pg.DedupeUntil = c.Now().Add(3 * time.Second)
			}
		}
		ui.Row(c).Height(28).Gap(2).Padding(2).Radius(8).AlignItems(ui.Center).
			Background(t.Background.Alpha(0.55)).Border(1, t.Border).Children(func() {
			for _, item := range []struct{ label, mode string }{
				{"默认顺序", ""},
				{"按延迟 ↑", "ping"},
				{"按速度 ↓", "speed"},
			} {
				active := pg.Sort == item.mode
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
					pg.Sort = item.mode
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
	countries := regions.Available(snap, pg.CountryFilter)
	if len(protos) > 1 || len(countries) > 0 || pg.ProtoFilter != "" || pg.CountryFilter != "" {
		ui.Row(c).FillWidth().Shrink(0).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if len(protos) > 1 || pg.ProtoFilter != "" {
				ui.Text(c, widget.Tr(c, "协议")).FontSize(10.5).TextColor(t.TextMuted)
				allProtoOpts := []widget.ButtonOption{}
				if pg.ProtoFilter == "" {
					allProtoOpts = append(allProtoOpts, widget.Tinted())
				}
				if widget.Button(c, "全部", allProtoOpts...).Label("筛选协议 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					pg.ProtoFilter = ""
					pg.ListState.ScrollTo(0, ui.Start)
				}
				for _, pr := range protos {
					opts := []widget.ButtonOption{}
					if strings.EqualFold(pg.ProtoFilter, pr) {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, strings.ToUpper(pr), opts...).Label("筛选协议 "+pr).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
						if strings.EqualFold(pg.ProtoFilter, pr) {
							pg.ProtoFilter = ""
						} else {
							pg.ProtoFilter = pr
						}
						pg.ListState.ScrollTo(0, ui.Start)
					}
				}
			}
			if len(countries) > 0 || pg.CountryFilter != "" {
				ui.Text(c, widget.Tr(c, "出口")).FontSize(10.5).TextColor(t.TextMuted)
				allCCOpts := []widget.ButtonOption{}
				if pg.CountryFilter == "" {
					allCCOpts = append(allCCOpts, widget.Tinted())
				}
				if widget.Button(c, "全部", allCCOpts...).Label("筛选出口 全部").Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
					pg.CountryFilter = ""
					pg.ListState.ScrollTo(0, ui.Start)
				}
				for _, cc := range countries {
					opts := []widget.ButtonOption{}
					if policy.MatchExitCountry(pg.CountryFilter, cc.Code) {
						opts = append(opts, widget.Tinted())
					}
					label := fmt.Sprintf("%s (%d)", regions.DisplayName(c, cc.Code), cc.Count)
					if widget.Button(c, label, opts...).Label("筛选出口 "+cc.Code).Height(24).Padding(0, 8).FontSize(10.5).Clicked() {
						if policy.MatchExitCountry(pg.CountryFilter, cc.Code) {
							pg.CountryFilter = ""
						} else {
							pg.CountryFilter = cc.Code
						}
						pg.ListState.ScrollTo(0, ui.Start)
					}
				}
			}
		})
	}
}

// NodeGroup 是一个来源分组下的节点集合。
type NodeGroup struct {
	ID       string
	Name     string
	Profiles []app.ProfileView
	Total    int
}

type nodeListRow struct {
	group     *NodeGroup
	profile   *app.ProfileView
	collapsed bool
}

func GroupProfiles(snap app.Snapshot, profiles []app.ProfileView, sourceID string) []NodeGroup {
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

	groups := make([]NodeGroup, 0, len(byID))
	used := make(map[string]bool, len(byID))
	for _, source := range snap.Sources {
		members := byID[source.ID]
		if len(members) == 0 {
			continue
		}
		groups = append(groups, NodeGroup{ID: source.ID, Name: source.Name, Profiles: members, Total: source.NodeCount})
		used[source.ID] = true
	}
	if members := byID["manual"]; len(members) > 0 {
		groups = append(groups, NodeGroup{ID: "manual", Name: "手动导入", Profiles: members, Total: len(members)})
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
		groups = append(groups, NodeGroup{ID: id, Name: name, Profiles: members, Total: len(members)})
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

func (pg *Page) nodeGroupRow(c *ui.Context, group NodeGroup, collapsed bool) {
	t := c.Theme()
	name := widget.Tr(c, group.Name)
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
			count := fmt.Sprintf("%d 个", group.Total)
			if group.Total != len(group.Profiles) {
				count = fmt.Sprintf("%d / %d 个", len(group.Profiles), group.Total)
			}
			ui.Text(c, count).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
		})
	})
	if button.Clicked() {
		if pg.Collapsed == nil {
			pg.Collapsed = map[string]bool{}
		}
		pg.Collapsed[group.ID] = !collapsed
		pg.Sel = -1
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

func (pg *Page) nodeRow(
	c *ui.Context,
	snap app.Snapshot,
	svc *app.Service,
	host Host,
	p app.ProfileView,
	latency probe.Latency,
	hist []int64,
	usedBy []rules.NodeUsageTag,
) {
	t := c.Theme()
	w, _ := c.Size()
	isActive := snap.Phase == app.PhaseConnected && snap.Settings.ActiveGroup == "" && snap.Active == p.ID
	isInspected := pg.DrawerOpen && p.ID == pg.Selected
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
	speed := widget.Tr(c, nodeDownloadLabel(speedResult, host.RateLabel))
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
			svc.SetProfileFavorite(p.ID, !p.Favorite)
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
					ui.Text(c, widget.Tr(c, label)).Width(64).FontSize(11.5).FontFeatures("tnum").SingleLine().TextColor(widget.LatencyColor(t, latency))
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
						ui.Text(c, widget.Tr(c, label)).FontSize(10.5).FontFeatures("tnum").TextColor(widget.LatencyColor(t, latency))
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
			pg.Selected = p.ID
			if snap.Settings.ActiveGroup != "" {
				svc.SetPolicy("", "", false)
			}
			svc.UseProfile(p.ID)
		} else if row.Clicked() {
			if pg.DrawerOpen && pg.Selected == p.ID {
				pg.DrawerOpen = false
			} else {
				pg.Selected = p.ID
				pg.DrawerOpen = true
				svc.InspectSelectedNode(p.ID)
			}
		}
	})
}

func nodeDownloadLabel(result app.DownloadTest, rate func(int64) string) string {
	if result.Running {
		if result.CurrentBytesPerSecond > 0 {
			return rate(result.CurrentBytesPerSecond)
		}
		return "测速中…"
	}
	if !result.CheckedAt.IsZero() {
		return rate(result.BytesPerSecond)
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

func nodeUsedByCell(c *ui.Context, tags []rules.NodeUsageTag) {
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

// SearchBox 是节点搜索框：只有一层外框，而非框中框。
//
// 边框由这一行绘制。TextInputBase 不绘制内边距、背景、边框或圆角，
// 因此唯一可见的边就是这里设置的边框（mygo 自带的 TextInput 会在其中再加一层边框）。
func (pg *Page) SearchBox(c *ui.Context) {
	widget.SearchInput(c, "搜索节点", &pg.Search, "搜索名称、地址或协议")
}

// CountLabel 说明已显示的节点数与总数。
func CountLabel(shown, total int) string {
	if shown == total {
		return fmt.Sprintf("共 %d 个节点", total)
	}
	return fmt.Sprintf("显示 %d / %d 个节点", shown, total)
}

// FilterProfiles 返回匹配查询的节点，匹配名称、地址、协议和订阅来源。
// 查询为空时保留全部节点。
func FilterProfiles(list []app.ProfileView, query string) []app.ProfileView {
	return rules.FilterProfilesWithDetails(list, nil, query)
}

// PollShareLink 将异步生成的节点分享链接写入剪贴板，并短暂保留“已复制”反馈。
func (pg *Page) PollShareLink(c *ui.Context) {
	if pg.ShareLinkCh == nil {
		return
	}
	select {
	case link := <-pg.ShareLinkCh:
		pg.ShareLinkCh = nil
		if link != "" {
			c.WriteClipboard(link)
			pg.ShareCopiedUntil = c.Now().Add(2 * time.Second)
		}
	default:
		c.After(30 * time.Millisecond)
	}
}

// OpenForSource 切换到指定来源的节点分组，并展开该来源分组。
func (pg *Page) OpenForSource(sourceID string) {
	pg.Source = sourceID
	pg.Sel = -1
	if pg.Collapsed != nil {
		pg.Collapsed[sourceID] = false
	}
}

// OpenNode 选中指定节点并打开右侧详情抽屉。
func (pg *Page) OpenNode(id string) {
	pg.Selected = id
	pg.DrawerOpen = true
}

// HasActivePopup 报告节点相关的弹窗（节点操作、编辑、二维码）是否有任一打开。
func (pg *Page) HasActivePopup() bool {
	return pg.More || pg.Edit.Open || pg.QR.Open
}

// ClosePopups 关闭节点相关的弹窗本地状态。
func (pg *Page) ClosePopups() {
	pg.More = false
	pg.Edit.Open = false
	pg.QR.Open = false
}

// Menu 绘制节点操作菜单；节点已不存在时关闭菜单。
func (pg *Page) Menu(c *ui.Context, snap app.Snapshot, svc *app.Service) {
	for _, profile := range snap.Profiles {
		if profile.ID == pg.Selected {
			pg.nodeActions(c, snap, svc, profile)
			return
		}
	}
	pg.More = false
}
