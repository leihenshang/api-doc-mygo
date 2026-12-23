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
//
// The cells bind signals kept on the tab by table key (see table_cells.go),
// not signals seeded per build: a row the table kept through a rebuild keeps
// its signals, and the model stays what is saved and sent.
func (a *app) kvTable(tab *tab, rows *[]KV, opts kvTableOpts) {
	if tab == nil {
		// A table with no tab behind it keeps no state between builds; the
		// inline scope tables go through scopeKVTable, which keeps theirs on
		// the scope state.
		a.kvTableBody(&kvTableCells{}, nil, nil, rows, opts)
		return
	}
	a.kvTableBody(tab.kvCells(opts.key), tab.rowsSignal(), tab, rows, opts)
}

// scopeKVTable draws one of the inline scope settings tables; its cells and
// row revision live on the scope state.
func (a *app) scopeKVTable(s *ScopeState, rows *[]KV, opts kvTableOpts) {
	a.kvTableBody(s.kvCells(opts.key), s.rowsSignal(), nil, rows, opts)
}

func (a *app) kvTableBody(cells *kvTableCells, rowsSig *ui.Signal[int], tab *tab, rows *[]KV, opts kvTableOpts) {
	c := ui.Current()
	_ = c
	cols := kvTableCols(opts)
	widths := tableColWidths(tab, opts.key, cols)
	// touch records an edit this table made to its rows: the tab is dirty and
	// its tables are drawn again; a scope table only tells its own rows.
	touch := func() {
		if tab != nil {
			tab.Dirty = true
			tab.touchRows()
		} else if rowsSig != nil {
			rowsSig.Set(rowsSig.Peek() + 1)
		}
	}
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
		// The cell state starts in line with the model (the build is the
		// component's body, where a row's signals may be made), and a Watch on
		// the row revision re-reconciles whenever a row is added, removed,
		// reordered or changed elsewhere (a URL sync, a test writing the slice
		// and calling touchRows), then bumps the synced signal the list reads.
		cells.reconcile(*rows)
		if rowsSig != nil {
			first := true
			ui.WatchFunc(func() int { return rowsSig.Get() }, func(_, _ int) {
				if first {
					first = false
					return
				}
				cells.reconcile(*rows)
				cells.synced.Set(cells.synced.Peek() + 1)
			}, nil)
		}
		// The rows are keyed by each row's identity (its UID, or its place when
		// the model gave it none): adding, removing or reordering a row keeps
		// the elements of the rows that stay, and a row whose cells were made
		// again (changed elsewhere) carries a new generation, so ui.For builds
		// it again over what the model holds now.
		items := func() []kvRowItem {
			if rowsSig != nil {
				cells.synced.Get()
			}
			return cells.list(*rows)
		}
		ui.Show(func() bool {
			if rowsSig != nil {
				rowsSig.Get()
			}
			return len(*rows) == 0
		}, func() {
			ui.Text(T("还没有内容，点下方「添加一行」。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(10))
		})
		ui.For(items, func(it kvRowItem) string { return it.key }, func(it kvRowItem) {
			cell := cells.rows[it.key]
			if cell == nil {
				return
			}
			a.kvRow(tab, rows, touch, opts, widths, cols, it, cell)
		})
	})
	ui.Spacer().Style(s.Height(8))
	ui.Row().Children(func() {
		b := ui.ButtonBase().Label(T("添加一行")).Style(s.Height(22), s.Padding(0, 4), s.Radius(5), s.NoShrink(true),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.12))))
		b.Children(func() {
			ui.Text(T("添加一行")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		})
		b.OnClick(func() {
			*rows = append(*rows, KV{Enabled: true})
			touch()
		})
	})
}

// kvRow draws one row of a kv table. Every cell binds the row's signal, and
// every write goes back into the model by the row's key, found in the slice
// when the handler runs: a pointer or index taken at build time would go to
// whichever row moved there since.
func (a *app) kvRow(tab *tab, rows *[]KV, touch func(), opts kvTableOpts, widths []*ui.Signal[float32], cols []tableCol, it kvRowItem, cell *kvRowCells) {
	i := it.idx
	key := it.key
	row := ui.Row().Style(s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center),
		s.Hover(s.Background(s.Palette.Surface)))
	if i < len(*rows)-1 {
		row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
	}
	// The hover state is the row's own signal so the row's controls really
	// become pressable while the pointer is on it.
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		ui.Row().Style(s.Width(34), s.Justify(s.Center)).Children(func() {
			ui.Checkbox(cell.enabled, "").Label(fmt.Sprintf(T("%s 启用 %d"), opts.key, i+1)).OnChange(func() {
				v := cell.enabled.Get()
				if j := kvRowIndexOf(*rows, key); j >= 0 {
					(*rows)[j].Enabled = v
				}
				cell.mEnabled = v
			})
		})
		tableCols(widths, cols, 0, func(ci int) {
			tableBodyCell(func() {
				switch cols[ci].slot {
				case "name":
					kvCellText(a, tab, cell.name, fmt.Sprintf(T("%s 名称 %d"), opts.key, i+1), key, rows, func(r *KV, v string) { r.Name = v }, func(v string) { cell.mName = v })
				case "value":
					kvCellText(a, tab, cell.value, fmt.Sprintf(T("%s 值 %d"), opts.key, i+1), key, rows, func(r *KV, v string) { r.Value = v }, func(v string) { cell.mValue = v })
				case "file":
					ui.Checkbox(cell.file, T("文件")).Label(fmt.Sprintf(T("%s 文件 %d"), opts.key, i+1)).OnChange(func() {
						v := cell.file.Get()
						if j := kvRowIndexOf(*rows, key); j >= 0 {
							if v {
								(*rows)[j].Type = "file"
							} else {
								(*rows)[j].Type = ""
							}
						}
						cell.mFile = v
						if tab != nil {
							tab.Dirty = true
						}
					})
				case "desc":
					kvCellText(a, tab, cell.desc, fmt.Sprintf(T("%s 说明 %d"), opts.key, i+1), key, rows, func(r *KV, v string) { r.Description = v }, func(v string) { cell.mDesc = v })
				}
			})
		})
		ui.Row().Style(s.Width(40), s.Gap(0), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			kvOrderButton("↑", fmt.Sprintf(T("上移%s%d"), opts.key, i+1),
				func() bool { return hovered.Get() && i > 0 }, func() {
					if rowMoveUp(*rows, i) {
						touch()
					}
				}, i > 0)
			kvOrderButton("↓", fmt.Sprintf(T("下移%s%d"), opts.key, i+1),
				func() bool { return hovered.Get() && i < len(*rows)-1 }, func() {
					if rowMoveDown(*rows, i) {
						touch()
					}
				}, i < len(*rows)-1)
		})
		del := ui.ButtonBase().Label(fmt.Sprintf(T("删除%s%d"), opts.key, i+1)).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).
			IgnoreInput(func() bool { return !hovered.Get() })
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
			if i < len(*rows) {
				*rows = rowDeleteAt(*rows, i)
				touch()
			}
		})
	})
}

// kvCellText is one text cell of a kv table bound to the row's signal: the
// input shows the signal, and each change writes the model row the key names
// and updates the row's snapshot, so the table's own edits keep the row and
// its focus while a change from elsewhere rebuilds it.
func kvCellText(a *app, tab *tab, sig *ui.Signal[string], label, key string, rows *[]KV, set func(*KV, string), snap func(string)) {
	in := textInputSignal(sig).Label(label)
	in.Style(s.FontSize(11.5), s.Height(26), s.Padding(2, 8), s.Background(s.Palette.
		Background), s.BorderWidth(1.5), s.BorderColor(s.Palette.
		Border), s.MinWidth(0), s.Grow(1), s.Shrink(1))
	a.attachVarTooltip(tab, in.Element, sig.Peek())
	in.OnChange(func() {
		v := sig.Get()
		if j := kvRowIndexOf(*rows, key); j >= 0 {
			set(&(*rows)[j], v)
		}
		snap(v)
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
func tableColWidths(tab *tab, key string, cols []tableCol) []*ui.Signal[float32] {
	out := make([]*ui.Signal[float32], len(cols))
	for i, col := range cols {
		if i == len(cols)-1 {
			continue
		}
		out[i] = tableColSignal(tab, key, col.slot, col.def)
	}
	return out
}

// tableColSignal is one column's draggable width as a signal, which the split
// between this column and the rest follows while the divider is dragged. The
// map of plain widths stays the app-facing value (a test reads it, and it is
// what save or a restore writes): the effect keeps the two in step, so a drag
// reaches the field and a field changed anywhere reaches the divider.
func tableColSignal(tab *tab, key, slot string, def float32) *ui.Signal[float32] {
	if tab == nil {
		// A table with no tab behind it (the scope settings page) has nowhere
		// to remember a width: the column keeps its default and can still be
		// dragged for as long as the tree stands.
		return ui.NewSignal(def)
	}
	w := tableColWidth(tab, key, slot, def)
	k := key + ":" + slot
	if tab.colSigs == nil {
		tab.colSigs = map[string]*ui.Signal[float32]{}
	}
	sig := tab.colSigs[k]
	if sig == nil {
		sig = ui.NewSignal(*w)
		tab.colSigs[k] = sig
	}
	ui.Effect(func() {
		v := sig.Get()
		if p := tab.tableWidths[k]; p != nil && *p != v {
			*p = v
		}
	})
	return sig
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
		// A column the map does not know yet takes the width its divider
		// already shows, so replacing the map (a restored layout) does not
		// jump the columns back to their defaults.
		w := def
		if sig := tab.colSigs[k]; sig != nil {
			w = sig.Peek()
		}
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
func tableCols(widths []*ui.Signal[float32], cols []tableCol, i int, cell func(int)) {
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
		ui.SplitPercent(widths[i], first, rest).
			Gap(tableColGap).Limits(lim).Style(s.Grow(1), s.Height(s.Percent(100)))
		return
	}
	ui.Split(widths[i], first, rest).
		Gap(tableColGap).Limits(lim).Style(s.Grow(1), s.Height(s.Percent(100)))
}

// tableHeadCell is one column label. It draws no rule of its own: the column
// boundary is the split's divider, whose accent line the pointer brings out
// when it is over the boundary (see tableCols), so a table at rest reads as
// labels over inputs instead of a grid of vertical lines.
func tableHeadCell(col tableCol) {
	e := ui.Row().Style(s.Height(s.Percent(100)), s.Padding(0, 4), s.Align(s.Center))
	if col.center {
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
// not it shows, and takes no press until the row is hovered. show is a
// function of the row's hover signal, so the arrow becomes pressable while the
// pointer is on the row instead of being fixed at the state it was built with.
func kvOrderButton(glyph, label string, show func() bool, run func(), exists bool) {
	if !exists {
		ui.Box().Style(s.Width(20))
		return
	}
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Radius(4), s.Justify(s.Center), s.Align(s.Center)).
		IgnoreInput(func() bool { return !show() })
	b.Style(ui.LiveOpacity(func() float32 {
		if show() {
			return 1
		}
		return 0
	}))
	b.Children(func() {
		ui.Text(glyph).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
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
		in.Style(s.Width(w), s.NoShrink(true))
	} else {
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
	b := ui.ButtonBase().Label(label).Style(s.Height(22), s.Padding(0, 4), s.Radius(5), s.NoShrink(true), s.Hover(s.Background(s.Palette.Accent.Alpha(0.12))))
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
	})
	return b
}
