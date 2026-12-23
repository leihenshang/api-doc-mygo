package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// statusView is the bottom bar's whole state as one comparable value: what
// the line says (or the fallback it shows when idle), how many error toasts
// point at the corner stack, and the service/environment dots and entry.
//
// The bar used to be built once and read a.statusSnapshot and the other plain
// fields there, so nothing but an appearance change ever repainted it — a
// setStatus reached no screen. It follows this signal through ui.DynamicOn.
type statusView struct {
	Status     string
	ToastCount int
	MockOn     bool
	SyncOn     bool
	MCPOn      bool
	HasGlobals bool
}

// statusViewNow reads what the bar should show from the app's fields. It runs
// on the window's thread wherever a signal write is allowed (a handler, a
// Watch's apply, the frame bridge).
func (a *app) statusViewNow() statusView {
	a.statusMu.Lock()
	v := statusView{Status: a.status, ToastCount: len(a.errToasts)}
	a.statusMu.Unlock()
	v.MockOn = a.mockOn
	v.MCPOn = a.mcpOn
	for _, col := range a.collections {
		if col != nil && a.syncRootEnabled(col) && col.Binding.IsBound() {
			v.SyncOn = true
			break
		}
	}
	if col := a.currentCollection(); col != nil && len(col.Globals) > 0 {
		v.HasGlobals = true
	}
	return v
}

// statusViewSignal is the signal the bar rebuilds from, seeded from the state
// as it stands when the bar is first built.
func (a *app) statusViewSignal() *ui.Signal[statusView] {
	if a.statusViewSig == nil {
		a.statusViewSig = ui.NewSignal(a.statusViewNow())
	}
	return a.statusViewSig
}

// refreshStatusView publishes the bar's state after a change that affects it
// — a status line, a toast, the Mock/MCP listener, a sync binding or the
// collection's globals. Comparing first keeps an idle window idle; before the
// bar is first built there is nothing to update, and it seeds from the fields.
func (a *app) refreshStatusView() {
	sig := a.statusViewSig
	if sig == nil {
		return
	}
	if v := a.statusViewNow(); sig.Peek() != v {
		sig.Set(v)
	}
}

func (a *app) statusBar() {
	// Errors are not shown here: they go to the corner stack (see
	// errToastStack), where they stay readable until dismissed instead of being
	// overwritten by the next status. The bar keeps a single line of state, and
	// points at the corner while an error is still waiting to be dismissed.
	col := s.Palette.TextMuted
	ui.DynamicOn(func() statusView { return a.statusViewSignal().Get() }, func(v statusView) {
		ui.Row().Style(s.Height(appControlHeight), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
			Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			status := v.Status
			if status == "" {
				if v.ToastCount > 0 {
					status = T("操作未完成，详见左下角提示")
				} else {
					status = T("就绪 · Mock 服务") + map[bool]string{true: T("运行中"), false: T("未启动")}[v.MockOn]
				}
			}
			ui.Text(status).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(col), s.Grow(1), s.SingleLine(true)).Tooltip(status)

			statusAction(iconClock, T("请求历史"), false, func() { a.historyOpen.Set(true) })
			if v.HasGlobals {
				statusAction(iconGlobe, T("全局变量"), false, func() { a.envOpen.Set(true) })
			}
			// 底栏这一项打开的是 Mock 总览（集合开关 + 启停都在里面），
			// 不是「点一下顺手把服务切了」—— 那个误触代价太大，而且用户根本
			// 不知道自己刚关了什么。状态点仍然反映服务是否在跑。
			// 同步与 Mock 同构：底栏总览只管「哪些集合参与」，细节在集合概览里。
			statusAction(iconLayers, T("同步"), v.SyncOn, func() { a.syncPanelOpen.Set(true) })
			statusAction(iconServer, "Mock", v.MockOn, func() { a.mockPanelOpen.Set(true) })
			// The dot follows the listener, the same way Mock's follows its server,
			// so the bar answers "is it up?" without opening the panel.
			statusAction(iconPlug, "MCP", v.MCPOn, func() {
				a.setPanel("mcp")
			})
			// 状态栏的 Cookie 按钮总是弹出 Cookie 管理弹窗：之前有响应时只切到
			// 响应区的 Cookie 分段，按钮看着像没反应，也找不到 cookie 管理入口。
			statusAction(iconCookie, "Cookie", false, func() { a.cookieOpen.Set(true) })
			statusAction(iconTrash, T("回收站"), false, func() { a.trashOpen.Set(true) })
		})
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
	b := ui.ButtonBase().Label(label).Style(s.Height(20), s.Padding(0, 6), s.Radius(4), s.Gap(4), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		if running {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent), s.NoShrink(true))
		}
	})
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
}
