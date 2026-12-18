package ui

import (
	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/egoist/mygo/ui"
)

// textButton 使用 CrychicUI 共用的几何、动画和交互。
func textButton(c *ui.Context, label string, opts ...buttonOption) ui.Element {
	label = tr(c, label)
	t := c.Theme()

	tone, ink, border := t.Surface, t.Text, t.Border
	off, tint, danger, warn, filled := false, false, false, false, false
	for _, o := range opts {
		switch o {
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
		}
	}
	switch {
	case filled:
		tone, ink, border = t.Accent, t.AccentText, ui.Color{}
	case tint:
		border = t.Accent
		ink = accentForeground(t)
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

	var btn ui.Element
	switch {
	case filled:
		btn = button.Solid(c, label)
	case tint:
		btn = button.Soft(c, label)
	default:
		btn = button.Outline(c, label)
	}
	btn.Shrink(0)
	if !filled && !tint && !off {
		background := t.Surface
		if btn.Pressed() {
			background = t.SurfacePressed
		} else if btn.Hovered() {
			background = t.SurfaceHover
		}
		btn.Background(btn.AnimateColor("app.surface", background, ui.Snappy))
	}
	if danger || tint {
		btn.TextColor(ink)
	}
	if warn {
		btn.Background(t.Warning.Alpha(0.14)).TextColor(ink)
	}
	if off {
		btn.Background(tone).TextColor(ink)
	}
	if border.A > 0 && (danger || warn || tint || off) {
		btn.Border(1, border)
	}
	btn.Disabled(off)

	return btn
}

// buttonOption 描述 textButton 的外观。
type buttonOption int

const (
	// optPrimary 是填充强调色的按钮，用于页面的主要操作。
	optPrimary buttonOption = iota + 1
	// optTinted 用强调色描边按钮，用于表示已选项。
	optTinted
	// optDanger 用危险色绘制按钮，用于破坏性操作。
	optDanger
	// optDisabled 将按钮置灰并停止响应。
	optDisabled
)

// primary 使按钮填充强调色，用于页面的主要操作。
func primary() buttonOption { return optPrimary }

// tinted 用强调色绘制按钮但不填充，用于已选中的选项。
func tinted() buttonOption { return optTinted }

// dangerous 用危险色绘制按钮，用于破坏性操作。
func dangerous() buttonOption { return optDanger }

// disabled 将按钮置灰并停止响应。
func disabled() buttonOption { return optDisabled }

// optWarning 用琥珀预警色描边填充按钮，用于锁定出口或正在进行的测速停止提示。
const optWarning buttonOption = 10

func warningTone() buttonOption { return optWarning }

// pillBadge 绘制统一的小尺寸状态徽章。
func pillBadge(c *ui.Context, text string, ink ui.Color) ui.Element {
	return ui.Box(c).Height(20).Padding(0, 7).Radius(5).Center().Shrink(0).
		Background(ink.Alpha(0.14)).Children(func() {
		ui.Text(c, tr(c, text)).FontSize(10.5).Bold().SingleLine().TextColor(ink)
	})
}

// toggleSwitch 绘制现代桌面滑动开关（36×20），保留完整的无障碍标签与点击判定。
func toggleSwitch(c *ui.Context, label string, on bool, off bool) bool {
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
