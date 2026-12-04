package main

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/fields"
	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func requestSectionLabels() []string {
	return []string{T("参数"), T("请求体"), T("请求头部"), T("认证"), T("响应字段"), T("变量"), T("脚本"), T("断言"), T("文档")}
}

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
var bodyTypes = []string{"none", "json", "text", "raw", "form", "multipart"}
var authTypes = []string{"none", "inherit", "basic", "bearer", "apikey"}

func (a *app) requestTitle(c *ui.Context, tab *tab) {
	if tab.Req == nil {
		return
	}
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		name := ui.TextInput(c, &tab.Req.Name).Placeholder(T("请求名称")).Label(T("请求名称")).Grow(1).FontSize(14)
		if name.Changed() {
			tab.Dirty = true
		}
		summary := ui.TextInput(c, &tab.Req.Summary).Placeholder(T("概述")).Label(T("请求概述")).Grow(2)
		if summary.Changed() {
			tab.Dirty = true
		}
		if tab.Req.ID != "" {
			ui.Text(c, tab.Req.ID).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Tooltip(tab.Req.ID)
		}
	})
}

func (a *app) requestPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	a.requestTitle(c, tab)
	if tab.Req.Kind == "grpc" {
		a.grpcRequestPane(c, tab)
		return
	}
	if tab.Req.Kind == "sse" || tab.Req.Kind == "websocket" {
		a.streamRequestPane(c, tab)
		return
	}
	// At the minimum window width the method, URL and four buttons do not fit
	// on one line. Splitting on the window width is deliberate: a wrapping row
	// let flexbox squeeze the URL field down to its first token, which is worse
	// than two honest rows.
	width, _ := c.Size()
	narrow := width > 0 && width < appNarrowWidth

	methodPicker := func() {
		method := tab.Req.Method
		ui.Select(c, &method, methods).Width(100).Label(T("请求方法"))
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
	}
	sendButton := func() {
		sendLabel := T("发送")
		if tab.Sending {
			sendLabel = T("发送中…")
			ui.Spinner(c).Width(16)
		}
		if ui.PrimaryButton(c, sendLabel).Label(T("发送")).Disabled(tab.Sending).Clicked() {
			a.send()
		}
	}
	actions := func() {
		if ui.Button(c, T("保存")).Label(T("保存")).Clicked() {
			a.saveActive()
		}
		if ui.Button(c, T("另存为")).Label(T("另存为")).Clicked() {
			a.saveAsOpen = true
			a.saveAsName = tab.Req.Name
		}
		more := ui.Button(c, T("更多")).Label(T("请求更多"))
		more.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(T("复制 cURL")).Chosen() {
				mygo.Clipboard.WriteText(cURLCommand(tab.Req))
				a.setStatus(T("已复制 cURL"), false)
			}
			if m.Item(T("生成代码…")).Chosen() {
				a.openCodeGen(tab)
			}
			if m.Item(T("从 cURL 导入…")).Chosen() {
				a.curlOpen, a.curlText = true, ""
			}
			if m.Item(T("请求设置…")).Chosen() {
				a.reqSettingsOpen = true
			}
			if m.Item(T("生成接口文档…")).Chosen() {
				a.openDocGen()
			}
			m.Separator()
			if m.Item(T("撤销")).Disabled(len(tab.undo) == 0).Chosen() {
				a.undoActive()
			}
			if m.Item(T("重做")).Disabled(len(tab.redo) == 0).Chosen() {
				a.redoActive()
			}
		})
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		methodPicker()
		a.urlInput(c, tab)
		sendButton()
		if !narrow {
			actions()
		}
	})
	if narrow {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(actions)
	}
	// Variable chips: highlight {{var}} and show its resolved value.
	a.varChips(c, tab)
	ui.Tabs(c, &tab.Section, requestSectionLabels()...).Label(T("请求分段")).Wrap()
	ui.Scroll(c).Grow(1).Padding(6, 2).Children(func() {
		switch tab.Section {
		case 0:
			a.urlParamTools(c, tab)
			kvEditor(c, "query", &tab.Req.Params, tab, true)
		case 1:
			a.bodyEditor(c, tab)
		case 2:
			kvEditor(c, "header", &tab.Req.Headers, tab, true)
		case 3:
			a.authEditor(c, tab)
		case 4:
			fieldTable(c, &tab.Req.Fields, tab)
		case 5:
			kvEditor(c, "var", &tab.Req.Vars, tab, false)
		case 6:
			ui.Column(c).Fill().Gap(8).Children(func() {
				ui.Text(c, T("前置脚本（发送前）")).FontSize(12).Bold()
				ui.TextArea(c, &tab.Req.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").Height(80).Font("monospace").Label(T("前置脚本"))
				ui.Text(c, T("后置脚本（收到响应后）")).FontSize(12).Bold()
				ui.TextArea(c, &tab.Req.ScriptPost).Height(80).Font("monospace").Label(T("后置脚本"))
				ui.Text(c, T("验证版展示分段与草稿；断言在下方「断言」页即时判定。")).FontSize(11).TextColor(t.TextMuted)
			})
		case 7:
			assertEditor(c, tab)
		case 8:
			requestDocs(c, tab)
		}
	})
}

// requestDocs edits or previews the request's Markdown docs. Preview shares
// the app's Mermaid options, so a ```mermaid fence in request docs renders
// exactly as it does in a document tab.
func requestDocs(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Segmented(c, &tab.DocsMode, T("编辑"), T("预览")).Label(T("文档显示"))
			ui.Text(c, T("Markdown · 支持 mermaid")).FontSize(11).TextColor(t.TextMuted).
				Grow(1).MinWidth(0).SingleLine()
		})
		if tab.DocsMode == 1 {
			if strings.TrimSpace(tab.Req.Docs) == "" {
				ui.Text(c, T("还没有文档内容。切到「编辑」写 Markdown。")).
					FontSize(12).TextColor(t.TextMuted).Margin(ui.Auto)
				return
			}
			ui.Box(c).FillWidth().Padding(10, 12).Border(1, t.Border).Radius(t.Radius).
				Background(t.Background).Children(func() {
				markdown.View(c, tab.Req.Docs, appMermaidOptions)
			})
			return
		}
		ui.TextArea(c, &tab.Req.Docs).Placeholder(T("## 说明")).
			Fill().MinHeight(180).Font("monospace").Label(T("文档")).
			OnChange(func() { tab.Dirty = true })
	})
}

// urlInput is the experimental URL field. With highlighting on it uses a
// small code editor so {{var}} stays colored while the text remains fully
// editable; the toggle falls back to the original plain text input.
func (a *app) urlInput(c *ui.Context, tab *tab) {
	if !a.urlHighlight {
		in := ui.TextInput(c, &tab.Req.URL).Placeholder("http://127.0.0.1:2027/echo").Grow(1).Shrink(0).MinWidth(200).Label(T("请求地址"))
		if in.Changed() || in.Submitted() {
			tab.Dirty = true
			if in.Submitted() {
				a.send()
			}
		}
		return
	}
	if tab.URLHL == nil {
		tab.URLHL = newURLHighlight(tab.Req.URL)
	}
	h := tab.URLHL
	if a.lineNumbers {
		h.state.LineNumbers = editor.LineNumbersOn
	} else {
		h.state.LineNumbers = editor.LineNumbersOff
	}
	h.sync(tab)
	h.state.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
			h.sync(tab)
			a.send()
			return true
		}
		return false
	}
	h.state.OnHover = func(r editor.HoverRequest) { h.showVarHover(a, tab, r) }
	h.state.OnCompletion = func(r editor.CompletionRequest) { h.showCompletions(a, tab, r) }
	h.applyTheme(c, a, tab)
	t := c.Theme()
	ui.Box(c).Grow(1).MinWidth(0).Padding(4, 8).Background(t.Surface).Radius(6).Label(T("请求地址行")).Children(func() {
		editor.View(c, h.state).Grow(1).FillWidth()
	})
}

// varValueWithSource resolves a request-level variable first, then the active
// environment, then the collection's global mirror. Globals rank last on
// purpose: a project value must be able to override a company-wide default.
// The source is shown in the URL variable hover.
func (a *app) urlParamTools(c *ui.Context, tab *tab) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("URL 与参数")).FontSize(11).TextColor(c.Theme().TextMuted)
		if ui.Button(c, T("URL → 参数")).Label(T("从 URL 同步参数")).Clicked() {
			if err := syncURLToParams(tab.Req); err != nil {
				a.setStatus(err.Error(), true)
			} else {
				tab.Dirty = true
				a.setStatus(T("已从 URL 同步参数"), false)
			}
		}
		if ui.Button(c, T("参数 → URL")).Label(T("写入 URL 参数")).Clicked() {
			if err := syncParamsToURL(tab.Req); err != nil {
				a.setStatus(err.Error(), true)
			} else {
				tab.Dirty = true
				a.setStatus(T("已写入 URL 参数"), false)
			}
		}
	})
}

// urlCompletionItems lists request variables, environment variables and
// builtins whose names start with prefix. The editor inserts Insert after the
// already-typed {{, so the closing braces come with the completion.
func (a *app) urlCompletionItems(tab *tab, prefix string) []editor.Completion {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	seen := map[string]bool{}
	var out []editor.Completion
	add := func(name, detail string) {
		if name == "" || seen[name] || !strings.HasPrefix(strings.ToLower(name), prefix) {
			return
		}
		seen[name] = true
		out = append(out, editor.Completion{Label: name, Detail: detail, Insert: name + "}}", Kind: editor.CompletionVariable})
	}
	if tab != nil && tab.Req != nil {
		for _, v := range tab.Req.Vars {
			if v.Enabled {
				add(v.Name, "请求变量 = "+v.Value)
			}
		}
	}
	if env := a.currentEnv(); env != nil {
		for _, v := range env.Vars {
			if v.Enabled {
				add(v.Name, "环境 "+env.Name+" = "+v.Value)
			}
		}
	}
	for _, name := range []string{"$uuid", "$timestamp", "$isoTimestamp", "$randomInt"} {
		add(name, "内置变量")
	}
	return out
}

func (a *app) varValueWithSource(tab *tab, name string) (string, bool, string) {
	if value, ok := requestVar(tab.Req.Vars, name); ok {
		return value, true, T("请求变量")
	}
	if env := a.currentEnv(); env != nil {
		if value, ok := env.value(name); ok {
			return value, true, T("环境 ") + env.Name
		}
	}
	if col := a.currentCollection(); col != nil {
		if value, ok := a.globalValue(col, name); ok {
			return value, true, T("全局变量")
		}
	}
	return "", false, T("未定义")
}

func (a *app) varValue(tab *tab, name string) (string, bool) {
	value, ok, _ := a.varValueWithSource(tab, name)
	return value, ok
}

func (a *app) varChips(c *ui.Context, tab *tab) {
	t := c.Theme()
	names := requestVarNames(tab)
	if len(names) == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Text(c, T("变量")).FontSize(11).TextColor(t.TextMuted)
		shown := 0
		for _, name := range names {
			if shown >= 4 {
				break
			}
			value, ok, source := a.varValueWithSource(tab, name)
			label := name + " = " + value
			if !ok {
				label = name + " = 未定义"
				source = T("请求变量和环境里都没有")
			}
			ui.Text(c, label).FontSize(11).Padding(3, 8).Background(t.Surface).Radius(10).TextColor(t.TextMuted).
				Tooltip(T("来源：") + source + T("\n值：") + value)
			shown++
		}
		if len(names) > shown {
			ui.Textf(c, "+%d", len(names)-shown).FontSize(11).TextColor(t.TextMuted).
				Tooltip(strings.Join(names[shown:], ", "))
		}
	})
}

// requestVarNames lists {{var}} references across the request, not just the
// URL: query/header rows, body, auth, assertions and scripts all participate.
func requestVarNames(tab *tab) []string {
	if tab == nil || tab.Req == nil {
		return nil
	}
	r := tab.Req
	var texts []string
	texts = append(texts, r.URL, r.BodyRaw, r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.ScriptPre, r.ScriptPost)
	for _, rows := range [][]KV{r.Params, r.Headers, r.Vars, r.BodyForm} {
		for _, row := range rows {
			texts = append(texts, row.Name, row.Value)
		}
	}
	for _, a := range r.Assertions {
		texts = append(texts, a.Name, a.Expr)
	}
	seen := map[string]bool{}
	var out []string
	for _, src := range texts {
		for _, m := range varPattern.FindAllStringSubmatch(src, -1) {
			name := strings.TrimSpace(m[1])
			if i := strings.IndexByte(name, ':'); i >= 0 {
				name = strings.TrimSpace(name[:i])
			}
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

func kvEditor(c *ui.Context, key string, rows *[]KV, tab *tab, withDescription bool, fileMode ...bool) {
	files := len(fileMode) > 0 && fileMode[0]
	t := c.Theme()
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).Gap(6).PaddingX(6).Children(func() {
			ui.Text(c, T("启用")).Width(42).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("名称")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("值")).Grow(2).FontSize(11).TextColor(t.TextMuted)
			if withDescription {
				ui.Text(c, T("说明")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Text(c, "").Width(24)
		})
		for i := range *rows {
			i := i
			c.Key(fmt.Sprintf("%s-%d", key, i))
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &(*rows)[i].Enabled, "").Label(fmt.Sprintf(T("%s 启用 %d"), key, i+1)).Width(42)
				ui.TextInput(c, &(*rows)[i].Name).Placeholder(T("名称")).Grow(1).Label(fmt.Sprintf(T("%s 名称 %d"), key, i+1))
				ui.TextInput(c, &(*rows)[i].Value).Placeholder(T("值")).Grow(2).Label(fmt.Sprintf(T("%s 值 %d"), key, i+1))
				if files {
					isFile := (*rows)[i].Type == "file"
					if ui.Checkbox(c, &isFile, T("文件")).Label(fmt.Sprintf(T("%s 文件 %d"), key, i+1)).Changed() {
						if isFile {
							(*rows)[i].Type = "file"
						} else {
							(*rows)[i].Type = ""
						}
						tab.Dirty = true
					}
					if (*rows)[i].Type == "file" {
						if ui.Button(c, T("选择…")).Width(58).Label(fmt.Sprintf(T("%s 选择文件 %d"), key, i+1)).Clicked() {
							pickUploadPath(c, &(*rows)[i].Value, tab)
						}
					}
				}
				if withDescription {
					ui.TextInput(c, &(*rows)[i].Description).Placeholder(T("说明")).Grow(1).Label(fmt.Sprintf(T("%s 说明 %d"), key, i+1))
				}
				if i > 0 {
					if ui.Button(c, "↑").Label(fmt.Sprintf(T("上移%s%d"), key, i+1)).Width(20).Clicked() {
						(*rows)[i-1], (*rows)[i] = (*rows)[i], (*rows)[i-1]
						tab.Dirty = true
					}
				}
				if i < len(*rows)-1 {
					if ui.Button(c, "↓").Label(fmt.Sprintf(T("下移%s%d"), key, i+1)).Width(20).Clicked() {
						(*rows)[i], (*rows)[i+1] = (*rows)[i+1], (*rows)[i]
						tab.Dirty = true
					}
				}
				if iconbutton.Button(c, iconClose, fmt.Sprintf(T("删除%s%d"), key, i+1)).Clicked() {
					*rows = append((*rows)[:i], (*rows)[i+1:]...)
					tab.Dirty = true
				}
			})
		}
		if ui.Button(c, T("+ 添加一行")).Label(T("添加") + key).Clicked() {
			*rows = append(*rows, KV{Enabled: true})
			tab.Dirty = true
		}
	})
}

// formatRequestBody indents the body in place. The snapshot is pushed before
// the rewrite so 「撤销」 restores the exact previous text.
func (a *app) formatRequestBody(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	kind := tab.Req.BodyType
	if kind == "form" || kind == "multipart" || kind == "none" {
		a.setStatus(T("当前请求体类型没有可格式化的文本"), true)
		return
	}
	out, err := formatBody(tab.Req.BodyRaw, kind)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	prev := tab.Req.clone()
	tab.Req.BodyRaw = out
	tab.Dirty = true
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化请求体（可撤销）"), false)
}

// fieldTable keeps the header and the add button outside the scroll region, so
// a long field list scrolls under a fixed header instead of pushing it away.
// pickUploadFile is a variable so headless tests can answer without a dialog.
var pickUploadFile = func() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: T("选择上传文件"), Multiple: true})
}

// pickUploadPath opens the file chooser and writes the chosen path back into
// the row. The dialog is modal, so running it inside the click handler is the
// same behaviour the user gets from any native file picker.
func pickUploadPath(c *ui.Context, value *string, tab *tab) {
	paths, err := pickUploadFile()
	if err != nil || len(paths) == 0 {
		return
	}
	*value = paths[0]
	tab.Dirty = true
	if c != nil {
		c.Invalidate()
	}
}

func fieldTable(c *ui.Context, fields *[]Field, tab *tab) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).Gap(6).PaddingX(6).Children(func() {
			for _, h := range []string{T("字段名"), T("类型"), T("必填"), T("示例"), T("说明")} {
				ui.Text(c, h).Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Text(c, "").Width(24)
		})
		ui.Scroll(c).FillWidth().Height(240).Children(func() {
			for i := range *fields {
				i := i
				c.Key(fmt.Sprintf("field-%d", i))
				ui.Row(c).Gap(6).PaddingX(6).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &(*fields)[i].Name).Grow(1).Label(fmt.Sprintf(T("字段名 %d"), i+1))
					ui.TextInput(c, &(*fields)[i].Type).Grow(1).Label(fmt.Sprintf(T("字段类型 %d"), i+1))
					ui.Checkbox(c, &(*fields)[i].Required, "").Label(fmt.Sprintf(T("字段必填 %d"), i+1))
					ui.TextInput(c, &(*fields)[i].Example).Grow(1).Label(fmt.Sprintf(T("字段示例 %d"), i+1))
					ui.TextInput(c, &(*fields)[i].Description).Grow(1).Label(fmt.Sprintf(T("字段说明 %d"), i+1))
					if iconbutton.Button(c, iconClose, fmt.Sprintf(T("删除字段%d"), i+1)).Clicked() {
						*fields = append((*fields)[:i], (*fields)[i+1:]...)
						tab.Dirty = true
					}
				})
			}
			if len(*fields) == 0 {
				ui.Text(c, T("没有字段表。可在请求体写 JSON，然后点「从请求体生成字段」。")).
					FontSize(11).TextColor(t.TextMuted).Padding(8)
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingX(6).Children(func() {
			if ui.Button(c, T("+ 添加字段")).Label(T("添加字段")).Clicked() {
				*fields = append(*fields, Field{Type: "string", Required: true})
				tab.Dirty = true
			}
			ui.Textf(c, T("共 %d 个字段"), len(*fields)).FontSize(11).TextColor(t.TextMuted)
		})
	})
}

func (a *app) bodyEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("类型")).FontSize(12)
			bt := tab.Req.BodyType
			ui.Select(c, &bt, bodyTypes).Width(130).Label(T("请求体类型"))
			if bt != tab.Req.BodyType {
				tab.Req.BodyType = bt
				tab.Dirty = true
			}
			if ui.Button(c, T("从请求体生成字段")).Label(T("从请求体生成字段")).Clicked() {
				if derived, err := fields.Derive(tab.Req.BodyRaw); err == nil {
					tab.Req.Fields = derived
					tab.Dirty = true
					a.setStatus(fmt.Sprintf(T("生成 %d 个字段"), len(derived)), false)
				} else {
					a.setStatus(err.Error(), true)
				}
			}
			if ui.Button(c, T("格式化")).Label(T("格式化请求体")).Clicked() {
				a.formatRequestBody(tab)
			}
		})
		switch tab.Req.BodyType {
		case "none":
			ui.Text(c, T("无请求体（空字符串与 none 同义）")).FontSize(12).TextColor(t.TextMuted)
		case "form", "multipart":
			ui.Text(c, T("表单字段（multipart 的值为文件路径时按文件发送）")).FontSize(11).TextColor(t.TextMuted)
			kvEditor(c, "form", &tab.Req.BodyForm, tab, true, tab.Req.BodyType == "multipart")
		default:
			ui.TextArea(c, &tab.Req.BodyRaw).Fill().MinHeight(160).Font("monospace").Label(T("请求体内容"))
		}
		ui.Text(c, T("请求体字段")).Bold().FontSize(12)
		fieldTable(c, &tab.Req.Fields, tab)
	})
}

func (a *app) authEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("类型")).FontSize(12)
			at := tab.Req.AuthType
			ui.Select(c, &at, authTypes).Width(130).Label(T("认证类型"))
			if at != tab.Req.AuthType {
				tab.Req.AuthType = at
				tab.Dirty = true
			}
		})
		switch tab.Req.AuthType {
		case "inherit":
			if tab.Req.DefaultAuth != nil {
				ui.Textf(c, T("继承集合公共认证：%s（请求显式选择其他类型可覆盖）"), tab.Req.DefaultAuth.Type).FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, T("集合未配置公共认证，inherit 等同于 none。")).FontSize(12).TextColor(t.TextMuted)
			}
		case "basic":
			ui.TextInput(c, &tab.Req.AuthUser).Label(T("用户名")).Placeholder(T("用户名")).Width(260)
			ui.TextInput(c, &tab.Req.AuthPass).Label(T("密码")).Placeholder(T("密码")).Width(260)
		case "bearer":
			ui.TextInput(c, &tab.Req.AuthToken).Label(T("令牌")).Placeholder(T("Bearer token，可用 {{token}}")).Width(320)
		case "apikey":
			ui.TextInput(c, &tab.Req.AuthKey).Label(T("键名")).Placeholder("X-API-Key").Width(200)
			ui.TextInput(c, &tab.Req.AuthValue).Label(T("键值")).Placeholder("{{apikey}}").Width(260)
			loc := tab.Req.AuthIn
			if loc == "" {
				loc = "header"
			}
			ui.Select(c, &loc, []string{"header", "query"}).Width(100).Label(T("位置"))
			tab.Req.AuthIn = loc
		default:
			ui.Text(c, T("不发送认证信息。")).FontSize(12).TextColor(t.TextMuted)
		}
		ui.Text(c, T("认证值中的 {{变量}} 在发送前替换。")).FontSize(11).TextColor(t.TextMuted)
	})
}

func assertEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(6).Children(func() {
		for i := range tab.Req.Assertions {
			i := i
			c.Key(fmt.Sprintf("assert-%d", i))
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &tab.Req.Assertions[i].Name).Placeholder(T("名称")).Grow(1).Label(fmt.Sprintf(T("断言名称 %d"), i+1))
				ui.TextInput(c, &tab.Req.Assertions[i].Expr).Placeholder("response.status === 200").Grow(2).Label(fmt.Sprintf(T("断言表达式 %d"), i+1))
				if iconbutton.Button(c, iconClose, fmt.Sprintf(T("删除断言%d"), i+1)).Clicked() {
					tab.Req.Assertions = append(tab.Req.Assertions[:i], tab.Req.Assertions[i+1:]...)
					tab.Dirty = true
				}
			})
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, T("+ 添加断言")).Label(T("添加断言")).Clicked() {
				tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Expr: "response.status === 200"})
				tab.Dirty = true
			}
			ui.Text(c, T("示例")).FontSize(11).TextColor(t.TextMuted)
			for _, sample := range []struct{ label, expr string }{
				{T("状态 200"), "response.status === 200"},
				{T("正文包含"), "response.body contains \"\""},
				{T("JSON 非空"), "response.json.token != \"\""},
			} {
				sample := sample
				if ui.Button(c, sample.label).Label(T("断言示例：") + sample.label).Clicked() {
					tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Name: sample.label, Expr: sample.expr})
					tab.Dirty = true
				}
			}
		})
		ui.Text(c, T("支持 response.status、response.json.路径、response.body contains。")).FontSize(11).TextColor(t.TextMuted)
		if tab.Res != nil {
			ui.Textf(c, T("上次结果：%d / %d 通过"), tab.Res.Passed, tab.Res.Passed+tab.Res.Failed).FontSize(12).TextColor(t.TextMuted)
		}
	})
}
