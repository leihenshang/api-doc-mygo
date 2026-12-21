package app

// 响应字段、断言与请求文档三个分段。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) responseFieldsPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	doc := tab.Req.EnsureRespDoc()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			compactSegmented(c, &tab.RespFieldsMode, T("响应数据"), T("响应头"), T("字段表格")).
				Label(T("响应字段显示"))
			ui.Spacer(c).Grow(1)
			ui.Text(c, T("响应类型")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
			current := T("未设置")
			if doc.ContentType != "" {
				current = respTypeName(doc.ContentType)
			}
			sel := current
			ui.Select(c, &sel, append([]string{T("未设置")}, respTypeLabels()...)).Height(appControlHeight).Width(104).Label(T("响应类型"))
			if sel != current {
				if sel == T("未设置") {
					doc.ContentType = ""
				} else {
					doc.ContentType = respTypeFromName(sel)
				}
				tab.Dirty = true
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if ui.Button(c, T("生成数据表格")).Height(26).Clicked() {
				if strings.TrimSpace(doc.Sample) == "" {
					a.setStatus(T("先粘贴响应数据，再生成字段表格"), true)
				} else if derived, err := fields.Derive(doc.Sample); err == nil {
					doc.Params = respParamsOf(derived)
					tab.RespFieldsMode = 2
					tab.Dirty = true
					a.setStatus(fmt.Sprintf(T("生成 %d 个字段"), len(derived)), false)
				} else {
					a.setStatus(err.Error(), true)
				}
			}
			if ui.Button(c, T("从当前响应生成")).Height(26).Clicked() {
				a.saveResponseSample(tab)
			}
			ui.Switch(c, &tab.RespSampleTreeOn).Label(T("树形"))
			ui.Text(c, T("树形")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("格式化")).Height(26).Clicked() {
				a.formatResponseSample(tab)
			}
		})
		ui.Text(c, T("响应数据只作用于本页；字段表格需点「生成数据表格」手工派生。JSON/XML 可一键格式化")).
			FontSize(11).TextColor(t.TextMuted)
		switch tab.RespFieldsMode {
		case 1:
			a.kvTable(c, tab, &doc.Headers, kvTableOpts{key: "respheader"})
		case 2:
			a.respParamsTable(c, tab, doc)
		default:
			// 树形 reuses the response pane's JSON tree; anything that is not a
			// JSON object/array falls back to the source editor with a hint.
			if tab.RespSampleTreeOn && jsonTreePane(c, &tab.respSampleTree, doc.Sample, 240) {
				return
			}
			// An empty editor used to be a plain grey rectangle with no hint:
			// it read as a broken control rather than "nothing yet".
			if tab.RespSampleHL == nil {
				tab.RespSampleHL = newJSONHighlight(doc.Sample, T("响应数据"), T("// 发送请求后自动填入；也可直接粘贴 JSON / XML"))
			}
			h := tab.RespSampleHL
			h.sync(&doc.Sample, &tab.Dirty)
			h.applyLanguage(sampleIsJSON(doc))
			h.applyTheme(c.Theme(), a.lineNumbers)
			h.view(c, &tab.sampleEditHeight)
		}
	})
}

// respParamsTable edits the documented response fields. respParam is not Field:
// it carries the field name under another key and no sample column, so it gets
// its own column list — but the same chain of splits, so every column here can
// be dragged and the header rules sit on the column boundaries exactly as they
// do in the request tables.
func (a *app) respParamsTable(c *ui.Context, tab *tab, doc *respDoc) {
	t := c.Theme()
	cols := []tableCol{
		{slot: "name", def: 40, pct: 40, min: 55, head: T("字段名")},
		{slot: "type", def: 76, min: 50, head: T("类型")},
		{slot: "required", def: 44, min: 40, head: T("必填"), center: true},
		{slot: "desc", min: 50, head: T("说明")},
	}
	widths := tableColWidths(tab, "respfields", cols)
	ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			tableCols(c, widths, cols, 0, func(c *ui.Context, i int) {
				tableHeadCell(c, cols[i])
			})
			ui.Box(c).Width(20)
		})
		if len(doc.Params) == 0 {
			ui.Text(c, T("还没有字段表。粘贴响应数据后点「生成数据表格」。")).
				FontSize(11).TextColor(t.TextMuted).Padding(10)
		}
		// Same delayed delete as the shared kv table: `range` fixes the length
		// up front, so removing a row inside the loop indexed past the end.
		fieldDel := -1
		for i := range doc.Params {
			i := i
			row := ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if i < len(doc.Params)-1 {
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
							a.kvFieldFill(c, tab, &doc.Params[i].FieldName, fmt.Sprintf(T("响应字段名 %d"), i+1))
						case "type":
							a.kvFieldFill(c, tab, &doc.Params[i].Type, fmt.Sprintf(T("响应字段类型 %d"), i+1))
						case "required":
							ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
								ui.Checkbox(c, &doc.Params[i].Required, "").Label(fmt.Sprintf(T("响应字段必填 %d"), i+1))
							})
						case "desc":
							a.kvFieldFill(c, tab, &doc.Params[i].Description, fmt.Sprintf(T("响应字段说明 %d"), i+1))
						}
					})
				})
				del := ui.ButtonBase(c).Label(fmt.Sprintf(T("删除响应字段%d"), i+1)).Width(20).Height(20).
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
					fieldDel = i
					tab.Dirty = true
				}
			})
		}
		if fieldDel >= 0 {
			doc.Params = rowDeleteAt(doc.Params, fieldDel)
		}
	})
	ui.Spacer(c).Height(8)
	ui.Row(c).Children(func() {
		if linkButton(c, T("添加一行")).Clicked() {
			doc.Params = append(doc.Params, respParam{Type: "string"})
			tab.Dirty = true
		}
	})
}

// respParamsOf converts derived fields to the respdoc shape the desktop client
// shares: the same rows, under the keys that block uses.
func respParamsOf(in []Field) []respParam {
	out := make([]respParam, 0, len(in))
	for _, f := range in {
		out = append(out, respParam{
			FieldName:   f.Name,
			Type:        f.Type,
			Required:    f.Required,
			Description: f.Description,
			Example:     f.Example,
		})
	}
	return out
}

// formatResponseSample pretty-prints the documented sample when it is JSON or
// XML, and says so when it is neither.
func (a *app) formatResponseSample(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	doc := tab.Req.EnsureRespDoc()
	if strings.TrimSpace(doc.Sample) == "" {
		a.setStatus(T("没有可格式化的响应数据"), true)
		return
	}
	kind := doc.ContentType
	if kind == "" {
		kind = respTypeJSON
	}
	out, err := formatBody(doc.Sample, kind)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	doc.Sample = out
	tab.Dirty = true
	a.setStatus(T("已格式化响应数据"), false)
}

func (a *app) assertEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		// 文案必须跟引擎一致：求值时只绑定了 response（见 scripts.EvalBool），
		// 早先说「可引用 res 与 bru」会让人写出 res.status 这种直接报错的表达式。
		ui.Text(c, T("断言在响应到达后求值，表达式为 JS 布尔：可引用 response.status / response.body / response.json.*")).
			FontSize(11).TextColor(t.TextMuted)
		ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
			ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
				Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, T("说明")).Width(180).FontSize(11).TextColor(t.TextMuted)
				ui.Text(c, T("表达式")).Grow(1).FontSize(11).TextColor(t.TextMuted)
				ui.Box(c).Width(20)
			})
			if len(tab.Req.Assertions) == 0 {
				ui.Text(c, T("还没有断言，可点下方的示例。")).FontSize(11).TextColor(t.TextMuted).Padding(10)
			}
			// Same delayed delete: see the field table above.
			assertDel := -1
			for i := range tab.Req.Assertions {
				i := i
				c.Key(fmt.Sprintf("assert-%d", i))
				row := ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center)
				if i < len(tab.Req.Assertions)-1 {
					row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
				}
				hovered := row.Hovered()
				if hovered {
					row.Background(t.Surface)
				}
				row.Children(func() {
					a.kvField(c, tab, &tab.Req.Assertions[i].Name, 180, fmt.Sprintf(T("断言名称 %d"), i+1))
					a.kvField(c, tab, &tab.Req.Assertions[i].Expr, 0, fmt.Sprintf(T("断言表达式 %d"), i+1))
					del := ui.ButtonBase(c).Label(fmt.Sprintf(T("删除断言%d"), i+1)).Width(20).Height(20).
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
						assertDel = i
						tab.Dirty = true
					}
				})
			}
			if assertDel >= 0 {
				tab.Req.Assertions = rowDeleteAt(tab.Req.Assertions, assertDel)
			}
		})
		ui.Row(c).Children(func() {
			if linkButton(c, T("添加一行")).Clicked() {
				tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Expr: "response.status === 200"})
				tab.Dirty = true
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, T("示例")).FontSize(11).TextColor(t.TextMuted)
			for _, sample := range []struct{ label, expr string }{
				{T("状态 200"), "response.status === 200"},
				{T("正文包含"), "response.body contains \"\""},
				{T("JSON 非空"), "response.json.token != \"\""},
			} {
				sample := sample
				if ui.Button(c, sample.label).Label(T("断言示例：") + sample.label).Height(26).Clicked() {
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

// requestDocs renders the request's Markdown, with its own quiet actions at the
// top right: 编辑 switches the pane to the source, and the other two generate a
// document or save this one. Preview shares the app's Mermaid options, so a
// ```mermaid fence renders exactly as it does in a document tab.
func (a *app) requestDocs(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if tab.DocsMode == 1 {
				if ui.Button(c, T("完成")).Label(T("完成文档编辑")).Height(26).Clicked() {
					tab.DocsMode = 0
				}
			} else if ui.Button(c, T("编辑")).Label(T("编辑文档")).Height(26).Clicked() {
				tab.DocsMode = 1
			}
			if ui.Button(c, T("生成接口文档")).Label(T("生成接口文档")).Height(26).Clicked() {
				a.openDocGen()
			}
			if ui.Button(c, T("下载")).Label(T("下载文档")).Height(26).Clicked() {
				a.downloadRequestDocs(tab)
			}
		})
		if tab.DocsMode == 1 {
			ui.TextArea(c, &tab.Req.Docs).Placeholder(T("## 说明")).
				Fill().MinHeight(180).Font("monospace").Label(T("文档")).
				OnChange(func() { tab.Dirty = true })
			return
		}
		if strings.TrimSpace(tab.Req.Docs) == "" {
			ui.Text(c, T("还没有文档内容。点右上「编辑」写 Markdown。")).
				FontSize(12).TextColor(t.TextMuted).Margin(ui.Auto)
			return
		}
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			markdown.View(c, tab.Req.Docs, appMermaidOptions)
		})
	})
}

// downloadRequestDocs saves the request's Markdown beside wherever the user
// asks for it, the same way a document tab exports its source.
func (a *app) downloadRequestDocs(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	name := safeFileName(tab.Req.Name) + ".md"
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: name})
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte(tab.Req.Docs), 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus(T("已导出文档 ")+filepath.Base(path), false)
}
