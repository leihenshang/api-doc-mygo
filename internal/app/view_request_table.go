package app

// 请求编辑器里的键值表格与字段表格。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// requestSectionLabels are the request pane's segments, in the order
// tab.Section indexes them. 设置 is last: it used to be a dialog behind the ⋯
// menu, and the design makes it a segment of its own.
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
			// The tick column needs a header too: without one the row of labels
			// started at 名称 while the rows started at the checkbox, so the
			// whole header sat one column to the right of its own content.
			ui.Row(c).Width(34).Justify(ui.Center).Children(func() {
				ui.Text(c, T("启用")).FontSize(10.5).TextColor(t.TextMuted)
			})
			nameWidth := tableNameWidth(tab, opts.key, 110)
			ui.Split(c, nameWidth, func() {
				ui.Row(c).HeightPercent(100).AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("名称")).FillWidth().FontSize(11).TextColor(t.TextMuted)
				})
			}, func() {
				ui.Row(c).HeightPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("值")).Grow(1).FontSize(11).TextColor(t.TextMuted)
					if withFiles {
						ui.Text(c, T("文件")).Width(64).FontSize(11).TextColor(t.TextMuted)
					}
					if opts.withDesc {
						ui.Text(c, T("说明")).Width(110).FontSize(11).TextColor(t.TextMuted)
					}
				})
			}).Grow(1).HeightPercent(100).SplitLimits(ui.SplitLimits{FirstMin: 80, SecondMin: 100})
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
				ui.Row(c).Width(34).Justify(ui.Center).Children(func() {
					ui.Checkbox(c, &(*rows)[i].Enabled, "").Label(fmt.Sprintf(T("%s 启用 %d"), opts.key, i+1))
				})
				// The name and description columns give way as the pane narrows;
				// the value column keeps a floor, since a value cut to nothing
				// is the one column that cannot be read at all.
				kvField(c, &(*rows)[i].Name, *tableNameWidth(tab, opts.key, 110), fmt.Sprintf(T("%s 名称 %d"), opts.key, i+1))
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
					kvFieldShrink(c, &(*rows)[i].Description, 110, 55, fmt.Sprintf(T("%s 说明 %d"), opts.key, i+1))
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
					ui.Icon(c, iconTrash).FontSize(12).TextColor(col)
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

// tableNameWidth is the draggable width of a table's name column. It lives on
// the tab so each request remembers how the user sized its own tables.
func tableNameWidth(tab *tab, key string, def float32) *float32 {
	if tab == nil {
		w := def
		return &w
	}
	if tab.tableWidths == nil {
		tab.tableWidths = map[string]*float32{}
	}
	k := key + ":name"
	if _, ok := tab.tableWidths[k]; !ok {
		w := def
		tab.tableWidths[k] = &w
	}
	return tab.tableWidths[k]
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
		in.Width(w).Shrink(0)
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
