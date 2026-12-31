package app

import "api-doc-mygo/internal/syncing"

// “保留本地待选边”提示：拉取时发现本机有未推送修改，会保留本机并把服务端
// 版本另存进 .conflicts/（记录 FromPull=true）。这类冲突不是普通的推送冲突，
// 它表示“还没选边”。侧栏集合块和同步面板都单独给出醒目提示，避免用户以为
// 冲突已消失。

// keptLocalConflictCount counts unresolved conflicts whose local version won a
// pull (FromPull) and therefore still need the user to pick a side.
func (a *app) keptLocalConflictCount(col *collection) int {
	if col == nil {
		return 0
	}
	recs, err := loadConflictRecords(col)
	if err != nil {
		recs = nil
	}
	n := 0
	seen := map[string]bool{}
	for _, r := range recs {
		if r.FromPull {
			n++
			seen[r.Kind+":"+r.UID] = true
		}
	}
	for _, cf := range a.unpersistedConflicts(col, recs) {
		key := cf.Kind + ":" + cf.UID
		if cf.FromPull && !seen[key] {
			n++
			seen[key] = true
		}
	}
	return n
}

// conflictSubtitle is the second line of a conflict row. Kept-local conflicts
// say so explicitly instead of reading like an ordinary push conflict whose
// choice was already made.
func conflictSubtitle(rec conflictRecord) string {
	if rec.ServerDeleted {
		return syncConflictKind(rec.Kind) + " · " + T("服务器已删除 · 本地有修改")
	}
	if rec.Delete {
		return syncConflictKind(rec.Kind) + " · " + T("删除冲突 · 等待选边")
	}
	if rec.Kind != syncing.TypeAPI && rec.Kind != syncing.TypeDoc {
		return syncConflictKind(rec.Kind) + " · " + T("需在对应面板核对")
	}
	if rec.FromPull {
		return syncConflictKind(rec.Kind) + " · " + T("保留本地 · 等待选边")
	}
	return syncConflictKind(rec.Kind) + " · " + conflictCopySide(rec)
}
