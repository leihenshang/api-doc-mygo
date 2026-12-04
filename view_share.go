// 只读分享的界面：一个输入链接的弹窗，一个把分享内容画成只读详情的面板。
// 面板刻意不提供任何编辑控件：能做的只有复制、发送和刷新。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func shareSectionLabels() []string {
	return []string{T("概览"), T("参数"), T("请求头部"), T("请求体"), T("响应"), T("文档")}
}

// shareDialog asks for the link. The input keeps what was typed so a failed
// fetch can be corrected instead of retyped.
func (a *app) shareDialog(c *ui.Context) {
	if !a.shareOpen {
		return
	}
	appModal(c, &a.shareOpen, func() {
		t := c.Theme()
		ui.Text(c, T("打开只读分享")).Bold().FontSize(16)
		ui.Text(c, T("粘贴服务端生成的分享链接（/api/share/<token> 或 /#/share/<token>）。分享内容只在内存里浏览：不落盘、不入同步、发送不写历史。")).
			FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.shareInput).Placeholder("https://api.example.com/#/share/…").Width(520).AutoFocus().Label(T("分享链接"))
		if in.Submitted() {
			a.openShare()
		}
		if a.shareErr != "" {
			ui.Text(c, a.shareErr).FontSize(11).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("关闭分享链接")).Clicked() {
				a.shareOpen = false
			}
			if ui.PrimaryButton(c, T("打开")).Label(T("打开分享")).Clicked() {
				a.openShare()
			}
		})
	})
}

// openShare parses the link, fetches the payload off the main thread and then
// swaps the collection in. A second open of the same link refreshes the first
// instead of stacking duplicate roots in the sidebar.
func (a *app) openShare() {
	link, err := parseShareLink(a.shareInput)
	if err != nil {
		a.shareErr = err.Error()
		return
	}
	a.shareErr = ""
	client := a.client
	do := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		view, ferr := fetchShare(ctx, client, link)
		apply := func() {
			if ferr != nil {
				a.shareErr = ferr.Error()
				a.setStatus(ferr.Error(), true)
				return
			}
			col := shareToCollection(view, link)
			a.installShare(link, view, col)
			a.shareOpen = false
			a.setStatus(Tf("已打开分享：%s", col.Name), false)
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.jobs.Go(do)
	} else {
		do()
	}
}

// installShare replaces an existing session for the same link, or appends a new
// read-only root and makes it active.
func (a *app) installShare(link shareLink, view *shareView, col *collection) {
	sess := &shareSession{Link: link, View: view, Col: col, At: time.Now()}
	for i, existing := range a.collections {
		if existing.ReadOnly && existing.ShareURL == link.Raw {
			a.collections[i] = col
			a.activeCol = i
			sess.Sel = firstShareRequest(col)
			a.share = sess
			a.overview = false
			return
		}
	}
	a.collections = append(a.collections, col)
	a.activeCol = len(a.collections) - 1
	sess.Sel = firstShareRequest(col)
	a.share = sess
	a.overview = false
}

func firstShareRequest(col *collection) *Request {
	for _, r := range col.Requests {
		return r
	}
	for _, f := range col.Folders {
		if r := firstFolderRequest(f); r != nil {
			return r
		}
	}
	return nil
}

func firstFolderRequest(f *folder) *Request {
	for _, r := range f.Requests {
		return r
	}
	for _, child := range f.Children {
		if r := firstFolderRequest(child); r != nil {
			return r
		}
	}
	return nil
}

// closeShare drops the session and its in-memory root.
func (a *app) closeShare() {
	if a.share == nil {
		return
	}
	link := a.share.Link.Raw
	out := a.collections[:0]
	for _, col := range a.collections {
		if col.ReadOnly && col.ShareURL == link {
			continue
		}
		out = append(out, col)
	}
	a.collections = out
	if a.activeCol >= len(a.collections) {
		a.activeCol = len(a.collections) - 1
	}
	if a.activeCol < 0 {
		a.activeCol = 0
	}
	a.share = nil
	a.setStatus(T("已关闭分享"), false)
}

// sharePane draws the selected shared request. It reads like the request pane
// but every field is static text, so nothing can be edited by accident.
func (a *app) sharePane(c *ui.Context) {
	t := c.Theme()
	sess := a.share
	r := sess.Sel
	if sess.SelD != nil {
		a.shareDocPane(c, sess)
		return
	}
	ui.Column(c).Fill().MinHeight(0).Padding(12, 14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Badge(c, T("只读分享")).TextColor(t.Accent)
			ui.Text(c, sess.Col.Name).Bold().FontSize(15)
			if v := strings.TrimSpace(sess.View.Project.Version); v != "" {
				ui.Text(c, v).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("刷新")).Label(T("刷新分享内容")).Clicked() {
				a.refreshShare()
			}
			if ui.Button(c, T("关闭分享")).Label(T("关闭分享")).Clicked() {
				a.closeShare()
			}
		})
		if d := strings.TrimSpace(sess.View.Project.Description); d != "" {
			ui.Text(c, d).FontSize(11).TextColor(t.TextMuted).Selectable()
		}
		if sess.View.ExpireTime != nil {
			ui.Textf(c, T("链接有效期至 %s"), sess.View.ExpireTime.Local().Format("2006-01-02 15:04")).
				FontSize(11).TextColor(t.Warning)
		}
		if r == nil {
			ui.Text(c, T("这个分享里没有接口，可在左侧浏览文档。")).TextColor(t.TextMuted)
			return
		}
		a.shareHeader(c, r)
		a.shareSectionsBar(c, r)
		ui.Scroll(c).Grow(1).Fill().Background(t.Surface).Radius(8).Padding(10).Children(func() {
			a.shareBody(c, r)
		})
	})
}

func (a *app) shareHeader(c *ui.Context, r *Request) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Badge(c, r.Method).TextColor(methodColor(r.Method, t.Dark))
		ui.Text(c, r.Name).Bold().FontSize(14).SingleLine()
		ui.Spacer(c).Grow(1)
		if ui.Button(c, T("复制 cURL")).Label(T("复制分享接口的 cURL")).Clicked() {
			mygo.Clipboard.WriteText(cURLCommand(r))
			a.setStatus(T("已复制 cURL"), false)
		}
		if ui.Button(c, T("复制 URL")).Label(T("复制分享接口的 URL")).Clicked() {
			mygo.Clipboard.WriteText(r.URL)
			a.setStatus(T("已复制 URL"), false)
		}
		if ui.PrimaryButton(c, T("发送")).Label(T("发送分享接口")).Clicked() {
			a.sendShared(r)
		}
	})
	ui.Text(c, r.URL).Font("monospace").FontSize(12).TextColor(t.TextMuted).Selectable().SingleLine()
}

func (a *app) shareSectionsBar(c *ui.Context, r *Request) {
	ui.Row(c).Gap(4).Children(func() {
		for i, label := range shareSectionLabels() {
			i, label := i, label
			b := ui.ButtonBase(c).Label(T("分享分段：")+label).Height(appControlHeight).Padding(0, 10).Radius(appControlRadius)
			if a.shareSection == i {
				b.Background(c.Theme().SurfaceHover)
			}
			b.Children(func() { ui.Text(c, label).FontSize(12) })
			if b.Clicked() {
				a.shareSection = i
			}
		}
	})
}

func (a *app) shareBody(c *ui.Context, r *Request) {
	t := c.Theme()
	switch a.shareSection {
	case 1:
		shareKVTable(c, r.Params)
	case 2:
		shareKVTable(c, r.Headers)
	case 3:
		if r.BodyType == "none" || strings.TrimSpace(r.BodyRaw) == "" && len(r.BodyForm) == 0 {
			ui.Text(c, T("无请求体（空字符串与 none 同义）")).TextColor(t.TextMuted)
			return
		}
		if len(r.BodyForm) > 0 {
			shareKVTable(c, r.BodyForm)
			return
		}
		ui.Text(c, r.BodyRaw).Font("monospace").FontSize(12).Selectable()
	case 4:
		a.shareResponse(c, r)
	case 5:
		text := strings.TrimSpace(r.Docs)
		if text == "" {
			ui.Text(c, T("这个接口没有说明文档。")).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, text).FontSize(12).Selectable()
	default:
		if s := strings.TrimSpace(r.Summary); s != "" {
			ui.Text(c, s).FontSize(13)
		}
		if d := strings.TrimSpace(r.Docs); d != "" {
			ui.Text(c, d).FontSize(12).TextColor(t.TextMuted).Selectable()
		}
		ui.Spacer(c).Height(8)
		ui.Textf(c, T("参数 %d · 请求头 %d · 请求体 %s"), len(r.Params), len(r.Headers), r.BodyType).
			FontSize(11).TextColor(t.TextMuted)
		if a.share == nil || a.share.Sent == nil {
			ui.Text(c, T("点「发送」可以直接调用这个接口；结果只在这里显示，不写历史。")).FontSize(11).TextColor(t.TextMuted)
		}
	}
}

// shareResponse shows the sample that came with the share, then the live result
// once the user sends. The sample is what a reader usually wants, so it stays
// visible until a send replaces it.
func (a *app) shareResponse(c *ui.Context, r *Request) {
	t := c.Theme()
	if sess := a.share; sess != nil && sess.Sent != nil {
		res := sess.Sent
		if res.Err != nil {
			ui.Text(c, res.Err.Error()).TextColor(t.Danger).Selectable()
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Badge(c, fmt.Sprintf("%d %s", res.Status, res.StatusText)).TextColor(statusColor(res.Status, false, t.Danger, t.Success, t.Text))
			ui.Text(c, res.timing()).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Text(c, res.Body).Font("monospace").FontSize(12).Selectable()
		return
	}
	if sess := a.share; sess != nil && sess.Busy {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, T("请求中…")).TextColor(t.TextMuted)
		})
		return
	}
	sample := ""
	if sess := a.share; sess != nil && sess.View != nil {
		for _, api := range sess.View.Apis {
			if fmt.Sprintf("share-api-%d", api.ID) == r.ID {
				sample = api.ReturnSample
				break
			}
		}
	}
	if strings.TrimSpace(sample) == "" {
		ui.Text(c, T("这个接口没有存响应样例；点「发送」获取实时响应。")).TextColor(t.TextMuted)
		return
	}
	ui.Text(c, T("已存样例")).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, sample).Font("monospace").FontSize(12).Selectable()
}

func shareKVTable(c *ui.Context, rows []KV) {
	t := c.Theme()
	if len(rows) == 0 {
		ui.Text(c, T("（空）")).TextColor(t.TextMuted)
		return
	}
	for _, kv := range rows {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, kv.Name).Font("monospace").FontSize(12).Width(180).SingleLine()
			ui.Text(c, kv.Value).Font("monospace").FontSize(12).TextColor(t.TextMuted).Selectable().Grow(1)
			if kv.Description != "" {
				ui.Text(c, kv.Description).FontSize(11).TextColor(t.TextMuted).Width(200).SingleLine()
			}
		})
	}
}

// sendShared sends the shared request without a tab, environment or history
// entry: the response is stored on the session and drawn in the pane.
func (a *app) sendShared(r *Request) {
	if a.share == nil || a.share.Busy {
		return
	}
	a.share.Busy = true
	a.share.Sent = nil
	client := a.client
	sess := a.share
	do := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res := send(ctx, r, nil, client)
		apply := func() {
			sess.Busy = false
			sess.Sent = res
			if res.Err != nil {
				a.setStatus(res.Err.Error(), true)
			} else {
				a.setStatus(res.summary(), false)
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.jobs.Go(do)
	} else {
		do()
	}
}

// refreshShare re-fetches the link and keeps the selection when the same
// request still exists.
func (a *app) refreshShare() {
	if a.share == nil {
		return
	}
	link := a.share.Link
	prev := ""
	if a.share.Sel != nil {
		prev = a.share.Sel.ID
	}
	client := a.client
	do := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		view, err := fetchShare(ctx, client, link)
		apply := func() {
			if err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			col := shareToCollection(view, link)
			a.installShare(link, view, col)
			if prev != "" {
				if r := findShareRequest(col, prev); r != nil {
					a.share.Sel = r
				}
			}
			a.setStatus(T("已刷新分享内容"), false)
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.jobs.Go(do)
	} else {
		do()
	}
}

func findShareRequest(col *collection, id string) *Request {
	for _, r := range col.Requests {
		if r.ID == id {
			return r
		}
	}
	for _, f := range col.Folders {
		if r := findShareRequestIn(f, id); r != nil {
			return r
		}
	}
	return nil
}

func findShareRequestIn(f *folder, id string) *Request {
	for _, r := range f.Requests {
		if r.ID == id {
			return r
		}
	}
	for _, child := range f.Children {
		if r := findShareRequestIn(child, id); r != nil {
			return r
		}
	}
	return nil
}

// shareDocPane shows a shared document as read-only text. The MD editor is
// deliberately not reused: it would offer save and formatting actions on a
// document that has no file behind it.
func (a *app) shareDocPane(c *ui.Context, sess *shareSession) {
	t := c.Theme()
	doc := sess.SelD
	ui.Column(c).Fill().MinHeight(0).Padding(12, 14).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Badge(c, T("只读分享")).TextColor(t.Accent)
			ui.Text(c, sess.Col.Name).Bold().FontSize(15)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("复制 Markdown")).Label(T("复制分享文档")).Clicked() {
				mygo.Clipboard.WriteText(doc.Content)
				a.setStatus(T("已复制 Markdown 到剪贴板"), false)
			}
			if ui.Button(c, T("刷新")).Label(T("刷新分享内容")).Clicked() {
				a.refreshShare()
			}
			if ui.Button(c, T("关闭分享")).Label(T("关闭分享")).Clicked() {
				a.closeShare()
			}
		})
		ui.Text(c, doc.Name).Bold().FontSize(14)
		ui.Scroll(c).Grow(1).Fill().Background(t.Surface).Radius(8).Padding(10).Children(func() {
			ui.Text(c, doc.Content).FontSize(12).Selectable()
		})
	})
}
