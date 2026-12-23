package settings

import (
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// ConfigPreview 保存实时 Xray config.json 预览弹窗的本地状态。
// 内容仅在打开弹窗、切换分段或切换脱敏模式时按需刷新，绝不在每帧重新构建配置。
type ConfigPreview struct {
	Open        bool
	Section     string // all | dns | inbounds | outbounds | routing | observatory
	Redact      bool
	Content     string
	ErrText     string
	CopiedUntil time.Time
	copiedLabel string
}

// OpenPreview 打开预览弹窗并加载默认脱敏的完整配置。
func (p *ConfigPreview) OpenPreview(svc *app.Service) {
	*p = ConfigPreview{
		Open:    true,
		Section: "all",
		Redact:  true,
	}
	p.Refresh(svc)
}

// Refresh 重新读取当前分段与脱敏模式下的配置文本。
func (p *ConfigPreview) Refresh(svc *app.Service) {
	if p.Section == "" {
		p.Section = "all"
	}
	text, err := svc.PreviewXrayConfig(p.Section, p.Redact)
	if err != nil {
		p.Content = ""
		p.ErrText = err.Error()
		return
	}
	p.Content = text
	p.ErrText = ""
}

// Dialog 绘制配置预览弹窗；modal 为宿主提供的原生/内置弹窗包装。
func (p *ConfigPreview) Dialog(c *ui.Context, svc *app.Service, scroll *widget.Scroller, renderingPopup bool, popupHeight float32, modal func(*ui.Context, string, *bool, func())) {
	if !p.Open {
		return
	}
	t := c.Theme()

	modal(c, "Xray 配置预览", &p.Open, func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			// 顶部状态与脱敏提示条
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if p.Redact {
					widget.Badge(c, "凭据已脱敏（可安全截图或分享）", t.Success)
				} else {
					widget.Badge(c, "当前为明文模式（仅限本机排查，请勿外传）", t.Warning)
				}
				ui.Spacer(c)
				if widget.Button(c, "刷新", widget.WithIcon(lucide.RefreshCw())).Height(26).FontSize(11).Clicked() {
					p.Refresh(svc)
				}
				toggleLabel := "显示明文"
				toggleIcon := lucide.LockOpen()
				if !p.Redact {
					toggleLabel = "恢复脱敏"
					toggleIcon = lucide.Lock()
				}
				if widget.Button(c, toggleLabel, widget.WithIcon(toggleIcon)).Label("切换配置脱敏").Height(26).FontSize(11).Clicked() {
					p.Redact = !p.Redact
					p.Refresh(svc)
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
					if p.Section == sec.id {
						opts = append(opts, widget.Tinted())
					}
					if widget.Button(c, sec.label, opts...).Label("预览分段 " + sec.label).Height(26).FontSize(11).Clicked() {
						if p.Section != sec.id {
							p.Section = sec.id
							p.Refresh(svc)
						}
					}
				}
			})

			// JSON 预览滚动区
			_, height := c.Size()
			codeH := min(float32(380), max(float32(180), height-240))
			if renderingPopup {
				codeH = max(float32(200), popupHeight-220)
			}
			ui.Box(c).FillWidth().Radius(10).Background(t.Background.Alpha(0.75)).Border(1, t.Border).Children(func() {
				scroll.Keyed(c, "config-preview-code").FillWidth().Height(codeH).Padding(10, 12).Children(func() {
					if p.ErrText != "" {
						ui.Text(c, p.ErrText).FontSize(12).TextColor(t.Warning)
					} else {
						ui.Text(c, p.Content).FontSize(11).FontFeatures("tnum")
					}
				})
			})

			// 底部复制与关闭操作栏
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				copied := c.Now().Before(p.CopiedUntil)
				redactCopyLabel := "复制脱敏配置"
				if copied && p.copiedLabel == "redacted" {
					redactCopyLabel = "已复制脱敏配置"
				}
				optsRedact := []widget.ButtonOption{widget.Primary(), widget.WithIcon(lucide.Copy())}
				if p.ErrText != "" {
					optsRedact = append(optsRedact, widget.Disabled())
				}
				if widget.Button(c, redactCopyLabel, optsRedact...).Height(30).FontSize(11.5).Clicked() {
					if safeText, err := svc.PreviewXrayConfig(p.Section, true); err == nil {
						c.WriteClipboard(safeText)
						p.CopiedUntil = c.Now().Add(2 * time.Second)
						p.copiedLabel = "redacted"
					}
				}

				curCopyLabel := "复制当前显示"
				if copied && p.copiedLabel == "current" {
					curCopyLabel = "已复制"
				}
				optsCur := []widget.ButtonOption{widget.WithIcon(lucide.Copy())}
				if p.Content == "" || p.ErrText != "" {
					optsCur = append(optsCur, widget.Disabled())
				}
				if widget.Button(c, curCopyLabel, optsCur...).Height(30).FontSize(11.5).Clicked() {
					c.WriteClipboard(p.Content)
					p.CopiedUntil = c.Now().Add(2 * time.Second)
					p.copiedLabel = "current"
				}

				ui.Spacer(c)
				if widget.Button(c, "关闭").Height(30).FontSize(11.5).Clicked() {
					p.Open = false
				}
			})
		})
	})
}
