package app

// 待删清单（.sync-deletes.json）：本机明确删除的接口 / 文档 / 环境 / 变量 / 空分组，在下一次同步时
// 通知服务器；全局变量在本机 globals.yml 中被移除时也会转为待删。只在用户真的删除时记录，不靠「目录里没有这个文件」推断——
// 新设备、解析失败、只拿到一部分数据都会表现为「文件不在」，误判会删掉别人的数据。
//
// 记录先落盘、再移文件；服务器确认前不清记录。规则见
// doc/api-doc-mygo设计文档/同步与冲突处理-实现细节.md §14。

import (
	"strings"
	"time"

	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/syncing"
)

type (
	syncDeletes   = model.SyncDeletes
	pendingDelete = model.PendingDelete
)

var (
	loadSyncDeletes  = storeLoadSyncDeletes
	saveSyncDeletes  = storeSaveSyncDeletes
	clearSyncDeletes = storeClearSyncDeletes
)

// recordPendingDelete writes a deletion intent for one synced entity (api, doc,
// empty group, environment, environment/global variable). It is called before
// the local data leaves disk: if the write fails the caller must not remove it,
// or the deletion would never reach the server.
//
// Only bound, non-read-only roots with a server uid record anything. A local
// item that was never synced has no server object to delete, and a read-only
// binding must never send writes.
func (a *app) recordPendingDelete(col *collection, kind, uid, name string) error {
	if col == nil || col.Dir == "" || uid == "" {
		return nil
	}
	if !col.Binding.IsBound() || col.Binding.IsReadOnly() {
		return nil
	}
	list, err := loadSyncDeletes(col.Dir)
	if err != nil {
		return err
	}
	source := syncSourceID(col.Binding)
	if list.Source != "" && list.Source != source {
		// The list belongs to another project; rebinding clears it, so a stale
		// one is skipped rather than sent to the wrong project.
		return nil
	}
	list.Source = source
	// A repeated deletion of the same uid replaces the old row: the name may
	// have changed, and two rows would produce two identical delete ops.
	kept := list.Pending[:0]
	for _, p := range list.Pending {
		if p.UID == uid {
			continue
		}
		kept = append(kept, p)
	}
	list.Pending = append(kept, pendingDelete{UID: uid, Type: kind, Name: name, DeletedAt: time.Now()})
	return saveSyncDeletes(col.Dir, list)
}

// dropPendingDelete removes one intent, used after the server confirms the
// deletion and when the same item reappears locally (a restore from trash).
func (a *app) dropPendingDelete(col *collection, uid string) error {
	if col == nil || col.Dir == "" || uid == "" {
		return nil
	}
	list, err := loadSyncDeletes(col.Dir)
	if err != nil {
		return err
	}
	kept := make([]pendingDelete, 0, len(list.Pending))
	changed := false
	for _, p := range list.Pending {
		if p.UID == uid {
			changed = true
			continue
		}
		kept = append(kept, p)
	}
	if !changed {
		return nil
	}
	list.Pending = kept
	return saveSyncDeletes(col.Dir, list)
}

// pendingDeleteOf reports whether uid is already waiting for a server delete.
func (a *app) pendingDeleteOf(col *collection, uid string) (pendingDelete, bool) {
	if col == nil || col.Dir == "" || uid == "" {
		return pendingDelete{}, false
	}
	list, err := loadSyncDeletes(col.Dir)
	if err != nil {
		return pendingDelete{}, false
	}
	source := syncSourceID(col.Binding)
	if list.Source != "" && source != "" && list.Source != source {
		return pendingDelete{}, false
	}
	for _, p := range list.Pending {
		if p.UID == uid {
			return p, true
		}
	}
	return pendingDelete{}, false
}

// pendingDeletes returns the root's current intents, for the panel's count and
// the sidebar's list. A corrupt file reports nothing here: the push step is
// where the error must surface, not a panel that draws every frame.
func (a *app) pendingDeletes(col *collection) []pendingDelete {
	if col == nil || col.Dir == "" {
		return nil
	}
	list, err := loadSyncDeletes(col.Dir)
	if err != nil {
		return nil
	}
	source := syncSourceID(col.Binding)
	if list.Source != "" && source != "" && list.Source != source {
		return nil
	}
	return list.Pending
}

// reconcilePendingDeletes cancels intents whose item is back on disk: a restore
// from trash or a re-import means the user changed their mind, and pushing a
// delete would destroy the file they just brought back.
func (a *app) reconcilePendingDeletes(col *collection) {
	if col == nil || col.Dir == "" {
		return
	}
	list, err := loadSyncDeletes(col.Dir)
	if err != nil || len(list.Pending) == 0 {
		return
	}
	live := map[string]bool{}
	for _, r := range allRequests(col) {
		live[r.UID] = true
	}
	for _, d := range allDocs(col) {
		live[d.ID] = true
	}
	var walk func([]*folder)
	walk = func(folders []*folder) {
		for _, f := range folders {
			if f != nil && f.UID != "" {
				live[f.UID] = true
			}
			if f != nil {
				walk(f.Children)
			}
		}
	}
	walk(col.Folders)
	for _, env := range col.Envs {
		if env == nil {
			continue
		}
		if env.UID != "" {
			live[env.UID] = true
		}
		for _, v := range env.Vars {
			if env.UID != "" && v.Name != "" {
				live[env.UID+":"+v.Name] = true
			}
		}
	}
	for _, g := range col.Globals {
		if g.UID != "" {
			live[g.UID] = true
		}
	}
	kept := make([]pendingDelete, 0, len(list.Pending))
	changed := false
	for _, p := range list.Pending {
		if live[p.UID] {
			changed = true
			a.resolveDeleteConflictRecords(col, p.UID, "restored")
			continue
		}
		kept = append(kept, p)
	}
	if !changed {
		return
	}
	list.Pending = kept
	_ = saveSyncDeletes(col.Dir, list)
}

// recordMissingGlobalDeletes turns a tracked global variable that vanished
// from globals.yml into a pending delete intent. Globals are otherwise a
// read-only mirror; this is the only client-originated change propagated back
// (and the server accepts it from administrators only).
func (a *app) recordMissingGlobalDeletes(col *collection, b *syncBinding) {
	if col == nil || b == nil || !b.IsBound() || b.IsReadOnly() {
		return
	}
	presentUID := map[string]bool{}
	presentName := map[string]bool{}
	for _, g := range col.Globals {
		if g.UID != "" {
			presentUID[g.UID] = true
		}
		if g.Name != "" {
			presentName[g.Name] = true
		}
	}
	for key, name := range b.Pushed {
		uid, ok := strings.CutPrefix(key, "global:")
		if !ok || uid == "" {
			continue
		}
		if presentUID[uid] || (name != "" && presentName[name]) {
			continue
		}
		if _, pending := a.pendingDeleteOf(col, uid); pending {
			continue
		}
		if name == "" {
			name = T("全局变量")
		}
		_ = a.recordPendingDelete(col, syncing.TypeVariable, uid, name)
	}
}

// confirmPendingDelete forces a conflicted deletion through: the revision goes
// to 0, which is the server's "no baseline, overwrite" case, so the teammate's
// later edit loses and the item is removed.
func (a *app) confirmPendingDelete(col *collection, cf syncConflict) {
	defer a.syncUIBump()
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		a.setStatus(T("无法发送删除：")+err.Error(), true)
		return
	}
	b := col.Binding
	id := syncOpID(cf.Kind+"-del", cf.UID, syncing.OpDelete)
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: []syncing.Op{{
		OpID: id, Op: syncing.OpDelete, Type: cf.Kind, UID: cf.UID, BaseRev: 0,
	}}})
	if err != nil {
		a.setStatus(T("无法发送删除：")+err.Error(), true)
		return
	}
	for _, res := range resp.Results {
		if res.OpID != id {
			continue
		}
		if res.Status != syncing.StatusOK {
			a.setStatus(T("删除被拒绝：")+res.Reason, true)
			return
		}
		_ = a.dropPendingDelete(col, cf.UID)
		delete(b.Pushed, cf.UID)
		delete(b.Pushed, "doc:"+cf.UID)
		delete(b.Revs, cf.UID)
		if err := a.setSyncBinding(col, b); err != nil {
			a.setStatus(T("保存绑定失败：")+err.Error(), true)
			return
		}
		a.resolveDeleteConflictRecords(col, cf.UID, "local")
		a.dropConflict(col, a.indexOfConflict(col, cf.UID))
		a.setStatus(T("已从服务器删除"), false)
	}
}

// cancelPendingDelete drops one pending intent from the sidebar: the next sync
// will no longer delete the item from the server. It only changes local state:
// the file stays in the trash, nothing is sent, and a delete conflict for the
// same item is dropped with the intent.
func (a *app) cancelPendingDelete(col *collection, p pendingDelete) {
	defer a.syncUIBump()
	if col == nil || p.UID == "" {
		return
	}
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	if err := a.dropPendingDelete(col, p.UID); err != nil {
		a.setStatus(T("取消待删失败：")+err.Error(), true)
		return
	}
	if p.Type == syncing.TypeVariable && !strings.Contains(p.UID, ":") {
		// A global variable has no local delete action: dropping its tracked
		// marker lets the next pull restore the server value instead of
		// recording the deletion again immediately.
		b := col.Binding
		if b.Pushed != nil {
			delete(b.Pushed, "global:"+p.UID)
		}
		delete(b.Revs, p.UID)
		_ = a.setSyncBinding(col, b)
	}
	a.resolveDeleteConflictRecords(col, p.UID, "cancelled")
	for {
		idx := -1
		if rep, ok := a.collectionSyncReport(col); ok {
			for i, cf := range rep.ConflictsDetail {
				if cf.UID == p.UID && cf.Kind == p.Type {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			break
		}
		a.dropConflict(col, idx)
	}
	a.setStatus(T("已取消待删：")+p.Name, false)
}

// revokePendingDelete drops the deletion intent and pulls the server version
// back, which is what "use the server" means when the local file is already
// gone.
func (a *app) revokePendingDelete(col *collection, cf syncConflict) {
	defer a.syncUIBump()
	_ = a.dropPendingDelete(col, cf.UID)
	a.resolveDeleteConflictRecords(col, cf.UID, "server")
	a.dropConflict(col, a.indexOfConflict(col, cf.UID))
	a.startSync(col, true, false)
	a.setStatus(T("已撤销删除，正在取回服务端版本"), false)
}

// resolveDeleteConflictRecords marks persisted delete-conflict records for uid
// resolved, so a confirmed, revoked or cancelled deletion does not keep showing
// a stale row after a restart.
func (a *app) resolveDeleteConflictRecords(col *collection, uid, action string) {
	if col == nil || uid == "" {
		return
	}
	recs, err := loadConflictRecords(col)
	if err != nil {
		return
	}
	for _, r := range recs {
		if r.UID != uid || !r.Delete {
			continue
		}
		if dir := conflictRecordDir(col, r); dir != "" {
			if err := markConflictResolved(dir, r.ID, action, r.UID); err != nil {
				a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
			}
		}
		if i, ok := a.conflictCopyMatch(col, r); ok {
			a.dropConflict(col, i)
		}
		a.closeConflictTabs(col.Dir, r.UID, r.ID)
	}
}

// indexOfConflict finds a conflict row's index by uid; -1 when it is gone.
func (a *app) indexOfConflict(col *collection, uid string) int {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return -1
	}
	for i, cf := range rep.ConflictsDetail {
		if cf.UID == uid {
			return i
		}
	}
	return -1
}
