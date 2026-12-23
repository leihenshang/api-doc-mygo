package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mockRevision is the revision the Mock dialogs rebuild from.
func (a *app) mockRevision() *ui.Signal[int] {
	if a.mockRev == nil {
		a.mockRev = ui.NewSignal(0)
	}
	return a.mockRev
}

func (a *app) mockTouch() {
	sig := a.mockRevision()
	sig.Set(sig.Peek() + 1)
}

// setMockRootEnabled turns one collection's Mock on or off: the map, the routes
// served and the dialogs that show it all follow.
func (a *app) setMockRootEnabled(col *collection, on bool) {
	if col == nil {
		return
	}
	if a.mockRoots == nil {
		a.mockRoots = map[string]bool{}
	}
	a.mockRoots[mockRootKey(col)] = on
	a.syncMockRoutes()
	a.mockTouch()
}

func (a *app) mockPanel() {
	c := ui.Current()
	_ = c
	appModalAt(a.mockPanelOpen, appDialogWide, T("本地 Mock"), func() {
		t := c.Theme()
		// A collection switched here moves between the two groups and the
		// summary line below, so the panel's body follows the revision.
		ui.DynamicOn(a.mockRevision().Get, func(int) {
			a.mockPanelBody(t)
		})
	})
}

func (a *app) mockPanelBody(t *ui.Theme) {
	{
		ui.Text(T("按集合启用；只有启用的集合会生成路由。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(T("监听地址")).Style(style.FontSize(12))
			singleLineInput(&a.prefs.MockAddr).Style(style.Width(220)).Label(T("Mock 监听地址"))
			state := T("启动")
			if a.mockOn {
				state = T("停止")
			}
			controlPrimaryButton(state, state+T(" Mock 服务")).OnClick(func() {
				a.toggleMock()
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.mockOn {
				ui.Badge(T("运行中")).Style(style.TextColor(style.Palette.Success))
			} else {
				ui.Badge(T("已停止")).Style(style.TextColor(style.Palette.TextMuted))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.mockErr != "" {
			ui.Text(T("启动错误：")+a.mockErr).Style(style.FontSize(11), style.TextColor(style.Palette.Danger))
		}
		// 总览：所有集合都列出来，分「已启用 / 未启用」两组，每行只有开关与请求数。
		// 规则、延迟、响应体属于集合本身，放在概览页的「Mock 设置」里。
		on, off := a.mockRootsByState()
		a.mockPanelGroup(t, T("已启用"), on)
		a.mockPanelGroup(t, T("未启用"), off)
		// 这个面板只做「哪个集合开着」；规则、延迟、响应体都在集合概览的
		// 「Mock 设置」里，因为那些设置属于那个集合。
		ui.Text(T("每个集合的规则与路由在概览页的「Mock 设置」里编辑。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Textf(T("当前启用 %d 个集合，共 %d 条动态路由"), len(a.mockEnabledCollections()), len(mockRoutesFromCollections(a.mockEnabledCollections()))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("完成"), T("关闭 Mock 面板")).OnClick(func() {
				a.mockPanelOpen.Set(false)
			})
		})
	}
}

// openMockSettings opens the per-collection Mock dialog for col.
func (a *app) openMockSettings(col *collection) {
	if col == nil {
		return
	}
	a.mockCol = col
	a.mockSelID = ""
	a.mockEditCode, a.mockEditDelay, a.mockEditBody = "", "", ""
	a.mockColOpen.Set(true)
}

// mockRouteSource says where a route's response comes from, in the order the
// mock server resolves it: request rule, then response example, then fields.
func mockRouteSource(r mockRoute) string {
	switch {
	case r.Rule != nil:
		return T("请求规则")
	case r.Example != nil:
		return T("响应示例")
	case len(r.Fields) > 0:
		return T("字段表")
	}
	return T("默认 200")
}

// mockCollectionDialog is one collection's Mock settings: its own on/off
// switch, the routes it would serve, and an editor for the selected request's
// mock rule.
//
// 底栏的 Mock 面板只负责「哪个集合开着」这个开关；细节（规则、延迟、响应体、
// 从哪来的响应）都放在这里，因为它属于这个集合，而不是全局服务。
func (a *app) mockCollectionDialog() {
	c := ui.Current()
	_ = c
	// The title names the collection the dialog belongs to, which is known when
	// the dialog opens, not when the view was built: it is given as a function of
	// the state so the heading follows.
	appModalAtCloseT(a.mockColOpen, appDialogWide, func() string {
		if a.mockCol == nil {
			return T("Mock")
		}
		return T("Mock · ") + a.mockCol.Name
	}, nil, func() {
		t := c.Theme()
		ui.DynamicOn(a.mockRevision().Get, func(int) {
			a.mockCollectionBody(t)
		})
	})
}

func (a *app) mockCollectionBody(t *ui.Theme) {
	{
		col := a.mockCol
		if col == nil {
			ui.Text(T("请先选择一个集合。")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			on := a.mockRootEnabled(col)
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			checkboxField(&on, T("为这个集合启用 Mock")).Label(T("集合 Mock 开关")).OnChange(func() {
				a.setMockRootEnabled(col, on)
			})
			ui.Text(T("关掉后这个集合的请求不会生成任何路由；别的集合不受影响。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			ui.Spacer().Style(style.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.mockOn {
				ui.Badge(T("服务运行中")).Style(style.TextColor(style.Palette.Success))
			} else {
				ui.Badge(T("服务已停止")).Style(style.TextColor(style.Palette.TextMuted))
			}
		})

		routes := mockRoutesFromCollections([]*collection{col})
		ui.Textf(T("路由预览（%d 条）"), len(routes)).Style(style.FontWeight(style.Bold), style.FontSize(12))
		ui.Text(T("响应来源优先级：请求 YAML 的 mock 规则 → 响应示例 → 字段表 → 默认 200。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(routes) == 0 {
			ui.Text(T("这个集合还没有可用的路由：请求地址需要是绝对路径，且不能含 {{变量}}。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		} else {
			ui.Column().Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(appControlRadius)).Children(func() {
				ui.Row().Style(style.Height(28), style.Width(style.Fill), style.Padding(0, 10), style.Gap(10), style.Align(style.Center), style.Background(style.Palette.
					Surface), style.BorderColor(style.Palette.
					Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					ui.Text(T("方法")).Style(style.Width(60), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					ui.Text(T("路径")).Style(style.Grow(1), style.MinWidth(0), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					ui.Text(T("来源")).Style(style.Width(96), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					ui.Text(T("状态 / 延迟")).Style(style.Width(110), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				ui.ScrollView().Style(style.MinHeight(120), style.MaxHeight(220)).Children(func() {
					for _, r := range routes {
						r := r
						row := ui.ButtonBase().Label(T("Mock 路由 ")+r.Method+" "+r.Path).
							Style(style.Width(style.Fill), style.Height(28), style.Padding(0, 10), style.Radius(0))
						selected := a.mockSelID == mockSelKey(r.Path, r.Method)
						if selected {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row = row.Style(style.Background(style.Palette.Accent.Alpha(0.14)))
						}
						row.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Gap(10), style.Align(style.Center)).Children(func() {
								ui.Text(r.Method).Style(style.Width(60), style.Font("monospace"), style.FontSize(11.5), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
								ui.Text(r.Path).Style(style.Grow(1), style.MinWidth(0), style.Font("monospace"), style.FontSize(11.5), style.TextColor(style.Palette.
									Text), style.SingleLine(true)).Tooltip(r.Path)
								ui.Text(mockRouteSource(r)).Style(style.Width(96), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
								detail := T("默认")
								if r.Rule != nil {
									detail = fmt.Sprintf("%d", r.Rule.Status)
									if r.Rule.DelayMs > 0 {
										detail += fmt.Sprintf(" · %d ms", r.Rule.DelayMs)
									}
								}
								ui.Text(detail).Style(style.Width(110), style.Font("monospace"), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
							})
						})
						row.OnClick(func() {
							a.selectMockRoute(col, r)
						})
					}
				})
			})
		}

		a.mockRuleEditor(t, col, routes)
		ui.Text(T("服务本身（监听地址、启停、固定端点）在底栏的 Mock 面板。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("打开服务面板"), T("打开 Mock 服务面板")).OnClick(func() {
				a.mockColOpen.Set(false)
				a.mockPanelOpen.Set(true)
			})
			controlButton(T("关闭"), T("关闭集合 Mock 设置")).OnClick(func() {
				a.mockColOpen.Set(false)
			})
		})
	}
}

// selectMockRoute loads the chosen route's request into the editor buffers.
func (a *app) selectMockRoute(col *collection, r mockRoute) {
	defer a.mockTouch()
	a.mockSelID = mockSelKey(r.Path, r.Method)
	var req *Request
	for _, x := range allRequests(col) {
		if strings.EqualFold(x.Method, r.Method) && mockPath(x.URL) == r.Path {
			req = x
			break
		}
	}
	if req == nil {
		return
	}
	a.mockEditCode, a.mockEditDelay, a.mockEditBody = "", "", ""
	if req.Mock != nil {
		if req.Mock.Status > 0 {
			a.mockEditCode = fmt.Sprint(req.Mock.Status)
		}
		if req.Mock.DelayMs > 0 {
			a.mockEditDelay = fmt.Sprint(req.Mock.DelayMs)
		}
		a.mockEditBody = req.Mock.Body
	}
}

// mockRuleEditor edits the selected route's mock rule and writes it back to the
// request YAML, then refreshes the served routes.
func (a *app) mockRuleEditor(t *ui.Theme, col *collection, routes []mockRoute) {
	if a.mockSelID == "" {
		return
	}
	var req *Request
	for _, r := range allRequests(col) {
		if strings.EqualFold(r.Method, "") {
			continue
		}
		if mockSelKey(mockPath(r.URL), strings.ToUpper(r.Method)) == a.mockSelID {
			req = r
			break
		}
	}
	if req == nil {
		return
	}
	ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
		ui.Text(T("Mock 规则 · ")+req.Name).Style(style.FontWeight(style.Bold), style.FontSize(12))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("状态码")).Style(style.FontSize(11.5), style.TextColor(t.TextMuted))
			singleLineInput(&a.mockEditCode).Style(style.Width(80)).Label(T("Mock 状态码")).Placeholder("200")
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("延迟（毫秒）")).Style(style.FontSize(11.5), style.TextColor(t.TextMuted))
			singleLineInput(&a.mockEditDelay).Style(style.Width(90)).Label(T("Mock 延迟")).Placeholder("0")
			ui.Spacer().Style(style.Grow(1))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			controlButton(T("清除规则"), T("清除 Mock 规则")).OnClick(func() {
				req.Mock = nil
				if err := saveRequest(col, req); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
				a.syncMockRoutes()
				a.selectMockRoute(col, mockRoute{Method: strings.ToUpper(req.Method), Path: mockPath(req.URL)})
				a.setStatus(T("已清除该请求的 Mock 规则"), false)

			})
			controlPrimaryButton(T("保存规则"), T("保存 Mock 规则")).OnClick(func() {
				a.applyMockRule(col, req)
			})
		})
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.mockEditBody in a *ui.Signal and pass it
		textAreaField(&a.mockEditBody).
			Placeholder(T("留空则用响应示例或字段表；支持静态 JSON")).Style(style.Height(90), style.Font("monospace")).
			Label(T("Mock 响应体"))
	})
}

// applyMockRule validates the buffers and writes them onto the request.
func (a *app) applyMockRule(col *collection, req *Request) {
	code := 0
	if s := strings.TrimSpace(a.mockEditCode); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 100 || n > 599 {
			a.setStatus(T("状态码必须是 100–599 的整数"), true)
			return
		}
		code = n
	}
	delay := 0
	if s := strings.TrimSpace(a.mockEditDelay); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 60000 {
			a.setStatus(T("延迟必须是 0–60000 的整数毫秒"), true)
			return
		}
		delay = n
	}
	body := a.mockEditBody
	if code == 0 && delay == 0 && strings.TrimSpace(body) == "" {
		a.setStatus(T("状态码、延迟、响应体都为空；如要移除规则请用「清除规则」"), true)
		return
	}
	if code == 0 {
		code = 200
	}
	req.Mock = &mockRule{Status: code, DelayMs: delay, Body: body}
	if err := saveRequest(col, req); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.syncMockRoutes()
	a.setStatus(T("已保存 Mock 规则"), false)
}

// mockRootsByState splits the open collections into enabled and disabled ones,
// keeping the collection order the user sees in the tree.
func (a *app) mockRootsByState() (on, off []*collection) {
	for _, col := range a.collections {
		if a.mockRootEnabled(col) {
			on = append(on, col)
		} else {
			off = append(off, col)
		}
	}
	return on, off
}

// mockPanelGroup draws one group of the overview: a heading with the count, then
// one row per collection with just its switch and request count.
// mockPanelLabel disambiguates collections that share a name: with two open
// roots called the same, the switch row and its accessible name have to differ
// or neither the user nor a test can tell which one is being toggled.
func (a *app) mockPanelLabel(col *collection) string {
	same := 0
	for _, other := range a.collections {
		if other.Name == col.Name {
			same++
		}
	}
	if same <= 1 || col.Dir == "" {
		return col.Name
	}
	return col.Name + " · " + filepath.Base(col.Dir)
}

func (a *app) mockPanelGroup(t *ui.Theme, title string, cols []*collection) {
	if len(cols) == 0 {
		return
	}
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(12))
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d", len(cols)).Style(style.FontSize(11), style.TextColor(t.TextMuted))
	})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.BorderWidth(1), style.BorderColor(t.Border), style.Radius(appControlRadius)).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row().Style(style.Height(32), style.Width(style.Fill), style.Padding(0, 10), style.Gap(8), style.Align(style.Center))
			if i < len(cols)-1 {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
				row = row.Style(style.BorderWidth(0, 0, 1, 0)).Style(style.BorderColor(t.Border))
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if false {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(style.Background(t.Surface))
			}
			row.Children(func() {
				on := a.mockRootEnabled(col)
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				checkboxField(&on, "").Label(T("Mock 启用 ") + a.mockPanelLabel(col)).OnChange(func() {
					a.setMockRootEnabled(col, on)
				})
				ui.Text(a.mockPanelLabel(col)).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.SingleLine(true)).Tooltip(col.Dir)
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(T("%d 个请求"), len(allRequests(col))).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.NoShrink(true))
			})
		}
	})
}

// mockSelKey identifies a route row. Path and method used to be concatenated
// without a separator, so "/xGET" could mean path "/xGET" or path "/x" with
// method GET. The form here is the one the panel displays.
func mockSelKey(path, method string) string {
	return strings.ToUpper(method) + " " + path
}
