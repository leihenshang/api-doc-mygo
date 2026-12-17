package app

// 本地删除传播（方案 §4.3 / 实现细节 §14）：本机明确删除的接口或文档，
// 下一次同步时带版本号通知服务器；服务器确认前不清记录，被改过就判冲突。

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// pendingFixture lands one request from the server, records the push baseline,
// then deletes it locally the way the tree's delete action does.
func pendingFixture(t *testing.T) (*app, *collection, *syncServer) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1"}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	return a, c, srv
}

// deleteByUID deletes through the UI action, addressing the request by the
// uid sync knows rather than by its file name on this machine.
func deleteByUID(t *testing.T, a *app, c *collection, uid string) *collection {
	t.Helper()
	r := findRequestByUID(c, uid)
	if r == nil {
		t.Fatalf("request %s not found", uid)
	}
	a.deleteRequest(c, r.ID)
	return reloadRoot(t, a, c)
}

// Deleting a bound request records the intent before the file leaves, and the
// next push sends a delete carrying the revision this device last saw.
func TestDeleteRequestRecordsPendingAndPushes(t *testing.T) {
	a, c, srv := pendingFixture(t)

	c = deleteByUID(t, a, c, "api-1")

	list, err := loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatalf("load pending: %v", err)
	}
	if len(list.Pending) != 1 || list.Pending[0].UID != "api-1" || list.Pending[0].Type != "api" {
		t.Fatalf("pending = %+v", list)
	}

	before := len(srv.pushes)
	// The baseline push bumped the revision to 2, and that is what this device
	// last saw: the delete must carry it, not the revision it was first pulled at.
	seenRev := c.Binding.Revs["api-1"]
	if seenRev == 0 {
		t.Fatal("no revision recorded for api-1 before deleting")
	}
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	var del syncing.Op
	found := false
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Op == "delete" && op.Type == "api" && op.UID == "api-1" {
				del, found = op, true
			}
		}
	}
	if !found {
		t.Fatalf("no delete op for api-1: %+v", srv.pushes[before:])
	}
	if del.BaseRev != seenRev {
		t.Errorf("delete base_rev = %d, want the last seen revision %d", del.BaseRev, seenRev)
	}

	// Confirmed: the intent and this item's recorded state are gone.
	list, err = loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatalf("reload pending: %v", err)
	}
	if len(list.Pending) != 0 {
		t.Errorf("pending not cleared after ok: %+v", list.Pending)
	}
	if _, ok := c.Binding.Revs["api-1"]; ok {
		t.Error("revision of a deleted item should be dropped")
	}
}

// A corrupt list pauses deletion and says so, rather than silently forgetting
// intents that were never sent.
func TestCorruptPendingListPausesDeletion(t *testing.T) {
	a, c, srv := pendingFixture(t)

	c = deleteByUID(t, a, c, "api-1")
	if err := os.WriteFile(filepath.Join(c.Dir, ".sync-deletes.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	before := len(srv.pushes)
	rep := a.runSync(c, false, true)
	if !rep.hasErrors() {
		t.Fatalf("a corrupt list should be reported: %+v", rep)
	}
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Op == "delete" {
				t.Errorf("sent a delete despite the corrupt list: %+v", op)
			}
		}
	}
}

// A rejected delete keeps the intent for a later run: a permission problem can
// be fixed, and dropping the record would make the deletion unrecoverable.
func TestRejectedDeleteKeepsPending(t *testing.T) {
	a, c, srv := pendingFixture(t)
	srv.rejectDeletes = true
	c = deleteByUID(t, a, c, "api-1")

	rep := a.runSync(c, false, true)
	if rep.Rejected != 1 {
		t.Fatalf("Rejected = %d, want 1 (%+v)", rep.Rejected, rep)
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); !pending {
		t.Error("a rejected delete must keep its intent for the next run")
	}
}

// A server-side delete for an item this device also deleted clears the intent:
// both sides agree, so there is nothing left to send.
func TestServerDeleteDropsPending(t *testing.T) {
	a, c, srv := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")

	srv.cursor++
	srv.items = append(srv.items, syncing.Item{Type: "api", UID: "api-1", Op: "delete", ItemRev: srv.cursor})

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	list, err := loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatalf("load pending: %v", err)
	}
	if len(list.Pending) != 0 {
		t.Errorf("pending should be cleared when the server also deleted it: %+v", list.Pending)
	}
}

// A pull must not resurrect an item deleted here and not yet confirmed.
func TestPullSkipsPendingDelete(t *testing.T) {
	a, c, srv := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")

	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表（队友改名）", Method: "GET", URL: "https://api.example.com/v2",
	})

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if r := findRequestByUID(c, "api-1"); r != nil {
		t.Errorf("a pending delete was resurrected by a pull: %+v", r)
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); !pending {
		t.Error("the intent should still be waiting for the server")
	}
}

// Restoring the file from the trash cancels the deletion: the user changed
// their mind, so the next sync must update the item rather than delete it.
func TestRestoreCancelsPendingDelete(t *testing.T) {
	a, c, _ := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")

	entries := trashEntries(c)
	if len(entries) != 1 {
		t.Fatalf("trash entries = %v", entries)
	}
	if err := restoreTrashEntry(c, entries[0]); err != nil {
		t.Fatal(err)
	}
	c = reloadRoot(t, a, c)
	a.reconcilePendingDeletes(c)

	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Error("a restored file should cancel its pending delete")
	}
}

// An unbound root records nothing: there is no server object to delete.
func TestUnboundDeleteRecordsNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	r, err := createRequest(c, "", "本地请求")
	if err != nil {
		t.Fatal(err)
	}
	c = reloadRoot(t, a, c)
	a.deleteRequest(c, r.ID)
	c = reloadRoot(t, a, c)

	list, err := loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatalf("load pending: %v", err)
	}
	if len(list.Pending) != 0 {
		t.Errorf("an unbound collection must not record deletions: %+v", list.Pending)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, ".sync-deletes.json")); err == nil {
		t.Error("no pending file should be created for an unbound collection")
	}
}

// A read-only binding never records a deletion intent.
func TestReadOnlyBindingRecordsNothing(t *testing.T) {
	a, c, _ := pendingFixture(t)
	b := c.Binding
	b.ReadOnly = true
	if err := a.setSyncBinding(c, b); err != nil {
		t.Fatal(err)
	}
	c = reloadRoot(t, a, c)
	a.deleteRequest(c, "api-1.yml")
	if list, err := loadSyncDeletes(c.Dir); err == nil && len(list.Pending) != 0 {
		t.Errorf("read-only binding recorded a delete: %+v", list.Pending)
	}
}

// A delete the server refuses as stale (someone edited the item after this
// device deleted it) keeps the intent and shows up as a conflict, so the user
// can pick "mine" (force delete) or "the server's" (bring it back).
func TestDeleteConflictKeepsPendingAndListsConflict(t *testing.T) {
	a, c, srv := pendingFixture(t)
	srv.conflictDeletes = true
	c = deleteByUID(t, a, c, "api-1")

	before := c.Binding.Cursor
	rep := a.runSync(c, false, true)
	if rep.Conflicts != 1 {
		t.Fatalf("Conflicts = %d, want 1 (%+v)", rep.Conflicts, rep)
	}
	if len(rep.ConflictsDetail) != 1 || rep.ConflictsDetail[0].Kind != "api" || rep.ConflictsDetail[0].UID != "api-1" {
		t.Fatalf("conflict detail = %+v", rep.ConflictsDetail)
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); !pending {
		t.Error("a delete conflict must keep the intent")
	}
	// The cursor must not advance past a conflict.
	if c.Binding.Cursor != before {
		t.Errorf("cursor moved from %d to %d on a conflicted delete", before, c.Binding.Cursor)
	}
}

// "用服务端" on a delete conflict drops the intent and pulls the server version
// back, which is what cancels a deletion the teammate overrode.
func TestRevokePendingDeleteWritesServerVersion(t *testing.T) {
	a, c, srv := pendingFixture(t)
	srv.conflictDeletes = true
	c = deleteByUID(t, a, c, "api-1")
	a.runSync(c, false, true)

	rep, ok := a.collectionSyncReport(c)
	if !ok || len(rep.ConflictsDetail) != 1 {
		t.Fatalf("want one conflict row, got %+v", rep.ConflictsDetail)
	}
	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表（服务端）", Method: "GET", URL: "https://api.example.com/server",
	})

	a.revokePendingDelete(c, rep.ConflictsDetail[0])
	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Error("revoking should drop the intent")
	}
	c = reloadRoot(t, a, c)
	r := findRequestByUID(c, "api-1")
	if r == nil || r.URL != "https://api.example.com/server" {
		t.Errorf("the server version was not restored: %+v", r)
	}
}

// A pending delete with no revision this device ever saw is not sent straight
// away: it is listed for confirmation so a base_rev 0 delete cannot remove a
// server version nobody here has seen.
func TestUnknownRevisionPendingDeleteNeedsConfirm(t *testing.T) {
	a, c, srv := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")
	// Forget the revision, the way a hand-copied collection would be.
	c.Binding.Revs = map[string]int64{}
	if err := a.setSyncBinding(c, c.Binding); err != nil {
		t.Fatal(err)
	}
	c = reloadRoot(t, a, c)

	before := len(srv.pushes)
	rep := a.runSync(c, false, true)
	if rep.Conflicts != 0 {
		t.Errorf("unknown revision is not a conflict: %+v", rep)
	}
	if len(rep.ConflictsDetail) != 1 || rep.ConflictsDetail[0].UID != "api-1" {
		t.Fatalf("want one confirmation row, got %+v", rep.ConflictsDetail)
	}
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Op == "delete" {
				t.Errorf("a delete with an unknown revision must wait for confirmation: %+v", op)
			}
		}
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); !pending {
		t.Error("the intent should stay until confirmed")
	}

	// Confirming sends base_rev 0, the server's forced-delete case.
	before = len(srv.pushes)
	a.confirmPendingDelete(c, rep.ConflictsDetail[0])
	if len(srv.pushes) != before+1 {
		t.Fatalf("confirm should push one op, got %d", len(srv.pushes)-before)
	}
	op := srv.pushes[len(srv.pushes)-1].Ops[0]
	if op.Op != "delete" || op.UID != "api-1" || op.BaseRev != 0 {
		t.Errorf("forced delete op = %+v, want api-1 delete with base_rev 0", op)
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Error("a confirmed delete should clear the intent")
	}
}

// Rebinding to another project clears deletion intents from the previous one,
// so old uids are never sent to the new project.
func TestRebindOtherProjectClearsPendingDeletes(t *testing.T) {
	a, c, _ := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")
	if _, pending := a.pendingDeleteOf(c, "api-1"); !pending {
		t.Fatal("fixture should leave a pending delete")
	}

	// Rebinding to a different project is refused while the old binding is
	// active; unbind first, then bind the new project.
	if err := clearSyncBinding(c.Dir); err != nil {
		t.Fatal(err)
	}
	c.Binding = syncBinding{}
	a.collections[0] = c
	sealed, err := syncing.SealPAT("tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSyncBinding(c, syncBinding{
		Linked: true, ServerURL: "https://other.example.com", ProjectID: 9,
		Mode: syncModeManual, TokenEnc: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	if list, err := loadSyncDeletes(c.Dir); err == nil && len(list.Pending) != 0 {
		t.Errorf("rebinding to another project should clear old intents: %+v", list.Pending)
	}
}
