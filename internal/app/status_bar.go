package app

import "github.com/egoist/mygo/ui"

func (a *app) statusBar(c *ui.Context) {
	t := c.Theme()
	// Errors are not shown here: they go to the corner stack (see
	// errToastStack), where they stay readable until dismissed instead of being
	// overwritten by the next status. The bar keeps a single line of state, and
	// points at the corner while an error is still waiting to be dismissed.
	col := t.TextMuted
	ui.Row(c).Height(appControlHeight).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		status, _, toastCount := a.statusSnapshot()
		if status == "" {
			if toastCount > 0 {
				status = T("操作未完成，详见左下角提示")
			} else {
				status = T("就绪 · Mock 服务") + map[bool]string{true: T("运行中"), false: T("未启动")}[a.mockOn]
			}
		}
		ui.Text(c, status).FontSize(11).Font("monospace").TextColor(col).Grow(1).SingleLine().Tooltip(status)

		statusAction(c, iconClock, T("请求历史"), false, func() { a.historyOpen = true })
		if col := a.currentCollection(); col != nil && len(col.Globals) > 0 {
			statusAction(c, iconGlobe, T("全局变量"), false, func() { a.envOpen = true })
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
		statusAction(c, iconLayers, T("同步"), syncOn, func() { a.syncPanelOpen = true })
		statusAction(c, iconServer, "Mock", a.mockOn, func() { a.mockPanelOpen = true })
		// The dot follows the listener, the same way Mock's follows its server,
		// so the bar answers "is it up?" without opening the panel.
		statusAction(c, iconPlug, "MCP", a.mcpOn, func() {
			a.panel, a.panelOpen = "mcp", true
		})
		// 状态栏的 Cookie 按钮总是弹出 Cookie 管理弹窗：之前有响应时只切到
		// 响应区的 Cookie 分段，按钮看着像没反应，也找不到 cookie 管理入口。
		statusAction(c, iconCookie, "Cookie", false, func() { a.cookieOpen = true })
		statusAction(c, iconTrash, T("回收站"), false, func() { a.trashOpen = true })
	})
}

// statusAction is a status-bar entry: icon + label, with an optional state
// dot for services such as the local Mock server.
func (a *app) openPlaceholder(title, body string) {
	a.placeholderTitle = title
	a.placeholderBody = body
	a.placeholderOpen = true
}

func statusAction(c *ui.Context, icon *ui.SVG, label string, running bool, run func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(20).Padding(0, 6).Radius(4).Gap(4).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, label).FontSize(11).Font("monospace").TextColor(t.TextMuted)
		if running {
			ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0)
		}
	})
	if b.Clicked() && run != nil {
		run()
	}
}
