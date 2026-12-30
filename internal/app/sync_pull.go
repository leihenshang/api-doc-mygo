package app

// 拉取：先按游标取增量，服务端报缺口或游标超前时退回全量快照。落地细节在
// sync_payload_apply.go，冲突保护在 sync_payload_apply.go 与 sync_conflict.go。

import (
	"context"

	"api-doc-mygo/internal/syncing"
)

// pullChanges applies changes since the stored cursor, falling back to a full
// snapshot when the server reports a gap (history trimmed) or when the local
// cursor is ahead of the server (project recreated).
const (
	maxChangePages   = 200
	maxSnapshotPages = 500
)

func (a *app) pullChanges(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	state, err := cl.State(b.ProjectID)
	if err != nil {
		return err
	}
	if b.Cursor > state.Cursor {
		// The server went back in time (project restored/rebuilt). A full pull
		// is the only way to converge.
		b.Cursor = 0
		rep.Gap = true
	} else if state.Cursor <= b.Cursor {
		// No new change rows: still ask once for the server-attached items
		// (project defaults are not a change_log row and ride along with every
		// changes reply). Without this a web-side defaults edit only reached a
		// client when some unrelated change happened.
		if ch, err := cl.Changes(b.ProjectID, b.Cursor, 200); err == nil {
			a.onMain(func() {
				for _, it := range ch.Items {
					if it.Type != syncing.TypeDefaults {
						continue
					}
					rep.Pulled++
					if err := a.applySyncItem(col, it, rep, b); err != nil {
						rep.Errors = append(rep.Errors, err.Error())
						rep.pullIncomplete = true
					}
				}
			})
			if len(rep.Errors) == 0 && rep.Pulled == 0 {
				return nil
			}
			a.reloadCollectionQuiet(col)
		}
		return nil
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	for page := 0; page < maxChangePages; page++ {
		ch, err := cl.Changes(b.ProjectID, b.Cursor, 200)
		if err != nil {
			return err
		}
		if ch.Gap || b.Cursor == 0 && ch.HasMore && len(ch.Items) == 0 {
			rep.Gap = true
			if err := a.pullSnapshot(col, cl, b, rep); err != nil {
				return err
			}
			return nil
		}
		pageFailed := false
		// Network stays on the background goroutine; applying a page mutates
		// the in-memory tree (env vars, scoped variables, request/doc fields)
		// the UI renders, so it runs on the main thread.
		a.onMain(func() {
			for _, it := range ch.Items {
				rep.Pulled++
				if err := a.applySyncItem(col, it, rep, b); err != nil {
					rep.Errors = append(rep.Errors, err.Error())
					pageFailed = true
					rep.pullIncomplete = true
					continue
				}
				// Keep the revision the server reported: push sends it back as
				// base_rev, and without it a single conflict would make every later
				// push of this item conflict again for good.
				if it.ItemRev > 0 && it.Op != syncing.OpDelete && !it.Deleted {
					b.Revs[it.UID] = it.ItemRev
				}
			}
			if !a.flushDeferredScopeSaves(col, rep) {
				pageFailed = true
				rep.pullIncomplete = true
			}
		})
		if pageFailed {
			// The page was not applied completely; keep the cursor at its
			// start so the next run retries this page (already applied items
			// are skipped as unchanged).
			break
		}
		if ch.Cursor > b.Cursor {
			b.Cursor = ch.Cursor
		}
		if !ch.HasMore {
			break
		}
		if page == maxChangePages-1 {
			rep.pullIncomplete = true
			rep.Errors = append(rep.Errors, T("同步没做完：服务端改动超过 200 页，已保留当前进度"))
		}
	}
	a.reloadCollectionQuiet(col)
	// A pulled document may reference pictures this machine never saw; fetching
	// them here is what makes the document readable offline afterwards.
	a.syncDocAssetsForPull(context.Background(), cl, col, rep)
	return nil
}

// pullSnapshot walks the full snapshot and applies every item. Local entries
// the snapshot no longer lists are left alone: deleting them automatically is
// how a partial snapshot would wipe a user's work.
func (a *app) pullSnapshot(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	offset := 0
	var lastCursor int64
	for page := 0; page < maxSnapshotPages; page++ {
		sn, err := cl.Snapshot(b.ProjectID, offset, 200)
		if err != nil {
			return err
		}
		pageFailed := false
		a.onMain(func() {
			for _, it := range sn.Items {
				rep.Pulled++
				if err := a.applySyncItem(col, it, rep, b); err != nil {
					rep.Errors = append(rep.Errors, err.Error())
					pageFailed = true
					rep.pullIncomplete = true
					continue
				}
				if it.ItemRev > 0 && it.Op != syncing.OpDelete && !it.Deleted {
					b.Revs[it.UID] = it.ItemRev
				}
			}
			if !a.flushDeferredScopeSaves(col, rep) {
				pageFailed = true
				rep.pullIncomplete = true
			}
		})
		if pageFailed {
			// Do not advance the cursor on an incomplete full snapshot: the
			// next run must rebuild it instead of believing it is up to date.
			break
		}
		offset += len(sn.Items)
		if sn.Cursor > lastCursor {
			lastCursor = sn.Cursor
		}
		if !sn.HasMore || len(sn.Items) == 0 {
			if lastCursor > b.Cursor {
				b.Cursor = lastCursor
			}
			break
		}
		if page == maxSnapshotPages-1 {
			rep.pullIncomplete = true
			rep.Errors = append(rep.Errors, T("同步没做完：服务端全量数据超过 500 页，已保留当前进度"))
		}
	}
	a.reloadCollectionQuiet(col)
	a.syncDocAssetsForPull(context.Background(), cl, col, rep)
	return nil
}
