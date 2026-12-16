package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A root bound to a remote shows its mode badge in the tree; a plain local
// root shows none. The badge follows .sync.json on disk.
func TestRootSyncBadge(t *testing.T) {
	c := testDiskCollection(t)
	if label, _ := syncBadge(c); label != "" {
		t.Fatalf("local root badge = %q, want none", label)
	}

	if err := saveSyncBinding(c.Dir, syncBinding{Linked: true, Mode: syncModeManual, ServerURL: "https://sync.example.com", ProjectID: 1}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if label, ro := syncBadge(reloaded); label != "云端 · 手动" || ro {
		t.Fatalf("cloud badge = %q readOnly=%v", label, ro)
	}

	a := newApp([]*collection{reloaded})
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("云端 · 手动") {
		t.Fatalf("badge not drawn: %q", tt.Texts())
	}

	// A read-only binding is marked read-only in the badge.
	if err := saveSyncBinding(c.Dir, syncBinding{Linked: true, Mode: syncModeManual, ReadOnly: true, ServerURL: "https://sync.example.com", ProjectID: 1}); err != nil {
		t.Fatal(err)
	}
	reloaded, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if label, ro := syncBadge(reloaded); label != "云端 · 手动 · 只读" || !ro {
		t.Fatalf("read-only badge = %q readOnly=%v", label, ro)
	}

	// Unbinding removes the file and the badge.
	if err := clearSyncBinding(c.Dir); err != nil {
		t.Fatal(err)
	}
	reloaded, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := syncBadge(reloaded); label != "" {
		t.Fatalf("badge after unbind = %q", label)
	}
}

// A broken .sync.json degrades to local instead of hiding the collection.
func TestBrokenSyncBindingIsIgnored(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, syncBindingFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatalf("load failed on broken binding: %v", err)
	}
	if label, _ := syncBadge(reloaded); label != "" {
		t.Errorf("badge = %q, want none", label)
	}
	if len(allRequests(reloaded)) != 0 && len(reloaded.Requests) == 0 {
		t.Errorf("requests missing after broken binding: %+v", reloaded)
	}
}

// Startup folds every root and folder, and expanding one is not persisted.
func TestStartupCollapsedAndSessionOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 折叠集合\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "分组"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "分组", "folder.yml"), []byte("info:\n  name: 分组\n  seq: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "分组", "req.yml"), []byte(
		"info:\n  name: 分组请求\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: 'http://example.com'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	if a.branchOpen(collectionKey(c)) {
		t.Error("root should start collapsed")
	}
	f := c.Folders[0]
	if a.branchOpen(folderKey(c, f)) {
		t.Error("folder should start collapsed")
	}

	tt := ui.NewTester(a.view, 1120, 760)
	if _, ok := tt.Find("请求行 分组请求"); ok {
		t.Fatal("collapsed root should not draw its rows")
	}
	if err := tt.Click("集合行 折叠集合"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("分组行 分组"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("请求行 分组请求"); !ok {
		t.Fatalf("expanded rows missing: %q", tt.Texts())
	}

	// remember() persists the workspace, but never the folded state: a
	// relaunch must start folded again even though the user expanded.
	a.persist = true
	t.Setenv("XDG_CONFIG_HOME", dir)
	a.remember()
	st, ok := loadSession()
	if !ok || len(st.Collections) != 1 {
		t.Fatalf("session = %+v (ok=%v)", st, ok)
	}
	again := newApp([]*collection{c})
	if again.branchOpen(collectionKey(c)) {
		t.Error("relaunch should start collapsed again")
	}
}

// expandAll still opens everything for the current session, including a root
// that started folded.
func TestExpandAllAfterStartupCollapse(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "分组"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	f := c.Folders[0]
	if a.branchOpen(collectionKey(c)) || a.branchOpen(folderKey(c, f)) {
		t.Fatal("root and folder should start folded")
	}
	a.expandAll()
	if !a.branchOpen(collectionKey(c)) || !a.branchOpen(folderKey(c, f)) {
		t.Error("expandAll should open the root and the folder")
	}
}
