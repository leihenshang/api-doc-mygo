package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// maxSampleBytes caps the body stored as the response sample: a sample is
// documentation, not a backup, and a 10 MB body would bloat the request file
// and every sync payload built from it.
const maxSampleBytes = 64 << 10

// responseTypeBar is the row next to the "响应" title: the documented content
// type, the badge for what the last response actually was, and the sample size.
// The type lives in the request's respdoc block, so editing it marks the tab
// dirty and saves with the rest of the request.
func (a *app) responseTypeBar(c *ui.Context, tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	t := c.Theme()
	doc := tab.Req.RespDoc
	current := T("未设置")
	if doc != nil && doc.ContentType != "" {
		current = respTypeName(doc.ContentType)
	}
	options := append([]string{T("未设置")}, respTypeLabels()...)
	selected := current
	ui.Select(c, &selected, options).Width(96).Label(T("响应类型"))
	if selected != current && tab.Req.Kind != "grpc" {
		d := tab.Req.ensureRespDoc()
		if selected == "未设置" {
			d.ContentType = ""
		} else {
			d.ContentType = respTypeFromName(selected)
		}
		tab.Dirty = true
		if selected == "未设置" {
			a.setStatus(T("已清除响应类型，保存请求后生效"), false)
		} else {
			a.setStatus(T("响应类型：")+selected+T("，保存请求后落盘"), false)
		}
	}
	if hint := contentTypeHint(tab.Res, doc); hint != "" {
		ui.Badge(c, hint).TextColor(t.Accent)
	}
	if doc != nil && doc.Sample != "" {
		ui.Text(c, T("样例 ")+formatBytes(len(doc.Sample))).FontSize(10.5).TextColor(t.TextMuted)
	}
}

// responseSampleView shows the documented sample when there is no live
// response yet, so opening a collected request shows what it returns.
func (a *app) responseSampleView(c *ui.Context, tab *tab) {
	t := c.Theme()
	doc := tab.Req.RespDoc
	ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(2).Children(func() {
		ui.Badge(c, T("样例")).TextColor(t.Accent)
		meta := respTypeName(doc.ContentType) + " · " + formatBytes(len(doc.Sample))
		if doc.Status != 0 {
			meta += fmt.Sprintf(T(" · 记录状态 %d"), doc.Status)
		}
		ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, T("清除样例")).Width(64).Label(T("清除响应样例")).Clicked() {
			doc.Sample = ""
			doc.Status = 0
			doc.Headers = nil
			tab.Dirty = true
			a.setStatus(T("已清除响应样例，保存请求后生效"), false)
		}
	})
	ui.Text(c, T("这是随请求保存的响应样例（未发送）。点「发送」获取实时响应。")).FontSize(11).TextColor(t.TextMuted)
	ui.Scroll(c).Grow(1).Fill().Background(t.Surface).Radius(8).Padding(10).Children(func() {
		body := doc.Sample
		if len(body) > maxSampleBytes {
			body = body[:maxSampleBytes] + "\n…（样例已截断）"
		}
		ui.Text(c, body).Font("monospace").FontSize(11.5).Selectable()
	})
}

// saveResponseSample stores the last response as the request's sample, keeping
// the response type consistent with the bytes actually received.
func (a *app) saveResponseSample(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	res := tab.Res
	if res == nil || res.Err != nil {
		a.setStatus(T("没有可保存的响应"), true)
		return
	}
	if res.Binary {
		a.setStatus(T("二进制响应不存为样例，可用「保存响应…」存文件"), true)
		return
	}
	body := res.Body
	truncated := false
	if len(body) > maxSampleBytes {
		body = body[:maxSampleBytes] + "\n…（样例已截断）"
		truncated = true
	}
	old := tab.Req.RespDoc
	doc := inferRespDoc(res)
	doc.Sample = body
	// Keep the documented field table: a new response does not invalidate it.
	if old != nil {
		doc.Params = old.Params
		doc.raw = old.raw
	}
	tab.Req.RespDoc = doc
	tab.Dirty = true
	msg := T("已把本次响应存为样例，保存请求后落盘")
	if truncated {
		msg = T("已存样例（超过 ") + formatBytes(maxSampleBytes) + T(" 的部分已截断）")
	}
	a.setStatus(msg, false)
}

// respDocSummary is the one-line description used by the overview and the
// request settings panel.
func respDocSummary(doc *respDoc) string {
	if doc == nil {
		return ""
	}
	var parts []string
	if doc.ContentType != "" {
		parts = append(parts, respTypeName(doc.ContentType))
	}
	if doc.Type != "" {
		parts = append(parts, doc.Type)
	}
	if len(doc.Params) > 0 {
		parts = append(parts, fmt.Sprintf(T("%d 个返回字段"), len(doc.Params)))
	}
	if doc.Sample != "" {
		parts = append(parts, "样例 "+formatBytes(len(doc.Sample)))
	}
	return strings.Join(parts, " · ")
}
