package sources

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/ELY-Open-Source/CrychicUI/form"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// Form 是订阅编辑弹窗的表单状态。
type Form struct {
	Open     bool
	Saving   bool
	Waiting  string
	Draft    app.SourceEdit
	Interval string
}

// Page 收拢订阅页与导入弹窗的本地状态。
type Page struct {
	Form                Form
	Deleting            string
	RemoveNodes         bool
	ImportOpen          bool
	ImportText          string
	ImportName          string
	ImportAttempted     bool
	ImportSubmittedText string
	ImportSubmittedName string
}

// Host 汇集订阅页需要宿主提供的弹窗与导航能力。
type Host struct {
	Modal              func(*ui.Context, string, *bool, func())
	RenderingPopup     bool
	PopupHeight        float32
	SidebarWidth       float32
	OpenNodesForSource func(sourceID string)
}

// Sync 在来源编辑弹窗关闭后清理服务端草稿与本地链接。
func (p *Page) Sync(svc *app.Service, snap app.Snapshot) {
	if !p.Form.Open && snap.SourceDraft != nil {
		svc.CloseSourceEditor()
		p.Form.Draft.URL = ""
	}
}

// HasActivePopup 报告订阅页相关的弹窗（导入、编辑、删除）是否有任一打开。
func (p *Page) HasActivePopup() bool {
	return p.ImportOpen || p.Form.Open || p.Deleting != ""
}

func (p *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, host Host) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(16).Children(func() {
		p.importResult(c, snap)
		if snap.SourceResult != "" {
			ui.Text(c, snap.SourceResult).FontSize(12).TextColor(t.TextMuted)
		}
		if len(snap.Sources) == 0 {
			widget.EmptyState(c, "还没有订阅", "添加一个订阅来源，在这里查看节点、更新状态与剩余配额。")
			return
		}
		var nodes, enabledCount, scheduledCount int
		var quota, remaining int64
		for _, src := range snap.Sources {
			nodes += src.NodeCount
			if src.Enabled {
				enabledCount++
				if src.IntervalMinutes > 0 {
					scheduledCount++
				}
			}
			if src.Total > 0 {
				quota += src.Total
				remaining += max(0, src.Total-src.Upload-src.Download)
			}
		}
		widget.Panel(c, func() {
			ui.Row(c).FillWidth().Gap(18).Wrap().Children(func() {
				ui.Column(c).Grow(1).Basis(120).Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, "订阅节点")).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprint(nodes)).FontSize(22).Bold().FontFeatures("tnum")
				})
				ui.Column(c).Grow(1).Basis(120).Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, "已启用 / 总来源")).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprintf("%d / %d", enabledCount, len(snap.Sources))).FontSize(22).Bold().FontFeatures("tnum")
				})
				ui.Column(c).Grow(1).Basis(140).Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, "可用配额")).FontSize(11).TextColor(t.TextMuted)
					value := "未提供"
					if quota > 0 {
						value = widget.TransferLabel(remaining)
					}
					ui.Text(c, widget.Tr(c, value)).FontSize(22).Bold().FontFeatures("tnum")
				})
				ui.Column(c).Grow(1).Basis(140).Gap(5).Children(func() {
					ui.Text(c, widget.Tr(c, "后台自动更新")).FontSize(11).TextColor(t.TextMuted)
					schedLabel, schedInk := "仅手动更新", t.TextMuted
					if scheduledCount > 0 {
						schedLabel, schedInk = "● 调度器运行中", t.Success
					}
					ui.Text(c, widget.Tr(c, schedLabel)).FontSize(13).Bold().TextColor(schedInk)
				})
			})
		}).Padding(14, 18)

		width, _ := c.Size()
		cols := 1
		if width-host.SidebarWidth >= 640 {
			cols = 2
		}
		for start := 0; start < len(snap.Sources); start += cols {
			end := min(len(snap.Sources), start+cols)
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
				for _, src := range snap.Sources[start:end] {
					c.Key(src.ID)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { p.sourceCard(c, src, svc, host) })
				}
				if cols == 2 && end-start == 1 {
					ui.Box(c).Grow(1).Basis(0)
				}
			})
		}
	})
}

func (p *Page) sourceCard(c *ui.Context, src app.SourceView, svc *app.Service, host Host) {
	t := c.Theme()
	card := widget.Panel(c, func() {
		// 卡片头部：订阅名称、域名与更新计划、启用/停用徽章及开关
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Size(36, 36).Shrink(0).Radius(11).Center().Background(t.Accent.Alpha(0.11)).Children(func() {
				ui.Icon(c, lucide.Download()).Size(18, 18).TextColor(widget.AccentForeground(t))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, src.Name).Bold().FontSize(15).SingleLine().Tooltip(src.Name)
					status, color := "已启用", t.Success
					if !src.Enabled {
						status, color = "已停用", t.TextMuted
					}
					if src.Updating {
						status, color = "更新中", widget.AccentForeground(t)
					}
					widget.Badge(c, status, color)
				})
				host := src.Host
				if host == "" {
					host = widget.Tr(c, "自定义订阅")
				}
				plan := widget.Tr(c, "仅手动更新")
				if src.IntervalMinutes >= 60 && src.IntervalMinutes%60 == 0 {
					plan = fmt.Sprintf(widget.Tr(c, "每 %d 小时自动更新"), src.IntervalMinutes/60)
				} else if src.IntervalMinutes > 0 {
					plan = fmt.Sprintf(widget.Tr(c, "每 %d 分钟自动更新"), src.IntervalMinutes)
				}
				ui.Text(c, host+" · "+plan).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine().Tooltip(host)
			})
			if widget.Toggle(c, "切换订阅启用 "+src.Name, src.Enabled, src.Updating) {
				svc.SetSourceEnabled(src.ID, !src.Enabled)
			}
		})

		// 流量进度条与上下行明细
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			if src.Total > 0 {
				used := max(0, src.Upload) + max(0, src.Download)
				ratio := min(1.0, float64(used)/float64(src.Total))
				pct := int(math.Round(ratio * 100))
				barColor := t.Accent
				if pct >= 90 {
					barColor = t.Danger
				} else if pct >= 75 {
					barColor = t.Warning
				}
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%s / %s (%d%%)", widget.TransferLabel(used), widget.TransferLabel(src.Total), pct)).
						Bold().FontSize(12).FontFeatures("tnum").SingleLine()
					ui.Spacer(c)
					ui.Text(c, fmt.Sprintf("↑ %s · ↓ %s", widget.TransferLabel(src.Upload), widget.TransferLabel(src.Download))).
						FontSize(11).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
				})
				ui.Box(c).FillWidth().Height(6).Radius(3).Clip().Background(t.SurfaceHover).
					Draw(func(p *ui.Painter, rect ui.Rect) {
						fillW := rect.W * float32(ratio)
						if fillW > 0 {
							p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: max(4, fillW), H: rect.H}, barColor, 3)
						}
					})
			} else {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, widget.Tr(c, "订阅未提供流量配额")).FontSize(12).TextColor(t.TextMuted)
					ui.Spacer(c)
					ui.Text(c, fmt.Sprintf("↑ %s · ↓ %s", widget.TransferLabel(src.Upload), widget.TransferLabel(src.Download))).
						FontSize(11).FontFeatures("tnum").SingleLine().TextColor(t.TextMuted)
				})
				ui.Box(c).FillWidth().Height(6).Radius(3).Background(t.SurfaceHover)
			}
		})

		// 节点数量、最近同步与到期时间徽章
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			updated := widget.Tr(c, "尚未更新")
			if !src.LastFetchedAt.IsZero() {
				updated = widget.Tr(c, "更新于 ") + src.LastFetchedAt.Local().Format("01-02 15:04")
			}
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "%d 个节点"), src.NodeCount)+" · "+updated).
				FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
			if src.FilteredCount > 0 {
				widget.Badge(c, fmt.Sprintf(widget.Tr(c, "已过滤 %d 个"), src.FilteredCount), t.TextMuted)
			}
			switch src.FetchMode {
			case "direct":
				widget.Badge(c, "直连拉取", t.TextMuted)
			case "proxy":
				widget.Badge(c, "代理拉取", widget.AccentForeground(t))
			}
			ui.Spacer(c)
			if !src.ExpireAt.IsZero() {
				days := int(math.Ceil(src.ExpireAt.Sub(c.Now()).Hours() / 24))
				dateStr := src.ExpireAt.Local().Format("2006-01-02")
				switch {
				case days <= 0:
					widget.Badge(c, fmt.Sprintf(widget.Tr(c, "已到期 (%s)"), dateStr), t.Danger)
				case days <= 7:
					widget.Badge(c, fmt.Sprintf(widget.Tr(c, "%s 到期 · 剩 %d 天"), dateStr, days), t.Warning)
				default:
					widget.Badge(c, fmt.Sprintf(widget.Tr(c, "%s 到期 · 剩 %d 天"), dateStr, days), t.TextMuted)
				}
			}
		})

		if src.LastError != "" {
			ui.Box(c).FillWidth().Padding(7, 10).Radius(8).Background(t.Warning.Alpha(0.12)).Children(func() {
				ui.Text(c, widget.Tr(c, "上次更新失败：")+src.LastError).FontSize(11).TextColor(t.Warning).MaxLines(2)
			})
		}

		ui.Spacer(c)
		// 卡片底部操作栏：查看节点 / 更新 / 编辑 / 删除
		ui.Row(c).FillWidth().Padding(10, 0, 0, 0).Gap(7).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(0.75)).Children(func() {
			if widget.Button(c, "查看节点", widget.WithIcon(lucide.Server())).Label("查看订阅节点 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				if host.OpenNodesForSource != nil {
					host.OpenNodesForSource(src.ID)
				}
			}
			if src.Updating {
				widget.Button(c, "更新中…", widget.Disabled(), widget.WithIcon(lucide.RefreshCw())).Height(28).FontSize(11.5)
			} else if widget.Button(c, "更新", widget.WithIcon(lucide.RefreshCw())).Label("更新订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				svc.RefreshSource(src.ID)
			}
			if widget.Button(c, "编辑", widget.WithIcon(lucide.SquarePen())).Label("编辑订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				p.Form = Form{Open: true, Waiting: src.ID}
				svc.EditSource(src.ID)
			}
			ui.Spacer(c)
			if widget.Button(c, "删除", widget.Danger(), widget.WithIcon(lucide.Trash2())).Label("删除订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				p.Deleting = src.ID
				p.RemoveNodes = false
			}
		})
	}).FillHeight().Padding(16, 18).Gap(11).Border(1, t.Border)
	if !src.Enabled {
		card.Opacity(0.75)
	}
}

func (p *Page) SourceDialog(c *ui.Context, snap app.Snapshot, svc *app.Service, scroll *widget.Scroller, host Host) {
	t := c.Theme()
	f := &p.Form
	if f.Open && f.Waiting != "" && snap.SourceDraft != nil && snap.SourceDraft.ID == f.Waiting {
		f.Draft, f.Waiting = *snap.SourceDraft, ""
		f.Interval = strconv.Itoa(f.Draft.IntervalMinutes)
	}
	if f.Saving && snap.SourceResult != "" {
		f.Saving = false
		if snap.SourceDraft == nil && snap.SourceResult == "订阅已保存" {
			f.Open = false
			f.Draft.URL = ""
		}
	}
	if f.Open {
		host.Modal(c, "编辑订阅", &f.Open, func() {
			if f.Waiting != "" {
				ui.Text(c, widget.Tr(c, "读取订阅…")).TextColor(t.TextMuted)
				return
			}
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				fieldHeight := float32(265)
				if host.RenderingPopup {
					fieldHeight = max(fieldHeight, host.PopupHeight-145)
				}
				scroll.Scroll(c).FillWidth().MaxHeight(fieldHeight).Children(func() {
					ui.Column(c).FillWidth().Gap(9).Children(func() {
						form.FieldGroup(c, widget.Tr(c, "订阅名称"), form.FieldGroupOptions{}, func() { ui.TextInput(c, &f.Draft.Name).FillWidth() })
						form.FieldGroup(c, widget.Tr(c, "订阅链接"), form.FieldGroupOptions{}, func() { ui.TextInput(c, &f.Draft.URL).FillWidth() })
						form.FieldGroup(c, "User-Agent", form.FieldGroupOptions{Help: widget.Tr(c, "留空使用抗审查伪装配置中的浏览器请求头")}, func() { ui.TextInput(c, &f.Draft.UserAgent).FillWidth() })
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, widget.Tr(c, "拉取方式")).FontSize(11.5).TextColor(t.TextMuted)
							curMode := f.Draft.FetchMode
							if curMode == "" {
								curMode = "auto"
							}
							for _, fm := range []struct{ id, label string }{
								{"auto", "自动回退"},
								{"direct", "仅直连"},
								{"proxy", "仅代理"},
							} {
								opts := []widget.ButtonOption{}
								if curMode == fm.id {
									opts = append(opts, widget.Tinted())
								}
								if widget.Button(c, fm.label, opts...).Label("订阅拉取方式 " + fm.id).Height(25).FontSize(11).Clicked() {
									f.Draft.FetchMode = fm.id
								}
							}
						})
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
								ui.Text(c, widget.Tr(c, "包含正则（可选）")).FontSize(11).TextColor(t.TextMuted)
								ui.TextInput(c, &f.Draft.IncludeRegex).Label("包含正则").FillWidth().Height(30).Placeholder("^(JP|SG)")
							})
							ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
								ui.Text(c, widget.Tr(c, "排除正则（可选）")).FontSize(11).TextColor(t.TextMuted)
								ui.TextInput(c, &f.Draft.ExcludeRegex).Label("排除正则").FillWidth().Height(30).Placeholder("过期|官网")
							})
						})
						form.FieldGroup(c, widget.Tr(c, "自动更新间隔（分钟）"), form.FieldGroupOptions{Help: widget.Tr(c, "0 为仅手动更新；自动更新最小 15 分钟")}, func() { ui.TextInput(c, &f.Interval).Width(120) })
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Checkbox(c, &f.Draft.Enabled, widget.Tr(c, "启用订阅"))
							ui.Checkbox(c, &f.Draft.AutoProbe, widget.Tr(c, "更新后自动测速"))
							ui.Checkbox(c, &f.Draft.AutoExit, widget.Tr(c, "更新后自动查出口"))
						})
					})
				})
				if snap.SourceResult != "" {
					ui.Text(c, snap.SourceResult).FontSize(11).TextColor(t.Warning).MaxLines(2)
				}
				ui.Row(c).Gap(8).Children(func() {
					if f.Saving {
						widget.Button(c, "保存中…", widget.Disabled(), widget.WithIcon(lucide.Save()))
					} else if widget.Button(c, "保存订阅", widget.Primary(), widget.WithIcon(lucide.Save())).Clicked() {
						interval, err := strconv.Atoi(f.Interval)
						if err != nil {
							f.Draft.IntervalMinutes = -1
						} else {
							f.Draft.IntervalMinutes = interval
						}
						f.Saving = true
						svc.SaveSource(f.Draft)
					}
					if widget.Button(c, "取消").Clicked() {
						f.Open = false
						f.Draft.URL = ""
						svc.CloseSourceEditor()
					}
				})
			})
		})
	}
	if p.Deleting != "" {
		open := true
		host.Modal(c, "删除订阅", &open, func() {
			ui.Column(c).FillWidth().Gap(16).Children(func() {
				ui.Text(c, widget.Tr(c, "移除此订阅来源？默认保留节点，并归入手动导入。")).FontSize(12)
				ui.Checkbox(c, &p.RemoveNodes, widget.Tr(c, "同时删除该订阅的节点"))
				if snap.SourceResult != "" {
					ui.Text(c, snap.SourceResult).FontSize(11).TextColor(t.Warning).MaxLines(2)
				}
				ui.Row(c).Gap(8).Children(func() {
					if widget.Button(c, "确认删除订阅", widget.Danger(), widget.WithIcon(lucide.Trash2())).Clicked() {
						svc.DeleteSource(p.Deleting, p.RemoveNodes)
						p.Deleting = ""
					}
					if widget.Button(c, "取消").Clicked() {
						p.Deleting = ""
					}
				})
			})
		})
		if !open {
			p.Deleting = ""
		}
	}
}

// ImportBoxHeight 是导入文本域的最小高度，测试据此确认粘贴区可读。
const ImportBoxHeight = 112

func (p *Page) ImportDialog(c *ui.Context, snap app.Snapshot, svc *app.Service, scroll *widget.Scroller, host Host) {
	if !p.ImportOpen {
		return
	}
	host.Modal(c, "添加订阅", &p.ImportOpen, func() { p.importCard(c, snap, svc, scroll, host) })
}

func (p *Page) importResult(c *ui.Context, snap app.Snapshot) {
	switch {
	case snap.ImportBusy:
		ui.Text(c, widget.Tr(c, "正在获取订阅并导入节点…")).TextColor(c.Theme().TextMuted).FontSize(12)
	case snap.ImportProblem != "":
		ui.Text(c, snap.ImportProblem).TextColor(c.Theme().Danger).FontSize(12)
	case snap.ImportAdded > 0:
		ui.Text(c, fmt.Sprintf(widget.Tr(c, "已导入 %d 个节点"), snap.ImportAdded)).TextColor(c.Theme().Success).FontSize(12)
	}
}

func (p *Page) importCard(c *ui.Context, snap app.Snapshot, svc *app.Service, scroll *widget.Scroller, host Host) {
	t := c.Theme()
	_, height := c.Size()
	if host.RenderingPopup {
		height = host.PopupHeight
	}
	text := strings.TrimSpace(p.ImportText)
	isURL := strings.HasPrefix(strings.ToLower(text), "https://") || strings.HasPrefix(strings.ToLower(text), "http://")
	completed := p.ImportAttempted && !snap.ImportBusy && snap.ImportAdded > 0 &&
		p.ImportText == p.ImportSubmittedText && p.ImportName == p.ImportSubmittedName
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		scroll.Scroll(c).FillWidth().MaxHeight(max(240, height-150)).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(40, 40).Shrink(0).Radius(13).Center().Background(t.Accent.Alpha(.10)).Children(func() {
						ui.Icon(c, lucide.Download()).Size(20, 20).TextColor(widget.AccentForeground(t))
					})
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						ui.Text(c, widget.Tr(c, "连接你的节点来源")).Bold().FontSize(14)
						ui.Text(c, widget.Tr(c, "粘贴分享链接或订阅地址，自动识别内容格式。")).FontSize(11).MaxLines(2).TextColor(t.TextMuted)
					})
				})
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						ui.Text(c, widget.Tr(c, "订阅名称")).Label("订阅名称标题").FontSize(12)
						ui.Text(c, widget.Tr(c, "可选")).FontSize(10).TextColor(t.TextMuted)
					})
					ui.TextInput(c, &p.ImportName).Label("订阅名称").FillWidth().Height(34).
						Placeholder(widget.Tr(c, "留空时自动命名，仅用于订阅来源")).Disabled(snap.ImportBusy)
				})
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "订阅链接或分享内容")).Label("订阅内容标题").FontSize(12).Grow(1)
						if widget.IconButton(c, widget.Action{
							Label: "粘贴订阅", Glyph: "clipboard", Hint: "从剪贴板粘贴", Disabled: snap.ImportBusy,
						}) {
							p.ImportText = c.ReadClipboard()
						}
					})
					ui.TextArea(c, &p.ImportText).Label("订阅链接或分享内容").FillWidth().Height(ImportBoxHeight).
						Placeholder(widget.Tr(c, "https://… 订阅地址，或 vless://… / vmess://… / trojan://… / hysteria2://…")).
						Background(t.SurfaceHover).Disabled(snap.ImportBusy)
				})
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					label := "支持订阅链接、分享链接、Clash 与 Base64"
					if isURL {
						label = "将保存订阅来源，后续可更新和编辑"
					}
					ui.Icon(c, lucide.Shield()).Size(13, 13).TextColor(t.TextMuted)
					ui.Text(c, widget.Tr(c, label)).FontSize(10).MaxLines(2).Grow(1).TextColor(t.TextMuted)
				})
				if snap.ImportBusy || p.ImportAttempted {
					ink, message := t.TextMuted, widget.Tr(c, "正在获取订阅并导入节点…")
					if !snap.ImportBusy && snap.ImportProblem != "" {
						ink, message = t.Warning, snap.ImportProblem
					}
					if completed {
						ink, message = t.Success, fmt.Sprintf(widget.Tr(c, "已导入 %d 个节点"), snap.ImportAdded)
					}
					if snap.ImportBusy || completed || snap.ImportProblem != "" {
						ui.Box(c).FillWidth().Radius(10).Padding(10).Background(ink.Alpha(.08)).Children(func() {
							ui.Text(c, message).FontSize(11).MaxLines(3).TextColor(ink)
						})
					}
				}
			})
		})
		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if widget.Button(c, "清空", widget.WithIcon(lucide.Eraser())).Disabled(snap.ImportBusy).Clicked() {
				p.ImportText, p.ImportName, p.ImportAttempted = "", "", false
			}
			ui.Spacer(c)
			cancelLabel := "取消"
			if snap.ImportBusy {
				cancelLabel = "后台导入"
			}
			if widget.Button(c, cancelLabel).Clicked() {
				p.ImportOpen = false
			}
			label := "导入"
			impIcon := lucide.Download()
			if snap.ImportBusy {
				label = "导入中…"
			} else if completed {
				label = "完成"
				impIcon = lucide.Check()
			}
			opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(impIcon)}
			if text == "" || snap.ImportBusy {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, label, opts...).Clicked() {
				if completed {
					p.ImportOpen, p.ImportAttempted = false, false
					p.ImportText, p.ImportName = "", ""
				} else {
					p.ImportAttempted = true
					p.ImportSubmittedText, p.ImportSubmittedName = p.ImportText, p.ImportName
					svc.Import(app.ImportInput{Text: p.ImportText, Name: p.ImportName})
				}
			}
		})
	})
}
