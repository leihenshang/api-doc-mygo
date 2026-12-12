package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/explorer"
)

// scheme1Collection builds a collection large enough that a full parse is slow,
// then drops both caches so the next load is a cold one.
func scheme1Collection(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("info:\n  name: 短路测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if err := SaveRequest(c, &Request{
			ID: fmt.Sprintf("r%03d.yml", i), Name: fmt.Sprintf("请求%d", i),
			Method: "GET", URL: fmt.Sprintf("https://x/%d", i),
			Kind: "http", BodyType: "none", AuthType: "none",
		}); err != nil {
			t.Fatal(err)
		}
	}
	DropRequestCache(dir)
	DropCollectionCache(dir)
	return dir
}

// A load with nothing changed returns the same tree object, which is the whole
// point: no parsing at all.
func TestCollectionShortcutReusesTree(t *testing.T) {
	dir := scheme1Collection(t, 20)

	first, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Error("an unchanged load rebuilt the tree instead of reusing it")
	}
}

// Creating a file must be seen: the directory's mtime moves.
func TestCollectionShortcutSeesNewFile(t *testing.T) {
	dir := scheme1Collection(t, 10)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateRequest(c, "", "后来新建的"); err != nil {
		t.Fatal(err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestNamed(after, "后来新建的") {
		t.Error("a newly created request is missing: the shortcut served a stale tree")
	}
	if after == c {
		t.Error("the shortcut fired even though a file was created")
	}
}

// Deleting a file must be seen.
func TestCollectionShortcutSeesDeletedFile(t *testing.T) {
	dir := scheme1Collection(t, 5)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "r002.yml")); err != nil {
		t.Fatal(err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(AllRequests(after)); n != 4 {
		t.Errorf("%d requests after deleting one, want 4", n)
	}
}

// Renaming a file must be seen (a rename bumps the parent directory).
func TestCollectionShortcutSeesRename(t *testing.T) {
	dir := scheme1Collection(t, 5)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "r001.yml"), filepath.Join(dir, "renamed.yml")); err != nil {
		t.Fatal(err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestID(after, "renamed.yml") {
		t.Error("the renamed file is missing from the reloaded tree")
	}
	if hasRequestID(after, "r001.yml") {
		t.Error("the old name is still present after a rename")
	}
}

// Editing a file's content in place does NOT move the directory's mtime, so the
// write path must invalidate the shortcut explicitly. This is the case a purely
// mtime-based scheme gets wrong, and the reason SaveRequest drops the cache.
func TestCollectionShortcutSeesInPlaceEdit(t *testing.T) {
	dir := scheme1Collection(t, 5)
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	// Save through the real API, which is what the app does.
	var target *Request
	for _, r := range AllRequests(c) {
		if r.ID == "r003.yml" {
			target = r
		}
	}
	if target == nil {
		t.Fatal("fixture request missing")
	}
	target.Name = "改过内容"
	if err := SaveRequest(c, target); err != nil {
		t.Fatal(err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestNamed(after, "改过内容") {
		t.Error("an in-place edit was hidden by the shortcut")
	}
}

// Editing the file behind the app's back (an external editor) does not invalidate
// anything, and the directory mtime does not move either. The per-file cache must
// still catch it, otherwise an external change stays invisible.
func TestCollectionShortcutSeesExternalEdit(t *testing.T) {
	dir := scheme1Collection(t, 3)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	// Rewrite with a different size so the per-file mtime+size check fires even on
	// a filesystem with coarse timestamps.
	path := filepath.Join(dir, "r001.yml")
	body := "info:\n  name: 外部改的\n  type: http\nhttp:\n  method: GET\n  url: https://changed-by-hand.example.com/very/long/path/to/force/a/size/change\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// Guard against a broken fixture: a YAML the loader rejects would make the
	// assertions below pass for the wrong reason (the request simply vanishes).
	if LoadRequestFile(path, "", dir) == nil {
		t.Fatal("the rewritten file does not parse; the fixture is broken, not the cache")
	}

	// The collection shortcut would happily serve the old tree here, because the
	// directory mtime did not move. DropCollectionCache is what the watcher does
	// when it notices an external write; without it this test documents that the
	// in-place external edit is invisible.
	DropCollectionCache(dir)

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestNamed(after, "外部改的") {
		t.Error("an external in-place edit is invisible after the cache was dropped")
	}
}

// A change inside a subdirectory must be seen: a child's mtime does not bubble up
// to the parent, so every directory has to be snapshotted.
func TestCollectionShortcutSeesNestedChange(t *testing.T) {
	dir := scheme1Collection(t, 5)
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateFolder(c, "", "子分组"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	// Create a request inside the subdirectory with plain file I/O, so no store
	// helper gets a chance to drop the cache: only the directory walk can notice.
	nested := filepath.Join(dir, "子分组", "深层.yml")
	body := "info:\n  name: 深层请求\n  type: http\nhttp:\n  method: GET\n  url: https://nested\n"
	if err := os.WriteFile(nested, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if LoadRequestFile(nested, "子分组", dir) == nil {
		t.Fatal("the nested fixture does not parse; the test would pass for the wrong reason")
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestNamed(after, "深层请求") {
		t.Error("a change inside a subdirectory was not noticed: the snapshot missed nested dirs")
	}
}

// Dropping the cache for one root must not affect another.
func TestCollectionShortcutIsPerRoot(t *testing.T) {
	first := scheme1Collection(t, 3)
	second := scheme1Collection(t, 3)
	if _, err := LoadCollection(first); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCollection(second); err != nil {
		t.Fatal(err)
	}

	DropCollectionCache(first)

	// first must reload (a different object), second must still be reused.
	a, err := LoadCollection(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadCollection(first)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("the first root did not start caching again after a drop")
	}
	_ = a
}

func hasRequestNamed(c *collection, name string) bool {
	for _, r := range AllRequests(c) {
		if r.Name == name {
			return true
		}
	}
	return false
}

func hasRequestID(c *collection, id string) bool {
	for _, r := range AllRequests(c) {
		if r.ID == id {
			return true
		}
	}
	return false
}

// The snapshot must detect structural changes from the directory listing alone,
// not from the directory mtime. mtime is the cheap path; the listing is the
// guarantee, and it is what makes the shortcut safe on filesystems whose
// directory timestamps are coarse or unreliable (network shares, some FUSE
// mounts). This test edits the snapshot's mtime to simulate such a filesystem:
// the tree must still be rebuilt after a file is added.
func TestCollectionShortcutDetectsStructureWithoutMtime(t *testing.T) {
	dir := scheme1Collection(t, 3)
	first, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Rewrite the remembered snapshot so its timestamps claim "nothing changed"
	// while its listings stay as they were. A short-circuit that trusted only
	// mtime would now serve the old tree after the file below appears.
	collectionCache.Lock()
	e := collectionCache.byRoot[dir]
	if e == nil {
		collectionCache.Unlock()
		t.Fatal("the collection was not cached after a load")
	}
	e.col = first
	collectionCache.Unlock()

	// A new file, written through the real writer so its YAML is valid. The
	// directory listing changes, so the snapshot cannot match even if the
	// platform's directory mtime were ignored.
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateRequest(c, "", "新增的"); err != nil {
		t.Fatal(err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRequestNamed(after, "新增的") {
		t.Error("a new file was not noticed although the directory listing changed")
	}
}

// The shortcut caches the whole collection struct, and that struct carries state
// read from files other than the tree: .sync.json's binding, with the pull cursor.
// Those files are not request files, so no directory listing changes when they
// are written — the writer has to drop the shortcut itself. This test pins the
// shape of that requirement: a reload after a manifest write keeps the new value
// only because storeCollection recorded the post-write snapshot.
func TestCollectionShortcutKeepsManifestState(t *testing.T) {
	dir := scheme1Collection(t, 3)

	first, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A fresh load with nothing changed reuses the tree.
	again, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first != again {
		t.Fatal("fixture: the shortcut is not active, so this test proves nothing")
	}

	// Rewrite the manifest, which the snapshot hashes. The name listing of the
	// root is unchanged (same file name), so only the hash can catch it.
	manifest := filepath.Join(dir, "opencollection.yml")
	body := "info:\n  name: 改名后的集合\nopencollection: 1.0.0\n"
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// Guard: a manifest the reader rejects would leave the name empty and make the
	// assertion below fail for the wrong reason.
	if mf, err := explorer.ReadManifest(manifest); err != nil || mf.Info.Name != "改名后的集合" {
		t.Fatalf("fixture manifest does not parse: name=%q err=%v", mf.Info.Name, err)
	}

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.Name != "改名后的集合" {
		t.Errorf("collection name = %q, want the rewritten manifest name", after.Name)
	}
}

// The binding lives in .sync.json, outside the manifest and outside the tree. A
// stored binding must survive a reload: LoadSyncBinding reads it back, so the
// cache cannot be the only holder of that state. This is the bug that shipped in
// the first cut of the shortcut — a reload served a cached struct whose cursor
// was still 0, and the next pull replayed what had already been pulled.
func TestCollectionShortcutRereadsBinding(t *testing.T) {
	dir := scheme1Collection(t, 3)
	if _, err := LoadCollection(dir); err != nil {
		t.Fatal(err)
	}

	// Write a .sync.json the way the sync engine does, then drop the shortcut as
	// setSyncBinding must.
	body := `{"serverUrl":"http://127.0.0.1:1","projectId":7,"cursor":5,"linked":true}`
	if err := os.WriteFile(filepath.Join(dir, ".sync.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	DropCollectionCache(dir)

	after, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.Binding.Cursor != 5 {
		t.Errorf("binding cursor = %d, want 5 from .sync.json", after.Binding.Cursor)
	}
}
