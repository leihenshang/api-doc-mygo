// 只读分享的界面：一个输入链接的弹窗，一个把分享内容画成只读详情的面板。
// 面板刻意不提供任何编辑控件：能做的只有复制、发送和刷新。
package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func shareSectionLabels() []string {
	return []string{T("概览"), T("参数"), T("请求头部"), T("请求体"), T("响应"), T("文档")}
}

// shareDialog asks for the link. The input keeps what was typed so a failed
// fetch can be corrected instead of retyped.
func (a *app) shareDialog() {
	if !a.shareOpen {
		return
	}
	appModalAt(&a.shareOpen, appDialogMedium, T("打开只读分享"), func() {
		ui.Text(T("粘贴服务端生成的分享链接（/api/share/<token> 或 /#/share/<token>）。分享内容只在内存里浏览：不落盘、不入同步、发送不写历史。")).
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		in := singleLineInput(&a.shareInput).Placeholder("https://api.example.com/#/share/…").Style(style.Width(style.Fill)).AutoFocus().Label(T("分享链接"))
		in.OnSubmit(func() {
			a.openShare()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.shareErr != "" {
			ui.Text(a.shareErr).Style(style.FontSize(11), style.TextColor(style.Palette.Danger)).Selectable()
		}
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.shareOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("关闭分享链接")).OnClick(func() {
				a.shareOpen = false
			})
			controlPrimaryButton(T("打开"), T("打开分享")).OnClick(func() {
				a.openShare()
			})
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
func (a *app) sharePane() {
	sess := a.share
	r := sess.Sel
	if sess.SelD != nil {
		a.shareDocPane(sess)
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12, 14), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Badge(T("只读分享")).Style(style.TextColor(style.Palette.Accent))
			ui.Text(sess.Col.Name).Style(style.FontWeight(style.Bold), style.FontSize(15))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if v := strings.TrimSpace(sess.View.Project.Version); v != "" {
				ui.Text(v).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
			ui.Spacer().Style(style.Grow(1))
			controlButton(T("刷新"), T("刷新分享内容")).OnClick(func() {
				a.refreshShare()
			})
			controlButton(T("关闭分享"), T("关闭分享")).OnClick(func() {
				a.closeShare()
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d := strings.TrimSpace(sess.View.Project.Description); d != "" {
			ui.Text(d).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sess.View.ExpireTime != nil {
			ui.Textf(T("链接有效期至 %s"), sess.View.ExpireTime.Local().Format("2006-01-02 15:04")).
				Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if r == nil {
			ui.Text(T("这个分享里没有接口，可在左侧浏览文档。")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		a.shareHeader(r)
		a.shareSectionsBar(r)
		ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface), style.Radius(8), style.Padding(10)).Children(func() {
			a.shareBody(r)
		})
	})
}

func (a *app) shareHeader(r *Request) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .TextColor(methodColor(r.Method, t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Badge(r.Method).Style(style.TextColor(methodColor(r.Method, t.Dark)))
		ui.Text(r.Name).Style(style.FontWeight(style.Bold), style.FontSize(14), style.SingleLine(true))
		ui.Spacer().Style(style.Grow(1))
		controlButton(T("复制 cURL"), T("复制分享接口的 cURL")).OnClick(func() {
			mygo.Clipboard.WriteText(cURLCommand(a.codeRequestFor(r)))
			a.setStatus(T("已复制 cURL"), false)
		})
		controlButton(T("复制 URL"), T("复制分享接口的 URL")).OnClick(func() {
			mygo.Clipboard.WriteText(r.URL)
			a.setStatus(T("已复制 URL"), false)
		})
		controlPrimaryButton(T("发送"), T("发送分享接口")).OnClick(func() {
			a.sendShared(r)
		})
	})
	ui.Text(r.URL).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Selectable()
}

func (a *app) shareSectionsBar(r *Request) {
	ui.Row().Style(style.Gap(4)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, label := range shareSectionLabels() {
			i, label := i, label
			b := ui.ButtonBase().Label(T("分享分段：")+label).Style(style.Height(appControlHeight), style.Padding(0, 10), style.Radius(appControlRadius))
			if a.shareSection == i {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(style.Palette.SurfaceHover))
			}
			b.Children(func() { ui.Text(label).Style(style.FontSize(12)) })
			// TODO(mygo 1.0): this handler changes a.shareSection, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				a.shareSection = i
			})
		}
	})
}

func (a *app) shareBody(r *Request) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch a.shareSection {
	case 1:
		shareKVTable(r.Params)
	case 2:
		shareKVTable(r.Headers)
	case 3:
		if r.BodyType == "none" || strings.TrimSpace(r.BodyRaw) == "" && len(r.BodyForm) == 0 {
			ui.Text(T("无请求体（空字符串与 none 同义）")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		if len(r.BodyForm) > 0 {
			shareKVTable(r.BodyForm)
			return
		}
		ui.Text(r.BodyRaw).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
	case 4:
		a.shareResponse(r)
	case 5:
		text := strings.TrimSpace(r.Docs)
		if text == "" {
			ui.Text(T("这个接口没有说明文档。")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Text(text).Style(style.FontSize(12)).Selectable()
	default:
		if s := strings.TrimSpace(r.Summary); s != "" {
			ui.Text(s).Style(style.FontSize(13))
		}
		if d := strings.TrimSpace(r.Docs); d != "" {
			ui.Text(d).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
		}
		ui.Spacer().Style(style.Height(8))
		ui.Textf(T("参数 %d · 请求头 %d · 请求体 %s"), len(r.Params), len(r.Headers), r.BodyType).
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		if a.share == nil || a.share.Sent == nil {
			ui.Text(T("点「发送」可以直接调用这个接口；结果只在这里显示，不写历史。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
	}
}

// shareResponse shows the sample that came with the share, then the live result
// once the user sends. The sample is what a reader usually wants, so it stays
// visible until a send replaces it.
func (a *app) shareResponse(r *Request) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if sess := a.share; sess != nil && sess.Sent != nil {
		res := sess.Sent
		if res.Err != nil {
			ui.Text(res.Err.Error()).Style(style.TextColor(style.Palette.Danger)).Selectable()
			return
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(statusColor(res.Status, false, style.Palette.Danger, style.Palette.Success, style.Palette.Text)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(fmt.Sprintf("%d %s", res.Status, res.StatusText)).Style(style.TextColor(statusColor(res.Status, false, style.Palette.Danger, style.Palette.Success, style.Palette.Text)))
			ui.Text(res.Timing()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
		ui.Text(res.Body).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if sess := a.share; sess != nil && sess.Busy {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Spinner()
			ui.Text(T("请求中…")).Style(style.TextColor(style.Palette.TextMuted))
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
		ui.Text(T("这个接口没有存响应样例；点「发送」获取实时响应。")).Style(style.TextColor(style.Palette.TextMuted))
		return
	}
	ui.Text(T("已存样例")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	ui.Text(sample).Style(style.Font("monospace"), style.FontSize(12)).Selectable()
}

func shareKVTable(rows []KV) {
	if len(rows) == 0 {
		ui.Text(T("（空）")).Style(style.TextColor(style.Palette.TextMuted))
		return
	}
	for _, kv := range rows {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(kv.Name).Style(style.Font("monospace"), style.FontSize(12), style.Width(180), style.SingleLine(true))
			ui.Text(kv.Value).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1)).Selectable()
			if kv.Description != "" {
				ui.Text(kv.Description).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(200), style.SingleLine(true))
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
				a.setStatus(res.Summary(), false)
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
func (a *app) shareDocPane(sess *shareSession) {
	doc := sess.SelD
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12, 14), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Badge(T("只读分享")).Style(style.TextColor(style.Palette.Accent))
			ui.Text(sess.Col.Name).Style(style.FontWeight(style.Bold), style.FontSize(15))
			ui.Spacer().Style(style.Grow(1))
			controlButton(T("复制 Markdown"), T("复制分享文档")).OnClick(func() {
				mygo.Clipboard.WriteText(doc.Content)
				a.setStatus(T("已复制 Markdown 到剪贴板"), false)
			})
			controlButton(T("刷新"), T("刷新分享内容")).OnClick(func() {
				a.refreshShare()
			})
			controlButton(T("关闭分享"), T("关闭分享")).OnClick(func() {
				a.closeShare()
			})
		})
		ui.Text(doc.Name).Style(style.FontWeight(style.Bold), style.FontSize(14))
		ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface), style.Radius(8), style.Padding(10)).Children(func() {
			ui.Text(doc.Content).Style(style.FontSize(12)).Selectable()
		})
	})
}
