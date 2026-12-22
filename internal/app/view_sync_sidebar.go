package app

import (
	"github.com/egoist/mygo/ui"
)

// syncSidebar is the activity-bar surface for sync: one block per open
// collection, with pull / push / two-way sync and a shortcut to the full
// settings dialog. It never changes the active collection, so a run started
// from here leaves the request the user is editing alone.
func (a *app) syncSidebar(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Background).Children(func() {
		ui.Row(c).Height(30).Padding(0, 9).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("同步")).FontSize(11).FontWeight(500).TextColor(t.Text)
		})
		ui.Scroll(c).Grow(1).Padding(4, 6, 10, 6).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				if len(a.collections) == 0 {
					ui.Text(c, T("没有打开的集合")).FontSize(11).TextColor(t.TextMuted)
					return
				}
				for _, col := range a.collections {
					a.syncSidebarEntry(c, col, t)
				}
			})
		})
	})
}

// syncSidebarEntry draws one collection block. Its buttons carry the
// collection name in their accessible label so two blocks cannot be confused
// by assistive tech or tests.
func (a *app) syncSidebarEntry(c *ui.Context, col *collection, t *ui.Theme) {
	if col == nil {
		return
	}
	name := a.mockPanelLabel(col)
	bound := col.Binding.IsBound()
	running := a.syncIsRunning(col)
	paused := bound && !a.syncRootEnabled(col)
	canRun := bound && !paused && col.Dir != "" && !a.syncBusy

	ui.Column(c).Gap(4).Padding(6, 6).Border(1, t.Border).Radius(appControlRadius).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).FontSize(12).FontWeight(500).TextColor(t.Text).SingleLine().
				Grow(1).MinWidth(0).Tooltip(col.Dir)
			if running {
				ui.Spinner(c)
			} else if a.syncHasRemoteUpdate(col) {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0)
			}
		})

		switch {
		case col.Dir == "":
			ui.Text(c, T("内置示例，无目录")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		case !bound:
			ui.Text(c, T("未绑定")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		case paused:
			ui.Text(c, T("同步已暂停")).FontSize(10.5).TextColor(t.Warning).SingleLine()
		default:
			modeLabel := col.Binding.ModeLabel()
			if col.Binding.IsReadOnly() {
				modeLabel += " · " + T("只读")
			}
			ui.Text(c, Tf("项目 %d · %s", col.Binding.ProjectID, modeLabel)).
				FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			ui.Text(c, Tf("同步 %s", formatSyncTimeShort(col.Binding.LastSync))).
				FontSize(10).TextColor(t.TextMuted).SingleLine()
			if a.syncHasRemoteUpdate(col) {
				ui.Text(c, T("服务器有更新")).FontSize(10).TextColor(t.Warning).SingleLine()
			}
			if rep, ok := a.collectionSyncReport(col); ok {
				if n := a.conflictBadgeCount(col); n > 0 {
					ui.Text(c, Tf("冲突 %d", n)).FontSize(10).TextColor(t.Danger).SingleLine()
				} else if rep.hasErrors() {
					ui.Text(c, T("上次同步有错误")).FontSize(10).TextColor(t.Danger).SingleLine().Tooltip(rep.summary())
				}
			} else if n := a.conflictBadgeCount(col); n > 0 {
				ui.Text(c, Tf("冲突 %d", n)).FontSize(10).TextColor(t.Danger).SingleLine()
			}
			if n := len(a.pendingDeletes(col)); n > 0 {
				ui.Text(c, Tf("待删 %d", n)).FontSize(10).TextColor(t.Warning).SingleLine()
			}
		}

		if running {
			ui.Text(c, T("同步中…")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		}

		if bound && col.Dir != "" {
			ui.Row(c).Gap(4).Wrap().Children(func() {
				if ui.Button(c, T("拉取")).Label(Tf("拉取 %s", name)).Height(24).
					Disabled(!canRun).Clicked() && canRun {
					a.startSync(col, true, false)
				}
				if ui.Button(c, T("推送")).Label(Tf("推送 %s", name)).Height(24).
					Disabled(!canRun || col.Binding.IsReadOnly()).Clicked() && canRun && !col.Binding.IsReadOnly() {
					a.pushOnly(col)
				}
				if ui.Button(c, T("双向同步")).Label(Tf("双向同步 %s", name)).Height(24).
					Disabled(!canRun).Clicked() && canRun {
					a.startSync(col, true, !col.Binding.IsReadOnly())
				}
			})
		}
		ui.Row(c).Gap(4).Wrap().Children(func() {
			if !bound && col.Dir != "" {
				if ui.Button(c, T("绑定")).Label(Tf("绑定 %s", name)).Height(24).Clicked() {
					a.openSyncDialog(col.Dir)
				}
			} else if col.Dir != "" {
				if ui.Button(c, T("设置")).Label(Tf("设置 %s", name)).Height(24).Clicked() {
					a.openSyncDialog(col.Dir)
				}
			}
		})
		if col.Dir != "" {
			a.syncConflictCopies(c, col, t)
		}
	})
}
