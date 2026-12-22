package app

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// syncSidebar is the activity-bar surface for sync: one block per bound
// collection. Unbound roots have nothing to sync and are left out, so the
// sidebar only lists roots that can actually pull or push. The header has a
// right-aligned menu with sync actions for the active collection.
func (a *app) syncSidebar(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Background).Children(func() {
		ui.Row(c).Height(30).Padding(0, 9).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("同步")).FontSize(11).FontWeight(500).TextColor(t.Text).Grow(1).SingleLine()
			a.syncSidebarHeaderMenu(c)
		})
		ui.Scroll(c).Grow(1).Padding(4, 6, 10, 6).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				shown := 0
				for _, col := range a.collections {
					if col == nil || !col.Binding.IsBound() {
						continue
					}
					shown++
					a.syncSidebarEntry(c, col, t)
				}
				if shown == 0 {
					ui.Text(c, T("没有已绑定同步的集合")).FontSize(11).TextColor(t.TextMuted)
				}
			})
		})
	})
}

// syncPendingRemoteCount sums the newer-server item counts of every bound,
// enabled collection, so the sidebar title shows a single numeric badge.
func (a *app) syncPendingRemoteCount() int {
	total := 0
	for _, col := range a.collections {
		if col == nil || !col.Binding.IsBound() || !a.syncRootEnabled(col) {
			continue
		}
		total += a.syncRemoteUpdateCount(col)
	}
	if total > 999 {
		total = 999
	}
	return total
}

// syncRemoteUpdateLabel is the shared "N items newer" wording used by the
// sidebar summary line and the collection dot tooltip, so both show the same
// count for the same collection.
func (a *app) syncRemoteUpdateLabel(col *collection) string {
	return Tf("服务器有更新 %d 条", a.syncRemoteUpdateCount(col))
}

// syncSidebarHeaderMenu is the title-row "···" menu: it acts on the current
// collection and mirrors the same pull / push / settings actions as its row,
// so the sync controls live in one menu instead of loose text buttons.
func (a *app) syncSidebarHeaderMenu(c *ui.Context) {
	col := a.currentCollection()
	bound := col != nil && col.Binding.IsBound()
	b := ui.ButtonBase(c).Label(T("同步菜单")).Width(22).Height(22).Padding(2).Radius(appControlRadius).Shrink(0).
		Tooltip(T("同步操作"))
	b.Children(func() {
		ui.Icon(c, iconMore).FontSize(11).TextColor(c.Theme().TextMuted)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		if !bound {
			m.Item(T("请先绑定同步项目")).Disabled(true)
			return
		}
		a.syncMenuItems(m, col)
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

// syncMenuItems fills the sync actions for one bound collection. Both the
// header menu and the per-row menu call it so the two can never drift.
func (a *app) syncMenuItems(m *ui.Menu, col *collection) {
	paused := !a.syncRootEnabled(col)
	canRun := col.Dir != "" && !a.syncIsRunning(col)
	if m.Item(T("拉取")).Icon(syncMenuIcon(iconPull)).Disabled(!canRun || paused).Chosen() {
		a.startSync(col, true, false)
	}
	if m.Item(T("推送")).Icon(syncMenuIcon(iconPush)).Disabled(!canRun || paused || col.Binding.IsReadOnly()).Chosen() {
		a.pushOnly(col)
	}
	if m.Item(T("双向同步")).Icon(syncMenuIcon(iconShuffle)).Disabled(!canRun || paused).Chosen() {
		a.startSync(col, true, !col.Binding.IsReadOnly())
	}
	m.Separator()
	if m.Item(T("同步设置…")).Icon(syncMenuIcon(iconGear)).Chosen() {
		a.openSyncDialog(col.Dir)
	}
	if m.Item(T("解绑…")).Icon(syncMenuIcon(iconClose)).Chosen() {
		a.openSyncDialog(col.Dir)
	}
}

var syncMenuIconCache = map[*ui.SVG]ui.MenuIcon{}

// syncMenuIcon turns an existing UI SVG into a menu template icon once. Menus
// draw icons through mygo.MenuIcon; creating it per frame would be wasteful.
func syncMenuIcon(svg *ui.SVG) ui.MenuIcon {
	if ic, ok := syncMenuIconCache[svg]; ok {
		return ic
	}
	ic, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		return nil
	}
	if ic == nil {
		return nil
	}
	syncMenuIconCache[svg] = ic
	return ic
}

// syncSidebarEntry draws one bound collection block. Its header carries the
// collection name, a status badge and a menu button with the sync actions;
// clicking the header collapses the block when it contains conflict rows.
func (a *app) syncSidebarEntry(c *ui.Context, col *collection, t *ui.Theme) {
	if col == nil || !col.Binding.IsBound() {
		return
	}
	name := a.mockPanelLabel(col)
	running := a.syncIsRunning(col)
	paused := !a.syncRootEnabled(col)
	nConflicts := a.conflictBadgeCount(col)
	issues := a.syncIssueCount(col)

	ui.Column(c).Gap(4).Padding(6, 6).Border(1, t.Border).Radius(appControlRadius).Children(func() {
		header := ui.Row(c).FillWidth().Height(26).Gap(4).AlignItems(ui.Center)
		header.Children(func() {
			foldable := nConflicts+issues > 0
			if foldable {
				fold := ui.ButtonBase(c).Label(T("折叠 ") + name).Width(18).Height(22).Padding(2).
					Radius(appControlRadius).Shrink(0).Tooltip(T("折叠或展开"))
				fold.Children(func() {
					ic := ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted)
					if !a.syncSidebarCollapsed(col) {
						ic.Rotate(90)
					}
				})
				if fold.Clicked() {
					a.toggleSyncSidebarCollapsed(col)
				}
			}
			ui.Text(c, name).FontSize(14.4).FontWeight(500).TextColor(t.Text).SingleLine().
				Grow(1).MinWidth(0).Tooltip(col.Dir)
			if running {
				ui.Spinner(c)
			} else if a.syncHasRemoteUpdate(col) {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0).Tooltip(a.syncRemoteUpdateLabel(col))
			}
			if nConflicts+issues > 0 {
				a.syncIssueBadge(c, nConflicts+issues, t)
			}
			a.syncQuickPullPushButtons(c, col, t)
			a.syncCollectionMenuButton(c, col)
		})
		if paused {
			ui.Text(c, T("同步已暂停")).FontSize(10.5).TextColor(t.Warning).SingleLine()
		}
		if running {
			ui.Text(c, T("同步中…")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		}
		if kept := a.keptLocalConflictCount(col); kept > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 6).Radius(4).
				Border(1, t.Warning.Alpha(0.5)).Background(t.Warning.Alpha(0.12)).
				Label(Tf("保留本地待选边 %d", kept)).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Warning).Shrink(0)
				ui.Text(c, Tf("%d 条保留本地，等待选边", kept)).FontSize(10.5).FontWeight(500).TextColor(t.Warning).
					Grow(1).MinWidth(0).SingleLine().
					Tooltip(T("拉取保留了本机未推送的修改，并另存了服务端版本；请在冲突列表点开，选择「用我的」或「用服务端」"))
			})
		}

		if a.syncSidebarCollapsed(col) && nConflicts+issues > 0 {
			return
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			line := T("同步") + " " + formatSyncTimeShort(col.Binding.LastSync)
			if a.syncHasRemoteUpdate(col) {
				line += " · " + a.syncRemoteUpdateLabel(col)
			}
			ui.Text(c, line).FontSize(10).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine().
				Tooltip(line)
			if col.Binding.IsReadOnly() {
				ui.Text(c, T("只读")).FontSize(10).TextColor(t.TextMuted).Shrink(0)
			}
		})
		if nConflicts > 0 || issues > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if nConflicts > 0 {
					a.syncIssueBadge(c, nConflicts, t)
					ui.Text(c, T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。")).FontSize(10.5).TextColor(t.Danger).SingleLine().
						Tooltip(T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。"))
				}
				if issues > 0 {
					a.syncIssueBadge(c, issues, t)
					ui.Text(c, T("上次同步有错误")).FontSize(10.5).TextColor(t.Danger).SingleLine().
						Tooltip(a.syncIssueSummary(col))
				}
			})
		} else if rep, ok := a.collectionSyncReport(col); ok && rep.hasErrors() {
			a.syncIssueBadge(c, 1, t)
			ui.Text(c, T("上次同步有错误")).FontSize(10.5).TextColor(t.Danger).SingleLine().Tooltip(rep.summary())
		}
		if col.Dir != "" {
			a.syncPendingDeleteList(c, col, t)
			a.syncConflictCopies(c, col, t)
			a.syncOverwriteUndoList(c, col, t)
		}
	})
}

// syncIssueBadge is the compact numeric pill on a sidebar header and on
// conflict rows that need the user's attention.
func (a *app) syncIssueBadge(c *ui.Context, n int, t *ui.Theme) {
	if n <= 0 {
		return
	}
	text := strconv.Itoa(n)
	b := ui.ButtonBase(c).Label(T("异常 ")+text).Shrink(0).Height(18).Padding(0, 6).Radius(9).
		Border(1, t.Danger).Background(t.Danger).Tooltip(Tf("有 %d 项需要处理", n))
	b.Children(func() {
		ui.Text(c, text).FontSize(10.5).FontWeight(600).TextColor(t.AccentText).SingleLine()
	})
}

// syncQuickPullPushButtons are the two compact shortcuts left of the menu
// button: pull and push for this collection without opening the menu.
func (a *app) syncQuickPullPushButtons(c *ui.Context, col *collection, t *ui.Theme) {
	paused := !a.syncRootEnabled(col)
	canRun := col.Dir != "" && !a.syncIsRunning(col)
	name := a.mockPanelLabel(col)
	for _, quick := range []struct {
		icon    *ui.SVG
		label   string
		a11y    string
		run     func()
		disable bool
	}{
		{iconPull, T("拉取"), Tf("拉取 %s", name), func() { a.startSync(col, true, false) }, !canRun || paused},
		{iconPush, T("推送"), Tf("推送 %s", name), func() { a.pushOnly(col) }, !canRun || paused || col.Binding.IsReadOnly()},
	} {
		q := quick
		b := ui.ButtonBase(c).Label(q.a11y).Width(22).Height(22).Padding(3).Radius(appControlRadius).
			Shrink(0).Tooltip(q.label).Disabled(q.disable)
		if !q.disable && b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.Children(func() {
			ui.Icon(c, q.icon).FontSize(16).TextColor(t.TextMuted)
		})
		if b.Clicked() && !q.disable {
			q.run()
		}
	}
}

// syncCollectionMenuButton opens the active collection's sync actions without
// changing the work area's collection.
func (a *app) syncCollectionMenuButton(c *ui.Context, col *collection) {
	b := ui.ButtonBase(c).Label(Tf("同步操作 %s", a.mockPanelLabel(col))).Width(22).Height(22).Padding(2).
		Radius(appControlRadius).Shrink(0).Tooltip(T("同步操作"))
	b.Children(func() {
		ui.Icon(c, iconMore).FontSize(11).TextColor(c.Theme().TextMuted)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		a.syncMenuItems(m, col)
	}, ui.PopoverMenuButtonOptions{
		At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd,
	})
}

// syncIssueCount counts the conflicts, pending errors and pending deletes shown
// on a block's header badge.
func (a *app) syncIssueCount(col *collection) int {
	if col == nil {
		return 0
	}
	n := 0
	if rep, ok := a.collectionSyncReport(col); ok && rep.hasErrors() {
		n++
	}
	if len(a.pendingDeletes(col)) > 0 {
		n++
	}
	return n
}

func (a *app) syncIssueSummary(col *collection) string {
	var parts []string
	if n := a.conflictBadgeCount(col); n > 0 {
		parts = append(parts, Tf("%d 个冲突", n))
	}
	if rep, ok := a.collectionSyncReport(col); ok && rep.hasErrors() {
		parts = append(parts, rep.summary())
	}
	if n := len(a.pendingDeletes(col)); n > 0 {
		parts = append(parts, Tf("%d 个待删", n))
	}
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += " · " + p
	}
	return out
}

// toggleSyncSidebarCollapsed flips the per-collection fold state keyed by the
// collection root. A collection with no issues is never folded.
func (a *app) toggleSyncSidebarCollapsed(col *collection) {
	if col == nil {
		return
	}
	key := "syncside:" + mockRootKey(col)
	if a.syncSidebarFold == nil {
		a.syncSidebarFold = map[string]bool{}
	}
	a.syncSidebarFold[key] = !a.syncSidebarFold[key]
}

func (a *app) syncSidebarCollapsed(col *collection) bool {
	if a.syncSidebarFold == nil || col == nil {
		return false
	}
	return a.syncSidebarFold["syncside:"+mockRootKey(col)]
}

// syncPendingDeleteList lists the items this collection deleted locally and
// still has to delete from the server on the next sync. It mirrors the conflict
// copy rows: each item is marked as pending and carries its own cancel button
// so the user can drop the intent without touching the server.
func (a *app) syncPendingDeleteList(c *ui.Context, col *collection, t *ui.Theme) {
	list := a.pendingDeletes(col)
	if len(list) == 0 {
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("待删除")).FontSize(11).FontWeight(600).TextColor(t.Warning).Shrink(0)
			a.syncPendingDeleteBadge(c, len(list), t)
		})
		for _, p := range list {
			a.syncPendingDeleteRow(c, col, p, t)
		}
	})
}

// syncPendingDeleteBadge is the warning-coloured count pill beside the
// pending-deletion heading, matching the conflict badge but in warning tones.
func (a *app) syncPendingDeleteBadge(c *ui.Context, n int, t *ui.Theme) {
	if n <= 0 {
		return
	}
	text := strconv.Itoa(n)
	b := ui.ButtonBase(c).Label(T("待删除 ")+text).Shrink(0).Height(18).Padding(0, 6).Radius(9).
		Border(1, t.Warning).Background(t.Warning).Tooltip(Tf("有 %d 项待删除", n))
	b.Children(func() {
		ui.Text(c, text).FontSize(10.5).FontWeight(600).TextColor(t.Background).SingleLine()
	})
}

func (a *app) syncPendingDeleteRow(c *ui.Context, col *collection, p pendingDelete, t *ui.Theme) {
	row := ui.Row(c).FillWidth().Height(40).Padding(0, 6).Radius(5).Gap(6).AlignItems(ui.Center).
		Border(1, t.Warning.Alpha(0.35)).Background(t.Warning.Alpha(0.06)).
		Label(T("待删除条目 ") + p.Name)
	row.Children(func() {
		// A warning dot + the section heading mark the row; the name keeps the
		// room next to the cancel button so short names are not truncated.
		ui.Box(c).Size(6, 6).Radius(3).Background(t.Warning).Shrink(0).Tooltip(T("待删除"))
		ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Name).FontSize(11.5).FontWeight(500).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().
					Tooltip(p.Name)
				if ui.Button(c, T("取消待删")).Label(Tf("取消待删 %s", p.Name)).Height(22).Padding(0, 6).Shrink(0).Clicked() {
					a.cancelPendingDelete(col, p)
				}
			})
			ui.Text(c, syncConflictKind(p.Type)+" · "+T("下次同步删除")).FontSize(10).TextColor(t.TextMuted).SingleLine().
				Tooltip(T("下次同步从服务器删除"))
		})
	})
}
