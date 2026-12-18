package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	overlayScrollbarWidth float32       = 4
	scrollbarHoldDuration time.Duration = 600 * time.Millisecond
	scrollbarFadeDuration time.Duration = 250 * time.Millisecond
)

type scrollObserver struct {
	state        ui.ScrollState
	lastX, lastY float32
	initialized  bool
}

// noteScroll 记录一次滚动行为，使浮动细滚动条在滚动期间显现并在停止后淡出。
func (r *Root) noteScroll(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	until := now.Add(scrollbarHoldDuration + scrollbarFadeDuration)
	if until.After(r.scrollActiveUntil) {
		r.scrollActiveUntil = until
	}
}

// scrollbarAlpha 返回当前帧滚动条的不透明度系数（0..1）：静止时为 0（默认不显示），滚动时为 1，停止后平滑淡出。
func (r *Root) scrollbarAlpha(c *ui.Context) float32 {
	if r.scrollActiveUntil.IsZero() {
		return 0
	}
	remaining := r.scrollActiveUntil.Sub(c.Now())
	if remaining <= 0 {
		r.scrollActiveUntil = time.Time{}
		return 0
	}
	if remaining <= scrollbarFadeDuration {
		c.After(16 * time.Millisecond)
		return float32(remaining) / float32(scrollbarFadeDuration)
	}
	c.After(min(remaining-scrollbarFadeDuration+16*time.Millisecond, 120*time.Millisecond))
	return 1
}

// scrollbarColor 根据主题明暗与当前滚动状态计算半透明细长滚动条颜色。
func scrollbarColor(dark bool, alpha float32) ui.Color {
	if alpha <= 0 {
		return ui.Transparent
	}
	if dark {
		return ui.RGB(226, 232, 240).Alpha(0.36 * alpha)
	}
	return ui.RGB(15, 23, 42).Alpha(0.28 * alpha)
}

// bindRootScrollWatcher 在根元素监听滚轮与触控板事件而不消费事件，确保任意子滚动区域在首帧即可唤起浮动滚动条。
func (r *Root) bindRootScrollWatcher(c *ui.Context) {
	c.Root().HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll && (ev.DX != 0 || ev.DY != 0) {
			r.noteScroll(ev.Time)
		}
		return false
	})
}

// trackScroll 为滚动容器附加 MinHeight(0) 与偏移监测，同时覆盖滚轮、键盘翻页、代码滚动与拖拽滑块。
func (r *Root) trackScroll(c *ui.Context, elem ui.Element) ui.Element {
	obs := ui.Local(elem, "vray.scroll.obs", func() scrollObserver { return scrollObserver{} })
	elem.MinHeight(0).TrackScroll(&obs.state)
	if !obs.initialized {
		obs.lastX, obs.lastY, obs.initialized = obs.state.X, obs.state.Y, true
		return elem
	}
	if math.Abs(float64(obs.state.X-obs.lastX)) > 0.25 || math.Abs(float64(obs.state.Y-obs.lastY)) > 0.25 {
		obs.lastX, obs.lastY = obs.state.X, obs.state.Y
		r.noteScroll(c.Now())
	}
	return elem
}

// vScroll 创建带自动高度收缩保护与浮动细滚动条跟踪的纵向滚动容器。
func (r *Root) vScroll(c *ui.Context) ui.Element {
	return r.trackScroll(c, ui.Scroll(c))
}

// vScrollKeyed 创建按 key 独立维护滚动偏移的纵向滚动容器，切换页签或路由时互不串位。
func (r *Root) vScrollKeyed(c *ui.Context, key any) ui.Element {
	s := ui.Scroll(c)
	if key != nil {
		s.Key(key)
	}
	return r.trackScroll(c, s)
}

// vList 创建带自动高度收缩保护与浮动细滚动条跟踪的虚拟列表。
// 注意：mygo 的 ui.List 通过 ListState 管理行锚点，对其调用 TrackScroll 会重置滚轮滑行状态，
// 因此这里通过 ListState.Visible() 结合根级 InputScroll 观察滚动，不挂载 TrackScroll。
func (r *Root) vList(c *ui.Context, state *ui.ListState, n int, row func(int)) ui.Element {
	elem := ui.List(c, state, n, row).MinHeight(0)
	if state != nil {
		type listVis struct {
			first, last int
			inited      bool
		}
		vis := ui.Local(elem, "vray.list.vis", func() listVis { return listVis{} })
		first, last := state.Visible()
		if last >= first && last >= 0 {
			if !vis.inited {
				vis.first, vis.last, vis.inited = first, last, true
			} else if first != vis.first {
				vis.first, vis.last = first, last
				r.noteScroll(c.Now())
			} else {
				vis.last = last
			}
		}
	}
	return elem
}
