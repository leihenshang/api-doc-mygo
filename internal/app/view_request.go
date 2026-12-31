package app

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-doc-mygo/internal/model"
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

// iconSaveDisk is the save mark of the URL row: a disk, as the design draws it,
// rather than the word the row used to spend 64 DIP on.
var iconSaveDisk = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h11l3 3v13H5z"/><path d="M8 4v6h8V4"/><path d="M8 20v-5h8v5"/></svg>`))

// softField is an input that reads as text until the pointer is on it: no
// border and no background at rest, a hairline on hover, the accent on focus.
// Only the summary row uses it — a table cell has to show that it can be
// edited, so kvField draws its outline at rest. It binds the tab's persistent
// field signal (see form_cells.go) rather than seeding a new one per build.
func softField(f *formCells, key, cur string, set func(string), label, placeholder string, size, grow float32) ui.Element {
	in := f.input(key, cur, set).Placeholder(placeholder).Label(label).
		Style(s.FontSize(size), s.Height(26), s.Padding(2, 8), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent), s.MinWidth(0))
	if grow > 0 {
		in.Style(s.Grow(grow))
	}
	return in.Element
}

const savedAtWidth float32 = 84 // 右端「已保存 15:04」的固定占位，避免文字出现时概述宽度跳动

// requestTitle draws the request header on one row: the name and the summary
// sit side by side, the summary filling the rest, and the last save time holds
// a fixed slot on the right. The request's file path is not shown here — the
// tree already shows where the request lives.
func (a *app) requestTitle(tab *tab) {
	c := ui.Current()
	if tab.Req == nil {
		return
	}

	rowW := a.requestPaneWidth(tab)
	// 宽度沿用原字号 16.25 / 加粗的测量值，使标题框宽与概述间距保持不变（只改
	// 标题的渲染字号 14.625、取消加粗，属于纯样式调整）。最宽不超过可用宽度 1/3；
	// 概述字号不变、用弱色压暗，占满剩余空间，间距约为标题宽度的 10%。
	nameW := c.ShapeText(tab.Req.Name, s.Of(s.FontSize(16.25), s.FontWeight(700)), 0).Width
	avail := rowW - savedAtWidth - appControlHeight - 16
	nameW = min(nameW+16, max(avail/3, 24)) // 16 = 输入框左右 padding；至少 24，至多可用宽度 1/3
	gap := min(max(nameW*0.10, 6), 24)
	ui.Row().Style(s.Gap(gap), s.Padding(0, 2), s.Align(s.Center)).Children(func() {
		// 两者都是可编辑输入框，过长时框内裁剪；不再挂 Tooltip 显示全文。
		f := tab.ensureForms()
		softField(f, "req-name", tab.Req.Name, func(v string) {
			tab.Req.Name = v
			tab.setDirty(true)
		}, T("请求名称"), T("请求名称"), 14.625, 0).
			Style(s.Width(nameW))
		softField(f, "req-summary", tab.Req.Summary, func(v string) {
			tab.Req.Summary = v
			tab.setDirty(true)
		}, T("请求概述"), T("添加概要…"), 11, 1).Style(s.TextColor(s.Palette.TextMuted))
		// 空串也占位：保存时间从无到有时概述宽度不变。
		saved := ""
		if !a.lastSaved.IsZero() {
			saved = T("已保存 ") + a.lastSaved.Format("15:04")
		}
		ui.Text(saved).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted), s.Width(savedAtWidth), s.NoShrink(true), s.SingleLine(true)).Tooltip(saved)
		// The edit-history clock moved into the ⋯ menu before 发送; the title row
		// keeps only the save icon.
		a.saveRequestButton(tab)
	})
}

// saveRequestButton is the request page's save control: an icon at the end of
// the title row. It turns accent-filled while the request has unsaved edits,
// and returns to the plain look after saving.
func (a *app) saveRequestButton(tab *tab) {
	ui.DynamicOn(tab.dirtySignal().Get, func(dirty bool) {
		fg, bg, border := s.Palette.TextMuted, s.Palette.Surface, s.Palette.Border
		hover := s.Palette.SurfaceHover
		if dirty {
			fg, bg, border = s.Palette.AccentText, s.Palette.Accent, s.Palette.Accent
			hover = s.Palette.AccentHover
		}
		b := ui.ButtonBase().Label(T("保存")).Tooltip(T("保存")).Style(
			s.Width(appControlHeight), s.Height(appControlHeight), s.Padding(0), s.Radius(appControlRadius),
			s.BorderWidth(1), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center),
			s.Background(bg), s.BorderColor(border), s.Hover(s.Background(hover)),
		)
		b.Children(func() {
			ui.Icon(iconSaveDisk).Style(s.FontSize(15), s.TextColor(fg))
		})
		b.OnClick(func() {
			a.saveActive()
		})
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
func requestSectionTabs(tab *tab, paneW float32) {
	rows := requestSectionRows(tab, paneW)
	// Shrink(0): when the pane is short the scroll below must give up its room
	// first, not the tab row — a squeezed tab row cuts its second line in half,
	// which is what 800x520 showed. The rule under the segments belongs to the
	// last row, as it did to the single row before.
	ui.Column().Style(s.NoShrink(true)).Children(func() {
		for ri, row := range rows {
			r := ui.Row().Style(s.Gap(2), s.Padding(0, 12), s.Height(appTabHeight))
			if ri == len(rows)-1 {
				r = r.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
			}
			r.Children(func() {
				for _, i := range row {
					requestSectionTab(tab, i)
				}
			})
		}
	})
}

// requestSectionTab draws one segment of the tab row.
func requestSectionTab(tab *tab, i int) {
	label := requestSectionLabels()[i]
	sectionTab(sectionTabOpts{
		label: label, a11y: T("请求分段：") + label,
		selected: func() bool { return tab.sectionSignal().Get() == i },
		dotted:   requestSectionHasContent(tab, i),
		onPick:   func() { tab.setSection(i) },
	})
}

// requestSectionRows packs the segments into as many rows as the pane holds.
// A pane width of 0 means "not known yet" (the first frame, or a test without a
// window): everything goes on one row, which is what the old Wrap did.
func requestSectionRows(tab *tab, paneW float32) [][]int {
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
		w := requestSectionTabWidth(tab, i)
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
func requestSectionTabWidth(tab *tab, i int) float32 {
	c := ui.Current()
	w := c.ShapeText(requestSectionLabels()[i], s.Of(s.FontSize(12), s.FontWeight(700)), 0).Width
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

func (a *app) requestPaneWidth(tb *tab) float32 {
	c := ui.Current()
	sz := c.Size().Peek()
	winW, _ := sz.Width, sz.Height
	if winW <= 0 {
		return 0
	}
	body := winW - a.sidebarWidth() - 1
	if isHTTPRequest(tb) {
		// The HTTP header is always full width; only its 14-DIP side padding
		// comes off before the segment row decides where to wrap.
		return body - 28
	}
	if winW < appNarrowWidth || tb.splitVertical {
		return body
	}
	pct := tb.panePercentValue()
	if !tb.splitSet || pct <= 0 {
		pct = a.panePercent()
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
		tab.setDirty(true)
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
		tab.setDirty(true)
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

func (a *app) requestPane(tab *tab) {
	a.syncURLAndParams(tab)
	if tab.serverDeleted {
		a.serverDeletedBanner(tab)
	}
	a.requestTitle(tab)
	if tab.Req.Kind == "grpc" {
		a.grpcRequestPane(tab)
		return
	}
	if tab.Req.Kind == "sse" || tab.Req.Kind == "websocket" {
		a.streamRequestPane(tab)
		return
	}
	a.httpRequestHead(tab)
	a.httpRequestSection(tab)
}

// httpRequestHead is the full-width half of an HTTP tab: title, URL, variable
// chips and section tabs. The request/response split starts below it, so the
// URL and tabs stay readable across the whole workspace in both layouts.
func (a *app) httpRequestHead(tab *tab) {
	a.syncURLAndParams(tab)
	if tab.serverDeleted {
		a.serverDeletedBanner(tab)
	}
	a.requestTitle(tab)
	// The URL shrinks and the buttons keep their size, as the design has it: a
	// wrapping row would let flexbox squeeze the URL down to its first token.
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 2)).Children(func() {
		// The picker binds the tab's persistent field signal and writes the
		// request's own field on change: the old shape compared a copy at
		// build time, so picking another method did nothing.
		tab.ensureForms().selectStr("req-method", tab.Req.Method, model.Methods, func(v string) {
			tab.Req.Method = v
			tab.setDirty(true)
			tab.touchEditor()
		}).Style(s.Height(appControlHeight), s.Width(88)).Label(T("请求方法"))
		a.urlInput(tab)
		// ⋯ → 发送, as the design orders them; 保存 sits at the end of the title
		// row. The edit-history clock lives in this menu, where every item has
		// an icon.
		a.requestMoreMenu(tab)
		sendLabel := T("发送")
		if tab.Sending {
			sendLabel = T("发送中…")
			ui.Spinner().Style(s.Width(16))
		}
		ui.PrimaryButton(sendLabel).Style(s.Height(appControlHeight)).Label(T("发送")).Disabled(tab.Sending).OnClick(func() {
			a.send()
		})
	})
	requestSectionTabs(tab, a.requestPaneWidth(tab))
}

// requestMoreMenu is the ⋯ button before 发送: the request-level actions, each
// with an icon. 编辑记录 (the old clock button in the title row) is first, then
// the cURL import/export, code generation and URL formatting.
func (a *app) requestMoreMenu(tab *tab) ui.Element {
	more := ui.ButtonBase().Label(T("请求更多")).Style(s.Width(appControlHeight), s.Height(appControlHeight), s.Radius(appControlRadius), s.Justify(s.Center), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.NoShrink(true))
	more.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
	})
	more.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(T("编辑记录")).Icon(menuIcon(iconClock)).OnClick(func() {
			if tab != nil && tab.Req != nil {
				a.openEditHistoryFor(tab.Req.ID)
			}
		})
		m.Item(T("导入 CURL")).Icon(menuIcon(iconPull)).OnClick(func() {
			a.curlOpen.Set(true)
			a.curlText = ""
		})
		m.Item(T("导出 CURL")).Icon(menuIcon(iconPush)).OnClick(func() {
			a.openCodeGen(tab)
		})
		m.Item(T("代码生成")).Icon(menuIcon(iconCode)).OnClick(func() {
			a.openCodeGen(tab)
		})
		m.Item(T("格式化 URL")).Icon(menuIcon(iconFormat)).OnClick(func() {
			a.formatRequestURL(tab)
		})
		m.Item(T("压力测试")).Icon(menuIcon(iconLoadtest)).OnClick(func() {
			a.openLoadtest(tab)
		})
	})
	return more
}

// httpRequestSection is the selected request section (params, body, headers…)
// without any of the header chrome above it.
func (a *app) httpRequestSection(tab *tab) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 2)).Children(func() {
		// The pane is rebuilt when another segment is picked: each one binds the
		// request fields it edits when it is made, so it has to be made again.
		ui.Dynamic(func() {
			// The body and response-sample editors draw a gutter when line
			// numbers are on; reading the signal here rebuilds the section
			// when the setting is ticked.
			a.lineNumbers.Get()
			switch tab.sectionSignal().Get() {
			case 0:
				a.paramsPane(tab)
			case 1:
				a.bodyEditor(tab)
			case 2:
				a.headersPane(tab)
			case 3:
				a.authEditor(tab)
			case 4:
				a.responseFieldsPane(tab)
			case 5:
				a.varsPane(tab)
			case 6:
				a.scriptPane(tab)
			case 7:
				a.assertEditor(tab)
			case 8:
				a.requestDocs(tab)
			case 9:
				a.requestSettingsPane(tab)
			}
		})
	})
}

// urlInput is the experimental URL field. With highlighting on it uses a
// small code editor so {{var}} stays colored while the text remains fully
// editable; the toggle falls back to the original plain text input.
func (a *app) urlInput(tab *tab) {
	if !a.urlHighlight {
		// The plain field binds the tab's persistent URL signal: a change
		// writes the request, and the usual URL/parameter sync picks it up.
		f := tab.ensureForms()
		in := f.input("req-url", tab.Req.URL, func(v string) {
			tab.Req.URL = v
			tab.setDirty(true)
		}).Placeholder("https://api.example.com/users").Style(s.Grow(1), s.NoShrink(true), s.MinWidth(200), s.Font("monospace"), s.FontSize(12)).Label(T("请求地址"))
		in.OnSubmit(func() {
			tab.setDirty(true)
			a.send()
		})
		return
	}
	if tab.URLHL == nil {
		tab.URLHL = newURLHighlight(tab.Req.URL)
	}
	h := tab.URLHL
	if a.lineNumbers.Peek() {
		h.state.LineNumbers = editor.LineNumbersOn
	} else {
		h.state.LineNumbers = editor.LineNumbersOff
	}
	h.sync(tab)
	h.applyLanguage(a, tab)
	// The editor owns the text while the user types; a URL set from elsewhere
	// (another tab action, a test, a load) reaches the buffer after the frame,
	// as it did when the whole view ran again every frame.

	h.state.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
			h.sync(tab)
			a.send()
			return true
		}
		return false
	}
	h.state.OnHover = func(r editor.HoverRequest) { h.showVarHover(a, tab, r) }
	h.state.OnCompletion = func(r editor.CompletionRequest) { h.showCompletions(a, tab, r) }
	h.applyTheme(a, tab)

	// 高度靠对称 padding 撑出：里面是自绘的 editor，不是 TextInput，beta.20 的
	// Height 居中不适用；给 Box 写死 Height 会让内嵌 editor 的文字贴顶，墨迹实测
	// 偏 -5.6 DIP。
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Padding(appControlPadY, appControlPadX), s.Background(s.Palette.Surface), s.Radius(appControlRadius)).Label(T("请求地址行")).Children(func() {
		editor.View(h.state).Style(s.Grow(1), s.Width(s.Fill))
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
	tab.setDirty(true)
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
				add(v.Name, "请求变量 = "+kvDisplayValue(v))
			}
		}
		for _, v := range tab.Req.FolderVars {
			if v.Enabled {
				add(v.Name, "分组变量 = "+kvDisplayValue(v))
			}
		}
		for _, v := range tab.Req.CollectionVars {
			if v.Enabled {
				add(v.Name, "集合变量 = "+kvDisplayValue(v))
			}
		}
	}
	if env := a.currentEnv(); env != nil {
		for i, v := range env.Vars {
			if v.Enabled {
				add(v.Name, "环境 "+env.Name+" = "+kvDisplayValue(KV{Secret: v.Secret, Value: env.DisplayValue(i)}))
			}
		}
	}
	for _, name := range []string{"$uuid", "$timestamp", "$isoTimestamp", "$randomInt"} {
		add(name, "内置变量")
	}
	return out
}

// kvDisplayValue masks a secret row's value for display lists (completion
// details). It keeps the masked marker for a non-empty value and an empty
// value stays empty.
func kvDisplayValue(v KV) string {
	if v.Secret {
		return envMaskedValue(v.Value)
	}
	return v.Value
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
	return b.String()
}

// varValueWithSource resolves the plain value shown in the hover card and
// completion list. Built-ins and `{{name:default}}` fallbacks resolve here the
// same way they do at send time, so a reference that the sender accepts is
// never shown as unmatched.
func (a *app) varValueWithSource(tab *tab, name string) (string, bool, string) {
	// `{{name:default}}` arrives with the whole expression trimmed by the
	// callers, but accept the colon form here too so the display matches the
	// resolver for every caller.
	if base, fallback, hasFallback := parseVarExpression(name); hasFallback {
		if value, ok, source := a.varValueWithSource(tab, base); ok {
			return value, true, source
		}
		return fallback, true, T("默认值")
	}
	if strings.HasPrefix(name, "$") {
		if v, ok := builtinVar(name); ok {
			return v, true, T("内置变量")
		}
		return "", false, T("未定义")
	}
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
			if env.IsSecret(name) {
				return envMaskedValue(value), true, T("环境 ") + env.Name
			}
			return value, true, T("环境 ") + env.Name
		}
	}
	// Non-$ aliases of the built-ins are honoured only when no normal scope
	// defines the name (the resolver's order).
	if v, ok := builtinVar(name); ok {
		return v, true, T("内置变量")
	}
	return "", false, T("未定义")
}

// envMaskedValue hides a secret's text in display-only contexts (hover,
// completion). It keeps the masked marker for a non-empty value and an empty
// value stays empty, matching varx.MaskedValueOf.
func envMaskedValue(value string) string {
	if value == "" {
		return ""
	}
	return "••••••"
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
func pickUploadPath(value *string, tab *tab) {
	paths, err := pickUploadFile()
	if err != nil || len(paths) == 0 {
		return
	}
	*value = paths[0]
	tab.setDirty(true)
}
