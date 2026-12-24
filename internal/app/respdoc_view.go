package app

import (
	"fmt"
	"strings"
)

// maxSampleBytes caps the body stored as the response sample: a sample is
// documentation, not a backup, and a 10 MB body would bloat the request file
// and every sync payload built from it.
const maxSampleBytes = 64 << 10

// confirmOverwrite asks before a generated response sample or field table
// replaces existing content. The global setting can turn the prompt off.
func (a *app) confirmOverwrite(title, text string, run func()) {
	a.confirmTitle = title
	a.confirmText = text
	a.confirmOK = T("覆盖")
	a.confirmSaveCloseRun = nil
	a.confirmRun = run
	a.confirmOpen.Set(true)
}

// saveResponseSample stores the last response as the request's sample, keeping
// the response type consistent with the bytes actually received. When the
// sample input already has content, it asks first unless that prompt is off.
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
	doc := tab.Req.RespDoc
	if doc != nil && strings.TrimSpace(doc.Sample) != "" && !a.prefs.NoOverwriteConfirm {
		a.confirmOverwrite(T("覆盖响应数据"),
			T("左侧「响应数据」输入框已有内容，继续会覆盖现有内容。确定要覆盖吗？"),
			func() { a.applyResponseSample(tab) })
		return
	}
	a.applyResponseSample(tab)
}

// applyResponseSample writes the response body into the tab's respdoc sample in
// place: the response-fields pane keeps a pointer to that doc, so replacing the
// pointer left the open editor showing the old text.
func (a *app) applyResponseSample(tab *tab) {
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
	doc := tab.Req.EnsureRespDoc()
	fresh := inferRespDoc(res)
	fresh.Sample = body
	// Keep the documented field table: a new response does not invalidate it.
	if old != nil {
		fresh.Params = old.Params
		fresh.CopyRawFrom(old)
	}
	*doc = *fresh
	if tab.RespSampleHL != nil {
		tab.RespSampleHL.last = doc.Sample
		if tab.RespSampleHL.state != nil {
			tab.RespSampleHL.state.Buffer.Reset(doc.Sample)
		}
	}
	tab.RespFieldsMode = 0
	tab.ensureForms().ints.sync("resp-fields-mode", 0)
	tab.touchEditor()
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
