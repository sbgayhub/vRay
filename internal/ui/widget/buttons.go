package widget

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/egoist/mygo/ui"
)

// Button 使用统一的圆角几何、按压动效和交互，并支持附加前置/后置 Lucide 图标。
// 默认高度 32 DIP（与 SearchInput 等高），不覆盖父容器 AlignSelf，确保在任何 Row 中天然垂直居中对齐。
func Button(c *ui.Context, label string, opts ...ButtonOption) ui.Element {
	label = Tr(c, label)
	t := c.Theme()

	tone, ink, border := t.Surface, t.Text, t.Border
	off, tint, danger, warn, filled := false, false, false, false, false
	var leadingIcon, trailingIcon *ui.SVG
	iconSize := float32(13.5)
	for _, o := range opts {
		switch o.kind {
		case optPrimary:
			filled = true
		case optTinted:
			tint = true
		case optDanger:
			danger = true
		case optWarning:
			warn = true
		case optDisabled:
			off = true
		case optLeadingIcon:
			leadingIcon = o.svg
			if o.size > 0 {
				iconSize = o.size
			}
		case optTrailingIcon:
			trailingIcon = o.svg
			if o.size > 0 {
				iconSize = o.size
			}
		}
	}
	switch {
	case filled:
		tone, ink, border = t.Accent, t.AccentText, ui.Color{}
	case tint:
		border = t.Accent
		ink = AccentForeground(t)
	case warn:
		border = t.Warning
		ink = t.Warning
	case danger:
		border = t.Danger
		ink = t.Danger
	}
	if off {
		tone, ink, border = t.Surface, t.TextMuted, t.Border
	}
	variant := 0
	switch {
	case off:
		variant = 1
	case filled:
		variant = 2
	case tint:
		variant = 3
	case warn:
		variant = 4
	case danger:
		variant = 5
	}
	surfaceAnimKey := fmt.Sprintf("btn.bg.%d.%t", variant, t.Dark)

	btn := kit.Press(ui.ButtonBase(c).Label(label).
		Height(32).Shrink(0).Center().Gap(6).Padding(0, 12).Radius(t.Radius))
	bg := tone
	switch {
	case off:
		bg = tone
	case filled:
		bg = t.Accent
		if btn.Pressed() {
			bg = t.AccentPressed
		} else if btn.Hovered() {
			bg = t.AccentHover
		}
	case tint:
		alpha := float32(0.14)
		if btn.Pressed() {
			alpha = 0.24
		} else if btn.Hovered() {
			alpha = 0.19
		}
		bg = t.Accent.Alpha(alpha)
	case warn:
		alpha := float32(0.14)
		if btn.Pressed() {
			alpha = 0.24
		} else if btn.Hovered() {
			alpha = 0.19
		}
		bg = t.Warning.Alpha(alpha)
	case danger:
		alpha := float32(0.11)
		if btn.Pressed() {
			alpha = 0.22
		} else if btn.Hovered() {
			alpha = 0.17
		}
		bg = t.Danger.Alpha(alpha)
	default:
		bg = t.Surface
		if btn.Pressed() {
			bg = t.SurfacePressed
		} else if btn.Hovered() {
			bg = t.SurfaceHover
		}
	}
	btn.Background(btn.AnimateColor(surfaceAnimKey, bg, ui.Snappy)).TextColor(ink)
	if border.A > 0 {
		btn.Border(1, border)
	}
	btn.Disabled(off)
	btn.Children(func() {
		if leadingIcon != nil {
			ui.Icon(c, leadingIcon).Size(iconSize, iconSize).TextColor(ink).Shrink(0)
		}
		if label != "" {
			txt := ui.Text(c, label).SingleLine().TextColor(ink)
			if filled || tint || warn {
				txt.Bold()
			}
		}
		if trailingIcon != nil {
			ui.Icon(c, trailingIcon).Size(iconSize, iconSize).TextColor(ink).Shrink(0)
		}
	})
	return btn
}

type buttonOptionKind int

// ButtonOption 描述 Button 的外观。
type ButtonOption struct {
	kind buttonOptionKind
	svg  *ui.SVG
	size float32
}

const (
	// optPrimary 是填充强调色的按钮，用于页面的主要操作。
	optPrimary buttonOptionKind = iota + 1
	// optTinted 用强调色描边按钮，用于表示已选项。
	optTinted
	// optDanger 用危险色绘制按钮，用于破坏性操作。
	optDanger
	// optDisabled 将按钮置灰并停止响应。
	optDisabled
	// optWarning 用琥珀预警色描边填充按钮。
	optWarning
	// optLeadingIcon 在按钮文本前绘制 Lucide 图标。
	optLeadingIcon
	// optTrailingIcon 在按钮文本后绘制 Lucide 图标。
	optTrailingIcon
)

// Primary 使按钮填充强调色，用于页面的主要操作。
func Primary() ButtonOption { return ButtonOption{kind: optPrimary} }

// Tinted 用强调色绘制按钮但不填充，用于已选中的选项。
func Tinted() ButtonOption { return ButtonOption{kind: optTinted} }

// Danger 用危险色绘制按钮，用于破坏性操作。
func Danger() ButtonOption { return ButtonOption{kind: optDanger} }

// Disabled 将按钮置灰并停止响应。
func Disabled() ButtonOption { return ButtonOption{kind: optDisabled} }

func Warning() ButtonOption { return ButtonOption{kind: optWarning} }

// WithIcon 在按钮文字左侧附加一个 Lucide 矢量图标。
func WithIcon(svg *ui.SVG) ButtonOption {
	return ButtonOption{kind: optLeadingIcon, svg: svg, size: 13.5}
}

// WithTrailingIcon 在按钮文字右侧附加一个 Lucide 矢量图标。
func WithTrailingIcon(svg *ui.SVG) ButtonOption {
	return ButtonOption{kind: optTrailingIcon, svg: svg, size: 12.5}
}

// Badge 绘制统一的小尺寸状态徽章。
func Badge(c *ui.Context, text string, ink ui.Color) ui.Element {
	return ui.Box(c).Height(20).Padding(0, 7).Radius(5).Center().Shrink(0).
		Background(ink.Alpha(0.14)).Children(func() {
		ui.Text(c, Tr(c, text)).FontSize(10.5).Bold().SingleLine().TextColor(ink)
	})
}

// Toggle 绘制现代桌面滑动开关（36×20），保留完整的无障碍标签与点击判定。
func Toggle(c *ui.Context, label string, on bool, off bool) bool {
	t := c.Theme()
	track := t.SurfaceHover
	border := t.Border
	if on {
		track = t.Accent
		border = t.Accent
	}
	if off {
		track = track.Alpha(0.45)
		border = border.Alpha(0.45)
	}
	sw := ui.ButtonBase(c).Label(label).Role(ui.RoleSwitch).Checked(on).Disabled(off).
		Size(36, 20).Shrink(0).Radius(10).Background(track).Border(1, border)
	thumbX := float32(2)
	if on {
		thumbX = 18
	}
	sw.Draw(func(p *ui.Painter, box ui.Rect) {
		x := box.X + sw.AnimateTo("sw.x", thumbX, ui.Snappy)
		y := box.Y + (box.H-14)/2
		ink := ui.RGB(255, 255, 255)
		if !on && !t.Dark {
			ink = ui.RGB(255, 255, 255)
		}
		if off {
			ink = ink.Alpha(0.6)
		}
		p.Fill(ui.Rect{X: x, Y: y, W: 14, H: 14}, ink, 7)
	})
	return sw.Clicked()
}

type Action struct {
	Label, Glyph, Hint string
	Disabled, Active   bool
}

func IconButton(c *ui.Context, o Action) bool {
	t := c.Theme()
	ink := t.TextMuted
	if o.Active {
		ink = AccentForeground(t)
	} else if o.Disabled {
		ink = ink.Alpha(0.4)
	}
	b := ui.ButtonBase(c).Label(o.Label).Tooltip(Tr(c, o.Hint)).Size(22, 22).Center().
		Radius(7).Background(ui.Transparent).Disabled(o.Disabled).Children(func() {
		ui.Icon(c, Icon(o.Glyph)).Size(13, 13).TextColor(ink)
	})
	if b.Hovered() && !o.Disabled {
		b.Background(t.SurfaceHover)
	}
	return b.Clicked()
}
