package ui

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

type sourceForm struct {
	open, saving bool
	waiting      string
	draft        app.SourceEdit
	interval     string
}

func (r *Root) sources(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(16).Children(func() {
		r.importResult(c, snap)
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
		if width-r.sidebarWidth() >= 640 {
			cols = 2
		}
		for start := 0; start < len(snap.Sources); start += cols {
			end := min(len(snap.Sources), start+cols)
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
				for _, src := range snap.Sources[start:end] {
					c.Key(src.ID)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { r.sourceCard(c, src) })
				}
				if cols == 2 && end-start == 1 {
					ui.Box(c).Grow(1).Basis(0)
				}
			})
		}
	})
}

func (r *Root) sourceCard(c *ui.Context, src app.SourceView) {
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
				r.svc.SetSourceEnabled(src.ID, !src.Enabled)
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
				r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
				r.nodeSource = src.ID
				r.nodeSel = -1
				if r.nodeCollapsed != nil {
					r.nodeCollapsed[src.ID] = false
				}
			}
			if src.Updating {
				widget.Button(c, "更新中…", widget.Disabled(), widget.WithIcon(lucide.RefreshCw())).Height(28).FontSize(11.5)
			} else if widget.Button(c, "更新", widget.WithIcon(lucide.RefreshCw())).Label("更新订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				r.svc.RefreshSource(src.ID)
			}
			if widget.Button(c, "编辑", widget.WithIcon(lucide.SquarePen())).Label("编辑订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				r.sourceF = sourceForm{open: true, waiting: src.ID}
				r.svc.EditSource(src.ID)
			}
			ui.Spacer(c)
			if widget.Button(c, "删除", widget.Danger(), widget.WithIcon(lucide.Trash2())).Label("删除订阅 " + src.Name).Height(28).FontSize(11.5).Clicked() {
				r.sourceDeleting = src.ID
				r.sourceRemoveNodes = false
			}
		})
	}).FillHeight().Padding(16, 18).Gap(11).Border(1, t.Border)
	if !src.Enabled {
		card.Opacity(0.75)
	}
}

func (r *Root) sourceDialog(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	f := &r.sourceF
	if f.open && f.waiting != "" && snap.SourceDraft != nil && snap.SourceDraft.ID == f.waiting {
		f.draft, f.waiting = *snap.SourceDraft, ""
		f.interval = strconv.Itoa(f.draft.IntervalMinutes)
	}
	if f.saving && snap.SourceResult != "" {
		f.saving = false
		if snap.SourceDraft == nil && snap.SourceResult == "订阅已保存" {
			f.open = false
			f.draft.URL = ""
		}
	}
	if f.open {
		r.modal(c, "编辑订阅", &f.open, func() {
			if f.waiting != "" {
				ui.Text(c, widget.Tr(c, "读取订阅…")).TextColor(t.TextMuted)
				return
			}
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				fieldHeight := float32(265)
				if r.renderingPopup {
					fieldHeight = max(fieldHeight, r.popupLayoutHeight-145)
				}
				r.scroll.Scroll(c).FillWidth().MaxHeight(fieldHeight).Children(func() {
					ui.Column(c).FillWidth().Gap(9).Children(func() {
						form.FieldGroup(c, widget.Tr(c, "订阅名称"), form.FieldGroupOptions{}, func() { ui.TextInput(c, &f.draft.Name).FillWidth() })
						form.FieldGroup(c, widget.Tr(c, "订阅链接"), form.FieldGroupOptions{}, func() { ui.TextInput(c, &f.draft.URL).FillWidth() })
						form.FieldGroup(c, "User-Agent", form.FieldGroupOptions{Help: widget.Tr(c, "留空使用抗审查伪装配置中的浏览器请求头")}, func() { ui.TextInput(c, &f.draft.UserAgent).FillWidth() })
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, widget.Tr(c, "拉取方式")).FontSize(11.5).TextColor(t.TextMuted)
							curMode := f.draft.FetchMode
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
									f.draft.FetchMode = fm.id
								}
							}
						})
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
								ui.Text(c, widget.Tr(c, "包含正则（可选）")).FontSize(11).TextColor(t.TextMuted)
								ui.TextInput(c, &f.draft.IncludeRegex).Label("包含正则").FillWidth().Height(30).Placeholder("^(JP|SG)")
							})
							ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
								ui.Text(c, widget.Tr(c, "排除正则（可选）")).FontSize(11).TextColor(t.TextMuted)
								ui.TextInput(c, &f.draft.ExcludeRegex).Label("排除正则").FillWidth().Height(30).Placeholder("过期|官网")
							})
						})
						form.FieldGroup(c, widget.Tr(c, "自动更新间隔（分钟）"), form.FieldGroupOptions{Help: widget.Tr(c, "0 为仅手动更新；自动更新最小 15 分钟")}, func() { ui.TextInput(c, &f.interval).Width(120) })
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Checkbox(c, &f.draft.Enabled, widget.Tr(c, "启用订阅"))
							ui.Checkbox(c, &f.draft.AutoProbe, widget.Tr(c, "更新后自动测速"))
							ui.Checkbox(c, &f.draft.AutoExit, widget.Tr(c, "更新后自动查出口"))
						})
					})
				})
				if snap.SourceResult != "" {
					ui.Text(c, snap.SourceResult).FontSize(11).TextColor(t.Warning).MaxLines(2)
				}
				ui.Row(c).Gap(8).Children(func() {
					if f.saving {
						widget.Button(c, "保存中…", widget.Disabled(), widget.WithIcon(lucide.Save()))
					} else if widget.Button(c, "保存订阅", widget.Primary(), widget.WithIcon(lucide.Save())).Clicked() {
						interval, err := strconv.Atoi(f.interval)
						if err != nil {
							f.draft.IntervalMinutes = -1
						} else {
							f.draft.IntervalMinutes = interval
						}
						f.saving = true
						r.svc.SaveSource(f.draft)
					}
					if widget.Button(c, "取消").Clicked() {
						f.open = false
						f.draft.URL = ""
						r.svc.CloseSourceEditor()
					}
				})
			})
		})
	}
	if r.sourceDeleting != "" {
		open := true
		r.modal(c, "删除订阅", &open, func() {
			ui.Column(c).FillWidth().Gap(16).Children(func() {
				ui.Text(c, widget.Tr(c, "移除此订阅来源？默认保留节点，并归入手动导入。")).FontSize(12)
				ui.Checkbox(c, &r.sourceRemoveNodes, widget.Tr(c, "同时删除该订阅的节点"))
				if snap.SourceResult != "" {
					ui.Text(c, snap.SourceResult).FontSize(11).TextColor(t.Warning).MaxLines(2)
				}
				ui.Row(c).Gap(8).Children(func() {
					if widget.Button(c, "确认删除订阅", widget.Danger(), widget.WithIcon(lucide.Trash2())).Clicked() {
						r.svc.DeleteSource(r.sourceDeleting, r.sourceRemoveNodes)
						r.sourceDeleting = ""
					}
					if widget.Button(c, "取消").Clicked() {
						r.sourceDeleting = ""
					}
				})
			})
		})
		if !open {
			r.sourceDeleting = ""
		}
	}
}

const importBoxHeight = 112

func (r *Root) importDialog(c *ui.Context, snap app.Snapshot) {
	if !r.importOpen {
		return
	}
	r.modal(c, "添加订阅", &r.importOpen, func() { r.importCard(c, snap) })
}

func (r *Root) importResult(c *ui.Context, snap app.Snapshot) {
	switch {
	case snap.ImportBusy:
		ui.Text(c, widget.Tr(c, "正在获取订阅并导入节点…")).TextColor(c.Theme().TextMuted).FontSize(12)
	case snap.ImportProblem != "":
		ui.Text(c, snap.ImportProblem).TextColor(c.Theme().Danger).FontSize(12)
	case snap.ImportAdded > 0:
		ui.Text(c, fmt.Sprintf(widget.Tr(c, "已导入 %d 个节点"), snap.ImportAdded)).TextColor(c.Theme().Success).FontSize(12)
	}
}

func (r *Root) importCard(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	_, height := c.Size()
	if r.renderingPopup {
		height = r.popupLayoutHeight
	}
	text := strings.TrimSpace(r.importText)
	isURL := strings.HasPrefix(strings.ToLower(text), "https://") || strings.HasPrefix(strings.ToLower(text), "http://")
	completed := r.importAttempted && !snap.ImportBusy && snap.ImportAdded > 0 &&
		r.importText == r.importSubmittedText && r.importName == r.importSubmittedName
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		r.scroll.Scroll(c).FillWidth().MaxHeight(max(240, height-150)).Children(func() {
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
					ui.TextInput(c, &r.importName).Label("订阅名称").FillWidth().Height(34).
						Placeholder(widget.Tr(c, "留空时自动命名，仅用于订阅来源")).Disabled(snap.ImportBusy)
				})
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, widget.Tr(c, "订阅链接或分享内容")).Label("订阅内容标题").FontSize(12).Grow(1)
						if widget.IconButton(c, widget.Action{
							Label: "粘贴订阅", Glyph: "clipboard", Hint: "从剪贴板粘贴", Disabled: snap.ImportBusy,
						}) {
							r.importText = c.ReadClipboard()
						}
					})
					ui.TextArea(c, &r.importText).Label("订阅链接或分享内容").FillWidth().Height(importBoxHeight).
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
				if snap.ImportBusy || r.importAttempted {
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
				r.importText, r.importName, r.importAttempted = "", "", false
			}
			ui.Spacer(c)
			cancelLabel := "取消"
			if snap.ImportBusy {
				cancelLabel = "后台导入"
			}
			if widget.Button(c, cancelLabel).Clicked() {
				r.importOpen = false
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
					r.importOpen, r.importAttempted = false, false
					r.importText, r.importName = "", ""
				} else {
					r.importAttempted = true
					r.importSubmittedText, r.importSubmittedName = r.importText, r.importName
					r.svc.Import(app.ImportInput{Text: r.importText, Name: r.importName})
				}
			}
		})
	})
}
