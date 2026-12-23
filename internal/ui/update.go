package ui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/settings"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

const releasesURL = "https://github.com/sbgayhub/vray/releases"

func appVersion() string {
	if version := mygo.App.Version(); version != "" {
		return version
	}
	return "0.0.0-dev"
}

// updateTitleButton 仅在签名更新器存在可操作状态时显示。首次点击会立即开始下载和校验；
// 暂存完成后，同一按钮会变为明确的重启操作。
func (r *Root) updateTitleButton(c *ui.Context, snap app.Snapshot) {
	update := snap.Update
	if snap.ConsentRequired || update.AvailableVersion == "" {
		return
	}
	switch {
	case update.Installed:
		if widget.Button(c, "重启更新", widget.Primary()).Height(28).FontSize(11).
			Tooltip(widget.Tr(c, "更新已下载并校验完成，重启应用后生效。")).Clicked() {
			r.svc.RelaunchForUpdate()
		}
	case update.Installing:
		label := "更新中…"
		if update.Total > 0 {
			label = fmt.Sprintf(widget.Tr(c, "更新 %d%%"), min(100, int(update.Downloaded*100/update.Total)))
		}
		if widget.Button(c, label, widget.Tinted()).Height(28).FontSize(11).
			Tooltip(widget.Tr(c, "正在安装更新…")).Clicked() {
			r.updateOpen = true
		}
	default:
		if widget.Button(c, fmt.Sprintf(widget.Tr(c, "更新 v%s"), update.AvailableVersion), widget.Primary()).Height(28).FontSize(11).
			Tooltip(widget.Tr(c, "点击下载、校验并准备更新；完成后可重启应用")).Clicked() {
			r.updateOpen = true
			r.svc.InstallUpdate()
		}
	}
}

func (r *Root) updateSettingsSection(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	f := &r.settingsF
	status, colour := updateStatus(c, snap.Update)
	settings.Card(c, "download", "软件更新", nil, func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			widget.Brand(c, 40)
			ui.Column(c).Grow(1).Basis(220).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "vRay "+appVersion()).Bold().FontSize(15.5)
					widget.Badge(c, status, colour)
				})
				coreVer := snap.CoreVer
				if coreVer == "" {
					coreVer = widget.Tr(c, "未启动")
				}
				techMeta := fmt.Sprintf("%s %s · %s/%s · %s", widget.Tr(c, "内嵌 Xray-core"), coreVer, runtime.GOOS, runtime.GOARCH, runtime.Version())
				ui.Text(c, techMeta).FontSize(11.5).FontFeatures("tnum").TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				opts := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.RefreshCw())}
				if snap.Update.Checking || snap.Update.Installing {
					opts = append(opts, widget.Disabled())
				}
				label := "立即检查"
				if snap.Update.Checking {
					label = "检查中…"
				}
				if widget.Button(c, label, opts...).Height(30).FontSize(11.5).Clicked() {
					r.updateOpen = true
					r.svc.CheckForUpdates()
				}
				if snap.Update.AvailableVersion != "" {
					if widget.Button(c, "查看更新", widget.Tinted(), widget.WithIcon(lucide.Download())).Height(30).FontSize(11.5).Clicked() {
						r.updateOpen = true
					}
				}
				if widget.Button(c, "发布记录", widget.WithIcon(lucide.ExternalLink())).Height(30).FontSize(11.5).Clicked() {
					c.OpenURL(releasesURL)
				}
			})
		})

		ui.Divider(c)
		help := widget.Tr(c, "自动检查只查询与内置 Ed25519 公钥签名匹配的发布版本；发现新版本后仍由你确认安装。")
		if !snap.Update.LastCheckedAt.IsZero() {
			help += " · " + widget.Tr(c, "上次检查 ") + snap.Update.LastCheckedAt.Format("15:04")
		}
		settings.ToggleRow(c, "每天 04:00 自动检查更新", help, &f.AutoUpdate)
	})
}

func updateStatus(c *ui.Context, update app.UpdateView) (string, ui.Color) {
	t := c.Theme()
	switch {
	case update.Installing:
		return widget.Tr(c, "正在安装更新…"), t.TextMuted
	case update.Checking:
		return widget.Tr(c, "正在检查更新…"), t.TextMuted
	case update.Error != "":
		return widget.Tr(c, "更新失败"), t.Danger
	case update.Installed:
		return widget.Tr(c, "更新已就绪，重启后生效"), t.Success
	case update.AvailableVersion != "":
		return widget.Tr(c, "发现新版本 v") + update.AvailableVersion, t.Accent
	case update.UpToDate:
		return widget.Tr(c, "已是最新版本"), t.Success
	default:
		return widget.Tr(c, "尚未检查"), t.TextMuted
	}
}

func (r *Root) updateDialog(c *ui.Context, snap app.Snapshot) {
	if !r.updateOpen {
		return
	}
	r.modal(c, "软件更新", &r.updateOpen, func() {
		t := c.Theme()
		update := snap.Update
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(42, 42).Shrink(0).Radius(14).Center().Background(t.Accent.Alpha(.12)).Children(func() {
				ui.Icon(c, lucide.Download()).Size(21, 21).TextColor(widget.AccentForeground(t))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Text(c, widget.Tr(c, "vRay ")+appVersion()).Bold().FontSize(15)
				status, colour := updateStatus(c, update)
				ui.Text(c, widget.Tr(c, status)).FontSize(12).TextColor(colour)
			})
		})

		switch {
		case update.AvailableVersion != "":
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "v"+update.AvailableVersion).Bold().FontSize(22)
				if !update.ReleaseDate.IsZero() {
					ui.Text(c, widget.Tr(c, "发布于 ")+update.ReleaseDate.Local().Format("2006-01-02")).
						FontSize(11).TextColor(t.TextMuted)
				}
			})
			r.scroll.Scroll(c).FillWidth().MaxHeight(220).Children(func() {
				notes := strings.TrimSpace(update.Notes)
				if notes == "" {
					notes = widget.Tr(c, "该版本未提供发布说明。")
				}
				ui.Text(c, notes).FontSize(12).TextColor(t.TextMuted)
			})
		case update.Error != "":
			ui.Box(c).FillWidth().Radius(12).Padding(12).Background(t.Danger.Alpha(.08)).Children(func() {
				ui.Text(c, localizedUpdateError(c, update.Error)).FontSize(12).MaxLines(4).TextColor(t.Danger)
			})
		case update.UpToDate:
			ui.Text(c, widget.Tr(c, "你正在使用最新版本。")).FontSize(13).TextColor(t.Success)
		case !update.Enabled:
			ui.Text(c, widget.Tr(c, "当前构建或安装位置不支持自动更新。可从 GitHub Releases 手动下载。")).
				FontSize(12).TextColor(t.TextMuted).MaxLines(3)
		default:
			ui.Text(c, widget.Tr(c, "正在检查已签名的发布版本…")).FontSize(12).TextColor(t.TextMuted)
		}

		if update.Installing || update.Installed {
			progress := float64(0)
			if update.Total > 0 {
				progress = min(1, float64(update.Downloaded)/float64(update.Total))
			}
			if update.Installed {
				progress = 1
			}
			ui.Progress(c, progress).FillWidth().Height(6)
			label := transferProgress(update.Downloaded, update.Total)
			if update.Installing && update.Total == 0 {
				label = widget.Tr(c, "正在连接更新服务器…")
			}
			if update.Installed {
				label = widget.Tr(c, "更新已下载并校验完成，重启应用后生效。")
			}
			ui.Text(c, widget.Tr(c, label)).FontSize(10).TextColor(t.TextMuted)
		}

		if update.Notes != "" && update.AvailableVersion == "" {
			ui.Text(c, update.Notes).FontSize(11).TextColor(t.TextMuted).MaxLines(4)
		}

		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if update.Installed {
				if widget.Button(c, "立即重启", widget.Primary()).Clicked() {
					r.svc.RelaunchForUpdate()
				}
			} else if update.AvailableVersion != "" {
				opts := []widget.ButtonOption{widget.Primary()}
				if update.Installing || update.Checking {
					opts = append(opts, widget.Disabled())
				}
				label := "安装更新"
				if update.Installing {
					label = "正在安装…"
				}
				if widget.Button(c, label, opts...).Clicked() {
					r.svc.InstallUpdate()
				}
			} else {
				opts := []widget.ButtonOption{widget.Primary()}
				if update.Checking || update.Installing {
					opts = append(opts, widget.Disabled())
				}
				if widget.Button(c, "立即检查", opts...).Clicked() {
					r.svc.CheckForUpdates()
				}
			}
			if !update.Enabled {
				if widget.Button(c, "打开发布页").Clicked() {
					c.OpenURL(releasesURL)
				}
			}
			ui.Spacer(c)
			if widget.Button(c, "稍后").Clicked() {
				r.updateOpen = false
			}
		})
	})
}

func transferProgress(downloaded, total int64) string {
	if total <= 0 {
		return fmt.Sprintf("%.1f MiB", float64(downloaded)/(1<<20))
	}
	return fmt.Sprintf("%.1f / %.1f MiB", float64(downloaded)/(1<<20), float64(total)/(1<<20))
}

func localizedUpdateError(c *ui.Context, message string) string {
	if strings.HasPrefix(message, "更新失败：") {
		return fmt.Sprintf(widget.Tr(c, "更新失败：%s"), strings.TrimPrefix(message, "更新失败："))
	}
	return widget.Tr(c, message)
}

const projectURL = "https://github.com/sbgayhub/vray"

func (r *Root) aboutSettingsSection(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	settings.Card(c, "info", "故障诊断与法律条款", nil, func() {
		ui.Text(c, widget.Tr(c, "诊断包会自动脱敏全部节点 UUID、密码、订阅 URL 与二级主机地址，绝不读取系统凭据库中的机密，可安全附在公开 Issue 中。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		if snap.DiagnosticResult != "" {
			ui.Text(c, snap.DiagnosticResult).FontSize(11).TextColor(widget.AccentForeground(t)).MaxLines(2)
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if snap.DiagnosticSaving {
				widget.Button(c, "正在导出…", widget.Disabled(), widget.WithIcon(lucide.FileArchive())).Height(30).FontSize(11.5)
			} else if widget.Button(c, "导出脱敏诊断包 (.zip)", widget.WithIcon(lucide.FileArchive())).
				Label("导出诊断包").Height(30).FontSize(11.5).Clicked() {
				r.svc.ExportDiagnosticsAsync()
			}
			if widget.Button(c, "免责声明与使用协议", widget.WithIcon(lucide.Scale())).Height(30).FontSize(11.5).Clicked() {
				r.legalOpen = true
			}
			if widget.Button(c, "GitHub 开源仓库", widget.WithIcon(lucide.Github())).Label("GitHub").Height(30).FontSize(11.5).Clicked() {
				c.OpenURL(projectURL)
			}
		})
	})
}

var legalParagraphs = []string{
	"vRay 是本地 Xray 客户端，不提供代理服务器、节点或订阅内容。你需要自行确认节点来源、配置和网络服务合法可靠。",
	"使用 vRay 时必须遵守所在国家或地区的法律法规、网络服务商条款及目标服务的使用规则。不得利用本软件从事违法、侵权、攻击、欺诈或干扰网络正常运行的活动。",
	"代理、TUN、系统代理和订阅更新会改变网络路径或系统设置。请了解相关风险，并在操作前备份重要数据。软件会记录节点和订阅配置、出口信息及测速结果到本地数据目录。",
	"更新功能会访问 GitHub 发布页，只安装与内置公钥签名匹配的版本。自动检查可由你关闭；发现新版本后仍由你决定是否安装。",
	"软件按现状提供，不承诺持续可用、无错误或适合特定用途。在法律允许的范围内，作者不对因配置错误、节点故障、网络中断、数据损失、第三方服务或违规使用造成的损失承担责任。",
	"继续使用表示你已阅读并同意本免责声明与使用协议。",
}

func (r *Root) legalDialog(c *ui.Context) {
	if !r.legalOpen {
		return
	}
	r.modal(c, "免责声明与使用协议", &r.legalOpen, func() {
		legalContent(c, false)
		ui.Divider(c)
		ui.Row(c).FillWidth().Children(func() {
			ui.Spacer(c)
			if widget.Button(c, "关闭", widget.Primary()).Clicked() {
				r.legalOpen = false
			}
		})
	})
}

func (r *Root) consentDialog(c *ui.Context, snap app.Snapshot) {
	if !snap.ConsentRequired {
		r.consentOpen = false
		return
	}
	r.consentOpen = true
	r.blockingModal(c, "免责声明与使用协议", &r.consentOpen, func() {
		t := c.Theme()
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(42, 42).Shrink(0).Radius(14).Center().Background(t.Warning.Alpha(.12)).Children(func() {
				ui.Icon(c, lucide.Shield()).Size(21, 21).TextColor(t.Warning)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Text(c, widget.Tr(c, "首次使用前请阅读并同意以下条款")).Bold().FontSize(14)
				ui.Text(c, widget.Tr(c, "同意后才能启动订阅更新、Geo 下载和应用更新检查。")).FontSize(11).TextColor(t.TextMuted)
			})
		})
		legalContent(c, true)
		if snap.Problem != nil && snap.Problem.Code == "STORE_ERROR" {
			ui.Text(c, snap.Problem.Message).FontSize(11).TextColor(t.Danger).MaxLines(2)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if widget.Button(c, "不同意并退出").Clicked() {
				mygo.App.Quit()
			}
			ui.Spacer(c)
			label := "同意并继续"
			opts := []widget.ButtonOption{widget.Primary()}
			if r.consentSaving != nil {
				select {
				case <-r.consentSaving:
					r.consentSaving = nil
				default:
					label = "正在保存…"
					opts = append(opts, widget.Disabled())
				}
			}
			if widget.Button(c, label, opts...).Clicked() {
				r.consentSaving = r.svc.AcceptTerms()
			}
		})
	})
}

func legalContent(c *ui.Context, compact bool) {
	t := c.Theme()
	height := float32(300)
	if compact {
		height = 250
	}
	if _, viewportHeight := c.Size(); viewportHeight > 0 {
		height = min(height, viewportHeight-190)
	}
	height = max(160, height)
	ui.Scroll(c).FillWidth().MinHeight(0).MaxHeight(height).Children(func() {
		ui.Column(c).FillWidth().Gap(9).Children(func() {
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "协议版本 %d"), store.LegalVersion)).FontSize(10).TextColor(t.TextMuted)
			for _, paragraph := range legalParagraphs {
				ui.Text(c, widget.Tr(c, paragraph)).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}
