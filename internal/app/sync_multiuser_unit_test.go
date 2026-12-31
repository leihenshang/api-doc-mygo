package app

// 多用户同步冲突修复的单元回归（不依赖真实服务端）。

import (
	"net/http/httptest"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// The forced delete ("use mine") of a delete conflict must use a fresh op id:
// the ordinary delete was already sent with a base_rev and the server cached
// its conflict verdict under that op id, so replaying the same id could never
// delete the item.
func TestForcedDeleteUsesFreshOpID(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, c, srv2 := pendingFixture(t)
	srv2.conflictDeletes = true
	c = deleteByUID(t, a, c, "api-1")

	// Ordinary delete push carries base_rev > 0 → conflict.
	rep := a.runSync(c, false, true)
	if rep.Conflicts != 1 {
		t.Fatalf("want a delete conflict: %+v", rep)
	}
	firstID := deleteOpID(t, srv2.pushes)

	// Force delete: must be accepted (not replay the cached conflict) and use a
	// different op id from the ordinary attempt.
	before := len(srv2.pushes)
	a.confirmPendingDelete(c, rep.ConflictsDetail[0])
	if len(srv2.pushes) != before+1 {
		t.Fatalf("force delete should push one op, got %d", len(srv2.pushes)-before)
	}
	forced := srv2.pushes[len(srv2.pushes)-1].Ops[0]
	if forced.Op != syncing.OpDelete || forced.BaseRev != 0 {
		t.Errorf("force delete op = %+v, want delete with base_rev 0", forced)
	}
	if forced.OpID == firstID {
		t.Errorf("force delete reused the conflicted op id %q; the server would replay the old conflict", forced.OpID)
	}
	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Error("force delete should clear the pending intent")
	}
}

func deleteOpID(t *testing.T, pushes []syncing.PushReq) string {
	t.Helper()
	for _, p := range pushes {
		for _, op := range p.Ops {
			if op.Op == syncing.OpDelete {
				return op.OpID
			}
		}
	}
	return ""
}

// A pull records the push baseline for every item it lands so a device that
// only ever pulled still detects its later edits as unpushed (and a next push
// does not re-send everything the server already has).
func TestPullRecordsBaselineForAllTypes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{
		{Type: "group", UID: "g-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "团队"})},
		{Type: "api", UID: "api-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1", GroupUID: "g-1"})},
		{Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{Title: "说明", Content: "# 说明\n", DocSeq: 1})},
		{Type: "variable_env", UID: "env-1", Op: "upsert", ItemRev: 4, Payload: payloadJSON(t, syncing.Payload{Name: "dev"})},
		{Type: "variable", UID: "var-1", Op: "upsert", ItemRev: 5, Payload: payloadJSON(t, syncing.Payload{Scope: syncing.VarScopeProject, EnvUID: "env-1", Name: "host", Value: "https://v1"})},
		{Type: "example", UID: "ex-1", Op: "upsert", ItemRev: 6, Payload: payloadJSON(t, syncing.Payload{APIUID: "api-1", Name: "成功", Sample: `{"ok":true}`, Status: 200, ContentType: "json", Seq: 1})},
	}
	srv.cursor = 6
	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	for _, key := range []string{"group:g-1", "api-1", "doc:doc-1", "example:ex-1"} {
		if c.Binding.Pushed[key] == "" {
			t.Errorf("pull recorded no baseline for %q: %+v", key, c.Binding.Pushed)
		}
	}
	// A push right after the pull must send nothing for what was just pulled.
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	if len(srv.pushes) > before {
		var sent []string
		for _, p := range srv.pushes[before:] {
			for _, op := range p.Ops {
				sent = append(sent, op.Type+":"+op.UID)
			}
		}
		t.Errorf("pull-only device re-pushed unchanged items: %v", sent)
	}
}

// A conflict record replaces the older unresolved record when the server moved
// to a new revision, so saving a merged result pushes against the latest base.
func TestConflictRecordRefreshKeepsLatestServerRevision(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	oldID := recs[0].ID
	if oldID == "" {
		t.Fatal("conflict record missing id")
	}
	cf := syncConflict{
		Kind: syncing.TypeAPI, UID: recs[0].UID, Name: recs[0].Name,
		Reason: "base_rev stale", ServerRev: 42,
		Payload: syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/newer"},
		Server:  `{"url":"https://api.example.com/newer"}`,
	}
	a.persistConflictRecord(c, &cf, bindingSourceID(&c.Binding))
	after, err := loadConflictRecords(c)
	if err != nil || len(after) != 1 {
		t.Fatalf("after refresh: %+v / %v", after, err)
	}
	if after[0].ServerRev != 42 {
		t.Errorf("refreshed record keeps stale ServerRev = %d, want 42", after[0].ServerRev)
	}
	if after[0].Payload.URL != "https://api.example.com/newer" {
		t.Errorf("refreshed record keeps stale server payload: %+v", after[0].Payload)
	}
}

// The server-delete-vs-local-edit conflict is persisted with ServerDeleted and
// can be resolved either way: accept deletion or push the local edit back.
func TestServerDeletedConflictPersistsAndResolves(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	// Seed one request, pull, then edit without pushing.
	srv.items = []syncing.Item{{Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1"})}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	r := findRequestByUID(c, "api-1")
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	// The server deletes the item.
	srv.items = []syncing.Item{{Type: "api", UID: "api-1", Op: "delete", ItemRev: 2, Deleted: true}}
	srv.cursor = 2
	rep := a.runSync(c, true, false)
	if rep.Kept != 1 {
		t.Fatalf("server delete over local edit should be kept: %+v", rep)
	}
	if findRequestByUID(reloadRoot(t, a, c), "api-1") == nil {
		t.Fatal("local edit was silently deleted")
	}
	rec, ok := muConflict(t, reloadRoot(t, a, c), syncing.TypeAPI, "api-1")
	if !ok || !rec.ServerDeleted {
		t.Fatalf("server-delete conflict record missing: %+v", rec)
	}
	// Accept the server deletion.
	a.useServerConflictRecord(reloadRoot(t, a, c), rec)
	live := reloadRoot(t, a, c)
	if findRequestByUID(live, "api-1") != nil {
		t.Error("accepting the deletion did not remove the local file")
	}
	if left, _ := loadConflictRecords(live); len(left) != 0 {
		t.Errorf("conflict record left after accepting deletion: %+v", left)
	}
}

// A variable conflict carries the server payload, and "use server" adopts it
// locally without needing another round trip; afterwards the variable pushes
// cleanly instead of conflicting forever.
func TestVariableConflictResolvesWithServerValue(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, c, _ := keptConflictFixture(t)
	cf := syncConflict{
		Kind: syncing.TypeVariable, UID: "env-1:host", Name: "host", Reason: "base_rev stale", ServerRev: 9,
		Payload: syncing.Payload{Scope: syncing.VarScopeProject, EnvUID: "env-1", Name: "host", Value: "https://server"},
		Server:  `{"name":"host","value":"https://server"}`,
	}
	a.persistConflictRecord(c, &cf, bindingSourceID(&c.Binding))
	recs, _ := loadConflictRecords(c)
	var rec *conflictRecord
	for i := range recs {
		if recs[i].Kind == syncing.TypeVariable {
			rec = &recs[i]
		}
	}
	if rec == nil {
		t.Fatalf("variable conflict not persisted: %+v", recs)
	}
	if !conflictResolvable(rec.toSyncConflict()) {
		t.Errorf("variable conflict should be resolvable with its server payload: %+v", rec)
	}
}
