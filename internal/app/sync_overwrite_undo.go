package app

// 覆盖撤销：冲突里选「用我的」（或保存合并结果）会把服务端版本盖掉。覆盖成功
// 后记下被盖掉的服务器版本与当时的服务器 revision，之后可以一键把它恢复回
// 服务器（服务端 /api/v1/item/revision-restore），并把本地文件也写回那一版。
//
// 记录写在集合根的 .sync-undo.json：跨轮、跨重启都还在，和 .sync-deletes.json
// 一样是同步的簿记文件，不参与同步也不进导出。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"api-doc-mygo/internal/syncing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	overwriteUndoFile  = ".sync-undo.json"
	overwriteUndoLimit = 20
)

// overwriteUndo is one overwritten server version that can still be restored.
type overwriteUndo struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	UID      string `json:"uid"`
	Name     string `json:"name"`
	ServerID uint64 `json:"serverId,omitempty"`
	// PrevRev is the change-log id of the server version that was overwritten
	// (the sync protocol's item_rev); PrevSnapshot is that version's content
	// snapshot id, which is what revision-restore takes.
	PrevRev      int64  `json:"prevRev,omitempty"`
	PrevSnapshot uint64 `json:"prevSnapshotId,omitempty"`
	// NewRev is the change-log id our overwrite created.
	NewRev int64 `json:"newRev,omitempty"`
	// At is when the overwrite landed.
	At time.Time `json:"at"`
	// Payload is the server version we had at conflict time, kept so the undo
	// can also put the local file back to it.
	Payload syncing.Payload `json:"payload,omitempty"`
}

// overwriteUndoList is the on-disk shape, source-tagged like the delete list so
// rebinding to another project never applies a stale record.
type overwriteUndoList struct {
	Source  string          `json:"source,omitempty"`
	Entries []overwriteUndo `json:"entries,omitempty"`
}

var overwriteUndoSeq atomic.Uint64

func overwriteUndoID(cf syncConflict) string {
	sum := sha256.Sum256([]byte(cf.Kind + ":" + cf.UID))
	return cf.Kind + "-" + hex.EncodeToString(sum[:4]) + "-" + time.Now().Format("20060102-150405.000") +
		"-" + strconv.FormatUint(overwriteUndoSeq.Add(1), 10)
}

func overwriteUndoStorePath(col *collection) string {
	if col == nil || col.Dir == "" {
		return ""
	}
	return filepath.Join(col.Dir, overwriteUndoFile)
}

// loadOverwriteUndos reads the collection's undoable overwrites. A missing file
// is an empty list; a corrupt one is an error so the caller can report it
// rather than silently pretend nothing can be undone.
func loadOverwriteUndos(col *collection) ([]overwriteUndo, error) {
	path := overwriteUndoStorePath(col)
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var list overwriteUndoList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	source := syncSourceID(col.Binding)
	if list.Source != "" && source != "" && list.Source != source {
		// Leftover from another project: rebinding clears it, so a stale list
		// is not offered as an undo for this one.
		return nil, nil
	}
	return list.Entries, nil
}

func writeOverwriteUndos(col *collection, entries []overwriteUndo) error {
	path := overwriteUndoStorePath(col)
	if path == "" {
		return errors.New(T("集合没有目录"))
	}
	if len(entries) > overwriteUndoLimit {
		entries = entries[len(entries)-overwriteUndoLimit:]
	}
	list := overwriteUndoList{Source: syncSourceID(col.Binding), Entries: entries}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// recordOverwriteUndo appends one undoable overwrite. A repeated overwrite of
// the same item replaces the older record: only the newest server version can
// be restored in one step, and two rows would offer the same button twice.
func (a *app) recordOverwriteUndo(col *collection, entry overwriteUndo) error {
	if col == nil || col.Dir == "" || entry.UID == "" {
		return nil
	}
	if entry.ID == "" {
		entry.ID = strconv.FormatUint(overwriteUndoSeq.Add(1), 10)
	}
	kept, err := loadOverwriteUndos(col)
	if err != nil {
		kept = nil
	}
	out := make([]overwriteUndo, 0, len(kept)+1)
	for _, e := range kept {
		if e.Kind == entry.Kind && e.UID == entry.UID {
			continue
		}
		out = append(out, e)
	}
	out = append(out, entry)
	return writeOverwriteUndos(col, out)
}

// dropOverwriteUndo removes one record, by id when present and by kind/uid
// otherwise, so a restore that succeeded never offers the same undo twice.
func (a *app) dropOverwriteUndo(col *collection, entry overwriteUndo) error {
	kept, err := loadOverwriteUndos(col)
	if err != nil || len(kept) == 0 {
		return err
	}
	out := make([]overwriteUndo, 0, len(kept))
	changed := false
	for _, e := range kept {
		same := e.ID != "" && entry.ID != "" && e.ID == entry.ID
		if !same {
			same = e.Kind == entry.Kind && e.UID == entry.UID
		}
		if same {
			changed = true
			continue
		}
		out = append(out, e)
	}
	if !changed {
		return nil
	}
	return writeOverwriteUndos(col, out)
}

// preOverwrite is what the server had just before an overwrite: enough to name
// the snapshot an undo has to restore.
type preOverwrite struct {
	ServerID uint64
	Rev      int64
	Snapshot uint64
}

// capturePreOverwrite reads the overwritten item's newest server revision
// before the push replaces it. Every failure is swallowed on purpose: an
// overwrite the user asked for must never be blocked by the undo bookkeeping,
// and without the result the undo is simply not offered.
func (a *app) capturePreOverwrite(col *collection, cf syncConflict) *preOverwrite {
	if col == nil || !col.Binding.IsBound() || col.Binding.IsReadOnly() {
		return nil
	}
	if cf.Kind != syncing.TypeAPI && cf.Kind != syncing.TypeDoc {
		return nil
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		return nil
	}
	id, err := cl.FindItemID(cf.Kind, col.Binding.ProjectID, a.undoKeyword(col, cf.Kind, cf.UID, cf.Name), cf.UID)
	if err != nil {
		return nil
	}
	revs, err := cl.Revisions(cf.Kind, id)
	if err != nil || len(revs) == 0 {
		return &preOverwrite{ServerID: id}
	}
	return &preOverwrite{ServerID: id, Rev: revs[0].Revision, Snapshot: revs[0].ID}
}

// undoKeyword is the name the server most likely knows the item by: the local
// name when the item is still here, the conflict record's name otherwise. It is
// only the search keyword; the uid decides the match.
func (a *app) undoKeyword(col *collection, kind, uid, fallback string) string {
	switch kind {
	case syncing.TypeAPI:
		if r := findRequestByUID(col, uid); r != nil && strings.TrimSpace(r.Name) != "" {
			return r.Name
		}
	case syncing.TypeDoc:
		if d := findDocByUID(col, uid); d != nil && strings.TrimSpace(d.Name) != "" {
			return d.Name
		}
	}
	return strings.TrimSpace(fallback)
}

// payloadUsable reports whether a recorded server payload can be written into a
// local file: an all-empty payload would be a no-op at best.
func payloadUsable(p syncing.Payload) bool {
	return strings.TrimSpace(p.Name+p.Title+p.URL+p.Method+p.Extra+p.Content) != ""
}

// noteOverwrite records the undoable state of one successful overwrite. prev
// may be nil (the server history could not be read); the record is then still
// written when the payload is known, so the local side can be restored.
func (a *app) noteOverwrite(col *collection, cf syncConflict, prev *preOverwrite, newRev int64, overwritten syncing.Payload) {
	if col == nil || col.Dir == "" || cf.UID == "" {
		return
	}
	if cf.Kind != syncing.TypeAPI && cf.Kind != syncing.TypeDoc {
		return
	}
	entry := overwriteUndo{
		ID:      overwriteUndoID(cf),
		Kind:    cf.Kind,
		UID:     cf.UID,
		Name:    conflictName(cf.Name, cf.UID),
		NewRev:  newRev,
		At:      time.Now(),
		Payload: overwritten,
	}
	if prev != nil {
		entry.ServerID = prev.ServerID
		entry.PrevRev = prev.Rev
		entry.PrevSnapshot = prev.Snapshot
	}
	if entry.PrevRev == 0 && entry.PrevSnapshot == 0 && !payloadUsable(entry.Payload) {
		return
	}
	if err := a.recordOverwriteUndo(col, entry); err != nil {
		a.setStatus(T("覆盖记录未能保存：")+err.Error(), true)
	}
}

// pickUndoSnapshot returns the content-snapshot id that restores the version an
// overwrite replaced: the recorded snapshot, else the snapshot of the recorded
// revision, else the entry just older than the overwrite's own revision.
func pickUndoSnapshot(revs []syncing.Revision, entry overwriteUndo) uint64 {
	if entry.PrevSnapshot != 0 {
		for _, r := range revs {
			if r.ID == entry.PrevSnapshot {
				return r.ID
			}
		}
	}
	if entry.PrevRev != 0 {
		for _, r := range revs {
			if r.Revision == entry.PrevRev {
				return r.ID
			}
		}
	}
	for i, r := range revs {
		if entry.NewRev != 0 && r.Revision == entry.NewRev && i+1 < len(revs) {
			return revs[i+1].ID
		}
	}
	return 0
}

// undoOverwrite puts the server back to the version an overwrite replaced and
// writes that version into the local file again, so both sides match.
func (a *app) undoOverwrite(col *collection, entry overwriteUndo) {
	defer a.syncUIBump()
	if col == nil {
		return
	}
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	if !col.Binding.IsBound() || col.Binding.IsReadOnly() {
		a.setStatus(T("这个集合当前不可写，无法撤销覆盖"), true)
		return
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		a.setStatus(T("无法撤销覆盖：")+err.Error(), true)
		return
	}
	id := entry.ServerID
	if id == 0 {
		id, err = cl.FindItemID(entry.Kind, col.Binding.ProjectID,
			a.undoKeyword(col, entry.Kind, entry.UID, entry.Name), entry.UID)
		if err != nil {
			a.setStatus(T("无法撤销覆盖：")+err.Error(), true)
			return
		}
	}
	revs, err := cl.Revisions(entry.Kind, id)
	if err != nil {
		a.setStatus(T("无法撤销覆盖：")+err.Error(), true)
		return
	}
	snapID := pickUndoSnapshot(revs, entry)
	if snapID == 0 {
		a.setStatus(T("服务器上找不到覆盖前的历史版本，无法撤销覆盖"), true)
		return
	}
	if err := cl.RestoreRevision(entry.Kind, id, snapID); err != nil {
		a.setStatus(T("撤销覆盖失败：")+err.Error(), true)
		return
	}
	b := col.Binding
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	// Our own overwrite revision is stale now; the restore created a newer one.
	if after, aerr := cl.Revisions(entry.Kind, id); aerr == nil && len(after) > 0 {
		b.Revs[entry.UID] = after[0].Revision
	} else {
		delete(b.Revs, entry.UID)
	}
	switch entry.Kind {
	case syncing.TypeAPI:
		if r := findRequestByUID(col, entry.UID); r != nil && payloadUsable(entry.Payload) {
			if err := a.overwriteRequestFromPayload(col, r, entry.Payload); err != nil {
				a.setStatus(T("服务器已恢复，但本地写回失败：")+err.Error(), true)
			} else {
				b.Pushed[r.UID] = syncRequestHash(r)
				a.saveRequestBaseline(col, bindingSourceID(&b), r)
			}
		}
	case syncing.TypeDoc:
		if d := findDocByUID(col, entry.UID); d != nil && payloadUsable(entry.Payload) {
			if err := a.overwriteDocFromPayload(col, d, entry.Payload); err != nil {
				a.setStatus(T("服务器已恢复，但本地写回失败：")+err.Error(), true)
			} else {
				folderUID := folderUIDForPath(col, d.Folder)
				b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
				a.saveDocBaseline(col, bindingSourceID(&b), d)
			}
		}
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return
	}
	if err := a.dropOverwriteUndo(col, entry); err != nil {
		a.setStatus(T("覆盖记录未能保存：")+err.Error(), true)
	}
	a.reloadCollectionQuiet(col)
	a.refreshAfterSync(col)
	a.setStatus(T("已撤销覆盖，服务器恢复到这个条目的上一版"), false)
}

// dismissOverwriteUndo drops one record without touching the server: the user
// decided the overwrite was intended.
func (a *app) dismissOverwriteUndo(col *collection, entry overwriteUndo) {
	defer a.syncUIBump()
	if col == nil {
		return
	}
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	if err := a.dropOverwriteUndo(col, entry); err != nil {
		a.setStatus(T("覆盖记录未能保存：")+err.Error(), true)
		return
	}
	a.setStatus(T("已忽略这次覆盖"), false)
}

// syncOverwriteUndoList shows the collection's undoable overwrites in the sync
// sidebar: one compact row per item, with the undo action and a dismiss.
func (a *app) syncOverwriteUndoList(col *collection, t *ui.Theme) {
	entries, err := loadOverwriteUndos(col)
	if err != nil || len(entries) == 0 {
		return
	}
	canWrite := col.Binding.IsBound() && !col.Binding.IsReadOnly() && !a.syncIsRunning(col)
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("可撤销的覆盖")).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(t.TextMuted), s.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strconv.Itoa(len(entries))).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.NoShrink(true)).
				Tooltip(Tf("有 %d 项覆盖可以撤销", len(entries)))
		})
		for _, e := range entries {
			a.syncOverwriteUndoRow(col, e, canWrite, t)
		}
	})
}

// syncOverwriteUndoRow draws one undoable overwrite: the item, what happened,
// and the two actions. Undo writes the previous server version back to the
// server; dismiss only drops the reminder.
func (a *app) syncOverwriteUndoRow(col *collection, e overwriteUndo, canWrite bool, t *ui.Theme) {
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 6), s.Radius(5), s.Gap(6), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(t.Border), s.Background(t.Surface)).Label(T("可撤销的覆盖 ") + e.Name)
	row.Children(func() {
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Name).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(t.Text), s.SingleLine(true)).Tooltip(e.Name)
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(syncConflictKind(e.Kind)+" · "+T("本机覆盖了服务器版本")).Style(s.FontSize(10), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		undo := ui.Button(T("撤销覆盖")).Label(Tf("撤销覆盖 %s", e.Name)).Style(s.Height(22), s.Padding(0, 6), s.NoShrink(true)).
			Disabled(!canWrite)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		undo.OnClick(func() {
			if canWrite {
				a.undoOverwrite(col, e)
			}
		})
		ui.Button(T("忽略")).Label(Tf("忽略这次覆盖 %s", e.Name)).Style(s.Height(22), s.Padding(0, 6), s.NoShrink(true)).OnClick(func() {
			a.dismissOverwriteUndo(col, e)
		})
	})
}
