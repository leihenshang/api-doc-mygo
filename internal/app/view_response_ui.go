package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// This file holds the response pane's chrome and its four sections. The pane
// used to be one 200-line function with the header row, a seven-control toolbar
// and three inline bodies; the layout the readers asked for separates them:
// a status row that only reports, a tool row with three controls, and one
// table style shared by 响应头 / Cookie / 断言.

// responseStatusRow reports the outcome and carries the example switcher on
// the right. The 正文/响应头 row below it holds the response-level gestures.
func (a *app) responseStatusRow(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Text(c, T("响应")).Bold().FontSize(12).Shrink(0)
		if tab.Res == nil {
			ui.Text(c, T("尚未发送")).FontSize(11).TextColor(t.TextMuted)
		} else {
			res := tab.Res
			color := statusColor(res.Status, res.Err != nil, t.Danger, t.Success, t.Text)
			switch {
			case res.Code != "":
				statusPill(c, t, "gRPC "+res.Code, color)
				ui.Text(c, res.Timing()).FontSize(11).TextColor(t.TextMuted)
			case res.Status > 0:
				statusPill(c, t, fmt.Sprintf("%d %s", res.Status, res.StatusText), color)
				ui.Text(c, res.Timing()).FontSize(11).TextColor(t.TextMuted)
			default:
				ui.Text(c, res.Summary()).FontSize(11).TextColor(color)
			}
			// The content type chip doubles as the documented-type hint the old
			// responseTypeBar drew; the sample size moved into the tooltip.
			if doc := respDocOf(tab); doc != nil {
				if hint := contentTypeHint(res, doc); hint != "" {
					ui.Row(c).Height(20).Padding(0, 7).Radius(4).Background(t.Surface).
						Border(1, t.Border).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Text(c, hint).FontSize(10).TextColor(t.TextMuted)
					})
				}
			}
		}
		ui.Spacer(c).Grow(1)
		a.responseExamplesMenu(c, tab)
	})
}

// responseActionButtons are the response-level actions. They sit at the end of
// the 正文/响应头 row, after the section tabs, as the toolbar's right side.
func (a *app) responseActionButtons(c *ui.Context, tab *tab, res *result) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if iconbuttonGhost(c, iconCopy, T("复制响应正文"), T("复制")).Clicked() {
			a.copyResponse(tab)
		}
		if iconbuttonGhost(c, iconSearch, T("查找响应"), T("查找")).Clicked() {
			a.findOpen = true
		}
		if !res.Binary && strings.TrimSpace(res.Body) != "" {
			tip := T("格式化")
			if tab.formattedBody != "" && tab.formattedSrc == res.Body {
				tip = T("还原")
			}
			if iconbuttonGhost(c, iconFormat, T("格式化响应正文"), tip).Clicked() {
				a.toggleResponseFormat(tab)
			}
		}
		more := iconbuttonGhost(c, iconMore, T("响应更多"), T("更多"))
		more.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(T("保存响应…")).Chosen() {
				a.saveResponse(res)
			}
			if m.Item(T("复制为 cURL")).Chosen() {
				if tab.Req != nil {
					mygo.Clipboard.WriteText(cURLCommand(a.codeRequestFor(tab.Req)))
					a.setStatus(T("已复制 cURL"), false)
				}
			}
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
func iconbuttonGhost(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(28).Height(28).Padding(0).Radius(appControlRadius).
		Shrink(0).Tooltip(tip)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		col := t.TextMuted
		if b.Hovered() {
			col = t.Text
		}
		ui.Icon(c, icon).FontSize(15).TextColor(col)
	})
	return b
}

// statusPill is the tinted capsule next to "响应": the colour of the outcome,
// the number in monospace so status codes line up as you switch tabs.
func statusPill(c *ui.Context, t *ui.Theme, text string, color ui.Color) {
	ui.Row(c).Height(20).Padding(0, 8).Radius(100).Background(color.Alpha(0.12)).
		AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, text).Font("monospace").FontSize(10.5).Bold().TextColor(color)
	})
}

// responseToolRow keeps the body controls: 原文 and the fold level. Example
// switching moved above the section tabs; copy/search/format/more sit at the
// end of the tab row.
func (a *app) responseToolRow(c *ui.Context, tab *tab, res *result) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Switch(c, &tab.Raw).Label(T("原文"))
		ui.Text(c, T("原文")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
		if !tab.Raw {
			labels := []string{T("全部展开"), T("折叠 1 层"), T("折叠 2 层"), T("折叠 3 层")}
			fold := labels[tab.jsonDepth]
			ui.Select(c, &fold, labels).Height(appControlHeight).Width(104).Label(T("内容折叠"))
			for i, label := range labels {
				if fold == label && tab.jsonDepth != i {
					tab.jsonDepth = i
					tab.jsonDoc = nil
					tab.jsonTree, tab.jsonTreeBody, tab.jsonCollapsed = nil, "", nil
				}
			}
		}
	})
}

// responseExamplesMenu holds everything that used to be three buttons plus a
// picker: switching to a saved example, saving the current one, deriving fields
// and saving a doc sample.
func (a *app) responseExamplesMenu(c *ui.Context, tab *tab) {
	t := c.Theme()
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
	b := ui.ButtonBase(c).Label(T("响应示例菜单")).Height(appControlHeight).Padding(0, 8).Gap(5).
		Radius(appControlRadius).Border(1, t.Border).Shrink(0)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		label := T("示例")
		if tab.exampleName != "" {
			label = T("示例：") + tab.exampleName
		} else if tab.Res == nil && !hasExamples && len(recent) > 0 {
			label = T("响应历史")
		}
		ui.Text(c, label).FontSize(11.5).TextColor(t.Text).SingleLine().MaxWidth(180)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted)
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
			if m.Item(label).Checked(ex.UID == tab.exampleUID).Chosen() {
				tab.exampleName, tab.exampleUID = ex.Name, ex.UID
				tab.Res = exampleResult(ex)
				tab.Raw = false
			}
		}
		if len(recent) > 0 {
			if len(tab.Req.Examples) > 0 {
				m.Separator()
			}
			for _, h := range recent {
				h := h
				if m.Item(recentResponseLabel(h)).Chosen() {
					tab.Res = h
					tab.RespSection = 0
					tab.Raw = false
					tab.exampleName, tab.exampleUID = "", ""
				}
			}
		}
		if len(tab.Req.Examples) > 0 {
			m.Separator()
			if m.Item(T("删除当前示例")).Disabled(tab.exampleUID == "").Chosen() {
				if err := deleteResponseExample(a.currentCollection(), tab.Req, tab.exampleUID); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					tab.Req.Examples = removeExample(tab.Req.Examples, tab.exampleUID)
					tab.exampleName, tab.exampleUID = "", ""
					a.setStatus(T("已删除响应示例"), false)
				}
			}
			if m.Item(T("重命名当前示例")).Disabled(tab.exampleUID == "").Chosen() {
				a.openExampleDialog(tab.exampleUID)
			}
			if m.Item(T("设为默认")).Disabled(tab.exampleUID == "" || tab.exampleUID == defaultUID).Chosen() {
				if err := setResponseExampleDefault(a.currentCollection(), tab.Req, tab.exampleUID); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.setStatus(T("已设为默认响应示例"), false)
				}
			}
		}
		if tab.Res == nil {
			return
		}
		if len(tab.Req.Examples) > 0 || len(recent) > 0 {
			m.Separator()
		}
		if m.Item(T("存为示例…")).Chosen() {
			a.openExampleDialog("")
		}
		if m.Item(T("从响应生成字段")).Chosen() {
			a.deriveFieldsFromResponse(tab)
		}
		if m.Item(T("存为文档样例")).Chosen() {
			a.saveResponseSample(tab)
		}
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
func respKVTable(c *ui.Context, rows []KV, copyAll func()) {
	t := c.Theme()
	if len(rows) == 0 {
		ui.Text(c, T("（空）")).TextColor(t.TextMuted)
		return
	}
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).Height(28).FillWidth().Padding(0, 8).Gap(12).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("名称")).Width(respKeyCol).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("值")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			if copyAll != nil {
				if controlButton(c, T("复制全部"), T("复制全部响应头")).Height(22).Clicked() {
					copyAll()
				}
			}
		})
		for i, kv := range rows {
			row := ui.Row(c).FillWidth().Padding(6, 8).Gap(12).AlignItems(ui.Start).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.45))
			if i%2 == 1 {
				row.Background(t.Surface)
			}
			row.Children(func() {
				ui.Text(c, kv.Name).Width(respKeyCol).Font("monospace").FontSize(11).
					TextColor(t.TextMuted).Selectable()
				ui.Text(c, kv.Value).Grow(1).MinWidth(0).Font("monospace").FontSize(11).
					TextColor(t.Text).Selectable()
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
func (a *app) cookieTable(c *ui.Context) {
	t := c.Theme()
	cookies := a.cookies.All()
	if len(cookies) == 0 {
		ui.Text(c, T("Cookie Jar 为空。")).TextColor(t.TextMuted)
		return
	}
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).Height(28).FillWidth().Padding(0, 8).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			// 这些宽度是按 1180 窗口（响应面板约 370 DIP）定的：五列加起来必须
			// 给值列留下至少 40 DIP，否则删除按钮会被推到面板外看不见。
			ui.Text(c, T("名称")).Width(96).Shrink(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("值")).Grow(1).MinWidth(40).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("域")).Width(84).Shrink(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("路径")).Width(36).Shrink(1).FontSize(11).TextColor(t.TextMuted)
			// Same frame as the delete button below: a 20 DIP placeholder shifted
			// every column by 8.8, and even 28 left a 2.8 offset.
			ui.Box(c).Width(respIconCol / 1.1)
		})
		for i, ck := range cookies {
			ck := ck
			row := ui.Row(c).FillWidth().Height(26).Padding(0, 8).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.45))
			if i%2 == 1 {
				row.Background(t.Surface)
			}
			row.Children(func() {
				ui.Text(c, ck.Name).Width(96).Shrink(1).Font("monospace").FontSize(11).Bold()
				ui.Text(c, ck.Value).Grow(1).MinWidth(40).Font("monospace").FontSize(11).
					TextColor(t.TextMuted).SingleLine().Tooltip(ck.Value)
				ui.Text(c, ck.Domain).Width(84).Shrink(1).Font("monospace").FontSize(10.5).
					TextColor(t.TextMuted).SingleLine()
				ui.Text(c, ck.Path).Width(36).Shrink(1).Font("monospace").FontSize(10.5).TextColor(t.TextMuted)
				if iconbuttonGhost(c, iconTrash, T("删除 Cookie ")+ck.Name, T("删除")).Clicked() {
					a.cookies.Delete(ck.Domain, ck.Path, ck.Name)
					a.setStatus(T("已删除 Cookie ")+ck.Name, false)
				}
			})
		}
	})
	note := T("持久化到 cookies.json（0600）· 所有发送共用")
	if a.prefs.NoCookiePersist {
		note = T("不持久化 Cookie · 所有发送共用")
	}
	ui.Text(c, note).FontSize(10.5).TextColor(t.TextMuted).PaddingY(6)
}

// assertTable lists every assertion the last run evaluated: 结果 / 断言 / 详情.
// It reads Result.Assertions; older results (history, runner) only carry
// Failures, so those fall back to a failures-only table.
func assertTable(c *ui.Context, res *result) {
	t := c.Theme()
	total := res.Passed + res.Failed
	head := fmt.Sprintf(T("%d / %d 通过"), res.Passed, total)
	if total == 0 {
		head = T("没有断言")
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(2).Children(func() {
		ui.Text(c, head).Bold().FontSize(12)
		if res.Failed == 0 && res.ScriptErr == "" {
			statusPill(c, t, T("全部通过"), t.Success)
		} else {
			statusPill(c, t, fmt.Sprintf(T("%d 条失败"), res.Failed), t.Danger)
		}
	})
	assertTableRows(c, t, res.Assertions, res.Failures, "")
}

// assertTableRows is the table shared by the response pane and the history
// detail: header, zebra rows, one row per assertion. Results written before
// Assertions existed only carry Failures, so those fall back to failure rows;
// when neither is present the note says what the count alone means.
func assertTableRows(c *ui.Context, t *ui.Theme, outcomes []AssertionOutcome, failures []string, note string) {
	ui.Column(c).FillWidth().PaddingY(4).Children(func() {
		ui.Row(c).Height(28).FillWidth().Padding(0, 8).Gap(12).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("结果")).Width(56).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("断言")).Width(160).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("详情")).Grow(1).FontSize(11).TextColor(t.TextMuted)
		})
		n := 0
		addRow := func(pass bool, name, detail string) {
			n++
			row := ui.Row(c).FillWidth().Padding(6, 8).Gap(12).AlignItems(ui.Start).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.45))
			if n%2 == 1 {
				row.Background(t.Surface)
			}
			row.Children(func() {
				ui.Row(c).Width(56).Shrink(0).Children(func() {
					col := t.Success
					label := T("通过")
					if !pass {
						col, label = t.Danger, T("失败")
					}
					statusPill(c, t, label, col)
				})
				ui.Text(c, name).Width(160).FontSize(11).TextColor(t.Text).SingleLine().Tooltip(name)
				ui.Text(c, detail).Grow(1).MinWidth(0).Font("monospace").FontSize(10.5).
					TextColor(t.TextMuted).Tooltip(detail)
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
func (a *app) codeWithGutter(c *ui.Context, text string, body func()) {
	if !a.lineNumbers {
		body()
		return
	}
	t := c.Theme()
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
	ui.Row(c).AlignItems(ui.Start).Gap(10).FillWidth().Children(func() {
		ui.Text(c, b.String()).Font("monospace").FontSize(12).TextColor(t.TextMuted.Alpha(0.85)).
			TextAlign(ui.End).Width(float32(digits)*8 + 4).Shrink(0).Selectable()
		ui.Column(c).Grow(1).MinWidth(0).Children(body)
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
