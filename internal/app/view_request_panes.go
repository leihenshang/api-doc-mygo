package app

// 请求编辑器各分段面板：参数、请求头、变量、脚本、请求体、认证。

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/fields"
	"api-doc-mygo/internal/model"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *app) paramsPane(tab *tab) {
	// 地址栏与参数表互相跟随（见 syncURLAndParams），所以不再需要
	// 「URL → 参数 / 参数 → URL」两个按钮。
	tableHead(T("Query 参数"), func() {
		linkButton(T("批量编辑")).OnClick(func() {
			a.openBulkEdit("query", &tab.Req.Params, T("批量编辑参数"))
		})
	})
	a.kvTable(tab, func() *[]KV { return &tab.Req.Params }, kvTableOpts{key: "query", withDesc: true})
}

func (a *app) headersPane(tab *tab) {
	tableHead(T("请求头部"), func() {
		linkButton(T("批量编辑")).OnClick(func() {
			a.openBulkEdit("header", &tab.Req.Headers, T("批量编辑请求头部"))
		})
	})
	a.kvTable(tab, func() *[]KV { return &tab.Req.Headers }, kvTableOpts{key: "header", withDesc: true})
}

func (a *app) varsPane(tab *tab) {
	ui.Text(T("发送前赋值的变量（值支持双花括号变量）；同名覆盖环境变量。")).
		Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2, 4, 2))
	a.kvTable(tab, func() *[]KV { return &tab.Req.Vars }, kvTableOpts{key: "var"})
	if tab.Req.VarsErr != "" {
		ui.Text(T("部分敏感变量无法解密（本机密钥不可用），已保留原密文：")+tab.Req.VarsErr).
			Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
	}
}

func (a *app) scriptPane(tab *tab) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(T("前置脚本（发送前）")).Style(s.FontSize(12), s.FontWeight(s.Bold))
		f := tab.ensureForms()
		f.textarea("script-pre", tab.Req.ScriptPre, func(v string) {
			tab.Req.ScriptPre = v
			tab.setDirty(true)
		}).Placeholder("bru.setVar('ts', Date.now())").Style(s.Height(96), s.Font("monospace")).Label(T("前置脚本"))
		ui.Text(T("后置脚本（收到响应后）")).Style(s.FontSize(12), s.FontWeight(s.Bold))
		f.textarea("script-post", tab.Req.ScriptPost, func(v string) {
			tab.Req.ScriptPost = v
			tab.setDirty(true)
		}).Placeholder(T("响应回来后执行，例如把字段写入变量")).Style(s.Height(96), s.Font("monospace")).Label(T("后置脚本"))

		ui.Text(T("验证版展示分段与草稿；断言在下方「断言」页即时判定。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

// isPasteInput reports whether an editor input event is the paste gesture,
// either as the system edit command or as the Cmd/Ctrl+V key chord the editor
// maps to Paste.
func isPasteInput(ev editor.InputEvent) bool {
	switch ev.Kind {
	case editor.InputCommand:
		return ev.Text == "paste" || ev.Text == "pasteAndMatchStyle"
	case editor.InputKeyDown:
		return ev.Key == ui.KeyV && ev.Mods&(ui.Cmd|ui.Ctrl) != 0
	}
	return false
}

func (a *app) bodyEditor(tab *tab) {
	c := ui.Current()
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
		isForm := tab.Req.BodyType == "form" || tab.Req.BodyType == "multipart"
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			// The select writes the request's own field back on change, so the
			// choice takes effect at once instead of being compared once at
			// build time.
			tab.ensureForms().selectStr("body-type", tab.Req.BodyType, model.BodyTypes, func(v string) {
				tab.Req.BodyType = v
				tab.setDirty(true)
				tab.touchEditor()
			}).Style(s.Height(appControlHeight), s.Width(150)).Label(T("请求体类型"))
			iconTextBtn := func(icon *ui.SVG, label, text string, onClick func()) ui.Element {
				b := ui.ButtonBase().Label(label).Tooltip(label).
					Style(s.Height(26), s.Padding(0, 8), s.Gap(5), s.Radius(appControlRadius),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).
					Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
				b.Children(func() {
					ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
					ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
				})
				b.OnClick(onClick)
				return b
			}
			if !isForm {
				iconTextBtn(iconConvert, T("生成数据表格"), T("转换"), func() {
					if derived, err := fields.Derive(tab.Req.BodyRaw); err == nil {
						tab.Req.Fields = derived
						tab.BodyMode = 1
						tab.touchRows()
						tab.setDirty(true)
						tab.touchEditor()
						a.setStatus(fmt.Sprintf(T("生成 %d 个字段"), len(derived)), false)
					} else {
						a.setStatus(err.Error(), true)
					}
				})
			}
			iconTextBtn(iconFormat, T("格式化请求体"), T("格式化"), func() {
				a.formatRequestBody(tab)
			})
			iconTextBtn(iconCopy, T("复制请求体"), T("复制"), func() {
				mygo.Clipboard.WriteText(tab.Req.BodyRaw)
				a.setStatus(T("已复制请求体"), false)
			})
			ui.Spacer().Style(s.Grow(1))
		})
		if isForm {
			ui.Text(T("表单字段（multipart 的值为文件路径时按文件发送）")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			a.kvTable(tab, func() *[]KV { return &tab.Req.BodyForm }, kvTableOpts{
				key: "form", withDesc: true, files: tab.Req.BodyType == "multipart",
			})
			return
		}
		if tab.Req.BodyType == "none" {
			// Typing content and then switching the type back to "none" left it
			// invisible: the body was not sent and nothing said why.
			if strings.TrimSpace(tab.Req.BodyRaw) != "" {
				ui.Text(T("类型为「无」：下面的内容不会发送。改类型可恢复。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
			ui.Text(T("无请求体（空字符串与 none 同义）")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		// The body editor and the field table stack the same way as the
		// response sample and its fields: data on top, table directly below.
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			if tab.BodyHL == nil {
				tab.BodyHL = newJSONHighlight(tab.Req.BodyRaw, T("请求体内容"), T("输入 JSON / XML / 表单内容，可用 {{变量}}"))
			}
			h := tab.BodyHL
			h.onEdit = func() { tab.setDirty(true) }
			h.sync(&tab.Req.BodyRaw, &tab.Dirty)
			h.bind(&tab.Req.BodyRaw, &tab.Dirty)
			h.applyLanguage(tab.Req.BodyType == "json")
			// The enclosing section Dynamic subscribes to the line-number signal, so
			// reading the value here is deliberate: a tick rebuilds the pane with
			// the new gutter setting.
			h.applyTheme(ui.Untrack(c.Theme), a.lineNumbers.Peek())
			// Pasting into the body re-detects its type from the resulting text.
			h.state.OnInput = func(ev editor.InputEvent) bool {
				if isPasteInput(ev) {
					h.pastePending = true
				}
				return false
			}
			h.onPaste = func(text string) {
				if a.prefs.NoAutoDetectType {
					return
				}
				kind := detectBodyType(text)
				if kind == "" || kind == tab.Req.BodyType {
					return
				}
				tab.Req.BodyType = kind
				tab.ensureForms().strs.sync("body-type", kind)
				tab.setDirty(true)
				tab.touchEditor()
			}
			h.view(&tab.bodyEditHeight)
			// 字段表格直接跟在「请求体」输入框下方，与响应字段保持同一排版。
			a.fieldTable(tab)
		})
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
//
// The rows bind persistent cell signals kept on the tab (form_cells.go) and
// their actions write the model through the selector at the time they run, so
// the table follows the request even after an undo swapped it.
func (a *app) fieldTable(tab *tab) {
	if tab == nil {
		return
	}
	rowsFn := func() *[]Field { return &tab.Req.Fields }
	rowsSig := tab.rowsSignal()
	cells := tab.fieldCellSet()
	touch := func() {
		tab.setDirty(true)
		tab.touchRows()
	}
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
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			// The cell state starts in line with the model (the build is the
			// component's body, where a row's signals may be made), and a
			// Watch on the row revision reconciles whenever a row is added,
			// removed or changed elsewhere, then bumps the synced signal the
			// list reads.
			cells.reconcile(*rowsFn())
			first := true
			ui.WatchFunc(func() int { return rowsSig.Get() }, func(_, _ int) {
				if first {
					first = false
					return
				}
				cells.reconcile(*rowsFn())
				cells.synced.Set(cells.synced.Peek() + 1)
			}, nil)
			ui.Show(func() bool {
				rowsSig.Get()
				return len(*rowsFn()) == 0
			}, func() {
				ui.Text(T("没有字段表。可在请求体写 JSON，然后点「转换」按钮。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
			})
			items := func() []rowItem {
				cells.synced.Get()
				return cells.list(*rowsFn())
			}
			ui.For(items, func(it rowItem) string { return it.key }, func(it rowItem) {
				cell := cells.cell(it)
				if cell == nil {
					return
				}
				a.fieldRow(tab, rowsFn, cell, touch, widths, cols, it)
			})
		})
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		linkButton(T("添加字段")).OnClick(func() {
			rs := rowsFn()
			*rs = append(*rs, Field{Type: "string", Required: true})
			touch()
		})
		ui.Text(func() string {
			rowsSig.Get()
			return Tf("共 %d 个字段", len(*rowsFn()))
		}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

// fieldRow draws one row of the body field table, binding the row's persistent
// cells and writing the model by the row's place when the handler runs.
func (a *app) fieldRow(tab *tab, rowsFn func() *[]Field, cell *fieldRowCells, touch func(), widths []*ui.Signal[float32], cols []tableCol, it rowItem) {
	i := it.idx
	key := it.key
	row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
	if i < len(*rowsFn())-1 {
		row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
	}
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		tableCols(widths, cols, 0, func(ci int) {
			tableBodyCell(func() {
				switch cols[ci].slot {
				case "name":
					a.rowCellText(tab, cell.name, fmt.Sprintf(T("字段名 %d"), i+1), key, rowsFn, func(r *Field, v string) { r.Name = v }, func(v string) { cell.mName = v }, -1)
				case "type":
					a.rowCellText(tab, cell.typ, fmt.Sprintf(T("字段类型 %d"), i+1), key, rowsFn, func(r *Field, v string) { r.Type = v }, func(v string) { cell.mTyp = v }, -1)
				case "required":
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
						ui.Checkbox(cell.required, "").Label(fmt.Sprintf(T("字段必填 %d"), i+1))
						watchEveryChange(cell.required.Get, func(v bool) {
							if j := rowPosOf(key); j >= 0 && j < len(*rowsFn()) {
								(*rowsFn())[j].Required = v
							}
							cell.mRequired = v
							if tab != nil {
								tab.setDirty(true)
							}
						})
					})
				case "example":
					a.rowCellText(tab, cell.example, fmt.Sprintf(T("字段示例 %d"), i+1), key, rowsFn, func(r *Field, v string) { r.Example = v }, func(v string) { cell.mExample = v }, -1)
				case "desc":
					a.rowCellText(tab, cell.desc, fmt.Sprintf(T("字段说明 %d"), i+1), key, rowsFn, func(r *Field, v string) { r.Description = v }, func(v string) { cell.mDesc = v }, -1)
				}
			})
		})
		del := ui.ButtonBase().Label(fmt.Sprintf(T("删除字段%d"), i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(func() bool { return !hovered.Get() })
		del.Style(ui.LiveOpacity(func() float32 {
			if hovered.Get() {
				return 1
			}
			return 0
		}))
		del.Children(func() {
			ui.Icon(iconTrash).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Danger)))
		})
		del.OnClick(func() {
			rs := rowsFn()
			if j := rowPosOf(key); j >= 0 && j < len(*rs) {
				*rs = append((*rs)[:j], (*rs)[j+1:]...)
				touch()
			}
		})
	})
}

// rowCellText builds one text cell bound to sig and writing rowsFn's row by
// place. w > 0 makes it a fixed-width field (the assertions table's 名称),
// w < 0 the flexible fill cell of the field tables, and w == 0 the growing
// expression field; each keeps the styles the old helpers drew.
func (a *app) rowCellText[T any](tab *tab, sig *ui.Signal[string], label, key string, rowsFn func() *[]T, set func(*T, string), snap func(string), w float32) {
	in := textInputSignal(sig).Label(label)
	in.Style(s.FontSize(11.5), s.Height(26), s.Padding(2, 8), s.Background(s.Palette.
		Background), s.BorderWidth(1.5), s.BorderColor(s.Palette.
		Border), s.MinWidth(0))
	switch {
	case w > 0:
		in.Style(s.Width(w), s.NoShrink(true))
	case w < 0:
		in.Style(s.Grow(1), s.Shrink(1))
	default:
		in.Style(s.Grow(1)).Style(s.MinWidth(100))
	}
	a.attachVarTooltip(tab, in.Element, sig.Peek())
	// The field writes its signal directly; the watch carries the edit into
	// the model row (the row's cells are remade when the model moves under
	// them, so each change after the first subscription is a real edit).
	watchEveryChange(sig.Get, func(v string) {
		rs := rowsFn()
		if j := rowPosOf(key); j >= 0 && j < len(*rs) {
			set(&(*rs)[j], v)
		}
		snap(v)
		if tab != nil {
			tab.setDirty(true)
		}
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
			tab.ensureForms().selectStr("auth-type", tab.Req.AuthType, model.AuthTypes, func(v string) {
				tab.Req.AuthType = v
				tab.setDirty(true)
				tab.touchEditor()
			}).Style(s.Height(appControlHeight), s.Width(200)).Label(T("认证方式"))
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
				in := tab.ensureForms().input("auth-user", tab.Req.AuthUser, func(v string) { tab.Req.AuthUser = v; tab.setDirty(true) }).Label(T("用户名")).Placeholder(T("用户名")).Style(s.Grow(1), s.MinWidth(120))
				a.attachVarTooltip(tab, in.Element, tab.Req.AuthUser)
			})
			formRow(T("密码"), func() {
				in := tab.ensureForms().input("auth-pass", tab.Req.AuthPass, func(v string) { tab.Req.AuthPass = v; tab.setDirty(true) }).Label(T("密码")).Placeholder(T("密码")).Style(s.Grow(1), s.MinWidth(120))
				a.attachVarTooltip(tab, in.Element, tab.Req.AuthPass)
			})
		case "bearer":
			// 行标签与输入框的可访问名都写「令牌」：一个说 Token、一个说令牌，
			// 读屏念出来对不上，按名字定位控件的测试也会两处两样。
			formRow(T("令牌"), func() {
				in := tab.ensureForms().input("auth-token", tab.Req.AuthToken, func(v string) { tab.Req.AuthToken = v; tab.setDirty(true) }).Label(T("令牌")).Placeholder(T("Bearer token，可用 {{token}}")).Style(s.Grow(1), s.MinWidth(120))
				a.attachVarTooltip(tab, in.Element, tab.Req.AuthToken)
			})
		case "apikey":
			formRow(T("键名"), func() {
				in := tab.ensureForms().input("auth-key", tab.Req.AuthKey, func(v string) { tab.Req.AuthKey = v; tab.setDirty(true) }).Label(T("键名")).Placeholder("X-API-Key").Style(s.Width(200))
				a.attachVarTooltip(tab, in.Element, tab.Req.AuthKey)
			})
			formRow(T("键值"), func() {
				in := tab.ensureForms().input("auth-value", tab.Req.AuthValue, func(v string) { tab.Req.AuthValue = v; tab.setDirty(true) }).Label(T("键值")).Placeholder("{{apikey}}").Style(s.Grow(1), s.MinWidth(120))
				a.attachVarTooltip(tab, in.Element, tab.Req.AuthValue)
			})
			formRow(T("位置"), func() {
				loc := tab.Req.AuthIn
				if loc == "" {
					loc = "header"
				}
				// The choice is written back on change: assigning the copy right
				// after the call did nothing, since the picker only changes it
				// when the user picks.
				tab.ensureForms().selectStr("auth-in", loc, model.AuthLocations, func(v string) {
					tab.Req.AuthIn = v
					tab.setDirty(true)
				}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("位置"))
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
	tab.setDirty(true)
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化请求体（可撤销）"), false)
}
