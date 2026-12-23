package logview

import (
	"fmt"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/data"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/core/logs"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

type Page struct {
	// 页面筛选只能收窄已配置的采集阈值。Raw 用于在中文描述与
	// 保留的核心消息之间切换。
	Query       string
	Level       logs.Level
	Raw         bool
	CopiedUntil time.Time

	// 日志页的显示缓存：签名（条目数+最新一条）与过滤条件都不变时，
	// 每帧直接复用 lines，跳过全量复制与逐行 Describe。
	stampCount int
	stampLast  logs.Entry
	cacheQuery string
	cacheLevel logs.Level
	cacheRaw   bool
	cacheLang  string
	lines      []data.LogLine
	filtered   int
	total      int
}

// logPageMax 是页面渲染的最新日志行数上限。
//
// 采集器会保留更多日志，但页面通过滚动阅读，向列表传入超过
// 此数量的行会浪费帧时间，而且没人会看。
const logPageMax = 500

func (page *Page) Prepare(snap app.Snapshot, svc *app.Service) logs.Level {
	configured := logs.ParseLevel(snap.Settings.LogLevel)
	minLevel := max(configured, page.Level)
	page.ensureLogCache(snap, minLevel, svc)
	return configured
}

func (page *Page) Empty() bool { return len(page.lines) == 0 }

func (page *Page) Copy(c *ui.Context) {
	if len(page.lines) == 0 {
		return
	}
	levelNames := [4]string{"DEBUG", "INFO", "WARN", "ERROR"}
	var b strings.Builder
	for i, l := range page.lines {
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
	page.CopiedUntil = c.Now().Add(2 * time.Second)
}

// View 是日志视图：级别筛选、文本筛选和只读列表。
//
// 设置决定采集级别。页面只能收窄该阈值，包括设置更改前采集的旧条目。
func (page *Page) View(c *ui.Context, snap app.Snapshot, svc *app.Service, scroll *widget.Scroller) {
	t := c.Theme()
	configured := page.Prepare(snap, svc)

	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			page.levelPicker(c, configured)
			ui.Text(c, widget.Tr(c, "采集级别：")+widget.Tr(c, configured.Label())).FontSize(11.5).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Checkbox(c, &page.Raw, widget.Tr(c, "原始日志"))
			ui.Box(c).Width(220).Children(func() {
				widget.SearchInput(c, "搜索日志", &page.Query, "过滤日志")
			})
			ui.Text(c, widget.Tr(c, logCountLabel(page.filtered, page.total))).
				TextColor(t.TextMuted).FontSize(11.5).FontFeatures("tnum")
		})

		if snap.DiagnosticResult != "" {
			ui.Text(c, snap.DiagnosticResult).TextColor(t.TextMuted).FontSize(11.5).MaxLines(2)
		}

		if dropped := svc.DroppedLogs(); dropped > 0 {
			ui.Text(c, fmt.Sprintf(widget.Tr(c, "有 %d 行因写入繁忙未进入界面，文件里通常仍完整"), dropped)).
				TextColor(t.Warning).FontSize(11.5)
		}

		if len(page.lines) == 0 {
			hint := "还没有日志。连接后内核的日志会出现在这里。"
			if page.total > 0 {
				hint = "没有匹配的日志行。"
			}
			widget.EmptyState(c, "暂无日志", hint)
			return
		}

		levelLabels := [4]string{widget.Tr(c, "调试"), widget.Tr(c, "信息"), widget.Tr(c, "警告"), widget.Tr(c, "错误")}
		levelInks := [4]ui.Color{t.TextMuted, widget.AccentForeground(t), t.Warning, t.Danger}
		listBox := ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).
			Radius(widget.CardRadius).Background(t.Surface).Border(1, t.Border)
		listState := ui.Local(listBox, "vray.logs.list", func() ui.ListState {
			return ui.ListState{FollowEnd: true, FollowAnimation: &ui.Smooth}
		})
		listBox.Children(func() {
			scroll.List(c, listState, len(page.lines), func(i int) {
				l := page.lines[i]
				row := ui.ButtonBase(c).Label("复制日志行").Tooltip(widget.Tr(c, "点击复制此行日志")).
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
					page.CopiedUntil = c.Now().Add(2 * time.Second)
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
func (page *Page) ensureLogCache(snap app.Snapshot, minLevel logs.Level, svc *app.Service) {
	count, last := svc.LogStamp()
	query := strings.ToLower(strings.TrimSpace(page.Query))
	if count == page.stampCount && last == page.stampLast &&
		query == page.cacheQuery && minLevel == page.cacheLevel &&
		page.Raw == page.cacheRaw && snap.Settings.Language == page.cacheLang {
		return
	}

	lines := svc.Logs()
	filtered := filterLogs(lines, page.Query, minLevel)
	display := filtered
	if !page.Raw && snap.Settings.Language != "en" {
		display = append([]logs.Entry(nil), filtered...)
		for i := range display {
			display[i].Text = logs.Describe(display[i].Text)
		}
	}
	page.lines = toLogLines(display)
	page.filtered, page.total = len(filtered), len(lines)
	page.stampCount, page.stampLast = count, last
	page.cacheQuery, page.cacheLevel, page.cacheRaw, page.cacheLang = query, minLevel, page.Raw, snap.Settings.Language
}

// levelPicker 切换当前显示的最低日志级别。
func (page *Page) levelPicker(c *ui.Context, configured logs.Level) {
	levels := []logs.Level{logs.LevelDebug, logs.LevelInfo, logs.LevelWarning, logs.LevelError}
	for _, l := range levels {
		label := l.Label()
		selected := max(page.Level, configured) == l
		opts := []widget.ButtonOption{}
		if selected {
			opts = append(opts, widget.Tinted())
		}
		if l < configured {
			opts = append(opts, widget.Disabled())
		}
		if widget.Button(c, label, opts...).Height(32).FontSize(11.5).Clicked() {
			page.Level = l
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
