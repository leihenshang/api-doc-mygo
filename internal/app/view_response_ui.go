package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file holds the response pane's chrome and its four sections. The pane
// used to be one 200-line function with the header row, a seven-control toolbar
// and three inline bodies; the layout the readers asked for separates them:
// a status row that only reports, a tool row with three controls, and one
// table style shared by 响应头 / Cookie / 断言.

// responseStatusRow reports the outcome and carries the example switcher on
// the right. The 正文/响应头 row below it holds the response-level gestures.
func (a *app) responseStatusRow(tab *tab) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(T("响应")).Style(s.FontWeight(s.Bold), s.FontSize(12), s.NoShrink(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.Res == nil {
			ui.Text(T("尚未发送")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		} else {
			res := tab.Res
			color := statusColor(res.Status, res.Err != nil, s.Palette.Danger, s.Palette.Success, s.Palette.Text)
			switch {
			case res.Code != "":
				statusPill(t, "gRPC "+res.Code, color)
				ui.Text(res.Timing()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			case res.Status > 0:
				statusPill(t, fmt.Sprintf("%d %s", res.Status, res.StatusText), color)
				ui.Text(res.Timing()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			default:
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(res.Summary()).Style(s.FontSize(11), s.TextColor(color))
			}
			// The content type chip doubles as the documented-type hint the old
			// responseTypeBar drew; the sample size moved into the tooltip.
			if doc := respDocOf(tab); doc != nil {
				if hint := contentTypeHint(res, doc); hint != "" {
					ui.Row().Style(s.Height(20), s.Padding(0, 7), s.Radius(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
						Border), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Text(hint).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					})
				}
			}
		}
		ui.Spacer().Style(s.Grow(1))
		a.responseExamplesMenu(tab)
	})
}

// responseActionButtons are the response-level actions. They sit at the end of
// the 正文/响应头 row, after the section tabs, as the toolbar's right side.
func (a *app) responseActionButtons(tab *tab, res *result) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		iconbuttonGhost(iconCopy, T("复制响应正文"), T("复制")).OnClick(func() {
			a.copyResponse(tab)
		})
		// TODO(mygo 1.0): this handler changes a.findOpen, a.findFocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		iconbuttonGhost(iconSearch, T("查找响应"), T("查找")).OnClick(func() {
			a.findOpen, a.findFocus = true, true
		})
		if !res.Binary && strings.TrimSpace(res.Body) != "" {
			tip := T("格式化")
			if tab.formattedBody != "" && tab.formattedSrc == res.Body {
				tip = T("还原")
			}
			iconbuttonGhost(iconFormat, T("格式化响应正文"), tip).OnClick(func() {
				a.toggleResponseFormat(tab)
			})
		}
		more := iconbuttonGhost(iconMore, T("响应更多"), T("更多"))
		more.PopoverMenuButton(func(m *ui.Menu) {
			m.Item(T("保存响应…")).OnClick(func() {
				a.saveResponse(res)
			})
			m.Item(T("复制为 cURL")).OnClick(func() {
				if tab.Req != nil {
					mygo.Clipboard.WriteText(cURLCommand(a.codeRequestFor(tab.Req)))
					a.setStatus(T("已复制 cURL"), false)
				}
			})
		})
	})
}

// respDocOf is nil-safe: a doc tab has no request, and the status row runs for
// every tab.
func respDocOf(tab *tab) *respDoc {
	if tab == nil || tab.Req == nil {
		return nil
	}
	return tab.Req.RespDoc
}

// iconbuttonGhost is a borderless 28x28 icon action. The tooltip text is the
// visible hint; the label stays the accessible name the tests click.
func iconbuttonGhost(icon *ui.SVG, label, tip string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Width(28), s.Height(28), s.Padding(0), s.Radius(appControlRadius), s.NoShrink(true)).Tooltip(tip)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		col := s.Palette.TextMuted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			col = s.Palette.Text
		}
		ui.Icon(icon).Style(s.FontSize(15), s.TextColor(col))
	})
	return b
}

// statusPill is the tinted capsule next to "响应": the colour of the outcome,
// the number in monospace so status codes line up as you switch tabs.
func statusPill(t *ui.Theme, text string, color s.Color) {
	// TODO(mygo 1.0): .Background(color.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(20), s.Padding(0, 8), s.Radius(100), s.Background(color.Alpha(0.12)), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(text).Style(s.Font("monospace"), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(color))
	})
}

// responseToolRow keeps the body controls: 原文 and the fold level. Example
// switching moved above the section tabs; copy/search/format/more sit at the
// end of the tab row.
func (a *app) responseToolRow(tab *tab, res *result) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(4, 0, 4, 0)).Children(func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep tab.Raw in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchField(on, "Label")
		switchField(&tab.Raw).Label(T("原文"))
		ui.Text(T("原文")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !tab.Raw {
			labels := []string{T("全部展开"), T("折叠 1 层"), T("折叠 2 层"), T("折叠 3 层")}
			fold := labels[tab.jsonTree.depth]
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep fold in a *ui.Signal and pass it
			selectField(&fold, labels).Style(s.Height(appControlHeight), s.Width(104)).Label(T("内容折叠"))
			for i, label := range labels {
				if fold == label && tab.jsonTree.depth != i {
					tab.jsonTree.setDepth(i)
					tab.jsonDoc = nil
				}
			}
		}
	})
}

// responseExamplesMenu holds everything that used to be three buttons plus a
// picker: switching to a saved example, saving the current one, deriving fields
// and saving a doc sample.
func (a *app) responseExamplesMenu(tab *tab) {
	if tab.Req == nil {
		return
	}
	// Unsent requests still need a way back to an earlier response. Saved
	// examples cover the documented ones; history covers the rest.
	recent := []*result(nil)
	if tab.Res == nil {
		recent = a.recentResponsesFor(tab, 8)
	}
	hasExamples := len(tab.Req.Examples) > 0
	if !hasExamples && len(recent) == 0 && tab.Res == nil {
		return
	}
	b := ui.ButtonBase().Label(T("响应示例菜单")).Style(s.Height(appControlHeight), s.Padding(0, 8), s.Gap(5), s.Radius(appControlRadius), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.NoShrink(true))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		label := T("示例")
		if tab.exampleName != "" {
			label = T("示例：") + tab.exampleName
		} else if tab.Res == nil && !hasExamples && len(recent) > 0 {
			label = T("响应历史")
		}
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text), s.SingleLine(true), s.MaxWidth(180))
		ui.Icon(iconChevron).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		if tab.Req == nil {
			return
		}
		defaultUID := responseExampleDefault(a.currentCollection(), tab.Req)
		for _, ex := range tab.Req.Examples {
			ex := ex
			label := ex.Name
			if ex.UID == defaultUID {
				label += " · " + T("默认")
			}
			// TODO(mygo 1.0): this handler changes tab.exampleName, tab.exampleUID, tab.Res, tab.Raw, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(label).Checked(ex.UID == tab.exampleUID).OnClick(func() {
				tab.exampleName, tab.exampleUID = ex.Name, ex.UID
				tab.Res = exampleResult(ex)
				tab.Raw = false
				tab.touchResp()
			})
		}
		if len(recent) > 0 {
			if len(tab.Req.Examples) > 0 {
				m.Separator()
			}
			for _, h := range recent {
				h := h
				// TODO(mygo 1.0): this handler changes tab.RespSection, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(recentResponseLabel(h)).OnClick(func() {
					tab.Res = h
					tab.setRespSection(0)
					tab.Raw = false
					tab.exampleName, tab.exampleUID = "", ""
					tab.touchResp()
				})
			}
		}
		if len(tab.Req.Examples) > 0 {
			m.Separator()
			// TODO(mygo 1.0): this handler changes tab.Req.Examples, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(T("删除当前示例")).Disabled(tab.exampleUID == "").OnClick(func() {
				if err := a.deleteResponseExampleForSync(a.currentCollection(), tab.Req, tab.exampleUID); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					tab.Req.Examples = removeExample(tab.Req.Examples, tab.exampleUID)
					tab.exampleName, tab.exampleUID = "", ""
					a.setStatus(T("已删除响应示例"), false)
				}
			})
			m.Item(T("重命名当前示例")).Disabled(tab.exampleUID == "").OnClick(func() {
				a.openExampleDialog(tab.exampleUID)
			})
			m.Item(T("设为默认")).Disabled(tab.exampleUID == "" || tab.exampleUID == defaultUID).OnClick(func() {
				if err := setResponseExampleDefault(a.currentCollection(), tab.Req, tab.exampleUID); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.setStatus(T("已设为默认响应示例"), false)
				}
			})
		}
		if tab.Res == nil {
			return
		}
		if len(tab.Req.Examples) > 0 || len(recent) > 0 {
			m.Separator()
		}
		m.Item(T("存为示例…")).OnClick(func() {
			a.openExampleDialog("")
		})
		m.Item(T("从响应生成字段")).OnClick(func() {
			a.deriveFieldsFromResponse(tab)
		})
		m.Item(T("存为文档样例")).OnClick(func() {
			a.saveResponseSample(tab)
		})
	})
}

// recentResponsesFor returns the latest history rows that belong to this
// request, newest first. It is what makes an unsent request able to switch
// back to a response it received earlier.
func (a *app) recentResponsesFor(tab *tab, limit int) []*result {
	if tab == nil || tab.Req == nil || tab.Req.ID == "" {
		return nil
	}
	root := tab.Req.Root
	out := make([]*result, 0, limit)
	for i := len(a.history) - 1; i >= 0 && len(out) < limit; i-- {
		h := a.history[i]
		if h == nil || h.Batch() || h.ReqID != tab.Req.ID {
			continue
		}
		if root != "" && h.Root != "" && h.Root != root {
			continue
		}
		out = append(out, h)
	}
	return out
}

// recentResponseLabel keeps history entries apart by outcome and time.
func recentResponseLabel(h *result) string {
	status := T("失败")
	if h != nil && h.Err == nil {
		switch {
		case h.Code != "":
			status = "gRPC " + h.Code
		case h.Status > 0:
			status = fmt.Sprintf("%d %s", h.Status, h.StatusText)
		default:
			status = h.Summary()
		}
	}
	when := ""
	if h != nil && !h.At.IsZero() {
		when = h.At.Local().Format("01-02 15:04")
	}
	if when == "" {
		return status
	}
	return status + " · " + when
}

// copyResponse is the 复制 action shared by the section row and the menu.
func (a *app) copyResponse(tab *tab) {
	if tab == nil || tab.Res == nil {
		return
	}
	res := tab.Res
	mygo.Clipboard.WriteText(res.Body)
	switch {
	case res.Binary:
		a.setStatus(T("已复制二进制正文（base64）"), false)
	case res.Truncated:
		a.setStatus(T("已复制截断正文（超过 ")+formatBytes(int(maxResponseBytes()))+"）", false)
	default:
		a.setStatus(T("已复制响应正文"), false)
	}
}

// respKVTable is the read-only name/value table used by 响应头 and its gRPC
// companions: a header row, zebra rows and a copy-all action. The old version
// was a bare list — no header, no separators, and a 160 DIP key column that
// pushed long values against the right edge.
func respKVTable(rows []KV, copyAll func()) {
	if len(rows) == 0 {
		ui.Text(T("（空）")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(28), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(T("名称")).Style(s.Width(respKeyCol), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text(T("值")).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			if copyAll != nil {
				controlButton(T("复制全部"), T("复制全部响应头")).Style(s.Height(22)).OnClick(func() {
					copyAll()
				})
			}
		})
		for i, kv := range rows {
			// TODO(mygo 1.0): .BorderColor(s.Palette.Border.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(12), s.Align(s.Start), s.BorderColor(s.Palette.
				Border.Alpha(0.45)), s.BorderWidth(0, 0, 1, 0))
			if i%2 == 1 {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(s.Palette.Surface))
			}
			row.Children(func() {
				ui.Text(kv.Name).Style(s.Width(respKeyCol), s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.
					TextMuted)).Selectable()
				ui.Text(kv.Value).Style(s.Grow(1), s.MinWidth(0), s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.
					Text)).Selectable()
			})
		}
	})
}

const respKeyCol float32 = 168

// respIconCol is the frame an icon button lands on (28 requested, ×1.1 like
// every other control). The table headers reserve this exact width so the last
// column does not drift by the 2.8 DIP the two values differ by.
const respIconCol float32 = 30.8

// copyHeaders flattens a header list into the text 复制全部 writes.
func copyHeaders(rows []KV) string {
	var b strings.Builder
	for _, kv := range rows {
		b.WriteString(kv.Name)
		b.WriteString(": ")
		b.WriteString(kv.Value)
		b.WriteString("\n")
	}
	return b.String()
}

// cookieTable lists the jar with the delete action that used to live only in
// the Cookie Jar dialog. The response tab and the dialog share it.
func (a *app) cookieTable() {
	cookies := a.cookies.All()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(cookies) == 0 {
		ui.Text(T("Cookie Jar 为空。")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(28), s.Width(s.Fill), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			// 这些宽度是按 1180 窗口（响应面板约 370 DIP）定的：五列加起来必须
			// 给值列留下至少 40 DIP，否则删除按钮会被推到面板外看不见。
			ui.Text(T("名称")).Style(s.Width(96), s.Shrink(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text(T("值")).Style(s.Grow(1), s.MinWidth(40), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text(T("域")).Style(s.Width(84), s.Shrink(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Text(T("路径")).Style(s.Width(36), s.Shrink(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			// Same frame as the delete button below: a 20 DIP placeholder shifted
			// every column by 8.8, and even 28 left a 2.8 offset.
			ui.Box().Style(s.Width(respIconCol / 1.1))
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ck := range cookies {
			ck := ck
			// TODO(mygo 1.0): .BorderColor(s.Palette.Border.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			row := ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
				Border.Alpha(0.45)), s.BorderWidth(0, 0, 1, 0))
			if i%2 == 1 {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(s.Palette.Surface))
			}
			row.Children(func() {
				ui.Text(ck.Name).Style(s.Width(96), s.Shrink(1), s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold))
				ui.Text(ck.Value).Style(s.Grow(1), s.MinWidth(40), s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true)).Tooltip(ck.Value)
				ui.Text(ck.Domain).Style(s.Width(84), s.Shrink(1), s.Font("monospace"), s.FontSize(10.5), s.TextColor(s.Palette.
					TextMuted), s.SingleLine(true))
				ui.Text(ck.Path).Style(s.Width(36), s.Shrink(1), s.Font("monospace"), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
				iconbuttonGhost(iconTrash, T("删除 Cookie ")+ck.Name, T("删除")).OnClick(func() {
					a.cookies.Delete(ck.Domain, ck.Path, ck.Name)
					a.setStatus(T("已删除 Cookie ")+ck.Name, false)
				})
			})
		}
	})
	note := T("持久化到 cookies.json（0600）· 所有发送共用")
	if a.prefs.NoCookiePersist {
		note = T("不持久化 Cookie · 所有发送共用")
	}
	ui.Text(note).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Padding(6, 0, 6, 0))
}

// assertTable lists every assertion the last run evaluated: 结果 / 断言 / 详情.
// It reads Result.Assertions; older results (history, runner) only carry
// Failures, so those fall back to a failures-only table.
func assertTable(res *result) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	total := res.Passed + res.Failed
	head := fmt.Sprintf(T("%d / %d 通过"), res.Passed, total)
	if total == 0 {
		head = T("没有断言")
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(2, 0, 2, 0)).Children(func() {
		ui.Text(head).Style(s.FontWeight(s.Bold), s.FontSize(12))
		if res.Failed == 0 && res.ScriptErr == "" {
			statusPill(t, T("全部通过"), s.Palette.Success)
		} else {
			statusPill(t, fmt.Sprintf(T("%d 条失败"), res.Failed), s.Palette.Danger)
		}
	})
	assertTableRows(t, res.Assertions, res.Failures, "")
}

// assertTableRows is the table shared by the response pane and the history
// detail: header, zebra rows, one row per assertion. Results written before
// Assertions existed only carry Failures, so those fall back to failure rows;
// when neither is present the note says what the count alone means.
func assertTableRows(t *ui.Theme, outcomes []AssertionOutcome, failures []string, note string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0, 4, 0)).Children(func() {
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(28), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(t.Surface), s.BorderColor(t.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("结果")).Style(s.Width(56), s.FontSize(11), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("断言")).Style(s.Width(160), s.FontSize(11), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("详情")).Style(s.Grow(1), s.FontSize(11), s.TextColor(t.TextMuted))
		})
		n := 0
		addRow := func(pass bool, name, detail string) {
			n++
			// TODO(mygo 1.0): .BorderColor(t.Border.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(12), s.Align(s.Start), s.BorderColor(t.Border.Alpha(0.45)), s.BorderWidth(0, 0, 1, 0))
			if n%2 == 1 {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(t.Surface))
			}
			row.Children(func() {
				ui.Row().Style(s.Width(56), s.NoShrink(true)).Children(func() {
					col := t.Success
					label := T("通过")
					if !pass {
						col, label = t.Danger, T("失败")
					}
					statusPill(t, label, col)
				})
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(s.Width(160), s.FontSize(11), s.TextColor(t.Text), s.SingleLine(true)).Tooltip(name)
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(detail).Style(s.Grow(1), s.MinWidth(0), s.Font("monospace"), s.FontSize(10.5), s.TextColor(t.TextMuted)).Tooltip(detail)
			})
		}
		switch {
		case len(outcomes) > 0:
			for _, a := range outcomes {
				detail := a.Detail
				if detail == "" {
					detail = a.Expr
				}
				addRow(a.Pass, a.Name, detail)
			}
		case len(failures) > 0:
			for _, f := range failures {
				addRow(false, T("断言失败"), f)
			}
		default:
			addRow(true, T("断言"), note)
		}
	})
}

// codeWithGutter draws a monospace block with a line-number column when the
// editor-line-numbers preference is on. Both texts use the same font and size,
// so their line boxes agree and the numbers stay level with the code.
//
// It is off by default: a response is read far more often than edited, and a
// gutter costs 30 DIP of the pane's width that JSON nesting needs more.
func (a *app) codeWithGutter(text string, body func()) {
	if !a.lineNumbers {
		body()
		return
	}

	lines := strings.Count(text, "\n") + 1
	if strings.HasSuffix(text, "\n") {
		lines--
	}
	if lines < 1 {
		lines = 1
	}
	digits := len(fmt.Sprintf("%d", lines))
	var b strings.Builder
	for i := 1; i <= lines; i++ {
		if i > 1 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%d", i)
	}
	ui.Row().Style(s.Align(s.Start), s.Gap(10), s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): .TextColor(s.Palette.TextMuted.Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(float32(digits)*8 + 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(b.String()).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.TextMuted.Alpha(0.85)), s.TextAlign(s.End), s.Width(float32(digits)*8+4), s.NoShrink(true)).Selectable()
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(body)
	})
}

// respSectionCount is the light number next to a tab label: how many rows the
// section holds, or how many assertions passed.
func (a *app) respSectionCount(tab *tab, i int) string {
	res := tab.Res
	switch i {
	case 1:
		if res == nil {
			return ""
		}
		n := len(res.Headers) + len(res.RespHeaders) + len(res.Trailers)
		if n == 0 {
			return ""
		}
		return fmt.Sprintf("%d", n)
	case 2:
		n := a.cookies.Count()
		if n == 0 {
			return ""
		}
		return fmt.Sprintf("%d", n)
	case 3:
		if res == nil {
			return ""
		}
		total := res.Passed + res.Failed
		if total == 0 {
			return ""
		}
		return fmt.Sprintf("%d/%d", res.Passed, total)
	}
	return ""
}
