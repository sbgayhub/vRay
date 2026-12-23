package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app/prefs"
)

// checkLabel 为每种状态命名，因此新状态不会只渲染成一个裸标记。
func TestCheckLabelWords(t *testing.T) {
	for _, tc := range []struct {
		state prefs.CheckState
		want  string
	}{
		{prefs.CheckOK, "正常"},
		{prefs.CheckWarn, "注意"},
		{prefs.CheckFail, "失败"},
	} {
		if got, _ := checkLabel(tc.state, ui.LightTheme()); got != tc.want {
			t.Fatalf("%q = %q, want %q", tc.state, got, tc.want)
		}
	}
}

// 日志级别名称覆盖页面提供的所有选项。
func TestLogLevelNames(t *testing.T) {
	for _, level := range []string{"debug", "info", "warning", "error", "none"} {
		got := logLevelName(level)
		if got == "" || got == level {
			t.Fatalf("%q has no Chinese name: %q", level, got)
		}
	}
}
