package main

import (
	"strings"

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
// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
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
	}).Width(720)
}

func (a *app) dialogs(c *ui.Context) {
	a.envDialog(c)
	a.fieldMapDialog(c)
	a.docGenDialog(c)
	a.mockPanel(c)
	a.historyDialog(c)
	a.trashDialog(c)
	a.cookieDialog(c)
	a.transferDialog(c)
	a.runnerDialog(c)
	a.openCollectionDialog(c)
	a.saveAsDialog(c)
	a.newDocDialog(c)
	a.newFolderDialog(c)
	a.renameDialog(c)
	a.confirmDialog(c)
	a.paletteDialog(c)
	a.settingsDialog(c)
	a.mcpPanel(c)
	a.placeholderDialog(c)
	a.syncDialog(c)
	a.shareDialog(c)
	a.codeDialog(c)
	a.curlImportDialog(c)
	a.bulkEditDialog(c)
	a.findDialog(c)
	a.aboutDialog(c)
	a.shortcutsDialog(c)
}

// newFolderDialog creates a folder (and its folder.yml) from the tree menus.
func (a *app) newFolderDialog(c *ui.Context) {
	appModal(c, &a.newFolderOpen, func() {
		t := c.Theme()
		title := T("新建分组")
		if a.newFolderParent != "" {
			title = T("新建子分组：") + a.newFolderParent
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, T("会创建目录并写入 folder.yml（info.name / type / seq）。")).FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.newFolderName).Placeholder(T("分组名")).Width(360).AutoFocus().Label(T("分组名"))
		if in.Submitted() {
			a.newFolderAt(a.newFolderParent)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消新建分组")).Clicked() {
				a.newFolderOpen = false
			}
			if ui.PrimaryButton(c, T("创建")).Label(T("确认新建分组")).Clicked() {
				a.newFolderAt(a.newFolderParent)
			}
		})
	})
}

// renameDialog renames the request or document picked from a tree row menu.
func (a *app) renameDialog(c *ui.Context) {
	appModal(c, &a.renameOpen, func() {
		t := c.Theme()
		title := T("重命名请求")
		if a.renameKind == "doc" {
			title = T("重命名文档")
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, T("名称会同时改动文件名与内容里的 name。")).FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.renameName).Placeholder(T("新名称")).Width(360).AutoFocus().Label(T("新名称"))
		if in.Submitted() {
			a.applyRename()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消重命名")).Clicked() {
				a.renameOpen = false
			}
			if ui.PrimaryButton(c, T("重命名")).Label(T("确认重命名")).Clicked() {
				a.applyRename()
			}
		})
	})
}

// confirmDialog is the delete confirmation shared by requests and documents.
func (a *app) confirmDialog(c *ui.Context) {
	appModal(c, &a.confirmOpen, func() {
		t := c.Theme()
		ui.Text(c, a.confirmTitle).Bold().FontSize(16)
		ui.Text(c, a.confirmText).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			action := a.confirmOK
			if action == "" {
				action = T("删除")
			}
			if ui.Button(c, T("取消")).Label(T("取消") + action).Clicked() {
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
			}
			if ui.PrimaryButton(c, action).Label(T("确认") + action).Clicked() {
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
	appModal(c, &a.placeholderOpen, func() {
		t := c.Theme()
		ui.Text(c, a.placeholderTitle).Bold().FontSize(16)
		ui.Text(c, a.placeholderBody).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, T("知道了")).Label(T("关闭占位面板")).Clicked() {
				a.placeholderOpen = false
			}
		})
	})
}
