package widget

import (
	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo/ui"
)

// SearchInput 是节点、连接和日志共用的搜索界面。
func SearchInput(c *ui.Context, label string, value *string, placeholder string) ui.Element {
	t := c.Theme()
	return ui.Row(c).
		Label(label).
		FillWidth().
		Height(32).
		AlignItems(ui.Center).
		Gap(t.Space(2)).
		Padding(0, t.Space(3)).
		Radius(t.Radius).
		Background(t.Surface).
		Border(1, t.Border).
		Children(func() {
			ui.Icon(c, lucide.Search()).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
			// FillHeight 使点击框内任意位置都能聚焦输入框，
			// 而不只限于 20px 高的文本行。
			ui.TextInputBase(c, value).
				Label(label).
				Grow(1).
				FillHeight().
				Placeholder(Tr(c, placeholder)).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEscape || k.Text() == "" {
						return false
					}
					k.SetText("")
					return true
				})
			if *value != "" {
				if IconButton(c, Action{
					Label: "清空" + label, Glyph: "x", Hint: "清空搜索",
				}) {
					*value = ""
				}
			}
		})
}
