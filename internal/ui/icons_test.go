package ui

import (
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
			brandIcon(ctx, 40)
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
		if lucideSVG(name) == nil {
			t.Fatalf("icon %q is nil", name)
		}
	}
}
