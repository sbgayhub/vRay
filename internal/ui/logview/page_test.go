package logview

import (
	"testing"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/data"

	"github.com/sbgayhub/vray/internal/core/logs"
)

// filterLogs 只保留最新的行，因此长时间会话不会拖慢帧渲染。
func TestFilterLogsBounded(t *testing.T) {
	lines := make([]logs.Entry, logPageMax+50)
	for i := range lines {
		lines[i] = logs.Entry{Level: logs.LevelInfo, Text: "line"}
	}
	got := filterLogs(lines, "", logs.LevelDebug)
	if len(got) != logPageMax {
		t.Fatalf("filtered to %d lines, want %d", len(got), logPageMax)
	}
}

// filterLogs 不得返回调用方的切片：环形缓冲区的副本是只读的。
func TestFilterLogsCopies(t *testing.T) {
	lines := []logs.Entry{{Level: logs.LevelInfo, Text: "one"}}
	got := filterLogs(lines, "", logs.LevelDebug)
	got[0].Text = "changed"
	if lines[0].Text != "one" {
		t.Fatal("filterLogs returned the caller's slice")
	}
}

// 计数标签区分“全部”和“已过滤”。
func TestLogCountLabel(t *testing.T) {
	if got := logCountLabel(4, 4); got != "4 行" {
		t.Fatalf("logCountLabel(4,4) = %q", got)
	}
	if got := logCountLabel(2, 7); got != "显示 2 / 7 行" {
		t.Fatalf("logCountLabel(2,7) = %q", got)
	}
}

// toLogLines 保留时间、文本和级别，并将控件会因此崩溃的级别限制到有效范围。
func TestToLogLines(t *testing.T) {
	at := time.Date(2026, 10, 27, 13, 45, 6, 0, time.UTC)
	in := []logs.Entry{
		{At: at, Level: logs.LevelDebug, Text: "d"},
		{At: at, Level: logs.LevelError, Text: "e"},
		{At: at, Level: logs.Level(99), Text: "out-of-range"},
	}
	got := toLogLines(in)
	if len(got) != 3 {
		t.Fatalf("got %d lines", len(got))
	}
	if got[0].Time != "13:45:06" {
		t.Fatalf("time = %q", got[0].Time)
	}
	if got[2].Level != data.LevelError {
		t.Fatalf("an out-of-range level was not clamped: %v", got[2].Level)
	}
}
