package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// A conflict is persisted under .conflicts/<source>/ as a record plus copies,
// so it survives a new run and a restart, and a resolved one is hidden by
// .resolved.json.
func TestConflictPersistsAcrossRuns(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("want one persisted conflict, got %+v", recs)
	}
	rec := recs[0]
	if rec.Kind != syncing.TypeAPI || rec.UID != "api-1" || !rec.FromPull {
		t.Errorf("record = %+v", rec)
	}
	if rec.LocalFile == "" || rec.ServerFile == "" {
		t.Errorf("record should name both copies: %+v", rec)
	}
	// A new run starts from an empty in-memory conflict list, but the disk
	// record still shows up.
	a.lastSyncReport = nil
	a.lastSyncReports = nil
	again, err := loadConflictRecords(c)
	if err != nil || len(again) != 1 {
		t.Fatalf("persisted conflict lost after reset: %+v / %v", again, err)
	}
}

func TestConflictResolvedHidesEntry(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.markConflictCopyHandled(c, recs[0])
	left, err := loadConflictRecords(c)
	if err != nil || len(left) != 0 {
		t.Fatalf("handled conflict still listed: %+v / %v", left, err)
	}
	// The files stay on disk for rollback.
	dir := filepath.Join(c.Dir, ".conflicts")
	var found bool
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, conflictRecordSuffix) {
			found = true
		}
		return nil
	})
	if !found {
		t.Errorf("resolved record file was removed: %v", dir)
	}
}

// "Use server" backs up the current local file before overwriting it.
func TestUseServerBacksUpLocalBeforeOverwrite(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	before := countFiles(t, filepath.Join(c.Dir, ".conflicts"))
	a.useServerConflictRecord(c, recs[0])
	after := countFiles(t, filepath.Join(c.Dir, ".conflicts"))
	if after <= before {
		t.Errorf("no backup copy written before overwrite: before=%d after=%d", before, after)
	}
	left, err := loadConflictRecords(c)
	if err != nil || len(left) != 0 {
		t.Fatalf("server resolution did not hide the conflict: %+v / %v", left, err)
	}
}

// A corrupt .conflicts directory reports a read failure instead of an empty
// list, and does not crash the sidebar.
func TestConflictListHandlesCorruptDir(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	// Replace the record with invalid JSON.
	var recordPath string
	_ = filepath.Walk(filepath.Join(c.Dir, ".conflicts"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, conflictRecordSuffix) {
			recordPath = path
		}
		return nil
	})
	if recordPath == "" {
		t.Fatal("setup: no conflict record found")
	}
	if err := os.WriteFile(recordPath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConflictRecords(c); err == nil {
		t.Error("corrupt conflict record should be reported")
	}
	a.setActivity(activitySync)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("冲突副本读取失败") {
		t.Errorf("sidebar did not show the read failure: %v", tt.Texts())
	}
}

// The sidebar lists an unresolved persisted conflict and hides it once handled.
func TestSidebarListsAndHandlesConflictCopy(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.setActivity(activitySync)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("冲突副本") || !tt.HasText(recs[0].Name) {
		t.Fatalf("sidebar missing conflict copy: %v", tt.Texts())
	}
	if err := tt.Click("冲突副本 " + recs[0].Name); err != nil {
		t.Fatalf("open copy: %v", err)
	}
	tt.Frame()
	if err := tt.Click(recs[0].Name + " 标为已处理"); err != nil {
		t.Fatalf("mark handled: %v", err)
	}
	tt.Frame()
	if tt.HasText("冲突副本") {
		t.Errorf("handled copy still shown: %v", tt.Texts())
	}
}

func countFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// A push conflict saves both the local copy and the server version, so the
// record has both sides to compare after a restart.
func TestPushConflictPersistsBothSides(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	a := newApp([]*collection{c})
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
	r := findRequestByUID(c, "api-1")
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	srv.conflictUpserts = true
	srv.serverPayload = payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/server"})
	rep := a.runSync(c, false, true)
	if rep.Conflicts != 1 {
		t.Fatalf("want one conflict, got %+v", rep)
	}
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("push conflict not persisted: %+v / %v", recs, err)
	}
	rec := recs[0]
	if rec.FromPull {
		t.Error("push conflict marked as from a pull")
	}
	if !strings.Contains(rec.Server, "api.example.com/server") {
		t.Errorf("record server side = %q", rec.Server)
	}
	if rec.LocalFile == "" || rec.ServerFile == "" {
		t.Errorf("both copies should be named: %+v", rec)
	}
	for _, rel := range []string{rec.LocalFile, rec.ServerFile} {
		if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("copy %s missing: %v", rel, err)
		}
	}
}
