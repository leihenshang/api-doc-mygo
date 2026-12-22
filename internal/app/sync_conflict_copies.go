package app

import (
	"fmt"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// 冲突副本列表：同步侧栏按集合列出 .conflicts/ 里未解决的冲突，点开看两版
// 差异，并就地选边或标为已处理。跨轮、跨重启都能看到，不依赖内存里只留
// 一轮的冲突清单。

// syncConflictCopiesKey is the per-collection expansion key of the copy list.
func syncConflictCopiesKey(col *collection) string {
	return "conflictcopies:" + mockRootKey(col)
}

// conflictCopyKey identifies one row across frames: collection + record id.
func conflictCopyKey(col *collection, rec conflictRecord) string {
	return mockRootKey(col) + "|" + rec.ID
}

// conflictCopyEntry is one row of the sidebar list: the persisted record plus
// the copies as they are now.
type conflictCopyEntry struct {
	rec conflictRecord
}

// conflictCopyEntries reads the collection's unresolved conflict records. A
// read failure is returned so the sidebar can say so instead of drawing an
// empty list.
func (a *app) conflictCopyEntries(col *collection) ([]conflictCopyEntry, error) {
	recs, err := loadConflictRecords(col)
	if err != nil {
		return nil, err
	}
	out := make([]conflictCopyEntry, 0, len(recs))
	for _, r := range recs {
		out = append(out, conflictCopyEntry{rec: r})
	}
	return out, nil
}

// syncConflictCopies draws the per-collection conflict copy section in the
// sync sidebar: first the disk records, then the run-only conflicts. Both use
// the same roomy row with a danger badge so a conflict stays visible instead
// of reading as small muted text.
func (a *app) syncConflictCopies(c *ui.Context, col *collection, t *ui.Theme) {
	entries, err := a.conflictCopyEntries(col)
	if err != nil {
		ui.Text(c, T("冲突副本读取失败")).FontSize(11).TextColor(t.Danger).SingleLine().
			Tooltip(err.Error())
		return
	}
	live := a.unpersistedConflicts(col, conflictRecordsOf(entries))
	n := len(entries) + len(live)
	cleanable := a.cleanableConflictCount(col)
	if n == 0 && cleanable == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if n > 0 {
			ui.Text(c, T("冲突")).FontSize(11).FontWeight(600).TextColor(t.Danger).Shrink(0)
			a.syncIssueBadge(c, n, t)
		} else {
			ui.Text(c, T("可清理已处理副本")).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		}
		if cleanable > 0 {
			ui.Spacer(c).Grow(1)
			a.syncConflictCleanupButton(c, col, "sidebar", t)
		}
	})
	for _, e := range entries {
		a.syncConflictCopyRow(c, col, e.rec, t)
	}
	for i, cf := range live {
		a.syncLiveConflictRow(c, col, i, cf, t)
	}
}

func conflictRecordsOf(entries []conflictCopyEntry) []conflictRecord {
	out := make([]conflictRecord, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.rec)
	}
	return out
}

func (a *app) syncConflictCopyRow(c *ui.Context, col *collection, rec conflictRecord, t *ui.Theme) {
	// Clicking a sidebar conflict row opens the detail tab on the right; the
	// sidebar itself never expands into an inline diff. Kept-local conflicts use
	// warning colors so a pending choice stands apart from a push conflict.
	accent := t.Danger
	if rec.FromPull || rec.Delete {
		accent = t.Warning
	}
	row := ui.ButtonBase(c).Label(T("冲突副本 ")+rec.Name).
		FillWidth().Height(34).Padding(0, 6).Radius(5).Gap(6).Justify(ui.Start).
		Border(1, accent.Alpha(0.45))
	if row.Hovered() {
		row.Background(accent.Alpha(0.12))
	} else {
		row.Background(accent.Alpha(0.06))
	}
	row.Children(func() {
		if rec.FromPull {
			a.syncPendingDeleteBadge(c, 1, t)
		} else {
			a.syncIssueBadge(c, 1, t)
		}
		ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, rec.Name).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine().
				Tooltip(rec.Reason)
			ui.Text(c, conflictSubtitle(rec)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		})
	})
	if row.Clicked() {
		if rec.Delete || (rec.Kind != syncing.TypeAPI && rec.Kind != syncing.TypeDoc) {
			// Delete and non-file conflicts have no diff tab; open the sync
			// settings where their reason and actions live.
			a.openSyncDialog(col.Dir)
			return
		}
		a.openConflictRecord(col, rec)
	}
}

// conflictCopySide names where the conflict came from.
func conflictCopySide(rec conflictRecord) string {
	if rec.FromPull {
		return T("来自拉取")
	}
	return T("来自推送")
}

// syncConflictCopyDetail shows the diff and actions for one record. Delete
// conflicts resolve to force-delete / revoke / cancel intent; types this build
// cannot rewrite item by item only explain where to reconcile them.
func (a *app) syncConflictCopyDetail(c *ui.Context, col *collection, rec conflictRecord, t *ui.Theme) {
	cf := rec.toSyncConflict()
	canWrite := col.Binding.IsBound() && !col.Binding.IsReadOnly() && !a.syncIsRunning(col)
	ui.Column(c).Gap(4).Padding(4, 6).Background(t.Surface).Radius(t.Radius).Children(func() {
		if rec.Delete {
			if rec.Reason != "" {
				ui.Text(c, rec.Reason).FontSize(10).TextColor(t.TextMuted).SingleLine().Tooltip(rec.Reason)
			}
			ui.Text(c, T("删除冲突：本机已删除，服务器上的条目在删除前已变化；用我的强制删除，用服务端撤销删除并取回服务器版本。")).
				FontSize(10).TextColor(t.Warning)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				if controlButton(c, T("用我的"), Tf("%s 用我的", rec.Name)).Disabled(!canWrite).Clicked() && canWrite {
					a.confirmPendingDelete(col, cf)
				}
				if controlButton(c, T("用服务端"), Tf("%s 用服务端", rec.Name)).Disabled(!canWrite).Clicked() && canWrite {
					a.revokePendingDelete(col, cf)
				}
				if p, ok := a.pendingDeleteOf(col, rec.UID); ok {
					if controlButton(c, T("取消待删"), Tf("取消待删：%s", rec.Name)).Clicked() {
						a.cancelPendingDelete(col, p)
					}
				}
			})
			return
		}
		if rec.Kind != syncing.TypeAPI && rec.Kind != syncing.TypeDoc {
			if rec.Reason != "" {
				ui.Text(c, rec.Reason).FontSize(10).TextColor(t.TextMuted).SingleLine().Tooltip(rec.Reason)
			}
			ui.Text(c, T("该类型冲突不能逐条写回，请在对应面板核对后重新同步。")).
				FontSize(10).TextColor(t.TextMuted)
		} else {
			a.syncConflictDiff(c, cf, t)
			if rec.Reason != "" {
				ui.Text(c, rec.Reason).FontSize(10).TextColor(t.TextMuted).SingleLine().Tooltip(rec.Reason)
			}
			if rec.FromPull {
				ui.Text(c, T("拉取保留了本机版本；请选择「用我的」或「用服务端」完成选边")).
					FontSize(10).TextColor(t.Warning).SingleLine()
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				if controlButton(c, T("查看差异"), Tf("%s 查看差异", rec.Name)).Clicked() {
					a.openConflictRecord(col, rec)
				}
				if controlButton(c, T("用我的"), Tf("%s 用我的", rec.Name)).Disabled(!canWrite).Clicked() && canWrite {
					a.useLocalConflictRecord(col, rec)
				}
				if controlButton(c, T("用服务端"), Tf("%s 用服务端", rec.Name)).Disabled(!canWrite).Clicked() && canWrite {
					a.useServerConflictRecord(col, rec)
				}
			})
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if controlButton(c, T("标为已处理"), Tf("%s 标为已处理", rec.Name)).Clicked() {
				a.markConflictCopyHandled(col, rec)
			}
		})
	})
}

// markConflictCopyHandled hides a record from the list without touching the
// files on disk: the copy stays for rollback.
func (a *app) markConflictCopyHandled(col *collection, rec conflictRecord) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	dir := rec.dir
	if dir == "" {
		dir = conflictSourceDir(col, rec.SourceID)
	}
	if err := markConflictResolved(dir, rec.ID, "handled", rec.UID); err != nil {
		a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
		return
	}
	if a.syncConflictOpen == conflictCopyKey(col, rec) {
		a.syncConflictOpen = ""
	}
	if i, ok := a.conflictCopyMatch(col, rec); ok {
		a.dropConflict(col, i)
	}
	a.closeConflictTabs(col.Dir, rec.UID, rec.ID)
	a.setStatus(T("已标为已处理"), false)
}

// conflictCopyMatch returns the in-memory conflict row for a persisted record
// when the current run still has it, so the live report and the sidebar act
// on the same item.
func (a *app) conflictCopyMatch(col *collection, rec conflictRecord) (int, bool) {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return -1, false
	}
	for i, cf := range rep.ConflictsDetail {
		if cf.UID == rec.UID && cf.Kind == rec.Kind && cf.Delete == rec.Delete {
			return i, true
		}
	}
	return -1, false
}

// useLocalConflictRecord pushes the local version for a persisted record. The
// resolved state is recorded on disk, then any matching live row is dropped so
// the sync panel and the sidebar drop together.
func (a *app) useLocalConflictRecord(col *collection, rec conflictRecord) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	cf := rec.toSyncConflict()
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
	// Remember which server version this push is about to replace, so the
	// overwrite can be undone from the sync sidebar afterwards.
	prev := a.capturePreOverwrite(col, cf)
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
		if res.Status != syncing.StatusOK {
			a.setStatus(T("推送被拒绝：")+res.Reason, true)
			return
		}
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
		if dir := conflictRecordDir(col, rec); dir != "" {
			if err := markConflictResolved(dir, rec.ID, "local", rec.UID); err != nil {
				a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
			}
		}
		switch cf.Kind {
		case syncing.TypeAPI:
			if r := findRequestByUID(col, cf.UID); r != nil {
				a.saveRequestBaseline(col, bindingSourceID(&col.Binding), r)
			}
		case syncing.TypeDoc:
			if d := findDocByUID(col, cf.UID); d != nil {
				a.saveDocBaseline(col, bindingSourceID(&col.Binding), d)
			}
		}
		if i, ok := a.conflictCopyMatch(col, rec); ok {
			a.dropConflict(col, i)
		}
		a.closeConflictTabs(col.Dir, rec.UID, rec.ID)
		a.noteOverwrite(col, cf, prev, res.ItemRev, cf.Payload)
		a.setStatus(T("已用本地版本覆盖服务端"), false)
	}
}

// pushConflictLocal pushes the current local version of a conflicted item
// with the given base revision. Saving a merge uses the revision the server
// reported when the conflict was recorded, so a newer server edit still wins
// with a fresh conflict instead of being overwritten.
func (a *app) pushConflictLocal(col *collection, cf syncConflict, baseRev int64) (itemRev int64, key, hash string, err error) {
	op, key, hash, err := a.conflictLocalOp(col, cf)
	if err != nil {
		return 0, "", "", err
	}
	if baseRev <= 0 {
		baseRev = col.Binding.Revs[cf.UID]
	}
	op.BaseRev = baseRev
	cl, err := a.syncClientFor(col)
	if err != nil {
		return 0, "", "", err
	}
	prev := a.capturePreOverwrite(col, cf)
	resp, err := cl.Push(&syncing.PushReq{ProjectID: col.Binding.ProjectID, Ops: []syncing.Op{op}})
	if err != nil {
		return 0, "", "", err
	}
	for _, res := range resp.Results {
		if res.OpID != op.OpID {
			continue
		}
		switch res.Status {
		case syncing.StatusOK:
			if resp.Cursor > col.Binding.Cursor {
				col.Binding.Cursor = resp.Cursor
			}
			a.noteOverwrite(col, cf, prev, res.ItemRev, cf.Payload)
			return res.ItemRev, key, hash, nil
		case syncing.StatusConflict:
			return 0, "", "", errText(T("服务器内容又有更新，请重新同步后再合并"))
		default:
			return 0, "", "", errText(T("推送被拒绝：") + res.Reason)
		}
	}
	return 0, "", "", errText(T("服务器没有返回推送结果"))
}

// useServerConflictRecord writes the server version for a persisted record,
// backing up the current local file first.
func (a *app) useServerConflictRecord(col *collection, rec conflictRecord) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	cf := rec.toSyncConflict()
	if err := a.backupLocalBeforeOverwrite(col, cf, bindingSourceID(&col.Binding)); err != nil {
		a.setStatus(T("备份本机版本失败，未覆盖：")+err.Error(), true)
		return
	}
	b := col.Binding
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	if rec.ServerRev > 0 {
		b.Revs[cf.UID] = rec.ServerRev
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
		b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, fmt.Sprintf("%d", d.Seq), d.Name, folderUIDForPath(col, d.Folder))
	default:
		a.setStatus(T("该类型请在对应面板核对后重新同步"), true)
		return
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return
	}
	a.reloadCollectionQuiet(col)
	a.refreshAfterSync(col)
	if i, ok := a.conflictCopyMatch(col, rec); ok {
		a.dropConflict(col, i)
	}
	a.saveBaseline(col, bindingSourceID(&col.Binding), baselineSnapshot{
		Kind: cf.Kind, UID: cf.UID, Name: cf.Name, Payload: cf.Payload, SavedAt: time.Now(),
	})
	if dir := conflictRecordDir(col, rec); dir != "" {
		if err := markConflictResolved(dir, rec.ID, "server", rec.UID); err != nil {
			a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
		}
	}
	a.closeConflictTabs(col.Dir, rec.UID, rec.ID)
	a.setStatus(T("已采用服务端版本"), false)
}
