package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

func (a *app) trashDialog(c *ui.Context) {
	if !a.trashOpen {
		return
	}
	appModalAt(c, &a.trashOpen, appDialogWide, T("回收站"), func() {
		t := c.Theme()
		col := a.currentCollection()
		// Same as the sync panel: the empty state used to return before the
		// footer, so there was nothing to click to close it.
		closeRow := func(clearable bool, entries []string) {
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if clearable && controlButton(c, T("清空回收站"), T("清空回收站")).Clicked() {
					a.confirmTitle = T("清空回收站")
					a.confirmText = fmt.Sprintf(T("将彻底删除 %d 个回收站条目，无法恢复。"), len(entries))
					a.confirmOK = T("清空")
					a.confirmRun = func() {
						if err := emptyTrash(col); err != nil {
							a.setStatus(err.Error(), true)
						} else {
							a.setStatus(T("已清空回收站"), false)
						}
					}
					a.confirmOpen = true
				}
				if controlButton(c, T("关闭"), T("关闭回收站")).Clicked() {
					a.trashOpen = false
				}
			})
		}
		if col == nil || col.Dir == "" {
			ui.Text(c, T("内置示例集合没有回收站。")).TextColor(t.TextMuted)
			closeRow(false, nil)
			return
		}
		entries := trashEntries(col)
		ui.Textf(c, T("%s · %d 个条目；恢复会回到原相对路径。"), col.Name, len(entries)).FontSize(11).TextColor(t.TextMuted)
		ui.Scroll(c).MinHeight(180).MaxHeight(360).Children(func() {
			if len(entries) == 0 {
				ui.Text(c, T("回收站为空。")).TextColor(t.TextMuted)
			}
			for _, rel := range entries {
				rel := rel
				origin := trashOrigin(col, rel)
				ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(3).Children(func() {
					ui.Text(c, filepath.Base(rel)).Grow(1).FontSize(11).SingleLine().Tooltip(rel)
					ui.Text(c, origin).Width(260).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(origin)
					if controlButton(c, T("恢复"), T("恢复 ")+origin).Clicked() {
						if err := restoreTrashEntry(col, rel); err != nil {
							a.setStatus(err.Error(), true)
						} else {
							a.reloadCollection(col)
							a.setStatus(T("已恢复 ")+origin, false)
						}
					}
					if controlButton(c, T("彻底删除"), T("彻底删除 ")+origin).Clicked() {
						// Same confirmation as 清空回收站: both are irreversible,
						// and a single row was the easier one to click by
						// accident.
						a.confirmTitle = T("彻底删除")
						a.confirmText = fmt.Sprintf(T("将彻底删除「%s」，无法恢复。"), origin)
						a.confirmOK = T("彻底删除")
						a.confirmRun = func() {
							if err := deleteTrashEntry(col, rel); err != nil {
								a.setStatus(err.Error(), true)
							} else {
								a.setStatus(T("已彻底删除回收站条目"), false)
							}
						}
						a.confirmOpen = true
					}
				})
			}
		})
		closeRow(len(entries) > 0, entries)
	})
}
