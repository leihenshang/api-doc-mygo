package app

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) trashDialog() {
	if !a.trashOpen {
		return
	}
	appModalAt(&a.trashOpen, appDialogWide, T("回收站"), func() {
		col := a.currentCollection()
		// Same as the sync panel: the empty state used to return before the
		// footer, so there was nothing to click to close it.
		closeRow := func(clearable bool, entries []string) {
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				controlButton(T("清空回收站"), T("清空回收站")).OnClick(func() {
					if clearable {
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
				})
				// TODO(mygo 1.0): this handler changes a.trashOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("关闭"), T("关闭回收站")).OnClick(func() {
					a.trashOpen = false
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if col == nil || col.Dir == "" {
			ui.Text(T("内置示例集合没有回收站。")).Style(s.TextColor(s.Palette.TextMuted))
			closeRow(false, nil)
			return
		}
		entries := trashEntries(col)
		ui.Textf(T("%s · %d 个条目；恢复会回到原相对路径。"), col.Name, len(entries)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.ScrollView().Style(s.MinHeight(180), s.MaxHeight(360)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(entries) == 0 {
				ui.Text(T("回收站为空。")).Style(s.TextColor(s.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, rel := range entries {
				rel := rel
				origin := trashOrigin(col, rel)
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(3, 0, 3, 0)).Children(func() {
					ui.Text(filepath.Base(rel)).Style(s.Grow(1), s.FontSize(11), s.SingleLine(true)).Tooltip(rel)
					ui.Text(origin).Style(s.Width(260), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(origin)
					controlButton(T("恢复"), T("恢复 ")+origin).OnClick(func() {
						if err := restoreTrashEntry(col, rel); err != nil {
							a.setStatus(err.Error(), true)
						} else {
							a.reloadCollection(col)
							a.setStatus(T("已恢复 ")+origin, false)
						}
					})
					// TODO(mygo 1.0): this handler changes a.confirmTitle, a.confirmText, a.confirmOK, a.confirmRun, a.confirmOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					controlButton(T("彻底删除"), T("彻底删除 ")+origin).OnClick(func() {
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
					})
				})
			}
		})
		closeRow(len(entries) > 0, entries)
	})
}
