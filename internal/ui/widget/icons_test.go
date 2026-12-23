package widget

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrandAppIconRenders(t *testing.T) {
	if brandAppIcon == nil {
		t.Fatal("brandAppIcon is nil")
	}
	if unsupported := brandAppIcon.Unsupported(); len(unsupported) > 0 {
		t.Fatalf("brandAppIcon uses unsupported SVG features: %v", unsupported)
	}
	tester := ui.NewTester(func(ctx *ui.Context) {
		ui.Row(ctx).Fill().Center().Children(func() {
			Brand(ctx, 40)
		})
	}, 64, 64)
	tester.Frame()
	if tester.Image() == nil || !hasInk(tester.Image()) {
		t.Fatal("brandIcon drew nothing")
	}
}

// 全应用使用的 Cyenoch/mygoicons/lucide 图标必须全部非空并可解析。
func TestUsedIconsExist(t *testing.T) {
	for _, name := range []string{
		"activity", "arrow-down", "arrow-down-up", "arrow-left", "arrow-up", "arrow-up-right",
		"ban", "bot", "check", "chevron-down", "chevron-right", "clipboard", "copy", "cpu",
		"download", "eraser", "external-link", "file-archive", "file-text", "film", "folder-open",
		"gauge", "git-branch", "github", "globe", "house", "info", "languages", "laptop", "layers",
		"lock", "lock-open", "memory-stick", "mouse-pointer-2", "network", "palette",
		"panel-left-close", "panel-left-open", "pause", "play", "plus", "power", "refresh-cw",
		"rotate-ccw", "save", "scale", "scroll-text", "search", "server", "settings", "share-2",
		"shield", "shield-ban", "sliders-horizontal", "square", "square-pen", "star", "trash-2",
		"wifi", "x", "zap",
	} {
		if Icon(name) == nil {
			t.Fatalf("icon %q is nil", name)
		}
	}
}

// 每个标题栏按钮图形都必须能够解析并渲染。
//
// 这里防范连续出现的两个缺陷：按钮最初用 ui.ButtonBase(c).Label("─") 构建，
// 其中 Label 只设置无障碍名称而不绘制内容，因此标题栏出现三个不可见的框；
// 之后改用 Unicode 框线字符，但它们的粗细和基线始终不匹配，看起来比系统按钮更差。
func TestCaptionGlyphsRender(t *testing.T) {
	for _, name := range []string{"minimise", "maximise", "restore", "close"} {
		if svg, ok := captionGlyphs[name]; !ok || svg == nil {
			t.Fatalf("glyph %q did not parse", name)
		}
		view := func(c *ui.Context) {
			ui.Row(c).Fill().Children(func() {
				ui.Icon(c, captionGlyphs[name]).Size(10, 10).TextColor(c.Theme().Text)
			})
		}
		tr := ui.NewTester(view, 24, 24)
		tr.Frame()
		img := tr.Image()
		if img == nil {
			t.Fatalf("glyph %q produced no frame", name)
		}
		if !hasInk(img) {
			t.Fatalf("glyph %q drew nothing", name)
		}
	}
}

// hasInk 报告是否存在与左上角不同的像素；左上角是仅绘制图形时该帧的背景色。
func hasInk(img image.Image) bool {
	b := img.Bounds()
	bg := img.At(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.At(x, y) != bg {
				return true
			}
		}
	}
	return false
}
