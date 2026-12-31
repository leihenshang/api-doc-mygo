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
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *app) responseFieldsPane(tab *tab) {
	c := ui.Current()
	doc := tab.Req.EnsureRespDoc()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			mode := tab.RespFieldsMode
			if mode != 1 {
				mode = 0
			}
			respFieldsSig := tab.ensureForms().ints.get("resp-fields-mode", mode)
			compactSegmentedSignal(respFieldsSig, T("响应数据"), T("响应头")).
				Label(T("响应字段显示"))
			// The segment writes its signal; the watch carries the choice into
			// the tab's segment field (a seeded or synced value matches it).
			watchAfterChange(respFieldsSig.Get, func() int { return tab.RespFieldsMode }, func(v int) {
				tab.RespFieldsMode = v
				tab.touchEditor()
			})
			ui.Spacer().Style(s.Grow(1))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			current := T("未设置")
			if doc.ContentType != "" {
				current = respTypeName(doc.ContentType)
			}
			// The picker binds a persistent form signal of the tab and writes
			// the doc's own field when the choice changes: the old shape
			// compared a local copy at build time, so picking a type did nothing.
			tab.ensureForms().selectStr("resp-type", current, append([]string{T("未设置")}, respTypeLabels()...), func(v string) {
				d := tab.Req.EnsureRespDoc()
				if v == T("未设置") {
					d.ContentType = ""
				} else {
					d.ContentType = respTypeFromName(v)
				}
				tab.setDirty(true)
			}).Style(s.Height(appControlHeight), s.Width(104)).Label(T("响应类型"))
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
			iconTextBtn(iconConvert, T("生成数据表格"), T("转换"), func() {
				if strings.TrimSpace(doc.Sample) == "" {
					a.setStatus(T("先粘贴响应数据，再生成字段表格"), true)
					return
				}
				derived, err := fields.Derive(doc.Sample)
				if err != nil {
					a.setStatus(err.Error(), true)
					return
				}
				if len(doc.Params) > 0 && !a.prefs.NoOverwriteConfirm {
					a.confirmOverwrite(T("覆盖字段表格"),
						T("左侧「响应字段」的字段表格已有内容，继续会覆盖现有字段。确定要覆盖吗？"),
						func() { a.applyResponseFields(tab, derived) })
					return
				}
				a.applyResponseFields(tab, derived)
			})
			iconTextBtn(iconFormat, T("格式化"), T("格式化"), func() {
				a.formatResponseSample(tab)
			})
			ui.Spacer().Style(s.Grow(1))
		})
		ui.Text(T("响应数据只作用于本页；字段表格需点「转换」按钮手工派生。JSON/XML 可一键格式化")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// RespFieldsMode 是普通字段，切分段只改它不会重跑上面的内容，跟着
		// editorSignal 重建下面的内容区（与请求体分段同一套机制）。
		ui.Dynamic(func() {
			tab.editorSignal().Get()
			switch tab.RespFieldsMode {
			case 1:
				a.kvTable(tab, func() *[]KV {
					if tab != nil && tab.Req != nil && tab.Req.RespDoc != nil {
						return &tab.Req.RespDoc.Headers
					}
					return &doc.Headers
				}, kvTableOpts{key: "respheader"})
			default:
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					// An empty editor used to be a plain grey rectangle with no hint:
					// it read as a broken control rather than "nothing yet".
					if tab.RespSampleHL == nil {
						tab.RespSampleHL = newJSONHighlight(doc.Sample, T("响应数据"), T("// 发送请求后自动填入；也可直接粘贴 JSON / XML"))
					}
					h := tab.RespSampleHL
					h.onEdit = func() { tab.setDirty(true) }
					h.sync(&doc.Sample, &tab.Dirty)
					h.bind(&doc.Sample, &tab.Dirty)
					h.applyLanguage(sampleIsJSON(doc))
					// The enclosing section Dynamic subscribes to the line-number
					// signal, so reading it here is deliberate.
					h.applyTheme(ui.Untrack(c.Theme), a.lineNumbers.Peek())
					// Pasting into the response data re-detects its type.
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
						kind := detectRespType(text)
						if kind == "" || kind == doc.ContentType {
							return
						}
						doc.ContentType = kind
						if kind == respTypeJSON {
							doc.Type = jsonRootType(text)
						} else {
							doc.Type = ""
						}
						tab.ensureForms().strs.sync("resp-type", respTypeName(kind))
						tab.setDirty(true)
						tab.touchEditor()
					}
					h.view(&tab.sampleEditHeight)
					// 字段表格直接跟在「响应数据」输入框下方，不再单独占一个分段。
					a.respParamsTable(tab, doc)
				})
			}
		})
	})
}

// respParamsTable edits the documented response fields. respParam is not Field:
// it carries the field name under another key and no sample column, so it gets
// its own column list — but the same chain of splits, so every column here can
// be dragged and the header rules sit on the column boundaries exactly as they
// do in the request tables.
func (a *app) respParamsTable(tab *tab, doc *respDoc) {
	rowsFn := func() *[]respParam {
		if tab != nil && tab.Req != nil && tab.Req.RespDoc != nil {
			return &tab.Req.RespDoc.Params
		}
		return &doc.Params
	}
	rowsSig := tab.rowsSignal()
	cells := tab.respParamCellSet()
	touch := func() {
		tab.setDirty(true)
		tab.touchRows()
	}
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
		// Same shape as the body field table: the rows bind persistent cells
		// kept on the tab, and the row revision reconciles them with the model
		// (the undo/redo swap, a generated table) before the list is read.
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
			ui.Text(T("还没有字段表。粘贴响应数据后点「转换」按钮生成。")).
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
			a.respParamRow(tab, rowsFn, cell, touch, widths, cols, it)
		})
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Children(func() {
		linkButton(T("添加一行")).OnClick(func() {
			rs := rowsFn()
			*rs = append(*rs, respParam{Type: "string"})
			touch()
		})
	})
}

// respParamRow draws one documented response field row bound to its cell
// signals; writes go back into the model by the row's place at the time they
// run.
func (a *app) respParamRow(tab *tab, rowsFn func() *[]respParam, cell *respParamRowCells, touch func(), widths []*ui.Signal[float32], cols []tableCol, it rowItem) {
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
					a.rowCellText(tab, cell.name, fmt.Sprintf(T("响应字段名 %d"), i+1), key, rowsFn, func(r *respParam, v string) { r.FieldName = v }, func(v string) { cell.mName = v }, -1)
				case "type":
					a.rowCellText(tab, cell.typ, fmt.Sprintf(T("响应字段类型 %d"), i+1), key, rowsFn, func(r *respParam, v string) { r.Type = v }, func(v string) { cell.mTyp = v }, -1)
				case "required":
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
						ui.Checkbox(cell.required, "").Label(fmt.Sprintf(T("响应字段必填 %d"), i+1))
						watchEveryChange(cell.required.Get, func(v bool) {
							rs := rowsFn()
							if j := rowPosOf(key); j >= 0 && j < len(*rs) {
								(*rs)[j].Required = v
							}
							cell.mRequired = v
							if tab != nil {
								tab.setDirty(true)
							}
						})
					})
				case "desc":
					a.rowCellText(tab, cell.desc, fmt.Sprintf(T("响应字段说明 %d"), i+1), key, rowsFn, func(r *respParam, v string) { r.Description = v }, func(v string) { cell.mDesc = v }, -1)
				}
			})
		})
		del := ui.ButtonBase().Label(fmt.Sprintf(T("删除响应字段%d"), i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(func() bool { return !hovered.Get() })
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
				*rs = rowDeleteAt(*rs, j)
				touch()
			}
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
	tab.setDirty(true)
	a.setStatus(T("已格式化响应数据"), false)
}

func (a *app) assertEditor(tab *tab) {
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
			// The assertion rows bind persistent cells kept on the tab (see
			// form_cells.go): an edit writes the model row by place, and a row
			// changed elsewhere (an undo swap, the sample buttons) is rebuilt
			// over the model when the row revision moves.
			a.assertRows(tab)
		})
		ui.Row().Children(func() {
			linkButton(T("添加一行")).OnClick(func() {
				tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Expr: "response.status === 200"})
				tab.setDirty(true)
				tab.touchRows()
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(T("示例")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			for _, sample := range []struct{ label, expr string }{
				{T("状态 200"), "response.status === 200"},
				{T("正文包含"), "response.body contains \"\""},
				{T("JSON 非空"), "response.json.token != \"\""},
			} {
				sample := sample
				ui.Button(sample.label).Label(T("断言示例：") + sample.label).Style(s.Height(26)).OnClick(func() {
					tab.Req.Assertions = append(tab.Req.Assertions, Assertion{Name: sample.label, Expr: sample.expr})
					tab.setDirty(true)
					tab.touchRows()
				})
			}
		})
		ui.Text(T("支持 response.status、response.json.路径、response.body contains。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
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
		if tab.DocsMode == 1 {
			tab.ensureForms().textarea("req-docs", tab.Req.Docs, func(v string) {
				tab.Req.Docs = v
				tab.setDirty(true)
			}).
				Placeholder(T("## 说明")).
				Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(180), s.Font("monospace")).Label(T("文档"))

			return
		}
		// Both modes read the same bound signal: an undo, a sync refresh or a
		// request swap writes the model and the signal together, so the
		// rendered preview follows the same way the editor's textarea does.
		// The empty placeholder is inside the Dynamic too: a request whose docs
		// were empty when the pane was built and got content from a sync must
		// leave the placeholder without switching segments.
		docsSig := tab.ensureForms().strs.get("req-docs", tab.Req.Docs)
		ui.Dynamic(func() {
			if strings.TrimSpace(docsSig.Get()) == "" {
				ui.Text(T("还没有文档内容。点右上「编辑」写 Markdown。")).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Margin(s.AutoMargin))
				return
			}
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				// Images in a request's docs resolve against the collection, the
				// same way a document tab's preview does. A fresh Options keeps
				// the shared appMermaidOptions' image cache uncopied.
				markdown.View(docsSig, a.requestDocsOptions(tab))
			})
		})
	})
}

// requestDocsOptions is the Markdown options for the request docs preview:
// the shared Mermaid options plus an image loader rooted at the request's
// collection when it can be resolved.
func (a *app) requestDocsOptions(tab *tab) *markdown.Options {
	opts := mermaidOptionsForDocs()
	col := a.currentCollection()
	if tab != nil && tab.Req != nil && tab.Req.Root != "" {
		if c := a.collectionByDir(tab.Req.Root); c != nil {
			col = c
		}
	}
	if col != nil && col.Dir != "" {
		docPath := ""
		if tab != nil && tab.Req != nil {
			docPath = tab.Req.ID
		}
		opts.LoadImage = docImageLoader(col, docPath)
	}
	return opts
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

// assertRows draws the assertion table rows bound to persistent cells kept on
// the tab: the cells start in line with the model (this is the component's
// body), and a Watch on the row revision reconciles them again whenever a row
// is added, removed or replaced elsewhere.
func (a *app) assertRows(tab *tab) {
	rowsFn := func() *[]Assertion { return &tab.Req.Assertions }
	rowsSig := tab.rowsSignal()
	cells := tab.assertCellSet()
	touch := func() {
		tab.setDirty(true)
		tab.touchRows()
	}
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
		ui.Text(T("还没有断言，可点下方的示例。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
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
		row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
		if it.idx < len(*rowsFn())-1 {
			row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
		}
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		row.Children(func() {
			a.rowCellText(tab, cell.name, fmt.Sprintf(T("断言名称 %d"), it.idx+1), it.key, rowsFn, func(r *Assertion, v string) { r.Name = v }, func(v string) { cell.mName = v }, 180)
			a.rowCellText(tab, cell.expr, fmt.Sprintf(T("断言表达式 %d"), it.idx+1), it.key, rowsFn, func(r *Assertion, v string) { r.Expr = v }, func(v string) { cell.mExpr = v }, 0)
			del := ui.ButtonBase().Label(fmt.Sprintf(T("删除断言%d"), it.idx+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(func() bool { return !hovered.Get() })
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
				if j := rowPosOf(it.key); j >= 0 && j < len(*rs) {
					*rs = rowDeleteAt(*rs, j)
					touch()
				}
			})
		})
	})
}
