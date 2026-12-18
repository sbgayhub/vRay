package ui

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
)

const projectURL = "https://github.com/sbgayhub/vray"

func (r *Root) aboutSettingsSection(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	settingsCard(c, "info", "故障诊断与法律条款", nil, func() {
		ui.Text(c, tr(c, "诊断包会自动脱敏全部节点 UUID、密码、订阅 URL 与二级主机地址，绝不读取系统凭据库中的机密，可安全附在公开 Issue 中。")).
			FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
		if snap.DiagnosticResult != "" {
			ui.Text(c, snap.DiagnosticResult).FontSize(11).TextColor(accentForeground(t)).MaxLines(2)
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if snap.DiagnosticSaving {
				textButton(c, "正在导出…", disabled(), withIcon(lucide.FileArchive())).Height(30).FontSize(11.5)
			} else if textButton(c, "导出脱敏诊断包 (.zip)", withIcon(lucide.FileArchive())).
				Label("导出诊断包").Height(30).FontSize(11.5).Clicked() {
				r.svc.ExportDiagnosticsAsync()
			}
			if textButton(c, "免责声明与使用协议", withIcon(lucide.Scale())).Height(30).FontSize(11.5).Clicked() {
				r.legalOpen = true
			}
			if textButton(c, "GitHub 开源仓库", withIcon(lucide.Github())).Label("GitHub").Height(30).FontSize(11.5).Clicked() {
				c.OpenURL(projectURL)
			}
		})
	})
}
