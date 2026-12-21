package app

// 请求编辑器各分段面板：参数、请求头、变量、脚本、请求体、认证。

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) paramsPane(c *ui.Context, tab *tab) {
	// 地址栏与参数表互相跟随（见 syncURLAndParams），所以不再需要
	// 「URL → 参数 / 参数 → URL」两个按钮。
	tableHead(c, T("Query 参数"), func() {
		if linkButton(c, T("批量编辑")).Clicked() {
			a.openBulkEdit("query", &tab.Req.Params, T("批量编辑参数"))
		}
	})
	a.kvTable(c, tab, &tab.Req.Params, kvTableOpts{key: "query", withDesc: true})
}

func (a *app) headersPane(c *ui.Context, tab *tab) {
	tableHead(c, T("请求头部"), func() {
		if linkButton(c, T("批量编辑")).Clicked() {
			a.openBulkEdit("header", &tab.Req.Headers, T("批量编辑请求头部"))
		}
	})
	a.kvTable(c, tab, &tab.Req.Headers, kvTableOpts{key: "header", withDesc: true})
}

func (a *app) varsPane(c *ui.Context, tab *tab) {
	ui.Text(c, T("发送前赋值的变量（值支持双花括号变量）；同名覆盖环境变量。")).
		FontSize(11).TextColor(c.Theme().TextMuted).Padding(0, 2, 4, 2)
	a.kvTable(c, tab, &tab.Req.Vars, kvTableOpts{key: "var"})
}

func (a *app) scriptPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, T("前置脚本（发送前）")).FontSize(12).Bold()
		ui.TextArea(c, &tab.Req.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").Height(96).Font("monospace").Label(T("前置脚本"))
		ui.Text(c, T("后置脚本（收到响应后）")).FontSize(12).Bold()
		ui.TextArea(c, &tab.Req.ScriptPost).Height(96).Font("monospace").Label(T("后置脚本")).
			Placeholder(T("响应回来后执行，例如把字段写入变量"))
		ui.Text(c, T("验证版展示分段与草稿；断言在下方「断言」页即时判定。")).FontSize(11).TextColor(t.TextMuted)
	})
}

func (a *app) bodyEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			bt := tab.Req.BodyType
			ui.Select(c, &bt, bodyTypes).Height(appControlHeight).Width(150).Label(T("请求体类型"))
			if bt != tab.Req.BodyType {
				tab.Req.BodyType = bt
				tab.Dirty = true
			}
			if ui.Button(c, T("格式化")).Label(T("格式化请求体")).Height(26).Clicked() {
				a.formatRequestBody(tab)
			}
			if ui.Button(c, T("复制")).Label(T("复制请求体")).Height(26).Clicked() {
				mygo.Clipboard.WriteText(tab.Req.BodyRaw)
				a.setStatus(T("已复制请求体"), false)
			}
		})
		if tab.Req.BodyType == "form" || tab.Req.BodyType == "multipart" {
			ui.Text(c, T("表单字段（multipart 的值为文件路径时按文件发送）")).FontSize(11).TextColor(t.TextMuted)
			a.kvTable(c, tab, &tab.Req.BodyForm, kvTableOpts{
				key: "form", withDesc: true, files: tab.Req.BodyType == "multipart",
			})
			return
		}
		// 原文 / 字段表格 are two views of one body, not two stacked blocks: the
		// field table used to hang under the text area and pushed it out of the
		// pane as soon as the fields ran long.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			compactSegmented(c, &tab.BodyMode, T("原文"), T("字段表格")).Label(T("请求体显示"))
			ui.Switch(c, &tab.BodyTreeOn).Label(T("树形"))
			ui.Text(c, T("树形")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("生成数据表格")).Height(26).Clicked() {
				if derived, err := fields.Derive(tab.Req.BodyRaw); err == nil {
					tab.Req.Fields = derived
					tab.BodyMode = 1
					tab.Dirty = true
					a.setStatus(fmt.Sprintf(T("生成 %d 个字段"), len(derived)), false)
				} else {
					a.setStatus(err.Error(), true)
				}
			}
		})
		if tab.Req.BodyType == "none" {
			// Typing content and then switching the type back to "none" left it
			// invisible: the body was not sent and nothing said why.
			if strings.TrimSpace(tab.Req.BodyRaw) != "" {
				ui.Text(c, T("类型为「无」：下面的内容不会发送。改类型可恢复。")).
					FontSize(11).TextColor(t.Danger)
			}
			ui.Text(c, T("无请求体（空字符串与 none 同义）")).FontSize(11).TextColor(t.TextMuted)
		}
		if tab.BodyMode == 1 {
			a.fieldTable(c, &tab.Req.Fields, tab)
			return
		}
		// 树形 is the same JSON tree the response pane draws, reused here so a
		// large body is browsable without editing raw text. Non-JSON content
		// falls back to the source editor with a hint.
		if tab.BodyTreeOn && jsonTreePane(c, &tab.bodyTree, tab.Req.BodyRaw, 240) {
			return
		}
		if tab.BodyHL == nil {
			tab.BodyHL = newJSONHighlight(tab.Req.BodyRaw, T("请求体内容"), T("输入 JSON / XML / 表单内容，可用 {{变量}}"))
		}
		h := tab.BodyHL
		h.sync(&tab.Req.BodyRaw, &tab.Dirty)
		h.applyLanguage(tab.Req.BodyType == "json")
		h.applyTheme(c.Theme(), a.lineNumbers)
		h.view(c, &tab.bodyEditHeight)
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
func (a *app) fieldTable(c *ui.Context, fields *[]Field, tab *tab) {
	t := c.Theme()
	cols := fieldTableCols()
	widths := tableColWidths(tab, "fields", cols)
	ui.Column(c).FillWidth().Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			tableCols(c, widths, cols, 0, func(c *ui.Context, i int) {
				tableHeadCell(c, cols[i])
			})
			ui.Box(c).Width(20)
		})
		ui.Scroll(c).FillWidth().Height(240).Children(func() {
			if len(*fields) == 0 {
				ui.Text(c, T("没有字段表。可在请求体写 JSON，然后点「生成数据表格」。")).
					FontSize(11).TextColor(t.TextMuted).Padding(10)
			}
			for i := range *fields {
				i := i
				c.Key(fmt.Sprintf("field-%d", i))
				row := ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center)
				if i < len(*fields)-1 {
					row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
				}
				hovered := row.Hovered()
				if hovered {
					row.Background(t.Surface)
				}
				row.Children(func() {
					tableCols(c, widths, cols, 0, func(c *ui.Context, ci int) {
						tableBodyCell(c, func() {
							switch cols[ci].slot {
							case "name":
								a.kvFieldFill(c, tab, &(*fields)[i].Name, fmt.Sprintf(T("字段名 %d"), i+1))
							case "type":
								a.kvFieldFill(c, tab, &(*fields)[i].Type, fmt.Sprintf(T("字段类型 %d"), i+1))
							case "required":
								ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
									ui.Checkbox(c, &(*fields)[i].Required, "").Label(fmt.Sprintf(T("字段必填 %d"), i+1))
								})
							case "example":
								a.kvFieldFill(c, tab, &(*fields)[i].Example, fmt.Sprintf(T("字段示例 %d"), i+1))
							case "desc":
								a.kvFieldFill(c, tab, &(*fields)[i].Description, fmt.Sprintf(T("字段说明 %d"), i+1))
							}
						})
					})
					del := ui.ButtonBase(c).Label(fmt.Sprintf(T("删除字段%d"), i+1)).Width(20).Height(20).
						Radius(5).Justify(ui.Center).AlignItems(ui.Center).IgnoreInput(!hovered)
					opacity := float32(0)
					if hovered {
						opacity = 1
					}
					del.Opacity(opacity)
					del.Children(func() {
						col := t.TextMuted
						if del.Hovered() {
							col = t.Danger
						}
						ui.Icon(c, iconTrash).FontSize(12).TextColor(col)
					})
					if del.Clicked() {
						*fields = append((*fields)[:i], (*fields)[i+1:]...)
						if tab != nil {
							tab.Dirty = true
						}
					}
				})
			}
		})
	})
	ui.Spacer(c).Height(8)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if linkButton(c, T("添加字段")).Clicked() {
			*fields = append(*fields, Field{Type: "string", Required: true})
			if tab != nil {
				tab.Dirty = true
			}
		}
		ui.Textf(c, T("共 %d 个字段"), len(*fields)).FontSize(11).TextColor(t.TextMuted)
	})
}

// formRow is one label and its control in a segment's form: the label keeps a
// fixed column so the controls line up down the pane.
func formRow(c *ui.Context, label string, ctl func()) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(104).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
		ctl()
	})
}

func (a *app) authEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		formRow(c, T("认证方式"), func() {
			at := tab.Req.AuthType
			ui.Select(c, &at, authTypes).Height(appControlHeight).Width(200).Label(T("认证方式"))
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
			formRow(c, T("用户名"), func() {
				a.attachVarTooltip(tab, singleLineInput(c, &tab.Req.AuthUser).Label(T("用户名")).Placeholder(T("用户名")).Grow(1).MinWidth(120), tab.Req.AuthUser)
			})
			formRow(c, T("密码"), func() {
				a.attachVarTooltip(tab, singleLineInput(c, &tab.Req.AuthPass).Label(T("密码")).Placeholder(T("密码")).Grow(1).MinWidth(120), tab.Req.AuthPass)
			})
		case "bearer":
			// 行标签与输入框的可访问名都写「令牌」：一个说 Token、一个说令牌，
			// 读屏念出来对不上，按名字定位控件的测试也会两处两样。
			formRow(c, T("令牌"), func() {
				a.attachVarTooltip(tab, singleLineInput(c, &tab.Req.AuthToken).Label(T("令牌")).Placeholder(T("Bearer token，可用 {{token}}")).Grow(1).MinWidth(120), tab.Req.AuthToken)
			})
		case "apikey":
			formRow(c, T("键名"), func() {
				a.attachVarTooltip(tab, singleLineInput(c, &tab.Req.AuthKey).Label(T("键名")).Placeholder("X-API-Key").Width(200), tab.Req.AuthKey)
			})
			formRow(c, T("键值"), func() {
				a.attachVarTooltip(tab, singleLineInput(c, &tab.Req.AuthValue).Label(T("键值")).Placeholder("{{apikey}}").Grow(1).MinWidth(120), tab.Req.AuthValue)
			})
			formRow(c, T("位置"), func() {
				loc := tab.Req.AuthIn
				if loc == "" {
					loc = "header"
				}
				ui.Select(c, &loc, []string{"header", "query"}).Height(appControlHeight).Width(120).Label(T("位置"))
				tab.Req.AuthIn = loc
			})
		default:
			ui.Text(c, T("不发送认证信息。")).FontSize(12).TextColor(t.TextMuted)
		}
		ui.Text(c, T("认证值中的 {{变量}} 在发送前替换。")).FontSize(11).TextColor(t.TextMuted)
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
	prev := tab.Req.Clone()
	tab.Req.BodyRaw = out
	tab.Dirty = true
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化请求体（可撤销）"), false)
}
