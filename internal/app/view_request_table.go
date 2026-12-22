package app

// 请求编辑器里的键值表格与字段表格。

import (
	"fmt"

	s "github.com/egoist/mygo/style"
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
func (a *app) kvTable(tab *tab, rows *[]KV, opts kvTableOpts) {
	c := ui.Current()
	_ = c
	cols := kvTableCols(opts)
	widths := tableColWidths(tab, opts.key, cols)
	ui.Column().Style(s.Gap(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10)).Children(func() {
		ui.Row().Style(s.Height(30), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			// The tick column needs a header too: without one the row of labels
			// started at 名称 while the rows started at the checkbox, so the
			// whole header sat one column to the right of its own content.
			ui.Row().Style(s.Width(34), s.Justify(s.Center)).Children(func() {
				ui.Text(T("启用")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
			})
			tableCols(widths, cols, 0, func(i int) {
				tableHeadCell(cols[i])
			})
			// The row's own controls keep their room while hidden, so the
			// columns do not shift as the pointer crosses a row.
			ui.Box().Style(s.Width(40))
			ui.Box().Style(s.Width(20))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(*rows) == 0 {
			ui.Text(T("还没有内容，点下方「添加一行」。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
		}
		// Delete after the loop, not inside it. `for i := range *rows` fixes the
		// length when it starts; removing row i shrank the slice and the next
		// iteration indexed past the end, so deleting a middle row panicked with
		// "index out of range". This is the shared table, so parameters, headers,
		// variables, form fields and the field table all crashed the same way.
		delAt := -1
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range *rows {
			i := i
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
			if i < len(*rows)-1 {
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
				ui.Row().Style(s.Width(34), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep (*rows)[i].Enabled in a *ui.Signal and pass it
					checkboxField(&(*rows)[i].Enabled, "").Label(fmt.Sprintf(T("%s 启用 %d"), opts.key, i+1))
				})
				tableCols(widths, cols, 0, func(ci int) {
					tableBodyCell(func() {
						// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						switch cols[ci].slot {
						case "name":
							a.kvFieldFill(tab, &(*rows)[i].Name, fmt.Sprintf(T("%s 名称 %d"), opts.key, i+1))
						case "value":
							a.kvFieldFill(tab, &(*rows)[i].Value, fmt.Sprintf(T("%s 值 %d"), opts.key, i+1))
						case "file":
							isFile := (*rows)[i].Type == "file"
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep isFile in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							checkboxField(&isFile, T("文件")).Label(fmt.Sprintf(T("%s 文件 %d"), opts.key, i+1)).OnChange(func() {
								if isFile {
									(*rows)[i].Type = "file"
								} else {
									(*rows)[i].Type = ""
								}
								if tab != nil {
									tab.Dirty = true
								}

							})
						case "desc":
							a.kvFieldFill(tab, &(*rows)[i].Description, fmt.Sprintf(T("%s 说明 %d"), opts.key, i+1))
						}
					})
				})
				ui.Row().Style(s.Width(40), s.Gap(0), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					kvOrderButton("↑", fmt.Sprintf(T("上移%s%d"), opts.key, i+1), hovered && i > 0, func() {
						if rowMoveUp(*rows, i) && tab != nil {
							tab.Dirty = true
						}
					}, i > 0)
					kvOrderButton("↓", fmt.Sprintf(T("下移%s%d"), opts.key, i+1), hovered && i < len(*rows)-1, func() {
						if rowMoveDown(*rows, i) && tab != nil {
							tab.Dirty = true
						}
					}, i < len(*rows)-1)
				})
				del := ui.ButtonBase().Label(fmt.Sprintf(T("删除%s%d"), opts.key, i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(!hovered)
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
				// TODO(mygo 1.0): this handler changes delAt, tab.Dirty, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				del.OnClick(func() {
					delAt = i
					if tab != nil {
						tab.Dirty = true
					}
				})
			})
		}
		if delAt >= 0 {
			*rows = rowDeleteAt(*rows, delAt)
		}
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Children(func() {
		b := ui.ButtonBase().Label(T("添加一行")).Style(s.Height(22), s.Padding(0, 4), s.Radius(5), s.NoShrink(true))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Background(s.Palette.Accent.Alpha(0.12)))
		}
		b.Children(func() {
			ui.Text(T("添加一行")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		})
		// TODO(mygo 1.0): this handler changes *rows, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			*rows = append(*rows, KV{Enabled: true})
			if tab != nil {
				tab.Dirty = true
			}
		})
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
func tableCols(widths []*float32, cols []tableCol, i int, cell func(int)) {
	if i >= len(cols)-1 {
		cell(i) // 最后一列占满剩余
		return
	}
	first := func() { cell(i) }
	rest := func() { tableCols(widths, cols, i+1, cell) }
	minSecond := float32(0)
	for _, col := range cols[i+1:] {
		minSecond += col.min
	}
	lim := ui.SplitLimits{FirstMin: cols[i].min, SecondMin: minSecond}
	if cols[i].pct > 0 {
		// 按比例分的列：拖动改的是占比，窗口变窄时整表等比收缩，
		// 最后一列不会被挤成一条缝。
		// TODO(mygo 1.0): SplitLimits is a split's .Limits in 1.0, called before Style
		// TODO(mygo 1.0): SplitGap is a split's .Gap in 1.0, called before Style
		ui.SplitPercent(splitSignal(widths[i]), first, rest).
			Gap(tableColGap).Limits(lim).Style(s.Grow(1), s.Height(s.Percent(100)))
		return
	}
	ui.Split(splitSignal(widths[i]), first, rest).
		Gap(tableColGap).Limits(lim).Style(s.Grow(1), s.Height(s.Percent(100)))
}

// tableHeadCell is one column label. It draws no rule of its own: the column
// boundary is the split's divider, whose accent line the pointer brings out
// when it is over the boundary (see tableCols), so a table at rest reads as
// labels over inputs instead of a grid of vertical lines.
func tableHeadCell(col tableCol) {
	e := ui.Row().Style(s.Height(s.Percent(100)), s.Padding(0, 4), s.Align(s.Center))
	if col.center {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		e = e.Style(s.Justify(s.Center))
	}
	e.Children(func() {
		ui.Text(col.head).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// tableBodyCell wraps one column's control with the padding that keeps the
// inputs of two columns apart while the panes themselves stay flush.
func tableBodyCell(body func()) {
	ui.Row().Style(s.Height(s.Percent(100)), s.Padding(0, 4), s.Align(s.Center)).Children(body)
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
func kvOrderButton(glyph, label string, show bool, run func(), exists bool) {
	if !exists {
		ui.Box().Style(s.Width(20))
		return
	}
	opacity := float32(0)
	if show {
		opacity = 1
	}
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Radius(4), s.Justify(s.Center), s.Align(s.Center), s.Opacity(opacity)).IgnoreInput(!show)
	b.Children(func() {
		col := s.Palette.TextMuted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			col = s.Palette.Text
		}
		ui.Text(glyph).Style(s.FontSize(12), s.TextColor(col))
	})
	b.OnClick(func() {
		run()
	})
}

// kvFieldFill is a table cell's input: it fills the column the split gave it,
// so a dragged boundary moves the input with the header rule above it. The
// outline is there at rest — a table of borderless inputs reads as plain text,
// and the whole point of the table is that its values can be edited.
func (a *app) kvFieldFill(tab *tab, v *string, label string) {
	in := textInputField(v).Label(label).Style(s.FontSize(11.5), s.Height(26), s.Padding(2, 8), s.Background(s.Palette.
		Background), s.BorderWidth(1.5), s.BorderColor(s.Palette.
		Border), s.MinWidth(0), s.Grow(1), s.Shrink(1))
	a.attachVarTooltip(tab, in.Element, *v)
}

func (a *app) kvField(tab *tab, v *string, w float32, label string) {
	in := textInputField(v).Label(label).Style(s.FontSize(11.5), s.Height(26), s.Padding(2, 8), s.Background(s.Palette.
		Background), s.BorderWidth(1.5), s.BorderColor(s.Palette.
		Border), s.MinWidth(0))
	if w > 0 {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		in.Style(s.Width(w), s.NoShrink(true))
	} else {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		in.Style(s.Grow(1)).Style(s.MinWidth(100))
	}
	a.attachVarTooltip(tab, in.Element, *v)
}

// tableHead is the heading row above a table: the section's own title on the
// left and its actions on the right, as the design has it above the parameter
// and header tables.
func tableHead(title string, actions func()) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 2)).Children(func() {
		ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.Grow(1), s.Shrink(1))
		if actions != nil {
			actions()
		}
	})
}

func linkButton(label string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Height(22), s.Padding(0, 4), s.Radius(5), s.NoShrink(true))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(s.Background(s.Palette.Accent.Alpha(0.12)))
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
	})
	return b
}
