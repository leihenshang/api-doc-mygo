package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// reloadRoot follows the object the app holds after a pull rewrote the tree:
// LoadCollection builds a new one, and the pointer a test started with keeps
// only the items that were there before.
func reloadRoot(t *testing.T, a *app, c *collection) *collection {
	t.Helper()
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatalf("reload %s: %v", c.Dir, err)
	}
	if len(a.collections) > 0 {
		a.collections[0] = nc
	}
	return nc
}

// A pull must not overwrite an edit this device made but never pushed: nothing
// tells the user, so the edit would vanish with no copy. The server version is
// kept beside it instead, and the revision is recorded so the next push carries
// the right base_rev rather than conflicting forever.
func TestSyncPullKeepsUnpushedLocalEdit(t *testing.T) {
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

	// Pull the item, then push it unchanged, which records the baseline hash
	// that later tells "edited locally" from "never touched".
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("first pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	if _, ok := c.Binding.Pushed["api-1"]; !ok {
		t.Fatalf("no push baseline recorded: %+v", c.Binding.Pushed)
	}

	// Local edit, not pushed yet.
	r := findRequestByUID(c, "api-1")
	if r == nil {
		t.Fatal("api-1 was not created by the pull")
	}
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}

	// A teammate changes the same item on the server.
	srv.items[0].ItemRev = 5
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表", Method: "GET", URL: "https://api.example.com/server",
	})
	srv.cursor = 5

	rep := a.runSync(c, true, false)
	if rep.Kept != 1 {
		t.Errorf("Kept = %d, want 1 (report %+v)", rep.Kept, rep)
	}
	c = reloadRoot(t, a, c)
	r = findRequestByUID(c, "api-1")
	if r == nil {
		t.Fatal("api-1 disappeared")
	}
	if r.URL != "https://api.example.com/local" {
		t.Errorf("pull overwrote the local edit: url = %q", r.URL)
	}

	copies, _ := filepath.Glob(filepath.Join(c.Dir, ".conflicts", "*", "*.server.*.json"))
	if len(copies) != 1 {
		t.Fatalf("want one server copy, got %v", copies)
	}
	data, err := os.ReadFile(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "api.example.com/server") {
		t.Errorf("server copy does not hold the server version: %s", data)
	}

	// The revision the server reported must be recorded now: without it every
	// later push of this item would conflict for good.
	if got := c.Binding.Revs["api-1"]; got != 5 {
		t.Errorf("Revs[api-1] = %d, want 5", got)
	}

	// A kept edit waits for the user to choose a side; a plain push in the
	// same or a later run must not silently upload it over the server version.
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push after keep: %v", rep.Errors)
	}
	if len(srv.pushes) != before {
		t.Fatalf("kept edit was pushed before the user chose a side: %+v", srv.pushes[before:])
	}
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("conflict record = %+v / %v", recs, err)
	}
	if recs[0].ServerRev != 5 {
		t.Errorf("conflict server rev = %d, want 5", recs[0].ServerRev)
	}
	// Choosing "use mine" pushes the local edit over the server version.
	a.useLocalConflictRecord(c, recs[0])
	if len(srv.pushes) == before {
		t.Fatal("use mine did not push the local edit")
	}
	var seen bool
	for _, op := range srv.pushes[len(srv.pushes)-1].Ops {
		if op.Type == "api" && op.UID == "api-1" {
			seen = true
			if !strings.Contains(string(op.Payload), "api.example.com/local") {
				t.Errorf("push lost the local edit: %s", op.Payload)
			}
		}
	}
	if !seen {
		t.Errorf("api-1 missing from the push: %+v", srv.pushes[len(srv.pushes)-1])
	}
}

// The same protection for a document, whose copy is markdown rather than JSON.
func TestSyncPullKeepsUnpushedLocalDoc(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{{
		Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 服务端第一版\n", DocSeq: 1}),
	}}
	srv.cursor = 1

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("first pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}

	d := findDocByUID(c, "doc-1")
	if d == nil {
		t.Fatal("doc-1 was not created by the pull")
	}
	d.Content = "# 本地改过的内容\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}

	srv.items[0].ItemRev = 4
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 服务端第二版\n", DocSeq: 1})
	srv.cursor = 4

	rep := a.runSync(c, true, false)
	if rep.Kept != 1 {
		t.Errorf("Kept = %d, want 1 (report %+v)", rep.Kept, rep)
	}
	c = reloadRoot(t, a, c)
	if d = findDocByUID(c, "doc-1"); d == nil || !strings.Contains(d.Content, "本地改过") {
		t.Errorf("pull overwrote the local document: %+v", d)
	}

	copies, _ := filepath.Glob(filepath.Join(c.Dir, ".conflicts", "*", "*.server.*.md"))
	if len(copies) != 1 {
		t.Fatalf("want one server copy, got %v", copies)
	}
	data, err := os.ReadFile(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "服务端第二版") {
		t.Errorf("server copy does not hold the server version: %s", data)
	}
	if got := c.Binding.Revs["doc-1"]; got != 4 {
		t.Errorf("Revs[doc-1] = %d, want 4", got)
	}
}

// A pull records the push baseline for what it lands, so a device that has
// only ever pulled still detects its later local edit as unpushed: the next
// pull keeps it and saves the server copy instead of silently overwriting it.
// (Before this baseline, "never pushed" meant "never edited" and dropped the
// edit with no conflict record.)
func TestSyncPullKeepsEditAfterOnlyPull(t *testing.T) {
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
	if _, ok := c.Binding.Pushed["api-1"]; !ok {
		t.Fatalf("a pull must record the push baseline: %+v", c.Binding.Pushed)
	}
	// No push: edit locally right after the pull.
	r := findRequestByUID(c, "api-1")
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}

	srv.items[0].ItemRev = 3
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/server"})
	srv.cursor = 3

	if rep := a.runSync(c, true, false); rep.Kept != 1 {
		t.Errorf("Kept = %d, want 1 (the local edit after a pull must not vanish)", rep.Kept)
	}
	c = reloadRoot(t, a, c)
	if r = findRequestByUID(c, "api-1"); r == nil || r.URL != "https://api.example.com/local" {
		t.Errorf("local edit was lost: %+v", r)
	}
	copies, _ := filepath.Glob(filepath.Join(c.Dir, ".conflicts", "*", "*.server.*.json"))
	if len(copies) != 1 {
		t.Fatalf("want the server copy saved, got %v", copies)
	}
	if rec, ok := muConflict(t, c, syncing.TypeAPI, "api-1"); !ok || !rec.FromPull {
		t.Errorf("kept edit should have a from-pull conflict record: %+v", rec)
	}
}

// requestDiffers compares only what the server owns, so a partial payload is
// never reported as a change and an empty one never rewrites the file.
func TestRequestDiffersComparesServerFields(t *testing.T) {
	r := &Request{Name: "用户列表", Method: "GET", URL: "/x"}
	if requestDiffers(r, syncing.Payload{Name: "用户列表", Method: "GET", URL: "/x"}) {
		t.Error("an identical payload reported as different")
	}
	if requestDiffers(r, syncing.Payload{}) {
		t.Error("an empty payload reported as different")
	}
	if !requestDiffers(r, syncing.Payload{URL: "/y"}) {
		t.Error("a changed URL was not detected")
	}
	if !requestDiffers(r, syncing.Payload{Extra: `{"summary":"新的说明"}`}) {
		t.Error("a changed extra was not detected")
	}
}

// A server revision that repeats what the local file already holds must not
// rewrite it: the pull applies nothing and the report says so.
func TestSyncPullSkipsUnchangedItem(t *testing.T) {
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

	// Same content, new revision — a no-op edit on the server.
	srv.items[0].ItemRev = 6
	srv.cursor = 6

	rep := a.runSync(c, true, false)
	if rep.Pulled != 1 {
		t.Errorf("Pulled = %d, want 1", rep.Pulled)
	}
	if rep.Applied != 0 || rep.Kept != 0 {
		t.Errorf("an unchanged item was applied again: %+v", rep)
	}
	if got := c.Binding.Revs["api-1"]; got != 6 {
		t.Errorf("Revs[api-1] = %d, want 6 (a repeat still counts as the current revision)", got)
	}
}

// A variable push now carries the revision the pull recorded, so changing a
// variable on both sides conflicts instead of silently overwriting.
func TestVariablePushCarriesBaseRev(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{
		{Type: "variable_env", UID: "env-1", Op: "upsert", ItemRev: 4, Payload: payloadJSON(t, syncing.Payload{Name: "dev"})},
		{Type: "variable", UID: "env-1:host", Op: "upsert", ItemRev: 5, Payload: payloadJSON(t, syncing.Payload{Scope: syncing.VarScopeProject, EnvUID: "env-1", Name: "host", Value: "https://v1"})},
	}
	srv.cursor = 5
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)

	env := c.Envs["dev"]
	if env == nil {
		t.Fatalf("env missing: %+v", c.EnvOrder)
	}
	for i := range env.Vars {
		if env.Vars[i].Name == "host" {
			env.Vars[i].Value = "https://v2"
		}
	}
	if err := saveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	var seen bool
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "variable" && op.UID == "env-1:host" {
				seen = true
				if op.BaseRev != 5 {
					t.Errorf("variable base_rev = %d, want the pulled revision 5", op.BaseRev)
				}
			}
		}
	}
	if !seen {
		t.Error("the changed variable was not pushed")
	}
}
