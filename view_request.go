package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/fields"
	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// requestSectionLabels are the request pane's segments, in the order
// tab.Section indexes them. 设置 is last: it used to be a dialog behind the ⋯
// menu, and the design makes it a segment of its own.
func requestSectionLabels() []string {
	return []string{
		T("参数"), T("请求体"), T("请求头部"), T("认证"), T("响应字段"),
		T("变量"), T("脚本"), T("断言"), T("文档"), T("设置"),
	}
}

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
var bodyTypes = []string{"none", "json", "text", "raw", "form", "multipart"}
var authTypes = []string{"none", "inherit", "basic", "bearer", "apikey"}

// iconSaveDisk is the save mark of the URL row: a disk, as the design draws it,
// rather than the word the row used to spend 64 DIP on.
var iconSaveDisk = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h11l3 3v13H5z"/><path d="M8 4v6h8V4"/><path d="M8 20v-5h8v5"/></svg>`))

// ---------------------------------------------------------------------------
// 概要行
// ---------------------------------------------------------------------------

// softField is an input that reads as text until the pointer is on it: no
// border and no background at rest, a hairline on hover, the accent on focus.
// Only the summary row uses it — a table cell has to show that it can be
// edited, so kvField draws its outline at rest.
func softField(c *ui.Context, value *string, label, placeholder string, size, grow float32) ui.Element {
	in := ui.TextInput(c, value).Label(label).Placeholder(placeholder).
		FontSize(size).Height(26).Padding(2, 8).
		Background(ui.Transparent).Border(1, ui.Transparent).
		MinWidth(0)
	if grow > 0 {
		in = in.Grow(grow)
	}
	return in
}

func (a *app) requestTitle(c *ui.Context, tab *tab) {
	if tab.Req == nil {
		return
	}
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 2).Children(func() {
		name := softField(c, &tab.Req.Name, T("请求名称"), T("请求名称"), 13, 1)
		if name.Changed() {
			tab.Dirty = true
		}
		summary := softField(c, &tab.Req.Summary, T("请求概述"), T("添加概要…"), 11, 2)
		if summary.Changed() {
			tab.Dirty = true
		}
		if tab.Req.ID != "" {
			ui.Text(c, tab.Req.ID).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Tooltip(tab.Req.ID)
		}
	})
}

// ---------------------------------------------------------------------------
// 分段 tab
// ---------------------------------------------------------------------------

// requestSectionHasContent says whether a segment gets the 5 DIP dot: only the
// segments that can be empty in a meaningful way have one. 认证/变量/脚本/断言
// and 设置 have no "filled or empty" state, so no dot.
func requestSectionHasContent(tab *tab, i int) bool {
	if tab == nil || tab.Req == nil {
		return false
	}
	r := tab.Req
	switch i {
	case 0:
		return len(r.Params) > 0
	case 1:
		return strings.TrimSpace(r.BodyRaw) != "" || len(r.BodyForm) > 0
	case 2:
		return len(r.Headers) > 0
	case 4:
		return r.RespDoc != nil && (len(r.RespDoc.Params) > 0 || strings.TrimSpace(r.RespDoc.Sample) != "")
	case 8:
		return strings.TrimSpace(r.Docs) != ""
	}
	return false
}

// requestSectionTabs draws the segments itself: ui.Tabs brings its own height
// and no underline, and the design asks for a 34 DIP tab with a 2 DIP accent
// rule under the chosen one.
func requestSectionTabs(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Row(c).Gap(2).Padding(0, 12).Wrap().
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		for i, label := range requestSectionLabels() {
			i, label := i, label
			sel := tab.Section == i
			// 6 DIP of side padding: ten segments at 1440 leave the pane about
			// 605 DIP, and the bold label of the chosen tab is a couple of DIP
			// wider than the regular one, which is enough to push the last
			// segment onto a second row at 8.
			b := ui.ButtonBase(c).Label(T("请求分段：")+label).
				Height(34).Padding(0, 6).Gap(4).Shrink(0)
			if sel {
				b.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
			}
			b.Children(func() {
				if requestSectionHasContent(tab, i) {
					ui.Box(c).Width(5).Height(5).Radius(2.5).Background(t.Accent.Alpha(0.85))
				}
				col := t.TextMuted
				if sel {
					col = t.Accent
				}
				txt := ui.Text(c, label).FontSize(12).TextColor(col)
				if sel {
					txt.Bold()
				}
			})
			if b.Clicked() {
				tab.Section = i
			}
		}
	})
}

// ---------------------------------------------------------------------------
// 页面主体
// ---------------------------------------------------------------------------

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
	// The URL shrinks and the buttons keep their size, as the design has it: a
	// wrapping row would let flexbox squeeze the URL down to its first token.
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 2).Children(func() {
		method := tab.Req.Method
		ui.Select(c, &method, methods).Width(88).Label(T("请求方法"))
		if method != tab.Req.Method {
			tab.Req.Method = method
			tab.Dirty = true
		}
		a.urlInput(c, tab)
		// 保存 → ⋯ → 发送, as the design orders them: the disk is an icon so
		// the row keeps its width for the URL.
		if iconbutton.Button(c, iconSaveDisk, T("保存")).Width(30).Height(30).Clicked() {
			a.saveActive()
		}
		more := ui.ButtonBase(c).Label(T("请求更多")).Width(30).Height(30).Radius(appControlRadius).
			Justify(ui.Center).AlignItems(ui.Center).Border(1, t.Border).Shrink(0)
		more.Children(func() {
			col := t.TextMuted
			if more.Hovered() {
				col = t.Text
			}
			ui.Icon(c, iconMore).FontSize(13).TextColor(col)
		})
		more.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(T("导入 CURL")).Chosen() {
				a.curlOpen, a.curlText = true, ""
			}
			if m.Item(T("导出 CURL")).Chosen() {
				mygo.Clipboard.WriteText(cURLCommand(tab.Req))
				a.setStatus(T("已复制 cURL"), false)
			}
			if m.Item(T("代码生成")).Chosen() {
				a.openCodeGen(tab)
			}
			if m.Item(T("格式化 URL")).Chosen() {
				a.formatRequestURL(tab)
			}
		})
		sendLabel := T("发送")
		if tab.Sending {
			sendLabel = T("发送中…")
			ui.Spinner(c).Width(16)
		}
		if ui.PrimaryButton(c, sendLabel).Label(T("发送")).Disabled(tab.Sending).Clicked() {
			a.send()
		}
	})
	// Variable chips: highlight {{var}} and show its resolved value.
	a.varChips(c, tab)
	requestSectionTabs(c, tab)
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(8, 2).Children(func() {
		switch tab.Section {
		case 0:
			a.paramsPane(c, tab)
		case 1:
			a.bodyEditor(c, tab)
		case 2:
			a.headersPane(c, tab)
		case 3:
			a.authEditor(c, tab)
		case 4:
			a.responseFieldsPane(c, tab)
		case 5:
			a.varsPane(c, tab)
		case 6:
			a.scriptPane(c, tab)
		case 7:
			assertEditor(c, tab)
		case 8:
			a.requestDocs(c, tab)
		case 9:
			a.requestSettingsPane(c, tab)
		}
	})
}

// ---------------------------------------------------------------------------
// URL 行
// ---------------------------------------------------------------------------

// urlInput is the experimental URL field. With highlighting on it uses a
// small code editor so {{var}} stays colored while the text remains fully
// editable; the toggle falls back to the original plain text input.
func (a *app) urlInput(c *ui.Context, tab *tab) {
	if !a.urlHighlight {
		in := ui.TextInput(c, &tab.Req.URL).Placeholder("http://127.0.0.1:2027/echo").Grow(1).Shrink(0).MinWidth(200).
			Font("monospace").FontSize(12).Label(T("请求地址"))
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

// formatRequestURL tidies the URL in place: it trims the ends and the spaces
// inside, adds a scheme when the text looks like a bare host, and pushes
// {{variables}} through untouched.
func (a *app) formatRequestURL(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	out, changed := formatURL(tab.Req.URL)
	if !changed {
		a.setStatus(T("URL 已是规范形式"), false)
		return
	}
	prev := tab.Req.clone()
	tab.Req.URL = out
	tab.Dirty = true
	if tab.URLHL != nil {
		tab.URLHL.sync(tab)
	}
	a.pushUndoSnapshot(tab, prev)
	a.setStatus(T("已格式化 URL（可撤销）"), false)
}

// ---------------------------------------------------------------------------
// 表格：参数 / 请求头部 / 变量 / 表单 四处共用
// ---------------------------------------------------------------------------

type kvTableOpts struct {
	key      string // a11y prefix and key namespace: query / header / var / form
	withDesc bool
	files    bool
}

// kvTable is the one table look of the request page: framed, a grey header
// band, 34 DIP rows with a rule between them, and inputs that carry no border
// until the row is hovered. Parameters, headers, variables and form fields all
// use it, so they line up with each other and with the design.
func kvTable(c *ui.Context, tab *tab, rows *[]KV, opts kvTableOpts) {
	t := c.Theme()
	withFiles := opts.files
	ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Box(c).Width(26)
			ui.Text(c, T("名称")).Width(150).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("值")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			if withFiles {
				ui.Text(c, T("文件")).Width(64).FontSize(11).TextColor(t.TextMuted)
			}
			if opts.withDesc {
				ui.Text(c, T("说明")).Width(130).FontSize(11).TextColor(t.TextMuted)
			}
			// The row's own controls keep their room while hidden, so the
			// columns do not shift as the pointer crosses a row.
			ui.Box(c).Width(40)
			ui.Box(c).Width(20)
		})
		if len(*rows) == 0 {
			ui.Text(c, T("还没有内容，点下方「添加一行」。")).FontSize(11).TextColor(t.TextMuted).Padding(10)
		}
		for i := range *rows {
			i := i
			c.Key(fmt.Sprintf("%s-%d", opts.key, i))
			row := ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if i < len(*rows)-1 {
				row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			hovered := row.Hovered()
			if hovered {
				row.Background(t.Surface)
			}
			row.Children(func() {
				ui.Row(c).Width(26).Justify(ui.Center).Children(func() {
					ui.Checkbox(c, &(*rows)[i].Enabled, "").Label(fmt.Sprintf(T("%s 启用 %d"), opts.key, i+1))
				})
				// The name and description columns give way as the pane narrows;
				// the value column keeps a floor, since a value cut to nothing
				// is the one column that cannot be read at all.
				kvFieldShrink(c, &(*rows)[i].Name, 150, 90, fmt.Sprintf(T("%s 名称 %d"), opts.key, i+1))
				kvField(c, &(*rows)[i].Value, 0, fmt.Sprintf(T("%s 值 %d"), opts.key, i+1))
				if withFiles {
					ui.Row(c).Width(64).Children(func() {
						isFile := (*rows)[i].Type == "file"
						if ui.Checkbox(c, &isFile, T("文件")).Label(fmt.Sprintf(T("%s 文件 %d"), opts.key, i+1)).Changed() {
							if isFile {
								(*rows)[i].Type = "file"
							} else {
								(*rows)[i].Type = ""
							}
							if tab != nil {
								tab.Dirty = true
							}
						}
					})
				}
				if opts.withDesc {
					kvFieldShrink(c, &(*rows)[i].Description, 130, 70, fmt.Sprintf(T("%s 说明 %d"), opts.key, i+1))
				}
				ui.Row(c).Width(40).Gap(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					kvOrderButton(c, "↑", fmt.Sprintf(T("上移%s%d"), opts.key, i+1), hovered && i > 0, func() {
						(*rows)[i-1], (*rows)[i] = (*rows)[i], (*rows)[i-1]
						if tab != nil {
							tab.Dirty = true
						}
					}, i > 0)
					kvOrderButton(c, "↓", fmt.Sprintf(T("下移%s%d"), opts.key, i+1), hovered && i < len(*rows)-1, func() {
						(*rows)[i], (*rows)[i+1] = (*rows)[i+1], (*rows)[i]
						if tab != nil {
							tab.Dirty = true
						}
					}, i < len(*rows)-1)
				})
				del := ui.ButtonBase(c).Label(fmt.Sprintf(T("删除%s%d"), opts.key, i+1)).Width(20).Height(20).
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
					ui.Icon(c, iconClose).FontSize(11).TextColor(col)
				})
				if del.Clicked() {
					*rows = append((*rows)[:i], (*rows)[i+1:]...)
					if tab != nil {
						tab.Dirty = true
					}
				}
			})
		}
	})
	ui.Spacer(c).Height(8)
	ui.Row(c).Children(func() {
		b := ui.ButtonBase(c).Label(T("添加一行")).Height(22).Padding(0, 4).Radius(5).Shrink(0)
		if b.Hovered() {
			b.Background(t.Accent.Alpha(0.12))
		}
		b.Children(func() {
			ui.Text(c, T("添加一行")).FontSize(12).TextColor(t.Accent)
		})
		if b.Clicked() {
			*rows = append(*rows, KV{Enabled: true})
			if tab != nil {
				tab.Dirty = true
			}
		}
	})
}

// kvOrderButton is one reorder arrow: it keeps its 20 DIP of room whether or
// not it shows, and takes no press until the row is hovered.
func kvOrderButton(c *ui.Context, glyph, label string, show bool, run func(), exists bool) {
	t := c.Theme()
	if !exists {
		ui.Box(c).Width(20)
		return
	}
	opacity := float32(0)
	if show {
		opacity = 1
	}
	b := ui.ButtonBase(c).Label(label).Width(20).Height(20).Radius(4).
		Justify(ui.Center).AlignItems(ui.Center).Opacity(opacity).IgnoreInput(!show)
	b.Children(func() {
		col := t.TextMuted
		if b.Hovered() {
			col = t.Text
		}
		ui.Text(c, glyph).FontSize(12).TextColor(col)
	})
	if b.Clicked() {
		run()
	}
}

// kvField is one text cell of a kv table: no border at rest, a hairline while
// the row is hovered, the accent on focus (the input paints those two itself).
// kvField is one text cell of a kv table. The outline is there at rest: a
// table of borderless inputs reads as plain text, and the whole point of the
// table is that its values can be edited.
func kvField(c *ui.Context, v *string, w float32, label string) {
	t := c.Theme()
	in := ui.TextInput(c, v).Label(label).FontSize(11.5).Height(26).Padding(2, 8).
		Background(t.Background).Border(1.5, t.Border).MinWidth(0)
	if w > 0 {
		in.Width(w)
	} else {
		in.Grow(1).MinWidth(100)
	}
}

// kvFieldShrink is a fixed-width cell that may give way: the tables sit in a
// pane that is 390 DIP wide at the minimum window, and two fixed columns plus
// the value there add up to more than the pane has.
func kvFieldShrink(c *ui.Context, v *string, w, min float32, label string) {
	t := c.Theme()
	ui.TextInput(c, v).Label(label).FontSize(11.5).Height(26).Padding(2, 8).
		Background(t.Background).Border(1.5, t.Border).Width(w).MinWidth(min).Shrink(1)
}

// tableHead is the heading row above a table: the section's own title on the
// left and its actions on the right, as the design has it above the parameter
// and header tables.
func tableHead(c *ui.Context, title string, actions func()) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 2).Children(func() {
		ui.Text(c, title).FontSize(12.5).Bold().Grow(1).Shrink(1)
		if actions != nil {
			actions()
		}
	})
}

func linkButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(22).Padding(0, 4).Radius(5).Shrink(0)
	if b.Hovered() {
		b.Background(t.Accent.Alpha(0.12))
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.Accent)
	})
	return b
}

func (a *app) paramsPane(c *ui.Context, tab *tab) {
	tableHead(c, T("Query 参数"), func() {
		if ui.Button(c, T("URL → 参数")).Label(T("从 URL 同步参数")).Height(26).Clicked() {
			if err := syncURLToParams(tab.Req); err != nil {
				a.setStatus(err.Error(), true)
			} else {
				tab.Dirty = true
				a.setStatus(T("已从 URL 同步参数"), false)
			}
		}
		if ui.Button(c, T("参数 → URL")).Label(T("写入 URL 参数")).Height(26).Clicked() {
			if err := syncParamsToURL(tab.Req); err != nil {
				a.setStatus(err.Error(), true)
			} else {
				tab.Dirty = true
				a.setStatus(T("已写入 URL 参数"), false)
			}
		}
		if linkButton(c, T("批量编辑")).Clicked() {
			a.openBulkEdit("query", &tab.Req.Params, T("批量编辑参数"))
		}
	})
	kvTable(c, tab, &tab.Req.Params, kvTableOpts{key: "query", withDesc: true})
}

func (a *app) headersPane(c *ui.Context, tab *tab) {
	tableHead(c, T("请求头部"), func() {
		if linkButton(c, T("批量编辑")).Clicked() {
			a.openBulkEdit("header", &tab.Req.Headers, T("批量编辑请求头部"))
		}
	})
	kvTable(c, tab, &tab.Req.Headers, kvTableOpts{key: "header", withDesc: true})
}

func (a *app) varsPane(c *ui.Context, tab *tab) {
	ui.Text(c, T("发送前赋值的变量（值支持双花括号变量）；同名覆盖环境变量。")).
		FontSize(11).TextColor(c.Theme().TextMuted).Padding(0, 2, 4, 2)
	kvTable(c, tab, &tab.Req.Vars, kvTableOpts{key: "var"})
}

func (a *app) scriptPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, T("前置脚本（发送前）")).FontSize(12).Bold()
		ui.TextArea(c, &tab.Req.ScriptPre).Placeholder("bru.setVar('ts', Date.now())").Height(96).Font("monospace").Label(T("前置脚本"))
		ui.Text(c, T("后置脚本（收到响应后）")).FontSize(12).Bold()
		ui.TextArea(c, &tab.Req.ScriptPost).Height(96).Font("monospace").Label(T("后置脚本"))
		ui.Text(c, T("验证版展示分段与草稿；断言在下方「断言」页即时判定。")).FontSize(11).TextColor(t.TextMuted)
	})
}

// ---------------------------------------------------------------------------
// 请求体
// ---------------------------------------------------------------------------

func (a *app) bodyEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			bt := tab.Req.BodyType
			ui.Select(c, &bt, bodyTypes).Width(150).Label(T("请求体类型"))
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
			kvTable(c, tab, &tab.Req.BodyForm, kvTableOpts{
				key: "form", withDesc: true, files: tab.Req.BodyType == "multipart",
			})
			return
		}
		// 原文 / 字段表格 are two views of one body, not two stacked blocks: the
		// field table used to hang under the text area and pushed it out of the
		// pane as soon as the fields ran long.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Segmented(c, &tab.BodyMode, T("原文"), T("字段表格")).Label(T("请求体显示"))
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
			ui.Text(c, T("无请求体（空字符串与 none 同义）")).FontSize(11).TextColor(t.TextMuted)
		}
		if tab.BodyMode == 1 {
			fieldTable(c, &tab.Req.Fields, tab)
			return
		}
		ui.TextArea(c, &tab.Req.BodyRaw).Fill().MinHeight(160).Font("monospace").
			Label(T("请求体内容")).OnChange(func() { tab.Dirty = true })
	})
}

// fieldTable edits the request body's field list. It keeps the heading row and
// the add button outside the scroll region, so a long list scrolls under a
// fixed header.
func fieldTable(c *ui.Context, fields *[]Field, tab *tab) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("字段名")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("类型")).Width(110).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("必填")).Width(48).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("示例")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("说明")).Grow(1).FontSize(11).TextColor(t.TextMuted)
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
					kvField(c, &(*fields)[i].Name, 0, fmt.Sprintf(T("字段名 %d"), i+1))
					ui.Row(c).Width(110).Children(func() {
						kvField(c, &(*fields)[i].Type, 0, fmt.Sprintf(T("字段类型 %d"), i+1))
					})
					ui.Row(c).Width(48).Justify(ui.Center).Children(func() {
						ui.Checkbox(c, &(*fields)[i].Required, "").Label(fmt.Sprintf(T("字段必填 %d"), i+1))
					})
					ui.Row(c).Grow(1).MinWidth(80).Children(func() {
						kvField(c, &(*fields)[i].Example, 0, fmt.Sprintf(T("字段示例 %d"), i+1))
					})
					ui.Row(c).Grow(1).MinWidth(80).Children(func() {
						kvField(c, &(*fields)[i].Description, 0, fmt.Sprintf(T("字段说明 %d"), i+1))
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
						ui.Icon(c, iconClose).FontSize(11).TextColor(col)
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

// ---------------------------------------------------------------------------
// 认证
// ---------------------------------------------------------------------------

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
			ui.Select(c, &at, authTypes).Width(200).Label(T("认证方式"))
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
				ui.TextInput(c, &tab.Req.AuthUser).Label(T("用户名")).Placeholder(T("用户名")).Grow(1).MinWidth(120)
			})
			formRow(c, T("密码"), func() {
				ui.TextInput(c, &tab.Req.AuthPass).Label(T("密码")).Placeholder(T("密码")).Grow(1).MinWidth(120)
			})
		case "bearer":
			formRow(c, T("Token"), func() {
				ui.TextInput(c, &tab.Req.AuthToken).Label(T("令牌")).Placeholder(T("Bearer token，可用 {{token}}")).Grow(1).MinWidth(120)
			})
		case "apikey":
			formRow(c, T("键名"), func() {
				ui.TextInput(c, &tab.Req.AuthKey).Label(T("键名")).Placeholder("X-API-Key").Width(200)
			})
			formRow(c, T("键值"), func() {
				ui.TextInput(c, &tab.Req.AuthValue).Label(T("键值")).Placeholder("{{apikey}}").Grow(1).MinWidth(120)
			})
			formRow(c, T("位置"), func() {
				loc := tab.Req.AuthIn
				if loc == "" {
					loc = "header"
				}
				ui.Select(c, &loc, []string{"header", "query"}).Width(120).Label(T("位置"))
				tab.Req.AuthIn = loc
			})
		default:
			ui.Text(c, T("不发送认证信息。")).FontSize(12).TextColor(t.TextMuted)
		}
		ui.Text(c, T("认证值中的 {{变量}} 在发送前替换。")).FontSize(11).TextColor(t.TextMuted)
	})
}

// ---------------------------------------------------------------------------
// 响应字段（复用请求自带的 respdoc，不新增字段）
// ---------------------------------------------------------------------------

func (a *app) responseFieldsPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	doc := tab.Req.ensureRespDoc()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Segmented(c, &tab.RespFieldsMode, T("响应数据"), T("响应头"), T("字段表格")).
				Label(T("响应字段显示"))
			ui.Spacer(c).Grow(1)
			ui.Text(c, T("响应类型")).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
			current := T("未设置")
			if doc.ContentType != "" {
				current = respTypeName(doc.ContentType)
			}
			sel := current
			ui.Select(c, &sel, append([]string{T("未设置")}, respTypeLabels()...)).Width(104).Label(T("响应类型"))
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
			ui.Spacer(c).Grow(1)
			if ui.Button(c, T("格式化")).Height(26).Clicked() {
				a.formatResponseSample(tab)
			}
		})
		ui.Text(c, T("响应数据只作用于本页；字段表格需点「生成数据表格」手工派生。JSON/XML 可一键格式化")).
			FontSize(11).TextColor(t.TextMuted)
		switch tab.RespFieldsMode {
		case 1:
			kvTable(c, tab, &doc.Headers, kvTableOpts{key: "respheader"})
		case 2:
			a.respParamsTable(c, tab, doc)
		default:
			ui.TextArea(c, &doc.Sample).Fill().MinHeight(180).Font("monospace").
				Label(T("响应数据")).OnChange(func() { tab.Dirty = true })
		}
	})
}

// respParamsTable edits the documented response fields. respParam is not Field:
// it carries the field name under another key and no sample column, so it gets
// its own table rather than a conversion in both directions.
func (a *app) respParamsTable(c *ui.Context, tab *tab, doc *respDoc) {
	t := c.Theme()
	ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("字段名")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("类型")).Width(110).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("必填")).Width(48).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("说明")).Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Box(c).Width(20)
		})
		if len(doc.Params) == 0 {
			ui.Text(c, T("还没有字段表。粘贴响应数据后点「生成数据表格」。")).
				FontSize(11).TextColor(t.TextMuted).Padding(10)
		}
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
				kvField(c, &doc.Params[i].FieldName, 0, fmt.Sprintf(T("响应字段名 %d"), i+1))
				ui.Row(c).Width(110).Children(func() {
					kvField(c, &doc.Params[i].Type, 0, fmt.Sprintf(T("响应字段类型 %d"), i+1))
				})
				ui.Row(c).Width(48).Justify(ui.Center).Children(func() {
					ui.Checkbox(c, &doc.Params[i].Required, "").Label(fmt.Sprintf(T("响应字段必填 %d"), i+1))
				})
				ui.Row(c).Grow(1).MinWidth(0).Children(func() {
					kvField(c, &doc.Params[i].Description, 0, fmt.Sprintf(T("响应字段说明 %d"), i+1))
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
					ui.Icon(c, iconClose).FontSize(11).TextColor(col)
				})
				if del.Clicked() {
					doc.Params = append(doc.Params[:i], doc.Params[i+1:]...)
					tab.Dirty = true
				}
			})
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
	doc := tab.Req.ensureRespDoc()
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

// ---------------------------------------------------------------------------
// 断言
// ---------------------------------------------------------------------------

func assertEditor(c *ui.Context, tab *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Text(c, T("断言在 post-response 后求值，表达式为 JS 布尔；可引用 res 与 bru 变量")).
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
					kvField(c, &tab.Req.Assertions[i].Name, 180, fmt.Sprintf(T("断言名称 %d"), i+1))
					kvField(c, &tab.Req.Assertions[i].Expr, 0, fmt.Sprintf(T("断言表达式 %d"), i+1))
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
						ui.Icon(c, iconClose).FontSize(11).TextColor(col)
					})
					if del.Clicked() {
						tab.Req.Assertions = append(tab.Req.Assertions[:i], tab.Req.Assertions[i+1:]...)
						tab.Dirty = true
					}
				})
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

// ---------------------------------------------------------------------------
// 文档
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// 变量 chips 与 URL 工具
// ---------------------------------------------------------------------------

func (a *app) varChips(c *ui.Context, tab *tab) {
	t := c.Theme()
	names := requestVarNames(tab)
	if len(names) == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Padding(0, 2).Children(func() {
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
