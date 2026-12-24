package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func respSectionLabels() []string {
	return []string{T("正文"), T("响应头"), T("Cookie"), T("断言")}
}

func (a *app) responsePane(tab *tab) {
	// The 原文 switch's watch lives here, outside the pane's DynamicOn: a raw
	// change rebuilds the pane, and a watch inside it would be disposed with
	// the old pane before it carried the choice into the tab's field. A value
	// set through the setter (a test, a rebuild) equals the field and is skipped.
	rawSig := tab.rawSignal()
	watchAfterChange(rawSig.Get, func() bool { return tab.Raw }, tab.setRaw)
	// The find query's watch lives here for the same reason: the pane's key
	// includes the query's length, so typing rebuilds the strip; a watch inside
	// the strip would be disposed before it carried the query into a.findText,
	// which the strip's matches and the count read.
	findSig := a.findTextSignal()
	watchAfterChange(findSig.Get, func() string { return a.findText }, a.setFindText)
	// The scope picker's watch sits here too: the pane's key includes the
	// scope, so the strip that picks it is rebuilt with the pane. Picking one
	// shows the headers segment when the search looks at them alone; the
	// setter only writes the signal, so the move happens once.
	watchEveryChange(a.findScope.Get, func(k string) { a.findScopeChanged(k) })
	// The pane is rebuilt when what it shows changes: the send starting or
	// arriving, an example or a history entry picked, a format toggle. Those
	// live in plain fields on the tab, so the pane's own revision says when.
	ui.DynamicOn(func() [8]int {
		// The search bar and the find list are part of what the pane draws, so
		// whether a search is on, what it looks for and the options that decide
		// the matches are part of the key. Which hit is current is not:
		// rebuilding the pane for it would make the strip's own field again and
		// take the caret away while stepping.
		return [8]int{
			tab.respSignal().Get(), tab.respSectionSignal().Get(), boolInt(tab.rawSignal().Get()),
			boolInt(a.findOpenSignal().Get()), len(a.findTextSignal().Get()),
			boolInt(a.findCase.Get()), boolInt(a.findRegex.Get()), a.findScopeIndex(),
		}
	}, func([8]int) {
		a.responsePaneBody(tab)
	})
}

func (a *app) responsePaneBody(tab *tab) {
	// Wrap, not a plain row: at the minimum window width the title, the type
	// picker and three buttons do not fit on one line, and a row without wrap
	// draws them past the window edge instead of moving them down.
	//
	// The status and buttons live in their own row that grows to the end. A
	// spacer here instead would absorb the leftover width, so the wrapping row
	// would always think everything fits and squeeze the buttons to "…".
	c := ui.Current()
	sec := tab.respSectionSignal().Peek()
	a.responseStatusRow(tab)
	if tab.Sending {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Spinner()
			ui.Text(T("请求中…")).Style(style.TextColor(style.Palette.TextMuted))
			controlButton(T("停止"), T("停止请求")).OnClick(func() {
				if tab.sendCancel != nil {
					tab.sendCancel()
					a.setStatus(T("已停止请求"), false)
				}
			})
		})
		streamEventsView(tab)
		return
	}
	if tab.Res == nil {
		if len(tab.StreamEvents) > 0 {
			streamEventsView(tab)
			return
		}
		emptyState(T("尚未发送"), T("点地址栏右侧「发送」，或按 Ctrl/Cmd+Shift+Enter。"))
		return
	}
	res := tab.Res
	// Same underline row as the request page, at the same height: ui.Tabs drew
	// these three 41.8 DIP tall with no way to shrink them.
	tabs := respSectionLabels()
	ui.Row().Style(style.Gap(2), style.Padding(0, 12), style.Height(appTabHeight), style.Align(style.Center), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		for i, label := range tabs {
			i, label := i, label
			sectionTab(sectionTabOpts{
				label: label, a11y: T("响应分段：") + label,
				selected: func() bool { return tab.respSectionSignal().Get() == i },
				count:    a.respSectionCount(tab, i),
				onPick:   func() { tab.setRespSection(i) },
			})
		}
		ui.Spacer().Style(style.Grow(1))
		a.responseActionButtons(tab, res)
	})
	a.responseToolRow(tab, res)
	if res.Truncated {
		ui.Textf(T("响应超过 %s，已截断显示与复制；保存时也只写入截断内容。"), formatBytes(int(maxResponseBytes()))).
			Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
	}
	streamEventsView(tab)
	// Searching needs the flat, colored body, which a large response should not
	// pay for unless the find bar is actually in use.
	ui.Show(func() bool {
		a.findOpenSignal().Get()
		return a.findOpen
	}, func() { a.findBar() })
	var matches [][2]int
	current := 0
	if a.findOpen || a.findText != "" {
		searchText := a.responseSearchText()
		matches = findMatches(searchText, a.findText, a.findCase.Peek(), a.findRegex.Peek())
		current = a.findIndex
	}
	if len(matches) == 0 {
		current = 0
	} else if current >= len(matches) {
		current = len(matches) - 1
	}
	// The tree view is JSON's default and has its own scroll/list, so it sits
	// outside the shared Scroll: the body's outer Scroll would measure every
	// row, and a 400KB body has tens of thousands.
	if sec == 0 && res.Err == nil && !res.Binary && !responseLooksBinary(res) &&
		!tab.Raw && !(a.findOpen && a.findText != "") {
		body := res.Body
		if tab.formattedBody != "" && tab.formattedSrc == res.Body {
			body = tab.formattedBody
		}
		if strings.TrimSpace(body) != "" {
			if tab.jsonTree.ensure(body) {
				tab.jsonTree.view(0)
				return
			}
		}
	}
	// While the find bar is open the flat body is drawn as a virtualized line
	// list: a single RichText over 400KB of syntax spans made the shared text
	// layout walk every span for every line, freezing each keystroke.
	if sec == 0 && a.findOpen && res.Err == nil &&
		!res.Binary && !responseLooksBinary(res) {
		body := res.Body
		if tab.formattedBody != "" && tab.formattedSrc == res.Body {
			body = tab.formattedBody
		}
		if strings.TrimSpace(body) != "" {
			text := body
			var spans []ui.Span
			styled := false
			if !tab.Raw {
				if doc, ok := tab.jsonTokens(body); ok {
					text = doc.Text
					spans = doc.Spans(ui.Untrack(c.Theme).Dark)
					styled = true
				} else if xdoc, ok := tab.xmlTokens(body); ok {
					text = xdoc.Text
					spans = xdoc.Spans(ui.Untrack(c.Theme).Dark)
					styled = true
				}
			}
			a.findVirtualView(tab, text, ui.Untrack(c.Theme).Dark, spans, matches, current, styled)
			return
		}
	}
	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background), style.Radius(8), style.Padding(10)).Children(func() {
		// The response body follows the chosen segment: headers, cookies and
		// assertions are different elements, so the block is made again when the
		// segment changes.
		ui.Dynamic(func() {
			switch tab.respSectionSignal().Get() {
			case 0:
				if res.Err != nil {
					ui.Text(res.Err.Error()).Style(style.TextColor(style.Palette.Danger)).Selectable()
					return
				}
				if res.Binary || responseLooksBinary(res) {
					ui.Column().Style(style.Gap(8), style.Padding(12)).Children(func() {
						ui.Text(T("文件类响应")).Style(style.FontWeight(style.Bold))
						ui.Textf("%s · %s", res.ContentType, formatBytes(res.Size)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						if res.Truncated {
							ui.Textf(T("内容超过 %s，已截断；保存文件不完整。"), formatBytes(int(maxResponseBytes()))).
								Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
						}
						ui.Text(T("以 base64 预览前 4 KB：")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						// 保存响应… lives in the status row's ⋯ menu now; the inline
						// copy drew as a full-width bar and offered the same action twice.
						ui.Text(base64Preview(res.Body, 4096)).Style(style.Font("monospace"), style.FontSize(11)).Selectable()
					})
					return
				}
				body := res.Body
				if tab.formattedBody != "" && tab.formattedSrc == res.Body {
					body = tab.formattedBody
				}
				if strings.TrimSpace(body) == "" {
					ui.Text(T("响应体为空")).Style(style.TextColor(style.Palette.TextMuted))
					return
				}
				var doc *jsonDoc
				var highlighted bool
				if !tab.Raw {
					doc, highlighted = tab.jsonTokens(body)
				}
				text := body
				if highlighted {
					text = doc.Text
				}
				if highlighted {
					spans := doc.Spans(c.Theme().Dark)
					if a.findOpen && a.findScopeIndex() == 0 && len(matches) > 0 && current < len(matches) {
						ls, le := lineRangeAt(text, matches[current][0])
						spans = tintLine(spans, ls, le, style.Palette.Accent.Alpha(0.10))
					}
					a.codeWithGutter(text, func() {
						ui.Spans(spans).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
					})
					return
				}
				if !tab.Raw {
					if xdoc, ok := tab.xmlTokens(body); ok {
						xspans := xdoc.Spans(c.Theme().Dark)
						if a.findOpen && a.findScopeIndex() == 0 && len(matches) > 0 && current < len(matches) {
							ls, le := lineRangeAt(xdoc.Text, matches[current][0])
							xspans = tintLine(xspans, ls, le, style.Palette.Accent.Alpha(0.10))
						}
						a.codeWithGutter(xdoc.Text, func() {
							ui.Spans(xspans).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
						})
						return
					}
				}
				if len(matches) > 0 {
					a.codeWithGutter(body, func() {
						ui.Spans(highlightRanges(body, matches, current, style.Palette.Accent, style.Palette.Text)).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
					})
					return
				}
				a.codeWithGutter(body, func() {
					ui.Text(body).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
				})
			case 1:
				respKVTable(res.Headers, func() {
					mygo.Clipboard.WriteText(copyHeaders(res.Headers))
					a.setStatus(T("已复制响应头"), false)
				})
				// gRPC splits metadata into headers (sent before the body) and
				// trailers (sent at the end); showing both is what makes a failed
				// call diagnosable, since servers put the reason in trailers.
				if len(res.RespHeaders) > 0 {
					ui.Text(T("gRPC 响应头")).Style(style.FontSize(11), style.FontWeight(style.Bold), style.Padding(4, 0, 4, 0))
					respKVTable(res.RespHeaders, nil)
				}
				if len(res.Trailers) > 0 {
					ui.Text("gRPC Trailer").Style(style.FontSize(11), style.FontWeight(style.Bold), style.Padding(4, 0, 4, 0))
					respKVTable(res.Trailers, nil)
				}
			case 2:
				a.cookieTable()
			case 3:
				assertTable(res)
			}
		})
	})
}

func responseLooksBinary(r *result) bool {
	if r == nil {
		return false
	}
	disp := ""
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Content-Disposition") {
			disp = strings.ToLower(h.Value)
		}
	}
	if strings.Contains(disp, "attachment") {
		return true
	}
	media := strings.ToLower(strings.TrimSpace(strings.Split(r.ContentType, ";")[0]))
	if media == "" {
		return false
	}
	if strings.HasPrefix(media, "text/") {
		return false
	}
	switch media {
	case "application/json", "application/xml", "application/javascript", "application/x-www-form-urlencoded", "application/problem+json":
		return false
	}
	return true
}

// toggleResponseFormat indents the response body for reading and switches
// back to the wire text on the second click. The formatted copy is keyed by
// the body it came from, so a new response silently drops it.
func (a *app) toggleResponseFormat(tab *tab) {
	if tab == nil || tab.Res == nil {
		return
	}
	if tab.formattedBody != "" && tab.formattedSrc == tab.Res.Body {
		tab.formattedBody, tab.formattedSrc, tab.formattedKind = "", "", ""
		a.setStatus(T("已还原响应原文"), false)
		return
	}
	kind := sniffBodyKind(tab.Res.ContentType, tab.Res.Body)
	if kind == "" {
		a.setStatus(T("无法判断响应格式，只支持 JSON / XML 格式化"), true)
		return
	}
	out, err := formatBody(tab.Res.Body, kind)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	tab.formattedBody, tab.formattedSrc, tab.formattedKind = out, tab.Res.Body, kind
	a.setStatus(T("已格式化响应（")+strings.ToUpper(kind)+T("），再点一次还原"), false)
}

// base64Preview trims the base64 text to limit bytes for display.
func base64Preview(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

func (a *app) saveResponse(r *result) {
	if r == nil {
		return
	}
	name := responseFilename(r)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: name})
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if path == "" {
		return
	}
	if err := saveResponseTo(r, path); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus(T("已保存响应 ")+filepath.Base(path), false)
}

// saveResponseTo writes the response bytes as received. Split from saveResponse
// so a test can cover the bytes and the file name without the save dialog
// (mygo.Dialog.Save cannot be driven headlessly).
func saveResponseTo(r *result, path string) error {
	if r == nil {
		return errors.New(T("没有可保存的响应"))
	}
	data := r.Raw
	if data == nil {
		data = []byte(r.Body)
	}
	return os.WriteFile(path, data, 0o644)
}

func responseFilename(r *result) string {
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Content-Disposition") {
			for _, part := range strings.Split(h.Value, ";") {
				part = strings.TrimSpace(part)
				if strings.HasPrefix(strings.ToLower(part), "filename=") {
					name := strings.Trim(strings.TrimSpace(part[len("filename="):]), `"'`)
					if name != "" {
						return filepath.Base(name)
					}
				}
			}
		}
	}
	return "response.bin"
}

// deriveFieldsFromResponse rebuilds the request's documented response field
// table (respdoc.params) from the current response body. It is a deliberate
// overwrite: the response is the source of truth here, and the action is
// undoable like any other edit.
func (a *app) deriveFieldsFromResponse(tab *tab) {
	if tab == nil || tab.Req == nil || tab.Res == nil {
		return
	}
	if tab.Res.Binary {
		a.setStatus(T("二进制响应没有字段结构"), true)
		return
	}
	body := tab.Res.Body
	if tab.formattedBody != "" && tab.formattedSrc == tab.Res.Body {
		body = tab.formattedBody
	}
	derived, err := fields.Derive(body)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if len(derived) == 0 {
		a.setStatus(T("响应里没有可生成的字段"), true)
		return
	}
	if doc := tab.Req.RespDoc; doc != nil && len(doc.Params) > 0 && !a.prefs.NoOverwriteConfirm {
		a.confirmOverwrite(T("覆盖字段表格"),
			T("左侧「响应字段」的字段表格已有内容，继续会覆盖现有字段。确定要覆盖吗？"),
			func() { a.applyResponseFields(tab, derived) })
		return
	}
	a.applyResponseFields(tab, derived)
}

// applyResponseFields writes a derived field table into the response doc,
// marks the tab dirty and records an undo snapshot.
func (a *app) applyResponseFields(tab *tab, derived []Field) {
	if tab == nil || tab.Req == nil || len(derived) == 0 {
		return
	}
	prev := tab.Req.Clone()
	tab.Req.EnsureRespDoc().Params = respParamsOf(derived)
	tab.RespFieldsMode = 0
	tab.ensureForms().ints.sync("resp-fields-mode", 0)
	tab.touchRows()
	tab.touchEditor()
	tab.setDirty(true)
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(fmt.Sprintf(T("已用响应生成 %d 个字段（覆盖原字段表，可撤销）"), len(derived)), false)
}

func removeExample(in []responseExample, uid string) []responseExample {
	out := in[:0]
	for _, ex := range in {
		if ex.UID != uid {
			out = append(out, ex)
		}
	}
	return out
}
