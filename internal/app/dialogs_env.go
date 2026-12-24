package app

// 环境管理弹窗：列表、变量表与增删改。

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// envPanelWidth is the dialog's width in layout units: the design's 900, or
// what the window holds. The smallest supported window is 800, and the panel
// keeps 32 DIP of margin there rather than pushing 保存 past the right edge.
func envPanelWidth(w float32) float32 {
	return dialogPanelWidth(envDesignWidth, w)
}

// envColumns are the two column widths the dialog places against each other:
// the list of environments and the variable name field. The rest of the table
// is either fixed or takes what is left.
type envColumns struct {
	list, name float32
}

// envColumnsFor keeps the design's list and name column while the value column
// still gets room to read and edit. A narrower panel hands their room over to
// it: at the 800 DIP minimum window the design's pair leaves the value field
// about five characters.
func envColumnsFor() envColumns {
	panelW := envPanelWidth(ui.Current().Size().Peek().Width)
	design := envColumns{list: envListWidth, name: envColName}
	if envValueWidth(panelW, design) >= envValueMin {
		return design
	}
	return envColumns{list: envListCompact, name: envColCompact}
}

// envValueWidth is what the value column gets of the panel: everything the
// list, the pane's padding, the table's padding, the gaps and the fixed
// columns leave behind.
func envValueWidth(panelW float32, cols envColumns) float32 {
	rest := cols.list + envColEnabled + cols.name + envColSecret + envTailWidth +
		2*envPanePadX + 2*envRowPadX + 4*envColGap
	return panelW - rest
}

// envPanelHeight is the panel's ceiling in a window of height h: 88% of it so
// a footer stays reachable, and never more than the design's own height.
func envPanelHeight(h float32) float32 {
	if h <= 0 {
		return envDesignMaxHeight
	}
	return min(h*0.88, envDesignMaxHeight)
}

// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
// The environment manager is the one dialog wider than appModal's 720: it sets a
// list of environments beside a five-column table of their variables, and that
// pair does not fit in 720. appModal is shared with the other dialogs, so this
// shell asks for its own width rather than widening all of them.
//
// Width and height follow the window as it resizes: the dialog is opened once
// and stays, so a size read here as a number would keep the first window's
// clamp — shrink the window with the dialog open and the panel is wider than
// the screen, pushing 保存 off it.
//
// Escape is taken by the shell rather than left to ui.Dialog's layer dismiss,
// because it closes in two steps: the new-environment field first, the panel
// after. A held key repeats, and the repeat must not go on to close the panel
// under the field the first press just closed (ShortcutRepeated, as a toggle
// reads it) — which is why the handler lives here, where it is present for as
// long as the dialog is, and not on the field that goes away with the press.
func (a *app) envModal(open *ui.Signal[bool], fill func()) {
	size := ui.Current().Size()
	ui.Dialog(open, func(panel ui.Element) {
		// mygo's Dialog styles its panel with MaxWidth(560) in layout units; the
		// design's 900 has to say so again or the panel is clamped there and the
		// value column of the table is squeezed to a sliver. MaxWidth carries the
		// same clamped number as Width: a panel wider than the window would push
		// 保存 past its right edge.
		panel.Style(s.Width(func() float32 { return envPanelWidth(size.Get().Width) }),
			s.MaxWidth(func() float32 { return envPanelWidth(size.Get().Width) }),
			s.MaxHeight(func() float32 { return envPanelHeight(size.Get().Height) }),
			s.Padding(0, 0), s.Gap(0))
		body := ui.Column().Style(s.Gap(0))
		body.OverlayShortcut(0, ui.KeyEscape, func() {
			repeated := ui.Current().ShortcutRepeated()
			// The field is open: the press closes it alone. The repeats of the
			// same hold stop here too, or they would close the dialog the
			// press just spared.
			if a.envNewOpen.Peek() {
				if !repeated {
					a.envCancelNew()
				}
				return
			}
			// The field is closed: a fresh press closes the dialog as before,
			// a held one does nothing.
			if repeated {
				return
			}
			open.Set(false)
		})
		body.Children(fill)
	})
}

// envSelSignal mirrors the selected environment of a collection for the view:
// the dialog's list, its tinted row and the editing pane all follow it. The
// map stays the source of truth for the rest of the app (send, remember), and
// the signal is seeded from it the first time the dialog asks.
func (a *app) envSelSignal(key string) *ui.Signal[string] {
	if a.envSel == nil {
		a.envSel = map[string]*ui.Signal[string]{}
	}
	sig := a.envSel[key]
	if sig == nil {
		sig = ui.NewSignal(a.envNames[key])
		a.envSel[key] = sig
	}
	return sig
}

// setEnvSelected picks the environment an env dialog edits, in the map and in
// the signal the dialog follows.
func (a *app) setEnvSelected(col *collection, name string) {
	if col == nil {
		return
	}
	key := envKey(col)
	a.envNames[key] = name
	a.envSelSignal(key).Set(name)
}

// envShowSecretSig is the dialog's "show secrets" switch: it mirrors the plain
// field, so the table's cells can follow a tick.
func (a *app) envShowSecretSig() *ui.Signal[bool] {
	if a.envShowSecretS == nil {
		a.envShowSecretS = ui.NewSignal(a.envShowSecret)
	}
	return a.envShowSecretS
}

// envRevSignal is a revision counter for the editing pane: the variable list
// lives in a plain slice on the environment, so adding, removing or reordering
// a row bumps this and the pane rebuilds.
func (a *app) envRevSignal() *ui.Signal[int] {
	if a.envRev == nil {
		a.envRev = ui.NewSignal(0)
	}
	return a.envRev
}

func (a *app) envTouch() {
	rev := a.envRevSignal()
	rev.Set(rev.Peek() + 1)
}

// The environment manager is drawn at the size the design fixes, so every band
// and column of it is a named constant rather than a number in the layout.
const (
	envDesignWidth     float32 = 900
	envDesignHeight    float32 = 442 // 48 title + 342 body + 52 footer, as drawn
	envDesignMaxHeight float32 = 460
	envTitleHeight     float32 = 48
	envFooterHeight    float32 = 52
	envListWidth       float32 = 196
	envRowHeight       float32 = 34
	// The trash at the end of an environment row: 24 square inside the 34 DIP
	// row, wide enough to hit without crowding the name beside it.
	envDeleteBox  float32 = 24
	envHeadHeight float32 = 30
	// The fixed columns of the variable table: the 启用 box, the name field and
	// the 敏感值 box. The value column takes what is left of the width.
	envColEnabled float32 = 46
	envColName    float32 = 180
	envColSecret  float32 = 64
	// What the list and the name field draw at while a narrow window clamps the
	// panel: they give the difference to the value column, which the clamp
	// otherwise leaves too narrow to read.
	envListCompact float32 = 168
	envColCompact  float32 = 140
	// The value column's floor, in the width it needs to show about ten
	// characters, and the spacing that decides how much of the panel is left
	// for it: the pane's side padding, a table row's, and the gap between two
	// columns.
	envValueMin float32 = 100
	envPanePadX float32 = 18
	envRowPadX  float32 = 10
	envColGap   float32 = 8
	// The tail of a variable row: the two sort buttons and the delete cross.
	// They keep their room while hidden, so the columns do not shift under the
	// pointer as it crosses a row.
	envTailWidth float32 = 70
)

// envIconTrash marks an environment's delete button. It is parsed once, as the
// other inline icons of this app are.
var envIconTrash = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/><path d="M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12"/><path d="M10 11v6M14 11v6"/></svg>`))

func (a *app) envDialog() {
	a.envModal(a.envOpen, func() {
		col := a.currentCollection()
		if col == nil {
			ui.Text(T("请先打开集合。")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		if a.envNames[envKey(col)] == "" && len(col.EnvOrder) > 0 {
			a.setEnvSelected(col, col.EnvOrder[0])
		}
		// The body height and the column widths are the panel's to keep in step
		// with the window: the dialog opens once and stays, so both are read
		// again whenever the window resizes.
		ui.Dynamic(func() {
			sz := ui.Current().Size().Get()
			// A definite body height: the title bar and the footer keep their
			// places, and a long list or a long table scrolls inside rather
			// than pushing the footer past the window.
			panelH := min(envDesignHeight, envPanelHeight(sz.Height))
			bodyH := max(panelH-envTitleHeight-envFooterHeight, 180)
			cols := envColumnsFor()
			a.envHeader()
			ui.Row().Style(s.Height(bodyH), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				// The left column is rebuilt when an environment is added or
				// removed: the list of names lives on the collection, which is
				// not a signal, so the dialog's own revision counter tells the
				// view.
				ui.Dynamic(func() {
					a.envRevSignal().Get()
					a.envList(col, cols)
				})
				a.envPane(col, cols)
			})
			a.envFooter(col)
		})
	})
}

// envHeader is the 48 DIP title bar: the title alone and the close cross. The
// title grows: its width is the content width, which is how the geometry check
// measures that the dialog is wide enough for two columns.
func (a *app) envHeader() {
	ui.Row().Style(s.Height(envTitleHeight), s.Padding(0, 18), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(T("环境变量")).Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.Grow(1))
		// Flat, as the design draws it: a cross in the corner, not a second
		// button competing with the footer.
		dialogCloseButton(T("关闭环境变量"), func() {
			a.envOpen.Set(false)
		})
	})
}

// envList is the column of environments, 196 DIP at the design width. The
// chosen one is the only tinted row: the accent at 12% says where the table on
// the right reads from.
func (a *app) envList(col *collection, cols envColumns) {
	// The chosen environment is a signal: clicking a row moves the tint, the
	// bold label and the editing pane, none of which the once-run view would
	// otherwise see.
	cur := a.envSelSignal(envKey(col))
	ui.Column().Style(s.Width(cols.list), s.Padding(10, 8), s.Gap(2), s.MinHeight(0), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 0, 1)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			// Keyed by the environment's name: the rows of the environments that
			// stay keep their elements when one is added or deleted, and only
			// the new or gone name makes or drops a row.
			ui.For(col.EnvOrder, func(name string) string { return name }, func(name string) {
				// Stretch, not Center: the button inside is as tall as the row, so
				// the whole row is one target, not a band of text with gaps above
				// and below it.
				row := ui.Row().Style(s.Height(envRowHeight), s.Padding(0, 6), s.Gap(4), s.Radius(6), s.Align(s.Stretch),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Background(func() s.Color {
						if cur.Get() == name {
							return s.Palette.Accent.Alpha(0.12)
						}
						return s.Palette.Surface
					}))
				row.Children(func() {
					// The row's name is the button's label, not its child text:
					// MyGo folds a button's texts into its name, and assistive
					// technology is told "环境：dev", which is how the list is
					// found.
					b := ui.ButtonBase().Label(T("环境：")+name).Style(s.Grow(1), s.Justify(s.Start), s.Gap(6))
					b.Children(func() {
						c2 := func() s.Color {
							if cur.Get() == name {
								return s.Palette.Accent
							}
							return s.Palette.Text
						}
						ui.Text(name).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1), s.TextColor(c2),
							s.FontWeight(func() s.Weight {
								if cur.Get() == name {
									return s.Bold
								}
								return s.Regular
							})).Tooltip(name)
					})
					b.OnClick(func() {
						a.setEnvSelected(col, name)
						a.remember()
					})
					del := ui.ButtonBase().Label(T("删除环境 ")+name).Style(s.Width(envDeleteBox), s.Height(envDeleteBox), s.Radius(5), s.Justify(s.Center), s.Align(s.Center), s.AlignSelf(s.Center))
					del.Style(s.Hover(s.Background(s.Palette.Danger.Alpha(0.12))))
					// The last environment stays: the button says so on hover
					// and to assistive technology, since the status line that
					// carries the reason is behind this modal. Both read the
					// revision a delete bumps, so the row that stays refuses
					// the press the moment it becomes the last one.
					onlyOne := func() bool {
						a.envRevSignal().Get()
						return len(col.EnvOrder) <= 1
					}
					del.Disabled(onlyOne)
					del.Tooltip(func() string {
						if onlyOne() {
							return T("至少保留一个环境")
						}
						return ""
					})
					del.Children(func() {
						ui.Icon(envIconTrash).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Danger)))
					})
					del.OnClick(func() {
						a.envDeleteConfirm(col, name)
					})
				})
			})
			ui.Spacer().Style(s.Height(6))
			// The inline field and the button are the two branches of the same
			// signal, so the button really swaps for the field it opens.
			ui.Show(a.envNewOpen, func() {
				// Escape is handled once, in envModal: the field first, the
				// dialog after, and a held key's repeats do not fall through.
				row := ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Height(envRowHeight), s.Padding(0, 6))
				row.Children(func() {
					in := a.ensureForms().input("env-new-name", a.envNewName, func(v string) { a.envNewName = v }).
						Placeholder(T("环境名，回车创建")).Label(T("新建环境"))
					in.Style(s.Grow(1), s.MinWidth(0))
					// A fresh open asks for the caret; the flag is cleared after
					// the frame that focused it, so the next open asks again.
					if a.envNewFocusWanted {
						in.AutoFocus()
						ui.AfterFrame(func() { a.envNewFocusWanted = false })
					}
					in.OnSubmit(func() {
						a.envCreate(col)
					})
					iconbuttonGhost(iconClose, T("取消新建环境"), T("取消输入")).OnClick(func() {
						a.envCancelNew()
					})
				})
			}, func() {
				b := ui.ButtonBase().Label(T("新建环境")).Style(s.Height(32), s.Radius(6), s.Gap(5), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border))
				// The cross took the focus away as the field closed; leaving the
				// keyboard nowhere is a regression, so the button that came back
				// takes it, once the frame that made it drew it.
				if a.envNewFocusWanted {
					ui.AfterFrame(func() {
						if !a.envNewFocusWanted {
							return
						}
						a.envNewFocusWanted = false
						b.Focus()
					})
				}
				b.Children(func() {
					ui.Text(T("+ 新建环境")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				b.OnClick(func() {
					// Clear before opening: the field is made from the model, and
					// emptying it after the branch shows made the empty text depend
					// on whether the rebuild had run yet.
					a.envNewName = ""
					a.envNewFocusWanted = true
					a.envNewOpen.Set(true)
				})
			})
		})
	})
}

// envPane is the editing side: the name, where the secrets go and the table
// of variables.
func (a *app) envPane(col *collection, cols envColumns) {
	// The pane is rebuilt when the selected environment changes or when the
	// variable list is edited: both live in plain fields the once-run view
	// could not follow, so they are read here as signals.
	ui.Dynamic(func() {
		env := col.Envs[a.envSelSignal(envKey(col)).Get()]
		a.envRevSignal().Get()
		a.envPaneBody(col, env, cols)
	})
}

// envPaneBody draws the editing column for env (nil when the collection has
// no environment yet).
func (a *app) envPaneBody(col *collection, env *environment, cols envColumns) {
	// The variable table state kept per environment follows the ones this
	// collection still has: a reload builds new objects, a delete drops one.
	a.pruneEnvCells(col)
	// One scroll for the pane, not one for the table: the design stacks the name,
	// the hint, the table and the add link from the top, and the pane scrolls
	// as a whole when a table grows past it. A scrolling table with the link
	// below it left the link floating at the bottom of the empty space.
	ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Padding(14, envPanePadX), s.Gap(10)).Children(func() {
			if env == nil {
				ui.Text(T("这个集合还没有环境；可在左侧新建。")).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				return
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(T("环境名")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				// The name field binds the environment's persistent signal: a
				// change writes the model, and a rename from elsewhere is
				// picked up when the pane is built again.
				nameSig := a.envNameSignal(env)
				cells := a.envCellTable(env)
				// The field writes its bound signal; the Watch moves a real
				// edit into env.Name (a rename mirrored from elsewhere already
				// equals the model and is skipped).
				watchAfterChange(nameSig.Get, func() string { return env.Name }, func(v string) {
					env.Name = v
					cells.nameAt = v
				})
				singleLineInputSignal(nameSig).Style(s.Width(280)).
					Label(T("环境名"))
				ui.Spacer().Style(s.Grow(1))
				showSecret := a.envShowSecretSig()
				watchAfterChange(showSecret.Get, func() bool { return a.envShowSecret }, func(v bool) {
					a.envShowSecret = v
				})
				ui.Checkbox(showSecret, T("显示敏感值")).Label(T("显示敏感值"))
			})
			if env.SecretsErr != "" {
				ui.Text(T("敏感值解密失败：")+env.SecretsErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
			a.envVarTable(env, cols)
			ui.Row().Children(func() {
				add := ui.ButtonBase().Label(T("添加变量")).Style(s.Height(22), s.Padding(0, 4), s.Radius(5))
				add.Children(func() {
					ui.Text(T("添加变量")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
				})
				add.Style(s.Hover(s.Background(s.Palette.Accent.Alpha(0.12))))
				add.OnClick(func() {
					// A new variable gets its own id: the row key follows the
					// variable, not its place, so appending one keeps the other
					// rows (and their focus) as they are.
					env.Vars = append(env.Vars, KV{Enabled: true, UID: newPackageUID("var")})
					a.envTouch()
				})
			})
		})
	})
}

// envVarTable is the variable table: a header band and one row per variable,
// framed as one box. The inputs inside carry no border until the pointer is on
// their row, which is what makes it read as a table rather than as a column of
// fields.
func (a *app) envVarTable(env *environment, cols envColumns) {
	cells := a.envCellTable(env)
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Height(envHeadHeight), s.Padding(0, envRowPadX), s.Gap(envColGap), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			envHeadCell(T("启用"), envColEnabled, false, s.Center)
			envHeadCell(T("变量名"), cols.name, false, s.Start)
			envHeadCell(T("值"), 0, true, s.Start)
			envHeadCell(T("敏感值"), envColSecret, false, s.Center)
			ui.Row().Style(s.Width(envTailWidth))
		})
		if len(env.Vars) == 0 {
			ui.Text(T("这个环境还没有变量")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(14, 10))
			return
		}
		// The rows bind the cells kept on the app for this environment: they
		// follow env.Vars row by row (by UID when the variable has one, by its
		// place otherwise), so a rebuild keeps the cells of the variables that
		// stayed and starts over only for a row the model changed underneath.
		ui.For(cells.items(env.Vars), func(it envVarItem) string { return it.key }, func(it envVarItem) {
			cell := cells.rows[it.key]
			if cell == nil {
				return
			}
			a.envVarRow(env, cell, it, cols)
		})
	})
}

// envHeadCell is one column title of the table.
func envHeadCell(label string, w float32, grow bool, align s.Alignment) {
	cell := ui.Row().Style(s.Justify(align), s.Align(s.Center))
	if grow {
		cell = cell.Style(s.Grow(1)).Style(s.MinWidth(0))
	} else {
		cell = cell.Style(s.Width(w))
	}
	cell.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// envVarRow is one variable. Its fields look like cells while the pointer is
// elsewhere, and the row's own controls (order, delete) show on hover only.
//
// Every cell binds the row's persistent signal (see table_cells.go) and writes
// the variable by its place in env.Vars when the user changes it: the model
// stays the source for saving and sending, and a slice appended to (a new
// array) or reordered is followed by index at the moment of the write, with
// bounds checked.
func (a *app) envVarRow(env *environment, cell *envVarRowCells, it envVarItem, cols envColumns) {
	t := ui.Untrack(ui.Current().Theme)
	i := it.idx
	if i < 0 || i >= len(env.Vars) {
		return
	}
	row := ui.Row().Style(s.Height(envRowHeight), s.Padding(0, envRowPadX), s.Gap(envColGap), s.Align(s.Center),
		s.Hover(s.Background(s.Palette.Surface)))
	if i < len(env.Vars)-1 {
		row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(s.Palette.Border))
	}
	// The pointer on the row shows its reorder and delete controls: the
	// hover state is the row's own signal, so the cross and the arrows
	// become visible and pressable while it is there (a build-time bool kept
	// them invisible and IgnoreInput forever).
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		ui.Row().Style(s.Width(envColEnabled), s.Justify(s.Center)).Children(func() {
			on := envCheck(env, i, cell.enabled, func(v *KV) *bool { return &v.Enabled }, func(v bool) { cell.mEnabled = v }, "")
			on.Label(fmt.Sprintf(T("环境变量启用 %d"), i+1))
		})
		envCellField(env, i, cell.name, func(v *KV) *string { return &v.Name }, func(v string) { cell.mName = v }, fmt.Sprintf(T("环境变量名 %d"), i+1), cols.name, t)
		// A secret value shows its dots until the dialog's "show secrets"
		// switch is on, and then the field itself: the branch reads the row's
		// own secret signal, so ticking the secret box or the dialog's switch
		// swaps the cell in place.
		ui.Show(func() bool {
			return cell.secret.Get() && !a.envShowSecretSig().Get()
		}, func() {
			ui.Text("••••••").Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
				Label(fmt.Sprintf(T("环境变量值 %d（已隐藏）"), i+1))
		}, func() {
			envCellField(env, i, cell.value, func(v *KV) *string { return &v.Value }, func(v string) { cell.mValue = v }, fmt.Sprintf(T("环境变量值 %d"), i+1), 0, t)
		})
		ui.Row().Style(s.Width(envColSecret), s.Justify(s.Center)).Children(func() {
			sec := envCheck(env, i, cell.secret, func(v *KV) *bool { return &v.Secret }, func(v bool) { cell.mSecret = v }, "")
			sec.Label(fmt.Sprintf(T("环境变量敏感 %d"), i+1))
		})
		ui.Row().Style(s.Width(envTailWidth), s.Gap(4), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			// Ordering is not in the design, but it must not be lost: it shows
			// with the pointer on the row, beside the delete cross.
			if i > 0 {
				up := envRowAction(iconChevron, fmt.Sprintf(T("上移环境变量 %d"), i+1), hovered, -90)
				up.OnClick(func() {
					rowMoveUp(env.Vars, i)
					a.envTouch()
				})
			} else {
				ui.Box().Style(s.Width(20))
			}
			if i < len(env.Vars)-1 {
				down := envRowAction(iconChevron, fmt.Sprintf(T("下移环境变量 %d"), i+1), hovered, 90)
				down.OnClick(func() {
					rowMoveDown(env.Vars, i)
					a.envTouch()
				})
			} else {
				ui.Box().Style(s.Width(20))
			}
			del := envRowAction(iconTrash, fmt.Sprintf(T("删除环境变量 %d"), i+1), hovered, 0)
			del.OnClick(func() {
				// Deleting runs when the cross is pressed, on the variable
				// that sits there now; the old shape saved the index for an
				// after-the-loop pass that a once-run view never reached.
				envDeleteVar(env, i)
				a.envTouch()
			})
		})
	})
}

// envCheck binds one check box cell of a variable row to the row's signal.
// A change writes the variable at that place (bounds checked: the slice can
// have moved) and updates the row's snapshot, so the table's own tick keeps
// the row instead of looking like a change made elsewhere.
func envCheck(env *environment, i int, sig *ui.Signal[bool], get func(*KV) *bool, snap func(bool), label string) ui.Element {
	// The box writes its signal directly; this Watch writes the model row and
	// the snapshot when the value differs from what the model holds. A row
	// that moved or vanished (the pane is redrawn on envTouch) is guarded by
	// the bounds check, and a mirrored write already equals the model.
	watchAfterChange(sig.Get, func() bool {
		if i >= 0 && i < len(env.Vars) {
			return *get(&env.Vars[i])
		}
		return sig.Peek()
	}, func(v bool) {
		if i >= 0 && i < len(env.Vars) {
			*get(&env.Vars[i]) = v
		}
		snap(v)
	})
	return ui.Checkbox(sig, label)
}

// envCellField is one text cell of the variable table bound to the row's
// signal. It is drawn as a field at rest, not only while the row is hovered:
// a table of borderless inputs reads as plain text, and nothing then says the
// values can be edited. The text is written into the variable at that place
// when it changes and the row's snapshot follows it.
func envCellField(env *environment, i int, sig *ui.Signal[string], get func(*KV) *string, snap func(string), label string, w float32, t *ui.Theme) {
	// The input writes its signal; the Watch writes the variable at that
	// place (bounds checked: the slice can have moved) and the snapshot, and
	// skips a value already equal to the model's.
	watchAfterChange(sig.Get, func() string {
		if i >= 0 && i < len(env.Vars) {
			return *get(&env.Vars[i])
		}
		return sig.Peek()
	}, func(v string) {
		if i >= 0 && i < len(env.Vars) {
			*get(&env.Vars[i]) = v
		}
		snap(v)
	})
	in := ui.TextInput(sig).Label(label)
	in.Style(s.Padding(appControlPadY, appControlPadX), s.FontSize(12),
		s.Background(t.Background), s.BorderWidth(1.5), s.BorderColor(t.Border))
	if w > 0 {
		in.Style(s.Width(w))
	} else {
		in.Style(s.Grow(1)).Style(s.MinWidth(0))
	}
}

// envRowAction is a row's icon button. It keeps its room and its place in
// the assistive tree while hidden, and takes no press until the pointer is on
// the row, so the row itself stays one target.
func envRowAction(icon *ui.SVG, label string, hovered *ui.Signal[bool], rotate float32) ui.Element {
	// The cross/arrows follow the row's hover signal: transparent and ignoring
	// the pointer while the pointer is elsewhere, visible and pressable while
	// it is on the row. The live bindings keep both in step as the pointer
	// crosses rows (an opacity fixed at build time would stay at 0).
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center)).
		IgnoreInput(func() bool { return !hovered.Get() })
	b.Style(ui.LiveOpacity(func() float32 {
		if hovered.Get() {
			return 1
		}
		return 0
	}))
	b.Children(func() {
		ic := ui.Icon(icon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
		if rotate != 0 {
			ic.Style(s.Rotate(rotate))
		}
	})
	return b
}

// envDeleteVar drops the variable at i, and the secret of that name with it. The
// index, not the name: a row just added has no name yet.
func envDeleteVar(env *environment, i int) {
	if i < 0 || i >= len(env.Vars) {
		return
	}
	if name := env.Vars[i].Name; name != "" {
		delete(env.Secrets, name)
	}
	env.Vars = rowDeleteAt(env.Vars, i)
}

func (a *app) envFooter(col *collection) {
	ui.Row().Style(s.Height(envFooterHeight), s.Padding(0, 18), s.Gap(8), s.Align(s.Center), s.Justify(s.End), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		controlButton(T("取消"), T("取消")).OnClick(func() {
			a.envNewOpen.Set(false)
			a.envOpen.Set(false)
		})
		// The label is "保存", not "保存环境变量": the dialog saves the one
		// environment it shows, and the shorter word is what the design puts
		// there.
		controlPrimaryButton(T("保存"), T("保存")).OnClick(func() {
			a.envSave(col)
		})
	})
}

// envSave writes the environment being edited. A name typed into the name field
// renames the files first, so the variables land in the renamed environment
// rather than beside it.
func (a *app) envSave(col *collection) {
	key := a.envNames[envKey(col)]
	env := col.Envs[key]
	if env == nil {
		a.envOpen.Set(false)
		return
	}
	oldNames, _ := envVarNamesOnDisk(col, key)
	recorded, err := a.recordEnvironmentVarDeletes(col, env, oldNames)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	fail := func(err error) {
		a.discardPendingDeletes(col, recorded)
		a.setStatus(err.Error(), true)
	}
	if env.Name != key {
		if err := renameEnvironment(col, key, env.Name); err != nil {
			fail(err)
			return
		}
		a.setEnvSelected(col, env.Name)
		// Renaming already moved the files and the map key. If the save that
		// follows fails, put the rename back: leaving it done means the dialog
		// shows the new name while the variables were never written to it, and
		// the next open reads an environment that is only half saved.
		if err := saveEnvironment(col, env); err != nil {
			if undoErr := renameEnvironment(col, env.Name, key); undoErr == nil {
				a.setEnvSelected(col, key)
			}
			fail(err)
			return
		}
	} else if err := saveEnvironment(col, env); err != nil {
		fail(err)
		return
	}
	a.envNewOpen.Set(false)
	a.envOpen.Set(false)
	a.remember()
	a.setStatus(T("已保存环境 ")+env.Name, false)
}

// envCancelNew closes the inline field without creating anything: Escape
// while the field is open and the cross at its end both come here, so the
// dialog stays up and the field's text is dropped for the next open. The
// button that replaces the field takes the focus back, which the cross and
// the closed field took away (see envNewFocusWanted).
func (a *app) envCancelNew() {
	a.envNewName = ""
	a.envNewOpen.Set(false)
	a.envNewFocusWanted = true
}

// envCreate makes the environment named in the list's inline field.
func (a *app) envCreate(col *collection) {
	env, err := createEnvironment(col, a.envNewName)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setEnvSelected(col, env.Name)
	a.envNewName = ""
	a.envNewOpen.Set(false)
	a.envTouch()
	a.remember()
	a.setStatus(T("已新建环境 ")+env.Name, false)
}

// envDeleteConfirm asks before an environment goes: the row's trash sits one
// press from the environment file, every variable in it and their secrets, and
// a bound collection queues all of them for deletion on the server.
func (a *app) envDeleteConfirm(col *collection, name string) {
	// The list can outlive the environment it names, when something else
	// reloaded or removed it: then there is nothing to ask about.
	env := col.Envs[name]
	if env == nil {
		return
	}
	a.confirmTitle = T("删除环境")
	a.confirmText = Tf("将删除环境「%s」及其 %d 个变量，无法撤销。", name, len(env.Vars))
	if col.Binding.IsBound() {
		a.confirmText += T("下次同步会从服务器删除它。")
	}
	// The confirm panel clears itself on its close cross only: an Escape or a
	// press on the backdrop leaves confirmOK as the previous confirmation set
	// it, so this one says 「删除」 again or it would ask to 初始化.
	a.confirmOK = ""
	a.confirmRun = func() { a.envDelete(col, name) }
	a.confirmOpen.Set(true)
}

// envDelete removes an environment, keeping the last one: a collection with no
// environment has nothing to send with, and the file it lives in is the only
// copy of its variables.
func (a *app) envDelete(col *collection, name string) {
	if len(col.EnvOrder) <= 1 {
		a.setStatus(T("至少保留一个环境"), true)
		return
	}
	if err := a.deleteEnvironmentForSync(col, name); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if a.envNames[envKey(col)] == name {
		next := ""
		if len(col.EnvOrder) > 0 {
			next = col.EnvOrder[0]
		}
		a.setEnvSelected(col, next)
	}
	a.envNewOpen.Set(false)
	a.envTouch()
	a.remember()
	a.setStatus(T("已删除环境 ")+name, false)
}
