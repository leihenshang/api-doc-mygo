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
func (a *app) pullChanges(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	state, err := cl.State(b.ProjectID)
	if err != nil {
		return err
	}
	if state.Cursor <= b.Cursor && state.GlobalCursor <= b.GlobalCursor {
		return nil
	}
	if b.Cursor > state.Cursor {
		// The server went back in time (project restored/rebuilt). A full pull
		// is the only way to converge.
		b.Cursor = 0
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	for page := 0; page < 200; page++ {
		ch, err := cl.Changes(b.ProjectID, b.Cursor, 200)
		if err != nil {
			return err
		}
		if ch.Gap || b.Cursor == 0 && ch.HasMore && len(ch.Items) == 0 {
			rep.Gap = true
			return a.pullSnapshot(col, cl, b, rep)
		}
		for _, it := range ch.Items {
			rep.Pulled++
			if err := a.applySyncItem(col, it, rep, b); err != nil {
				rep.Errors = append(rep.Errors, err.Error())
			}
			// Keep the revision the server reported: push sends it back as
			// base_rev, and without it a single conflict would make every later
			// push of this item conflict again for good.
			if it.ItemRev > 0 {
				b.Revs[it.UID] = it.ItemRev
			}
		}
		if ch.Cursor > b.Cursor {
			b.Cursor = ch.Cursor
		}
		if !ch.HasMore {
			break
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
	for page := 0; page < 500; page++ {
		sn, err := cl.Snapshot(b.ProjectID, offset, 200)
		if err != nil {
			return err
		}
		for _, it := range sn.Items {
			rep.Pulled++
			if err := a.applySyncItem(col, it, rep, b); err != nil {
				rep.Errors = append(rep.Errors, err.Error())
			}
			if it.ItemRev > 0 {
				b.Revs[it.UID] = it.ItemRev
			}
		}
		offset += len(sn.Items)
		if sn.Cursor > b.Cursor {
			b.Cursor = sn.Cursor
		}
		if !sn.HasMore || len(sn.Items) == 0 {
			break
		}
	}
	a.reloadCollectionQuiet(col)
	a.syncDocAssetsForPull(context.Background(), cl, col, rep)
	return nil
}
