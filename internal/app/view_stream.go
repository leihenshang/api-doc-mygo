package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) streamRequestPane(tab *tab) {
	kind := tab.Req.Kind
	label := "SSE"
	if kind == "websocket" {
		label = "WebSocket"
	}
	// Keep the URL full-width: the action buttons go on the next row so the
	// method picker and badge cannot squeeze it down to a couple of letters.
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Badge(label).Style(s.TextColor(s.Palette.Accent))
		method := tab.Req.Method
		if method == "" {
			method = "GET"
			tab.Req.Method = method
		}
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep method in a *ui.Signal and pass it
		selectField(&method, methods).Style(s.Height(appControlHeight), s.Width(100)).Label(T("流请求方法"))
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
		a.urlInput(tab)
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		if tab.Sending {
			controlButton(T("停止"), T("停止流请求")).OnClick(func() {
				if tab.sendCancel != nil {
					tab.sendCancel()
					a.setStatus(T("已停止流请求"), false)
				}
			})
		} else {
			controlPrimaryButton(T("连接"), T("发送流请求")).OnClick(func() {
				a.send()
			})
		}
		controlButton(T("保存"), T("保存流请求")).OnClick(func() {
			a.saveActive()
		})
		ui.Textf(T("事件 %d 条"), len(tab.StreamEvents)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		// TODO(mygo 1.0): this handler changes tab.StreamEvents, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		controlButton(T("清空事件"), T("清空流事件")).OnClick(func() {
			tab.StreamEvents = nil
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(6, 2)).Children(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(T("URL 参数")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			a.kvTable(tab, &tab.Req.Params, kvTableOpts{key: "stream-query", withDesc: true})
			ui.Text(T("请求头")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			a.kvTable(tab, &tab.Req.Headers, kvTableOpts{key: "stream-header", withDesc: true})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if kind == "websocket" {
				ui.Text(T("连接后发送的消息")).Style(s.FontWeight(s.Bold), s.FontSize(12))
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep tab.Req.BodyRaw in a *ui.Signal and pass it
				textAreaField(&tab.Req.BodyRaw).Placeholder("hello").Style(s.Height(80), s.Font("monospace")).Label(T("WebSocket 发送消息"))
			}
			ui.Text(T("请求变量")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			a.kvTable(tab, &tab.Req.Vars, kvTableOpts{key: "stream-var"})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if kind == "websocket" {
				ui.Text(T("连接建立后自动发送上面的消息，随后显示收到的每条消息。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(T("SSE 逐条解析 event/data/id，点「停止」或关闭标签结束连接。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func streamEventsView(tab *tab) {
	c := ui.Current()
	_ = c
	if len(tab.StreamEvents) == 0 {
		return
	}
	t := c.Theme()
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Textf(T("流事件 · %d 条"), len(tab.StreamEvents)).Style(s.FontWeight(s.Bold), s.FontSize(11))
		ui.Textf("%s %s", tab.Req.Method, tab.Req.URL).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1)).Tooltip(tab.Req.URL)
		// TODO(mygo 1.0): this handler changes tab.StreamEvents, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		controlButton(T("清空"), T("清空流事件")).Style(s.Width(48)).OnClick(func() {
			tab.StreamEvents = nil
		})
	})
	ui.ScrollView().Style(s.MinHeight(90), s.MaxHeight(190), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius), s.Padding(6)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ev := range tab.StreamEvents {
			ev := ev
			data := strings.ReplaceAll(ev.Data, "\n", "\\n")
			if len(data) > 220 {
				data = data[:220] + "…"
			}
			line := fmt.Sprintf("%02d  %s  %-12s  %s", i+1, ev.At.Format("15:04:05.000"), ev.Name, data)
			ui.Text(line).Style(s.FontSize(10.5), s.Font("monospace"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(ev.Data)
		}
	})
}
