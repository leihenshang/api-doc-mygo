package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

var respSections = []string{"正文", "响应头", "断言"}

func (a *app) responsePane(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).PaddingY(2).Children(func() {
		ui.Text(c, "响应").Bold().Grow(1)
		if tab.Res != nil {
			color := statusColor(tab.Res.Status, tab.Res.Err != nil, t.Danger, t.Success, t.Text)
			if tab.Res.Status > 0 {
				ui.Badge(c, fmt.Sprintf("%d %s", tab.Res.Status, tab.Res.StatusText)).TextColor(color)
				ui.Text(c, tab.Res.timing()).FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, tab.Res.summary()).FontSize(12).TextColor(color)
			}
			if ui.Button(c, "查找").Width(52).Label("查找响应").Clicked() {
				a.findOpen = true
			}
		}
	})
	if tab.Sending {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "请求中…").TextColor(t.TextMuted)
		})
		return
	}
	if tab.Res == nil {
		ui.Column(c).Fill().Center().Gap(6).Children(func() {
			ui.Text(c, "尚未发送").Bold()
			ui.Text(c, "点地址栏右侧「发送」，或按 Ctrl/Cmd+Shift+Enter。").FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	res := tab.Res
	ui.Tabs(c, &tab.RespSection, respSections...).Label("响应分段")
	ui.Row(c).Gap(10).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Checkbox(c, &tab.Raw, "原始正文").Label("原始正文")
		ui.Textf(c, "%s · %s", res.Method, res.URL).FontSize(11).TextColor(t.TextMuted).SingleLine().Grow(1)
	})
	ui.Scroll(c).Grow(1).Fill().Background(t.Surface).Radius(8).Padding(10).Children(func() {
		switch tab.RespSection {
		case 0:
			if res.Err != nil {
				ui.Text(c, res.Err.Error()).TextColor(t.Danger).Selectable()
				return
			}
			body := res.Body
			if strings.TrimSpace(body) == "" {
				ui.Text(c, "响应体为空").TextColor(t.TextMuted)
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
				ui.Text(c, "命中 "+"1"+" 处").FontSize(11).TextColor(t.Warning)
			}
			if highlighted {
				ui.RichText(c, doc.Spans(c.Theme().Dark)...).Font("monospace").FontSize(12).Selectable()
				return
			}
			ui.Text(c, body).Font("monospace").FontSize(12).Selectable()
		case 1:
			kvTable(c, res.Headers)
		case 2:
			ui.Column(c).Gap(6).Children(func() {
				ui.Textf(c, "%d / %d 通过", res.Passed, res.Passed+res.Failed).Bold()
				if len(res.Failures) == 0 {
					ui.Text(c, "没有断言失败。").TextColor(t.TextMuted)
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

func kvTable(c *ui.Context, rows []KV) {
	t := c.Theme()
	ui.Column(c).Gap(2).Children(func() {
		if len(rows) == 0 {
			ui.Text(c, "（空）").TextColor(t.TextMuted)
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
