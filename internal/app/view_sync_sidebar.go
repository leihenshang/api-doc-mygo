package app

import (
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// syncSidebar is the activity-bar surface for sync: one block per bound
// collection. Unbound roots have nothing to sync and are left out, so the
// sidebar only lists roots that can actually pull or push. The header has a
// right-aligned menu with sync actions for the active collection.
func (a *app) syncSidebar() ui.Element {
	c := ui.Current()
	_ = c
	t := c.Theme()
	return ui.Column().Style(s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Height(30), s.Padding(0, 9), s.Align(s.Center)).Children(func() {
			ui.Text(T("同步")).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true))
			a.syncSidebarHeaderMenu()
		})
		ui.ScrollView().Style(s.Grow(1), s.Padding(4, 6, 10, 6)).Children(func() {
			// The blocks follow the sync state — which collection is running,
			// which has conflicts, which blocks are folded — so they are rebuilt
			// whenever the sidebar's revision counter moves. Everything read here
			// (bindings, reports, conflict lists) lives in plain fields.
			ui.Dynamic(func() {
				a.syncRevSignal().Get()
				ui.Column().Style(s.Gap(8)).Children(func() {
					shown := 0
					for _, col := range a.collections {
						if col == nil || !col.Binding.IsBound() {
							continue
						}
						shown++
						a.syncSidebarEntry(col, t)
					}
					if shown == 0 {
						ui.Text(T("没有已绑定同步的集合")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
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
func (a *app) syncSidebarHeaderMenu() {
	col := a.currentCollection()
	bound := col != nil && col.Binding.IsBound()
	b := ui.ButtonBase().Label(T("同步菜单")).Style(s.Width(22), s.Height(22), s.Padding(2), s.Radius(appControlRadius), s.NoShrink(true)).
		Tooltip(T("同步操作"))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		if !bound {
			m.Item(T("请先绑定同步项目")).Disabled(true)
			return
		}
		a.syncMenuItems(m, col)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Align: s.End}})
}

// syncMenuItems fills the sync actions for one bound collection. Both the
// header menu and the per-row menu call it so the two can never drift.
func (a *app) syncMenuItems(m *ui.Menu, col *collection) {
	paused := !a.syncRootEnabled(col)
	canRun := col.Dir != "" && !a.syncIsRunning(col)
	m.Item(T("拉取")).Icon(syncMenuIcon(iconPull)).Disabled(!canRun || paused).OnClick(func() {
		a.startSync(col, true, false)
	})
	m.Item(T("推送")).Icon(syncMenuIcon(iconPush)).Disabled(!canRun || paused || col.Binding.IsReadOnly()).OnClick(func() {
		a.pushOnly(col)
	})
	m.Item(T("双向同步")).Icon(syncMenuIcon(iconShuffle)).Disabled(!canRun || paused).OnClick(func() {
		a.startSync(col, true, !col.Binding.IsReadOnly())
	})
	m.Separator()
	m.Item(T("同步设置…")).Icon(syncMenuIcon(iconGear)).OnClick(func() {
		a.openSyncDialog(col.Dir)
	})
	m.Item(T("解绑…")).Icon(syncMenuIcon(iconClose)).OnClick(func() {
		a.openSyncDialog(col.Dir)
	})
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
func (a *app) syncSidebarEntry(col *collection, t *ui.Theme) {
	if col == nil || !col.Binding.IsBound() {
		return
	}
	name := a.mockPanelLabel(col)
	running := a.syncIsRunning(col)
	paused := !a.syncRootEnabled(col)
	nConflicts := a.conflictBadgeCount(col)
	issues := a.syncIssueCount(col)

	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(4), s.Padding(6, 6), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
		header := ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Gap(4), s.Align(s.Center))
		header.Children(func() {
			foldable := nConflicts+issues > 0
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if foldable {
				fold := ui.ButtonBase().Label(T("折叠 ")+name).Style(s.Width(18), s.Height(22), s.Padding(2), s.Radius(appControlRadius), s.NoShrink(true)).Tooltip(T("折叠或展开"))
				fold.Children(func() {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ic := ui.Icon(iconChevron).Style(s.FontSize(10), s.TextColor(t.TextMuted))
					if !a.syncSidebarCollapsed(col) {
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						ic.Style(s.Rotate(90))
					}
				})
				fold.OnClick(func() {
					a.toggleSyncSidebarCollapsed(col)
				})
			}
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(s.FontSize(14.4), s.FontWeight(500), s.TextColor(t.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(col.Dir)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if running {
				ui.Spinner()
			} else if a.syncHasRemoteUpdate(col) {
				// TODO(mygo 1.0): .Background(t.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(t.Accent), s.NoShrink(true)).Tooltip(a.syncRemoteUpdateLabel(col))
			}
			if nConflicts+issues > 0 {
				a.syncIssueBadge(nConflicts+issues, t)
			}
			a.syncQuickPullPushButtons(col, t)
			a.syncCollectionMenuButton(col)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if paused {
			// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("同步已暂停")).Style(s.FontSize(10.5), s.TextColor(t.Warning), s.SingleLine(true))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if running {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("同步中…")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if kept := a.keptLocalConflictCount(col); kept > 0 {
			// TODO(mygo 1.0): .Border(t.Warning.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(t.Warning.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 6), s.Radius(4), s.BorderWidth(1), s.BorderColor(t.Warning.Alpha(0.5)), s.Background(t.Warning.Alpha(0.12))).
				Label(Tf("保留本地待选边 %d", kept)).Children(func() {
				// TODO(mygo 1.0): .Background(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(t.Warning), s.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(Tf("%d 条保留本地，等待选边", kept)).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(t.Warning), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
					Tooltip(T("拉取保留了本机未推送的修改，并另存了服务端版本；请在冲突列表点开，选择「用我的」或「用服务端」"))
			})
		}

		if a.syncSidebarCollapsed(col) && nConflicts+issues > 0 {
			return
		}
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			line := T("同步") + " " + formatSyncTimeShort(col.Binding.LastSync)
			if a.syncHasRemoteUpdate(col) {
				line += " · " + a.syncRemoteUpdateLabel(col)
			}
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
				Tooltip(line)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if col.Binding.IsReadOnly() {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("只读")).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.NoShrink(true))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if nConflicts > 0 || issues > 0 {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if nConflicts > 0 {
					a.syncIssueBadge(nConflicts, t)
					// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。")).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.SingleLine(true)).
						Tooltip(T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。"))
				}
				if issues > 0 {
					a.syncIssueBadge(issues, t)
					// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(T("上次同步有错误")).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.SingleLine(true)).
						Tooltip(a.syncIssueSummary(col))
				}
			})
		} else if rep, ok := a.collectionSyncReport(col); ok && rep.hasErrors() {
			a.syncIssueBadge(1, t)
			// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("上次同步有错误")).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.SingleLine(true)).Tooltip(rep.summary())
		}
		if col.Dir != "" {
			a.syncPendingDeleteList(col, t)
			a.syncConflictCopies(col, t)
			a.syncOverwriteUndoList(col, t)
		}
	})
}

// syncIssueBadge is the compact numeric pill on a sidebar header and on
// conflict rows that need the user's attention.
func (a *app) syncIssueBadge(n int, t *ui.Theme) {
	if n <= 0 {
		return
	}
	text := strconv.Itoa(n)
	// TODO(mygo 1.0): .Border(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Label(T("异常 ")+text).Style(s.NoShrink(true), s.Height(18), s.Padding(0, 6), s.Radius(9), s.BorderWidth(1), s.BorderColor(t.Danger), s.Background(t.Danger)).Tooltip(Tf("有 %d 项需要处理", n))
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(t.AccentText), s.SingleLine(true))
	})
}

// syncQuickPullPushButtons are the two compact shortcuts left of the menu
// button: pull and push for this collection without opening the menu.
func (a *app) syncQuickPullPushButtons(col *collection, t *ui.Theme) {
	paused := !a.syncRootEnabled(col)
	canRun := col.Dir != "" && !a.syncIsRunning(col)
	name := a.mockPanelLabel(col)
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		b := ui.ButtonBase().Label(q.a11y).Style(s.Width(22), s.Height(22), s.Padding(3), s.Radius(appControlRadius), s.NoShrink(true)).Tooltip(q.label).Disabled(q.disable)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !q.disable && false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Background(t.SurfaceHover))
		}
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(q.icon).Style(s.FontSize(16), s.TextColor(t.TextMuted))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		b.OnClick(func() {
			if !q.disable {
				q.run()
			}
		})
	}
}

// syncCollectionMenuButton opens the active collection's sync actions without
// changing the work area's collection.
func (a *app) syncCollectionMenuButton(col *collection) {
	b := ui.ButtonBase().Label(Tf("同步操作 %s", a.mockPanelLabel(col))).Style(s.Width(22), s.Height(22), s.Padding(2), s.Radius(appControlRadius), s.NoShrink(true)).Tooltip(T("同步操作"))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		a.syncMenuItems(m, col)
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Side: ui.SideBottom, Align: s.End},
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
	a.syncUIBump()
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
func (a *app) syncPendingDeleteList(col *collection, t *ui.Theme) {
	list := a.pendingDeletes(col)
	if len(list) == 0 {
		return
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("待删除")).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(t.Warning), s.NoShrink(true))
			a.syncPendingDeleteBadge(len(list), t)
		})
		for _, p := range list {
			a.syncPendingDeleteRow(col, p, t)
		}
	})
}

// syncPendingDeleteBadge is the warning-coloured count pill beside the
// pending-deletion heading, matching the conflict badge but in warning tones.
func (a *app) syncPendingDeleteBadge(n int, t *ui.Theme) {
	if n <= 0 {
		return
	}
	text := strconv.Itoa(n)
	// TODO(mygo 1.0): .Border(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Label(T("待删除 ")+text).Style(s.NoShrink(true), s.Height(18), s.Padding(0, 6), s.Radius(9), s.BorderWidth(1), s.BorderColor(t.Warning), s.Background(t.Warning)).Tooltip(Tf("有 %d 项待删除", n))
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(t.Background), s.SingleLine(true))
	})
}

func (a *app) syncPendingDeleteRow(col *collection, p pendingDelete, t *ui.Theme) {
	// TODO(mygo 1.0): .Border(t.Warning.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(t.Warning.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 6), s.Radius(5), s.Gap(6), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(t.Warning.Alpha(0.35)), s.Background(t.Warning.Alpha(0.06))).
		Label(T("待删除条目 ") + p.Name)
	row.Children(func() {
		// A warning dot + the section heading mark the row; the name keeps the
		// room next to the cancel button so short names are not truncated.
		// TODO(mygo 1.0): .Background(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(t.Warning), s.NoShrink(true)).Tooltip(T("待删除"))
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(p.Name).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
					Tooltip(p.Name)
				ui.Button(T("取消待删")).Label(Tf("取消待删 %s", p.Name)).Style(s.Height(22), s.Padding(0, 6), s.NoShrink(true)).OnClick(func() {
					a.cancelPendingDelete(col, p)
				})
			})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(syncConflictKind(p.Type)+" · "+T("下次同步删除")).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.SingleLine(true)).
				Tooltip(T("下次同步从服务器删除"))
		})
	})
}
