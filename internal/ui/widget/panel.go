package widget

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/egoist/mygo/ui"
)

func Panel(c *ui.Context, content func()) ui.Element {
	return layout.Card(c, content).FillWidth().Padding(20).Gap(12).Radius(CardRadius).Background(c.Theme().Surface)
}

func TransferLabel(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(max(0, n))
	i := 0
	for value >= 1024 && i < len(units)-1 {
		value /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f %s", value, units[i])
	}
	return fmt.Sprintf("%.2f %s", value, units[i])
}

func InfoPair(c *ui.Context, name, value string) {
	t := c.Theme()
	if value == "" {
		value = "—"
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, Tr(c, name)).FontSize(12).TextColor(t.TextMuted).Shrink(0)
		ui.Spacer(c)
		ui.Text(c, value).FontSize(12).MaxLines(3)
	})
}

// EmptyState 是页面在无列表时显示的卡片。
func EmptyState(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).
		FillWidth().
		Padding(t.Space(8)).
		Radius(t.Radius).
		Background(t.Surface).
		AlignItems(ui.Center).
		Gap(t.Space(2)).
		Children(func() {
			ui.Text(c, Tr(c, title)).Bold()
			ui.Text(c, Tr(c, hint)).TextColor(t.TextMuted).FontSize(t.Rem(0.85))
		})
}
