package app

// 环境管理弹窗：列表、变量表、全局变量与增删改。

import (
	"fmt"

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
func envModal(c *ui.Context, open *bool, body func()) {
	w, h := c.Size()
	// The design fixes 900, but the smallest supported window is 800: drawing at
	// the design width there pushed the value column and the footer's 保存 past
	// the right edge. Clamp to the window and let the value column absorb it.
	width := envDesignWidth
	if w > 0 && width > w-32 {
		width = w - 32
	}
	m := ui.Modal(c, open, func() {
		ui.Column(c).Gap(0).Children(body)
	}).Width(width)
	if h > 0 {
		m = m.MaxHeight(min(h*0.88, envDesignMaxHeight))
	}
	// The bands run edge to edge, as the design draws them: the list starts at
	// the dialog's side, and the title bar's rule and the footer's meet it. Each
	// band brings its own 18 DIP inset, as the design's rows do.
	m.Padding(0, 0).Gap(0)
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

func (a *app) envDialog(c *ui.Context) {
	envModal(c, &a.envOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, T("请先打开集合。")).TextColor(t.TextMuted)
			return
		}
		if a.envNames[envKey(col)] == "" && len(col.EnvOrder) > 0 {
			a.envNames[envKey(col)] = col.EnvOrder[0]
		}
		// A definite body height: the title bar and the footer keep their
		// places, and a long list or a long table scrolls inside rather than
		// pushing the footer past the window.
		panelH := envDesignHeight
		if _, winH := c.Size(); winH > 0 {
			panelH = min(panelH, winH*0.88)
		}
		bodyH := max(panelH-envTitleHeight-envFooterHeight, 180)
		a.envHeader(c)
		ui.Row(c).Height(bodyH).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.envList(c, col)
			a.envPane(c, col)
		})
		a.envFooter(c, col)
	})
}

// envHeader is the 48 DIP title bar: the title alone and the close cross. The
// title grows: its width is the content width, which is how the geometry check
// measures that the dialog is wide enough for two columns.
func (a *app) envHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(envTitleHeight).Padding(0, 18).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, T("环境变量")).FontSize(14.5).Bold().Grow(1)
		// Flat, as the design draws it: a cross in the corner, not a second
		// button competing with the footer.
		if dialogCloseButton(c, T("关闭环境变量")) {
			a.envOpen = false
		}
	})
}

// envList is the 196 DIP column of environments. The chosen one is the only
// tinted row: the accent at 12% says where the table on the right reads from.
func (a *app) envList(c *ui.Context, col *collection) {
	t := c.Theme()
	cur := a.envNames[envKey(col)]
	ui.Column(c).Width(envListWidth).Padding(10, 8).Gap(2).MinHeight(0).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			for _, name := range col.EnvOrder {
				name := name
				sel := name == cur
				// Stretch, not Center: the button inside is as tall as the row, so
				// the whole row is one target, not a band of text with gaps above
				// and below it.
				row := ui.Row(c).Height(envRowHeight).Padding(0, 8).Gap(6).Radius(6).
					AlignItems(ui.Stretch)
				switch {
				case sel:
					row.Background(t.Accent.Alpha(0.12))
				case row.Hovered():
					row.Background(t.Surface)
				}
				row.Children(func() {
					// The row's name is the button's label, not its child text:
					// MyGo folds a button's texts into its name, and assistive
					// technology is told "环境：dev", which is how the list is
					// found.
					b := ui.ButtonBase(c).Label(T("环境：") + name).Grow(1).Justify(ui.Start).Gap(6)
					b.Children(func() {
						c2 := t.Text
						if sel {
							c2 = t.Accent
						}
						txt := ui.Text(c, name).FontSize(12.5).SingleLine().Grow(1).TextColor(c2).Tooltip(name)
						if sel {
							txt.Bold()
						}
					})
					if b.Clicked() {
						a.envNames[envKey(col)] = name
						a.remember()
					}
					del := ui.ButtonBase(c).Label(T("删除环境 ") + name).Width(20).Height(20).Radius(5).
						Justify(ui.Center).AlignItems(ui.Center)
					del.Children(func() {
						c2 := t.TextMuted
						if del.Hovered() {
							c2 = t.Danger
						}
						ui.Icon(c, envIconTrash).FontSize(12).TextColor(c2)
					})
					if del.Clicked() {
						a.envDelete(col, name)
					}
				})
			}
			ui.Spacer(c).Height(6)
			if a.envNewOpen {
				in := singleLineInput(c, &a.envNewName).
					Placeholder(T("环境名，回车创建")).Label(T("新建环境"))
				in.Grow(1)
				if in.Submitted() {
					a.envCreate(col)
				}
			} else {
				b := ui.ButtonBase(c).Label(T("新建环境")).Height(32).Radius(6).Gap(5).
					Justify(ui.Center).BorderWidth(1).BorderColor(t.Border)
				b.Children(func() {
					ui.Text(c, T("+ 新建环境")).FontSize(12).TextColor(t.TextMuted)
				})
				if b.Clicked() {
					a.envNewOpen = true
					a.envNewName = ""
				}
			}
		})
	})
}

// envPane is the editing side: the name, where the secrets go, the table of
// variables and the read-only mirror of the collection's globals.
func (a *app) envPane(c *ui.Context, col *collection) {
	t := c.Theme()
	env := col.Envs[a.envNames[envKey(col)]]
	// One scroll for the pane, not one for the table: the design stacks the name,
	// the hint, the table, the add link and the globals from the top, and the
	// pane scrolls as a whole when a table grows past it. A scrolling table with
	// the link below it left the link floating at the bottom of the empty space.
	ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).Padding(14, 18).Gap(10).Children(func() {
			if env == nil {
				ui.Text(c, T("这个集合还没有环境；可在左侧新建。")).
					FontSize(12).TextColor(t.TextMuted)
				a.envGlobals(c, col)
				return
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("环境名")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
				singleLineInput(c, &env.Name).Width(280).
					Label(T("环境名"))
				ui.Spacer(c).Grow(1)
				ui.Checkbox(c, &a.envShowSecret, T("显示敏感值")).Label(T("显示敏感值"))
			})
			if env.SecretsErr != "" {
				ui.Text(c, T("敏感值解密失败：")+env.SecretsErr).FontSize(11).TextColor(t.Danger)
			}
			a.envVarTable(c, env)
			ui.Row(c).Children(func() {
				add := ui.ButtonBase(c).Label(T("添加变量")).Height(22).Padding(0, 4).Radius(5)
				add.Children(func() {
					ui.Text(c, T("添加变量")).FontSize(12).TextColor(t.Accent)
				})
				if add.Hovered() {
					add.Background(t.Accent.Alpha(0.12))
				}
				if add.Clicked() {
					env.Vars = append(env.Vars, KV{Enabled: true})
				}
			})
			a.envGlobals(c, col)
		})
	})
}

// envVarTable is the variable table: a header band and one row per variable,
// framed as one box. The inputs inside carry no border until the pointer is on
// their row, which is what makes it read as a table rather than as a column of
// fields.
func (a *app) envVarTable(c *ui.Context, env *environment) {
	t := c.Theme()
	ui.Column(c).Border(1, t.Border).Radius(10).Clip().Children(func() {
		ui.Row(c).Height(envHeadHeight).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			envHeadCell(c, T("启用"), 46, false, ui.Center)
			envHeadCell(c, T("变量名"), 180, false, ui.Start)
			envHeadCell(c, T("值"), 0, true, ui.Start)
			envHeadCell(c, T("敏感值"), 64, false, ui.Center)
			ui.Row(c).Width(envTailWidth)
		})
		if len(env.Vars) == 0 {
			ui.Text(c, T("这个环境还没有变量")).FontSize(11).TextColor(t.TextMuted).Padding(14, 10)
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
			a.envVarRow(c, env, i, &delAt)
		}
		if delAt >= 0 {
			envDeleteVar(env, delAt)
		}
	})
}

// envHeadCell is one column title of the table.
func envHeadCell(c *ui.Context, label string, w float32, grow bool, align ui.Align) {
	t := c.Theme()
	cell := ui.Row(c).Justify(align).AlignItems(ui.Center)
	if grow {
		cell = cell.Grow(1).MinWidth(0)
	} else {
		cell = cell.Width(w)
	}
	cell.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// envVarRow is one variable. Its fields look like cells while the pointer is
// elsewhere, and the row's own controls (order, delete) show on hover only.
func (a *app) envVarRow(c *ui.Context, env *environment, i int, delAt *int) {
	t := c.Theme()
	v := &env.Vars[i]
	row := ui.Row(c).Height(envRowHeight).Padding(0, 10).Gap(8).AlignItems(ui.Center)
	if i < len(env.Vars)-1 {
		row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	}
	hovered := row.Hovered()
	if hovered {
		row.Background(t.Surface)
	}
	row.Children(func() {
		ui.Row(c).Width(46).Justify(ui.Center).Children(func() {
			ui.Checkbox(c, &v.Enabled, "").Label(fmt.Sprintf(T("环境变量启用 %d"), i+1))
		})
		envCellField(c, &v.Name, fmt.Sprintf(T("环境变量名 %d"), i+1), 180, t)
		if v.Secret && !a.envShowSecret {
			ui.Text(c, "••••••").Grow(1).FontSize(12).TextColor(t.TextMuted).
				Label(fmt.Sprintf(T("环境变量值 %d（已隐藏）"), i+1))
		} else {
			envCellField(c, &v.Value, fmt.Sprintf(T("环境变量值 %d"), i+1), 0, t)
		}
		ui.Row(c).Width(64).Justify(ui.Center).Children(func() {
			ui.Checkbox(c, &v.Secret, "").Label(fmt.Sprintf(T("环境变量敏感 %d"), i+1))
		})
		ui.Row(c).Width(envTailWidth).Gap(4).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			// Ordering is not in the design, but it must not be lost: it shows
			// with the pointer on the row, beside the delete cross.
			if i > 0 {
				up := envRowAction(c, iconChevron, fmt.Sprintf(T("上移环境变量 %d"), i+1), hovered, -90)
				if up.Clicked() {
					rowMoveUp(env.Vars, i)
				}
			} else {
				ui.Box(c).Width(20)
			}
			if i < len(env.Vars)-1 {
				down := envRowAction(c, iconChevron, fmt.Sprintf(T("下移环境变量 %d"), i+1), hovered, 90)
				if down.Clicked() {
					rowMoveDown(env.Vars, i)
				}
			} else {
				ui.Box(c).Width(20)
			}
			del := envRowAction(c, iconTrash, fmt.Sprintf(T("删除环境变量 %d"), i+1), hovered, 0)
			if del.Clicked() {
				*delAt = i
			}
		})
	})
}

// envCellField is one text cell of a variable row: the box shows only on the
// row's hover, and the input's own border takes over on focus.
// envCellField is one cell of the variable table. It is drawn as a field at
// rest, not only while the row is hovered: a table of borderless inputs reads
// as plain text, and nothing then says the values can be edited.
func envCellField(c *ui.Context, value *string, label string, w float32, t *ui.Theme) {
	in := singleLineInput(c, value).
		Background(t.Background).Border(1.5, t.Border).Label(label)
	if w > 0 {
		in.Width(w)
	} else {
		in.Grow(1).MinWidth(0)
	}
}

// envRowAction is a row's icon button. It keeps its room and its place in the
// assistive tree while hidden, and takes no press until the pointer is on the
// row, so the row itself stays one target.
func envRowAction(c *ui.Context, icon *ui.SVG, label string, hovered bool, rotate float32) ui.Element {
	t := c.Theme()
	// Both are set every frame: an element keeps the opacity it was given, so
	// clearing it only while hidden would leave it invisible once the pointer
	// arrived.
	opacity := float32(0)
	if hovered {
		opacity = 1
	}
	b := ui.ButtonBase(c).Label(label).Width(20).Height(20).Radius(5).
		Justify(ui.Center).AlignItems(ui.Center).Opacity(opacity).IgnoreInput(!hovered)
	b.Children(func() {
		c2 := t.TextMuted
		if b.Hovered() {
			c2 = t.Text
		}
		ic := ui.Icon(c, icon).FontSize(11).TextColor(c2)
		if rotate != 0 {
			ic.Rotate(rotate)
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
func (a *app) envGlobals(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(9, 0, 0, 0).
			BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("全局变量")).FontSize(11).Bold().Shrink(0)
			ui.Textf(c, T("共 %d 条；优先级低于环境与请求变量，界面不会编辑值，只可删除。"), len(col.Globals)).
				FontSize(11).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, T("刷新")).Label(T("刷新全局变量")).Height(24).Clicked() {
				if err := a.reloadGlobals(col); err != nil {
					a.setStatus(T("刷新全局变量失败：")+err.Error(), true)
				} else {
					a.setStatus(fmt.Sprintf(T("已刷新全局变量，共 %d 条"), len(col.Globals)), false)
				}
			}
		})
		if len(col.Globals) == 0 {
			return
		}
		for i, g := range col.Globals {
			i, g := i, g
			ui.Row(c).Gap(6).AlignItems(ui.Center).Height(26).Children(func() {
				ui.Text(c, g.Name).FontSize(11.5).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine()
				if g.UID != "" {
					ui.Text(c, T("可同步删除")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
				}
				del := ui.ButtonBase(c).Label(Tf("删除全局变量 %s", g.Name)).Width(22).Height(22).Padding(2).Radius(5).Shrink(0)
				del.Children(func() {
					ce := t.TextMuted
					if del.Hovered() {
						ce = t.Danger
					}
					ui.Icon(c, envIconTrash).FontSize(12).TextColor(ce)
				})
				if del.Clicked() {
					if err := a.deleteGlobalVariableForSync(col, i); err != nil {
						a.setStatus(T("删除全局变量失败：")+err.Error(), true)
					} else {
						a.setStatus(Tf("已删除全局变量 %s", g.Name), false)
					}
				}
			})
		}
	})
}

func (a *app) envFooter(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Row(c).Height(envFooterHeight).Padding(0, 18).Gap(8).AlignItems(ui.Center).Justify(ui.End).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		if controlButton(c, T("取消"), T("取消")).Clicked() {
			a.envNewOpen = false
			a.envOpen = false
		}
		// The label is "保存", not "保存环境变量": the dialog saves the one
		// environment it shows, and the shorter word is what the design puts
		// there.
		if controlPrimaryButton(c, T("保存"), T("保存")).Clicked() {
			a.envSave(col)
		}
	})
}

// envSave writes the environment being edited. A name typed into the name field
// renames the files first, so the variables land in the renamed environment
// rather than beside it.
func (a *app) envSave(col *collection) {
	key := a.envNames[envKey(col)]
	env := col.Envs[key]
	if env == nil {
		a.envOpen = false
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
		a.envNames[envKey(col)] = env.Name
		// Renaming already moved the files and the map key. If the save that
		// follows fails, put the rename back: leaving it done means the dialog
		// shows the new name while the variables were never written to it, and
		// the next open reads an environment that is only half saved.
		if err := saveEnvironment(col, env); err != nil {
			if undoErr := renameEnvironment(col, env.Name, key); undoErr == nil {
				a.envNames[envKey(col)] = key
			}
			fail(err)
			return
		}
	} else if err := saveEnvironment(col, env); err != nil {
		fail(err)
		return
	}
	a.envNewOpen = false
	a.envOpen = false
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
	a.envNames[envKey(col)] = env.Name
	a.envNewName = ""
	a.envNewOpen = false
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
		a.envNames[envKey(col)] = ""
		if len(col.EnvOrder) > 0 {
			a.envNames[envKey(col)] = col.EnvOrder[0]
		}
	}
	a.envNewOpen = false
	a.remember()
	a.setStatus(T("已删除环境 ")+name, false)
}
