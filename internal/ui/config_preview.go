package ui

import (
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/ui/widget"
)

// configPreviewState 保存实时 Xray config.json 预览弹窗的本地状态。
// 内容仅在打开弹窗、切换分段或切换脱敏模式时按需刷新，绝不在每帧重新构建配置。
type configPreviewState struct {
	open        bool
	section     string // all | dns | inbounds | outbounds | routing | observatory
	redact      bool
	content     string
	errMsg      string
	copiedUntil time.Time
	copiedLabel string
}

func (r *Root) openConfigPreview() {
	r.configPreview = configPreviewState{
		open:    true,
		section: "all",
		redact:  true,
	}
	r.refreshConfigPreview()
}

func (r *Root) refreshConfigPreview() {
	p := &r.configPreview
	if p.section == "" {
		p.section = "all"
	}
	text, err := r.svc.PreviewXrayConfig(p.section, p.redact)
	if err != nil {
		p.content = ""
		p.errMsg = err.Error()
		return
	}
	p.content = text
	p.errMsg = ""
}

func (r *Root) configPreviewDialog(c *ui.Context) {
	p := &r.configPreview
	if !p.open {
		return
	}
	t := c.Theme()

	r.modal(c, "Xray 配置预览", &p.open, func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			// 顶部状态与脱敏提示条
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if p.redact {
					widget.Badge(c, "凭据已脱敏（可安全截图或分享）", t.Success)
				} else {
					widget.Badge(c, "当前为明文模式（仅限本机排查，请勿外传）", t.Warning)
				}
				ui.Spacer(c)
				if widget.Button(c, "刷新", widget.WithIcon(lucide.RefreshCw())).Height(26).FontSize(11).Clicked() {
					r.refreshConfigPreview()
				}
				toggleLabel := "显示明文"
				toggleIcon := lucide.LockOpen()
				if !p.redact {
					toggleLabel = "恢复脱敏"
					toggleIcon = lucide.Lock()
				}
				if widget.Button(c, toggleLabel, widget.WithIcon(toggleIcon)).Label("切换配置脱敏").Height(26).FontSize(11).Clicked() {
					p.redact = !p.redact
					r.refreshConfigPreview()
				}
			})

			// 模块分段选择器
			ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
				for _, sec := range []struct{ id, label string }{
					{"all", "全部配置"},
					{"inbounds", "入站"},
					{"outbounds", "出站"},
					{"routing", "路由"},
					{"dns", "DNS"},
					{"observatory", "观测"},
				} {
					opts := []widget.ButtonOption{}
					if p.section == sec.id {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, sec.label, opts...).Label("预览分段 " + sec.label).Height(26).FontSize(11).Clicked() {
						if p.section != sec.id {
							p.section = sec.id
							r.refreshConfigPreview()
						}
					}
				}
			})

			// JSON 预览滚动区
			_, height := c.Size()
			codeH := min(float32(380), max(float32(180), height-240))
			if r.renderingPopup {
				codeH = max(float32(200), r.popupLayoutHeight-220)
			}
			ui.Box(c).FillWidth().Radius(10).Background(t.Background.Alpha(0.75)).Border(1, t.Border).Children(func() {
				r.scroll.Keyed(c, "config-preview-code").FillWidth().Height(codeH).Padding(10, 12).Children(func() {
					if p.errMsg != "" {
						ui.Text(c, p.errMsg).FontSize(12).TextColor(t.Warning)
					} else {
						ui.Text(c, p.content).FontSize(11).FontFeatures("tnum")
					}
				})
			})

			// 底部复制与关闭操作栏
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				copied := c.Now().Before(p.copiedUntil)
				redactCopyLabel := "复制脱敏配置"
				if copied && p.copiedLabel == "redacted" {
					redactCopyLabel = "已复制脱敏配置"
				}
				optsRedact := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.Copy())}
				if p.errMsg != "" {
					optsRedact = append(optsRedact, widget.Disabled())
				}
				if widget.Button(c, redactCopyLabel, optsRedact...).Height(30).FontSize(11.5).Clicked() {
					if safeText, err := r.svc.PreviewXrayConfig(p.section, true); err == nil {
						c.WriteClipboard(safeText)
						p.copiedUntil = c.Now().Add(2 * time.Second)
						p.copiedLabel = "redacted"
					}
				}

				curCopyLabel := "复制当前显示"
				if copied && p.copiedLabel == "current" {
					curCopyLabel = "已复制"
				}
				optsCur := []widget.ButtonOption{widget.WithIcon(lucide.Copy())}
				if p.content == "" || p.errMsg != "" {
					optsCur = append(optsCur, widget.Disabled())
				}
				if widget.Button(c, curCopyLabel, optsCur...).Height(30).FontSize(11.5).Clicked() {
					c.WriteClipboard(p.content)
					p.copiedUntil = c.Now().Add(2 * time.Second)
					p.copiedLabel = "current"
				}

				ui.Spacer(c)
				if widget.Button(c, "关闭").Height(30).FontSize(11.5).Clicked() {
					p.open = false
				}
			})
		})
	})
}
