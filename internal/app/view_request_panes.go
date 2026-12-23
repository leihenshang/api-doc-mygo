package app

// 请求编辑器各分段面板：参数、请求头、变量、脚本、请求体、认证。

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) paramsPane(tab *tab) {
	// 地址栏与参数表互相跟随（见 syncURLAndParams），所以不再需要
	// 「URL → 参数 / 参数 → URL」两个按钮。
	tableHead(T("Query 参数"), func() {
		linkButton(T("批量编辑")).OnClick(func() {
			a.openBulkEdit("query", &tab.Req.Params, T("批量编辑参数"))
		})
	})
	a.kvTable(tab, &tab.Req.Params, kvTableOpts{key: "query", withDesc: true})
}

func (a *app) headersPane(tab *tab) {
	tableHead(T("请求头部"), func() {
		linkButton(T("批量编辑")).OnClick(func() {
			a.openBulkEdit("header", &tab.Req.Headers, T("批量编辑请求头部"))
		})
	})
	a.kvTable(tab, &tab.Req.Headers, kvTableOpts{key: "header", withDesc: true})
}

func (a *app) varsPane(tab *tab) {
	ui.Text(T("发送前赋值的变量（值支持双花括号变量）；同名覆盖环境变量。")).
		Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2, 4, 2))
	a.kvTable(tab, &tab.Req.Vars, kvTableOpts{key: "var"})
}

func (a *app) scriptPane(tab *tab) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(T("前置脚本（发送前）")).Style(s.FontSize(12), s.FontWeight(s.Bold))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep tab.Req.ScriptPre in a *ui.Signal and pass it
		textAreaField(&tab.Req.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").Style(s.Height(96), s.Font("monospace")).Label(T("前置脚本"))
		ui.Text(T("后置脚本（收到响应后）")).Style(s.FontSize(12), s.FontWeight(s.Bold))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep tab.Req.ScriptPost in a *ui.Signal and pass it
		textAreaField(&tab.Req.ScriptPost).
			Placeholder(T("响应回来后执行，例如把字段写入变量")).Style(s.Height(96), s.Font("monospace")).Label(T("后置脚本"))

		ui.Text(T("验证版展示分段与草稿；断言在下方「断言」页即时判定。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) bodyEditor(tab *tab) {
	c := ui.Current()
	_ = c
	// The editor is rebuilt when its type or its view mode changes: the type
	// decides whether there is a source field or a form table, and the segment
	// decides between the source and the field table.
	ui.Dynamic(func() {
		tab.editorSignal().Get()
		a.bodyEditorBody(tab, c)
	})
}

func (a *app) bodyEditorBody(tab *tab, c *ui.Context) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// The select writes the request's own field back on change, so the
			// choice takes effect at once instead of being compared once at
			// build time.
			selectField(&tab.Req.BodyType, bodyTypes).Style(s.Height(appControlHeight), s.Width(150)).Label(T("请求体类型")).
				OnChange(func() {
					tab.Dirty = true
					tab.touchEditor()
				})
			ui.Button(T("格式化")).Label(T("格式化请求体")).Style(s.Height(26)).OnClick(func() {
				a.formatRequestBody(tab)
			})
			ui.Button(T("复制")).Label(T("复制请求体")).Style(s.Height(26)).OnClick(func() {
				mygo.Clipboard.WriteText(tab.Req.BodyRaw)
				a.setStatus(T("已复制请求体"), false)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.Req.BodyType == "form" || tab.Req.BodyType == "multipart" {
			ui.Text(T("表单字段（multipart 的值为文件路径时按文件发送）")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			a.kvTable(tab, &tab.Req.BodyForm, kvTableOpts{
				key: "form", withDesc: true, files: tab.Req.BodyType == "multipart",
			})
			return
		}
		// 原文 / 字段表格 are two views of one body, not two stacked blocks: the
		// field table used to hang under the text area and pushed it out of the
		// pane as soon as the fields ran long.
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			compactSegmented(&tab.BodyMode, T("原文"), T("字段表格")).Label(T("请求体显示")).OnChange(func() {
				tab.touchEditor()
			})
			ui.Switch(tab.bodyTreeOnSignal(), T("树形")).Label(T("树形")).OnChange(func() {
				tab.BodyTreeOn = tab.bodyTreeOnSignal().Get()
			})
			ui.Text(T("树形")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): this handler changes tab.Req.Fields, tab.BodyMode, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(T("生成数据表格")).Style(s.Height(26)).OnClick(func() {
				if derived, err := fields.Derive(tab.Req.BodyRaw); err == nil {
					tab.Req.Fields = derived
					tab.BodyMode = 1
					tab.Dirty = true
					tab.touchEditor()
					a.setStatus(fmt.Sprintf(T("生成 %d 个字段"), len(derived)), false)
				} else {
					a.setStatus(err.Error(), true)
				}
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.Req.BodyType == "none" {
			// Typing content and then switching the type back to "none" left it
			// invisible: the body was not sent and nothing said why.
			if strings.TrimSpace(tab.Req.BodyRaw) != "" {
				ui.Text(T("类型为「无」：下面的内容不会发送。改类型可恢复。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
			ui.Text(T("无请求体（空字符串与 none 同义）")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		if tab.BodyMode == 1 {
			a.fieldTable(&tab.Req.Fields, tab)
			return
		}
		// 树形 is the same JSON tree the response pane draws, reused here so a
		// large body is browsable without editing raw text. Non-JSON content
		// falls back to the source editor with a hint.
		// The tree switch is a signal, so ticking it swaps the tree in without
		// rebuilding the editor (and the caret stays where it was).
		treeUp := false
		ui.Show(func() bool { return tab.bodyTreeOnSignal().Get() }, func() {
			treeUp = jsonTreePane(&tab.bodyTree, tab.Req.BodyRaw, 240)
		})
		if treeUp {
			return
		}
		if tab.BodyHL == nil {
			tab.BodyHL = newJSONHighlight(tab.Req.BodyRaw, T("请求体内容"), T("输入 JSON / XML / 表单内容，可用 {{变量}}"))
		}
		h := tab.BodyHL
		h.sync(&tab.Req.BodyRaw, &tab.Dirty)
		h.bind(&tab.Req.BodyRaw, &tab.Dirty)
		h.applyLanguage(tab.Req.BodyType == "json")
		h.applyTheme(c.Theme(), a.lineNumbers)
		h.view(&tab.bodyEditHeight)
	})
}

// fieldTableCols is the column list of the field table: 字段名, 类型, 必填,
// 示例 and 说明, with 说明 taking the rest of the room.
func fieldTableCols() []tableCol {
	return []tableCol{
		{slot: "name", def: 110, min: 55, head: T("字段名")},
		{slot: "type", def: 80, min: 50, head: T("类型")},
		{slot: "required", def: 44, min: 40, head: T("必填"), center: true},
		// 示例与说明按比例分剩下的宽度：窄窗里等比收缩，不会把说明挤没。
		{slot: "example", def: 45, pct: 45, min: 50, head: T("示例")},
		{slot: "desc", min: 50, head: T("说明")},
	}
}

// fieldTable edits the request body's field list. It keeps the heading row and
// the add button outside the scroll region, so a long list scrolls under a
// fixed header.
func (a *app) fieldTable(fields *[]Field, tab *tab) {
	c := ui.Current()
	_ = c
	cols := fieldTableCols()
	widths := tableColWidths(tab, "fields", cols)
	ui.Column().Style(s.Width(s.Fill), s.Gap(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
		ui.Row().Style(s.Height(30), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			tableCols(widths, cols, 0, func(i int) {
				tableHeadCell(cols[i])
			})
			ui.Box().Style(s.Width(20))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(240)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(*fields) == 0 {
				ui.Text(T("没有字段表。可在请求体写 JSON，然后点「生成数据表格」。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range *fields {
				i := i
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
				if i < len(*fields)-1 {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
					row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
				}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hovered := false
				if hovered {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Style(s.Background(s.Palette.Surface))
				}
				row.Children(func() {
					tableCols(widths, cols, 0, func(ci int) {
						tableBodyCell(func() {
							// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							switch cols[ci].slot {
							case "name":
								a.kvFieldFill(tab, &(*fields)[i].Name, fmt.Sprintf(T("字段名 %d"), i+1))
							case "type":
								a.kvFieldFill(tab, &(*fields)[i].Type, fmt.Sprintf(T("字段类型 %d"), i+1))
							case "required":
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
									// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep (*fields)[i].Required in a *ui.Signal and pass it
									checkboxField(&(*fields)[i].Required, "").Label(fmt.Sprintf(T("字段必填 %d"), i+1))
								})
							case "example":
								a.kvFieldFill(tab, &(*fields)[i].Example, fmt.Sprintf(T("字段示例 %d"), i+1))
							case "desc":
								a.kvFieldFill(tab, &(*fields)[i].Description, fmt.Sprintf(T("字段说明 %d"), i+1))
							}
						})
					})
					del := ui.ButtonBase().Label(fmt.Sprintf(T("删除字段%d"), i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(!hovered)
					opacity := float32(0)
					if hovered {
						opacity = 1
					}
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					del.Style(ui.LiveOpacity(opacity))
					del.Children(func() {
						col := s.Palette.TextMuted
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if false {
							col = s.Palette.Danger
						}
						ui.Icon(iconTrash).Style(s.FontSize(12), s.TextColor(col))
					})
					// TODO(mygo 1.0): this handler changes *fields, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					del.OnClick(func() {
						*fields = append((*fields)[:i], (*fields)[i+1:]...)
						if tab != nil {
							tab.Dirty = true
						}
					})
				})
			}
		})
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		linkButton(T("添加字段")).OnClick(func() {
			*fields = append(*fields, Field{Type: "string", Required: true})
			if tab != nil {
				tab.Dirty = true
			}
		})
		ui.Textf(T("共 %d 个字段"), len(*fields)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

// formRow is one label and its control in a segment's form: the label keeps a
// fixed column so the controls line up down the pane.
func formRow(label string, ctl func()) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.Width(104), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ctl()
	})
}

func (a *app) authEditor(tab *tab) {
	ui.Column().Style(s.Gap(10)).Children(func() {
		formRow(T("认证方式"), func() {
			// The picker writes the request's own field back on change, and the
			// form below is rebuilt for the chosen scheme: the old shape compared
			// a copy once at build time, so switching to bearer/basic/apikey did
			// nothing and their fields never appeared.
			selectField(&tab.Req.AuthType, authTypes).Style(s.Height(appControlHeight), s.Width(200)).Label(T("认证方式")).
				OnChange(func() {
					tab.Dirty = true
					tab.touchEditor()
				})
		})
		ui.Dynamic(func() {
			tab.editorSignal().Get()
			a.authFields(tab)
		})
	})
}

// authFields draws the fields of the request's chosen auth scheme.
func (a *app) authFields(tab *tab) {
	{
		switch tab.Req.AuthType {
		case "inherit":
			if tab.Req.DefaultAuth != nil {
				ui.Textf(T("继承集合公共认证：%s（请求显式选择其他类型可覆盖）"), tab.Req.DefaultAuth.Type).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(T("集合未配置公共认证，inherit 等同于 none。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		case "basic":
			formRow(T("用户名"), func() {
				a.attachVarTooltip(tab, singleLineInput(&tab.Req.AuthUser).Label(T("用户名")).Placeholder(T("用户名")).Style(s.Grow(1), s.MinWidth(120)).Element, tab.Req.AuthUser)
			})
			formRow(T("密码"), func() {
				a.attachVarTooltip(tab, singleLineInput(&tab.Req.AuthPass).Label(T("密码")).Placeholder(T("密码")).Style(s.Grow(1), s.MinWidth(120)).Element, tab.Req.AuthPass)
			})
		case "bearer":
			// 行标签与输入框的可访问名都写「令牌」：一个说 Token、一个说令牌，
			// 读屏念出来对不上，按名字定位控件的测试也会两处两样。
			formRow(T("令牌"), func() {
				a.attachVarTooltip(tab, singleLineInput(&tab.Req.AuthToken).Label(T("令牌")).Placeholder(T("Bearer token，可用 {{token}}")).Style(s.Grow(1), s.MinWidth(120)).Element, tab.Req.AuthToken)
			})
		case "apikey":
			formRow(T("键名"), func() {
				a.attachVarTooltip(tab, singleLineInput(&tab.Req.AuthKey).Label(T("键名")).Placeholder("X-API-Key").Style(s.Width(200)).Element, tab.Req.AuthKey)
			})
			formRow(T("键值"), func() {
				a.attachVarTooltip(tab, singleLineInput(&tab.Req.AuthValue).Label(T("键值")).Placeholder("{{apikey}}").Style(s.Grow(1), s.MinWidth(120)).Element, tab.Req.AuthValue)
			})
			formRow(T("位置"), func() {
				loc := tab.Req.AuthIn
				if loc == "" {
					loc = "header"
				}
				// The choice is written back on change: assigning the copy right
				// after the call did nothing, since the picker only changes it
				// when the user picks.
				selectField(&loc, []string{"header", "query"}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("位置")).
					OnChange(func() {
						tab.Req.AuthIn = loc
						tab.Dirty = true
					})
			})
		default:
			ui.Text(T("不发送认证信息。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		ui.Text(T("认证值中的 {{变量}} 在发送前替换。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	}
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
	prev := tab.Req.Clone()
	tab.Req.BodyRaw = out
	tab.Dirty = true
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化请求体（可撤销）"), false)
}
