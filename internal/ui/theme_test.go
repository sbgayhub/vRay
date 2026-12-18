package ui

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
)

func TestThemeFollowsSystemAndOverrides(t *testing.T) {
	for _, systemDark := range []bool{false, true} {
		for _, preference := range []string{"system", "light", "dark"} {
			t.Run(fmt.Sprintf("systemDark=%t/%s", systemDark, preference), func(t *testing.T) {
				base := ui.LightTheme()
				base.Dark = systemDark
				got := viewTheme(base, preference)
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
		theme := viewTheme(ui.LightTheme(), appearance)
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

// 在两种外观下渲染真实原生视图，包括最小窗口。
// 设置 VRAY_UI_PREVIEW 后，可选择保留 PNG 以供测试运行之外的视觉检查。
func TestAppearanceRendersEveryPage(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		for _, size := range [][2]int{{760, 520}, {1120, 760}} {
			for page := range pageRoutes {
				name := fmt.Sprintf("%s-%dx%d-%s", appearance, size[0], size[1], pageRoutes[page].ID)
				t.Run(name, func(t *testing.T) {
					r, svc := newRoot(t)
					r.cur, r.route = Page(page), pageRoutes[page].ID
					svc.State().Update(func(sn *app.Snapshot) { sn.Settings.Theme = appearance })
					tr := ui.NewTester(r.View, size[0], size[1])
					tr.Frame()
					tr.Advance(time.Second)
					if Page(page) == PageSettings {
						bounds, ok := tr.Find("保存")
						if !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size[1]) {
							t.Fatalf("save is outside the window: %+v", bounds)
						}
					}
					if dir := os.Getenv("VRAY_UI_PREVIEW"); dir != "" {
						if err := os.MkdirAll(dir, 0o755); err != nil {
							t.Fatal(err)
						}
						f, err := os.Create(filepath.Join(dir, name+".png"))
						if err != nil {
							t.Fatal(err)
						}
						defer f.Close()
						if err := png.Encode(f, tr.Image()); err != nil {
							t.Fatal(err)
						}
					}
				})
			}
		}
	}
}

func TestTitlebarAppearancePersistsAndDismisses(t *testing.T) {
	r, svc := newRoot(t)
	tr := ui.NewTester(r.View, 1120, 760)
	tr.Frame()
	if err := tr.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tr.Advance(time.Second)
	if tr.HasText("完成") {
		t.Fatal("appearance popover must not carry a redundant 完成 button")
	}
	if err := tr.Click("深色"); err != nil {
		t.Fatal(err)
	}
	if r.lookSaving != nil {
		<-r.lookSaving
	}
	tr.Frame()
	if !hasColor(tr.Image(), viewTheme(ui.LightTheme(), "dark").Background) {
		t.Fatal("dark selection did not change the rendered palette")
	}
	if err := tr.Click("亚克力"); err != nil {
		t.Fatal(err)
	}
	if r.lookSaving != nil {
		<-r.lookSaving
	}
	tr.Frame()
	if got := svc.State().Snapshot().Settings.Material; got != "acrylic" {
		t.Fatalf("material = %q", got)
	}
	if err := tr.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if r.lookOpen {
		t.Fatal("appearance popover did not close")
	}
	if got := svc.State().Snapshot().Settings; got.Theme != "dark" || got.Material != "acrylic" {
		t.Fatalf("appearance was not saved: %+v", got)
	}
}

func TestPlatformMaterialsDeduplicatedAndOpacityScalesSurface(t *testing.T) {
	winOpts := windowMaterialsForOS("windows")
	macOpts := windowMaterialsForOS("darwin")
	if len(winOpts) != 4 || len(macOpts) != 4 {
		t.Fatalf("expected 4 distinct materials per OS, got win=%d mac=%d", len(winOpts), len(macOpts))
	}
	for _, opt := range winOpts {
		if opt.value == "liquidGlass" {
			t.Fatal("Windows material list kept duplicate liquidGlass alongside acrylic")
		}
	}
	for _, opt := range macOpts {
		if opt.value == "micaAlt" {
			t.Fatal("macOS material list kept duplicate micaAlt alongside mica")
		}
	}
	if got := normalizeMaterialForOS("windows", "liquidGlass"); got != "acrylic" {
		t.Fatalf("normalizeMaterialForOS(windows, liquidGlass) = %q, want acrylic", got)
	}
	if got := normalizeMaterialForOS("darwin", "micaAlt"); got != "mica" {
		t.Fatalf("normalizeMaterialForOS(darwin, micaAlt) = %q, want mica", got)
	}

	base := viewTheme(ui.LightTheme(), "dark")
	dense := materialTheme(base, 20)
	def := materialTheme(base, 72)
	clear := materialTheme(base, 85)
	if !(dense.Surface.A > def.Surface.A && def.Surface.A > clear.Surface.A) {
		t.Fatalf("materialTheme surface alpha did not scale monotonically with translucency: dense=%d def=%d clear=%d",
			dense.Surface.A, def.Surface.A, clear.Surface.A)
	}

	r, svc := newRoot(t)
	<-svc.SaveAppearanceWithOpacity("dark", "acrylic", "#2563eb", 84)
	if got := svc.State().Snapshot().Settings.MaterialOpacity; got != 84 {
		t.Fatalf("saved MaterialOpacity = %d, want 84", got)
	}
	tr := ui.NewTester(r.View, 760, 520)
	tr.Frame()
	if err := tr.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tr.Advance(200 * time.Millisecond)
	if !tr.HasText("84%") {
		t.Fatal("appearance popover did not render saved 84% translucency")
	}
	if err := tr.Click("重置通透度"); err != nil {
		t.Fatal(err)
	}
	if r.lookSaving != nil {
		<-r.lookSaving
	}
	tr.Frame()
	if !tr.HasText("72%") || svc.State().Snapshot().Settings.MaterialOpacity != 72 {
		t.Fatalf("reset translucency did not restore 72%%: got %d", svc.State().Snapshot().Settings.MaterialOpacity)
	}

	if dir := os.Getenv("VRAY_POPUP_PREVIEW"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		savePNG := func(name string, img *ui.Tester) {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img.Image()); err != nil {
				t.Fatal(err)
			}
		}
		// 1. 语言设置弹窗
		rLang, _ := newRoot(t)
		rLang.languageOpen = true
		hostLang := &nativePopup{kind: "语言设置", height: 164, maxHeight: 400}
		trLang := ui.NewTester(func(c *ui.Context) { rLang.nativePopupView(c, hostLang) }, 216, 164)
		fitPopupTester(trLang, hostLang, 216)
		savePNG("popup-language", trLang)

		// 2. 个性化外观（浅色 + 纯色）
		rLight, _ := newRoot(t)
		rLight.lookOpen, rLight.lookTheme, rLight.lookMaterial, rLight.lookAccent, rLight.lookOpacity = true, "light", "none", "#2563eb", 72
		rLight.lookOpacityF = 72
		hostLight := &nativePopup{kind: "外观设置", height: 416, maxHeight: 600}
		trLight := ui.NewTester(func(c *ui.Context) { rLight.nativePopupView(c, hostLight) }, 304, 416)
		fitPopupTester(trLight, hostLight, 304)
		savePNG("popup-appearance-light", trLight)

		// 3. 个性化外观（深色 + 亚克力 82%）
		rDark, _ := newRoot(t)
		rDark.lookOpen, rDark.lookTheme, rDark.lookMaterial, rDark.lookAccent, rDark.lookOpacity = true, "dark", "acrylic", "#7166c5", 82
		rDark.lookOpacityF = 82
		hostDark := &nativePopup{kind: "外观设置", material: "acrylic", height: 416, maxHeight: 600}
		trDark := ui.NewTester(func(c *ui.Context) { rDark.nativePopupView(c, hostDark) }, 304, 416)
		fitPopupTester(trDark, hostDark, 304)
		savePNG("popup-appearance-dark", trDark)
	}
}
