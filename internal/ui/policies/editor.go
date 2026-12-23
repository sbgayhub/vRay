package policies

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/policy"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Editor 保存视图局部状态；仅当用户保存时，服务才会收到一份完整且已校验的编辑。
type Editor struct {
	Open          bool
	ID            string
	Name          string
	Kind          string
	ExitCountry   string
	Selected      string
	Query         string
	MemberKind    string
	ProbeURL      string
	Interval      string
	Members       []string
	QueriedOnly   bool
	SelectedOnly  bool
	ConfirmDelete bool
	Problem       string
	Action        string
	Saving        <-chan struct{}

	MembersList                   ui.ListState
	LastQuery, LastKind, LastExit string
	LastQueried, LastSelectedOnly bool
}

func (p *Page) OpenNewGroup(snap app.Snapshot) {
	f := &p.Editor
	*f = Editor{
		Open: true, Kind: "select", ProbeURL: snap.Settings.ProbeURL, Interval: "300",
	}
}

func (p *Page) openEdit(g store.PolicyGroup) {
	f := &p.Editor
	*f = Editor{
		Open: true, ID: g.ID, Name: g.Name, Kind: g.Type, ExitCountry: g.ExitCountry, Selected: Selection(g),
		ProbeURL: g.URL, Interval: strconv.Itoa(max(30, g.Interval)), Members: append([]string(nil), g.Members...),
	}
	if f.Interval == "30" && g.Interval == 0 {
		f.Interval = "300"
	}
}

func (p *Page) SyncEditor(snap app.Snapshot) {
	f := &p.Editor
	if f.Saving == nil {
		return
	}
	select {
	case <-f.Saving:
		f.Saving = nil
		if snap.GroupResult != "" {
			f.Problem = snap.GroupResult
			f.Action = ""
			return
		}
		action, id, name := f.Action, f.ID, f.Name
		f.Open, f.ConfirmDelete = false, false
		f.Action = ""
		if action == "delete" {
			if p.SelectedGroup == id {
				p.SelectedGroup = ""
			}
			return
		}
		if id != "" {
			p.SelectedGroup = id
			return
		}
		for _, g := range snap.Groups {
			if g.Name == name && policy.Editable(g) {
				p.SelectedGroup = g.ID
				break
			}
		}
	default:
	}
}

func (f *Editor) edit() app.PolicyGroupEdit {
	interval, _ := strconv.Atoi(strings.TrimSpace(f.Interval))
	return app.PolicyGroupEdit{
		ID: f.ID, Name: strings.TrimSpace(f.Name), Type: f.Kind, ExitCountry: strings.TrimSpace(f.ExitCountry),
		URL:      strings.TrimSpace(f.ProbeURL),
		Interval: interval, Members: append([]string(nil), f.Members...), Selected: f.Selected,
	}
}

func (f *Editor) localProblem() string {
	if strings.TrimSpace(f.Name) == "" {
		return "请填写策略组名称"
	}
	minimum := 1
	if f.Kind != "select" && f.Kind != "fixed" {
		minimum = 2
	}
	if strings.TrimSpace(f.ExitCountry) != "" {
		minimum = 0
	}
	if len(f.Members) < minimum {
		if minimum == 2 {
			return "自动策略组至少需要两个成员"
		}
		return "策略组至少需要一个成员"
	}
	if len(f.Members) > 256 {
		return "策略组成员过多，最多支持 256 个"
	}
	if f.Kind != "select" && f.Kind != "fixed" {
		interval, err := strconv.Atoi(strings.TrimSpace(f.Interval))
		if err != nil || interval < 30 || interval > 86400 {
			return "探测间隔需在 30–86400 秒之间"
		}
	}
	return ""
}

func (f *Editor) contains(id string) bool {
	return slices.Contains(f.Members, id)
}

func (f *Editor) memberIndex(id string) int {
	return slices.Index(f.Members, id)
}

func (f *Editor) toggleMember(id string) {
	if at := f.memberIndex(id); at >= 0 {
		f.Members = slices.Delete(f.Members, at, at+1)
		if f.Selected == id {
			f.Selected = ""
			if len(f.Members) > 0 {
				f.Selected = f.Members[0]
			}
		}
		return
	}
	if len(f.Members) >= 256 {
		f.Problem = "策略组成员过多，最多支持 256 个"
		return
	}
	f.Members = append(f.Members, id)
	if (f.Kind == "select" || f.Kind == "fixed") && f.Selected == "" {
		f.Selected = id
	}
}

func (f *Editor) moveMember(id string, delta int) {
	at := f.memberIndex(id)
	to := at + delta
	if at < 0 || to < 0 || to >= len(f.Members) {
		return
	}
	f.Members[at], f.Members[to] = f.Members[to], f.Members[at]
}

func (f *Editor) addResults(ids []string) {
	added := 0
	for _, id := range ids {
		if f.contains(id) {
			continue
		}
		if len(f.Members) >= 256 {
			f.Problem = "策略组成员过多，最多支持 256 个"
			break
		}
		f.Members = append(f.Members, id)
		added++
	}
	if (f.Kind == "select" || f.Kind == "fixed") && f.Selected == "" && len(f.Members) > 0 {
		f.Selected = f.Members[0]
	}
	if added > 0 {
		f.Problem = ""
	}
}

func (f *Editor) removeResults(ids []string) {
	remove := make(map[string]bool, len(ids))
	for _, id := range ids {
		remove[id] = true
	}
	f.Members = slices.DeleteFunc(f.Members, func(id string) bool { return remove[id] })
	if !f.contains(f.Selected) {
		f.Selected = ""
		if len(f.Members) > 0 {
			f.Selected = f.Members[0]
		}
	}
}

func (f *Editor) resetListScroll() {
	if f.LastQuery != f.Query || f.LastKind != f.MemberKind || f.LastExit != f.ExitCountry ||
		f.LastQueried != f.QueriedOnly || f.LastSelectedOnly != f.SelectedOnly {
		f.MembersList.ScrollTo(0, ui.Start)
		f.LastQuery, f.LastKind, f.LastExit = f.Query, f.MemberKind, f.ExitCountry
		f.LastQueried, f.LastSelectedOnly = f.QueriedOnly, f.SelectedOnly
	}
}

func (f *Editor) options(snap app.Snapshot, index policyIndex) []string {
	ids := make([]string, 0, len(snap.Profiles)+len(snap.Groups)+3)
	for _, profile := range snap.Profiles {
		ids = append(ids, profile.ID)
	}
	if strings.TrimSpace(f.ExitCountry) == "" {
		for _, group := range snap.Groups {
			if group.ID != f.ID {
				ids = append(ids, group.ID)
			}
		}
		ids = append(ids, "DIRECT", "REJECT")
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		_, isNode := index.nodes[id]
		if strings.TrimSpace(f.ExitCountry) != "" {
			if !isNode || !policy.MatchExitCountry(snap.NodeDetails[id].Country, f.ExitCountry) {
				continue
			}
		}
		if f.MemberKind == "nodes" && !isNode {
			continue
		}
		if f.MemberKind == "groups" && isNode {
			continue
		}
		if f.SelectedOnly && !f.contains(id) {
			continue
		}
		info := snap.NodeDetails[id]
		if f.QueriedOnly && (!isNode || info.IP == "") {
			continue
		}
		search := index.name(id)
		if profile, ok := index.nodes[id]; ok {
			search += " " + profile.Protocol + " " + profile.Address + " " + index.sources[profile.SourceID]
			search += " " + info.IP + " " + info.Country + " " + info.Region + " " + info.City + " " + info.ASN + " " + info.Provider
		} else if group, ok := index.groups[id]; ok {
			search += " " + policyTypeText(group.Type) + " " + index.sources[group.SourceID]
		}
		if q == "" || strings.Contains(strings.ToLower(search), q) {
			result = append(result, id)
		}
	}
	return result
}

// policyTypeText 是编辑器匹配所用的源语言名称。UI 渲染仍通过 TypeLabel 和当前目录进行。
func policyTypeText(kind string) string {
	switch kind {
	case "fixed":
		return "固定节点"
	case "select":
		return "手动选择"
	case "url-test":
		return "自动测速"
	case "least-load":
		return "最稳负载"
	case "fallback":
		return "故障转移"
	case "load-balance":
		return "负载均衡"
	default:
		return kind
	}
}

type policyExitFilter struct {
	label string
	query string
}

func policyExitFilters(snap app.Snapshot) []policyExitFilter {
	seen := map[string]bool{}
	out := make([]policyExitFilter, 0, 4)
	add := func(label, query string) {
		if query == "" || seen[query] || len(out) >= 4 {
			return
		}
		seen[query] = true
		out = append(out, policyExitFilter{label: label, query: query})
	}
	for _, profile := range snap.Profiles {
		info := snap.NodeDetails[profile.ID]
		add("IP "+info.IP, info.IP)
	}
	for _, profile := range snap.Profiles {
		info := snap.NodeDetails[profile.ID]
		region := strings.TrimSpace(info.Country + " " + info.Region)
		add(strings.TrimSpace(info.Country+" · "+info.Region), region)
	}
	return out
}

func (p *Page) EditorDialog(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	f := &p.Editor
	if !f.Open {
		return
	}
	host.Modal(c, "策略组编辑", &f.Open, func() {
		if f.ConfirmDelete {
			p.policyGroupDeleteConfirmation(c, snap, svc)
			return
		}
		p.policyGroupEditorBody(c, snap, svc, host)
	})
}

func (p *Page) policyGroupDeleteConfirmation(c *ui.Context, snap app.Snapshot, svc *app.Service) {
	t := c.Theme()
	f := &p.Editor
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Box(c).FillWidth().Padding(14).Radius(12).Background(t.Danger.Alpha(.08)).
			Border(1, t.Danger.Alpha(.24)).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, widget.Tr(c, "删除策略组？")).Bold().FontSize(14).TextColor(t.Danger)
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "“%s”及其嵌套引用将被移除。正在使用的连接会在需要时重新连接。"), f.Name)).
					FontSize(11).TextColor(t.TextMuted).MaxLines(3)
			})
		})
		if f.Problem != "" || snap.GroupResult != "" {
			problem := f.Problem
			if problem == "" {
				problem = snap.GroupResult
			}
			ui.Text(c, widget.Tr(c, problem)).FontSize(11).TextColor(t.Danger).MaxLines(3)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if widget.Button(c, "返回编辑").Disabled(f.Saving != nil).Clicked() {
				f.ConfirmDelete = false
				f.Problem = ""
			}
			ui.Spacer(c)
			label := "确认删除"
			if f.Saving != nil {
				label = "正在删除…"
			}
			opts := []widget.ButtonOption{widget.Danger()}
			if f.Saving != nil {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, label, opts...).Clicked() {
				f.Problem, f.Action = "", "delete"
				f.Saving = svc.DeletePolicyGroup(f.ID)
			}
		})
	})
}

func (p *Page) policyGroupEditorBody(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	t := c.Theme()
	f := &p.Editor
	index := p.index(svc, snap)
	_, height := c.Size()
	listHeight := float32(260)
	if height < 700 {
		listHeight = 190
	}
	if height < 560 {
		listHeight = 135
	}
	scrollHeight := max(float32(250), height-150)

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		host.Scroll.Scroll(c).FillWidth().MaxHeight(scrollHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Stretch).Children(func() {
					for _, kind := range []string{"select", "fixed", "url-test", "least-load", "fallback", "load-balance"} {
						p.policyGroupTypeCard(c, kind)
					}
				})

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "固定出口国家 / 地区")).FontSize(10.5).Bold().TextColor(t.TextMuted)
						ui.Text(c, widget.Tr(c, "（锁定国家后仅纳入实测出口位于该国的节点；不勾选具体节点时自动纳入全部该国出口节点）")).
							FontSize(9.5).TextColor(t.TextMuted)
					})
					ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
						anyOpts := []widget.ButtonOption{}
						if strings.TrimSpace(f.ExitCountry) == "" {
							anyOpts = append(anyOpts, widget.Tinted())
						}
						if widget.Button(c, "不限国家", anyOpts...).Label("锁定出口国家 不限").Height(26).FontSize(10.5).Clicked() {
							f.ExitCountry = ""
							f.Problem = ""
						}
						countryOpts := regions.Available(snap, f.ExitCountry)
						for _, opt := range countryOpts {
							chosen := policy.MatchExitCountry(f.ExitCountry, opt.Code)
							bg, border, ink := t.Surface, t.Border, t.Text
							if chosen {
								bg, border, ink = t.Accent.Alpha(0.14), t.Accent, widget.AccentForeground(t)
							}
							pill := ui.ButtonBase(c).Label("锁定出口国家 "+opt.Code).Height(26).Padding(0, 9).
								Tooltip(fmt.Sprintf(widget.Tr(c, "%s · %d 个节点"), regions.DisplayName(c, opt.Code), opt.Count)).
								Radius(7).Background(bg).Border(1, border)
							if pill.Hovered() && !chosen {
								pill.Background(t.SurfaceHover)
							}
							pill.Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									regions.Flag(c, opt.Code, 15, 10)
									txt := ui.Text(c, regions.DisplayName(c, opt.Code)).FontSize(10.5).SingleLine().TextColor(ink)
									if chosen {
										txt.Bold()
									}
								})
							})
							if pill.Clicked() {
								f.ExitCountry = opt.Code
								f.Problem = ""
							}
						}
					})
				})

				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						ui.Text(c, widget.Tr(c, "策略组名称")).FontSize(10).TextColor(t.TextMuted)
						ui.TextInput(c, &f.Name).Label(widget.Tr(c, "策略组名称")).FillWidth().Height(34).
							Placeholder(widget.Tr(c, "例如：日本固定出口"))
					})
					if f.Kind != "select" && f.Kind != "fixed" {
						ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
							ui.Text(c, widget.Tr(c, "探测地址")).FontSize(10).TextColor(t.TextMuted)
							ui.TextInput(c, &f.ProbeURL).Label(widget.Tr(c, "探测地址")).FillWidth().Height(34).
								Placeholder("https://www.gstatic.com/generate_204")
						})
						ui.Column(c).Width(110).Gap(5).Children(func() {
							ui.Text(c, widget.Tr(c, "间隔（秒）")).FontSize(10).TextColor(t.TextMuted)
							ui.TextInput(c, &f.Interval).Label(widget.Tr(c, "探测间隔（秒）")).Width(110).Height(34)
						})
					} else {
						ui.Column(c).Width(220).Gap(5).Children(func() {
							ui.Text(c, widget.Tr(c, "当前默认成员")).FontSize(10).TextColor(t.TextMuted)
							selected := index.name(f.Selected)
							if selected == "成员已移除" {
								selected = widget.Tr(c, "尚未选择")
							}
							ui.Row(c).FillWidth().Height(34).Padding(0, 10).Radius(t.Radius).
								Background(t.Background.Alpha(0.45)).Border(1, t.Border).AlignItems(ui.Center).Children(func() {
								ui.Text(c, selected).Bold().FontSize(12).SingleLine().Tooltip(selected)
							})
						})
					}
				})

				ids := f.options(snap, index)
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1).Basis(0).Children(func() {
						widget.SearchInput(c, "搜索可选成员", &f.Query, "名称、协议、订阅、出口 IP 或地区").Height(30)
					})
					for _, filter := range []struct{ label, kind string }{
						{label: "全部", kind: ""}, {label: "节点", kind: "nodes"}, {label: "分组", kind: "groups"},
					} {
						opts := []widget.ButtonOption{}
						if f.MemberKind == filter.kind {
							opts = append(opts, widget.Tinted())
						}
						if widget.Button(c, filter.label, opts...).Height(30).FontSize(10).
							Label(fmt.Sprintf(widget.Tr(c, "成员类型 %s"), filter.kind)).Clicked() {
							f.MemberKind = filter.kind
						}
					}
				})

				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					opts := []widget.ButtonOption{}
					if f.QueriedOnly {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, "已查询出口", opts...).Height(30).FontSize(10).Clicked() {
						f.QueriedOnly = !f.QueriedOnly
						if f.QueriedOnly {
							f.MemberKind = "nodes"
						}
					}
					opts = nil
					if f.SelectedOnly {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, "只看已选", opts...).Height(30).FontSize(10).Clicked() {
						f.SelectedOnly = !f.SelectedOnly
					}
					if widget.Button(c, "选择结果").Height(30).FontSize(10).
						Disabled(len(ids) == 0).Clicked() {
						f.addResults(ids)
					}
					if widget.Button(c, "取消结果").Height(30).FontSize(10).
						Disabled(len(ids) == 0).Clicked() {
						f.removeResults(ids)
					}
					ui.Spacer(c)
					ui.Text(c, widget.Tr(c, "批量操作仅作用于当前筛选结果")).FontSize(9).TextColor(t.TextMuted)
				})

				filters := policyExitFilters(snap)
				if len(filters) > 0 {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.Globe()).Size(13, 13).TextColor(t.TextMuted)
						ui.Text(c, widget.Tr(c, "按持久化出口筛选")).FontSize(10).TextColor(t.TextMuted)
						for _, filter := range filters {
							opts := []widget.ButtonOption{}
							if f.Query == filter.query {
								opts = append(opts, widget.Tinted())
							}
							if widget.Button(c, filter.label, opts...).Height(26).FontSize(10).Clicked() {
								f.Query, f.QueriedOnly, f.MemberKind = filter.query, true, "nodes"
							}
						}
						if f.Query != "" {
							if widget.Button(c, "清除筛选").Height(26).FontSize(10).Clicked() {
								f.Query = ""
							}
						}
						ui.Spacer(c)
						ui.Icon(c, lucide.Shield()).Size(12, 12).TextColor(t.TextMuted).
							Tooltip(widget.Tr(c, "出口来自节点页最近一次持久化查询"))
					})
				}

				f.resetListScroll()
				f.MembersList.Key = func(i int) any { return ids[i] }
				f.MembersList.Label = func(i int) string { return index.name(ids[i]) }
				host.Scroll.List(c, &f.MembersList, len(ids), func(i int) {
					p.policyGroupEditorMemberRow(c, snap, index, ids[i])
				}).Label("可选策略组成员").Height(listHeight).
					Border(1, t.Border).Radius(12).Background(t.Background.Alpha(.35))
				if len(ids) == 0 {
					ui.Text(c, widget.Tr(c, "没有匹配的节点或分组。请调整搜索或先查询节点出口信息。")).FontSize(10).
						TextColor(t.TextMuted).MaxLines(2)
				}
			})
		})

		ui.Divider(c)
		problem := f.localProblem()
		if f.Problem != "" {
			problem = f.Problem
		}
		if f.Problem != "" || (problem != "" && (strings.TrimSpace(f.Name) != "" || len(f.Members) > 0)) {
			ui.Text(c, widget.Tr(c, problem)).FontSize(10).TextColor(t.Danger).SingleLine().Tooltip(problem)
		} else if problem != "" {
			ui.Text(c, widget.Tr(c, "填写名称并选择成员后即可保存")).FontSize(10).TextColor(t.TextMuted)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if f.ID != "" {
				if widget.Button(c, "删除策略组", widget.Danger(), widget.WithIcon(lucide.Trash2())).Disabled(f.Saving != nil || snap.GroupBusy).Clicked() {
					f.ConfirmDelete, f.Problem = true, ""
				}
			}
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "已选 %d / 256"), len(f.Members))).FontSize(10).
				TextColor(t.TextMuted).Tooltip(widget.Tr(c, "选择顺序用于故障转移和负载均衡；可在每行上移或下移"))
			ui.Spacer(c)
			if widget.Button(c, "取消").Disabled(f.Saving != nil).Clicked() {
				f.Open = false
			}
			label := "保存策略组"
			if f.Saving != nil {
				label = "正在保存…"
			}
			opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.Save())}
			if problem != "" || f.Saving != nil {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, label, opts...).Clicked() {
				f.Problem, f.Action = "", "save"
				f.Saving = svc.SavePolicyGroup(f.edit())
			}
		})
	})
}

func (p *Page) policyGroupTypeCard(c *ui.Context, kind string) {
	t := c.Theme()
	f := &p.Editor
	chosen := f.Kind == kind
	ink, background, border := t.Text, t.Background.Alpha(.35), t.Border
	if chosen {
		ink, background, border = widget.AccentForeground(t), t.Accent.Alpha(.11), t.Accent.Alpha(.55)
	}
	b := ui.ButtonBase(c).Label(fmt.Sprintf(widget.Tr(c, "选择策略组类型 %s"), kind)).Grow(1).Basis(0).Height(52).
		Padding(9).Radius(11).Background(background).Border(1, border).Checked(chosen).
		Children(func() {
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(27, 27).Shrink(0).Center().Radius(8).Background(t.Accent.Alpha(.09)).
					Children(func() {
						ui.Icon(c, widget.Icon(TypeGlyph(kind))).Size(14, 14).TextColor(widget.AccentForeground(t))
					})
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, TypeLabel(c, kind)).Bold().FontSize(10).SingleLine().TextColor(ink)
					ui.Text(c, widget.Tr(c, policyEditorTypeHint(kind))).FontSize(8).SingleLine().TextColor(t.TextMuted)
				})
				if chosen {
					ui.Icon(c, lucide.Check()).Size(13, 13).TextColor(widget.AccentForeground(t))
				}
			})
		})
	if b.Hovered() && !chosen {
		b.Background(t.SurfaceHover)
	}
	if b.Clicked() {
		f.Kind = kind
		f.Problem = ""
		if (kind == "select" || kind == "fixed") && f.Selected == "" && len(f.Members) > 0 {
			f.Selected = f.Members[0]
		}
	}
}

func policyEditorTypeHint(kind string) string {
	switch kind {
	case "fixed":
		return "锁定节点"
	case "select":
		return "手动固定"
	case "url-test":
		return "最低延迟"
	case "least-load":
		return "低抖动稳态"
	case "fallback":
		return "顺序容灾"
	case "load-balance":
		return "轮询分流"
	default:
		return ""
	}
}

func (p *Page) policyGroupEditorMemberRow(c *ui.Context, snap app.Snapshot, index policyIndex, id string) {
	t := c.Theme()
	f := &p.Editor
	profile, isNode := index.nodes[id]
	group, isGroup := index.groups[id]
	name := index.name(id)
	selectedAt := f.memberIndex(id)
	selected := selectedAt >= 0
	background, border := ui.Transparent, ui.Transparent
	if selected {
		background, border = t.Accent.Alpha(.08), t.Accent.Alpha(.35)
	}
	ui.Row(c).FillWidth().Height(59).Margin(0, 0, 5, 0).Padding(4).Radius(10).
		Background(background).Border(1, border).Gap(3).AlignItems(ui.Center).Children(func() {
		action := "添加成员 "
		if selected {
			action = "移除成员 "
		}
		row := ui.ButtonBase(c).Label(fmt.Sprintf(widget.Tr(c, "%s%s"), widget.Tr(c, action), name)).Grow(1).Basis(0).FillHeight().Padding(5).
			Radius(8).Background(ui.Transparent).Checked(selected).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				glyph := "network"
				if isNode {
					glyph = "server"
				} else if isGroup {
					glyph = "layers"
				}
				ui.Box(c).Size(30, 30).Shrink(0).Center().Radius(9).Background(t.SurfaceHover).
					Children(func() {
						ui.Icon(c, widget.Icon(glyph)).Size(15, 15).TextColor(widget.AccentForeground(t))
					})
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					ui.Text(c, name).Bold().FontSize(11).SingleLine().Tooltip(name)
					meta := ""
					if isNode {
						meta = strings.ToUpper(profile.Protocol)
						if source := index.sources[profile.SourceID]; source != "" {
							meta += " · " + source
						}
						info := snap.NodeDetails[id]
						if info.IP == "" {
							meta += " · " + widget.Tr(c, "出口未查询")
						} else {
							location := strings.TrimSpace(info.Country + " " + info.Region)
							if location == "" {
								location = widget.Tr(c, "地区未知")
							}
							meta += " · " + widget.Tr(c, "出口 ") + info.IP + " · " + location
						}
					} else if isGroup {
						meta = TypeLabel(c, group.Type) + " · " + fmt.Sprintf(widget.Tr(c, "%d 个成员"), len(group.Members))
					} else if id == "DIRECT" {
						meta = widget.Tr(c, "直连，不经过代理")
					} else {
						meta = widget.Tr(c, "拦截连接")
					}
					ui.Text(c, meta).FontSize(9).SingleLine().TextColor(t.TextMuted).Tooltip(meta)
				})
				if selected {
					ui.Text(c, fmt.Sprintf("#%d", selectedAt+1)).FontSize(10).Bold().
						TextColor(widget.AccentForeground(t))
				}
			})
		})
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		if row.Clicked() {
			f.toggleMember(id)
		}
		if selected {
			if policyIconButton(c, widget.Action{
				Label: "上移成员 " + name, Glyph: "arrow-up", Hint: "提前此成员的策略顺序", Disabled: selectedAt == 0,
			}) {
				f.moveMember(id, -1)
			}
			if policyIconButton(c, widget.Action{
				Label: "下移成员 " + name, Glyph: "arrow-down", Hint: "后移此成员的策略顺序", Disabled: selectedAt == len(f.Members)-1,
			}) {
				f.moveMember(id, 1)
			}
			if (f.Kind == "select" || f.Kind == "fixed") && policyIconButton(c, widget.Action{
				Label: "设为默认 " + name, Glyph: "check", Hint: "设为手动策略组当前使用的成员",
				Active: f.Selected == id,
			}) {
				f.Selected = id
			}
		}
	})
}
