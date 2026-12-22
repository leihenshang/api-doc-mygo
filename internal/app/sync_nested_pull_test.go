package app

import (
	"net/http/httptest"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// Pulling a parent and child group in one page must keep the child nested and
// place later requests under it: the refresh after creating the parent has to
// update the caller's tree instead of only swapping a.collections.
func TestPullNestedGroupsKeepsHierarchy(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 3}
	srv.items = []syncing.Item{
		{Type: syncing.TypeGroup, UID: "g-parent", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "父分组"})},
		{Type: syncing.TypeGroup, UID: "g-child", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{Title: "子分组", PID: "g-parent"})},
		{Type: syncing.TypeAPI, UID: "api-child", Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{
			Name: "子分组接口", Method: "GET", URL: "https://example.test/child", GroupUID: "g-child",
		})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	live := a.collectionByDir(c.Dir)
	if live == nil {
		t.Fatal("collection missing after pull")
	}
	parent := findFolderByName(live, "父分组")
	if parent == nil {
		t.Fatal("parent folder missing")
	}
	if len(parent.Children) != 1 || parent.Children[0].Name != "子分组" {
		t.Fatalf("child folder is not nested under parent: %+v", parent.Children)
	}
	r := findRequestByUID(live, "api-child")
	if r == nil {
		t.Fatal("request missing after pull")
	}
	if r.Folder != parent.Children[0].Path {
		t.Errorf("request folder = %q, want child path %q", r.Folder, parent.Children[0].Path)
	}
}

func findFolderByName(col *collection, name string) *folder {
	var walk func([]*folder) *folder
	walk = func(fs []*folder) *folder {
		for _, f := range fs {
			if f.Name == name {
				return f
			}
			if got := walk(f.Children); got != nil {
				return got
			}
		}
		return nil
	}
	if col == nil {
		return nil
	}
	return walk(col.Folders)
}
