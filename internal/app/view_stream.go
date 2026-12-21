package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) streamRequestPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	kind := tab.Req.Kind
	label := "SSE"
	if kind == "websocket" {
		label = "WebSocket"
	}
	// Keep the URL full-width: the action buttons go on the next row so the
	// method picker and badge cannot squeeze it down to a couple of letters.
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Badge(c, label).TextColor(t.Accent)
		method := tab.Req.Method
		if method == "" {
			method = "GET"
			tab.Req.Method = method
		}
		ui.Select(c, &method, methods).Height(appControlHeight).Width(100).Label(T("流请求方法"))
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
		a.urlInput(c, tab)
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if tab.Sending {
			if controlButton(c, T("停止"), T("停止流请求")).Clicked() && tab.sendCancel != nil {
				tab.sendCancel()
				a.setStatus(T("已停止流请求"), false)
			}
		} else if controlPrimaryButton(c, T("连接"), T("发送流请求")).Clicked() {
			a.send()
		}
		if controlButton(c, T("保存"), T("保存流请求")).Clicked() {
			a.saveActive()
		}
		ui.Textf(c, T("事件 %d 条"), len(tab.StreamEvents)).FontSize(11).TextColor(t.TextMuted).Grow(1)
		if controlButton(c, T("清空事件"), T("清空流事件")).Clicked() {
			tab.StreamEvents = nil
		}
	})
	ui.Scroll(c).Grow(1).Padding(6, 2).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, T("URL 参数")).Bold().FontSize(12)
			a.kvTable(c, tab, &tab.Req.Params, kvTableOpts{key: "stream-query", withDesc: true})
			ui.Text(c, T("请求头")).Bold().FontSize(12)
			a.kvTable(c, tab, &tab.Req.Headers, kvTableOpts{key: "stream-header", withDesc: true})
			if kind == "websocket" {
				ui.Text(c, T("连接后发送的消息")).Bold().FontSize(12)
				ui.TextArea(c, &tab.Req.BodyRaw).Placeholder("hello").Height(80).Font("monospace").Label(T("WebSocket 发送消息"))
			}
			ui.Text(c, T("请求变量")).Bold().FontSize(12)
			a.kvTable(c, tab, &tab.Req.Vars, kvTableOpts{key: "stream-var"})
			if kind == "websocket" {
				ui.Text(c, T("连接建立后自动发送上面的消息，随后显示收到的每条消息。")).FontSize(11).TextColor(t.TextMuted)
			} else {
				ui.Text(c, T("SSE 逐条解析 event/data/id，点「停止」或关闭标签结束连接。")).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

func streamEventsView(c *ui.Context, tab *tab) {
	if len(tab.StreamEvents) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, T("流事件 · %d 条"), len(tab.StreamEvents)).Bold().FontSize(11)
		ui.Text(c, fmt.Sprintf("%s %s", tab.Req.Method, tab.Req.URL)).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Grow(1).Tooltip(tab.Req.URL)
		if controlButton(c, T("清空"), T("清空流事件")).Width(48).Clicked() {
			tab.StreamEvents = nil
		}
	})
	ui.Scroll(c).MinHeight(90).MaxHeight(190).Border(1, t.Border).Radius(t.Radius).Padding(6).Children(func() {
		for i, ev := range tab.StreamEvents {
			ev := ev
			data := strings.ReplaceAll(ev.Data, "\n", "\\n")
			if len(data) > 220 {
				data = data[:220] + "…"
			}
			line := fmt.Sprintf("%02d  %s  %-12s  %s", i+1, ev.At.Format("15:04:05.000"), ev.Name, data)
			ui.Text(c, line).FontSize(10.5).Font("monospace").TextColor(t.TextMuted).SingleLine().Tooltip(ev.Data)
		}
	})
}
