package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) mockPanel(c *ui.Context) {
	appModalAt(c, &a.mockPanelOpen, appDialogWide, T("本地 Mock"), func() {
		t := c.Theme()
		ui.Text(c, T("按集合启用；只有启用的集合会生成路由。")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("监听地址")).FontSize(12)
			singleLineInput(c, &a.prefs.MockAddr).Width(220).Label(T("Mock 监听地址"))
			state := T("启动")
			if a.mockOn {
				state = T("停止")
			}
			if controlPrimaryButton(c, state, state+T(" Mock 服务")).Clicked() {
				a.toggleMock()
			}
			if a.mockOn {
				ui.Badge(c, T("运行中")).TextColor(t.Success)
			} else {
				ui.Badge(c, T("已停止")).TextColor(t.TextMuted)
			}
		})
		if a.mockErr != "" {
			ui.Text(c, T("启动错误：")+a.mockErr).FontSize(11).TextColor(t.Danger)
		}
		// 总览：所有集合都列出来，分「已启用 / 未启用」两组，每行只有开关与请求数。
		// 规则、延迟、响应体属于集合本身，放在概览页的「Mock 设置」里。
		on, off := a.mockRootsByState()
		a.mockPanelGroup(c, t, T("已启用"), on)
		a.mockPanelGroup(c, t, T("未启用"), off)
		// 这个面板只做「哪个集合开着」；规则、延迟、响应体都在集合概览的
		// 「Mock 设置」里，因为那些设置属于那个集合。
		ui.Text(c, T("每个集合的规则与路由在概览页的「Mock 设置」里编辑。")).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, fmt.Sprintf(T("当前启用 %d 个集合，共 %d 条动态路由"), len(a.mockEnabledCollections()), len(mockRoutesFromCollections(a.mockEnabledCollections())))).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("完成"), T("关闭 Mock 面板")).Clicked() {
				a.mockPanelOpen = false
			}
		})
	})
}

// openMockSettings opens the per-collection Mock dialog for col.
func (a *app) openMockSettings(col *collection) {
	if col == nil {
		return
	}
	a.mockCol = col
	a.mockSelID = ""
	a.mockEditCode, a.mockEditDelay, a.mockEditBody = "", "", ""
	a.mockColOpen = true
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
func (a *app) mockCollectionDialog(c *ui.Context) {
	if !a.mockColOpen || a.mockCol == nil {
		return
	}
	col := a.mockCol
	appModalAt(c, &a.mockColOpen, appDialogWide, T("Mock · ")+col.Name, func() {
		t := c.Theme()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			on := a.mockRootEnabled(col)
			if ui.Checkbox(c, &on, T("为这个集合启用 Mock")).Label(T("集合 Mock 开关")).Changed() {
				a.mockRoots[mockRootKey(col)] = on
				a.syncMockRoutes()
			}
			ui.Text(c, T("关掉后这个集合的请求不会生成任何路由；别的集合不受影响。")).FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c).Grow(1)
			if a.mockOn {
				ui.Badge(c, T("服务运行中")).TextColor(t.Success)
			} else {
				ui.Badge(c, T("服务已停止")).TextColor(t.TextMuted)
			}
		})

		routes := mockRoutesFromCollections([]*collection{col})
		ui.Text(c, fmt.Sprintf(T("路由预览（%d 条）"), len(routes))).Bold().FontSize(12)
		ui.Text(c, T("响应来源优先级：请求 YAML 的 mock 规则 → 响应示例 → 字段表 → 默认 200。")).FontSize(11).TextColor(t.TextMuted)
		if len(routes) == 0 {
			ui.Text(c, T("这个集合还没有可用的路由：请求地址需要是绝对路径，且不能含 {{变量}}。")).FontSize(11).TextColor(t.TextMuted)
		} else {
			ui.Column(c).Border(1, t.Border).Radius(appControlRadius).Children(func() {
				ui.Row(c).Height(28).FillWidth().Padding(0, 10).Gap(10).AlignItems(ui.Center).
					Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
					ui.Text(c, T("方法")).Width(60).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, T("路径")).Grow(1).MinWidth(0).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, T("来源")).Width(96).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, T("状态 / 延迟")).Width(110).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Scroll(c).MinHeight(120).MaxHeight(220).Children(func() {
					for _, r := range routes {
						r := r
						row := ui.ButtonBase(c).Label(T("Mock 路由 ")+r.Method+" "+r.Path).
							FillWidth().Height(28).Padding(0, 10).Radius(0)
						selected := a.mockSelID == mockSelKey(r.Path, r.Method)
						if selected {
							row = row.Background(t.Accent.Alpha(0.14))
						}
						row.Children(func() {
							ui.Row(c).FillWidth().Height(28).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Text(c, r.Method).Width(60).Font("monospace").FontSize(11.5).Bold().TextColor(t.Text)
								ui.Text(c, r.Path).Grow(1).MinWidth(0).Font("monospace").FontSize(11.5).
									TextColor(t.Text).SingleLine().Tooltip(r.Path)
								ui.Text(c, mockRouteSource(r)).Width(96).FontSize(11).TextColor(t.TextMuted).SingleLine()
								detail := T("默认")
								if r.Rule != nil {
									detail = fmt.Sprintf("%d", r.Rule.Status)
									if r.Rule.DelayMs > 0 {
										detail += fmt.Sprintf(" · %d ms", r.Rule.DelayMs)
									}
								}
								ui.Text(c, detail).Width(110).Font("monospace").FontSize(11).TextColor(t.TextMuted).SingleLine()
							})
						})
						if row.Clicked() {
							a.selectMockRoute(col, r)
						}
					}
				})
			})
		}

		a.mockRuleEditor(c, t, col, routes)
		ui.Text(c, T("服务本身（监听地址、启停、固定端点）在底栏的 Mock 面板。")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("打开服务面板"), T("打开 Mock 服务面板")).Clicked() {
				a.mockColOpen = false
				a.mockPanelOpen = true
			}
			if controlButton(c, T("关闭"), T("关闭集合 Mock 设置")).Clicked() {
				a.mockColOpen = false
			}
		})
	})
}

// selectMockRoute loads the chosen route's request into the editor buffers.
func (a *app) selectMockRoute(col *collection, r mockRoute) {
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
func (a *app) mockRuleEditor(c *ui.Context, t *ui.Theme, col *collection, routes []mockRoute) {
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
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Text(c, T("Mock 规则 · ")+req.Name).Bold().FontSize(12)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("状态码")).FontSize(11.5).TextColor(t.TextMuted)
			singleLineInput(c, &a.mockEditCode).Width(80).Label(T("Mock 状态码")).Placeholder("200")
			ui.Text(c, T("延迟（毫秒）")).FontSize(11.5).TextColor(t.TextMuted)
			singleLineInput(c, &a.mockEditDelay).Width(90).Label(T("Mock 延迟")).Placeholder("0")
			ui.Spacer(c).Grow(1)
			if controlButton(c, T("清除规则"), T("清除 Mock 规则")).Clicked() {
				req.Mock = nil
				if err := saveRequest(col, req); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
				a.syncMockRoutes()
				a.selectMockRoute(col, mockRoute{Method: strings.ToUpper(req.Method), Path: mockPath(req.URL)})
				a.setStatus(T("已清除该请求的 Mock 规则"), false)
			}
			if controlPrimaryButton(c, T("保存规则"), T("保存 Mock 规则")).Clicked() {
				a.applyMockRule(col, req)
			}
		})
		ui.TextArea(c, &a.mockEditBody).Height(90).Font("monospace").
			Label(T("Mock 响应体")).Placeholder(T("留空则用响应示例或字段表；支持静态 JSON"))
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

func (a *app) mockPanelGroup(c *ui.Context, t *ui.Theme, title string, cols []*collection) {
	if len(cols) == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Text(c, title).Bold().FontSize(12)
		ui.Textf(c, "%d", len(cols)).FontSize(11).TextColor(t.TextMuted)
	})
	ui.Column(c).Border(1, t.Border).Radius(appControlRadius).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row(c).Height(32).FillWidth().Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if i < len(cols)-1 {
				row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			if row.Hovered() {
				row.Background(t.Surface)
			}
			row.Children(func() {
				on := a.mockRootEnabled(col)
				if ui.Checkbox(c, &on, "").Label(T("Mock 启用 ") + a.mockPanelLabel(col)).Changed() {
					a.mockRoots[mockRootKey(col)] = on
					a.syncMockRoutes()
				}
				ui.Text(c, a.mockPanelLabel(col)).Grow(1).MinWidth(0).FontSize(12).SingleLine().Tooltip(col.Dir)
				ui.Textf(c, T("%d 个请求"), len(allRequests(col))).FontSize(11).TextColor(t.TextMuted).Shrink(0)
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
