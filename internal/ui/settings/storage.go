package settings

import (
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/app/prefs"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// SelfCheck 是环境报告：每项检查一行，每行带文字说明，
// 使状态不只依赖颜色。
func (f *Draft) SelfCheck(c *ui.Context, snap app.Snapshot, svc *app.Service, sidebarWidth float32) {
	t := c.Theme()
	w, _ := c.Size()
	if snap.Checks != nil {
		f.Checks = snap.Checks
	}

	Card(c, "shield", "环境自检", func() {
		if snap.Checking {
			widget.Button(c, "检查中…", widget.Disabled(), widget.WithIcon(lucide.RefreshCw())).Height(26).FontSize(11)
		} else if widget.Button(c, "运行自检", widget.WithIcon(lucide.RefreshCw())).Height(26).FontSize(11).Clicked() {
			svc.RunSelfCheck()
		}
	}, func() {
		if len(f.Checks) == 0 {
			ui.Text(c, widget.Tr(c, "还没有运行过自检。")).
				TextColor(t.TextMuted).FontSize(t.Rem(0.85))
			return
		}

		cols := 1
		if w-sidebarWidth >= 660 {
			cols = 2
		}
		ui.Grid(c).Columns(cols).Gap(10).FillWidth().Children(func() {
			for _, check := range f.Checks {
				ui.Row(c).Label("自检项卡片 "+check.Name).FillWidth().MinWidth(0).
					Padding(10, 12).Radius(10).Gap(10).AlignItems(ui.Start).
					Background(t.Background.Alpha(0.45)).Border(1, t.Border.Alpha(0.8)).Children(func() {
					label, colour := checkLabel(check.State, t)
					widget.Badge(c, label, colour)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, check.Name).Bold().FontSize(12)
						if check.Detail != "" {
							ui.Text(c, check.Detail).TextColor(t.TextMuted).
								FontSize(11).MaxLines(2).Tooltip(check.Detail)
						}
					})
				})
			}
		})
	})
}

// checkLabel 将检查状态转换为文字和颜色。文字承载含义；
// 颜色只起强化作用。
func checkLabel(state prefs.CheckState, t *ui.Theme) (string, ui.Color) {
	switch state {
	case prefs.CheckOK:
		return "正常", t.Success
	case prefs.CheckWarn:
		return "注意", t.Warning
	case prefs.CheckFail:
		return "失败", t.Danger
	default:
		return string(state), t.TextMuted
	}
}

func (f *Draft) BackupSection(c *ui.Context, svc *app.Service, preview func()) {
	t := c.Theme()

	Card(c, "file-text", "实时内核配置预览 (Xray config.json)", nil, func() {
		ui.Text(c, widget.Tr(c, "即时查看当前节点、路由、DNS、TUN 与抗审查参数编译出的完整 Xray 配置；默认自动脱敏所有凭据，支持分段查看与复制。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if widget.Button(c, "查看生成配置", widget.Primary(), widget.WithIcon(lucide.FileText())).Height(30).Clicked() {
				preview()
			}
		})
	})

	Card(c, "archive", "配置备份与恢复", nil, func() {
		ui.Text(c, widget.Tr(c, "导出非机密配置（设置、规则、策略组、订阅与可选节点元数据；绝不含明文密码、UUID 或订阅地址），支持一键复制到剪贴板或粘贴 JSON 恢复。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(3)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Checkbox(c, &f.backupIncludeProfiles, widget.Tr(c, "备份包含节点元数据（不含密钥）"))
			ui.Spacer(c)
			if widget.Button(c, "导出备份到剪贴板", widget.Primary(), widget.WithIcon(lucide.Copy())).Height(30).Clicked() {
				raw, err := svc.ExportBackup(f.backupIncludeProfiles)
				if err != nil {
					f.backupMsg = err.Error()
					f.backupErr = true
				} else {
					c.WriteClipboard(string(raw))
					f.backupText = string(raw)
					f.backupMsg = widget.Tr(c, "已将非机密配置备份复制到剪贴板")
					f.backupErr = false
				}
			}
			if widget.Button(c, "从剪贴板粘贴", widget.WithIcon(lucide.Clipboard())).Height(30).Clicked() {
				f.backupText = c.ReadClipboard()
			}
		})
		ui.TextArea(c, &f.backupText).Label("配置备份 JSON").FillWidth().Height(96).
			Placeholder(widget.Tr(c, "粘贴导出的 vRay 配置备份 JSON，点击下方按钮恢复…"))
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			opts := []widget.ButtonOption{widget.WithIcon(lucide.Download())}
			if strings.TrimSpace(f.backupText) == "" {
				opts = append(opts, widget.Disabled())
			}
			if widget.Button(c, "恢复此备份", opts...).Height(30).Clicked() {
				if err := svc.ImportBackup([]byte(f.backupText)); err != nil {
					f.backupMsg = err.Error()
					f.backupErr = true
				} else {
					f.backupMsg = widget.Tr(c, "配置备份已恢复")
					f.backupErr = false
					f.Reload(svc.State().Snapshot())
				}
			}
			if f.backupMsg != "" {
				ink := t.Success
				if f.backupErr {
					ink = t.Danger
				}
				ui.Text(c, f.backupMsg).FontSize(11.5).TextColor(ink).Grow(1)
			}
		})
	})
}
