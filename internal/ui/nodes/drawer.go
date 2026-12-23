package nodes

import (
	"fmt"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/ui/regions"
	"github.com/sbgayhub/vray/internal/ui/rules"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (pg *Page) nodeDetailDrawer(
	c *ui.Context,
	snap app.Snapshot,
	svc *app.Service,
	host Host,
	latencies map[string]probe.Latency,
	usedBy []rules.NodeUsageTag,
	width float32,
) {
	t := c.Theme()
	var selected *app.ProfileView
	for i := range snap.Profiles {
		if snap.Profiles[i].ID == pg.Selected {
			selected = &snap.Profiles[i]
			break
		}
	}
	if selected == nil {
		pg.DrawerOpen = false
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
					regions.Flag(c, info.Country, 20, 13)
					widget.Badge(c, protoBadge, widget.AccentForeground(t))
					if connected {
						widget.Badge(c, "当前连接", t.Success)
					}
				})
				ui.Text(c, p.Name).Bold().FontSize(15.5).MaxLines(2).Tooltip(p.Name)
			})
			starGlyph, starHint := "star", "收藏此节点"
			if p.Favorite {
				starHint = "取消收藏此节点"
			}
			if widget.IconButton(c, widget.Action{
				Label: "抽屉收藏节点", Glyph: starGlyph, Hint: starHint, Active: p.Favorite,
			}) {
				svc.SetProfileFavorite(p.ID, !p.Favorite)
			}
			if widget.IconButton(c, widget.Action{
				Label: "收起节点详情", Glyph: "x", Hint: "收起节点详情抽屉 (Esc)",
			}) {
				pg.DrawerOpen = false
				pg.Deleting = ""
			}
		})

		host.Scroll.Scroll(c).Grow(1).Basis(0).FillWidth().Padding(11, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(9).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "出口 IP 信息")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
						ui.Spacer(c)
						if info.Loading {
							widget.Button(c, "查询中…", widget.Disabled(), widget.WithIcon(lucide.RefreshCw())).Height(23).FontSize(10.5)
						} else {
							btnLabel := "查询出口 IP"
							if info.IP != "" {
								btnLabel = "更新出口 IP 信息"
							}
							if widget.Button(c, btnLabel, widget.WithIcon(lucide.RefreshCw())).Height(23).FontSize(10.5).Clicked() {
								svc.InspectNode(p.ID)
							}
						}
					})
					exitVal := info.IP
					if exitVal == "" {
						exitVal = widget.Tr(c, "未查询")
					}
					drawerKV(c, "出口地址", exitVal, t.Text, true)

					var regionParts []string
					if info.Country != "" {
						regionParts = append(regionParts, regions.DisplayName(c, info.Country))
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
						riskText = widget.Tr(c, "数据源未提供")
					}
					drawerKV(c, "网络类型与评分", riskText, t.Text, false)

					if !info.CheckedAt.IsZero() {
						drawerKV(c, "上次更新", info.CheckedAt.Local().Format("01-02 15:04"), t.TextMuted, true)
					}
					if info.Error != "" {
						ui.Text(c, info.Error).FontSize(11).TextColor(t.Warning).MaxLines(3)
						if info.IP != "" {
							ui.Text(c, widget.Tr(c, "已保留上次成功查询的记录")).FontSize(10).TextColor(t.TextMuted)
						}
					}
				})

				ui.Divider(c)

				pg.nodeDownloadDetails(c, snap, svc, host, p, latencies[p.ID])

				ui.Divider(c)

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, "连接参数与流量累计")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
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
					usageText := fmt.Sprintf("↑ %s / ↓ %s", widget.TransferLabel(usage.Upload), widget.TransferLabel(usage.Download))
					drawerKV(c, "累计消耗", usageText, t.Text, true)
					if len(usedBy) > 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, widget.Tr(c, "正在用")).FontSize(12).TextColor(t.TextMuted).Shrink(0)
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

				if pg.Deleting == p.ID {
					ui.Column(c).FillWidth().Padding(10).Radius(10).Background(t.Danger.Alpha(0.08)).
						Border(1, t.Danger.Alpha(0.3)).Gap(8).Children(func() {
						ui.Text(c, widget.Tr(c, "确定删除此节点？")).Bold().TextColor(t.Danger).FontSize(12)
						ui.Row(c).Gap(8).Children(func() {
							if widget.Button(c, "确认删除", widget.Danger(), widget.WithIcon(lucide.Trash2())).Height(28).FontSize(11).Clicked() {
								svc.DeleteProfiles([]string{p.ID})
								pg.Deleting = ""
								pg.Selected = ""
								pg.DrawerOpen = false
							}
							if widget.Button(c, "取消").Height(28).FontSize(11).Clicked() {
								pg.Deleting = ""
							}
						})
					})
				}
			})
		})

		shareCopied := pg.ShareLinkNodeID == p.ID && c.Now().Before(pg.ShareCopiedUntil)
		ui.Row(c).FillWidth().Padding(11, 14, 13, 14).Gap(6).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			if connected {
				if widget.Button(c, "断开连接", widget.WithIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5).Clicked() {
					svc.Disconnect()
				}
			} else if busy {
				widget.Button(c, "连接处理中…", widget.Disabled(), widget.WithIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5)
			} else if widget.Button(c, "连接此节点", widget.Primary(), widget.WithIcon(lucide.Power())).Grow(1).Height(32).FontSize(11.5).Clicked() {
				if snap.Settings.ActiveGroup != "" {
					svc.SetPolicy("", "", false)
				}
				svc.UseProfile(p.ID)
			}
			shareLabel := "分享链接"
			shareIcon := lucide.Share2()
			shareOpts := []widget.ButtonOption{}
			if shareCopied {
				shareLabel = "已复制"
				shareIcon = lucide.Check()
				shareOpts = append(shareOpts, widget.Tinted())
			}
			shareOpts = append(shareOpts, widget.WithIcon(shareIcon))
			if widget.Button(c, shareLabel, shareOpts...).Label("复制节点分享链接").
				Tooltip(widget.Tr(c, "复制节点通用分享链接到剪贴板")).Height(32).Padding(0, 10).FontSize(11).Clicked() {
				pg.ShareLinkNodeID = p.ID
				pg.ShareLinkCh = svc.ProfileShareLink(p.ID)
			}
			if widget.Button(c, "", widget.WithIcon(lucide.QRCode())).Label("节点二维码分享").
				Tooltip(widget.Tr(c, "显示节点二维码")).Size(32, 32).Padding(0).Clicked() {
				pg.OpenQR(svc, p.ID, p.Name)
			}
			if widget.Button(c, "", widget.WithIcon(lucide.SquarePen())).Label("编辑当前节点").
				Tooltip(widget.Tr(c, "编辑")).Size(32, 32).Padding(0).Clicked() {
				pg.OpenEdit(svc, p.ID)
			}
			delOpts := []widget.ButtonOption{widget.Danger(), widget.WithIcon(lucide.Trash2())}
			if connected {
				delOpts = append(delOpts, widget.Disabled())
			}
			delTip := widget.Tr(c, "删除")
			if connected {
				delTip = widget.Tr(c, "正在使用的节点需先断开")
			}
			if widget.Button(c, "", delOpts...).Label("删除当前节点").Size(32, 32).Padding(0).
				Tooltip(delTip).Clicked() {
				pg.Deleting = p.ID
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
		ui.Text(c, widget.Tr(c, key)).FontSize(12).TextColor(t.TextMuted).Shrink(0)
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

func (pg *Page) nodeDownloadDetails(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host, p app.ProfileView, lat probe.Latency) {
	t := c.Theme()
	id := p.ID
	result := snap.NodeSpeeds[id]
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, widget.Tr(c, "节点延迟与下载测速")).Bold().FontSize(11.5).SingleLine().TextColor(t.TextMuted)
			ui.Spacer(c)
			pingOpts := []widget.ButtonOption{widget.WithIcon(lucide.Zap())}
			if lat.State == probe.Pending {
				pingOpts = append(pingOpts, widget.Disabled())
			}
			if widget.Button(c, "测延迟", pingOpts...).Height(23).Padding(0, 7).FontSize(10.5).Clicked() {
				svc.TestNode(id)
			}
			if result.Running {
				if widget.Button(c, "停止本次测速", widget.Warning(), widget.WithIcon(lucide.Square())).Height(23).FontSize(10.5).Clicked() {
					svc.CancelDownload()
				}
			} else {
				label := "开始下载测速"
				if !result.CheckedAt.IsZero() {
					label = "重新测试下载速度"
				}
				if widget.Button(c, label, widget.WithIcon(lucide.Download())).Height(23).FontSize(10.5).Clicked() {
					svc.TestDownload(id)
				}
			}
		})
		latencyText := probe.Label(lat)
		latInk := widget.LatencyColor(t, lat)
		if latencyText == "" {
			latencyText = widget.Tr(c, "未测速")
		}
		latencyKey := "建连延迟"
		if strings.EqualFold(p.Protocol, "hysteria2") || strings.EqualFold(p.Protocol, "hysteria") {
			latencyKey = "代理延迟 (HTTP TTFB)"
		}
		drawerKV(c, latencyKey, widget.Tr(c, latencyText), latInk, true)
		if hist := svc.LatencyHistoryOf(id); len(hist) > 0 {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, widget.Tr(c, "最近 10 次")).FontSize(12).TextColor(t.TextMuted).Shrink(0)
				ui.Spacer(c)
				nodeLatencyMiniBars(c, hist)
			})
		}

		speedVal := widget.Tr(c, nodeDownloadLabel(result, host.RateLabel))
		speedInk := t.TextMuted
		if result.Running {
			speedInk = widget.AccentForeground(t)
		} else if !result.CheckedAt.IsZero() {
			mbps := float64(result.BytesPerSecond) * 8 / 1e6
			speedVal = fmt.Sprintf("%s (%.0f Mbps)", host.RateLabel(result.BytesPerSecond), mbps)
			speedInk = widget.AccentForeground(t)
		}
		drawerKV(c, "下载速度", speedVal, speedInk, true)

		if result.Running {
			ui.Progress(c, min(1, float64(result.CurrentBytes)/float64(app.DownloadTestMaxBytes))).FillWidth().Height(5)
			drawerKV(c, "已下载", widget.TransferLabel(result.CurrentBytes), t.TextMuted, true)
		}
		if result.Error != "" {
			ui.Text(c, result.Error).FontSize(11).TextColor(t.Warning).MaxLines(3)
			if !result.CheckedAt.IsZero() {
				ui.Text(c, widget.Tr(c, "已保留上次成功测速结果")).FontSize(10).TextColor(t.TextMuted)
			}
		}
	})
}

func (pg *Page) nodeActions(c *ui.Context, snap app.Snapshot, svc *app.Service, p app.ProfileView) {
	if widget.Button(c, "编辑节点").FillWidth().Clicked() {
		pg.OpenEdit(svc, p.ID)
		pg.More = false
	}
	opts := []widget.ButtonOption{widget.Danger()}
	if snap.Phase == app.PhaseConnected && snap.Active == p.ID {
		opts = append(opts, widget.Disabled())
	}
	if widget.Button(c, "删除节点", opts...).FillWidth().Tooltip(widget.Tr(c, "正在使用的节点需先断开")).Clicked() {
		pg.Deleting = p.ID
		pg.More = false
	}
}
