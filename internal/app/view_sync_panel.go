package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 底栏的「同步总览」：每个打开的集合一行，只有同步开关和绑定状态；服务器、
// 项目、间隔与冲突清理这些详细设置属于集合自己的同步设置弹窗。

func formatSyncTime(t time.Time) string {
	if t.IsZero() {
		return T("从未")
	}
	return t.Format("2006-01-02 15:04:05")
}

// syncPanel is the bottom-bar overview: every open collection with just its
// sync switch and binding state. Detailed settings (server, project, mode,
// passphrase, run buttons) live in the collection's own 同步设置 dialog.
func (a *app) syncPanel() {
	c := ui.Current()
	appModalAt(a.syncPanelOpen, appDialogWide, T("同步总览"), func() {
		t := ui.Untrack(c.Theme)
		ui.DynamicOn(a.syncRevSignal().Get, func(int) {
			a.syncPanelBody(t)
		})
	})
}

func (a *app) syncPanelBody(t *ui.Theme) {
	{
		ui.Text(T("这里只管每个集合是否参与同步；服务器、项目与令牌在集合概览的「同步设置」里。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

		if len(a.collections) == 0 {
			ui.Text(T("还没有打开的集合。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		} else {
			on, off := a.syncRootsByState()
			a.syncPanelGroup(t, T("已启用"), on)
			a.syncPanelGroup(t, T("未启用"), off)
		}

		bound := 0
		for _, col := range a.collections {
			if a.syncRootEnabled(col) && col.Binding.IsBound() {
				bound++
			}
		}
		ui.Textf(T("参与同步 %d 个集合 · 其中已绑定 %d 个"), len(a.collections)-len(mustOff(a)), bound).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			controlButton(T("关闭"), T("关闭同步总览")).OnClick(func() {
				a.syncPanelOpen.Set(false)
			})
		})
	}
}

// mustOff returns the disabled collections; a tiny helper so the summary line
// can be written in one expression.
func mustOff(a *app) []*collection {
	off, _ := a.syncRootsByState()
	return off
}

func (a *app) syncPanelGroup(t *ui.Theme, title string, cols []*collection) {
	if len(cols) == 0 {
		return
	}
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(12))
		ui.Textf("%d", len(cols)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
	})
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Hover(s.Background(t.Surface)))
			if i < len(cols)-1 {
				row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(t.Border))
			}
			row.Children(func() {
				a.ensureForms().checkbox("sync-root-on:"+mockRootKey(col), a.syncRootEnabled(col), "", func(v bool) {
					a.setSyncRootEnabled(col, v)
				}).Label(T("同步启用 ") + a.mockPanelLabel(col))
				ui.Text(a.mockPanelLabel(col)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true)).Tooltip(col.Dir)
				state := T("未绑定")
				color := t.TextMuted
				if col.Binding.IsBound() {
					state = fmt.Sprintf(T("项目 %d · %s"), col.Binding.ProjectID, formatSyncTimeShort(col.Binding.LastSync))
					if a.syncHasRemoteUpdate(col) {
						state += " · " + T("有更新")
					}
					color = t.Text
				}
				if col.Dir == "" {
					state = T("内置示例，无目录")
				}
				ui.Text(state).Style(s.FontSize(11), s.TextColor(color), s.NoShrink(true), s.SingleLine(true))
			})
		}
	})
}

// formatSyncTimeShort keeps the overview row narrow: full timestamps belong to
// the collection's own settings dialog.
func formatSyncTimeShort(d time.Time) string {
	if d.IsZero() {
		return T("还没同步过")
	}
	return d.Format("01-02 15:04")
}

// syncPollIntervalRow edits one collection's update-poll interval, stored in
// its .sync.json. It only changes how often the server is asked whether it has
// updates; pulling and pushing stay manual. The setting lives in each
// collection's sync settings dialog (not the bottom-bar overview).
func (a *app) syncPollIntervalRow(col *collection, t *ui.Theme) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Text(T("定时探测间隔")).Style(s.FontSize(11), s.TextColor(t.TextMuted)).Tooltip(T("仅影响当前集合"))
		minutes := 5.0
		if col != nil && col.Binding.PollMinutes > 0 {
			minutes = float64(col.Binding.PollMinutes)
		}
		// The stepper binds a persistent signal keyed by the collection: the
		// typed buffer and the value survive the panel being drawn again, and
		// the setter below still writes the collection's .sync.json.
		f := a.ensureForms()
		pollKey := "sync-poll-minutes:" + mockRootKey(col)
		pollSig := f.floats.get(pollKey, minutes)
		a.numberStepperSignalAt("sync-poll-minutes", pollSig, 1, 1440, 1, func() {
			v := pollSig.Get()
			f.floats.wrote(pollKey, v)
			if err := a.setSyncPollMinutes(col, int(v)); err != nil {
				a.setStatus(T("保存同步间隔失败：")+err.Error(), true)
				return
			}
			a.setStatus(Tf("定时探测间隔已设为 %d 分钟", int(v)), false)
		}, T("增加"), T("减少"))
		settingsUnits(T("分钟"))
		ui.Text(T("只探测服务器是否有更新，不会拉取或推送")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
	})
}

// syncConflictCleanupRow edits automatic pruning of resolved conflict copies
// for this collection: on by default, keeping them for 30 days unless changed.
func (a *app) syncConflictCleanupRow(col *collection, t *ui.Theme) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		b := col.Binding
		auto := !b.DisableConflictAutoClean
		a.ensureForms().checkbox("sync-conflict-auto:"+mockRootKey(col), auto, T("自动清理已处理冲突副本"), func(v bool) {
			b.DisableConflictAutoClean = !v
			if err := a.setSyncBinding(col, b); err != nil {
				a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
				return
			}
			a.setStatus(T("冲突清理设置已保存"), false)
		}).Label(T("自动清理已处理冲突副本"))
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(T("冲突副本保留天数")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			f := a.ensureForms()
			daysKey := "conflict-retention-days:" + mockRootKey(col)
			daysSig := f.floats.get(daysKey, float64(conflictRetentionDays(col.Binding)))
			a.numberStepperSignalAt("conflict-retention-days", daysSig, 1, 3650, 1, func() {
				v := daysSig.Get()
				f.floats.wrote(daysKey, v)
				nb := col.Binding
				nb.ConflictRetentionDays = int(v)
				if err := a.setSyncBinding(col, nb); err != nil {
					a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
					return
				}
				a.setStatus(Tf("冲突副本保留 %d 天", int(v)), false)
			}, T("增加保留天数"), T("减少保留天数"))
			settingsUnits(T("天"))
		})
	})
}
