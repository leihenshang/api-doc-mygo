package app

// 命令面板：命令表、打开与执行。

import (
	"strings"
)

// command is one row of the top bar's search palette.
type command struct {
	label string
	hint  string
	// kind says what the command opens ("request"/"doc"/""), so grouping never
	// depends on the label text, which changes with the interface language.
	kind string
	run  func()
}

func (a *app) openPalette() {
	a.paletteOpen.Set(true)
	a.paletteQuery = ""
	a.paletteSelected = 0
}

func (a *app) runCommand(cmd command) {
	a.paletteOpen.Set(false)
	a.paletteQuery = ""
	if cmd.run != nil {
		cmd.run()
	}
}

// paletteLimits is how many rows each group may occupy in the list.
//
// The list used to be filled with resources first and then cut to 12, so a
// collection with a dozen requests showed no commands at all — the panel is
// called a command palette and had no commands in it. Each group now gets its
// own quota, so whatever the collection size, both are reachable.
const (
	paletteMaxTotal  = 12
	paletteMaxCmd    = 6
	paletteMaxRescue = paletteMaxTotal - paletteMaxCmd
)

// command kinds, so grouping never depends on the label text.
const (
	cmdKindRequest = "request"
	cmdKindDoc     = "doc"
	cmdKindAction  = ""
)

// paletteCommands lists the commands and the resources the query matches.
//
// Commands come first and keep a fixed share of the rows: they are the reason
// the panel exists. Resources fill the rest.
func (a *app) paletteCommands() []command {
	q := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	// matchName tests the resource's own name; matchAll also tests the hint,
	// which carries method, URL and collection.
	//
	// The label of a resource is "打开：<name>", so matching the label made
	// every request match the query "打开" and pushed the actual 打开集合…
	// command out of the list. Names are matched; the prefix is display only.
	matchName := func(name string) bool {
		return q == "" || strings.Contains(strings.ToLower(name), q)
	}
	matchAll := func(label, hint string) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(label), q) ||
			strings.Contains(strings.ToLower(hint), q)
	}

	actions := a.paletteActions()
	var cmds []command
	for _, cmd := range actions {
		if matchAll(cmd.label, cmd.hint) {
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) > paletteMaxCmd {
		cmds = cmds[:paletteMaxCmd]
	}

	var resources []command
	for i, col := range a.collections {
		idx := i
		for _, r := range allRequests(col) {
			req := r
			// Hint carries method, URL and root so one query matches any of
			// them: searching "api.example.com/users" across roots is the point
			// of the palette, not just searching names.
			if !matchName(r.Name) && !strings.Contains(strings.ToLower(r.Method+" "+r.URL+" "+col.Name), q) {
				continue
			}
			resources = append(resources, command{
				label: Tf("打开：%s", r.Name),
				kind:  cmdKindRequest,
				hint:  strings.ToUpper(r.Method) + " · " + r.URL + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openRequest(req) },
			})
		}
		for _, d := range allDocs(col) {
			doc := d
			if !matchName(d.Name) && !strings.Contains(strings.ToLower(d.Path+" "+col.Name), q) {
				continue
			}
			resources = append(resources, command{
				label: Tf("打开文档：%s", d.Name),
				kind:  cmdKindDoc,
				hint:  "MD · " + d.Path + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openDoc(doc) },
			})
		}
	}

	out := make([]command, 0, paletteMaxTotal)
	out = append(out, cmds...)
	room := paletteMaxRescue
	if len(cmds) < paletteMaxCmd {
		// A query that matches few commands lets resources use the rest of
		// the list, rather than leaving it short.
		room += paletteMaxCmd - len(cmds)
	}
	if len(resources) > room {
		a.paletteTotal = len(cmds) + len(resources)
		resources = resources[:room]
	} else {
		a.paletteTotal = 0
	}
	out = append(out, resources...)
	return out
}

// paletteActions is the fixed command list, rebuilt each call because several
// labels depend on live state (the mock, the tray, the highlight toggle).
func (a *app) paletteActions() []command {
	hl := T("变量高亮：关")
	if a.urlHighlight {
		hl = T("变量高亮：开")
	}
	mock := T("启动 Mock")
	if a.mockOn {
		mock = T("停止 Mock")
	}
	tray := T("托盘：关")
	if a.tray != nil {
		tray = T("托盘：开")
	}
	return []command{
		{T("新建请求"), T("临时请求，保存时另存为"), cmdKindAction, a.newScratch},
		{T("新建 gRPC 请求"), T("临时 gRPC 请求，保存时另存为"), cmdKindAction, func() { a.newScratchKind("grpc") }},
		{T("新建 WebSocket 请求"), T("临时 WebSocket 请求，保存时另存为"), cmdKindAction, func() { a.newScratchKind("websocket") }},
		{T("新建 SSE 请求"), T("临时 SSE 请求，保存时另存为"), cmdKindAction, func() { a.newScratchKind("sse") }},
		{T("新建文档"), T("集合根或当前分组"), cmdKindAction, func() { a.openNewDoc("") }},
		{T("新建分组"), T("写入 folder.yml"), cmdKindAction, func() {
			a.newFolderOpen.Set(true)
			a.newFolderName = ""
			a.newFolderParent = ""
		}},
		{T("打开集合…"), T("选择含 opencollection.yml 的目录"), cmdKindAction, func() { a.chooseCollectionDir() }},
		{T("导入 / 导出…"), "Postman / OpenAPI / Markdown", cmdKindAction, func() { a.openTransfer(transferImport) }},
		{T("打开分享链接…"), T("只读浏览服务端分享的项目"), cmdKindAction, func() { a.shareOpen.Set(true); a.shareErr = "" }},
		{"Runner…", T("批量顺序执行与 JUnit"), cmdKindAction, func() { a.runnerOpen.Set(true); a.initRunnerSelection() }},
		{hl, "地址栏 {{var}} 行内高亮", cmdKindAction, func() { a.urlHighlight = !a.urlHighlight }},
		{mock, a.prefs.MockAddr, cmdKindAction, a.toggleMock},
		{T("Mock 面板…"), T("集合开关、端口、路由"), cmdKindAction, func() { a.mockPanelOpen.Set(true) }},
		{T("环境设置"), T("环境与变量"), cmdKindAction, func() { a.envOpen.Set(true) }},
		{T("请求历史"), T("本次会话最近 100 条"), cmdKindAction, func() { a.historyOpen.Set(true) }},
		{T("编辑记录"), T("请求与文档的旧版本、恢复与清理"), cmdKindAction, func() { a.openEditHistory() }},
		{tray, "系统托盘图标", cmdKindAction, a.toggleTray},
		{T("快捷键"), T("查看快捷键"), cmdKindAction, func() { a.shortcutsOpen.Set(true) }},
		{T("设置…"), T("外观与顶栏"), cmdKindAction, func() { a.openSettings() }},
		{T("关于"), T("版本与验证范围"), cmdKindAction, func() { a.aboutOpen.Set(true) }},
	}
}
