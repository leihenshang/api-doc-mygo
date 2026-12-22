package app

import (
	"strings"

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
func appModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	ui.Modal(c, open, func() {
		col := ui.Column(c).Gap(10)
		if h > 0 {
			col = col.MaxHeight(h * 0.88)
		} else {
			col = col.MaxHeightPercent(88)
		}
		col.Children(body)
	}).Width(appDialogWide)
}

// appModalAt is the shared dialog shell: a 48 DIP title bar with the close
// cross, then the body padded 16/18. Width still comes from the content, in
// three steps (see the constants above).
//
// appModalAtClose is the same shell when closing has to undo state (find resets
// the response section, confirm drops the pending action): the cross closes the
// dialog and then calls onClosed, so the two exits cannot drift apart.
func appModalAt(c *ui.Context, open *bool, width float32, title string, body func()) {
	appModalAtClose(c, open, width, title, nil, body)
}

func appModalAtClose(c *ui.Context, open *bool, width float32, title string, onClosed func(), body func()) {
	_, h := c.Size()
	ui.Modal(c, open, func() {
		t := c.Theme()
		col := ui.Column(c).Gap(0)
		if h > 0 {
			col = col.MaxHeight(h * 0.88)
		} else {
			col = col.MaxHeightPercent(88)
		}
		col.Children(func() {
			// Title bar: full bleed, hairline under it, one exit on the right.
			ui.Row(c).Height(appDialogTitleHeight).Padding(0, appDialogBodyPadH).
				Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, title).FontSize(15).Bold().SingleLine().Grow(1)
				if dialogCloseButton(c, T("关闭对话框")) {
					*open = false
					if onClosed != nil {
						onClosed()
					}
				}
			})
			// Body: one column, padded, fields full width inside it.
			ui.Column(c).Gap(10).
				Padding(appDialogBodyPadV, appDialogBodyPadH).Children(body)
		})
	}).Width(width).Padding(0).Gap(0)
}

func (a *app) dialogs(c *ui.Context) {
	a.envDialog(c)
	a.docGenDialog(c)
	a.mockPanel(c)
	a.mockCollectionDialog(c)
	a.syncPanel(c)
	a.historyDialog(c)
	a.trashDialog(c)
	a.historyDiffDialog(c)
	a.cookieDialog(c)
	a.transferDialog(c)
	a.runnerDialog(c)
	a.saveAsDialog(c)
	a.responseExampleDialog(c)
	a.newDocDialog(c)
	a.newFolderDialog(c)
	a.renameDialog(c)
	a.paletteDialog(c)
	a.settingsDialog(c)
	a.mcpPanel(c)
	a.placeholderDialog(c)
	a.syncDialog(c)
	a.shareDialog(c)
	a.codeDialog(c)
	a.curlImportDialog(c)
	a.bulkEditDialog(c)
	a.aboutDialog(c)
	a.shortcutsDialog(c)
	a.folderDeleteDialog(c)
	// Confirm last: it is opened from inside another dialog (sync settings,
	// cookie jar, trash...) and overlays paint in build order, so drawing it
	// before its parent would bury it behind the parent's panel.
	a.confirmDialog(c)
}

// newFolderDialog creates a folder (and its folder.yml) from the tree menus.
func (a *app) newFolderDialog(c *ui.Context) {
	title := T("新建分组")
	if a.newFolderParent != "" {
		title = T("新建子分组：") + a.newFolderParent
	}
	appModalAt(c, &a.newFolderOpen, appDialogNarrow, title, func() {
		t := c.Theme()
		ui.Text(c, T("会创建目录并写入 folder.yml（info.name / type / seq）。")).FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.newFolderName).Placeholder(T("分组名")).FillWidth().AutoFocus().Label(T("分组名"))
		if in.Submitted() {
			a.newFolderAt(a.newFolderParent)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("取消"), T("取消新建分组")).Clicked() {
				a.newFolderOpen = false
			}
			if controlPrimaryButton(c, T("创建"), T("确认新建分组")).Clicked() {
				a.newFolderAt(a.newFolderParent)
			}
		})
	})
}

// renameDialog renames the request or document picked from a tree row menu.
func (a *app) renameDialog(c *ui.Context) {
	title := T("重命名请求")
	if a.renameKind == "doc" {
		title = T("重命名文档")
	}
	appModalAt(c, &a.renameOpen, appDialogNarrow, title, func() {
		t := c.Theme()
		ui.Text(c, T("名称会同时改动文件名与内容里的 name。")).FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.renameName).Placeholder(T("新名称")).FillWidth().AutoFocus().Label(T("新名称"))
		if in.Submitted() {
			a.applyRename()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("取消"), T("取消重命名")).Clicked() {
				a.renameOpen = false
			}
			if controlPrimaryButton(c, T("重命名"), T("确认重命名")).Clicked() {
				a.applyRename()
			}
		})
	})
}

// confirmDialog is the delete confirmation shared by requests and documents.
func (a *app) confirmDialog(c *ui.Context) {
	appModalAtClose(c, &a.confirmOpen, appDialogNarrow, a.confirmTitle, func() {
		a.confirmRun, a.confirmOK = nil, ""
	}, func() {
		t := c.Theme()
		ui.Text(c, a.confirmText).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			action := a.confirmOK
			if action == "" {
				action = T("删除")
			}
			if controlButton(c, T("取消"), T("取消")+action).Clicked() {
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
			}
			if controlPrimaryButton(c, action, T("确认")+action).Clicked() {
				run := a.confirmRun
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
				if run != nil {
					run()
				}
			}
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

func (a *app) placeholderDialog(c *ui.Context) {
	appModalAt(c, &a.placeholderOpen, appDialogNarrow, a.placeholderTitle, func() {
		t := c.Theme()
		ui.Text(c, a.placeholderBody).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlPrimaryButton(c, T("知道了"), T("关闭占位面板")).Clicked() {
				a.placeholderOpen = false
			}
		})
	})
}
