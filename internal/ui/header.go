package ui

import (
	"fmt"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/nodes"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

func (r *Root) pageHeader(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	w, _ := c.Size()
	browser := r.cur == PageNodes || r.cur == PageConnections
	compact := w < 1100
	header := ui.Column(c).FillWidth().Shrink(0).Gap(5).Label("页面标题栏")
	if browser {
		header.Height(browserHeaderHeight(w))
	} else if r.cur == PageGroups || r.cur == PageSettings {
		header.Height(56)
	}
	header.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, routeLabel(c, r.cur)).Bold().FontSize(t.Rem(1.5)).SingleLine().Shrink(0)
			switch r.cur {
			case PageConnections:
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 条连接"), r.connections.Count())).FontSize(12).TextColor(t.TextMuted)
			case PageNodes:
				ui.Text(c, widget.Tr(c, nodes.CountLabel(len(r.nodes.VisibleProfiles(snap)), len(snap.Profiles)))).FontSize(12).TextColor(t.TextMuted).SingleLine()
			case PageSources:
				enabledCnt := 0
				for _, s := range snap.Sources {
					if s.Enabled {
						enabledCnt++
					}
				}
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 个订阅 · %d 个已启用"), len(snap.Sources), enabledCnt)).FontSize(12).TextColor(t.TextMuted)
			case PageGroups:
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 个策略"), len(snap.Groups))).FontSize(12).TextColor(t.TextMuted)
			case PageRules:
				ui.Text(c, fmt.Sprintf(widget.Tr(c, "共 %d 条规则"), len(snap.Rules))).FontSize(12).TextColor(t.TextMuted)
			}
			ui.Spacer(c)
			c.Key(int(r.cur))
			if browser && !compact {
				searchW := float32(224)
				if r.cur == PageConnections {
					searchW = 240
				}
				ui.Box(c).Width(searchW).Shrink(0).Children(func() { r.browserSearch(c) })
			}
			switch r.cur {
			case PageGroups:
				if snap.Settings.ActiveGroup != "" && widget.Button(c, "切回单节点出站", widget.WithIcon(lucide.Server())).
					Label("使用单节点").Disabled(snap.GroupBusy).
					Tooltip(widget.Tr(c, "切回单节点直接出站")).Clicked() {
					r.svc.SetPolicy("", "", true)
				}
				if widget.Button(c, "新建策略", widget.Primary(), widget.WithIcon(lucide.Plus())).
					Label("新建策略组").Disabled(snap.GroupBusy).
					Tooltip(widget.Tr(c, "支持锁定固定出口国家，并配置固定节点、最低延迟、负载均衡或故障转移")).Clicked() {
					r.policies.OpenNewGroup(snap)
				}
			case PageSettings:
				f := &r.settingsF
				dirty := f.IsDirty(snap)
				if !dirty && !snap.SettingsSaving && !f.Pending {
					widget.Badge(c, "✓ 已同步", t.TextMuted)
				} else if dirty {
					widget.Badge(c, "● 未保存", t.Warning)
				}
				if snap.SettingsSaving || f.Pending {
					widget.Button(c, "保存中…", widget.Disabled(), widget.WithIcon(lucide.Save()))
				} else if prob := f.FirstProblem(); prob != "" {
					widget.Button(c, "保存", widget.Disabled(), widget.WithIcon(lucide.Save())).Tooltip(prob)
				} else if widget.Button(c, "保存", widget.Primary(), widget.WithIcon(lucide.Save())).
					Tooltip(widget.Tr(c, "改模式或端口后需要重新连接才生效")).Clicked() {
					r.settingsF.Save(r.svc)
				}
				if widget.Button(c, "还原", widget.WithIcon(lucide.RotateCcw())).Label("取消").
					Disabled(snap.SettingsSaving || f.Pending).Clicked() {
					r.settingsF.Cancel(snap)
					r.dataRoot.Clear()
				}
			case PageConnections:
				if !compact {
					r.connectionFilters(c)
				}
				pauseLabel := "暂停刷新"
				pauseIcon := lucide.Pause()
				pauseOpts := []widget.ButtonOption{}
				if r.connections.Paused {
					pauseLabel = "继续刷新"
					pauseIcon = lucide.Play()
					pauseOpts = append(pauseOpts, widget.Warning())
				}
				pauseOpts = append(pauseOpts, widget.WithIcon(pauseIcon))
				if widget.Button(c, pauseLabel, pauseOpts...).Height(32).Clicked() {
					r.connections.Paused = !r.connections.Paused
				}
			case PageNodes:
				if r.svc.Testing() {
					if widget.Button(c, "取消延迟测速", widget.Warning(), widget.WithIcon(lucide.Square())).Clicked() {
						r.svc.CancelTest()
					}
				} else if widget.Button(c, "延迟测速", widget.WithIcon(lucide.Zap())).Clicked() {
					r.svc.TestAll()
				}
				running := false
				for _, test := range snap.NodeSpeeds {
					running = running || test.Running
				}
				if running {
					if widget.Button(c, "停止下载测速", widget.Warning(), widget.WithIcon(lucide.Square())).Clicked() {
						r.svc.CancelDownload()
					}
				} else {
					visible := r.nodes.VisibleProfiles(snap)
					opts := []widget.ButtonOption{widget.WithIcon(lucide.Download())}
					if len(visible) == 0 {
						opts = append(opts, widget.Disabled())
					}
					if widget.Button(c, "下载测速", opts...).
						Tooltip(widget.Tr(c, "顺序测试当前列表节点的单连接下载速度，可随时点击停止")).Clicked() {
						if r.nodes.DrawerOpen && r.nodes.Selected != "" {
							r.svc.TestDownload(r.nodes.Selected)
						} else if len(visible) == 1 {
							r.svc.TestDownload(visible[0].ID)
						} else {
							ids := make([]string, len(visible))
							for i := range visible {
								ids[i] = visible[i].ID
							}
							r.svc.TestDownloads(ids)
						}
					}
				}
				if !compact {
					inspecting := false
					for _, d := range snap.NodeDetails {
						if d.Loading {
							inspecting = true
							break
						}
					}
					if inspecting {
						if widget.Button(c, "停止查询", widget.Warning(), widget.WithIcon(lucide.Square())).Clicked() {
							r.svc.CancelNodeLookup()
						}
					} else {
						visible := r.nodes.VisibleProfiles(snap)
						var missing []string
						for _, p := range visible {
							if snap.NodeDetails[p.ID].IP == "" {
								missing = append(missing, p.ID)
							}
						}
						opts := []widget.ButtonOption{widget.WithIcon(lucide.Globe())}
						if len(missing) == 0 {
							opts = append(opts, widget.Disabled())
						}
						if widget.Button(c, "补齐出口 IP", opts...).Label("补齐出口").
							Tooltip(widget.Tr(c, "顺序查询当前列表中尚未获取出口 IP 与国旗的节点")).Clicked() {
							r.svc.InspectNodes(missing)
						}
					}
					if widget.Button(c, "导入", widget.Primary(), widget.WithIcon(lucide.Plus())).Label("+ 导入").Clicked() {
						r.sources.ImportOpen = true
						r.sources.ImportAttempted = false
					}
				}
			case PageSources:
				anyUpdating := false
				anyEnabled := false
				for _, s := range snap.Sources {
					anyUpdating = anyUpdating || s.Updating
					anyEnabled = anyEnabled || s.Enabled
				}
				if len(snap.Sources) > 0 {
					opts := []widget.ButtonOption{widget.WithIcon(lucide.RefreshCw())}
					if anyUpdating || !anyEnabled {
						opts = append(opts, widget.Disabled())
					}
					if widget.Button(c, "全部更新", opts...).Clicked() {
						r.svc.RefreshAllSources()
					}
				}
				if widget.Button(c, "添加订阅", widget.Primary(), widget.WithIcon(lucide.Plus())).Clicked() {
					r.sources.ImportOpen = true
					r.sources.ImportAttempted = false
				}
			case PageRules:
				if widget.Button(c, "新建规则", widget.Primary(), widget.WithIcon(lucide.Plus())).Clicked() {
					r.rules.Form.BlankRule()
				}
			case PageLogs:
				copied := c.Now().Before(r.logPage.CopiedUntil)
				copyLabel := "复制日志"
				copyIcon := lucide.Copy()
				if copied {
					copyLabel = "已复制"
					copyIcon = lucide.Check()
				}
				opts := []widget.ButtonOption{widget.WithIcon(copyIcon)}
				if r.logPage.Empty() {
					opts = append(opts, widget.Disabled())
				}
				if widget.Button(c, copyLabel, opts...).Clicked() {
					r.logPage.Copy(c)
				}
				if widget.Button(c, "清空", widget.WithIcon(lucide.Eraser())).Clicked() {
					r.svc.ClearLogs()
				}
				if snap.DiagnosticSaving {
					widget.Button(c, "正在导出…", widget.Disabled(), widget.WithIcon(lucide.FileArchive()))
				} else if widget.Button(c, "导出诊断包", widget.Primary(), widget.WithIcon(lucide.FileArchive())).Clicked() {
					r.svc.ExportDiagnosticsAsync()
				}
			}
		})
		if browser && compact {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() { r.browserSearch(c) })
				if r.cur == PageConnections {
					r.connectionFilters(c)
				} else if r.cur == PageNodes {
					if widget.Button(c, "导入", widget.Primary(), widget.WithIcon(lucide.Plus())).Label("+ 导入").Height(32).Clicked() {
						r.sources.ImportOpen = true
						r.sources.ImportAttempted = false
					}
				}
			})
		}
		description := widget.Tr(c, pageDescription(r.cur))
		descriptionColor := t.TextMuted
		if r.cur == PageSettings && r.settingsF.Result != "" {
			description = widget.Tr(c, r.settingsF.Result)
			descriptionColor = t.Success
			if snap.SettingsError != "" {
				descriptionColor = t.Danger
			}
		}
		ui.Text(c, description).TextColor(descriptionColor).FontSize(12).SingleLine().
			Tooltip(description)
	})
}

// 第二行标题栏让控件在最小窗口宽度下仍可使用。
func browserHeaderHeight(width float32) float32 {
	if width < 1100 {
		return 104
	}
	return 60
}

func (r *Root) browserSearch(c *ui.Context) {
	if r.cur == PageNodes {
		r.nodes.SearchBox(c)
		return
	}
	widget.SearchInput(c, "搜索连接", &r.connections.Query, "搜索目标、来源或协议")
}

func (r *Root) connectionFilters(c *ui.Context) {
	for _, mode := range []struct{ label, value string }{{"全部", ""}, {"TCP", "tcp"}, {"UDP", "udp"}} {
		opts := []widget.ButtonOption{}
		if r.connections.Network == mode.value {
			opts = append(opts, widget.Tinted())
		}
		if widget.Button(c, mode.label, opts...).Height(32).Clicked() {
			r.connections.Network = mode.value
		}
	}
}
