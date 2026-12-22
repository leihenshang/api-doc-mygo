package app

// 删除分组的选择框：绑定了同步的集合里，非空分组删除时问一句——只在本机删
// 除（默认、安全），还是连服务器上的子树一起删。空分组不走这里，它的删除本来
// 就随同步传播。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// folderDeleteChoice is the pending question behind the dialog. It holds the
// collection pointer because the dialog can be answered after the tree was
// reloaded.
type folderDeleteChoice struct {
	Open   bool
	Path   string
	Name   string
	Remote int
	Col    *collection
}

// folderDeleteDialog asks how far a non-empty folder deletion should reach.
func (a *app) folderDeleteDialog() {
	choice := &a.folderDel
	if !choice.Open {
		return
	}
	appModalAtClose(&choice.Open, appDialogNarrow, T("删除分组"), func() {
		choice.Col = nil
	}, func() {
		col, path := choice.Col, choice.Path
		ui.Text(Tf("「%s」下有 %d 个已同步的条目。", choice.Name, choice.Remote)).
			Style(s.FontSize(12), s.TextColor(s.Palette.Text))
		ui.Text(T("仅本地删除：文件移入回收站，服务器保持不变（默认，可恢复）。")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(Tf("同时删除服务器上的条目：%d 个接口/文档/子分组会从服务器删除，其他设备同步后也会消失。", choice.Remote)).
			Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes choice.Open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("取消删除分组")).OnClick(func() {
				choice.Open = false
			})
			controlButton(T("仅本地删除"), T("仅本地删除分组")).OnClick(func() {
				choice.Open = false
				a.deleteFolderAt(col, path, false)
			})
			controlPrimaryButton(Tf("同时删除服务器上条目（%d 项）", choice.Remote), T("同时删除服务器上的条目")).
				OnClick(func() {
					choice.Open = false
					a.deleteFolderAt(col, path, true)
				})
		})
	})
}
