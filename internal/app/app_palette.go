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
	a.paletteOpen = true
	a.paletteQuery = ""
	a.paletteSelected = 0
}

func (a *app) runCommand(cmd command) {
	a.paletteOpen = false
	a.paletteQuery = ""
	if cmd.run != nil {
		cmd.run()
	}
}

// paletteCommands lists requests and documents first, then the app's
// commands, filtered by the palette's query.
func (a *app) paletteCommands() []command {
	q := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	var out []command
	match := func(cmd command) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(cmd.label), q) ||
			strings.Contains(strings.ToLower(cmd.hint), q)
	}
	for i, col := range a.collections {
		idx := i
		for _, r := range allRequests(col) {
			req := r
			// The hint carries method, URL and root so one query matches any of
			// them: searching "api.example.com/users" across roots is the point
			// of the palette, not just searching names.
			cmd := command{
				label: Tf("打开：%s", r.Name),
				kind:  "request",
				hint:  strings.ToUpper(r.Method) + " · " + r.URL + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openRequest(req) },
			}
			if match(cmd) {
				out = append(out, cmd)
			}
		}
		for _, d := range allDocs(col) {
			doc := d
			cmd := command{
				label: Tf("打开文档：%s", d.Name),
				kind:  "doc",
				hint:  "MD · " + d.Path + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openDoc(doc) },
			}
			if match(cmd) {
				out = append(out, cmd)
			}
		}
	}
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
	commands := []command{
		{T("新建请求"), T("临时请求，保存时另存为"), "", a.newScratch},
		{T("新建 gRPC 请求"), T("临时 gRPC 请求，保存时另存为"), "", func() { a.newScratchKind("grpc") }},
		{T("新建 WebSocket 请求"), T("临时 WebSocket 请求，保存时另存为"), "", func() { a.newScratchKind("websocket") }},
		{T("新建 SSE 请求"), T("临时 SSE 请求，保存时另存为"), "", func() { a.newScratchKind("sse") }},
		{T("新建文档"), T("docs/ 或当前分组"), "", func() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = ""
		}},
		{T("新建分组"), T("写入 folder.yml"), "", func() {
			a.newFolderOpen = true
			a.newFolderName = ""
			a.newFolderParent = ""
		}},
		{T("打开集合…"), T("选择含 opencollection.yml 的目录"), "", func() { a.chooseCollectionDir(nil) }},
		{T("导入 / 导出…"), "Postman / OpenAPI / Markdown", "", func() { a.transferOpen = true; a.transferMode = "import" }},
		{T("打开分享链接…"), T("只读浏览服务端分享的项目"), "", func() { a.shareOpen = true; a.shareErr = "" }},
		{"Runner…", T("批量顺序执行与 JUnit"), "", func() { a.runnerOpen = true; a.initRunnerSelection() }},
		{hl, "地址栏 {{var}} 行内高亮", "", func() { a.urlHighlight = !a.urlHighlight }},
		{mock, a.mockAddr, "", a.toggleMock},
		{T("Mock 面板…"), T("集合开关、端口、路由"), "", func() { a.mockPanelOpen = true }},
		{T("环境设置"), T("环境与变量"), "", func() { a.envOpen = true }},
		{T("请求历史"), T("本次会话最近 100 条"), "", func() { a.historyOpen = true }},
		{tray, "系统托盘图标", "", a.toggleTray},
		{T("快捷键"), T("查看快捷键"), "", func() { a.shortcutsOpen = true }},
		{T("设置…"), T("外观与顶栏"), "", func() { a.settingsOpen = true }},
		{T("关于"), T("版本与验证范围"), "", func() { a.aboutOpen = true }},
	}
	for _, cmd := range commands {
		if match(cmd) {
			out = append(out, cmd)
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}
