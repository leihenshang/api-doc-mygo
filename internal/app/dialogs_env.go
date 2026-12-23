package app

// 环境管理弹窗：列表、变量表、全局变量与增删改。

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
func envModal(open *ui.Signal[bool], body func()) {
	c := ui.Current()
	_ = c
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	// The design fixes 900, but the smallest supported window is 800: drawing at
	// the design width there pushed the value column and the footer's 保存 past
	// the right edge. Clamp to the window and let the value column absorb it.
	width := envDesignWidth
	if w > 0 && width > w-32 {
		width = w - 32
	}
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Width(width), s.Padding(0, 0), s.Gap(0))
		if h > 0 {
			panel.Style(s.MaxHeight(min(h*0.88, envDesignMaxHeight)))
		}
		ui.Column().Style(s.Gap(0)).Children(body)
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
	envHeadHeight      float32 = 30
	// The tail of a variable row: the two sort buttons and the delete cross.
	// They keep their room while hidden, so the columns do not shift under the
	// pointer as it crosses a row.
	envTailWidth float32 = 70
)

// envIconTrash marks an environment's delete button. It is parsed once, as the
// other inline icons of this app are.
var envIconTrash = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/><path d="M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12"/><path d="M10 11v6M14 11v6"/></svg>`))

func (a *app) envDialog() {
	c := ui.Current()
	_ = c
	envModal(a.envOpen, func() {
		col := a.currentCollection()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if col == nil {
			ui.Text(T("请先打开集合。")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		if a.envNames[envKey(col)] == "" && len(col.EnvOrder) > 0 {
			a.setEnvSelected(col, col.EnvOrder[0])
		}
		// A definite body height: the title bar and the footer keep their
		// places, and a long list or a long table scrolls inside rather than
		// pushing the footer past the window.
		panelH := envDesignHeight
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		if sz := c.Size().Get(); sz.Height > 0 {
			winH := sz.Height
			panelH = min(panelH, winH*0.88)
		}
		bodyH := max(panelH-envTitleHeight-envFooterHeight, 180)
		a.envHeader()
		// TODO(mygo 1.0): .Height(bodyH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(bodyH), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			// The left column is rebuilt when an environment is added or
			// removed: the list of names lives on the collection, which is not a
			// signal, so the dialog's own revision counter tells the view.
			ui.Dynamic(func() {
				a.envRevSignal().Get()
				a.envList(col)
			})
			a.envPane(col)
		})
		a.envFooter(col)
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

// envList is the 196 DIP column of environments. The chosen one is the only
// tinted row: the accent at 12% says where the table on the right reads from.
func (a *app) envList(col *collection) {
	// The chosen environment is a signal: clicking a row moves the tint, the
	// bold label and the editing pane, none of which the once-run view would
	// otherwise see.
	cur := a.envSelSignal(envKey(col))
	ui.Column().Style(s.Width(envListWidth), s.Padding(10, 8), s.Gap(2), s.MinHeight(0), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 0, 1)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, name := range col.EnvOrder {
				name := name
				// Stretch, not Center: the button inside is as tall as the row, so
				// the whole row is one target, not a band of text with gaps above
				// and below it.
				row := ui.Row().Style(s.Height(envRowHeight), s.Padding(0, 8), s.Gap(6), s.Radius(6), s.Align(s.Stretch),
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
					del := ui.ButtonBase().Label(T("删除环境 ")+name).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center))
					del.Style(s.Hover(s.Background(s.Palette.Accent.Alpha(0.12))))
					del.Children(func() {
						ui.Icon(envIconTrash).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Danger)))
					})
					del.OnClick(func() {
						a.envDelete(col, name)
					})
				})
			}
			ui.Spacer().Style(s.Height(6))
			// The inline field and the button are the two branches of the same
			// signal, so the button really swaps for the field it opens.
			ui.Show(a.envNewOpen, func() {
				in := singleLineInput(&a.envNewName).
					Placeholder(T("环境名，回车创建")).Label(T("新建环境"))
				in.Style(s.Grow(1))
				in.OnSubmit(func() {
					a.envCreate(col)
				})
			}, func() {
				b := ui.ButtonBase().Label(T("新建环境")).Style(s.Height(32), s.Radius(6), s.Gap(5), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border))
				b.Children(func() {
					ui.Text(T("+ 新建环境")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				b.OnClick(func() {
					a.envNewOpen.Set(true)
					a.envNewName = ""
				})
			})
		})
	})
}

// envPane is the editing side: the name, where the secrets go, the table of
// variables and the read-only mirror of the collection's globals.
func (a *app) envPane(col *collection) {
	// The pane is rebuilt when the selected environment changes or when the
	// variable list is edited: both live in plain fields the once-run view
	// could not follow, so they are read here as signals.
	ui.Dynamic(func() {
		env := col.Envs[a.envSelSignal(envKey(col)).Get()]
		a.envRevSignal().Get()
		a.envPaneBody(col, env)
	})
}

// envPaneBody draws the editing column for env (nil when the collection has
// no environment yet).
func (a *app) envPaneBody(col *collection, env *environment) {
	// One scroll for the pane, not one for the table: the design stacks the name,
	// the hint, the table, the add link and the globals from the top, and the
	// pane scrolls as a whole when a table grows past it. A scrolling table with
	// the link below it left the link floating at the bottom of the empty space.
	ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Padding(14, 18), s.Gap(10)).Children(func() {
			if env == nil {
				ui.Text(T("这个集合还没有环境；可在左侧新建。")).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				a.envGlobals(col)
				return
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(T("环境名")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				singleLineInput(&env.Name).Style(s.Width(280)).
					Label(T("环境名"))
				ui.Spacer().Style(s.Grow(1))
				ui.Checkbox(a.envShowSecretSig(), T("显示敏感值")).Label(T("显示敏感值")).OnChange(func() {
					a.envShowSecret = a.envShowSecretSig().Get()
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if env.SecretsErr != "" {
				ui.Text(T("敏感值解密失败：")+env.SecretsErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
			a.envVarTable(env)
			ui.Row().Children(func() {
				add := ui.ButtonBase().Label(T("添加变量")).Style(s.Height(22), s.Padding(0, 4), s.Radius(5))
				add.Children(func() {
					ui.Text(T("添加变量")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
				})
				add.Style(s.Hover(s.Background(s.Palette.Accent.Alpha(0.12))))
				add.OnClick(func() {
					env.Vars = append(env.Vars, KV{Enabled: true})
					a.envTouch()
				})
			})
			a.envGlobals(col)
		})
	})
}

// envVarTable is the variable table: a header band and one row per variable,
// framed as one box. The inputs inside carry no border until the pointer is on
// their row, which is what makes it read as a table rather than as a column of
// fields.
func (a *app) envVarTable(env *environment) {
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Height(envHeadHeight), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			envHeadCell(T("启用"), 46, false, s.Center)
			envHeadCell(T("变量名"), 180, false, s.Start)
			envHeadCell(T("值"), 0, true, s.Start)
			envHeadCell(T("敏感值"), 64, false, s.Center)
			ui.Row().Style(s.Width(envTailWidth))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(env.Vars) == 0 {
			ui.Text(T("这个环境还没有变量")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(14, 10))
			return
		}
		// Delete after the loop: `range` fixes the length when it starts, so
		// removing row i mid-loop made the next iteration index past the end.
		// The fifth copy of this bug — the request tables had the same shape.
		// envDeleteVar goes through rowDeleteAt and also drops the variable's
		// secret, which is why the delete is routed through it.
		delAt := -1
		for i := range env.Vars {
			i := i
			a.envVarRow(env, i, &delAt)
		}
		if delAt >= 0 {
			envDeleteVar(env, delAt)
		}
	})
}

// envHeadCell is one column title of the table.
func envHeadCell(label string, w float32, grow bool, align s.Alignment) {
	cell := ui.Row().Style(s.Justify(align), s.Align(s.Center))
	if grow {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		cell = cell.Style(s.Grow(1)).Style(s.MinWidth(0))
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		cell = cell.Style(s.Width(w))
	}
	cell.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// envVarRow is one variable. Its fields look like cells while the pointer is
// elsewhere, and the row's own controls (order, delete) show on hover only.
func (a *app) envVarRow(env *environment, i int, delAt *int) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	v := &env.Vars[i]
	row := ui.Row().Style(s.Height(envRowHeight), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
	if i < len(env.Vars)-1 {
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
		ui.Row().Style(s.Width(46), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep v.Enabled in a *ui.Signal and pass it
			checkboxField(&v.Enabled, "").Label(fmt.Sprintf(T("环境变量启用 %d"), i+1))
		})
		envCellField(&v.Name, fmt.Sprintf(T("环境变量名 %d"), i+1), 180, t)
		// A secret value shows its dots until the dialog's "show secrets"
		// switch is on, and then the field itself: the branch follows a
		// signal, so ticking the box swaps the cell in place.
		ui.Show(func() bool { return v.Secret && !a.envShowSecretSig().Get() }, func() {
			ui.Text("••••••").Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
				Label(fmt.Sprintf(T("环境变量值 %d（已隐藏）"), i+1))
		}, func() {
			envCellField(&v.Value, fmt.Sprintf(T("环境变量值 %d"), i+1), 0, t)
		})
		ui.Row().Style(s.Width(64), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep v.Secret in a *ui.Signal and pass it
			checkboxField(&v.Secret, "").Label(fmt.Sprintf(T("环境变量敏感 %d"), i+1))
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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
			// TODO(mygo 1.0): this handler changes *delAt, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			del.OnClick(func() {
				*delAt = i
				a.envTouch()
			})
		})
	})
}

// envCellField is one text cell of a variable row: the box shows only on the
// row's hover, and the input's own border takes over on focus.
// envCellField is one cell of the variable table. It is drawn as a field at
// rest, not only while the row is hovered: a table of borderless inputs reads
// as plain text, and nothing then says the values can be edited.
func envCellField(value *string, label string, w float32, t *ui.Theme) {
	// TODO(mygo 1.0): .Background(t.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	in := singleLineInput(value).
		Style(s.Background(t.Background), s.BorderWidth(1.5), s.BorderColor(t.Border)).Label(label)
	if w > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		in.Style(s.Width(w))
	} else {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		in.Style(s.Grow(1)).Style(s.MinWidth(0))
	}
}

// envRowAction is a row's icon button. It keeps its room and its place in the
// assistive tree while hidden, and takes no press until the pointer is on the
// row, so the row itself stays one target.
func envRowAction(icon *ui.SVG, label string, hovered bool, rotate float32) ui.Element {
	// Both are set every frame: an element keeps the opacity it was given, so
	// clearing it only while hidden would leave it invisible once the pointer
	// arrived.
	opacity := float32(0)
	if hovered {
		opacity = 1
	}
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center), s.Opacity(opacity)).IgnoreInput(!hovered)
	b.Children(func() {
		c2 := s.Palette.TextMuted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			c2 = s.Palette.Text
		}
		ic := ui.Icon(icon).Style(s.FontSize(11), s.TextColor(c2))
		if rotate != 0 {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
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

// envGlobals is the read-only mirror as one line: the design gives it a rule
// above and a small refresh button, not a block of its own.
func (a *app) envGlobals(col *collection) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(9, 0, 0, 0), s.BorderColor(s.Palette.
			Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Text(T("全局变量")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.NoShrink(true))
			ui.Textf(T("共 %d 条；优先级低于环境与请求变量，界面不会编辑值，只可删除。"), len(col.Globals)).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Button(T("刷新")).Label(T("刷新全局变量")).Style(s.Height(24)).OnClick(func() {
				if err := a.reloadGlobals(col); err != nil {
					a.setStatus(T("刷新全局变量失败：")+err.Error(), true)
				} else {
					a.setStatus(fmt.Sprintf(T("已刷新全局变量，共 %d 条"), len(col.Globals)), false)
				}
			})
		})
		if len(col.Globals) == 0 {
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, g := range col.Globals {
			i, g := i, g
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Height(26)).Children(func() {
				ui.Text(g.Name).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if g.UID != "" {
					ui.Text(T("可同步删除")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
				del := ui.ButtonBase().Label(Tf("删除全局变量 %s", g.Name)).Style(s.Width(22), s.Height(22), s.Padding(2), s.Radius(5), s.NoShrink(true))
				del.Children(func() {
					ce := s.Palette.TextMuted
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if false {
						ce = s.Palette.Danger
					}
					ui.Icon(envIconTrash).Style(s.FontSize(12), s.TextColor(ce))
				})
				del.OnClick(func() {
					if err := a.deleteGlobalVariableForSync(col, i); err != nil {
						a.setStatus(T("删除全局变量失败：")+err.Error(), true)
					} else {
						a.setStatus(Tf("已删除全局变量 %s", g.Name), false)
					}
				})
			})
		}
	})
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
