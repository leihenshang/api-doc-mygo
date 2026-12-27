package app

// 页签栏的绘制：页签本身、方法/协议徽标、关闭按钮、左右翻页、标签列表、
// 新建按钮与页签右键菜单。页签的打开与激活在 app_tabs.go。

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabBar is the request/document/overview strip: a method or MD tag, the
// dirty dot, the name, a close button, a trailing + for a new request, and a
// context menu / drag reorder per tab. The active tab is marked with a bottom
// accent line rather than a card. The overview is a normal closeable tab.
func (a *app) tabBar() {
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	ui.Row().Style(s.Height(appTabFrame), s.Padding(0, 8), s.Gap(2), s.Align(s.Center), s.BorderColor(s.Palette.
		Border), s.Background(s.Palette.
		Surface), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if len(a.tabs) > 0 {
			a.tabStepButton(-1)
		}
		if len(a.tabs) == 0 {
			ui.Text(T("没有打开的标签 — 从左侧树打开，或点右侧 + 新建请求")).
				Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
		} else {
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0), s.Gap(2)).ScrollbarAxes(false, false).
				TrackScroll(a.tabScroll).
				OnScroll(func(ev ui.ScrollEvent) bool {
					// Shift or a touchpad's horizontal delta already scrolls
					// the strip sideways; only a plain wheel's vertical notch
					// maps onto it.
					if ev.Mods&ui.Shift != 0 || ev.DX != 0 {
						return false
					}
					if ev.DY == 0 {
						return false
					}
					a.tabScroll.ScrollTo(a.tabScroll.X()+ev.DY, a.tabScroll.Y())
					return true
				}).Children(func() {
				for i, tb := range a.tabs {
					a.tabItem(tb, i)
				}
			})
			// The strip consumed the pending reveal; later frames keep the
			// user's own horizontal position. Clear before running a pending
			// action so the new active tab's reveal survives to the next frame.
			a.tabScrollSeq = 0
		}
		if len(a.tabs) > 0 {
			a.tabListButton()
			a.tabStepButton(1)
		}
		a.tabAddButton()
	})
}

func (a *app) tabItem(tb *tab, i int) {
	title := a.tabDisplayTitle(tb, i)
	active := i == a.active
	wrap := ui.Row().Style(s.Height(appTabFrame), s.NoShrink(true), s.Align(s.Center))
	wrap.Drag(tb.Seq)
	wrap.ContextMenu(func(m *ui.Menu) { a.tabMenu(m, i) })
	wrap.Children(func() {
		body := ui.ButtonBase().Label(T("标签：")+title).
			Style(s.Height(appTabHeight), s.Padding(0, 8), s.Gap(4), s.Radius(0), s.Shrink(1), s.MaxWidth(230))
		if !active {
			body.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		}
		body.Children(func() {
			tabTag(tb)
			ui.Text(title).Style(s.FontSize(12.5), s.SingleLine(true), s.MaxWidth(190)).Tooltip(title)
			// The dot follows the tab's unsaved signal: typing in the editor
			// marks the tab dirty, and the strip is not rebuilt for that.
			ui.Show(func() bool {
				tb.dirtySignal().Get()
				return a.tabDirty(tb)
			}, func() {
				// The dot and the close glyph sit on the text's optical centre, which is
				// a little above the line box's centre: negative top margins keep them
				// from looking low against CJK names.
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent), s.NoShrink(true), s.Margin(-1.5, 0, 0, 0)).Tooltip(T("未保存")).Label(T("未保存"))
			})
		})
		body.OnClick(func() {
			a.activateTab(i)
		})
		if active && a.tabScrollSeq == tb.Seq {
			body.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
		// The action runs at once: the deferral existed for a render loop that
		// rebuilt the strip every frame, and the view runs once now, so a
		// deferred action was never run at all.
		tabCloseButton(T("关闭 ")+title, func() { a.requestCloseTab(i) })
		if active {
			// Span the body and the close button; a border on the body stopped
			// at the close button and left the tab looking half selected.
			ui.Box().Style(s.Height(2), s.Background(s.Palette.Accent), s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0)).Label(T("选中标签下划线"))
		}
	})
	wrap.OnDragOver(func(_ int, over bool) {
		if over {
			wrap.Style(s.Background(s.Palette.Accent.Alpha(0.08)))
		}
	})
	wrap.OnDrop(func(from int, at ui.Point) {
		a.moveTab(from, tb.Seq)
	})
}

// tabTag is the compact colored HTTP method (or MD) prefix. Unlike the tree,
// it sizes to its text so several tabs fit on one line.
func tabTag(tb *tab) {
	c := ui.Current()
	if tb.isOverview() {
		ui.Icon(iconLayers).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		return
	}
	if tb.Scope != nil {
		ui.Text("设置").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0e, 0x74, 0x90)), s.NoShrink(true))
		return
	}
	if tb.Conflict != nil {
		ui.Text("冲突").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0xdc, 0x26, 0x26)), s.NoShrink(true))
		return
	}
	if tb.isDoc() {
		ui.Text("MD").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x00, 0x78, 0xd4)), s.NoShrink(true))
		return
	}
	if tb.Req != nil && tb.Req.Kind == "grpc" {
		ui.Text("gRPC").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x7c, 0x3a, 0xed)), s.NoShrink(true))
		return
	}
	if tb.Req != nil && tb.Req.Kind == "websocket" {
		ui.Text("WS").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0f, 0x9d, 0x6e)), s.NoShrink(true))
		return
	}
	if tb.Req != nil && tb.Req.Kind == "sse" {
		ui.Text("SSE").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0f, 0x9d, 0x6e)), s.NoShrink(true))
		return
	}
	m := "GET"
	if tb.Req != nil {
		m = strings.ToUpper(strings.TrimSpace(tb.Req.Method))
		if m == "" {
			m = "GET"
		}
	}
	ui.Text(m).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(methodColor(m, ui.Untrack(c.Theme).Dark)), s.NoShrink(true))
}

func tabCloseButton(label string, run func()) {
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Padding(2), s.Radius(3), s.NoShrink(true)).Tooltip(T("关闭"))
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.Danger.Alpha(0.14))))
	b.Children(func() {
		ui.Icon(iconClose).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Danger)))
	})
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
}

func (a *app) tabStepButton(delta int) {
	label := T("下一个标签")
	icon := iconChevron
	if delta < 0 {
		label = T("上一个标签")
		icon = iconChevron
	}
	// 点击区域比可见图标大 25%，落在 25×34 的按钮上：图标只占中间，四周
	// 留白供误点，交互逻辑（循环切换下一个/上一个）保持不变。
	b := ui.ButtonBase().Label(label).Style(s.Width(25), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		el := ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		if delta < 0 {
			el.Style(s.Rotate(180))
		}
	})
	b.OnClick(func() {
		next := a.active + delta
		if next < 0 {
			next = len(a.tabs) - 1
		}
		if next >= len(a.tabs) {
			next = 0
		}
		if next >= 0 && next < len(a.tabs) {
			a.activateTab(next)
		}
	})
}

func (a *app) tabListButton() {
	b := ui.ButtonBase().Label(T("标签列表")).Style(s.Width(24), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, tb := range a.tabs {
			title := a.tabDisplayTitle(tb, i)
			m.Item(title).Checked(i == a.active).OnClick(func() {
				a.activateTab(i)
			})
		}
		m.Separator()
		m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).OnClick(func() {
			a.confirmBatchClose(T("关闭其他标签"), func(i int) bool { return i != a.active }, func() { a.closeOtherTabs(a.active) })
		})
		m.Item(T("全部关闭")).OnClick(func() {
			a.confirmBatchClose(T("关闭全部标签"), func(int) bool { return true }, a.closeAllTabs)
		})
	})
}

func (a *app) tabAddButton() {
	b := ui.ButtonBase().Label(T("新建请求")).Style(s.Width(30), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover))).Tooltip(T("新建请求（HTTP / gRPC / WS / SSE）"))
	b.Children(func() {
		ui.Icon(iconPlus).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Accent)))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(T("新建请求")).OnClick(func() {
			a.newScratch()
		})
		m.Item(T("新建 gRPC 请求")).OnClick(func() {
			a.newScratchKind("grpc")
		})
		m.Item(T("新建 WebSocket 请求")).OnClick(func() {
			a.newScratchKind("websocket")
		})
		m.Item(T("新建 SSE 请求")).OnClick(func() {
			a.newScratchKind("sse")
		})
	})
}

func (a *app) tabMenu(m *ui.Menu, i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	// A right-click activates the tab it opened on, as editors do.
	a.activateTab(i)
	m.Item(T("关闭")).OnClick(func() {
		a.requestCloseTab(i)
	})
	m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).OnClick(func() {
		a.confirmBatchClose(T("关闭其他标签"), func(x int) bool { return x != i }, func() { a.closeOtherTabs(i) })
	})
	m.Item(T("关闭左侧")).Disabled(i == 0).OnClick(func() {
		a.confirmBatchClose(T("关闭左侧标签"), func(x int) bool { return x < i }, func() { a.closeTabsBefore(i) })
	})
	m.Item(T("关闭右侧")).Disabled(i == len(a.tabs)-1).OnClick(func() {
		a.confirmBatchClose(T("关闭右侧标签"), func(x int) bool { return x > i }, func() { a.closeTabsAfter(i) })
	})
	m.Item(T("保存全部")).OnClick(func() {
		a.saveAll()
	})
	m.Separator()
	if tb := a.tabs[i]; tb != nil && tb.Req != nil {
		m.Item(T("复制新建")).OnClick(func() {
			a.duplicateTab(i)
		})
	}
	m.Item(T("全部关闭")).OnClick(func() {
		a.confirmBatchClose(T("关闭全部标签"), func(int) bool { return true }, a.closeAllTabs)
	})
}
