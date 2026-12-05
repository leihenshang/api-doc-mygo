package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func respSectionLabels() []string { return []string{T("正文"), T("响应头"), T("断言")} }

func (a *app) responsePane(c *ui.Context, tab *tab) {
	t := c.Theme()
	// Wrap, not a plain row: at the minimum window width the title, the type
	// picker and three buttons do not fit on one line, and a row without wrap
	// draws them past the window edge instead of moving them down.
	//
	// The status and buttons live in their own row that grows to the end. A
	// spacer here instead would absorb the leftover width, so the wrapping row
	// would always think everything fits and squeeze the buttons to "…".
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).PaddingY(2).Children(func() {
		ui.Text(c, T("响应")).Bold().Shrink(0)
		a.responseTypeBar(c, tab)
		ui.Row(c).Grow(1).Justify(ui.End).AlignItems(ui.Center).Gap(8).Children(func() {
			if tab.Res == nil {
				return
			}
			color := statusColor(tab.Res.Status, tab.Res.Err != nil, t.Danger, t.Success, t.Text)
			if tab.Res.Code != "" {
				ui.Badge(c, "gRPC "+tab.Res.Code).TextColor(color)
				ui.Text(c, tab.Res.Timing()).FontSize(12).TextColor(t.TextMuted)
			} else if tab.Res.Status > 0 {
				ui.Badge(c, fmt.Sprintf("%d %s", tab.Res.Status, tab.Res.StatusText)).TextColor(color)
				ui.Text(c, tab.Res.Timing()).FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, tab.Res.Summary()).FontSize(12).TextColor(color)
			}
			if controlButton(c, T("复制"), T("复制响应正文")).MinWidth(64).Shrink(0).Clicked() {
				if tab.Res.Binary {
					mygo.Clipboard.WriteText(tab.Res.Body)
					a.setStatus(T("已复制二进制正文（base64）"), false)
				} else {
					mygo.Clipboard.WriteText(tab.Res.Body)
					if tab.Res.Truncated {
						a.setStatus(T("已复制截断正文（超过 ")+formatBytes(int(maxResponseBytes()))+"）", false)
					} else {
						a.setStatus(T("已复制响应正文"), false)
					}
				}
			}
			if controlButton(c, T("查找"), T("查找响应")).MinWidth(64).Shrink(0).Clicked() {
				a.findOpen = true
			}
			if !tab.Res.Binary && strings.TrimSpace(tab.Res.Body) != "" {
				label := T("格式化")
				if tab.formattedBody != "" && tab.formattedSrc == tab.Res.Body {
					label = T("还原")
				}
				if controlButton(c, label, T("格式化响应正文")).MinWidth(64).Shrink(0).Clicked() {
					a.toggleResponseFormat(tab)
				}
			}
		})
	})
	if tab.Sending {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, T("请求中…")).TextColor(t.TextMuted)
			if controlButton(c, T("停止"), T("停止请求")).Clicked() && tab.sendCancel != nil {
				tab.sendCancel()
				a.setStatus(T("已停止请求"), false)
			}
		})
		streamEventsView(c, tab)
		return
	}
	if tab.Res == nil {
		if len(tab.StreamEvents) > 0 {
			streamEventsView(c, tab)
			return
		}
		if tab.Req != nil && tab.Req.RespDoc != nil && strings.TrimSpace(tab.Req.RespDoc.Sample) != "" {
			a.responseSampleView(c, tab)
			return
		}
		emptyState(c, T("尚未发送"), T("点地址栏右侧「发送」，或按 Ctrl/Cmd+Shift+Enter。"))
		return
	}
	res := tab.Res
	// Same underline row as the request page, at the same height: ui.Tabs drew
	// these three 41.8 DIP tall with no way to shrink them.
	tabs := respSectionLabels()
	ui.Row(c).Gap(2).Padding(0, 12).Height(appTabHeight).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		for i, label := range tabs {
			i, label := i, label
			sectionTab(c, label, T("响应分段：")+label, tab.RespSection == i, false, func() {
				tab.RespSection = i
			})
		}
	})
	ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Checkbox(c, &tab.Raw, T("原始正文")).Label(T("原始正文"))
		if !tab.Raw {
			fold := []string{T("全部展开"), T("折叠 1 层"), T("折叠 2 层"), T("折叠 3 层")}[tab.jsonDepth]
			ui.Select(c, &fold, []string{T("全部展开"), T("折叠 1 层"), T("折叠 2 层"), T("折叠 3 层")}).Height(appControlHeight).Width(110).Label(T("内容折叠"))
			for i, label := range []string{T("全部展开"), T("折叠 1 层"), T("折叠 2 层"), T("折叠 3 层")} {
				if fold == label && tab.jsonDepth != i {
					tab.jsonDepth = i
					tab.jsonDoc = nil
				}
			}
		}
		ui.Textf(c, "%s · %s", res.Method, res.URL).FontSize(11).TextColor(t.TextMuted).SingleLine().Grow(1)
		ui.Text(c, res.Connection()).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Tooltip(res.Connection())
	})
	if res.Truncated {
		ui.Textf(c, T("响应超过 %s，已截断显示与复制；保存时也只写入截断内容。"), formatBytes(int(maxResponseBytes()))).
			FontSize(11).TextColor(t.Warning)
	}
	streamEventsView(c, tab)
	a.responseExamplesTools(c, tab)
	searchText := a.responseSearchText()
	matches := findMatches(searchText, a.findText, a.findCase, a.findRegex)
	current := a.findIndex
	if len(matches) == 0 {
		current = 0
	} else if current >= len(matches) {
		current = len(matches) - 1
	}
	if a.findText != "" {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, T("查找 %q：%d / %d"), a.findText, map[bool]int{true: current + 1, false: 0}[len(matches) > 0], len(matches)).FontSize(11).TextColor(t.TextMuted)
			if controlButton(c, T("上一处"), T("查找上一处")).Clicked() {
				a.findStep(-1, len(matches))
			}
			if controlButton(c, T("下一处"), T("查找下一处")).Clicked() {
				a.findStep(1, len(matches))
			}
		})
	}
	ui.Scroll(c).Grow(1).Fill().Background(t.Surface).Radius(8).Padding(10).Children(func() {
		switch tab.RespSection {
		case 0:
			if res.Err != nil {
				ui.Text(c, res.Err.Error()).TextColor(t.Danger).Selectable()
				return
			}
			if res.Binary || responseLooksBinary(res) {
				ui.Column(c).Gap(8).Padding(12).Children(func() {
					ui.Text(c, T("文件类响应")).Bold()
					ui.Textf(c, "%s · %s", res.ContentType, formatBytes(res.Size)).FontSize(11).TextColor(t.TextMuted)
					if res.Truncated {
						ui.Textf(c, T("内容超过 %s，已截断；保存文件不完整。"), formatBytes(int(maxResponseBytes()))).
							FontSize(11).TextColor(t.Warning)
					}
					ui.Text(c, T("以 base64 预览前 4 KB：")).FontSize(11).TextColor(t.TextMuted)
					ui.Text(c, base64Preview(res.Body, 4096)).Font("monospace").FontSize(11).Selectable()
					if controlButton(c, T("保存响应…"), T("保存响应文件")).Clicked() {
						a.saveResponse(res)
					}
				})
				return
			}
			body := res.Body
			if tab.formattedBody != "" && tab.formattedSrc == res.Body {
				body = tab.formattedBody
			}
			if strings.TrimSpace(body) == "" {
				ui.Text(c, T("响应体为空")).TextColor(t.TextMuted)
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
			if a.findOpen && a.findText != "" && strings.Contains(text, a.findText) {
				ui.Text(c, T("命中 ")+"1"+T(" 处")).FontSize(11).TextColor(t.Warning)
			}
			if highlighted {
				ui.RichText(c, doc.Spans(c.Theme().Dark)...).Font("monospace").FontSize(12).Selectable()
				return
			}
			if !tab.Raw {
				if xdoc, ok := tab.xmlTokens(body); ok {
					if a.findOpen && a.findText != "" && strings.Contains(xdoc.Text, a.findText) {
						ui.Text(c, T("命中 ")+"1"+T(" 处")).FontSize(11).TextColor(t.Warning)
					}
					ui.RichText(c, xdoc.Spans(c.Theme().Dark)...).Font("monospace").FontSize(12).Selectable()
					return
				}
			}
			if len(matches) > 0 {
				ui.RichText(c, highlightRanges(body, matches, current, t.Accent, t.Text)...).Font("monospace").FontSize(12).Selectable()
				return
			}
			ui.Text(c, body).Font("monospace").FontSize(12).Selectable()
		case 1:
			kvReadOnlyTable(c, res.Headers)
			// gRPC splits metadata into headers (sent before the body) and
			// trailers (sent at the end); showing both is what makes a failed
			// call diagnosable, since servers put the reason in trailers.
			if len(res.RespHeaders) > 0 {
				ui.Text(c, T("gRPC 响应头")).FontSize(11).Bold().PaddingY(4)
				kvReadOnlyTable(c, res.RespHeaders)
			}
			if len(res.Trailers) > 0 {
				ui.Text(c, "gRPC Trailer").FontSize(11).Bold().PaddingY(4)
				kvReadOnlyTable(c, res.Trailers)
			}
		case 2:
			ui.Column(c).Gap(6).Children(func() {
				if res.ScriptErr != "" {
					ui.Text(c, T("后置脚本：")+res.ScriptErr).TextColor(t.Danger)
				}
				ui.Textf(c, T("%d / %d 通过"), res.Passed, res.Passed+res.Failed).Bold()
				if len(res.Failures) == 0 {
					ui.Text(c, T("没有断言失败。")).TextColor(t.TextMuted)
				}
				for _, f := range res.Failures {
					ui.Row(c).Gap(6).Children(func() {
						ui.Text(c, "✗").TextColor(t.Danger)
						ui.Text(c, f).TextColor(t.Danger).Grow(1)
					})
				}
			})
		}
	})
}

// kvReadOnlyTable lists headers as name/value pairs. It is the read-only
// counterpart of the request page's kvTable, which edits them.
func kvReadOnlyTable(c *ui.Context, rows []KV) {
	t := c.Theme()
	ui.Column(c).Gap(2).Children(func() {
		if len(rows) == 0 {
			ui.Text(c, T("（空）")).TextColor(t.TextMuted)
			return
		}
		for _, k := range rows {
			ui.Row(c).Gap(8).PaddingY(3).Children(func() {
				ui.Text(c, k.Name).Width(160).FontSize(12).Bold()
				ui.Text(c, k.Value).FontSize(12).Selectable().Grow(1)
			})
		}
		_ = t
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
	data := r.Raw
	if data == nil {
		data = []byte(r.Body)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus(T("已保存响应 ")+filepath.Base(path), false)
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

func (a *app) responseExamplesTools(c *ui.Context, tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	t := c.Theme()
	examples := tab.Req.Examples
	if len(examples) == 0 && tab.Res == nil {
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(2).Children(func() {
		ui.Text(c, T("响应示例")).FontSize(11).TextColor(t.TextMuted)
		if len(examples) > 0 {
			names := make([]string, 0, len(examples))
			selected := ""
			for _, ex := range examples {
				names = append(names, ex.Name)
				if ex.Name == tab.exampleName {
					selected = ex.Name
				}
			}
			if selected == "" {
				selected = names[0]
			}
			ui.Select(c, &selected, names).Height(appControlHeight).Width(180).Label(T("响应示例"))
			if selected != tab.exampleName {
				for _, ex := range examples {
					if ex.Name == selected {
						tab.exampleName = ex.Name
						tab.Res = exampleResult(ex)
						tab.Raw = false
						break
					}
				}
			}
			if controlButton(c, T("删除示例"), T("删除当前响应示例")).Clicked() {
				if err := deleteResponseExample(a.currentCollection(), tab.Req, tab.exampleName); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					tab.Req.Examples = removeExample(tab.Req.Examples, tab.exampleName)
					tab.exampleName = ""
					a.setStatus(T("已删除响应示例"), false)
				}
			}
		}
		if tab.Res != nil {
			if controlButton(c, T("存为示例"), T("保存当前响应为示例")).Clicked() {
				ex, err := saveResponseExample(a.currentCollection(), tab.Req, "", tab.Res)
				if err != nil {
					a.setStatus(err.Error(), true)
				} else {
					tab.Req.Examples = append([]responseExample{ex}, tab.Req.Examples...)
					tab.exampleName = ex.Name
					a.setStatus(T("已保存响应示例 ")+ex.Name, false)
				}
			}
			if controlButton(c, T("生成字段"), T("从响应生成字段")).Clicked() {
				a.deriveFieldsFromResponse(tab)
			}
			if controlButton(c, T("存为文档样例"), T("存为文档样例")).Clicked() {
				a.saveResponseSample(tab)
			}
		}
	})
}

// deriveFieldsFromResponse rebuilds the request's field table from the current
// response body. It is a deliberate overwrite: the response is the source of
// truth here, and the action is undoable like any other edit.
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
	prev := tab.Req.Clone()
	tab.Req.Fields = derived
	tab.Dirty = true
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(fmt.Sprintf(T("已用响应生成 %d 个字段（覆盖原字段表，可撤销）"), len(derived)), false)
}

func removeExample(in []responseExample, name string) []responseExample {
	out := in[:0]
	for _, ex := range in {
		if ex.Name != name {
			out = append(out, ex)
		}
	}
	return out
}
