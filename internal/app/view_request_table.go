package app

// 请求编辑器里的键值表格与字段表格。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

type kvTableOpts struct {
	key      string // a11y prefix and key namespace: query / header / var / form
	withDesc bool
	files    bool
}

// kvTable is the one table look of the request page: framed, a grey header
// band, 34 DIP rows with a rule between them, and inputs that carry no border
// until the row is hovered. Parameters, headers, variables and form fields all
// use it, so they line up with each other and with the design.
func (a *app) kvTable(c *ui.Context, tab *tab, rows *[]KV, opts kvTableOpts) {
	t := c.Theme()
	cols := kvTableCols(opts)
	widths := tableColWidths(tab, opts.key, cols)
	ui.Column(c).Gap(0).Border(1, t.Border).Radius(10).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			// The tick column needs a header too: without one the row of labels
			// started at 名称 while the rows started at the checkbox, so the
			// whole header sat one column to the right of its own content.
			ui.Row(c).Width(34).Justify(ui.Center).Children(func() {
				ui.Text(c, T("启用")).FontSize(10.5).TextColor(t.TextMuted)
			})
			tableCols(c, widths, cols, 0, func(c *ui.Context, i int) {
				tableHeadCell(c, cols[i])
			})
			// The row's own controls keep their room while hidden, so the
			// columns do not shift as the pointer crosses a row.
			ui.Box(c).Width(40)
			ui.Box(c).Width(20)
		})
		if len(*rows) == 0 {
			ui.Text(c, T("还没有内容，点下方「添加一行」。")).FontSize(11).TextColor(t.TextMuted).Padding(10)
		}
		// Delete after the loop, not inside it. `for i := range *rows` fixes the
		// length when it starts; removing row i shrank the slice and the next
		// iteration indexed past the end, so deleting a middle row panicked with
		// "index out of range". This is the shared table, so parameters, headers,
		// variables, form fields and the field table all crashed the same way.
		delAt := -1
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
				tableCols(c, widths, cols, 0, func(c *ui.Context, ci int) {
					tableBodyCell(c, func() {
						switch cols[ci].slot {
						case "name":
							a.kvFieldFill(c, tab, &(*rows)[i].Name, fmt.Sprintf(T("%s 名称 %d"), opts.key, i+1))
						case "value":
							a.kvFieldFill(c, tab, &(*rows)[i].Value, fmt.Sprintf(T("%s 值 %d"), opts.key, i+1))
						case "file":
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
						case "desc":
							a.kvFieldFill(c, tab, &(*rows)[i].Description, fmt.Sprintf(T("%s 说明 %d"), opts.key, i+1))
						}
					})
				})
				ui.Row(c).Width(40).Gap(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					kvOrderButton(c, "↑", fmt.Sprintf(T("上移%s%d"), opts.key, i+1), hovered && i > 0, func() {
						if rowMoveUp(*rows, i) && tab != nil {
							tab.Dirty = true
						}
					}, i > 0)
					kvOrderButton(c, "↓", fmt.Sprintf(T("下移%s%d"), opts.key, i+1), hovered && i < len(*rows)-1, func() {
						if rowMoveDown(*rows, i) && tab != nil {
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
					delAt = i
					if tab != nil {
						tab.Dirty = true
					}
				}
			})
		}
		if delAt >= 0 {
			*rows = rowDeleteAt(*rows, delAt)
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

// tableColGap is the room the split leaves between two columns. 0 keeps the
// panes flush, so the header rule (drawn on the cell's right edge) sits exactly
// on the boundary, and each cell's own padding makes the visual gap.
const tableColGap = 0

// tableCol is one column of a request table: the width rule the user drags and
// the label above it. A column is measured in DIPs (def), or as a share of the
// room it sits in (pct) so the table keeps its proportions when the pane
// narrows instead of crushing its last column; the last column takes the rest.
type tableCol struct {
	slot   string // width slot on the tab, so each request remembers its own
	def    float32
	pct    float32 // >0: def is a percentage of this split's room
	min    float32
	head   string
	center bool // a label over a checkbox column, centred like its tick
}

// tableColWidths resolves the draggable width of every column but the last.
func tableColWidths(tab *tab, key string, cols []tableCol) []*float32 {
	out := make([]*float32, len(cols))
	for i, col := range cols {
		if i == len(cols)-1 {
			continue
		}
		out[i] = tableColWidth(tab, key, col.slot, col.def)
	}
	return out
}

// tableColWidth is the stored width of one column. It lives on the tab so each
// request remembers how the user sized its own tables.
func tableColWidth(tab *tab, key, slot string, def float32) *float32 {
	if tab == nil {
		w := def
		return &w
	}
	if tab.tableWidths == nil {
		tab.tableWidths = map[string]*float32{}
	}
	k := key + ":" + slot
	if _, ok := tab.tableWidths[k]; !ok {
		w := def
		tab.tableWidths[k] = &w
	}
	return tab.tableWidths[k]
}

// tableNameWidth is the name column of a table; kept as its own name because
// every table has one and the resize tests look it up.
func tableNameWidth(tab *tab, key string, def float32) *float32 {
	return tableColWidth(tab, key, "name", def)
}

// tableCols lays one table row out as a chain of draggable splits and calls
// cell for each column. The header and every body row build the same chain from
// the same widths, so a drag moves the header rule, its label and the input of
// that column together — the misalignment before came from laying the header
// out with fixed widths and the body with gaps.
func tableCols(c *ui.Context, widths []*float32, cols []tableCol, i int, cell func(*ui.Context, int)) {
	if i >= len(cols)-1 {
		cell(c, i) // 最后一列占满剩余
		return
	}
	first := func() { cell(c, i) }
	rest := func() { tableCols(c, widths, cols, i+1, cell) }
	minSecond := float32(0)
	for _, col := range cols[i+1:] {
		minSecond += col.min
	}
	lim := ui.SplitLimits{FirstMin: cols[i].min, SecondMin: minSecond}
	if cols[i].pct > 0 {
		// 按比例分的列：拖动改的是占比，窗口变窄时整表等比收缩，
		// 最后一列不会被挤成一条缝。
		ui.SplitPercent(c, widths[i], first, rest).Grow(1).HeightPercent(100).
			SplitGap(tableColGap).SplitLimits(lim)
		return
	}
	ui.Split(c, widths[i], first, rest).Grow(1).HeightPercent(100).
		SplitGap(tableColGap).SplitLimits(lim)
}

// tableHeadCell is one column label. It draws no rule of its own: the column
// boundary is the split's divider, whose accent line the pointer brings out
// when it is over the boundary (see tableCols), so a table at rest reads as
// labels over inputs instead of a grid of vertical lines.
func tableHeadCell(c *ui.Context, col tableCol) {
	t := c.Theme()
	e := ui.Row(c).HeightPercent(100).Padding(0, 4).AlignItems(ui.Center)
	if col.center {
		e = e.Justify(ui.Center)
	}
	e.Children(func() {
		ui.Text(c, col.head).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// tableBodyCell wraps one column's control with the padding that keeps the
// inputs of two columns apart while the panes themselves stay flush.
func tableBodyCell(c *ui.Context, body func()) {
	ui.Row(c).HeightPercent(100).Padding(0, 4).AlignItems(ui.Center).Children(body)
}

// kvTableCols is the column list of a kv table: 名称, then 值, then the
// optional 文件 / 说明 columns. 值 absorbs the room unless it has neighbours.
func kvTableCols(opts kvTableOpts) []tableCol {
	// 最小值只保证「拖到底还剩一点可读」，别给太大：面板只有 250–350 DIP 时，
	// 两个大最小值加起来会把拖动钳死，看起来像拖不动。
	cols := []tableCol{{slot: "name", def: 110, min: 50, head: T("名称")}}
	switch {
	case opts.files:
		// 值 与 (文件|说明) 按比例分；文件是勾选列，给固定宽度。
		cols = append(cols,
			tableCol{slot: "value", def: 45, pct: 45, min: 50, head: T("值")},
			tableCol{slot: "file", def: 56, min: 48, head: T("文件")})
		if opts.withDesc {
			cols = append(cols, tableCol{slot: "desc", min: 50, head: T("说明")})
		}
	case opts.withDesc:
		cols = append(cols,
			tableCol{slot: "value", def: 50, pct: 50, min: 50, head: T("值")},
			tableCol{slot: "desc", min: 50, head: T("说明")})
	default:
		cols = append(cols, tableCol{slot: "value", min: 60, head: T("值")})
	}
	return cols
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

// kvFieldFill is a table cell's input: it fills the column the split gave it,
// so a dragged boundary moves the input with the header rule above it. The
// outline is there at rest — a table of borderless inputs reads as plain text,
// and the whole point of the table is that its values can be edited.
func (a *app) kvFieldFill(c *ui.Context, tab *tab, v *string, label string) {
	t := c.Theme()
	in := ui.TextInput(c, v).Label(label).FontSize(11.5).Height(26).Padding(2, 8).
		Background(t.Background).Border(1.5, t.Border).MinWidth(0).Grow(1).Shrink(1)
	a.attachVarTooltip(tab, in, *v)
}

func (a *app) kvField(c *ui.Context, tab *tab, v *string, w float32, label string) {
	t := c.Theme()
	in := ui.TextInput(c, v).Label(label).FontSize(11.5).Height(26).Padding(2, 8).
		Background(t.Background).Border(1.5, t.Border).MinWidth(0)
	if w > 0 {
		in.Width(w).Shrink(0)
	} else {
		in.Grow(1).MinWidth(100)
	}
	a.attachVarTooltip(tab, in, *v)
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
