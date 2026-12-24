package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Dialog widths, in three steps. Every dialog used to be 720, which left the
// one-field ones (rename, save-as) with half the card empty and made the small
// ones read as unfinished. Content decides: a single field or a question is
// narrow, a form with two columns is medium, a list or a table is wide.
const (
	appDialogNarrow float32 = 440 // one field, one question
	appDialogMedium float32 = 600 // a form row or a short list
	appDialogWide   float32 = 720 // tables, multi-column lists
)

// dialogPanelWidth keeps a dialog at its design width while the window holds
// it, with 32 DIP of margin. mygo's ui.Dialog caps its panel at MaxWidth(560)
// unless the shell says otherwise, so every shell has to set both Width and
// MaxWidth to this number: setting Width alone clamps wide dialogs to 560 and
// squeezes their tables.
func dialogPanelWidth(design, winW float32) float32 {
	if winW > 0 && design > winW-32 {
		w := winW - 32
		if w < 0 {
			w = 0
		}
		return w
	}
	return design
}

// dialogMaxHeight bounds a dialog's body to 88% of the window so its footer
// stays reachable in an 800x520 window. Applied as a binding on the window's
// height signal, so a dialog left open while the window shrinks follows it.
func dialogMaxHeight(winH float32) float32 {
	if winH <= 0 {
		return 800
	}
	return winH * 0.88
}

// appModal is the inset shell for panels that draw their own header inside the
// body (runner, trash, palette and friends). It bounds height so a footer stays
// reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
//
// New dialogs use appModalAt, which draws the shared title bar and close cross
// (doc/api-doc-mygo设计文档/ui设计/01).
func appModal(open *ui.Signal[bool], body func()) {
	c := ui.Current()
	size := c.Size()
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(func() float32 { return dialogPanelWidth(appDialogWide, size.Get().Width) }),
			style.MaxWidth(func() float32 { return dialogPanelWidth(appDialogWide, size.Get().Width) }))
		col := ui.Column().Style(style.Gap(10),
			style.MaxHeight(func() float32 { return dialogMaxHeight(size.Get().Height) }))
		col.Children(body)
	})
}

// appModalAt is the shared dialog shell: a 48 DIP title bar with the close
// cross, then the body padded 16/18. Width still comes from the content, in
// three steps (see the constants above).
//
// appModalAtClose is the same shell when closing has to undo state (find resets
// the response section, confirm drops the pending action): the cross closes the
// dialog and then calls onClosed, so the two exits cannot drift apart.
func appModalAt(open *ui.Signal[bool], width float32, title string, body func()) {
	appModalAtClose(open, width, title, nil, body)
}

func appModalAtClose(open *ui.Signal[bool], width float32, title string, onClosed func(), body func()) {
	appModalAtCloseT(open, width, title, onClosed, body)
}

// appModalAtCloseT is appModalAtClose with a title that follows the state: a
// title can be a string or a function of signals, as ui.Text takes either. A
// dialog whose title names the thing it edits (the collection a Mock dialog
// belongs to) needs the second form, since the view runs once, before the
// dialog was given its subject.
func appModalAtCloseT[V ui.StringValue](open *ui.Signal[bool], width float32, title V, onClosed func(), body func()) {
	c := ui.Current()
	size := c.Size()
	ui.Dialog(open, func(panel ui.Element) {
		panelWidth := func() float32 { return dialogPanelWidth(width, size.Get().Width) }
		panel.Style(style.Width(panelWidth), style.MaxWidth(panelWidth), style.Padding(0), style.Gap(0))
		col := ui.Column().Style(style.Gap(0),
			style.MaxHeight(func() float32 { return dialogMaxHeight(size.Get().Height) }))
		col.Children(func() {
			// Title bar: full bleed, hairline under it, one exit on the right.
			ui.Row().Style(style.Height(appDialogTitleHeight), style.Padding(0, appDialogBodyPadH), style.Gap(8), style.Align(style.Center), style.BorderColor(style.Palette.
				Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(title).Style(style.FontSize(15), style.FontWeight(style.Bold), style.SingleLine(true), style.Grow(1))
				dialogCloseButton(T("关闭对话框"), func() {
					open.Set(false)
					if onClosed != nil {
						onClosed()
					}
				})
			})
			// Body: one column, padded, fields full width inside it.
			ui.Column().Style(style.Gap(10), style.Padding(appDialogBodyPadV, appDialogBodyPadH)).Children(body)
		})
	})
}

func (a *app) dialogs() {
	a.envDialog()
	a.docGenDialog()
	a.mockPanel()
	a.mockCollectionDialog()
	a.syncPanel()
	a.historyDialog()
	a.editHistoryDialog()
	a.trashDialog()
	a.historyDiffDialog()
	a.cookieDialog()
	a.transferDialog()
	a.runnerDialog()
	a.saveAsDialog()
	a.responseExampleDialog()
	a.newDocDialog()
	a.newFolderDialog()
	a.renameDialog()
	a.paletteDialog()
	a.settingsDialog()
	a.mcpPanel()
	a.placeholderDialog()
	a.syncDialog()
	a.shareDialog()
	a.codeDialog()
	a.curlImportDialog()
	a.bulkEditDialog()
	a.aboutDialog()
	a.shortcutsDialog()
	a.folderDeleteDialog()
	// Confirm last: it is opened from inside another dialog (sync settings,
	// cookie jar, trash...) and overlays paint in build order, so drawing it
	// before its parent would bury it behind the parent's panel.
	a.confirmDialog()
}

// newFolderDialog creates a folder (and its folder.yml) from the tree menus.
func (a *app) newFolderDialog() {
	title := T("新建分组")
	if a.newFolderParent != "" {
		title = T("新建子分组：") + a.newFolderParent
	}
	appModalAt(a.newFolderOpen, appDialogNarrow, title, func() {
		ui.Text(T("会创建目录并写入 folder.yml（info.name / type / seq）。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		in := a.ensureForms().input("newfolder-name", a.newFolderName, func(v string) { a.newFolderName = v }).
			Placeholder(T("分组名")).Style(style.Width(style.Fill)).AutoFocus().Label(T("分组名"))
		in.OnSubmit(func() {
			a.newFolderAt(a.newFolderParent)
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("取消"), T("取消新建分组")).OnClick(func() {
				a.newFolderOpen.Set(false)
			})
			controlPrimaryButton(T("创建"), T("确认新建分组")).OnClick(func() {
				a.newFolderAt(a.newFolderParent)
			})
		})
	})
}

// renameDialog renames the request or document picked from a tree row menu.
func (a *app) renameDialog() {
	title := T("重命名请求")
	if a.renameKind == "doc" {
		title = T("重命名文档")
	}
	appModalAt(a.renameOpen, appDialogNarrow, title, func() {
		ui.Text(T("名称会同时改动文件名与内容里的 name。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		in := a.ensureForms().input("rename-name", a.renameName, func(v string) { a.renameName = v }).
			Placeholder(T("新名称")).Style(style.Width(style.Fill)).AutoFocus().Label(T("新名称"))
		in.OnSubmit(func() {
			a.applyRename()
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("取消"), T("取消重命名")).OnClick(func() {
				a.renameOpen.Set(false)
			})
			controlPrimaryButton(T("重命名"), T("确认重命名")).OnClick(func() {
				a.applyRename()
			})
		})
	})
}

// confirmDialog is the delete confirmation shared by requests and documents.
func (a *app) confirmDialog() {
	appModalAtClose(a.confirmOpen, appDialogNarrow, a.confirmTitle, func() {
		a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
	}, func() {
		ui.Text(a.confirmText).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			action := a.confirmOK
			if action == "" {
				action = T("删除")
			}
			runOK := func() {
				run := a.confirmRun
				a.confirmOpen.Set(false)
				a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
				if run != nil {
					run()
				}
			}
			controlButton(T("取消"), T("取消")+action).OnClick(func() {
				a.confirmOpen.Set(false)
				a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
			})
			// confirmSaveCloseRun 只在「关闭标签」确认里出现；action 判断兜底 Esc
			// 或点遮罩关闭后残留的回调，不让它串到别的确认弹窗。
			if saveClose := a.confirmSaveCloseRun; saveClose != nil && action == T("关闭标签") {
				controlButton(action, T("确认")+action).OnClick(runOK)
				controlPrimaryButton(T("保存并关闭"), T("保存并关闭")).OnClick(func() {
					a.confirmOpen.Set(false)
					a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
					saveClose()
				})
				return
			}
			controlPrimaryButton(action, T("确认")+action).OnClick(runOK)
		})
	})
}

func splitList(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) placeholderDialog() {
	appModalAt(a.placeholderOpen, appDialogNarrow, a.placeholderTitle, func() {
		ui.Text(a.placeholderBody).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlPrimaryButton(T("知道了"), T("关闭占位面板")).OnClick(func() {
				a.placeholderOpen.Set(false)
			})
		})
	})
}
