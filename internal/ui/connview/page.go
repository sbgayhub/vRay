package connview

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	xcore "github.com/sbgayhub/vray/internal/core"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

type Page struct {
	rows                   []xcore.Connection
	filtered               []xcore.Connection
	filteredAt             time.Time
	lastQuery, lastNetwork string
	next                   time.Time
	Query, Network         string
	Selected               uint64
	Paused                 bool
	listState              ui.ListState
}

func (page *Page) Clear() {
	page.next = time.Time{}
	page.rows, page.filtered = nil, nil
	page.listState.Key, page.listState.Label = nil, nil
}

func (page *Page) Count() int { return len(page.rows) }

func (page *Page) HasSnapshot() bool { return page.rows != nil || page.filtered != nil }

func (page *Page) Refresh(c *ui.Context, load func() []xcore.Connection) {
	if page.Paused && len(page.rows) > 0 {
		return
	}
	c.After(500 * time.Millisecond)
	if !page.next.IsZero() && c.Now().Before(page.next) {
		return
	}
	page.next = c.Now().Add(500 * time.Millisecond)
	page.rows = load()
	for _, row := range page.rows {
		if row.ID == page.Selected {
			return
		}
	}
	page.Selected = 0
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

func connectionOutbound(row xcore.Connection, snap app.Snapshot) string {
	if row.NodeName != "" {
		return row.NodeName
	}
	if nid, ok := strings.CutPrefix(row.Outbound, configgen.PolicyNodePrefix); ok {
		for _, p := range snap.Profiles {
			if p.ID == nid {
				return p.Name
			}
		}
	}
	switch row.Outbound {
	case configgen.TagDirect:
		return "直连"
	case configgen.TagBlock:
		return "拦截"
	case configgen.TagDNS:
		return "DNS"
	case configgen.TagProxy:
		if row.NodeName != "" {
			return row.NodeName
		}
		if name := activeName(snap); name != "" {
			return name
		}
		return "当前节点"
	default:
		return row.Outbound
	}
}

func Filter(rows []xcore.Connection, query, network string, snap app.Snapshot) []xcore.Connection {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" && network == "" {
		return rows
	}
	result := make([]xcore.Connection, 0, len(rows))
	for _, row := range rows {
		if network != "" && !strings.EqualFold(row.Network, network) {
			continue
		}
		hay := row.Destination + " " + row.Source + " " + row.Network + " " + row.Protocol + " " +
			row.NodeProtocol + " " + row.Inbound + " " + row.Outbound + " " + connectionOutbound(row, snap) +
			" " + row.Process + " " + row.ProcessPath
		if row.PID > 0 {
			hay += " " + strconv.Itoa(row.PID)
		}
		if query != "" && !strings.Contains(strings.ToLower(hay), query) {
			continue
		}
		result = append(result, row)
	}
	return result
}

func (b *Page) visibleRows(snap app.Snapshot) []xcore.Connection {
	if b.filtered == nil || b.filteredAt != b.next || b.lastQuery != b.Query || b.lastNetwork != b.Network {
		b.filtered = Filter(b.rows, b.Query, b.Network, snap)
		b.filteredAt, b.lastQuery, b.lastNetwork = b.next, b.Query, b.Network
	}
	return b.filtered
}

func connectionDuration(start, now time.Time) string {
	d := max(time.Duration(0), now.Sub(start))
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分 %02d 秒", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d 时 %02d 分", int(d.Hours()), int(d.Minutes())%60)
}

func (page *Page) View(c *ui.Context, snap app.Snapshot, scroll *widget.Scroller, setTracking func(bool), editRule func(store.Rule)) {
	t := c.Theme()
	w, _ := c.Size()
	rows := page.visibleRows(snap)

	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Padding(8, 13).Radius(10).
			Background(t.Surface).Border(1, t.Border).Gap(10).AlignItems(ui.Center).Children(func() {
			if snap.Settings.TrackProcesses {
				ui.Box(c).Size(7, 7).Shrink(0).Radius(3.5).Background(t.Success)
				ui.Text(c, widget.Tr(c, "应用 / 进程追踪已开启：实时解析本机连接所属进程名、PID 与路径")).
					FontSize(11.5).Grow(1).Basis(0).SingleLine().TextColor(t.Text)
				if widget.Button(c, "关闭进程追踪", widget.WithIcon(lucide.Power())).Height(26).FontSize(11).Clicked() {
					setTracking(false)
				}
			} else {
				ui.Box(c).Size(7, 7).Shrink(0).Radius(3.5).Background(t.TextMuted)
				ui.Text(c, widget.Tr(c, "应用 / 进程追踪当前未开启（默认关闭以零开销运行，可在此处或设置中开启）")).
					FontSize(11.5).Grow(1).Basis(0).SingleLine().TextColor(t.TextMuted)
				if widget.Button(c, "开启进程追踪", widget.Tinted(), widget.WithIcon(lucide.CPU())).Height(26).FontSize(11).Clicked() {
					setTracking(true)
				}
			}
		})

		if len(rows) == 0 {
			title, hint := "暂无活动连接", "打开网页或应用后，经过 vRay 的连接会自动出现在这里。"
			if len(page.rows) > 0 {
				title, hint = "没有匹配的连接", "调整搜索关键词或协议筛选。"
			} else if snap.Phase != app.PhaseConnected {
				hint = "连接节点后，在这里查看实时网络连接。"
			}
			widget.EmptyState(c, title, hint)
			return
		}

		detailWidth := float32(276)
		if w < 1050 {
			detailWidth = 224
		}
		var selected *xcore.Connection
		for i := range rows {
			if rows[i].ID == page.Selected {
				selected = &rows[i]
				break
			}
		}

		ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Radius(widget.CardRadius).
				Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).FillWidth().Shrink(0).Padding(8, 14).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					headText := "目标地址 / 协议 / 出口"
					if snap.Settings.TrackProcesses {
						headText = "目标地址 / 应用进程 / 出口"
					}
					ui.Text(c, widget.Tr(c, headText)).FontSize(11).TextColor(t.TextMuted)
					ui.Spacer(c)
					rateHint := fmt.Sprintf(widget.Tr(c, "显示 %d 条 · 每 0.5 秒更新"), len(rows))
					if page.Paused {
						rateHint = fmt.Sprintf(widget.Tr(c, "显示 %d 条 · 已暂停刷新"), len(rows))
					}
					ui.Text(c, rateHint).FontSize(10.5).FontFeatures("tnum").TextColor(t.TextMuted)
				})

				page.listState.Key = func(i int) any { return rows[i].ID }
				page.listState.Label = func(i int) string { return rows[i].Destination }
				scroll.List(c, &page.listState, len(rows), func(i int) {
					row := rows[i]
					isSelected := row.ID == page.Selected
					bg := ui.Transparent
					if isSelected {
						bg = t.Accent.Alpha(0.13)
					}
					item := ui.ButtonBase(c).Label(fmt.Sprintf(widget.Tr(c, "查看连接 %d"), row.ID)).
						FillWidth().Margin(1, 0).Padding(10, 12).Radius(10).Background(bg)
					if item.Hovered() && !isSelected {
						item.Background(t.SurfaceHover)
					}
					item.Children(func() {
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, row.Destination).Bold().FontSize(12.5).FontFeatures("tnum").
									SingleLine().Grow(1).Basis(0).Tooltip(row.Destination)
								if w >= 980 {
									ui.Text(c, connectionDuration(row.Started, c.Now())).FontSize(10.5).
										FontFeatures("tnum").TextColor(t.TextMuted)
								}
							})
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								label := strings.ToUpper(row.Network)
								if row.Protocol != "" {
									label += " · " + strings.ToUpper(row.Protocol)
								}
								ui.Text(c, widget.Tr(c, label)).FontSize(10.5).Bold().TextColor(widget.AccentForeground(t))
								if snap.Settings.TrackProcesses && row.Process != "" {
									procText := row.Process
									if row.PID > 0 {
										procText = fmt.Sprintf("%s (%d)", row.Process, row.PID)
									}
									widget.Badge(c, procText, t.TextMuted)
								}
								ui.Text(c, connectionOutbound(row, snap)).Grow(1).Basis(0).
									SingleLine().FontSize(11).TextColor(t.TextMuted)
								ui.Text(c, "↑ "+widget.TransferLabel(row.Upload)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
								ui.Text(c, "↓ "+widget.TransferLabel(row.Download)).FontSize(11).FontFeatures("tnum").TextColor(t.Success)
							})
						})
					})
					if item.Clicked() {
						page.Selected = row.ID
					}
				}).Label("活动连接列表").Grow(1).Basis(0).Padding(6, 8)
			})

			ui.Column(c).Width(detailWidth).Shrink(0).MinHeight(0).Children(func() {
				scroll.Scroll(c).FillWidth().Grow(1).Basis(0).Children(func() {
					if selected == nil {
						widget.EmptyState(c, "连接详情", "点击左侧连接，查看地址、应用进程、出口与流量。")
						return
					}
					row := *selected
					widget.Panel(c, func() {
						ui.Text(c, widget.Tr(c, "连接详情")).Bold().FontSize(15.5)
						host, port, err := net.SplitHostPort(row.Destination)
						if err != nil {
							host = row.Destination
						}
						ui.Text(c, host).Bold().FontSize(13).MaxLines(3).Tooltip(host)
						if port != "" {
							widget.InfoPair(c, "目标端口", port)
						}
						widget.InfoPair(c, "来源", row.Source)
						if snap.Settings.TrackProcesses {
							proc := row.Process
							if proc == "" {
								proc = widget.Tr(c, "未识别进程")
							}
							widget.InfoPair(c, "所属进程", proc)
							if row.PID > 0 {
								widget.InfoPair(c, "进程 PID", strconv.Itoa(row.PID))
							}
							if row.ProcessPath != "" {
								widget.InfoPair(c, "程序路径", row.ProcessPath)
							}
						}
						widget.InfoPair(c, "网络", strings.ToUpper(row.Network))
						if row.Protocol != "" {
							widget.InfoPair(c, "应用协议", strings.ToUpper(row.Protocol))
						}
						widget.InfoPair(c, "出口", connectionOutbound(row, snap))
						if row.Outbound == configgen.TagProxy {
							if row.NodeProtocol != "" {
								widget.InfoPair(c, "节点协议", strings.ToUpper(row.NodeProtocol))
							} else {
								for _, p := range snap.Profiles {
									if p.ID == snap.Active {
										widget.InfoPair(c, "节点协议", strings.ToUpper(p.Protocol))
										break
									}
								}
							}
						}
						inbound := row.Inbound
						if inbound == configgen.TagInSocks {
							inbound = "本地代理"
						} else if inbound == configgen.TagInTun {
							inbound = "TUN"
						}
						widget.InfoPair(c, "入口", inbound)
						widget.InfoPair(c, "开始时间", row.Started.Format("15:04:05"))
						widget.InfoPair(c, "持续时间", connectionDuration(row.Started, c.Now()))
						widget.InfoPair(c, "上传", widget.TransferLabel(row.Upload))
						widget.InfoPair(c, "下载", widget.TransferLabel(row.Download))

						ui.Divider(c)
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							if snap.Settings.TrackProcesses && row.Process != "" {
								if widget.Button(c, "为该进程创建规则", widget.WithIcon(lucide.Plus())).
									Label("+ 为该进程创建规则").FillWidth().Height(28).FontSize(11).Clicked() {
									editRule(store.Rule{
										Name:     row.Process + " 分流规则",
										Enabled:  true,
										Process:  []string{row.Process},
										Outbound: "direct",
									})
								}
							}
							if host != "" {
								if widget.Button(c, "为该目标创建规则", widget.WithIcon(lucide.Plus())).
									Label("+ 为该目标创建规则").FillWidth().Height(28).FontSize(11).Clicked() {
									preset := store.Rule{
										Name:     host + " 分流规则",
										Enabled:  true,
										Outbound: "proxy",
									}
									if net.ParseIP(host) != nil {
										preset.IPs = []string{host}
									} else {
										preset.Domains = []string{"domain:" + host}
									}
									editRule(preset)
								}
							}
						})

						ui.Text(c, widget.Tr(c, "仅显示活动连接，结束后自动移除。")).FontSize(10).TextColor(t.TextMuted).MaxLines(3)
					}).Padding(15).Gap(10).Border(1, t.Border)
				})
			})
		})
	})
}
