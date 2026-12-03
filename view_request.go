package main

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/fields"
	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

var requestSections = []string{"参数", "请求体", "请求头部", "认证", "响应字段", "变量", "脚本", "断言", "文档"}
var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
var bodyTypes = []string{"none", "json", "text", "form"}
var authTypes = []string{"none", "basic", "bearer", "apikey"}

func (a *app) requestPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		method := tab.Req.Method
		ui.Select(c, &method, methods).Width(100).Label("请求方法")
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
		a.urlInput(c, tab)
		sendLabel := "发送"
		if tab.Sending {
			sendLabel = "发送中…"
			ui.Spinner(c).Width(16)
		}
		if ui.PrimaryButton(c, sendLabel).Label("发送").Disabled(tab.Sending).Clicked() {
			a.send()
		}
		if ui.Button(c, "保存").Label("保存").Clicked() {
			a.saveActive()
		}
		if ui.Button(c, "另存为").Label("另存为").Clicked() {
			a.saveAsOpen = true
			a.saveAsName = tab.Req.Name
		}
	})
	// Variable chips: highlight {{var}} and show its resolved value.
	a.varChips(c, tab)
	ui.Tabs(c, &tab.Section, requestSections...).Label("请求分段").Wrap()
	ui.Scroll(c).Grow(1).Padding(6, 2).Children(func() {
		switch tab.Section {
		case 0:
			kvEditor(c, "query", &tab.Req.Params, tab, false)
		case 1:
			a.bodyEditor(c, tab)
		case 2:
			kvEditor(c, "header", &tab.Req.Headers, tab, false)
		case 3:
			a.authEditor(c, tab)
		case 4:
			fieldTable(c, tab.Req.Fields)
		case 5:
			kvEditor(c, "var", &tab.Req.Vars, tab, false)
		case 6:
			ui.Column(c).Fill().Gap(8).Children(func() {
				ui.Text(c, "前置脚本（发送前）").FontSize(12).Bold()
				ui.TextArea(c, &tab.Req.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").Height(80).Font("monospace").Label("前置脚本")
				ui.Text(c, "后置脚本（收到响应后）").FontSize(12).Bold()
				ui.TextArea(c, &tab.Req.ScriptPost).Height(80).Font("monospace").Label("后置脚本")
				ui.Text(c, "验证版展示分段与草稿；断言在下方「断言」页即时判定。").FontSize(11).TextColor(t.TextMuted)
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
			ui.Segmented(c, &tab.DocsMode, "编辑", "预览").Label("文档显示")
			ui.Text(c, "Markdown · 支持 mermaid").FontSize(11).TextColor(t.TextMuted).
				Grow(1).MinWidth(0).SingleLine()
		})
		if tab.DocsMode == 1 {
			if strings.TrimSpace(tab.Req.Docs) == "" {
				ui.Text(c, "还没有文档内容。切到「编辑」写 Markdown。").
					FontSize(12).TextColor(t.TextMuted).Margin(ui.Auto)
				return
			}
			ui.Box(c).FillWidth().Padding(10, 12).Border(1, t.Border).Radius(t.Radius).
				Background(t.Background).Children(func() {
				markdown.View(c, tab.Req.Docs, appMermaidOptions)
			})
			return
		}
		ui.TextArea(c, &tab.Req.Docs).Placeholder("## 说明").
			Fill().MinHeight(180).Font("monospace").Label("文档").
			OnChange(func() { tab.Dirty = true })
	})
}

// urlInput is the experimental URL field. With highlighting on it uses a
// small code editor so {{var}} stays colored while the text remains fully
// editable; the toggle falls back to the original plain text input.
func (a *app) urlInput(c *ui.Context, tab *tab) {
	if !a.urlHighlight {
		in := ui.TextInput(c, &tab.Req.URL).Placeholder("http://127.0.0.1:2027/echo").Grow(1).Label("请求地址")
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
	h.applyTheme(c, a, tab)
	t := c.Theme()
	ui.Box(c).Grow(1).MinWidth(0).Padding(4, 8).Background(t.Surface).Radius(6).Children(func() {
		editor.View(c, h.state).Grow(1).FillWidth()
	})
}

// varValueWithSource resolves a request-level variable first, then the
// active environment, matching client.resolve's precedence. The source is
// shown in the URL variable hover.
func (a *app) varValueWithSource(tab *tab, name string) (string, bool, string) {
	if value, ok := requestVar(tab.Req.Vars, name); ok {
		return value, true, "请求变量"
	}
	if env := a.currentEnv(); env != nil {
		if value, ok := env.value(name); ok {
			return value, true, "环境 " + env.Name
		}
	}
	return "", false, "未定义"
}

func (a *app) varValue(tab *tab, name string) (string, bool) {
	value, ok, _ := a.varValueWithSource(tab, name)
	return value, ok
}

func (a *app) varChips(c *ui.Context, tab *tab) {
	t := c.Theme()
	matches := varPattern.FindAllStringSubmatch(tab.Req.URL, -1)
	if len(matches) == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Text(c, "变量").FontSize(11).TextColor(t.TextMuted)
		shown := 0
		for _, m := range matches {
			if shown >= 4 {
				break
			}
			name := strings.TrimSpace(m[1])
			value, ok := a.varValue(tab, name)
			label := name + " = " + value
			if !ok {
				label = name + " = 未定义"
			}
			ui.Text(c, label).FontSize(11).Padding(3, 8).Background(t.Surface).Radius(10).TextColor(t.TextMuted)
			shown++
		}
		if len(matches) > shown {
			ui.Textf(c, "+%d", len(matches)-shown).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

func kvEditor(c *ui.Context, key string, rows *[]KV, tab *tab, withDescription bool) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).Gap(6).PaddingX(6).Children(func() {
			ui.Text(c, "启用").Width(42).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, "名称").Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, "值").Grow(2).FontSize(11).TextColor(t.TextMuted)
			if withDescription {
				ui.Text(c, "说明").Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Text(c, "").Width(24)
		})
		for i := range *rows {
			i := i
			c.Key(fmt.Sprintf("%s-%d", key, i))
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &(*rows)[i].Enabled, "").Label(fmt.Sprintf("%s 启用 %d", key, i+1)).Width(42)
				ui.TextInput(c, &(*rows)[i].Name).Placeholder("名称").Grow(1).Label(fmt.Sprintf("%s 名称 %d", key, i+1))
				ui.TextInput(c, &(*rows)[i].Value).Placeholder("值").Grow(2).Label(fmt.Sprintf("%s 值 %d", key, i+1))
				if withDescription {
					ui.TextInput(c, &(*rows)[i].Description).Placeholder("说明").Grow(1).Label(fmt.Sprintf("%s 说明 %d", key, i+1))
				}
				if iconbutton.Button(c, iconClose, fmt.Sprintf("删除%s%d", key, i+1)).Clicked() {
					*rows = append((*rows)[:i], (*rows)[i+1:]...)
					tab.Dirty = true
				}
			})
		}
		if ui.Button(c, "+ 添加一行").Label("添加" + key).Clicked() {
			*rows = append(*rows, KV{Enabled: true})
			tab.Dirty = true
		}
	})
}

func fieldTable(c *ui.Context, fields []Field) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).Gap(6).PaddingX(6).Children(func() {
			for _, h := range []string{"字段名", "类型", "必填", "示例", "说明"} {
				ui.Text(c, h).Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
		})
		for _, f := range fields {
			ui.Row(c).Gap(6).PaddingX(6).Children(func() {
				ui.Text(c, f.Name).Grow(1).FontSize(12)
				ui.Text(c, f.Type).Grow(1).FontSize(12)
				ui.Text(c, map[bool]string{true: "是", false: "否"}[f.Required]).Grow(1).FontSize(12)
				ui.Text(c, f.Example).Grow(1).FontSize(12)
				ui.Text(c, f.Description).Grow(1).FontSize(12)
			})
		}
		if len(fields) == 0 {
			ui.Text(c, "没有字段表。可在请求体写 JSON，然后点「从请求体生成字段」。").FontSize(11).TextColor(t.TextMuted).Padding(8)
		}
	})
}

func (a *app) bodyEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "类型").FontSize(12)
			bt := tab.Req.BodyType
			ui.Select(c, &bt, bodyTypes).Width(130).Label("请求体类型")
			if bt != tab.Req.BodyType {
				tab.Req.BodyType = bt
				tab.Dirty = true
			}
			if ui.Button(c, "从请求体生成字段").Label("从请求体生成字段").Clicked() {
				if derived, err := fields.Derive(tab.Req.BodyRaw); err == nil {
					tab.Req.Fields = derived
					tab.Dirty = true
					a.setStatus(fmt.Sprintf("生成 %d 个字段", len(derived)), false)
				} else {
					a.setStatus(err.Error(), true)
				}
			}
		})
		if tab.Req.BodyType == "none" {
			ui.Text(c, "无请求体（空字符串与 none 同义）").FontSize(12).TextColor(t.TextMuted)
		} else {
			ui.TextArea(c, &tab.Req.BodyRaw).Fill().MinHeight(160).Font("monospace").Label("请求体内容")
		}
		ui.Text(c, "请求体字段").Bold().FontSize(12)
		fieldTable(c, tab.Req.Fields)
	})
}

func (a *app) authEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "类型").FontSize(12)
			at := tab.Req.AuthType
			ui.Select(c, &at, authTypes).Width(130).Label("认证类型")
			if at != tab.Req.AuthType {
				tab.Req.AuthType = at
				tab.Dirty = true
			}
		})
		switch tab.Req.AuthType {
		case "basic":
			ui.TextInput(c, &tab.Req.AuthUser).Label("用户名").Placeholder("用户名").Width(260)
			ui.TextInput(c, &tab.Req.AuthPass).Label("密码").Placeholder("密码").Width(260)
		case "bearer":
			ui.TextInput(c, &tab.Req.AuthToken).Label("令牌").Placeholder("Bearer token，可用 {{token}}").Width(320)
		case "apikey":
			ui.TextInput(c, &tab.Req.AuthKey).Label("键名").Placeholder("X-API-Key").Width(200)
			ui.TextInput(c, &tab.Req.AuthValue).Label("键值").Placeholder("{{apikey}}").Width(260)
			loc := tab.Req.AuthIn
			if loc == "" {
				loc = "header"
			}
			ui.Select(c, &loc, []string{"header", "query"}).Width(100).Label("位置")
			tab.Req.AuthIn = loc
		default:
			ui.Text(c, "不发送认证信息。").FontSize(12).TextColor(t.TextMuted)
		}
		ui.Text(c, "认证值中的 {{变量}} 在发送前替换。").FontSize(11).TextColor(t.TextMuted)
	})
}

func assertEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(6).Children(func() {
		for i := range tab.Req.Assertions {
			i := i
			c.Key(fmt.Sprintf("assert-%d", i))
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &tab.Req.Assertions[i].Name).Placeholder("名称").Grow(1).Label(fmt.Sprintf("断言名称 %d", i+1))
				ui.TextInput(c, &tab.Req.Assertions[i].Expr).Placeholder("response.status === 200").Grow(2).Label(fmt.Sprintf("断言表达式 %d", i+1))
				if iconbutton.Button(c, iconClose, fmt.Sprintf("删除断言%d", i+1)).Clicked() {
					tab.Req.Assertions = append(tab.Req.Assertions[:i], tab.Req.Assertions[i+1:]...)
					tab.Dirty = true
				}
			})
		}
		if ui.Button(c, "+ 添加断言").Label("添加断言").Clicked() {
			tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Expr: "response.status === 200"})
			tab.Dirty = true
		}
		ui.Text(c, "支持 response.status、response.json.路径、response.body contains。").FontSize(11).TextColor(t.TextMuted)
		if tab.Res != nil {
			ui.Textf(c, "上次结果：%d / %d 通过", tab.Res.Passed, tab.Res.Passed+tab.Res.Failed).FontSize(12).TextColor(t.TextMuted)
		}
	})
}
