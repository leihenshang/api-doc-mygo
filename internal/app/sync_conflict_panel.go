package app

// 同步冲突面板：与左侧同步侧栏共用同一份未解决冲突——接口和文档的冲突
// 一律以磁盘记录为准，面板和侧栏读同一份记录、点开看同一份差异、用同一组
// 按钮处理。内存里最近一轮的清单只用来展示没有落盘记录的当轮冲突（待删
// 冲突、变量、环境、响应示例），它们不能逐条写回，只列出并指向对应面板。

import (
	"encoding/json"
	"errors"
	"strconv"

	"api-doc-mygo/internal/syncing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// syncConflictCard lists the collection's unresolved conflicts for the sync
// dialog. Persisted records come from disk; in-memory rows not covered by a
// record are shown as run-only conflicts.
func (a *app) syncConflictCard(col *collection) {
	c := ui.Current()
	_ = c
	recs, readErr := loadConflictRecords(col)
	live := a.unpersistedConflicts(col, recs)
	total := len(recs) + len(live)
	cleanable := a.cleanableConflictCount(col)
	if readErr == nil && total == 0 && cleanable == 0 {
		return
	}
	t := c.Theme()
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		title := T("待处理冲突")
		if total == 0 {
			title = T("冲突副本")
		}
		ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(12))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if total > 0 {
			ui.Textf("%d", total).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if total > 0 {
			ui.Text(T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cleanable > 0 {
			ui.Spacer().Style(s.Grow(1))
			a.syncConflictCleanupButton(col, "panel", t)
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if readErr != nil {
		ui.Text(T("冲突副本读取失败")).Style(s.FontSize(10.5), s.TextColor(s.Palette.Danger), s.SingleLine(true)).
			Tooltip(readErr.Error())
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if kept := a.keptLocalConflictCount(col); kept > 0 {
		// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 8), s.Radius(appControlRadius), s.Background(s.Palette.Warning.Alpha(0.12))).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Warning), s.NoShrink(true))
			ui.Text(Tf("%d 条冲突由拉取保留了本地，需要你选边（采用本机版本或服务端版本）", kept)).
				Style(s.FontSize(11), s.TextColor(s.Palette.Warning), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
				Tooltip(T("拉取保留了本机未推送的修改，并另存了服务端版本；在下方选择采用本机或采用服务端即可消除"))
		})
	}
	if total == 0 {
		return
	}
	ui.ScrollView().Style(s.MaxHeight(240), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(6)).Children(func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			for _, rec := range recs {
				a.syncConflictRecordRow(col, rec, t)
			}
			for i, cf := range live {
				a.syncLiveConflictRow(col, i, cf, t)
			}
		})
	})
}

// conflictBadgeCount is the unresolved conflict count shown on a sidebar
// block: persisted records plus the run-only conflicts that were never
// written to disk.
func (a *app) conflictBadgeCount(col *collection) int {
	recs, err := loadConflictRecords(col)
	n := 0
	if err == nil {
		n += len(recs)
	}
	return n + len(a.unpersistedConflicts(col, recs))
}

// unpersistedConflicts returns the run's in-memory conflicts that no disk
// record covers. Matching includes Delete so a content conflict record cannot
// hide a delete conflict for the same item.
func (a *app) unpersistedConflicts(col *collection, recs []conflictRecord) []syncConflict {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return nil
	}
	out := make([]syncConflict, 0, len(rep.ConflictsDetail))
	for _, cf := range rep.ConflictsDetail {
		covered := false
		for _, r := range recs {
			if r.UID == cf.UID && r.Kind == cf.Kind && r.Delete == cf.Delete {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, cf)
		}
	}
	return out
}

// syncConflictRecordRow draws one persisted conflict: clicking it expands the
// same diff and actions the sidebar shows.
func (a *app) syncConflictRecordRow(col *collection, rec conflictRecord, t *ui.Theme) {
	open := a.syncConflictOpen == conflictCopyKey(col, rec)
	ui.Column().Style(s.Gap(4)).Children(func() {
		accent := t.Danger
		if rec.FromPull || rec.Delete {
			accent = t.Warning
		}
		// TODO(mygo 1.0): .Border(accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.ButtonBase().Label(T("冲突副本 ")+rec.Name).
			Style(s.Width(s.Fill), s.Height(34), s.Padding(0, 6), s.Radius(5), s.Gap(6), s.Justify(s.Start), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.45)))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if open {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(s.Background(accent.Alpha(0.14)))
		} else if false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(s.Background(accent.Alpha(0.10)))
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(s.Background(accent.Alpha(0.06)))
		}
		row.Children(func() {
			if rec.FromPull {
				a.syncPendingDeleteBadge(1, t)
			} else {
				a.syncIssueBadge(1, t)
			}
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(rec.Name).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(t.Text), s.SingleLine(true)).Tooltip(rec.Reason)
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(conflictSubtitle(rec)).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.SingleLine(true))
			})
		})
		// TODO(mygo 1.0): this handler changes a.syncConflictOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			if open {
				a.syncConflictOpen = ""
			} else {
				a.syncConflictOpen = conflictCopyKey(col, rec)
			}
			// The row's detail opens under it: the panel is rebuilt for it.
			a.syncUIBump()
		})
		if open {
			a.syncConflictCopyDetail(col, rec, t)
		}
	})
}

// syncLiveConflictRow draws a run-only conflict. Delete conflicts keep their
// two actions; everything else points at the panel that owns it.
func (a *app) syncLiveConflictRow(col *collection, i int, cf syncConflict, t *ui.Theme) {
	open := a.syncConflictOpen == conflictKeyFor(col, cf)
	ui.Column().Style(s.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .Border(t.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(t.Danger.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Height(30), s.Padding(0, 6), s.Radius(5), s.BorderWidth(1), s.BorderColor(t.Danger.Alpha(0.35)), s.Background(t.Danger.Alpha(0.05))).Children(func() {
			a.syncIssueBadge(1, t)
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(syncConflictKind(cf.Kind)).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cf.Name).Style(s.FontSize(11.5), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(cf.Reason)
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(syncConflictSide(cf)).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.NoShrink(true))
			if cf.Kind == syncing.TypeAPI || cf.Kind == syncing.TypeDoc {
				if _, isDelete := a.pendingDeleteOf(col, cf.UID); isDelete {
					// A delete conflict resolves to "delete it anyway" or "drop
					// the intent": there is no local file left to rewrite.
					controlButton(T("用我的"), Tf("%s 用我的", cf.Name)).OnClick(func() {
						a.confirmPendingDelete(col, cf)
					})
					controlButton(T("用服务端"), Tf("%s 用服务端", cf.Name)).OnClick(func() {
						a.revokePendingDelete(col, cf)
					})
				} else {
					// TODO(mygo 1.0): this handler changes a.syncConflictOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					controlButton(T("差异"), Tf("%s 看差异", cf.Name)).OnClick(func() {
						if rec, ok := a.conflictRecForLive(col, cf); ok {
							a.openConflictRecord(col, rec)
						} else if open {
							a.syncConflictOpen = ""
						} else {
							a.syncConflictOpen = conflictKeyFor(col, cf)
						}
						a.syncUIBump()
					})
					controlButton(T("用我的"), Tf("%s 用我的", cf.Name)).OnClick(func() {
						a.useLocalConflict(col, i)
					})
					controlButton(T("用服务端"), Tf("%s 用服务端", cf.Name)).OnClick(func() {
						a.useServerConflict(col, i)
					})
				}
			} else {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("在对应面板核对后重新同步")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.NoShrink(true))
			}
		})
		if open {
			a.syncConflictDiff(cf, t)
		}
	})
}

// syncConflictDiff draws the two versions line by line, capped so the actions
// do not scroll out of reach.
func (a *app) syncConflictDiff(cf syncConflict, t *ui.Theme) {
	lines := lineDiff(cf.Local, cf.Server)
	capped := len(lines) > diffLineCount
	if capped {
		lines = lines[:diffLineCount]
	}
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(t.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(0), s.Padding(4, 6), s.Background(t.Surface), s.Radius(t.Radius)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, l := range lines {
			color := t.TextMuted
			text := "  " + l.Text
			switch l.Kind {
			case diffDel:
				color, text = t.Danger, "- "+l.Text
			case diffAdd:
				color, text = t.Success, "+ "+l.Text
			}
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(color), s.SingleLine(true)).Selectable()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if capped {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(T("差异较长，仅显示前 %d 行"), diffLineCount).Style(s.FontSize(10), s.TextColor(t.TextMuted))
		}
		if cf.Copy != "" {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(T("另一版本存于 %s"), cf.Copy).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.SingleLine(true)).Tooltip(cf.Copy)
		}
	})
}

// conflictKey identifies the open memory row across frames.
func conflictKey(cf syncConflict) string { return cf.Kind + ":" + cf.UID }

// conflictKeyFor scopes the open-row key by collection so two collections
// cannot open each other's conflict diff.
func conflictKeyFor(col *collection, cf syncConflict) string {
	return mockRootKey(col) + "|" + conflictKey(cf)
}

// syncConflictKind is the short label the row starts with.
func syncConflictKind(kind string) string {
	switch kind {
	case syncing.TypeAPI:
		return T("接口")
	case syncing.TypeDoc:
		return T("文档")
	case syncing.TypeGroup:
		return T("分组")
	case syncing.TypeExample:
		return T("示例")
	case syncing.TypeVariable:
		return T("变量")
	case syncing.TypeVarEnv:
		return T("环境")
	default:
		return kind
	}
}

// syncConflictSide says which copy is now where: a pull kept the local file, a
// push had the local one refused.
func syncConflictSide(cf syncConflict) string {
	if cf.FromPull {
		return T("保留本地")
	}
	return T("服务端为准")
}

// conflictAt is the item behind a live row, with the list's current length
// checked.
func (a *app) conflictAt(col *collection, i int) (syncConflict, bool) {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return syncConflict{}, false
	}
	list := rep.ConflictsDetail
	if i < 0 || i >= len(list) {
		return syncConflict{}, false
	}
	return list[i], true
}

// dropConflict removes a live row once it is resolved, keeping the counts in
// step with the list the panel draws.
func (a *app) dropConflict(col *collection, i int) {
	rep, ok := a.collectionSyncReport(col)
	if !ok || i < 0 || i >= len(rep.ConflictsDetail) {
		return
	}
	cf := rep.ConflictsDetail[i]
	list := make([]syncConflict, 0, len(rep.ConflictsDetail)-1)
	list = append(list, rep.ConflictsDetail[:i]...)
	list = append(list, rep.ConflictsDetail[i+1:]...)
	rep.ConflictsDetail = list
	if cf.FromPull {
		if rep.Kept > 0 {
			rep.Kept--
		}
	} else if rep.Conflicts > 0 {
		rep.Conflicts--
	}
	a.setCollectionSyncReport(mockRootKey(col), rep)
	a.syncStateMu.Lock()
	if a.lastSyncReport != nil && a.lastSyncReportKey == mockRootKey(col) {
		*a.lastSyncReport = rep
	}
	a.syncStateMu.Unlock()
	if a.syncConflictOpen == conflictKeyFor(col, cf) {
		a.syncConflictOpen = ""
	}
	a.closeConflictTabs(col.Dir, cf.UID, cf.RecordID)
}

// useLocalConflict resolves a live conflict row by pushing this device's
// version over the server's with base_rev 0. When the item has a persisted
// record, that record is the single source of truth and handles it instead.
func (a *app) useLocalConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
	}
	if rec, ok := a.conflictRecForLive(col, cf); ok {
		a.useLocalConflictRecord(col, rec)
		return
	}
	a.useLocalConflictLive(col, i, cf)
}

func (a *app) useLocalConflictLive(col *collection, i int, cf syncConflict) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	op, key, hash, err := a.conflictLocalOp(col, cf)
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	b := col.Binding
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: []syncing.Op{op}})
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	for _, res := range resp.Results {
		if res.OpID != op.OpID {
			continue
		}
		switch res.Status {
		case syncing.StatusOK:
			if b.Pushed == nil {
				b.Pushed = map[string]string{}
			}
			if b.Revs == nil {
				b.Revs = map[string]int64{}
			}
			b.Pushed[key] = hash
			if res.ItemRev > 0 {
				b.Revs[cf.UID] = res.ItemRev
			}
			if err := a.setSyncBinding(col, b); err != nil {
				a.setStatus(T("保存绑定失败：")+err.Error(), true)
				return
			}
			a.markConflictResolvedByRecord(col, cf, "local")
			if j := a.indexOfConflict(col, cf.UID); j >= 0 {
				a.dropConflict(col, j)
			}
			a.setStatus(T("已用本地版本覆盖服务端"), false)
		default:
			a.setStatus(T("推送被拒绝：")+res.Reason, true)
		}
	}
}

// useServerConflict resolves a live conflict row by writing the server's
// version into the local file. A persisted record handles it instead.
func (a *app) useServerConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
	}
	if rec, ok := a.conflictRecForLive(col, cf); ok {
		a.useServerConflictRecord(col, rec)
		return
	}
	a.useServerConflictLive(col, i, cf)
}

func (a *app) useServerConflictLive(col *collection, i int, cf syncConflict) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	if cf.Kind != syncing.TypeAPI && cf.Kind != syncing.TypeDoc {
		a.setStatus(T("该类型请在对应面板核对后重新同步"), true)
		return
	}
	b := col.Binding
	if err := a.backupLocalBeforeOverwrite(col, cf, bindingSourceID(&b)); err != nil {
		a.setStatus(T("备份本机版本失败，未覆盖：")+err.Error(), true)
		return
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	if cf.ServerRev > 0 {
		b.Revs[cf.UID] = cf.ServerRev
	}
	switch cf.Kind {
	case syncing.TypeAPI:
		r := findRequestByUID(col, cf.UID)
		if r == nil {
			a.setStatus(T("本地已找不到这条请求，请重新拉取"), true)
			return
		}
		if err := a.overwriteRequestFromPayload(col, r, cf.Payload); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return
		}
		b.Pushed[r.UID] = syncRequestHash(r)
	case syncing.TypeDoc:
		d := findDocByUID(col, cf.UID)
		if d == nil {
			a.setStatus(T("本地已找不到这篇文档，请重新拉取"), true)
			return
		}
		if err := a.overwriteDocFromPayload(col, d, cf.Payload); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return
		}
		b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUIDForPath(col, d.Folder))
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return
	}
	a.reloadCollectionQuiet(col)
	a.refreshAfterSync(col)
	a.markConflictResolvedByRecord(col, cf, "server")
	if j := a.indexOfConflict(col, cf.UID); j >= 0 {
		a.dropConflict(col, j)
	}
	a.setStatus(T("已采用服务端版本"), false)
}

// conflictLocalOp builds the push that overrides the server with the local
// copy, with the key and hash the binding records on success.
func (a *app) conflictLocalOp(col *collection, cf syncConflict) (syncing.Op, string, string, error) {
	switch cf.Kind {
	case syncing.TypeAPI:
		r := findRequestByUID(col, cf.UID)
		if r == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这条请求，请重新拉取"))
		}
		payload, err := syncPayloadFor(col, r)
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		hash := syncRequestHash(r)
		return syncing.Op{
			OpID: syncOpID("api", r.UID, hash), Op: syncing.OpUpsert, Type: syncing.TypeAPI, UID: r.UID,
			BaseRev: 0, Payload: payload,
		}, r.UID, hash, nil
	case syncing.TypeDoc:
		d := findDocByUID(col, cf.UID)
		if d == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这篇文档，请重新拉取"))
		}
		folderUID := folderUIDForPath(col, d.Folder)
		p, err := json.Marshal(syncing.Payload{Title: d.Name, Name: d.Name, Content: d.Content, DocSeq: d.Seq, GroupUID: folderUID})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		hash := syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
		return syncing.Op{
			OpID: syncOpID("doc", d.ID, hash), Op: syncing.OpUpsert, Type: syncing.TypeDoc, UID: d.ID,
			BaseRev: 0, Payload: p,
		}, "doc:" + d.ID, hash, nil
	}
	return syncing.Op{}, "", "", errText(T("该类型不能单独推送"))
}

// errText is errors.New for a translated message, kept short at the call sites.
func errText(msg string) error { return errors.New(msg) }
