package app

import (
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/store"
)

// Scope settings round-trip through opencollection.yml and folder.yml, and a
// request inherits the effective scope (collection overridden by folder).
func TestScopeSettingsRoundTripAndInheritance(t *testing.T) {
	dir := t.TempDir()
	manifest := "info:\n  name: 范围测试\nopencollection: 1.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// A folder with a folder.yml and one request.
	folderDir := filepath.Join(dir, "分组")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folderDir, "folder.yml"), []byte("info:\n  name: 分组\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := "info:\n  name: 请求\n  type: http\nhttp:\n  method: GET\n  url: https://example.com\n"
	if err := os.WriteFile(filepath.Join(folderDir, "请求.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Collection scope: one header + one param + a pre script.
	if err := store.SaveCollectionScope(c.Dir, &ScopeDefaults{
		Params:    []KV{{Name: "page", Value: "1", Enabled: true}},
		Headers:   []KV{{Name: "X-Collection", Value: "yes", Enabled: true}},
		ScriptPre: "// collection",
	}); err != nil {
		t.Fatalf("save collection scope: %v", err)
	}

	// Folder scope overrides the header and adds its own param.
	folderPath := filepath.Join(dir, "分组")
	if err := store.SaveFolderScope(folderPath, &ScopeDefaults{
		Params:  []KV{{Name: "page", Value: "2", Enabled: true}, {Name: "size", Value: "10", Enabled: true}},
		Headers: []KV{{Name: "X-Folder", Value: "yes", Enabled: true}},
	}); err != nil {
		t.Fatalf("save folder scope: %v", err)
	}

	// Reload and check the effective defaults on the request.
	c2, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got *Request
	for _, f := range c2.Folders {
		if len(f.Requests) > 0 {
			got = f.Requests[0]
		}
	}
	if got == nil {
		t.Fatal("request not loaded")
	}
	// Folder headers merge over the collection's by name: the folder's row is
	// added, the collection's non-colliding rows stay. A folder adding one
	// header used to replace the whole list and drop the collection's 公共
	// header for every request under it.
	if !hasKV(got.DefaultHeaders, "X-Folder", "yes") {
		t.Errorf("folder header not inherited: %+v", got.DefaultHeaders)
	}
	if !hasKV(got.DefaultHeaders, "X-Collection", "yes") {
		t.Errorf("collection header should be kept alongside the folder's: %+v", got.DefaultHeaders)
	}
	// Params: folder params win.
	if !hasKV(got.DefaultParams, "size", "10") || !hasKV(got.DefaultParams, "page", "2") {
		t.Errorf("folder params not inherited: %+v", got.DefaultParams)
	}
	// Collection pre-script still applies when the folder set none.
	if got.DefaultScriptPre != "// collection" {
		t.Errorf("collection script not inherited: %q", got.DefaultScriptPre)
	}

	// The blocks survive a rewrite: reading the manifest still finds the scope.
	if s := store.LoadCollectionScope(dir); s == nil || len(s.Headers) == 0 {
		t.Errorf("collection scope lost after reload: %+v", s)
	}
}

func hasKV(rows []KV, name, value string) bool {
	for _, r := range rows {
		if r.Name == name && r.Value == value {
			return true
		}
	}
	return false
}

// A folder that has no folder.yml on disk (hand-made, dragged in, or made from
// request files alone) must still accept scope settings: the file is created on
// save instead of the save failing with the OS's "no such file". This is the
// "无法保存分组属性" report.
func TestFolderScopeSavesWithoutFolderYml(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("info:/n  name: 无清单分组\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	folderDir := filepath.Join(dir, "裸目录")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A request file is enough to make the directory a folder in the tree; the
	// folder.yml itself is what is missing.
	if err := os.WriteFile(filepath.Join(folderDir, "请求.yml"),
		[]byte("info:/n  name: 请求\nhttp:/n  method: GET\n  url: http://x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folderDir, "folder.yml")); !os.IsNotExist(err) {
		t.Fatalf("setup: folder.yml should be absent, stat err = %v", err)
	}

	want := &ScopeDefaults{ScriptPre: "pm.test(\"裸目录\")"}
	if err := store.SaveFolderScope(folderDir, want); err != nil {
		t.Fatalf("SaveFolderScope on a folder without folder.yml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folderDir, "folder.yml")); err != nil {
		t.Fatalf("folder.yml was not created: %v", err)
	}
	got := store.LoadFolderScope(folderDir)
	if got == nil || got.ScriptPre != want.ScriptPre {
		t.Fatalf("roundtrip = %+v, want ScriptPre %q", got, want.ScriptPre)
	}
}
