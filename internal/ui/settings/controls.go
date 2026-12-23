package settings

import (
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/ui/widget"
)

func Card(c *ui.Context, glyph, title string, badge func(), body func()) {
	t := c.Theme()
	layout.Card(c, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, widget.Icon(glyph)).Size(15, 15).TextColor(widget.AccentForeground(t))
			ui.Text(c, widget.Tr(c, title)).Bold().FontSize(13.5)
			ui.Spacer(c)
			if badge != nil {
				badge()
			}
		})
		body()
	}).FillWidth().Padding(17, 20).Gap(13).Radius(widget.CardRadius).Background(t.Surface).Border(1, t.Border)
}

func ToggleRow(c *ui.Context, title, help string, value *bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
		infoBtn := ui.ButtonBase(c).Label(title).Grow(1).Basis(0).Justify(ui.Start).Background(ui.Transparent)
		infoBtn.Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Text(c, widget.Tr(c, title)).Bold().FontSize(13)
				ui.Text(c, widget.Tr(c, help)).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
			})
		})
		if infoBtn.Clicked() {
			*value = !*value
		}
		if widget.Toggle(c, title+" 开关", *value, false) {
			*value = !*value
		}
	})
}

// choiceButton 是小范围单选行中的一个按钮。
//
// 使用按钮行而非下拉框：必须让所选值直接显示为已选中，而收起状态的下拉框
// 无法做到这一点。对勾重复了边框提示，因此状态不只依赖颜色。
func choiceButton(c *ui.Context, current *string, value, label string) {
	chosen := *current == value

	// 对勾表示“已选中”，因此作为按钮内容的一部分绘制，而不是事后添加：
	// 控件必须自行显示状态，而且仅靠颜色无法让所有人分辨。
	text := label
	if chosen {
		text = "✓ " + label
	}
	opts := []widget.ButtonOption{}
	if chosen {
		opts = append(opts, widget.Tinted())
	}
	if widget.Button(c, text, opts...).Height(30).FontSize(11.5).Clicked() {
		*current = value
	}
}
