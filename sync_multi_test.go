package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// multiSourceCollection writes a collection whose .sync.json carries two
// sources, the way a directory bound to two projects looks on disk.
func multiSourceCollection(t *testing.T, dir string) *collection {
	t.Helper()
	a := &app{}
	col := &collection{Name: "双源", Dir: dir}
	b := syncBinding{
		Linked: true, ServerURL: "https://one.example.com", ProjectID: 11,
		Mode: syncModeAuto, Cursor: 10, TokenEnc: "pat:v1:x",
		Pushed: map[string]string{"req-a": "hash-a"}, Revs: map[string]int64{"req-a": 3},
	}
	second := syncBinding{
		Linked: true, ServerURL: "https://two.example.com", ProjectID: 22,
		Mode: syncModeManual, Cursor: 99, TokenEnc: "pat:v1:y",
		Pushed: map[string]string{"req-b": "hash-b"}, Revs: map[string]int64{"req-b": 7},
	}
	if err := a.addSyncSource(col, b); err != nil {
		t.Fatal(err)
	}
	if err := a.addSyncSource(col, second); err != nil {
		t.Fatal(err)
	}
	return col
}

// TestSyncBindingMultiSourceRoundTrip is the W06 data test: two sources survive
// a save/load cycle, the active one is mirrored at the top level for the desktop
// client, and each source keeps its own cursor and hashes.
func TestSyncBindingMultiSourceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 双源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := multiSourceCollection(t, dir)

	sources := col.Binding.sourceList()
	if len(sources) != 2 {
		t.Fatalf("sources = %d, want 2", len(sources))
	}
	// The second bind is the active one.
	if col.Binding.ProjectID != 22 || col.Binding.Cursor != 99 {
		t.Errorf("active binding = project %d cursor %d, want 22 / 99", col.Binding.ProjectID, col.Binding.Cursor)
	}
	// The file mirrors the active source at the top level, which is what the
	// desktop client reads.
	data, err := os.ReadFile(filepath.Join(dir, syncBindingFile))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]any
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	if top["projectId"].(float64) != 22 || top["cursor"].(float64) != 99 {
		t.Errorf("top-level mirror = project %v cursor %v", top["projectId"], top["cursor"])
	}
	if n, _ := top["sources"].([]any); len(n) != 2 {
		t.Errorf("sources in file = %d, want 2", len(n))
	}
	if top["activeSource"] != syncSourceID(col.Binding) {
		t.Errorf("activeSource = %v", top["activeSource"])
	}
}

// TestSyncSwitchKeepsCursorsApart is the "两源切换不串" acceptance check: after
// switching, the binding shows the other source's own cursor and hashes, and
// switching back restores the first one's.
func TestSyncSwitchKeepsCursorsApart(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 双源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := multiSourceCollection(t, dir)
	a := newApp([]*collection{col})

	first, ok := col.Binding.findSource(syncSourceID(syncBinding{ServerURL: "https://one.example.com", ProjectID: 11}))
	if !ok {
		t.Fatal("source one missing")
	}
	if err := a.switchSyncSource(col, first.ID); err != nil {
		t.Fatal(err)
	}
	if col.Binding.ProjectID != 11 || col.Binding.Cursor != 10 {
		t.Fatalf("after switch: project %d cursor %d, want 11 / 10", col.Binding.ProjectID, col.Binding.Cursor)
	}
	if col.Binding.Pushed["req-a"] != "hash-a" || col.Binding.Revs["req-a"] != 3 {
		t.Errorf("source one lost its hashes: %+v %+v", col.Binding.Pushed, col.Binding.Revs)
	}
	if col.Binding.Pushed["req-b"] != "" {
		t.Error("source one inherited source two's pushed hash")
	}

	second, _ := col.Binding.findSource(syncSourceID(syncBinding{ServerURL: "https://two.example.com", ProjectID: 22}))
	if err := a.switchSyncSource(col, second.ID); err != nil {
		t.Fatal(err)
	}
	if col.Binding.ProjectID != 22 || col.Binding.Cursor != 99 {
		t.Fatalf("switch back: project %d cursor %d", col.Binding.ProjectID, col.Binding.Cursor)
	}

	// A reload from disk must agree with what the switch wrote.
	reloaded := loadSyncBinding(dir)
	if reloaded.ProjectID != 22 || len(reloaded.sourceList()) != 2 {
		t.Fatalf("reloaded = project %d, %d sources", reloaded.ProjectID, len(reloaded.sourceList()))
	}
}

// TestSyncRemoveSource keeps the list consistent: removing one leaves the other
// active, removing the last clears the file.
func TestSyncRemoveSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 双源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := multiSourceCollection(t, dir)
	a := newApp([]*collection{col})

	active := syncSourceID(col.Binding)
	if err := a.removeSyncSource(col, active); err != nil {
		t.Fatal(err)
	}
	if col.Binding.ProjectID != 11 || len(col.Binding.sourceList()) != 1 {
		t.Fatalf("after removing the active source: project %d, %d sources", col.Binding.ProjectID, len(col.Binding.sourceList()))
	}
	if err := a.removeSyncSource(col, col.Binding.ID); err != nil {
		t.Fatal(err)
	}
	if col.Binding.isBound() {
		t.Error("binding survived removing the last source")
	}
	if _, err := os.Stat(filepath.Join(dir, syncBindingFile)); !os.IsNotExist(err) {
		t.Error(".sync.json was not removed with the last source")
	}
}

// TestSyncBindingReadsDesktopFile keeps the one-source file readable: a
// .sync.json written by the desktop client has no sources array, and it must
// load as a single-source binding rather than as "local".
func TestSyncBindingReadsDesktopFile(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
  "linked": true,
  "serverUrl": "https://desk.example.com",
  "projectId": 5,
  "mode": "auto",
  "cursor": 42,
  "tokenEnc": "pat:v1:abc",
  "pushed": {"uid-1": "h1"}
}`
	if err := os.WriteFile(filepath.Join(dir, syncBindingFile), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	b := loadSyncBinding(dir)
	if !b.isBound() || b.ProjectID != 5 || b.Cursor != 42 {
		t.Fatalf("binding = %+v", b)
	}
	if n := len(b.sourceList()); n != 1 {
		t.Fatalf("sources = %d, want 1", n)
	}
	if b.Pushed["uid-1"] != "h1" {
		t.Errorf("pushed hashes lost: %+v", b.Pushed)
	}
}

// TestConflictCopiesStayPerSource is the "冲突副本独立" check: the same request
// conflicting against two sources leaves two copies, each under its own
// directory, and neither overwrites the other.
func TestConflictCopiesStayPerSource(t *testing.T) {
	dir := t.TempDir()
	reqPath := filepath.Join(dir, "users", "list.yml")
	if err := os.MkdirAll(filepath.Dir(reqPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqPath, []byte("info:\n  name: 列表\nhttp:\n  method: GET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &collection{Name: "本地", Dir: dir}
	r := &Request{ID: "users/list.yml", Name: "列表"}

	one, err := saveConflictCopy(col, r, syncSourceID(syncBinding{ServerURL: "https://one.example.com", ProjectID: 11}))
	if err != nil {
		t.Fatal(err)
	}
	two, err := saveConflictCopy(col, r, syncSourceID(syncBinding{ServerURL: "https://two.example.com", ProjectID: 22}))
	if err != nil {
		t.Fatal(err)
	}
	if one == two {
		t.Fatalf("both copies landed at %s", one)
	}
	if !strings.Contains(one, ".conflicts/") || !strings.Contains(two, ".conflicts/") {
		t.Errorf("copies are not under .conflicts: %s / %s", one, two)
	}
	first, second := filepath.Dir(one), filepath.Dir(two)
	if first == second {
		t.Fatalf("two sources share a conflict directory: %s", first)
	}
	for _, rel := range []string{one, two} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing: %v", rel, err)
		}
	}
}

// TestSyncPanelShowsSources drives the panel: a directory bound to two projects
// offers a picker and a count, adding a source reveals the form, and removing
// one asks for confirmation first.
func TestSyncPanelShowsSources(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 双源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := multiSourceCollection(t, dir)
	a := newApp([]*collection{col})
	a.syncOpen = true
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("共 2 个同步源") {
		t.Fatalf("panel does not show the source count: %q", tt.Texts())
	}
	if err := tt.Click("添加同步源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.syncAdding {
		t.Error("adding a source did not open the form")
	}
	if err := tt.Click("移除该同步源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.confirmOpen {
		t.Error("removing a source did not ask for confirmation")
	}
}
