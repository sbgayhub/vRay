package widget

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestThemeFollowsSystemAndOverrides(t *testing.T) {
	for _, systemDark := range []bool{false, true} {
		for _, preference := range []string{"system", "light", "dark"} {
			t.Run(fmt.Sprintf("systemDark=%t/%s", systemDark, preference), func(t *testing.T) {
				base := ui.LightTheme()
				base.Dark = systemDark
				got := ViewTheme(base, preference)
				wantDark := preference == "dark" || (preference == "system" && systemDark)
				if got.Dark != wantDark {
					t.Fatalf("dark = %t, want %t", got.Dark, wantDark)
				}
				if base.Dark != systemDark {
					t.Fatal("theme changed the source theme")
				}
			})
		}
	}
}

func TestThemeTextContrast(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		theme := ViewTheme(ui.LightTheme(), appearance)
		pairs := []struct {
			name            string
			ink, background ui.Color
		}{
			{name: "body", ink: theme.Text, background: theme.Background},
			{name: "secondary", ink: theme.TextMuted, background: theme.Background},
			{name: "card secondary", ink: theme.TextMuted, background: theme.Surface},
			{name: "primary", ink: theme.AccentText, background: theme.Accent},
			{name: "error", ink: theme.Danger, background: theme.Surface},
			{name: "success", ink: theme.Success, background: theme.Surface},
			{name: "warning", ink: theme.Warning, background: theme.Surface},
			{name: "pressed text", ink: theme.Text, background: theme.SurfacePressed},
			{name: "pressed secondary", ink: theme.TextMuted, background: theme.SurfacePressed},
			{name: "hovered primary", ink: theme.AccentText, background: theme.AccentHover},
			{name: "pressed primary", ink: theme.AccentText, background: theme.AccentPressed},
			{name: "tooltip", ink: theme.InverseText, background: theme.Inverse},
		}
		for _, pair := range pairs {
			t.Run(appearance+"/"+pair.name, func(t *testing.T) {
				a, b := luminance(pair.ink), luminance(pair.background)
				if a < b {
					a, b = b, a
				}
				if ratio := (a + 0.05) / (b + 0.05); ratio < 4.5 {
					t.Fatalf("contrast %.2f:1, want at least 4.5:1", ratio)
				}
			})
		}
	}
}

func luminance(c ui.Color) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func TestAccentStatesRemainReadable(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		for _, color := range []string{"#2563eb", "#7166c5", "#187348", "#b92b64", "#facc15", "#3b82f6"} {
			t.Run(appearance+"/"+color, func(t *testing.T) {
				theme := ViewTheme(ui.LightTheme(), appearance)
				ApplyAccent(&theme, ui.Hex(color), ui.RGB(255, 255, 255))
				for _, fill := range []ui.Color{theme.Accent, theme.AccentHover, theme.AccentPressed} {
					a, b := luminance(theme.AccentText), luminance(fill)
					if (max(a, b)+0.05)/(min(a, b)+0.05) < 4.5 {
						t.Fatalf("unreadable accent state: text=%v fill=%v", theme.AccentText, fill)
					}
				}
				ink := AccentForeground(&theme)
				selected := theme.Accent.Alpha(0.12).Over(theme.Surface)
				a, b := luminance(ink), luminance(selected)
				if (max(a, b)+0.05)/(min(a, b)+0.05) < 4.5 {
					t.Fatal("tinted choice text is unreadable")
				}
			})
		}
	}
}
