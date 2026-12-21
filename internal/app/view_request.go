package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// requestSectionLabels are the request pane's segments, in the order
// tab.Section indexes them. 设置 is last: it used to be a dialog behind the ⋯
// menu, and the design makes it a segment of its own.
func requestSectionLabels() []string {
	return []string{
		T("参数"), T("请求体"), T("请求头部"), T("认证"), T("响应字段"),
		T("变量"), T("脚本"), T("断言"), T("文档"), T("设置"),
	}
}

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

var bodyTypes = []string{"none", "json", "text", "raw", "form", "multipart"}

var authTypes = []string{"none", "inherit", "basic", "bearer", "apikey"}

// iconSaveDisk is the save mark of the URL row: a disk, as the design draws it,
// rather than the word the row used to spend 64 DIP on.
var iconSaveDisk = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h11l3 3v13H5z"/><path d="M8 4v6h8V4"/><path d="M8 20v-5h8v5"/></svg>`))

// softField is an input that reads as text until the pointer is on it: no
// border and no background at rest, a hairline on hover, the accent on focus.
// Only the summary row uses it — a table cell has to show that it can be
// edited, so kvField draws its outline at rest.
func softField(c *ui.Context, value *string, label, placeholder string, size, grow float32) ui.Element {
	in := ui.TextInput(c, value).Label(label).Placeholder(placeholder).
		FontSize(size).Height(26).Padding(2, 8).
		Background(ui.Transparent).Border(1, ui.Transparent).
		MinWidth(0)
	if grow > 0 {
		in = in.Grow(grow)
	}
	return in
}

const savedAtWidth float32 = 84 // 右端「已保存 15:04」的固定占位，避免文字出现时概述宽度跳动

// requestTitle draws the request header on one row: the name and the summary
// sit side by side, the summary filling the rest, and the last save time holds
// a fixed slot on the right. The request's file path is not shown here — the
// tree already shows where the request lives.
func (a *app) requestTitle(c *ui.Context, tab *tab) {
	if tab.Req == nil {
		return
	}
	t := c.Theme()
	rowW := a.requestPaneWidth(c, tab)
	// 宽度沿用原字号 16.25 / 加粗的测量值，使标题框宽与概述间距保持不变（只改
	// 标题的渲染字号 14.625、取消加粗，属于纯样式调整）。最宽不超过可用宽度 1/3；
	// 概述字号不变、用弱色压暗，占满剩余空间，间距约为标题宽度的 10%。
	nameW, _ := c.MeasureText(0, ui.Span{Text: tab.Req.Name, Size: 16.25, Weight: 700})
	avail := rowW - savedAtWidth - 8
	nameW = min(nameW+16, max(avail/3, 24)) // 16 = 输入框左右 padding；至少 24，至多可用宽度 1/3
	gap := min(max(nameW*0.10, 6), 24)
	ui.Row(c).Gap(gap).Padding(0, 2).AlignItems(ui.Center).Children(func() {
		// 两者都是可编辑输入框，过长时框内裁剪；不再挂 Tooltip 显示全文。
		name := softField(c, &tab.Req.Name, T("请求名称"), T("请求名称"), 14.625, 0).
			Width(nameW)
		if name.Changed() {
			tab.Dirty = true
		}
		summary := softField(c, &tab.Req.Summary, T("请求概述"), T("添加概要…"), 11, 1).TextColor(t.TextMuted)
		if summary.Changed() {
			tab.Dirty = true
		}
		// 空串也占位：保存时间从无到有时概述宽度不变。
		saved := ""
		if !a.lastSaved.IsZero() {
			saved = T("已保存 ") + a.lastSaved.Format("15:04")
		}
		ui.Text(c, saved).FontSize(11).Font("monospace").TextColor(t.TextMuted).
			Width(savedAtWidth).Shrink(0).SingleLine().Tooltip(saved)
	})
}

// requestSectionHasContent says whether a segment gets the 5 DIP dot: only the
// segments that can be empty in a meaningful way have one. 认证/变量/脚本/断言
// and 设置 have no "filled or empty" state, so no dot.
func requestSectionHasContent(tab *tab, i int) bool {
	if tab == nil || tab.Req == nil {
		return false
	}
	r := tab.Req
	switch i {
	case 0:
		return len(r.Params) > 0
	case 1:
		return strings.TrimSpace(r.BodyRaw) != "" || len(r.BodyForm) > 0
	case 2:
		return len(r.Headers) > 0
	case 4:
		return r.RespDoc != nil && (len(r.RespDoc.Params) > 0 || strings.TrimSpace(r.RespDoc.Sample) != "")
	case 8:
		return strings.TrimSpace(r.Docs) != ""
	}
	return false
}

// requestSectionTabs draws the segments itself: ui.Tabs brings its own height
// and no underline, and the design asks for a 34 DIP tab with a 2 DIP accent
// rule under the chosen one.
//
// The rows are split by hand rather than with ui.Row.Wrap: a vertical parent
// measures a wrapping row's height before it knows the row's width, so the row
// is measured as one line and its second line is drawn outside the height the
// parent reserved — the 800x520 screenshot showed the last two segments cut in
// half. Measuring the labels here keeps the height honest at every pane width.
func requestSectionTabs(c *ui.Context, tab *tab, paneW float32) {
	t := c.Theme()
	rows := requestSectionRows(c, tab, paneW)
	// Shrink(0): when the pane is short the scroll below must give up its room
	// first, not the tab row — a squeezed tab row cuts its second line in half,
	// which is what 800x520 showed. The rule under the segments belongs to the
	// last row, as it did to the single row before.
	ui.Column(c).Shrink(0).Children(func() {
		for ri, row := range rows {
			r := ui.Row(c).Gap(2).Padding(0, 12).Height(appTabHeight)
			if ri == len(rows)-1 {
				r = r.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			r.Children(func() {
				for _, i := range row {
					requestSectionTab(c, tab, i)
				}
			})
		}
	})
}

// requestSectionTab draws one segment of the tab row.
func requestSectionTab(c *ui.Context, tab *tab, i int) {
	label := requestSectionLabels()[i]
	sectionTab(c, sectionTabOpts{
		label: label, a11y: T("请求分段：") + label,
		selected: tab.Section == i, dotted: requestSectionHasContent(tab, i),
		onPick: func() { tab.Section = i },
	})
}

// requestSectionRows packs the segments into as many rows as the pane holds.
// A pane width of 0 means "not known yet" (the first frame, or a test without a
// window): everything goes on one row, which is what the old Wrap did.
func requestSectionRows(c *ui.Context, tab *tab, paneW float32) [][]int {
	labels := requestSectionLabels()
	all := make([]int, len(labels))
	for i := range labels {
		all[i] = i
	}
	if paneW <= 0 {
		return [][]int{all}
	}
	// The pane column pads 14 DIP a side, this row 12.
	avail := paneW - 28 - 24
	if avail < 120 {
		return [][]int{all}
	}
	var rows [][]int
	var cur []int
	used := float32(0)
	for _, i := range all {
		w := requestSectionTabWidth(c, tab, i)
		if len(cur) > 0 && used+w > avail {
			rows = append(rows, cur)
			cur, used = nil, 0
		}
		cur = append(cur, i)
		used += w
	}
	return append(rows, cur)
}

// requestSectionTabWidth is the DIP width one segment takes: its label in the
// bold face the chosen one uses (the wider of the two), the 5 DIP dot with its
// 4 DIP gap when the segment has one, 6 DIP of padding a side, and the 2 DIP
// gap to the next.
func requestSectionTabWidth(c *ui.Context, tab *tab, i int) float32 {
	w, _ := c.MeasureText(0, ui.Span{Text: requestSectionLabels()[i], Size: 12, Weight: 700})
	w += 12 + 2
	if requestSectionHasContent(tab, i) {
		w += 5 + 4
	}
	// MeasureText comes out about 6% narrower than the labels draw (the bold
	// face and the CJK fallback), and a row that overflows is clipped rather
	// than wrapped: 10% of headroom keeps the last segment on the line it fits.
	return w * 1.1
}

// requestPaneWidth is the width the request pane gets, so the segment row knows
// where to break. It mirrors workspace: the tree and its rule come off the
// window, then the split ratio — and the panes stack, giving the request the
// whole width, both when the window is narrow and when the split is vertical.
// isHTTPRequest reports whether the tab uses the shared full-width request
// header and the section-content/response split. gRPC and stream tabs keep
// their own editor layout.
func isHTTPRequest(tb *tab) bool {
	if tb == nil || tb.Req == nil {
		return false
	}
	return tb.Req.Kind != "grpc" && tb.Req.Kind != "sse" && tb.Req.Kind != "websocket"
}

func (a *app) requestPaneWidth(c *ui.Context, tb *tab) float32 {
	winW, _ := c.Size()
	if winW <= 0 {
		return 0
	}
	body := winW - a.sidebarWidth - 1
	if isHTTPRequest(tb) {
		// The HTTP header is always full width; only its 14-DIP side padding
		// comes off before the segment row decides where to wrap.
		return body - 28
	}
	if winW < appNarrowWidth || tb.splitVertical {
		return body
	}
	pct := tb.panePercent
	if !tb.splitSet || pct <= 0 {
		pct = a.panePercent
	}
	if pct <= 0 {
		pct = 54
	}
	return body * pct / 100
}

// syncURLAndParams 让地址栏与参数表互相跟随。
//
// 方向由「谁最后改的」决定：参数指纹变了就是参数表在动，写回 URL；否则 URL 的
// query 变了就是地址栏在动，重算参数表。两边的指纹都在同步后重算，所以不会来回触发。
//
// 「地址栏本来就没有 query」是一个要保护的情况：文件里参数表与 URL 分开保存，
// 打开一个 URL 无 query 的旧请求、再去改它的路径时，不能把参数表清空 ——
// 只有「上一次 URL 有 query、这一次没有」才当成用户删掉了参数。
func (a *app) syncURLAndParams(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	urlSig := urlQuerySignature(tab.Req.URL)
	paramsSig := paramsSignature(tab.Req.Params)
	if !tab.syncSeeded {
		tab.syncSeeded = true
		tab.urlSig, tab.paramsSig = urlSig, paramsSig
		// 参数表为空而 URL 带 query：先把 URL 的 query 导进来，让参数表成为
		// 完整镜像。否则之后往空表里加一行，参数→URL 会只写这一行，
		// 把原有的 query 冲掉。URL 不动，所以这一步没有副作用。
		if len(tab.Req.Params) == 0 && urlSig != "" {
			if err := syncURLToParams(tab.Req); err == nil {
				tab.paramsSig = paramsSignature(tab.Req.Params)
			}
		}
		return
	}
	switch {
	case paramsSig != tab.paramsSig:
		tab.paramsSig = paramsSig
		if err := syncParamsToURL(tab.Req); err != nil {
			a.setStatus(err.Error(), true)
			tab.urlSig = urlQuerySignature(tab.Req.URL)
			return
		}
		tab.urlSig = urlQuerySignature(tab.Req.URL)
		tab.Dirty = true
	case urlSig != tab.urlSig:
		had := tab.urlSig != ""
		tab.urlSig = urlSig
		if urlSig == "" && !had {
			// 地址栏一直都没有 query：说明参数表另有来源，别动它。
			return
		}
		descs := map[string]string{}
		for _, row := range tab.Req.Params {
			if row.Description != "" {
				descs[row.Name] = row.Description
			}
		}
		if err := syncURLToParams(tab.Req); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		for i := range tab.Req.Params {
			if d, ok := descs[tab.Req.Params[i].Name]; ok {
				tab.Req.Params[i].Description = d
			}
		}
		tab.paramsSig = paramsSignature(tab.Req.Params)
		tab.Dirty = true
	}
}

// urlQuerySignature 是 URL 里 query 部分（已排序）的指纹；没有 query 时为空串。
func urlQuerySignature(raw string) string {
	return querySignature(rawQueryOf(raw))
}

// paramsSignature 只包含「会进 URL」的部分（启用的、有名字的行），
// 所以改说明文字或停用某行不会白白重写地址。
func paramsSignature(rows []KV) string {
	var b strings.Builder
	for _, row := range rows {
		if !row.Enabled || row.Name == "" {
			continue
		}
		b.WriteString(row.Name)
		b.WriteByte('=')
		b.WriteString(row.Value)
		b.WriteByte('&')
	}
	return b.String()
}

func (a *app) requestPane(c *ui.Context, tab *tab) {
	a.syncURLAndParams(tab)
	if tab.serverDeleted {
		a.serverDeletedBanner(c, tab)
	}
	a.requestTitle(c, tab)
	if tab.Req.Kind == "grpc" {
		a.grpcRequestPane(c, tab)
		return
	}
	if tab.Req.Kind == "sse" || tab.Req.Kind == "websocket" {
		a.streamRequestPane(c, tab)
		return
	}
	a.httpRequestHead(c, tab)
	a.httpRequestSection(c, tab)
}

// httpRequestHead is the full-width half of an HTTP tab: title, URL, variable
// chips and section tabs. The request/response split starts below it, so the
// URL and tabs stay readable across the whole workspace in both layouts.
func (a *app) httpRequestHead(c *ui.Context, tab *tab) {
	t := c.Theme()
	a.syncURLAndParams(tab)
	if tab.serverDeleted {
		a.serverDeletedBanner(c, tab)
	}
	a.requestTitle(c, tab)
	// The URL shrinks and the buttons keep their size, as the design has it: a
	// wrapping row would let flexbox squeeze the URL down to its first token.
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 2).Children(func() {
		method := tab.Req.Method
		ui.Select(c, &method, methods).Height(appControlHeight).Width(88).Label(T("请求方法"))
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
		a.urlInput(c, tab)
		// 保存 → ⋯ → 发送, as the design orders them: the disk is an icon so
		// the row keeps its width for the URL.
		dirty := tab.Dirty
		saveColor, saveBg, saveBorder := t.TextMuted, t.Surface, t.Border
		if dirty {
			saveColor, saveBg, saveBorder = t.AccentText, t.Accent, t.Accent
		}
		save := ui.ButtonBase(c).Label(T("保存")).Tooltip(T("保存")).Width(appControlHeight).Height(appControlHeight).
			Padding(4).Radius(t.Radius).Background(saveBg).Border(1, saveBorder).Shrink(0)
		if !dirty && save.Hovered() {
			save.Background(t.SurfaceHover)
		}
		save.Children(func() {
			ui.Icon(c, iconSaveDisk).FontSize(13).TextColor(saveColor)
		})
		if save.Clicked() {
			a.saveActive()
		}
		more := ui.ButtonBase(c).Label(T("请求更多")).Width(30).Height(30).Radius(appControlRadius).
			Justify(ui.Center).AlignItems(ui.Center).Border(1, t.Border).Shrink(0)
		more.Children(func() {
			col := t.TextMuted
			if more.Hovered() {
				col = t.Text
			}
			ui.Icon(c, iconMore).FontSize(13).TextColor(col)
		})
		more.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(T("导入 CURL")).Chosen() {
				a.curlOpen, a.curlText = true, ""
			}
			if m.Item(T("导出 CURL")).Chosen() {
				a.openCodeGen(tab)
			}
			if m.Item(T("代码生成")).Chosen() {
				a.openCodeGen(tab)
			}
			if m.Item(T("格式化 URL")).Chosen() {
				a.formatRequestURL(tab)
			}
		})
		sendLabel := T("发送")
		if tab.Sending {
			sendLabel = T("发送中…")
			ui.Spinner(c).Width(16)
		}
		if ui.PrimaryButton(c, sendLabel).Height(appControlHeight).Label(T("发送")).Disabled(tab.Sending).Clicked() {
			a.send()
		}
	})
	requestSectionTabs(c, tab, a.requestPaneWidth(c, tab))
}

// httpRequestSection is the selected request section (params, body, headers…)
// without any of the header chrome above it.
func (a *app) httpRequestSection(c *ui.Context, tab *tab) {
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(8, 2).Children(func() {
		switch tab.Section {
		case 0:
			a.paramsPane(c, tab)
		case 1:
			a.bodyEditor(c, tab)
		case 2:
			a.headersPane(c, tab)
		case 3:
			a.authEditor(c, tab)
		case 4:
			a.responseFieldsPane(c, tab)
		case 5:
			a.varsPane(c, tab)
		case 6:
			a.scriptPane(c, tab)
		case 7:
			a.assertEditor(c, tab)
		case 8:
			a.requestDocs(c, tab)
		case 9:
			a.requestSettingsPane(c, tab)
		}
	})
}

// urlInput is the experimental URL field. With highlighting on it uses a
// small code editor so {{var}} stays colored while the text remains fully
// editable; the toggle falls back to the original plain text input.
func (a *app) urlInput(c *ui.Context, tab *tab) {
	if !a.urlHighlight {
		in := singleLineInput(c, &tab.Req.URL).Placeholder("https://api.example.com/users").Grow(1).Shrink(0).MinWidth(200).
			Font("monospace").FontSize(12).Label(T("请求地址"))
		if in.Changed() || in.Submitted() {
			tab.Dirty = true
			if in.Submitted() {
				a.send()
			}
		}
		return
	}
	if tab.URLHL == nil {
		tab.URLHL = newURLHighlight(tab.Req.URL)
	}
	h := tab.URLHL
	if a.lineNumbers {
		h.state.LineNumbers = editor.LineNumbersOn
	} else {
		h.state.LineNumbers = editor.LineNumbersOff
	}
	h.sync(tab)
	h.applyLanguage(a, tab)
	h.state.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
			h.sync(tab)
			a.send()
			return true
		}
		return false
	}
	h.state.OnHover = func(r editor.HoverRequest) { h.showVarHover(a, tab, r) }
	h.state.OnCompletion = func(r editor.CompletionRequest) { h.showCompletions(a, tab, r) }
	h.applyTheme(c, a, tab)
	t := c.Theme()
	// 高度靠对称 padding 撑出（与 singleLineInput 同法）：给 Box 写死 Height 会让
	// 内嵌 editor 的文字贴顶，墨迹实测偏 -5.6 DIP。
	ui.Box(c).Grow(1).MinWidth(0).Padding(appControlPadY, appControlPadX).Background(t.Surface).Radius(appControlRadius).Label(T("请求地址行")).Children(func() {
		editor.View(c, h.state).Grow(1).FillWidth()
	})
}

// formatRequestURL tidies the URL in place: it trims the ends and the spaces
// inside, adds a scheme when the text looks like a bare host, and pushes
// {{variables}} through untouched.
func (a *app) formatRequestURL(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	out, changed := formatURL(tab.Req.URL)
	if !changed {
		a.setStatus(T("URL 已是规范形式"), false)
		return
	}
	prev := tab.Req.Clone()
	tab.Req.URL = out
	tab.Dirty = true
	if tab.URLHL != nil {
		tab.URLHL.sync(tab)
	}
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化 URL（可撤销）"), false)
}

// requestVarNames lists {{var}} references across the request, not just the
// URL: query/header rows, body, auth, assertions and scripts all participate.
func requestVarNames(tab *tab) []string {
	if tab == nil || tab.Req == nil {
		return nil
	}
	r := tab.Req
	var texts []string
	texts = append(texts, r.URL, r.BodyRaw, r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.ScriptPre, r.ScriptPost)
	for _, rows := range [][]KV{r.Params, r.Headers, r.Vars, r.BodyForm} {
		for _, row := range rows {
			texts = append(texts, row.Name, row.Value)
		}
	}
	for _, a := range r.Assertions {
		texts = append(texts, a.Name, a.Expr)
	}
	seen := map[string]bool{}
	var out []string
	for _, src := range texts {
		for _, m := range varPattern.FindAllStringSubmatch(src, -1) {
			name := strings.TrimSpace(m[1])
			if i := strings.IndexByte(name, ':'); i >= 0 {
				name = strings.TrimSpace(name[:i])
			}
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// urlCompletionItems lists request variables, environment variables and
// builtins whose names start with prefix. The editor inserts Insert after the
// already-typed {{, so the closing braces come with the completion.
func (a *app) urlCompletionItems(tab *tab, prefix string) []editor.Completion {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	seen := map[string]bool{}
	var out []editor.Completion
	add := func(name, detail string) {
		if name == "" || seen[name] || !strings.HasPrefix(strings.ToLower(name), prefix) {
			return
		}
		seen[name] = true
		out = append(out, editor.Completion{Label: name, Detail: detail, Insert: name + "}}", Kind: editor.CompletionVariable})
	}
	if tab != nil && tab.Req != nil {
		for _, v := range tab.Req.Vars {
			if v.Enabled {
				add(v.Name, "请求变量 = "+v.Value)
			}
		}
		for _, v := range tab.Req.FolderVars {
			if v.Enabled {
				add(v.Name, "分组变量 = "+v.Value)
			}
		}
		for _, v := range tab.Req.CollectionVars {
			if v.Enabled {
				add(v.Name, "集合变量 = "+v.Value)
			}
		}
	}
	if env := a.currentEnv(); env != nil {
		for _, v := range env.Vars {
			if v.Enabled {
				add(v.Name, "环境 "+env.Name+" = "+v.Value)
			}
		}
	}
	for _, name := range []string{"$uuid", "$timestamp", "$isoTimestamp", "$randomInt"} {
		add(name, "内置变量")
	}
	return out
}

// varSignature changes when any scope a URL variable can resolve in changes;
// the URL tokenizer uses it to rebuild invalid-variable colors.
func (a *app) varSignature(tab *tab) string {
	var b strings.Builder
	if env := a.currentEnv(); env != nil {
		b.WriteString(env.Name)
		for _, v := range env.Vars {
			if v.Enabled {
				b.WriteByte('\x00')
				b.WriteString(v.Name)
				b.WriteByte('=')
				b.WriteString(v.Value)
			}
		}
	}
	add := func(vars []KV) {
		for _, v := range vars {
			if v.Enabled {
				b.WriteByte('\x00')
				b.WriteString(v.Name)
				b.WriteByte('=')
				b.WriteString(v.Value)
			}
		}
	}
	if tab != nil && tab.Req != nil {
		add(tab.Req.Vars)
		add(tab.Req.FolderVars)
		add(tab.Req.CollectionVars)
	}
	if col := a.currentCollection(); col != nil {
		add(col.Globals)
	}
	return b.String()
}

func (a *app) varValueWithSource(tab *tab, name string) (string, bool, string) {
	if tab != nil && tab.Req != nil {
		if value, ok := requestVar(tab.Req.Vars, name); ok {
			return value, true, T("请求变量")
		}
		if value, ok := requestVar(tab.Req.FolderVars, name); ok {
			return value, true, T("分组变量")
		}
		if value, ok := requestVar(tab.Req.CollectionVars, name); ok {
			return value, true, T("集合变量")
		}
	}
	if env := a.currentEnv(); env != nil {
		if value, ok := env.Value(name); ok {
			return value, true, T("环境 ") + env.Name
		}
	}
	if col := a.currentCollection(); col != nil {
		if value, ok := a.globalValue(col, name); ok {
			return value, true, T("全局变量")
		}
	}
	return "", false, T("未定义")
}

func (a *app) varValue(tab *tab, name string) (string, bool) {
	value, ok, _ := a.varValueWithSource(tab, name)
	return value, ok
}

// pickUploadFile is a variable so headless tests can answer without a dialog.
var pickUploadFile = func() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: T("选择上传文件"), Multiple: true})
}

// pickUploadPath opens the file chooser and writes the chosen path back into
// the row. The dialog is modal, so running it inside the click handler is the
// same behaviour the user gets from any native file picker.
func pickUploadPath(c *ui.Context, value *string, tab *tab) {
	paths, err := pickUploadFile()
	if err != nil || len(paths) == 0 {
		return
	}
	*value = paths[0]
	tab.Dirty = true
	if c != nil {
		c.Invalidate()
	}
}
