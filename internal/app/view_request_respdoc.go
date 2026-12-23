package app

// 响应字段、断言与请求文档三个分段。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) responseFieldsPane(tab *tab) {
	c := ui.Current()
	_ = c
	doc := tab.Req.EnsureRespDoc()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			compactSegmented(&tab.RespFieldsMode, T("响应数据"), T("响应头"), T("字段表格")).
				Label(T("响应字段显示"))
			ui.Spacer().Style(s.Grow(1))
			ui.Text(T("响应类型")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			current := T("未设置")
			if doc.ContentType != "" {
				current = respTypeName(doc.ContentType)
			}
			sel := current
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep sel in a *ui.Signal and pass it
			selectField(&sel, append([]string{T("未设置")}, respTypeLabels()...)).Style(s.Height(appControlHeight), s.Width(104)).Label(T("响应类型"))
			if sel != current {
				if sel == T("未设置") {
					doc.ContentType = ""
				} else {
					doc.ContentType = respTypeFromName(sel)
				}
				tab.Dirty = true
			}
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this handler changes doc.Params, tab.RespFieldsMode, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(T("生成数据表格")).Style(s.Height(26)).OnClick(func() {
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
			})
			ui.Button(T("从当前响应生成")).Style(s.Height(26)).OnClick(func() {
				a.saveResponseSample(tab)
			})
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep tab.RespSampleTreeOn in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchField(on, "Label")
			switchField(&tab.RespSampleTreeOn).Label(T("树形"))
			ui.Text(T("树形")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Spacer().Style(s.Grow(1))
			ui.Button(T("格式化")).Style(s.Height(26)).OnClick(func() {
				a.formatResponseSample(tab)
			})
		})
		ui.Text(T("响应数据只作用于本页；字段表格需点「生成数据表格」手工派生。JSON/XML 可一键格式化")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		switch tab.RespFieldsMode {
		case 1:
			a.kvTable(tab, &doc.Headers, kvTableOpts{key: "respheader"})
		case 2:
			a.respParamsTable(tab, doc)
		default:
			// 树形 reuses the response pane's JSON tree; anything that is not a
			// JSON object/array falls back to the source editor with a hint.
			treeUp := false
			ui.Show(func() bool { return tab.respSampleTreeOnSignal().Get() }, func() {
				treeUp = jsonTreePane(&tab.respSampleTree, doc.Sample, 240)
			})
			if treeUp {
				return
			}
			// An empty editor used to be a plain grey rectangle with no hint:
			// it read as a broken control rather than "nothing yet".
			if tab.RespSampleHL == nil {
				tab.RespSampleHL = newJSONHighlight(doc.Sample, T("响应数据"), T("// 发送请求后自动填入；也可直接粘贴 JSON / XML"))
			}
			h := tab.RespSampleHL
			h.sync(&doc.Sample, &tab.Dirty)
			h.bind(&doc.Sample, &tab.Dirty)
			h.applyLanguage(sampleIsJSON(doc))
			h.applyTheme(c.Theme(), a.lineNumbers)
			h.view(&tab.sampleEditHeight)
		}
	})
}

// respParamsTable edits the documented response fields. respParam is not Field:
// it carries the field name under another key and no sample column, so it gets
// its own column list — but the same chain of splits, so every column here can
// be dragged and the header rules sit on the column boundaries exactly as they
// do in the request tables.
func (a *app) respParamsTable(tab *tab, doc *respDoc) {
	cols := []tableCol{
		{slot: "name", def: 40, pct: 40, min: 55, head: T("字段名")},
		{slot: "type", def: 76, min: 50, head: T("类型")},
		{slot: "required", def: 44, min: 40, head: T("必填"), center: true},
		{slot: "desc", min: 50, head: T("说明")},
	}
	widths := tableColWidths(tab, "respfields", cols)
	ui.Column().Style(s.Gap(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
		ui.Row().Style(s.Height(30), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			tableCols(widths, cols, 0, func(i int) {
				tableHeadCell(cols[i])
			})
			ui.Box().Style(s.Width(20))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(doc.Params) == 0 {
			ui.Text(T("还没有字段表。粘贴响应数据后点「生成数据表格」。")).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
		}
		// Same delayed delete as the shared kv table: `range` fixes the length
		// up front, so removing a row inside the loop indexed past the end.
		fieldDel := -1
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range doc.Params {
			i := i
			row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
			if i < len(doc.Params)-1 {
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
							a.kvFieldFill(tab, &doc.Params[i].FieldName, fmt.Sprintf(T("响应字段名 %d"), i+1))
						case "type":
							a.kvFieldFill(tab, &doc.Params[i].Type, fmt.Sprintf(T("响应字段类型 %d"), i+1))
						case "required":
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
								// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep doc.Params[i].Required in a *ui.Signal and pass it
								checkboxField(&doc.Params[i].Required, "").Label(fmt.Sprintf(T("响应字段必填 %d"), i+1))
							})
						case "desc":
							a.kvFieldFill(tab, &doc.Params[i].Description, fmt.Sprintf(T("响应字段说明 %d"), i+1))
						}
					})
				})
				del := ui.ButtonBase().Label(fmt.Sprintf(T("删除响应字段%d"), i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(!hovered)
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
				// TODO(mygo 1.0): this handler changes fieldDel, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				del.OnClick(func() {
					fieldDel = i
					tab.Dirty = true
				})
			})
		}
		if fieldDel >= 0 {
			doc.Params = rowDeleteAt(doc.Params, fieldDel)
		}
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Children(func() {
		// TODO(mygo 1.0): this handler changes doc.Params, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		linkButton(T("添加一行")).OnClick(func() {
			doc.Params = append(doc.Params, respParam{Type: "string"})
			tab.Dirty = true
		})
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

func (a *app) assertEditor(tab *tab) {
	c := ui.Current()
	_ = c
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		// 文案必须跟引擎一致：求值时只绑定了 response（见 scripts.EvalBool），
		// 早先说「可引用 res 与 bru」会让人写出 res.status 这种直接报错的表达式。
		ui.Text(T("断言在响应到达后求值，表达式为 JS 布尔：可引用 response.status / response.body / response.json.*")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Gap(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
			ui.Row().Style(s.Height(30), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
				Surface), s.BorderColor(s.Palette.
				Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(T("说明")).Style(s.Width(180), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Text(T("表达式")).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Box().Style(s.Width(20))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(tab.Req.Assertions) == 0 {
				ui.Text(T("还没有断言，可点下方的示例。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
			}
			// Same delayed delete: see the field table above.
			assertDel := -1
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range tab.Req.Assertions {
				i := i
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
				if i < len(tab.Req.Assertions)-1 {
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
					a.kvField(tab, &tab.Req.Assertions[i].Name, 180, fmt.Sprintf(T("断言名称 %d"), i+1))
					a.kvField(tab, &tab.Req.Assertions[i].Expr, 0, fmt.Sprintf(T("断言表达式 %d"), i+1))
					del := ui.ButtonBase().Label(fmt.Sprintf(T("删除断言%d"), i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(!hovered)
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
					// TODO(mygo 1.0): this handler changes assertDel, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					del.OnClick(func() {
						assertDel = i
						tab.Dirty = true
					})
				})
			}
			if assertDel >= 0 {
				tab.Req.Assertions = rowDeleteAt(tab.Req.Assertions, assertDel)
			}
		})
		ui.Row().Children(func() {
			// TODO(mygo 1.0): this handler changes tab.Req.Assertions, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			linkButton(T("添加一行")).OnClick(func() {
				tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Expr: "response.status === 200"})
				tab.Dirty = true
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(T("示例")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, sample := range []struct{ label, expr string }{
				{T("状态 200"), "response.status === 200"},
				{T("正文包含"), "response.body contains \"\""},
				{T("JSON 非空"), "response.json.token != \"\""},
			} {
				sample := sample
				ui.Button(sample.label).Label(T("断言示例：") + sample.label).Style(s.Height(26)).OnClick(func() {
					tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Name: sample.label, Expr: sample.expr})
					tab.Dirty = true
				})
			}
		})
		ui.Text(T("支持 response.status、response.json.路径、response.body contains。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.Res != nil {
			ui.Textf(T("上次结果：%d / %d 通过"), tab.Res.Passed, tab.Res.Passed+tab.Res.Failed).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// requestDocs renders the request's Markdown, with its own quiet actions at the
// top right: 编辑 switches the pane to the source, and the other two generate a
// document or save this one. Preview shares the app's Mermaid options, so a
// ```mermaid fence renders exactly as it does in a document tab.
func (a *app) requestDocs(tab *tab) {
	// The pane is drawn again for 编辑 / 完成: what it shows (the source field, the
	// rendered Markdown, the button that flips them) follows the mode.
	ui.DynamicOn(tab.docsModeSignal().Get, func(int) {
		a.requestDocsBody(tab)
	})
}

func (a *app) requestDocsBody(tab *tab) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if tab.DocsMode == 1 {
				ui.Button(T("完成")).Label(T("完成文档编辑")).Style(s.Height(26)).OnClick(func() {
					tab.setDocsMode(0)
				})
			} else {
				ui.Button(T("编辑")).Label(T("编辑文档")).Style(s.Height(26)).OnClick(func() {
					tab.setDocsMode(1)
				})
			}
			ui.Button(T("生成接口文档")).Label(T("生成接口文档")).Style(s.Height(26)).OnClick(func() {
				a.openDocGen()
			})
			ui.Button(T("下载")).Label(T("下载文档")).Style(s.Height(26)).OnClick(func() {
				a.downloadRequestDocs(tab)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.DocsMode == 1 {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep tab.Req.Docs in a *ui.Signal and pass it
			textAreaField(&tab.Req.Docs).Placeholder(T("## 说明")).
				OnChange(func() { tab.Dirty = true }).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(180), s.Font("monospace")).Label(T("文档"))

			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(tab.Req.Docs) == "" {
			ui.Text(T("还没有文档内容。点右上「编辑」写 Markdown。")).
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Margin(s.AutoMargin))
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			markdown.View(tab.Req.Docs, appMermaidOptions)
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
