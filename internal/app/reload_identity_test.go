package app

import (
	"os"
	"path/filepath"
	"testing"
)

// collectionIndex must find a collection even when the pointer it is given is
// stale, which is the state every caller is in right after a reload replaced the
// struct. Comparing pointers found nothing and the update was dropped silently.
func TestCollectionIndexMatchesAfterReload(t *testing.T) {
	a, col := diskCollectionApp(t)

	before := col // the pointer a caller captured
	// forceReloadCollection, not reloadCollection: the structural shortcut is
	// allowed to hand back the same tree when nothing changed, and this test is
	// about locating a stale pointer, not about whether a rebuild happened.
	a.forceReloadCollection(col)
	if len(a.collections) != 1 {
		t.Fatalf("collection list changed size: %d", len(a.collections))
	}

	// The stale pointer must still resolve to the live slot, whether or not the
	// reload replaced the struct.
	if got := a.collectionIndex(before); got != 0 {
		t.Errorf("collectionIndex(stale) = %d, want 0", got)
	}
	if got := a.collectionIndex(a.collections[0]); got != 0 {
		t.Errorf("collectionIndex(current) = %d, want 0", got)
	}
	// And the stale pointer must not resolve to a slot after the root is gone.
	if got := a.collectionIndex(&collection{Dir: filepath.Join(t.TempDir(), "不存在")}); got != -1 {
		t.Errorf("collectionIndex(unknown) = %d, want -1", got)
	}
}

// A write through a stale pointer must land on the live collection instead of
// being dropped: two concurrent MCP writes used to lose one of the reloads.
func TestReloadThroughStalePointerKeepsNewTree(t *testing.T) {
	a, col := diskCollectionApp(t)
	stale := col

	// Write a request, then reload through the stale pointer. Before the Dir-based
	// match this reload found no slot and the new tree was thrown away.
	if _, err := createRequest(col, "", "新增"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := a.reloadCollectionForTest(stale); err != nil {
		t.Fatalf("reload: %v", err)
	}

	live := a.collections[0]
	found := false
	for _, r := range allRequests(live) {
		if r.Name == "新增" {
			found = true
		}
	}
	if !found {
		t.Error("the request written before the reload is not in the live tree: the reload was dropped")
	}
}

// Closing a collection through a stale pointer must still close it, not be a
// silent no-op that leaves a root the user thinks is gone.
func TestCloseCollectionThroughStalePointer(t *testing.T) {
	a, col := diskCollectionApp(t)
	second := demoCollection()
	second.Name = "第二个"
	a.collections = append(a.collections, second)

	stale := col
	if _, err := a.reloadCollectionForTest(col); err != nil {
		t.Fatalf("reload: %v", err)
	}

	a.closeCollection(stale)

	if len(a.collections) != 1 {
		t.Fatalf("%d collections after closing through a stale pointer, want 1", len(a.collections))
	}
	if a.collections[0].Name != "第二个" {
		t.Errorf("closed the wrong collection, left %q", a.collections[0].Name)
	}
}

// diskCollectionApp returns an app with one disk-backed collection, which is what
// the reload path needs (a collection with no Dir cannot be reloaded).
func diskCollectionApp(t *testing.T) (*app, *collection) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("info:\n  name: 重载测试\nmeta:\n  uid: collection-reload\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return newApp([]*collection{c}), c
}

// reloadCollectionForTest rebuilds unconditionally and returns the new tree, so a
// test can assert that the swap happened. reloadCollection itself may legitimately
// hand back the cached tree when the directory is unchanged, which would make
// "did the stale pointer still resolve" untestable.
func (a *app) reloadCollectionForTest(col *collection) (*collection, error) {
	if col == nil || col.Dir == "" {
		return nil, nil
	}
	dropCollectionCache(col.Dir)
	nc, err := loadCollection(col.Dir)
	if err != nil {
		return nil, err
	}
	if i := a.collectionIndex(col); i >= 0 {
		a.collections[i] = nc
	}
	return nc, nil
}
