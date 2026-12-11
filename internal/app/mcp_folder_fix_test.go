package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

// mcpFixApp returns an app with one writable collection that has a folder
// carrying a uid, so the cases below can address it the way a copied prompt
// does: by uid, not by path.
func mcpFixApp(t *testing.T) (*app, []mcp.Tool) {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "info:\n  name: 修复测试\nmeta:\n  uid: collection-900\nopencollection: 1.0.0\n")
	write("api接口/folder.yml", "info:\n  name: api接口\n  type: folder\nmeta:\n  uid: folder-777\n")
	// 空分组：用来区分「分组存在但没有请求」与「分组不存在」。
	write("空分组/folder.yml", "info:\n  name: 空分组\n  type: folder\nmeta:\n  uid: folder-888\n")

	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	return a, a.mcpTools(mcp.NewServer())
}

// current returns the collection the app holds now. Write tools reload the tree,
// which replaces a.collections entries, so a collection pointer captured before
// a write is stale and would under-report what is on disk.
func current(t *testing.T, a *app) *collection {
	t.Helper()
	if len(a.collections) == 0 {
		t.Fatal("no collection open")
	}
	return a.collections[0]
}

// The write tools take a folder id, the way create/rename/delete took a path
// before: a caller that copied folder-777 from a prompt can use it directly.
func TestMCPFolderWritesAcceptUID(t *testing.T) {
	a, tools := mcpFixApp(t)

	// create_folder with a uid parent.
	out, err := mcpInvoke(t, tools, "create_folder", map[string]any{
		"collection": "collection-900", "name": "子分组", "parent": "folder-777",
	})
	if err != nil {
		t.Fatalf("create_folder under uid parent: %v", err)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		t.Fatalf("create_folder returned non-JSON %q: %v", out, err)
	}
	if created["path"] != "api接口/子分组" {
		t.Errorf("created path = %v, want api接口/子分组", created["path"])
	}

	// rename_folder by uid, and the result reports the id it now has.
	out, err = mcpInvoke(t, tools, "rename_folder", map[string]any{
		"collection": "collection-900", "path": "folder-888", "name": "改个名",
	})
	if err != nil {
		t.Fatalf("rename_folder by uid: %v", err)
	}
	if !strings.Contains(out, "改个名") || !strings.Contains(out, "path") {
		t.Errorf("rename_folder result = %s, want the new name and a path", out)
	}

	// move_request into a folder by uid.
	if _, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"collection": "collection-900", "folder": "api接口", "method": "GET",
		"url": "https://api.example.com/ping", "name": "探活",
	}); err != nil {
		t.Fatalf("seed request: %v", err)
	}
	reqs := allRequests(current(t, a))
	if len(reqs) != 1 {
		t.Fatalf("seed produced %d requests", len(reqs))
	}
	if _, err := mcpInvoke(t, tools, "move_request", map[string]any{
		"collection": "collection-900", "id": reqs[0].UID, "folder": "folder-777",
	}); err != nil {
		t.Fatalf("move_request to uid folder: %v", err)
	}

	// delete_folder by uid.
	if _, err := mcpInvoke(t, tools, "delete_folder", map[string]any{
		"collection": "collection-900", "path": "folder-777",
	}); err != nil {
		t.Fatalf("delete_folder by uid: %v", err)
	}
}

// A folder id that does not exist must be an error, not an empty list: with []
// the caller cannot tell "this folder is empty" from "I passed a wrong id".
func TestMCPListRequestsDistinguishesMissingFolder(t *testing.T) {
	_, tools := mcpFixApp(t)

	// An existing but empty folder is a success with zero rows.
	out, err := mcpInvoke(t, tools, "list_requests", map[string]any{
		"collection": "collection-900", "folder": "空分组",
	})
	if err != nil {
		t.Fatalf("empty folder should not error: %v", err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("empty folder returned %q, want []", out)
	}

	// A folder that cannot be resolved is an error.
	if _, err := mcpInvoke(t, tools, "list_requests", map[string]any{
		"collection": "collection-900", "folder": "不存在的分组",
	}); err == nil {
		t.Error("a missing folder returned no error; empty and missing are indistinguishable")
	}

	// The folder can also be named by uid.
	if _, err := mcpInvoke(t, tools, "list_requests", map[string]any{
		"collection": "collection-900", "folder": "folder-888",
	}); err != nil {
		t.Errorf("list_requests by folder uid: %v", err)
	}
}

// Two interfaces on one path that differ only by a query parameter are different
// requests. Matching on the bare URL made the second upsert overwrite the first.
func TestMCPUpsertKeepsRequestsThatDifferByQuery(t *testing.T) {
	a, tools := mcpFixApp(t)

	upsert := func(action string) {
		t.Helper()
		if _, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
			"collection": "collection-900", "folder": "api接口", "method": "GET",
			"url": "https://api.example.com/tasks", "name": "任务" + action,
			"params": []map[string]any{{"name": "action", "value": action}},
		}); err != nil {
			t.Fatalf("upsert %s: %v", action, err)
		}
	}

	upsert("list_network")
	upsert("list_equipment")

	reqs := allRequests(current(t, a))
	if len(reqs) != 2 {
		t.Fatalf("%d requests after two distinct actions, want 2: the query string must be part of the identity", len(reqs))
	}

	// The same action imported again is the same interface, not a third one.
	upsert("list_network")
	if n := len(allRequests(current(t, a))); n != 2 {
		t.Errorf("%d requests after re-importing one action, want 2 (upsert must stay idempotent)", n)
	}
}

// A query typed straight into the URL and the same query in the params table
// describe one interface, so the match must not create a second copy.
func TestMCPUpsertMatchesURLQueryAgainstParams(t *testing.T) {
	a, tools := mcpFixApp(t)

	if _, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"collection": "collection-900", "folder": "api接口", "method": "GET",
		"url": "https://api.example.com/tasks?action=list_network", "name": "任务一",
	}); err != nil {
		t.Fatal(err)
	}
	out, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"collection": "collection-900", "folder": "api接口", "method": "GET",
		"url": "https://api.example.com/tasks", "name": "任务一",
		"params": []map[string]any{{"name": "action", "value": "list_network"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "updated") && !strings.Contains(out, "unchanged") {
		t.Errorf("upsert result = %s, want updated/unchanged rather than a second copy", out)
	}
	if n := len(allRequests(current(t, a))); n != 1 {
		t.Errorf("%d requests, want 1: the query is the same interface either way", n)
	}
}
