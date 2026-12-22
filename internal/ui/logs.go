package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/data"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/core/logs"
)

// logPageMax 是页面渲染的最新日志行数上限。
//
// 采集器会保留更多日志，但页面通过滚动阅读，向列表传入超过
// 此数量的行会浪费帧时间，而且没人会看。
const logPageMax = 500

func (r *Root) prepareLogs(snap app.Snapshot) logs.Level {
	configured := logs.ParseLevel(snap.Settings.LogLevel)
	minLevel := max(configured, r.logLevel)
	r.ensureLogCache(snap, minLevel)
	return configured
}

func (r *Root) copyVisibleLogs(c *ui.Context) {
	if len(r.logLines) == 0 {
		return
	}
	levelNames := [4]string{"DEBUG", "INFO", "WARN", "ERROR"}
	var b strings.Builder
	for i, l := range r.logLines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Time)
		b.WriteString(" [")
		b.WriteString(levelNames[min(3, int(l.Level))])
		b.WriteString("] ")
		b.WriteString(l.Text)
	}
	c.WriteClipboard(b.String())
	r.logCopiedUntil = c.Now().Add(2 * time.Second)
}

// logsPage 是日志视图：级别筛选、文本筛选和只读列表。
//
// 设置决定采集级别。页面只能收窄该阈值，包括设置更改前采集的旧条目。
func (r *Root) logsPage(c *ui.Context, snap app.Snapshot) {
	t := c.Theme()
	configured := r.prepareLogs(snap)

	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			r.levelPicker(c, configured)
			ui.Text(c, tr(c, "采集级别：")+tr(c, configured.Label())).FontSize(11.5).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Checkbox(c, &r.logRaw, tr(c, "原始日志"))
			ui.Box(c).Width(220).Children(func() {
				searchInput(c, "搜索日志", &r.logQuery, "过滤日志")
			})
			ui.Text(c, tr(c, logCountLabel(r.logFiltered, r.logTotal))).
				TextColor(t.TextMuted).FontSize(11.5).FontFeatures("tnum")
		})

		if snap.DiagnosticResult != "" {
			ui.Text(c, snap.DiagnosticResult).TextColor(t.TextMuted).FontSize(11.5).MaxLines(2)
		}

		if dropped := r.svc.DroppedLogs(); dropped > 0 {
			ui.Text(c, fmt.Sprintf(tr(c, "有 %d 行因写入繁忙未进入界面，文件里通常仍完整"), dropped)).
				TextColor(t.Warning).FontSize(11.5)
		}

		if len(r.logLines) == 0 {
			hint := "还没有日志。连接后内核的日志会出现在这里。"
			if r.logTotal > 0 {
				hint = "没有匹配的日志行。"
			}
			r.emptyState(c, "暂无日志", hint)
			return
		}

		levelLabels := [4]string{tr(c, "调试"), tr(c, "信息"), tr(c, "警告"), tr(c, "错误")}
		levelInks := [4]ui.Color{t.TextMuted, accentForeground(t), t.Warning, t.Danger}
		listBox := ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).
			Radius(cardRadius).Background(t.Surface).Border(1, t.Border)
		listState := ui.Local(listBox, "vray.logs.list", func() ui.ListState {
			return ui.ListState{FollowEnd: true, FollowAnimation: &ui.Smooth}
		})
		listBox.Children(func() {
			r.vList(c, listState, len(r.logLines), func(i int) {
				l := r.logLines[i]
				row := ui.ButtonBase(c).Label("复制日志行").Tooltip(tr(c, "点击复制此行日志")).
					FillWidth().Justify(ui.Start).Padding(6, 16).Radius(6).Background(ui.Transparent)
				if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Row(c).FillWidth().Gap(10).FontFeatures("tnum").
						AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, l.Time).FontSize(11.5).TextColor(t.TextMuted).Width(64).Shrink(0).SingleLine()
						ui.Text(c, levelLabels[l.Level]).Bold().FontSize(11.5).TextColor(levelInks[l.Level]).Width(46).Shrink(0).SingleLine()
						ui.Text(c, l.Text).FontSize(12).Grow(1).Basis(0)
					})
				})
				if row.Clicked() {
					levelNames := [4]string{"DEBUG", "INFO", "WARN", "ERROR"}
					c.WriteClipboard(fmt.Sprintf("%s [%s] %s", l.Time, levelNames[min(3, int(l.Level))], l.Text))
					r.logCopiedUntil = c.Now().Add(2 * time.Second)
				}
			}).Label("logs").Grow(1).Basis(0).Padding(8, 0)
		})
	})
}

// ensureLogCache 在日志内容或过滤条件变化时重算显示行，其余帧直接复用。
//
// 完整流水线是：复制整个环形缓冲（≤2000 条）→ 级别/文本过滤 → 逐行
// Describe（多轮正则替换）→ 转换为列表行。日志页每帧渲染，不做记忆化
// 时这些工作在 60fps 下每秒重复数十次；而缓冲区签名没变时结果不会变。
func (r *Root) ensureLogCache(snap app.Snapshot, minLevel logs.Level) {
	count, last := r.svc.LogStamp()
	query := strings.ToLower(strings.TrimSpace(r.logQuery))
	if count == r.logStampCount && last == r.logStampLast &&
		query == r.logCacheQuery && minLevel == r.logCacheLevel &&
		r.logRaw == r.logCacheRaw && snap.Settings.Language == r.logCacheLang {
		return
	}

	lines := r.svc.Logs()
	filtered := filterLogs(lines, r.logQuery, minLevel)
	display := filtered
	if !r.logRaw && snap.Settings.Language != "en" {
		display = append([]logs.Entry(nil), filtered...)
		for i := range display {
			display[i].Text = logs.Describe(display[i].Text)
		}
	}
	r.logLines = toLogLines(display)
	r.logFiltered, r.logTotal = len(filtered), len(lines)
	r.logStampCount, r.logStampLast = count, last
	r.logCacheQuery, r.logCacheLevel, r.logCacheRaw, r.logCacheLang = query, minLevel, r.logRaw, snap.Settings.Language
}

// levelPicker 切换当前显示的最低日志级别。
func (r *Root) levelPicker(c *ui.Context, configured logs.Level) {
	levels := []logs.Level{logs.LevelDebug, logs.LevelInfo, logs.LevelWarning, logs.LevelError}
	for _, l := range levels {
		label := l.Label()
		selected := max(r.logLevel, configured) == l
		opts := []buttonOption{}
		if selected {
			opts = append(opts, tinted())
		}
		if l < configured {
			opts = append(opts, disabled())
		}
		if textButton(c, label, opts...).Height(32).FontSize(11.5).Clicked() {
			r.logLevel = l
		}
	}
}

// filterLogs 保留不低于 minLevel 且匹配查询的日志行。
//
// 查询为空时保留全部日志，这是常见情况：通常只用级别选择器就足够了。
func filterLogs(lines []logs.Entry, query string, minLevel logs.Level) []logs.Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]logs.Entry, 0, len(lines))
	for _, e := range lines {
		if e.Level < minLevel {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Text), q) && !strings.Contains(strings.ToLower(logs.Describe(e.Text)), q) {
			continue
		}
		out = append(out, e)
	}
	// 只绘制最新日志行，其余仍保留在缓冲区中。
	if len(out) > logPageMax {
		out = out[len(out)-logPageMax:]
	}
	return out
}

// toLogLines 将日志条目转换为列表控件所需的形式。
//
// 两套 Level 类型一一对应（debug、info、warning、error），但控件遇到越界值会
// panic，因此这里对值进行钳制，而不是直接信任。
func toLogLines(entries []logs.Entry) []data.LogLine {
	out := make([]data.LogLine, len(entries))
	for i, e := range entries {
		level := int(e.Level)
		if level < 0 {
			level = 0
		}
		if level > int(data.LevelError) {
			level = int(data.LevelError)
		}
		out[i] = data.LogLine{
			Level: data.Level(level),
			Time:  e.At.Format("15:04:05"),
			Text:  e.Text,
		}
	}
	return out
}

// logCountLabel 说明显示了多少行以及共持有多少行。
func logCountLabel(shown, total int) string {
	if shown == total {
		return fmt.Sprintf("%d 行", total)
	}
	return fmt.Sprintf("显示 %d / %d 行", shown, total)
}
