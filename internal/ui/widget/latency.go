package widget

import (
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app/probe"
)

// LatencyColor 返回延迟状态对应的语义颜色。
func LatencyColor(t *ui.Theme, latency probe.Latency) ui.Color {
	if latency.State == probe.OK {
		if latency.MS >= 600 {
			return t.Danger
		}
		if latency.MS >= 220 {
			return t.Warning
		}
		return t.Success
	}
	if latency.State == probe.Failed {
		return t.Danger
	}
	return t.TextMuted
}
