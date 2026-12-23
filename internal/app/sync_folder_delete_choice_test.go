package app

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// folderChoiceCollection writes a non-empty folder tree:
//
//	满组/            (group-full)
//	  接口.yml       (api-1)
//	  子组/          (group-child)
//	    文档.md      (doc-1)
//	    子接口.yml   (api-2)
//	空组/            (group-empty)
func folderChoiceCollection(t *testing.T) *collection {
	t.Helper()
	c := syncTestCollection(t)
	write := func(rel, body string) {
		p := filepath.Join(c.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("满组/folder.yml", "info:\n  name: 满组\n  type: folder\nmeta:\n  uid: group-full\n")
	write("满组/接口.yml", "info:\n  name: 接口\n  type: http\n  seq: 1\nmeta:\n  uid: api-1\nhttp:\n  method: GET\n  url: 'https://x'\n")
	write("满组/子组/folder.yml", "info:\n  name: 子组\n  type: folder\nmeta:\n  uid: group-child\n")
	write("满组/子组/文档.md", "---\nuid: doc-1\nname: 文档\nseq: 1\n---\n正文\n")
	write("满组/子组/子接口.yml", "info:\n  name: 子接口\n  type: http\n  seq: 2\nmeta:\n  uid: api-2\nhttp:\n  method: GET\n  url: 'https://y'\n")
	write("空组/folder.yml", "info:\n  name: 空组\n  type: folder\nmeta:\n  uid: group-empty\n")
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// pendingUIDs lists the queued deletes in the order they were recorded.
func pendingUIDs(t *testing.T, c *collection) []string {
	t.Helper()
	list, err := loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(list.Pending))
	for _, p := range list.Pending {
		out = append(out, p.Type+":"+p.UID)
	}
	return out
}

// Deleting a non-empty folder without the cascade leaves the server alone: the
// safe default records no pending delete at all.
func TestNonEmptyFolderDeleteLocalOnlyRecordsNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := folderChoiceCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "https://sync.example.com")

	f := findFolderByUID(c, "group-full")
	if f == nil {
		t.Fatal("group-full not loaded")
	}
	trash, propagated, err := a.deleteFolderForSync(c, f, false)
	if err != nil {
		t.Fatal(err)
	}
	if trash == "" {
		t.Error("folder was not moved to the trash")
	}
	if propagated {
		t.Error("local-only delete must not claim propagation")
	}
	if got := pendingUIDs(t, c); len(got) != 0 {
		t.Errorf("pending deletes = %v, want none for a local-only delete", got)
	}
}

// The cascade queues the whole subtree, children before parents, and the next
// push deletes every one of them on the server.
func TestNonEmptyFolderCascadeQueuesSubtreeAndPushes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := folderChoiceCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	b := c.Binding
	b.Revs = map[string]int64{"group-full": 1, "group-child": 2, "api-1": 3, "api-2": 4, "doc-1": 5}
	b.Pushed = map[string]string{"api-1": "h", "api-2": "h", "doc:doc-1": "h", "group:group-child": "h", "group:group-full": "h"}
	if err := a.setSyncBinding(c, b); err != nil {
		t.Fatal(err)
	}

	f := findFolderByUID(c, "group-full")
	if f == nil {
		t.Fatal("group-full not loaded")
	}
	trash, propagated, err := a.deleteFolderForSync(c, f, true)
	if err != nil {
		t.Fatal(err)
	}
	if trash == "" || !propagated {
		t.Fatalf("cascade delete trash=%q propagated=%v, want a trashed, propagating delete", trash, propagated)
	}
	want := []string{"doc:doc-1", "api:api-2", "group:group-child", "api:api-1", "group:group-full"}
	got := pendingUIDs(t, c)
	if len(got) != len(want) {
		t.Fatalf("pending = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pending = %v, want %v (children must be queued before their parents)", got, want)
		}
	}

	// The deletion moved the files to the trash; reload like the UI does so the
	// in-memory tree and the disk agree before the push runs.
	c = reloadRoot(t, a, c)
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push after cascade delete: %v", rep.Errors)
	}
	ops := deleteOpsInPushes(srv.pushes)
	for _, want := range []struct{ typ, uid string }{
		{syncing.TypeAPI, "api-1"}, {syncing.TypeAPI, "api-2"},
		{syncing.TypeDoc, "doc-1"}, {syncing.TypeGroup, "group-child"}, {syncing.TypeGroup, "group-full"},
	} {
		if !hasDeleteOp(ops, want.typ, want.uid) {
			t.Errorf("delete op for %s %s missing: %+v", want.typ, want.uid, ops)
		}
	}
	if left := pendingUIDs(t, c); len(left) != 0 {
		t.Errorf("pending deletes not cleared after the push: %v", left)
	}
}

// An empty folder keeps the old behaviour: its delete propagates on its own,
// without going through the cascade flag.
func TestEmptyFolderStillPropagatesWithoutCascade(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := folderChoiceCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "https://sync.example.com")

	f := findFolderByUID(c, "group-empty")
	if f == nil {
		t.Fatal("group-empty not loaded")
	}
	if _, propagated, err := a.deleteFolderForSync(c, f, false); err != nil || !propagated {
		t.Fatalf("empty folder delete propagated=%v err=%v, want propagation", propagated, err)
	}
	if got := pendingUIDs(t, c); len(got) != 1 || got[0] != "group:group-empty" {
		t.Errorf("pending = %v, want only the empty group", got)
	}
}

// A failed local removal rolls the queued intents back, so a folder that is
// still on disk is never deleted from the server later.
func TestFolderCascadeRollsBackWhenLocalDeleteFails(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := folderChoiceCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "https://sync.example.com")

	orig := deleteFolder
	deleteFolder = func(*collection, *folder) (string, error) { return "", errors.New("磁盘只读") }
	defer func() { deleteFolder = orig }()

	f := findFolderByUID(c, "group-full")
	if f == nil {
		t.Fatal("group-full not loaded")
	}
	if _, _, err := a.deleteFolderForSync(c, f, true); err == nil {
		t.Fatal("expected the local delete failure to surface")
	}
	if got := pendingUIDs(t, c); len(got) != 0 {
		t.Errorf("pending = %v, want a rollback to an empty list", got)
	}
}

// The confirmation dialog only offers the cascade when it changes anything: a
// non-empty folder on a writable binding asks, an empty one keeps the plain
// confirm.
func TestConfirmDeleteFolderOffersCascadeOnlyWhenUseful(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := folderChoiceCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "https://sync.example.com")

	a.confirmDeleteFolder(c, findFolderByUID(c, "group-full"))
	if !a.folderDel.Open.Get() {
		t.Error("non-empty folder delete did not offer the cascade choice")
	}
	if a.folderDel.Remote != 5 {
		t.Errorf("cascade count = %d, want 5 (3 items + 2 nested groups)", a.folderDel.Remote)
	}
	if a.confirmOpen.Get() {
		t.Error("plain confirm opened together with the cascade choice")
	}

	// 1.0: Open is a *ui.Signal[bool] kept across runs, so clear the choice's
	// fields and close it instead of replacing the struct (which would drop
	// the signal the dialog binds); clearing the struct used to zero Open to
	// false, so set the kept signal to false too.
	sig := a.folderDel.Open
	a.folderDel = folderDeleteChoice{Open: sig}
	a.folderDel.Open.Set(false)
	a.confirmOpen.Set(false)
	a.confirmDeleteFolder(c, findFolderByUID(c, "group-empty"))
	if a.folderDel.Open.Get() {
		t.Error("empty folder delete should not ask about the server")
	}
	if !a.confirmOpen.Get() {
		t.Error("empty folder delete lost its confirmation")
	}
}
