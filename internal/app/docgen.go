package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// requestDocMarkdown renders one request as an API document section. It reads
// the same fields the request editor shows (params, headers, body, field table,
// response doc), so a generated document cannot disagree with the request it
// came from — which is the failure mode of a hand-written spec.
func requestDocMarkdown(r *Request) string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	title := strings.TrimSpace(r.Name)
	if title == "" {
		title = T("未命名接口")
	}
	fmt.Fprintf(&b, "## %s\n\n", title)
	if s := strings.TrimSpace(r.Summary); s != "" {
		fmt.Fprintf(&b, "> %s\n\n", s)
	}
	if r.Kind == "grpc" && r.GRPC != nil {
		full := strings.Trim(strings.TrimSuffix(r.GRPC.Service, "/")+"/"+strings.TrimPrefix(r.GRPC.Method, "/"), "/")
		fmt.Fprintf(&b, "`gRPC %s`\n\n", full)
		fmt.Fprintf(&b, T("- 目标：`%s`\n"), r.GRPC.Target)
		if r.GRPC.Proto != "" {
			fmt.Fprintf(&b, "- proto：`%s`\n", r.GRPC.Proto)
		}
		if r.GRPC.Stream == "server" {
			b.WriteString("- 流类型：服务端流\n")
		}
		if msg := strings.TrimSpace(r.GRPC.Message); msg != "" {
			fmt.Fprintf(&b, T("\n**请求消息**\n\n```json\n%s\n```\n\n"), msg)
		}
	} else {
		method := r.Method
		if method == "" {
			method = "GET"
		}
		fmt.Fprintf(&b, "`%s %s`\n\n", strings.ToUpper(method), r.URL)
	}

	if d := strings.TrimSpace(r.Docs); d != "" {
		b.WriteString(d)
		b.WriteString("\n\n")
	}

	writeKVTable(&b, "请求参数（Query）", "参数", "值", enabledOnly(r.Params))
	writeKVTable(&b, "请求头", "Header", "值", enabledOnly(r.Headers))

	switch r.BodyType {
	case "json", "text":
		if body := strings.TrimSpace(r.BodyRaw); body != "" {
			lang := ""
			if r.BodyType == "json" {
				lang = "json"
			}
			fmt.Fprintf(&b, T("**请求体（%s）**\n\n```%s\n%s\n```\n\n"), r.BodyType, lang, body)
		}
	case "form":
		writeKVTable(&b, "表单字段", "字段", "值", enabledOnly(r.BodyForm))
	}

	if len(r.Fields) > 0 {
		b.WriteString("**请求体字段**\n\n")
		b.WriteString("| 字段 | 类型 | 必填 | 说明 | 示例 |\n| --- | --- | --- | --- | --- |\n")
		for _, f := range r.Fields {
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n",
				esc(f.Name), esc(f.Type), yesNo(f.Required), esc(f.Description), esc(f.Example))
		}
		b.WriteString("\n")
	}

	if r.AuthType != "" && r.AuthType != "none" {
		fmt.Fprintf(&b, T("**认证**：%s\n\n"), authDocLine(r))
	}

	if doc := r.RespDoc; doc != nil && !doc.IsEmpty() {
		b.WriteString("### 响应\n\n")
		if doc.Status != 0 {
			fmt.Fprintf(&b, T("- 状态码：`%d`\n"), doc.Status)
		}
		if doc.ContentType != "" {
			fmt.Fprintf(&b, T("- 内容类型：`%s`\n"), doc.ContentType)
		}
		if doc.Type != "" {
			fmt.Fprintf(&b, T("- 返回结构：`%s`\n"), doc.Type)
		}
		if len(doc.Params) > 0 {
			b.WriteString("\n| 字段 | 类型 | 必填 | 说明 | 示例 |\n| --- | --- | --- | --- | --- |\n")
			for _, p := range doc.Params {
				fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n",
					esc(p.FieldName), esc(p.Type), yesNo(p.Required), esc(p.Description), esc(p.Example))
			}
		}
		if s := strings.TrimSpace(doc.Sample); s != "" {
			fmt.Fprintf(&b, T("\n**响应示例**\n\n```json\n%s\n```\n"), s)
		}
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// collectionDocMarkdown generates a document for a whole collection, grouped by
// folder, which is what "导出接口文档" means for a handoff.
func collectionDocMarkdown(c *collection) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, T("# %s 接口文档\n\n"), c.Name)
	reqs := allRequests(c)
	fmt.Fprintf(&b, T("共 %d 个请求。\n\n"), len(reqs))
	byFolder := map[string][]*Request{}
	var order []string
	for _, r := range reqs {
		folder := r.Folder
		if folder == "" {
			folder = T("（根目录）")
		}
		if _, ok := byFolder[folder]; !ok {
			order = append(order, folder)
		}
		byFolder[folder] = append(byFolder[folder], r)
	}
	sort.Strings(order)
	for _, folder := range order {
		fmt.Fprintf(&b, "# %s\n\n", folder)
		for _, r := range byFolder[folder] {
			b.WriteString(requestDocMarkdown(r))
			b.WriteString("\n")
		}
	}
	return b.String()
}

func enabledOnly(kvs []KV) []KV {
	out := make([]KV, 0, len(kvs))
	for _, kv := range kvs {
		if kv.Name == "" || !kv.Enabled {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func writeKVTable(b *strings.Builder, title, keyHead, valHead string, kvs []KV) {
	if len(kvs) == 0 {
		return
	}
	fmt.Fprintf(b, T("**%s**\n\n| %s | %s | 说明 |\n| --- | --- | --- |\n"), title, keyHead, valHead)
	for _, kv := range kvs {
		fmt.Fprintf(b, "| `%s` | %s | %s |\n", esc(kv.Name), esc(kv.Value), esc(kv.Description))
	}
	b.WriteString("\n")
}

func yesNo(v bool) string {
	if v {
		return T("是")
	}
	return T("否")
}

// esc keeps a cell from breaking the table: a pipe or newline inside a value
// would split the row.
func esc(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return strings.TrimSpace(s)
}

func authDocLine(r *Request) string {
	switch r.AuthType {
	case "basic":
		return T("Basic（用户名 `") + r.AuthUser + "`）"
	case "bearer":
		return "Bearer Token"
	case "apikey":
		in := r.AuthIn
		if in == "" {
			in = "header"
		}
		return fmt.Sprintf("API Key `%s`（%s）", r.AuthKey, in)
	case "inherit":
		return T("继承集合公共参数")
	}
	return r.AuthType
}

// openDocGen renders the document into the dialog. Generation is cheap, so it
// runs on open and on demand rather than on every frame.
func (a *app) openDocGen() {
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		a.setStatus(T("请先打开一个请求"), true)
		return
	}
	a.docGenReq = tb.Req
	a.docGenText = requestDocMarkdown(tb.Req)
	a.docGenOpen = true
}

func (a *app) docGenDialog() {
	c := ui.Current()
	_ = c
	appModalAt(&a.docGenOpen, appDialogWide, T("接口文档"), func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.docGenReq == nil {
			ui.Text(T("请先打开一个请求")).Style(style.TextColor(style.Palette.TextMuted))
			// Keep a way out: this branch used to return before the footer.
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.docGenOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("关闭"), T("关闭接口文档")).OnClick(func() {
					a.docGenOpen = false
				})
			})
			return
		}
		ui.Text(T("内容来自当前请求的参数、请求体、字段表与响应文档；修改请求后重新生成即可。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		// Bound the markdown body by what the shell leaves at this window
		// height; a flat 420 pushed the footer past the 88% cap at 800x520.
		bodyMax := float32(420)
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		if sz := c.Size().Get(); sz.Height > 0 {
			winH := sz.Height
			if v := winH*0.88 - appDialogTitleHeight - 2*appDialogBodyPadV - 140; v < bodyMax {
				bodyMax = v
			}
		}
		if bodyMax < 160 {
			bodyMax = 160
		}
		ui.ScrollView().Style(style.MinHeight(160), style.MaxHeight(bodyMax), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Padding(8)).Children(func() {
			ui.Text(a.docGenText).Style(style.Font("monospace"), style.FontSize(11)).Selectable()
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.docGenText, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("重新生成"), T("重新生成接口文档")).OnClick(func() {
				a.docGenText = requestDocMarkdown(a.docGenReq)
			})
			controlButton(T("复制"), T("复制接口文档")).OnClick(func() {
				mygo.Clipboard.WriteText(a.docGenText)
				a.setStatus(T("已复制接口文档"), false)
			})
			controlButton(T("下载 .md"), T("下载接口文档")).OnClick(func() {
				a.saveDocGen()
			})
			ui.Spacer().Style(style.Grow(1))
			controlButton(T("关闭"), T("关闭接口文档")).OnClick(func() {
				a.docGenOpen = false
			})
		})
	})
}

// saveDocGen writes the generated document next to the collection when it has
// a directory, falling back to a save dialog for the in-memory demo collection.
func (a *app) saveDocGen() {
	if strings.TrimSpace(a.docGenText) == "" {
		a.setStatus(T("没有可保存的内容"), true)
		return
	}
	name := T("接口文档.md")
	if a.docGenReq != nil && a.docGenReq.Name != "" {
		name = safeFileName(a.docGenReq.Name) + ".md"
	}
	var path string
	if c := a.currentCollection(); c != nil && c.Dir != "" {
		path = filepath.Join(c.Dir, name)
	} else {
		p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: name})
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		path = p
	}
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte(a.docGenText), 0o644); err != nil {
		a.setStatus(T("保存失败：")+redact.Error(err), true)
		return
	}
	a.setStatus(T("已生成接口文档 ")+redact.Path(path), false)
}
