package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/app"
	"github.com/sbgayhub/vray/internal/ui/popup"
	"github.com/sbgayhub/vray/internal/ui/widget"
)

// 系统背景材质属于原生窗口，而不属于父窗口帧缓冲中的元素。
// 为弹窗提供独立表面，使 DWM/AppKit 能绘制这些材质。
// 此处所有状态和窗口访问都保持在 UI 线程上。
type nativePopup struct {
	window         *mygo.Window
	kind           string
	modal          bool
	closing        bool
	material       string
	version        uint64
	anchor         mygo.Rectangle
	maxHeight      int
	height         int
	measuredHeight int
	appearance     *popup.Appearance
}

func (r *Root) popupIsOpen(kind string) bool {
	switch kind {
	case "无法启用 TUN":
		return r.tunProblemOpen
	case "语言设置":
		return r.languageOpen
	case "外观设置":
		return r.lookOpen
	case "快捷切换":
		return r.quickSwitchOpen
	case "场景出口选择":
		return r.rules.ScenePickerOpen
	case "节点操作":
		return r.nodeMore
	case "编辑节点":
		return r.editF.open
	case "节点二维码":
		return r.nodeQR.open
	case "策略组编辑":
		return r.policies.HasActivePopup()
	case "新建规则", "编辑规则":
		return r.rules.Form.Open
	case "添加订阅":
		return r.sources.ImportOpen
	case "编辑订阅":
		return r.sources.Form.Open
	case "删除订阅":
		return r.sources.Deleting != ""
	case "软件更新":
		return r.updateOpen
	case "Xray 配置预览":
		return r.configPreview.Open
	case "免责声明与使用协议":
		return r.legalOpen || r.consentOpen
	}
	return false
}

func (r *Root) dismissPopup(kind string) {
	switch kind {
	case "无法启用 TUN":
		r.tunProblemOpen = false
	case "语言设置":
		r.languageOpen = false
	case "外观设置":
		r.flushLookSaveImmediate()
		r.lookOpen = false
	case "快捷切换":
		r.quickSwitchOpen = false
	case "场景出口选择":
		r.rules.ScenePickerOpen = false
	case "节点操作":
		r.nodeMore = false
	case "编辑节点":
		r.editF.open = false
	case "节点二维码":
		r.nodeQR.open = false
	case "策略组编辑":
		r.policies.ClosePopups()
	case "新建规则", "编辑规则":
		r.rules.Form.Open = false
	case "添加订阅":
		r.sources.ImportOpen = false
	case "编辑订阅":
		r.sources.Form.Open, r.sources.Form.Draft.URL = false, ""
		r.svc.CloseSourceEditor()
	case "删除订阅":
		r.sources.Deleting = ""
	case "软件更新":
		r.updateOpen = false
	case "Xray 配置预览":
		r.configPreview.Open = false
	case "免责声明与使用协议":
		r.legalOpen = false
		r.consentOpen = r.svc.State().Snapshot().ConsentRequired
	}
}

func (r *Root) closeNativePopup() {
	if host := r.popupHost; host != nil {
		host.window.Close()
	}
}

func (r *Root) syncNativePopup(version uint64) {
	host := r.popupHost
	if host == nil {
		return
	}
	if !r.popupIsOpen(host.kind) {
		host.window.Close()
		return
	}
	if host.material != r.material {
		host.material = r.material
		host.window.SetVibrancy(widget.MaterialFor(host.material))
		host.window.Invalidate()
	}
	host.appearance.SetEnabled(widget.MaterialFor(r.material) != mygo.VibrancyNone)
	if host.version != version {
		host.version = version
		host.window.Invalidate()
	}
}

func (r *Root) showNativePopup(c *ui.Context, kind string, anchor ui.Rect, modal bool) {
	if !r.popupIsOpen(kind) {
		return
	}
	rect := mygo.Rectangle{X: int(math.Round(float64(anchor.X))), Y: int(math.Round(float64(anchor.Y))), Width: int(math.Round(float64(anchor.W))), Height: int(math.Round(float64(anchor.H)))}
	if host := r.popupHost; host != nil {
		if host.kind != kind {
			host.window.Close()
		} else {
			if !modal && host.anchor != rect {
				host.window.SetAnchor(rect)
				host.anchor = rect
			}
			if modal && r.win.IsVisible() && !host.window.IsVisible() {
				host.window.Show()
			}
			return
		}
	}
	_, parentHeight := c.Size()
	width, height := 440, 440
	if modal {
		switch kind {
		case "无法启用 TUN":
			height = 280
		case "添加订阅":
			width, height = 500, 440
		case "策略组编辑":
			width, height = 700, 680
		case "删除订阅":
			height = 240
		case "节点二维码":
			width, height = 380, 440
		case "新建规则", "编辑规则":
			height = 560
		case "软件更新":
			width, height = 520, 560
		case "Xray 配置预览":
			width, height = 720, 620
		case "免责声明与使用协议":
			width, height = 620, 640
		}
	} else {
		width, height = 288, 420
		switch kind {
		case "语言设置":
			width, height = 216, 164
		case "外观设置":
			width, height = 304, 416
		case "场景出口选择":
			width, height = 336, 420
		case "节点操作":
			width, height = 192, 112
		case "快捷切换":
			width, height = 310, 360
		}
	}
	limit := max(160, int(parentHeight)-48)
	height = min(height, limit)
	host := &nativePopup{kind: kind, modal: modal, material: r.material, anchor: rect, maxHeight: limit, height: height}
	view := ui.View(func(popupContext *ui.Context) { r.nativePopupView(popupContext, host) })
	parentWasActive := r.win.IsFocused()
	if modal {
		bounds := r.win.ContentBounds()
		host.window = mygo.NewWindow(mygo.WindowOptions{
			Title: kind, Parent: r.win, Modal: true, Width: width, Height: height, UseContentSize: true,
			X: bounds.X + (bounds.Width-width)/2, Y: bounds.Y + (bounds.Height-height)/2,
			Hidden: true, Frameless: true, Transparent: true, CornerRadius: 18, SkipTaskbar: true,
			DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
			Vibrancy: mygo.VibrancyMica, Content: view,
		})
	} else {
		host.window = mygo.NewFlyout(mygo.FlyoutOptions{
			Parent: r.win, Anchor: rect, Placement: mygo.PlacementBottomEnd, Gap: 8,
			Width: width, Height: height,
			FitContent: true, MinWidth: width, MaxWidth: width, MaxHeight: limit,
			Hidden: true, Focusable: true, Shadow: true,
			CornerRadius: 14, Vibrancy: mygo.VibrancyMica, Content: view,
		})
	}
	r.popupHost = host
	host.appearance = popup.BindAppearance(r.win, host.window, parentWasActive)
	host.appearance.SetEnabled(widget.MaterialFor(host.material) != mygo.VibrancyNone)
	// 创建时预留背景材质支持，之后即使选择“无”也应用该设置。
	host.window.SetVibrancy(widget.MaterialFor(host.material))
	host.window.OnClosed(func() {
		if r.popupHost == host {
			r.popupHost = nil
			r.popupClosedKind = host.kind
			r.popupClosedAt = time.Now()
			r.dismissPopup(host.kind)
			r.win.Invalidate()
		}
	})
	if r.win.IsVisible() {
		host.window.Show()
	}
	host.window.Invalidate()
}

func (r *Root) nativePopupView(c *ui.Context, host *nativePopup) {
	r.scroll.Watch(c)
	host.fitContent()
	snap := r.svc.State().Snapshot()
	widget.SetLanguage(c, r.activeLanguage(snap))
	t, _, material, opacity := r.appearanceTheme(c, snap)
	if host.window != nil && host.material != material {
		host.material = material
		host.window.SetVibrancy(widget.MaterialFor(material))
	}
	host.appearance.SetEnabled(widget.MaterialFor(material) != mygo.VibrancyNone)
	showsMaterial := widget.MaterialFor(material) != mygo.VibrancyNone && c.Vibrancy()
	if showsMaterial {
		t = widget.MaterialTheme(t, opacity)
	}
	c.SetTheme(&t)
	// SetTheme 也会绘制根元素；若使用系统背景，随后清除其背景。
	if showsMaterial {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(t.Surface)
	}
	if r.lookSaving != nil {
		select {
		case <-r.lookSaving:
			r.lookSaving = nil
			if r.lookSaveDirty {
				r.flushDueLookSave(c)
			}
		default:
			c.Invalidate()
		}
	}
	r.flushDueLookSave(c)
	previous, previousHeight := r.renderingPopup, r.popupLayoutHeight
	r.renderingPopup = true
	r.popupLayoutHeight = float32(host.maxHeight)
	if r.popupLayoutHeight == 0 {
		_, r.popupLayoutHeight = c.Size()
	}
	defer func() { r.renderingPopup, r.popupLayoutHeight = previous, previousHeight }()
	padding := float32(16)
	if host.modal {
		padding = 20
	} else if host.kind == "语言设置" {
		padding = 12
	}
	ui.Column(c).FillWidth().Shrink(0).Padding(padding).Gap(8).Label("弹窗内容").Draw(func(_ *ui.Painter, bounds ui.Rect) {
		// 在此记录完成的布局，然后在下一次构建前调整尺寸。
		// 不要在绘制原生表面帧时调整其尺寸。
		measured := int(math.Ceil(float64(bounds.H)))
		if measured != host.measuredHeight {
			host.measuredHeight = measured
			c.Invalidate()
		}
	}).Children(func() {
		switch host.kind {
		case "无法启用 TUN":
			r.tunProblemDialog(c, snap)
		case "语言设置":
			r.languagePopover(c, snap)
		case "外观设置":
			r.appearancePopover(c, snap)
		case "快捷切换":
			r.quickSwitchPopover(c, snap)
		case "场景出口选择":
			r.rules.ScenePickerPopover(c, snap, r.svc, r.rulesHost())
		case "编辑节点":
			r.editDialog(c)
		case "节点二维码":
			r.nodeQRDialog(c)
		case "策略组编辑":
			r.policies.EditorDialog(c, snap, r.svc, r.policiesHost())
		case "新建规则", "编辑规则":
			r.rules.Dialog(c, snap, r.svc, r.rulesHost())
		case "添加订阅":
			r.sources.ImportDialog(c, snap, r.svc, &r.scroll, r.sourcesHost())
		case "软件更新":
			r.updateDialog(c, snap)
		case "Xray 配置预览":
			r.configPreview.Dialog(c, r.svc, &r.scroll, r.renderingPopup, r.popupLayoutHeight, r.modal)
		case "免责声明与使用协议":
			r.legalDialog(c)
			r.consentDialog(c, snap)
		case "编辑订阅", "删除订阅":
			r.sources.SourceDialog(c, snap, r.svc, &r.scroll, r.sourcesHost())
		case "节点操作":
			r.nativeNodeMenu(c, snap)
		}
	})
	if host.kind != "免责声明与使用协议" && c.Shortcut(0, ui.KeyEscape) {
		r.dismissPopup(host.kind)
	}
	if host.window != nil && !r.popupIsOpen(host.kind) && !host.closing {
		host.closing = true
		popupWin := host.window
		parentWin := r.win
		mygo.RunOnMain(func() {
			popupWin.Close()
			if parentWin != nil {
				parentWin.Invalidate()
			}
		})
	}
}

func (host *nativePopup) fitContent() {
	if host.measuredHeight == 0 {
		return
	}
	target := max(64, host.measuredHeight)
	if host.maxHeight > 0 {
		target = min(target, host.maxHeight)
	}
	if target == host.height {
		return
	}
	host.height = target
	if host.window == nil || !host.modal {
		return
	}
	bounds := host.window.ContentBounds()
	bounds.Y += (bounds.Height - target) / 2
	bounds.Height = target
	host.window.SetContentBounds(bounds)
}

func (r *Root) nativeNodeMenu(c *ui.Context, snap app.Snapshot) {
	for _, profile := range snap.Profiles {
		if profile.ID == r.selectedNode {
			r.nodeActions(c, snap, profile)
			return
		}
	}
	r.nodeMore = false
}
