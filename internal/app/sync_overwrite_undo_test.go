package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// revisionStub serves the REST endpoints an undo needs: the item list (to turn
// a sync uid into the numeric id the revision endpoints are addressed by), the
// revision history and the restore call. It keeps the same envelope the real
// server sends, so the client's parsing is what is under test.
type revisionStub struct {
	mu       sync.Mutex
	entities map[string]uint64             // ext_uid → server id
	names    map[uint64]string             // server id → item name (keyword search)
	history  map[uint64][]syncing.Revision // server id → revisions, newest first
	restores []revisionRestoreCall
	failNext bool
}

type revisionRestoreCall struct {
	Type       string `json:"type"`
	ID         uint64 `json:"id"`
	RevisionID uint64 `json:"revision_id"`
}

func newRevisionStub() *revisionStub {
	return &revisionStub{
		entities: map[string]uint64{},
		names:    map[uint64]string{},
		history:  map[uint64][]syncing.Revision{},
	}
}

func (s *revisionStub) writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": data})
}

func (s *revisionStub) handler() http.Handler {
	mux := http.NewServeMux()
	list := func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		keyword := r.URL.Query().Get("keyword")
		items := make([]map[string]any, 0, len(s.entities))
		for uid, id := range s.entities {
			if keyword != "" && !strings.HasPrefix(s.names[id], keyword) {
				continue
			}
			items = append(items, map[string]any{"id": id, "ext_uid": uid, "api_name": s.names[id]})
		}
		s.writeJSON(w, map[string]any{"items": items, "total": len(items)})
	}
	mux.HandleFunc("/api/v1/item", list)
	mux.HandleFunc("/api/v1/doc", list)
	mux.HandleFunc("/api/v1/item/revisions", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 64)
		if r.URL.Query().Get("type") == "" || id == 0 {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 1001, "msg": "缺少参数"})
			return
		}
		revs := s.history[id]
		if revs == nil {
			revs = []syncing.Revision{}
		}
		s.writeJSON(w, revs)
	})
	mux.HandleFunc("/api/v1/item/revision-restore", func(w http.ResponseWriter, r *http.Request) {
		var call revisionRestoreCall
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			s.writeJSON(w, nil)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failNext {
			s.failNext = false
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 1002, "msg": "restore failed"})
			return
		}
		s.restores = append(s.restores, call)
		// A restore writes a new change and snapshot, exactly like the server.
		revs := s.history[call.ID]
		maxRev, maxID := int64(0), uint64(0)
		for _, r := range revs {
			if r.Revision > maxRev {
				maxRev = r.Revision
			}
			if r.ID > maxID {
				maxID = r.ID
			}
		}
		s.history[call.ID] = append([]syncing.Revision{{ID: maxID + 1, Revision: maxRev + 1, Action: "restore"}}, revs...)
		s.writeJSON(w, nil)
	})
	return mux
}

// syncUndoTestServer wires both stubs into one httptest server.
func syncUndoTestServer(t *testing.T, srv *syncServer, rev *revisionStub) *httptest.Server {
	t.Helper()
	syncH, revH := srv.handler(), rev.handler()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			revH.ServeHTTP(w, r)
			return
		}
		syncH.ServeHTTP(w, r)
	}))
}

// writeUndoTestRequest writes one request with a known uid and loads the
// collection, so the in-memory tree and the disk agree.
func writeUndoTestRequest(t *testing.T, _ *collection) *collection {
	t.Helper()
	c := syncTestCollection(t)
	body := "info:\n  name: 用户列表\n  type: http\n  seq: 1\nmeta:\n  uid: api-1\nhttp:\n  method: GET\n  url: 'https://api.example.com/local'\n"
	if err := os.WriteFile(filepath.Join(c.Dir, "用户列表.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// seedConflictRecord writes one unresolved API conflict record for the item.
func seedConflictRecord(t *testing.T, c *collection, rec conflictRecord) conflictRecord {
	t.Helper()
	if rec.ID == "" {
		rec.ID = "api-conflict-1"
	}
	if _, err := saveConflictRecord(c, rec); err != nil {
		t.Fatal(err)
	}
	recs, err := loadConflictRecords(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if r.ID == rec.ID {
			return r
		}
	}
	t.Fatalf("seeded conflict record not readable: %+v", recs)
	return conflictRecord{}
}

// An overwrite through "use mine" records the server version it replaced; the
// undo asks the server for that revision's snapshot and restores it, then puts
// the local file back to the same version.
func TestUndoOverwriteRestoresPreviousServerRevision(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	rev := newRevisionStub()
	rev.entities["api-1"] = 42
	rev.names[42] = "用户列表"
	// The server's history before our overwrite: newest is the version the
	// conflict was made against, snapshot 101 belongs to change 9.
	rev.history[42] = []syncing.Revision{
		{ID: 101, Revision: 9, Action: "sync"},
		{ID: 100, Revision: 8, Action: "update"},
	}
	ts := syncUndoTestServer(t, srv, rev)
	t.Cleanup(ts.Close)

	c := writeUndoTestRequest(t, syncTestCollection(t))
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	rec := seedConflictRecord(t, c, conflictRecord{
		ID: "api-conflict-1", Kind: syncing.TypeAPI, UID: "api-1", Name: "用户列表",
		ServerRev: 9,
		Payload: syncing.Payload{
			Name: "用户列表", Method: "GET", URL: "https://api.example.com/server",
			Extra: `{"summary":"旧的服务端版本"}`,
		},
	})
	a.useLocalConflictRecord(c, rec)

	entries, err := loadOverwriteUndos(c)
	if err != nil || len(entries) != 1 {
		t.Fatalf("undo entries = %+v / %v, want one recorded overwrite", entries, err)
	}
	e := entries[0]
	if e.Kind != syncing.TypeAPI || e.UID != "api-1" {
		t.Errorf("undo entry = %+v", e)
	}
	if e.ServerID != 42 {
		t.Errorf("undo server id = %d, want 42 (uid resolved through the item list)", e.ServerID)
	}
	if e.PrevSnapshot != 101 || e.PrevRev != 9 {
		t.Errorf("undo previous version = snapshot %d / rev %d, want 101 / 9", e.PrevSnapshot, e.PrevRev)
	}
	if e.NewRev <= 0 {
		t.Errorf("undo new rev = %d, want the push's item_rev", e.NewRev)
	}

	// The overwrite reached the server first.
	sawLocal := false
	for _, p := range srv.pushes {
		for _, op := range p.Ops {
			if op.Type == "api" && op.UID == "api-1" && strings.Contains(string(op.Payload), "api.example.com/local") {
				sawLocal = true
			}
		}
	}
	if !sawLocal {
		t.Fatalf("use mine did not push the local version: %+v", srv.pushes)
	}

	a.undoOverwrite(c, e)

	rev.mu.Lock()
	restores := append([]revisionRestoreCall(nil), rev.restores...)
	rev.mu.Unlock()
	if len(restores) != 1 {
		t.Fatalf("restore calls = %+v, want exactly one", restores)
	}
	if restores[0].Type != "api" || restores[0].ID != 42 || restores[0].RevisionID != 101 {
		t.Errorf("restore call = %+v, want api/42/101", restores[0])
	}
	if left, err := loadOverwriteUndos(c); err != nil || len(left) != 0 {
		t.Errorf("undo entry not dropped after restore: %+v / %v", left, err)
	}
	// The local file is back to the server version the undo restored.
	if got := findRequestByUID(c, "api-1"); got == nil {
		t.Fatal("request disappeared")
	} else if got.URL != "https://api.example.com/server" {
		t.Errorf("local url = %q, want the restored server version", got.URL)
	}
	// The revision bookkeeping points at the restore change, not at the
	// overwritten one, so the next push carries a base_rev the server accepts.
	if got := c.Binding.Revs["api-1"]; got != 10 {
		t.Errorf("Revs[api-1] = %d, want 10 (the restore change)", got)
	}
}

// A restore the server refuses leaves the undo record in place and writes
// nothing locally: the user can try again.
func TestUndoOverwriteKeepsRecordWhenServerRefuses(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	rev := newRevisionStub()
	rev.entities["api-1"] = 42
	rev.names[42] = "用户列表"
	rev.history[42] = []syncing.Revision{{ID: 101, Revision: 9}}
	ts := syncUndoTestServer(t, srv, rev)
	t.Cleanup(ts.Close)

	c := writeUndoTestRequest(t, syncTestCollection(t))
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	entry := overwriteUndo{
		ID: "undo-1", Kind: syncing.TypeAPI, UID: "api-1", Name: "用户列表",
		ServerID: 42, PrevRev: 9, PrevSnapshot: 101,
		Payload: syncing.Payload{Name: "用户列表", URL: "https://api.example.com/server"},
	}
	if err := a.recordOverwriteUndo(c, entry); err != nil {
		t.Fatal(err)
	}
	rev.mu.Lock()
	rev.failNext = true
	rev.mu.Unlock()

	a.undoOverwrite(c, entry)

	if left, _ := loadOverwriteUndos(c); len(left) != 1 {
		t.Errorf("undo record dropped although the restore failed: %+v", left)
	}
	if got := findRequestByUID(c, "api-1"); got == nil || got.URL != "https://api.example.com/local" {
		t.Errorf("local file changed although the restore failed: %+v", got)
	}
}

// pickUndoSnapshot resolves the snapshot to restore from the recorded ids, and
// falls back to the revision our overwrite replaced when only its own change is
// known.
func TestPickUndoSnapshot(t *testing.T) {
	revs := []syncing.Revision{
		{ID: 103, Revision: 11}, // our overwrite
		{ID: 102, Revision: 10},
		{ID: 101, Revision: 9},
	}
	if got := pickUndoSnapshot(revs, overwriteUndo{PrevSnapshot: 102}); got != 102 {
		t.Errorf("by snapshot = %d, want 102", got)
	}
	if got := pickUndoSnapshot(revs, overwriteUndo{PrevRev: 9}); got != 101 {
		t.Errorf("by revision = %d, want 101", got)
	}
	if got := pickUndoSnapshot(revs, overwriteUndo{NewRev: 11}); got != 102 {
		t.Errorf("fallback to the older neighbour = %d, want 102", got)
	}
	if got := pickUndoSnapshot([]syncing.Revision{{ID: 103, Revision: 11}}, overwriteUndo{NewRev: 11}); got != 0 {
		t.Errorf("no older snapshot = %d, want 0", got)
	}
}

// The undo record is a collection-local bookkeeping file: it survives a
// reload, replaces an earlier record for the same item, and is dropped when the
// user dismisses it.
func TestOverwriteUndoStoreRoundTrip(t *testing.T) {
	c := syncTestCollection(t)
	bindTestRoot(t, newAppForTest(t, c), c, "https://sync.example.com")
	a := newAppForTest(t, c)

	first := overwriteUndo{ID: "u1", Kind: syncing.TypeDoc, UID: "doc-1", Name: "说明", PrevRev: 3, NewRev: 4}
	second := overwriteUndo{ID: "u2", Kind: syncing.TypeDoc, UID: "doc-1", Name: "说明", PrevRev: 5, NewRev: 6}
	other := overwriteUndo{ID: "u3", Kind: syncing.TypeAPI, UID: "api-1", Name: "接口", PrevRev: 1, NewRev: 2}
	for _, e := range []overwriteUndo{first, second, other} {
		if err := a.recordOverwriteUndo(c, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := loadOverwriteUndos(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("entries = %+v, want one per item", got)
	}
	for _, e := range got {
		if e.UID == "doc-1" && e.PrevRev != 5 {
			t.Errorf("repeat overwrite did not replace the older record: %+v", e)
		}
	}
	if err := a.dropOverwriteUndo(c, other); err != nil {
		t.Fatal(err)
	}
	got, _ = loadOverwriteUndos(c)
	if len(got) != 1 || got[0].UID != "doc-1" {
		t.Errorf("after dismiss entries = %+v, want only the document", got)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, overwriteUndoFile)); err != nil {
		t.Errorf("undo file missing: %v", err)
	}
}

// The undo also works for a document whose numeric server id was not recorded:
// the id is resolved from the sync uid, and the local file is written back to
// the server version the restore brought back.
func TestUndoOverwriteResolvesServerIDForDocument(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	rev := newRevisionStub()
	rev.entities["doc-1"] = 77
	rev.names[77] = "说明"
	rev.history[77] = []syncing.Revision{{ID: 201, Revision: 3, Action: "sync"}}
	ts := syncUndoTestServer(t, srv, rev)
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	body := "---\nuid: doc-1\nname: 说明\nseq: 1\n---\n改过的正文\n"
	if err := os.WriteFile(filepath.Join(c.Dir, "说明.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, loaded)
	bindTestRoot(t, a, loaded, ts.URL)

	entry := overwriteUndo{
		ID: "undo-doc", Kind: syncing.TypeDoc, UID: "doc-1", Name: "说明",
		PrevRev: 3, PrevSnapshot: 0, NewRev: 4,
		Payload: syncing.Payload{Title: "说明", Name: "说明", Content: "旧正文\n"},
	}
	if err := a.recordOverwriteUndo(loaded, entry); err != nil {
		t.Fatal(err)
	}
	a.undoOverwrite(loaded, entry)

	rev.mu.Lock()
	restores := append([]revisionRestoreCall(nil), rev.restores...)
	rev.mu.Unlock()
	if len(restores) != 1 || restores[0].ID != 77 || restores[0].RevisionID != 201 {
		t.Fatalf("restore calls = %+v, want one doc/77/201", restores)
	}
	if d := findDocByUID(loaded, "doc-1"); d == nil {
		t.Fatal("document disappeared")
	} else if !strings.Contains(d.Content, "旧正文") {
		t.Errorf("local document = %q, want the restored server version", d.Content)
	}
	if left, _ := loadOverwriteUndos(loaded); len(left) != 0 {
		t.Errorf("undo record kept after a successful restore: %+v", left)
	}
}
