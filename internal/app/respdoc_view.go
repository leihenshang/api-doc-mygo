package app

import (
	"fmt"
	"strings"
)

// maxSampleBytes caps the body stored as the response sample: a sample is
// documentation, not a backup, and a 10 MB body would bloat the request file
// and every sync payload built from it.
const maxSampleBytes = 64 << 10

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
		doc.CopyRawFrom(old)
	}
	tab.Req.RespDoc = doc
	tab.setDirty(true)
	msg := T("已把本次响应存为样例，保存请求后落盘")
	if truncated {
		msg = T("已存样例（超过 ") + formatBytes(maxSampleBytes) + T(" 的部分已截断）")
	}
	a.setStatus(msg, false)
}

// respDocSummary is the one-line description used by the collection overview.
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
