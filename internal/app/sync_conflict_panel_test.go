package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// keptConflictFixture leaves the app in the state a pull produces when it keeps
// a local edit: the item is on disk with the local URL, the last report lists
// it as a conflict, and the server holds its own version.
func keptConflictFixture(t *testing.T) (*app, *collection, *syncServer) {
	t.Helper()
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

	if rep := a.runSync(c, true, false); rep.Kept != 1 {
		t.Fatalf("pull did not keep the local edit: %+v", rep)
	}
	c = reloadRoot(t, a, c)
	return a, c, srv
}

// "Use the server" writes the server version into the local file and closes the
// row, which is what a pull would have done had the edit been pushed first.
func TestUseServerConflictWritesServerVersion(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	rep := a.lastSyncReport
	if rep == nil || len(rep.ConflictsDetail) != 1 {
		t.Fatalf("want one conflict, got %+v", rep)
	}
	cf := rep.ConflictsDetail[0]
	if !cf.FromPull {
		t.Errorf("kept pull should be marked as from a pull: %+v", cf)
	}
	if !strings.Contains(cf.Local, "api.example.com/local") {
		t.Errorf("local side of the diff is wrong: %s", cf.Local)
	}
	if !strings.Contains(cf.Server, "api.example.com/server") {
		t.Errorf("server side of the diff is wrong: %s", cf.Server)
	}

	a.useServerConflict(c, 0)

	r := findRequestByUID(c, "api-1")
	if r == nil || r.URL != "https://api.example.com/server" {
		t.Errorf("server version not written: %+v", r)
	}
	if got := len(a.lastSyncReport.ConflictsDetail); got != 0 {
		t.Errorf("resolved conflict still listed: %d", got)
	}
	if a.lastSyncReport.Kept != 0 {
		t.Errorf("Kept = %d, want 0 after resolving", a.lastSyncReport.Kept)
	}
	if c.Binding.Pushed["api-1"] != syncRequestHash(r) {
		t.Error("push baseline not updated: the next run would push the same content again")
	}
}

// "Use mine" pushes the local version over the server's with base_rev 0, which
// is the server's "no baseline" case.
func TestUseLocalConflictPushesOverServer(t *testing.T) {
	a, c, srv := keptConflictFixture(t)
	before := len(srv.pushes)

	a.useLocalConflict(c, 0)

	if len(srv.pushes) != before+1 {
		t.Fatalf("want one push, got %d", len(srv.pushes)-before)
	}
	last := srv.pushes[len(srv.pushes)-1]
	if len(last.Ops) != 1 {
		t.Fatalf("want one op, got %+v", last.Ops)
	}
	op := last.Ops[0]
	if op.UID != "api-1" || op.BaseRev != 0 {
		t.Errorf("op = %+v, want uid api-1 with base_rev 0", op)
	}
	if !strings.Contains(string(op.Payload), "api.example.com/local") {
		t.Errorf("pushed the wrong version: %s", op.Payload)
	}
	if got := len(a.lastSyncReport.ConflictsDetail); got != 0 {
		t.Errorf("resolved conflict still listed: %d", got)
	}
	if c.Binding.Pushed["api-1"] == "" {
		t.Error("push baseline not recorded after overriding the server")
	}
	if c.Binding.Revs["api-1"] == 0 {
		t.Error("revision not recorded after overriding the server")
	}
}

// The panel draws the persisted conflict as an expandable row; clicking it
// reveals the same diff and actions the sidebar shows.
func TestSyncConflictCardRenders(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	for _, want := range []string{"待处理冲突", "冲突副本", recs[0].Name} {
		if !tt.HasText(want) {
			t.Errorf("panel is missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("冲突副本 " + recs[0].Name); err != nil {
		t.Fatalf("expand conflict: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"用我的", "用服务端", "查看差异"} {
		if !tt.HasText(want) {
			t.Errorf("expanded panel is missing %q: %v", want, tt.Texts())
		}
	}
}

// A conflict of a type this build cannot rewrite keeps its row but offers no
// actions, so the panel never promises a write it cannot do.
func TestSyncConflictRowOmitsActionsForVariables(t *testing.T) {
	a, _, _ := keptConflictFixture(t)
	a.lastSyncReport.ConflictsDetail = []syncConflict{
		{Kind: "variable", UID: "env-1:host", Name: "host", Reason: "base_rev stale"},
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	if !tt.HasText("变量") {
		t.Errorf("kind label missing: %v", tt.Texts())
	}
	if tt.HasText("用我的") {
		t.Error("a variable conflict must not offer a write this build cannot do")
	}
	if !tt.HasText("在对应面板核对后重新同步") {
		t.Error("variable conflict should point at the panel that owns it")
	}
}
