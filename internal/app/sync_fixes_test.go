package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// Saving a merged document must push the merged content to the server, and a
// later pull must not overwrite the merged local file with the server version.
func TestConflictDocMergePushesAndSurvivesPull(t *testing.T) {
	a, c, srv := docConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	if ct == nil {
		t.Fatal("conflict tab not opened")
	}
	ct.new.Set("# 合并结果\n\n两边都保留\n")
	before := len(srv.pushes)
	a.saveConflictMerge(c, ct)

	if len(srv.pushes) != before+1 {
		t.Fatalf("merge save should push once, got %d new pushes", len(srv.pushes)-before)
	}
	var op syncing.Op
	for _, o := range srv.pushes[len(srv.pushes)-1].Ops {
		if o.Type == "doc" && o.UID == "doc-1" {
			op = o
		}
	}
	if op.Op != "upsert" {
		t.Fatalf("doc merge push missing: %+v", srv.pushes[len(srv.pushes)-1])
	}
	if !strings.Contains(string(op.Payload), "合并结果") {
		t.Errorf("pushed payload lacks merged content: %s", op.Payload)
	}
	if op.BaseRev != 4 {
		t.Errorf("merge push BaseRev = %d, want the conflict's server rev 4", op.BaseRev)
	}
	if left, err := loadConflictRecords(c); err != nil || len(left) != 0 {
		t.Fatalf("conflict should be resolved after push: %+v / %v", left, err)
	}

	// Simulate the server applying the push and run a pull from the old cursor:
	// the local merged document must stay as it is.
	srv.items[0].ItemRev = 5
	srv.items[0].Payload = op.Payload
	srv.cursor = 5
	live := reloadRoot(t, a, c)
	live.Binding.Cursor = 4
	if err := a.setSyncBinding(live, live.Binding); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(live, true, false); rep.hasErrors() || rep.Kept != 0 {
		t.Errorf("pull after merge: errors=%v kept=%d", rep.Errors, rep.Kept)
	}
	col := reloadRoot(t, a, live)
	if d := findDocByUID(col, "doc-1"); d == nil || !strings.Contains(d.Content, "合并结果") {
		t.Errorf("pull overwrote merged doc: %+v", d)
	}
}

// If the server changes again before the merged document is pushed, keep the
// local merge, keep the conflict unresolved, and allow a later retry.
func TestConflictDocMergePushFailureKeepsConflict(t *testing.T) {
	a, c, srv := docConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	if ct == nil {
		t.Fatal("conflict tab not opened")
	}
	ct.new.Set("# 合并结果\n")
	srv.conflictUpserts = true
	a.saveConflictMerge(c, ct)
	live := reloadRoot(t, a, c)
	if d := findDocByUID(live, "doc-1"); d == nil || !strings.Contains(d.Content, "合并结果") {
		t.Errorf("local merged doc should still be saved: %+v", d)
	}
	if left, _ := loadConflictRecords(live); len(left) != 1 {
		t.Fatalf("failed merge push must keep the conflict unresolved: %+v", left)
	}
	// Fix the server and retry from the still-open conflict tab.
	srv.conflictUpserts = false
	a.saveConflictMerge(c, ct)
	if left, err := loadConflictRecords(live); err != nil || len(left) != 0 {
		t.Fatalf("retry should resolve the conflict: %+v / %v", left, err)
	}
}

// Saving a merged API request also pushes the merged content to the server.
func TestConflictAPIMergePushesMergedToServer(t *testing.T) {
	a, c, srv := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	if ct == nil {
		t.Fatal("API conflict tab not opened")
	}
	ct.toggleAPIField("url")
	before := len(srv.pushes)
	a.saveConflictAPIMerge(c, ct)
	if len(srv.pushes) != before+1 {
		t.Fatalf("API merge save should push once, got %d", len(srv.pushes)-before)
	}
	found := false
	for _, op := range srv.pushes[len(srv.pushes)-1].Ops {
		if op.Type == "api" && op.UID == "api-1" {
			found = true
			if op.BaseRev != 5 {
				t.Errorf("API merge push BaseRev = %d, want 5", op.BaseRev)
			}
			if !strings.Contains(string(op.Payload), "api.example.com/server") {
				t.Errorf("API merge payload = %s", op.Payload)
			}
		}
	}
	if !found {
		t.Fatalf("API merge op missing: %+v", srv.pushes[len(srv.pushes)-1])
	}
	if left, err := loadConflictRecords(c); err != nil || len(left) != 0 {
		t.Fatalf("API conflict should resolve after push: %+v / %v", left, err)
	}
}

// A kept local edit must not be pushed in the same pull+push run either; it
// waits until the user resolves the conflict.
func TestKeptLocalNotPushedInSameRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1"}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("first pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	r := findRequestByUID(c, "api-1")
	if r == nil {
		t.Fatal("api-1 missing")
	}
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	srv.items[0].ItemRev = 5
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表", Method: "GET", URL: "https://api.example.com/server",
	})
	srv.cursor = 5
	before := len(srv.pushes)
	rep := a.runSync(c, true, true)
	if rep.Kept != 1 {
		t.Errorf("Kept = %d, want 1 (%+v)", rep.Kept, rep)
	}
	if len(srv.pushes) != before {
		t.Fatalf("kept item was pushed in the same run: %+v", srv.pushes[before:])
	}
	if left, _ := loadConflictRecords(c); len(left) != 1 {
		t.Fatalf("conflict record missing: %+v", left)
	}
}

// A pull that fails to apply one item must not advance the cursor past that
// page; the next run retries and then finishes.
func TestPullWriteFailureKeepsCursor(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "bad-1", Op: "upsert", ItemRev: 1,
		Payload: json.RawMessage(`{`), // malformed payload -> apply error
	}}
	srv.cursor = 1
	rep := a.runSync(c, true, false)
	if len(rep.Errors) == 0 || !rep.pullIncomplete {
		t.Fatalf("pull should report an incomplete page: %+v", rep)
	}
	if col := reloadRoot(t, a, c); col.Binding.Cursor != 0 {
		t.Errorf("cursor = %d, want 0 (failed page must stay pending)", col.Binding.Cursor)
	}
	if _, ok := c.Binding.Revs["bad-1"]; ok {
		t.Error("failed item must not record a revision")
	}
	// Repair the server item and retry: the page applies and advances.
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Name: "修好的接口", Method: "GET", URL: "https://api.example.com/fixed"})
	rep = a.runSync(c, true, false)
	if rep.hasErrors() || rep.pullIncomplete {
		t.Fatalf("retry should finish: %+v", rep)
	}
	col := reloadRoot(t, a, c)
	if col.Binding.Cursor != 1 {
		t.Errorf("cursor after retry = %d, want 1", col.Binding.Cursor)
	}
	if findRequestByUID(col, "bad-1") == nil {
		t.Error("repaired item was not applied")
	}
}

// An incremental pull that hits the page cap reports "not finished" and keeps
// the progress it made instead of silently claiming success.
func TestPullPageLimitReportsIncomplete(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const maxCursor = 1_000_000
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON := func(data any) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": data})
		}
		switch r.URL.Path {
		case "/api/meta":
			writeJSON(map[string]any{"server_version": "test", "sync_proto": 2, "features": []string{"sync"}})
		case "/api/sync/state":
			writeJSON(map[string]any{"cursor": maxCursor})
		case "/api/sync/changes":
			var since int64
			fmt.Sscanf(r.URL.Query().Get("since"), "%d", &since)
			next := since + 1
			writeJSON(map[string]any{"cursor": next, "items": []any{}, "has_more": true, "gap": false})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	c.Binding.Cursor = 1
	if err := a.setSyncBinding(c, c.Binding); err != nil {
		t.Fatal(err)
	}
	rep := a.runSync(c, true, false)
	if !rep.pullIncomplete {
		t.Fatalf("page-limit pull should be marked incomplete: %+v", rep)
	}
	if len(rep.Errors) == 0 || !strings.Contains(rep.Errors[0], "没做完") {
		t.Errorf("page-limit pull should report not finished: %v", rep.Errors)
	}
	if c.Binding.Cursor <= 1 {
		t.Errorf("progress should be kept, cursor = %d", c.Binding.Cursor)
	}
}

// When a pull is incomplete, pushing an item that never got a server revision
// (base_rev would be 0) must wait; after a complete pull the same item pushes.
func TestIncompletePullSkipsVersionlessPush(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	if _, err := createRequest(c, "", "本地新请求"); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	c = loaded
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "bad-1", Op: "upsert", ItemRev: 1,
		Payload: json.RawMessage(`{`),
	}}
	srv.cursor = 1
	rep := a.runSync(c, true, true)
	if !rep.pullIncomplete || len(srv.pushes) != 0 {
		t.Fatalf("incomplete pull must not push versionless items: pushes=%d rep=%+v", len(srv.pushes), rep)
	}
	if rep.Skipped == 0 {
		t.Errorf("skipped count should mention deferred items: %+v", rep)
	}
	// Server has no bad item now; a full pull succeeds and the new local item
	// pushes with base_rev 0 as a first-time item.
	srv.items, srv.cursor = nil, 1
	if rep := a.runSync(c, true, true); rep.hasErrors() || len(srv.pushes) == 0 {
		t.Fatalf("after complete pull push should succeed: errors=%v pushes=%d", rep.Errors, len(srv.pushes))
	}
}

// A redacted normal environment variable must keep the local value, just like
// the global-variable branch does.
func TestRedactedNormalVariableKeepsLocal(t *testing.T) {
	c := syncTestCollection(t)
	env := &environment{
		Name: "dev", UID: "env-1",
		Vars:    []KV{{Name: "token", Value: "local-visible", Enabled: true, Secret: true}},
		Secrets: map[string]string{"token": "local-secret"},
	}
	c.Envs = map[string]*environment{"dev": env}
	c.EnvOrder = []string{"dev"}
	a := newApp([]*collection{c})
	payload, _ := json.Marshal(syncing.Payload{
		EnvUID: "env-1", Name: "token", Value: "", Secret: true, Redacted: true, Scope: 2,
	})
	var rep syncReport
	if err := a.applySyncVariable(c, syncing.Item{Type: "variable", UID: "env-1:token", Payload: payload}, &rep, nil); err != nil {
		t.Fatal(err)
	}
	if env.Secrets["token"] != "local-secret" {
		t.Errorf("redacted value overwrote local secret: %q", env.Secrets["token"])
	}
	if env.Vars[0].Value != "local-visible" {
		t.Errorf("redacted value overwrote local row: %+v", env.Vars[0])
	}
	if rep.Skipped != 1 || rep.Applied != 0 {
		t.Errorf("report = %+v, want one skipped and no apply", rep)
	}
}

// An example deletion that the server rejects keeps its uploaded record, so
// the next run retries the delete; only an accepted delete clears it.
func TestExampleDeleteKeepsRecordUntilAccepted(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, rejectDeletes: true}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	r, err := createRequest(c, "", "带示例")
	if err != nil {
		t.Fatal(err)
	}
	ex, err := saveResponseExample(c, r, "成功示例", "", &result{Status: 200, Body: `{"ok":true}`, ContentType: "application/json"})
	if err != nil {
		t.Fatal(err)
	}
	// Mark it as previously uploaded and remove it through the UI helper.
	uid := ex.UID
	key := "example:" + uid
	hash := syncVarHash(uid, ex.Name, ex.Body, fmt.Sprint(ex.Status), ex.ContentType, fmt.Sprint(ex.Seq))
	c.Binding.Pushed = map[string]string{key: hash}
	c.Binding.Revs = map[string]int64{uid: 1}
	if err := a.setSyncBinding(c, c.Binding); err != nil {
		t.Fatal(err)
	}
	if err := a.deleteResponseExampleForSync(c, r, uid); err != nil {
		t.Fatal(err)
	}
	if list, err := loadSyncDeletes(c.Dir); err != nil || len(list.Pending) != 1 || list.Pending[0].Type != syncing.TypeExample {
		t.Fatalf("example pending delete missing: %+v / %v", list, err)
	}
	// First attempt is rejected: the intent and pushed record stay for retry.
	rep := a.runSync(c, false, true)
	if rep.Rejected == 0 {
		t.Fatalf("expected rejected delete: %+v", rep)
	}
	if _, pending := a.pendingDeleteOf(c, uid); !pending {
		t.Fatal("rejected delete cleared the pending intent")
	}
	if _, ok := c.Binding.Pushed[key]; !ok {
		t.Fatal("rejected delete cleared the pushed record")
	}
	// Second attempt is accepted: pending intent and pushed record clear.
	srv.rejectDeletes = false
	rep = a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("accepted delete: %v", rep.Errors)
	}
	if _, pending := a.pendingDeleteOf(c, uid); pending {
		t.Fatal("accepted delete kept pending intent")
	}
	if _, ok := c.Binding.Pushed[key]; ok {
		t.Fatal("accepted delete did not clear the pushed record")
	}
}

// A per-item write failure (read-only collection directory) must keep the page
// pending instead of advancing the cursor past the item that could not be saved.
func TestPullPerItemWriteFailureRetries(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "write-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "写入失败的接口", Method: "GET", URL: "https://api.example.com/w"}),
	}}
	srv.cursor = 1
	if err := os.Chmod(c.Dir, 0o555); err != nil {
		t.Skipf("chmod read-only not supported: %v", err)
	}
	rep := a.runSync(c, true, false)
	if err := os.Chmod(c.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if !rep.pullIncomplete || len(rep.Errors) == 0 {
		t.Fatalf("apply failure should mark the pull incomplete: %+v", rep)
	}
	if c.Binding.Cursor != 0 {
		t.Errorf("cursor = %d, want 0 after failed item", c.Binding.Cursor)
	}
	// Retry after the directory is writable again: the item applies and the cursor advances.
	rep = a.runSync(c, true, false)
	if rep.hasErrors() || rep.pullIncomplete {
		t.Fatalf("retry should succeed: %+v", rep)
	}
	if c.Binding.Cursor != 1 {
		t.Errorf("cursor after retry = %d, want 1", c.Binding.Cursor)
	}
	if findRequestByUID(reloadRoot(t, a, c), "write-1") == nil {
		t.Error("item was not applied on retry")
	}
}

// Two conflicts for the same item within the same second must not share a
// record id, or the second one would look already resolved.
func TestConflictRecordIDUnique(t *testing.T) {
	cf := syncConflict{Kind: "doc", UID: "doc-1"}
	a := conflictRecordID(cf)
	b := conflictRecordID(cf)
	if a == "" || b == "" || a == b {
		t.Fatalf("record ids collide: %q / %q", a, b)
	}
}
