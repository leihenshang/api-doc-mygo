package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) statusBar() {
	// Errors are not shown here: they go to the corner stack (see
	// errToastStack), where they stay readable until dismissed instead of being
	// overwritten by the next status. The bar keeps a single line of state, and
	// points at the corner while an error is still waiting to be dismissed.
	col := s.Palette.TextMuted
	ui.Row().Style(s.Height(appControlHeight), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		status, _, toastCount := a.statusSnapshot()
		if status == "" {
			if toastCount > 0 {
				status = T("操作未完成，详见左下角提示")
			} else {
				status = T("就绪 · Mock 服务") + map[bool]string{true: T("运行中"), false: T("未启动")}[a.mockOn]
			}
		}
		ui.Text(status).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(col), s.Grow(1), s.SingleLine(true)).Tooltip(status)

		statusAction(iconClock, T("请求历史"), false, func() { a.historyOpen.Set(true) })
		if col := a.currentCollection(); col != nil && len(col.Globals) > 0 {
			statusAction(iconGlobe, T("全局变量"), false, func() { a.envOpen.Set(true) })
		}
		// 底栏这一项打开的是 Mock 总览（集合开关 + 启停都在里面），
		// 不是「点一下顺手把服务切了」—— 那个误触代价太大，而且用户根本
		// 不知道自己刚关了什么。状态点仍然反映服务是否在跑。
		// 同步与 Mock 同构：底栏总览只管「哪些集合参与」，细节在集合概览里。
		syncOn := false
		for _, col := range a.collections {
			if a.syncRootEnabled(col) && col.Binding.IsBound() {
				syncOn = true
				break
			}
		}
		statusAction(iconLayers, T("同步"), syncOn, func() { a.syncPanelOpen.Set(true) })
		statusAction(iconServer, "Mock", a.mockOn, func() { a.mockPanelOpen.Set(true) })
		// The dot follows the listener, the same way Mock's follows its server,
		// so the bar answers "is it up?" without opening the panel.
		statusAction(iconPlug, "MCP", a.mcpOn, func() {
			a.panel = "mcp"
			a.panelOpen.Set(true)
		})
		// 状态栏的 Cookie 按钮总是弹出 Cookie 管理弹窗：之前有响应时只切到
		// 响应区的 Cookie 分段，按钮看着像没反应，也找不到 cookie 管理入口。
		statusAction(iconCookie, "Cookie", false, func() { a.cookieOpen.Set(true) })
		statusAction(iconTrash, T("回收站"), false, func() { a.trashOpen.Set(true) })
	})
}

// statusAction is a status-bar entry: icon + label, with an optional state
// dot for services such as the local Mock server.
func (a *app) openPlaceholder(title, body string) {
	a.placeholderTitle = title
	a.placeholderBody = body
	a.placeholderOpen.Set(true)
}

func statusAction(icon *ui.SVG, label string, running bool, run func()) {
	b := ui.ButtonBase().Label(label).Style(s.Height(20), s.Padding(0, 6), s.Radius(4), s.Gap(4), s.NoShrink(true))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(s.Background(s.Palette.SurfaceHover))
	}
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		if running {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent), s.NoShrink(true))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
}
