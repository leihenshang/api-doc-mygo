package app

// 编辑记录弹窗：文件列表、版本列表、详情与复制、恢复、自动与手动清理。

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// editHistoryIconButton 是请求与文档详情上的历史按钮：一个时钟图标，点击
// 打开该文件的编辑记录弹窗，可以看详情、复制、恢复与清理。
func editHistoryIconButton(label, tip string, run func()) ui.Element {
	b := ui.ButtonBase().Label(label).Tooltip(tip).
		Style(style.Width(appControlHeight), style.Height(appControlHeight),
			style.Padding(0), style.Radius(appControlRadius), style.Justify(style.Center),
			style.Align(style.Center), style.NoShrink(true),
			style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconClock).Style(style.FontSize(15), style.TextColor(style.Palette.TextMuted),
			style.Hover(style.TextColor(style.Palette.Text)))
	})
	b.OnClick(run)
	return b
}

func (a *app) editHistoryDialog() {
	c := ui.Current()
	appModalAt(a.editHistoryOpen, appDialogWide, T("编辑记录"), func() {
		t := ui.Untrack(c.Theme)
		ui.DynamicOn(a.editHistoryRevision().Get, func(int) {
			a.editHistoryBody(t)
		})
	})
}

func (a *app) editHistoryBody(t *ui.Theme) {
	col := a.currentCollection()
	if col == nil || col.Dir == "" {
		ui.Text(T("内置示例集合没有编辑记录。")).Style(style.TextColor(t.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("完成"), T("关闭编辑记录")).OnClick(func() { a.editHistoryOpen.Set(false) })
		})
		return
	}
	items := listEditHistory(col)
	s := loadEditHistorySettings(col)
	versions, total := 0, int64(0)
	for _, it := range items {
		versions += len(it.Versions)
		for _, v := range it.Versions {
			total += int64(v.Size)
		}
	}
	ui.Textf(T("%s · %d 个文件，%d 个版本，占用 %s"), col.Name, len(items), versions, editHistorySizeLabel(total)).
		Style(style.FontSize(11), style.TextColor(t.TextMuted))
	ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
		back := T("清理设置")
		if a.editHistoryView != "" {
			back = T("返回列表")
		}
		controlButton(back, back).OnClick(func() {
			if a.editHistoryView != "" {
				a.editHistoryView = ""
				a.editHistoryVer = ""
				a.editHistoryText = ""
				a.editHistoryTouch()
			} else {
				a.editHistoryView = "settings"
				a.editHistoryTouch()
			}
		})
		controlButton(T("清理旧记录"), T("清理整个集合的旧记录")).OnClick(func() {
			a.askCleanupAllEditHistory(col)
		})
		controlButton(T("清空记录"), T("清空整个集合的编辑记录")).OnClick(func() {
			a.askClearEditHistory(col)
		})
		controlButton(T("完成"), T("关闭编辑记录")).OnClick(func() { a.editHistoryOpen.Set(false) })
	})

	switch a.editHistoryView {
	case "settings":
		a.editHistorySettingsBody(col, s, t)
	case "detail":
		a.editHistoryDetailBody(col, t)
	default:
		a.editHistoryListBody(col, items, t)
	}
}

func (a *app) editHistorySettingsBody(col *collection, s editHistorySettings, t *ui.Theme) {
	ui.Column().Style(style.Gap(10), style.Width(style.Fill)).Children(func() {
		a.ensureForms().checkbox("edithist-auto", s.Enabled, T("自动清理旧版本"), func(v bool) {
			a.setEditHistoryAuto(col, v)
		}).Label(T("自动清理旧版本"))
		ui.Text(T("按保存期限清理旧版本；每个文件至少保留最新一条。")).
			Style(style.FontSize(11), style.TextColor(t.TextMuted))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(T("保存期限（天）")).Style(style.FontSize(12))
			daysKey := "edit-history-days:" + mockRootKey(col)
			daysSig := a.ensureForms().floats.get(daysKey, float64(s.Days))
			a.numberStepperSignalAt(daysKey, "edit-history-days", daysSig, 1, 3650, 1, func() {
				a.setEditHistoryDays(col, int(daysSig.Get()))
			}, T("增加保存天数"), T("减少保存天数"))
		})
		ui.Text(T("每个文件最多保留 50 个版本，整个集合的编辑记录最多 50 MB；超出时先删最旧的。")).
			Style(style.FontSize(11), style.TextColor(t.TextMuted))
	})
}

func (a *app) editHistoryDetailBody(col *collection, t *ui.Theme) {
	it, ok := editHistoryFind(listEditHistory(col), a.editHistoryKey)
	var v editHistoryVersion
	for _, x := range it.Versions {
		if x.ID == a.editHistoryVer {
			v = x
			ok = true
			break
		}
	}
	if !ok {
		ui.Text(T("版本不存在")).Style(style.TextColor(t.TextMuted))
		return
	}
	ui.Textf(T("%s · %s · %s · %s"), it.Name, editHistoryTimeLabel(v.At),
		editHistorySourceLabel(v.Source), editHistorySizeLabel(int64(v.Size))).Style(style.FontSize(12))
	ui.Text(T("这里是当时那份文件的完整原文。可以复制后粘贴到对应请求的参数里，也可以直接选中覆盖当前文件。")).
		Style(style.FontSize(11), style.TextColor(t.TextMuted))
	contentSig := ui.NewSignal(a.editHistoryText)
	ui.TextArea(contentSig).Style(style.Height(260), style.Width(style.Fill), style.Font("monospace")).Label(T("版本内容"))
	ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
		controlButton(T("复制内容"), T("复制编辑记录内容")).OnClick(func() { a.copyEditHistoryContent() })
		controlButton(T("删除此版本"), T("删除这个版本")).OnClick(func() {
			a.askDeleteEditHistoryVersion(col, it.Key, v.ID)
		})
		controlPrimaryButton(T("恢复此版本"), T("选中覆盖当前文件")).OnClick(func() {
			a.askRestoreEditHistory(col, it.Key, v.ID)
		})
	})
}

func (a *app) editHistoryListBody(col *collection, items []editHistoryItem, t *ui.Theme) {
	if len(items) == 0 {
		ui.Text(T("这个集合还没有编辑记录。保存请求或文档后，会在这里留下旧版本。")).
			Style(style.TextColor(t.TextMuted))
		return
	}
	ui.Row().Style(style.Gap(10), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(260), style.Gap(4)).Children(func() {
			ui.Text(T("文件")).Style(style.FontSize(12), style.FontWeight(style.Bold))
			ui.ScrollView().Style(style.MaxHeight(340)).Children(func() {
				for _, it := range items {
					it := it
					selected := it.Key == a.editHistoryKey
					row := ui.ButtonBase().Label(T("编辑记录文件 ")+it.Name).
						Style(style.Width(style.Fill), style.Padding(6, 8), style.Radius(0), style.Gap(4))
					if selected {
						row = row.Style(style.Background(t.Accent.Alpha(0.14)))
					}
					row.OnClick(func() { a.selectEditHistoryKey(it.Key) })
					row.Children(func() {
						ui.Column().Style(style.Gap(2), style.Width(style.Fill)).Children(func() {
							ui.Text(it.Name).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(t.Text)).Tooltip(it.Rel)
							ui.Textf(T("%d 个版本 · %s"), len(it.Versions), editHistoryTimeLabel(it.Versions[0].At)).
								Style(style.FontSize(10.5), style.TextColor(t.TextMuted))
						})
					})
				}
			})
		})
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			it, ok := editHistoryFind(items, a.editHistoryKey)
			if !ok {
				ui.Text(T("在左边选一个文件")).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				return
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(fmt.Sprintf(T("%s · %d 个版本"), it.Name, len(it.Versions))).
					Style(style.Grow(1), style.FontSize(12), style.FontWeight(style.Bold))
				controlButton(T("清理此文件旧版本"), T("清理这个文件的旧版本")).OnClick(func() {
					a.askCleanupEditHistoryItem(col, it.Key)
				})
			})
			ui.ScrollView().Style(style.MaxHeight(340)).Children(func() {
				for i, v := range it.Versions {
					v := v
					// 同一秒内可能保存多次，加上序号让每行可区分、可点击。
					label := T("编辑记录版本 ") + editHistoryTimeLabel(v.At) + fmt.Sprintf(" #%d", i+1)
					row := ui.ButtonBase().Label(label).
						Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 8), style.Radius(0))
					row.OnClick(func() { a.openEditHistoryDetail(col, it.Key, v.ID) })
					row.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Text(editHistoryTimeLabel(v.At)).Style(style.Width(140), style.FontSize(11.5), style.Font("monospace"))
							ui.Text(editHistorySourceLabel(v.Source)).Style(style.Width(60), style.FontSize(11), style.TextColor(t.TextMuted))
							ui.Text(editHistorySizeLabel(int64(v.Size))).Style(style.Width(80), style.FontSize(11), style.TextColor(t.TextMuted))
							ui.Text(T("详情")).Style(style.FontSize(11), style.TextColor(t.Accent))
						})
					})
				}
			})
		})
	})
}
