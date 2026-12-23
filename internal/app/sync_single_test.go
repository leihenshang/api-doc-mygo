package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSyncBindingRejectsSecondProject enforces the product rule: one collection
// is bound to exactly one project. Two projects would share UIDs and fight over
// the same local files.
func TestSyncBindingRejectsSecondProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 单源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &collection{Name: "单源", Dir: dir}
	a := newApp([]*collection{col})
	first := syncBinding{
		Linked: true, ServerURL: "https://one.example.com", ProjectID: 11,
		Mode: syncModeManual, TokenEnc: "pat:v1:x",
	}
	if err := a.setSyncBinding(col, first); err != nil {
		t.Fatal(err)
	}
	second := syncBinding{
		Linked: true, ServerURL: "https://two.example.com", ProjectID: 22,
		Mode: syncModeManual, TokenEnc: "pat:v1:y",
	}
	if err := a.setSyncBinding(col, second); err == nil {
		t.Fatal("second project was accepted; a collection must keep one binding")
	}
	if col.Binding.ProjectID != 11 {
		t.Errorf("binding changed to project %d", col.Binding.ProjectID)
	}
	reloaded := loadSyncBinding(dir)
	if reloaded.ProjectID != 11 || len(reloaded.SourceList()) != 1 {
		t.Errorf("reloaded = project %d, %d sources", reloaded.ProjectID, len(reloaded.SourceList()))
	}
	raw, err := os.ReadFile(filepath.Join(dir, syncBindingFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"sources"`) {
		t.Errorf(".sync.json still carries a sources array: %s", raw)
	}
}

// TestSyncPanelHasNoMultiSourceUI keeps the panel honest: there is no
// "add source" button and no source count, only bind / unbind.
func TestSyncPanelHasNoMultiSourceUI(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 单源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &collection{Name: "单源", Dir: dir}
	a := newApp([]*collection{col})
	if err := a.setSyncBinding(col, syncBinding{
		Linked: true, ServerURL: "https://one.example.com", ProjectID: 11,
		Mode: syncModeManual, TokenEnc: "pat:v1:x",
	}); err != nil {
		t.Fatal(err)
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("已绑定") {
		t.Fatalf("bound panel missing: %q", tt.Texts())
	}
	for _, forbidden := range []string{"添加同步源", "共 1 个同步源", "移除该源"} {
		if tt.HasText(forbidden) {
			t.Errorf("multi-source UI %q still rendered", forbidden)
		}
	}
	if err := tt.Click("解绑…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.confirmOpen.Get() {
		t.Error("unbind did not ask for confirmation")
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
	if !b.IsBound() || b.ProjectID != 5 || b.Cursor != 42 {
		t.Fatalf("binding = %+v", b)
	}
	if n := len(b.SourceList()); n != 1 {
		t.Fatalf("sources = %d, want 1", n)
	}
	if b.Pushed["uid-1"] != "h1" {
		t.Errorf("pushed hashes lost: %+v", b.Pushed)
	}
	if b.Mode != syncModeManual {
		t.Errorf("legacy mode %q should normalize to manual", b.Mode)
	}
}

// TestConflictCopySingleSource checks the conflict copy still lands under the
// source's short id now that there is only one source.
func TestConflictCopySingleSource(t *testing.T) {
	dir := t.TempDir()
	reqPath := filepath.Join(dir, "users", "list.yml")
	if err := os.MkdirAll(filepath.Dir(reqPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqPath, []byte("info:\n  name: 列表\nhttp:\n  method: GET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &collection{Name: "单源", Dir: dir}
	r := &Request{ID: "users/list.yml", Name: "列表"}
	source := syncSourceID(syncBinding{ServerURL: "https://one.example.com", ProjectID: 11})
	rel, err := saveConflictCopy(col, r, source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, ".conflicts/") {
		t.Errorf("conflict copy = %s", rel)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
		t.Errorf("conflict copy missing: %v", err)
	}
}

// The unbind confirmation opens while the sync dialog is still up. Overlays
// paint in build order, so confirmDialog has to be built after the other
// dialogs; otherwise the confirm card is buried behind the sync panel and its
// buttons cannot be clicked.
func TestUnbindConfirmDrawsAboveSyncDialog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:/n  name: 单源\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	col := &collection{Name: "单源", Dir: dir}
	a := newApp([]*collection{col})
	if err := a.setSyncBinding(col, syncBinding{
		Linked: true, ServerURL: "https://one.example.com", ProjectID: 11,
		Mode: syncModeManual, TokenEnc: "pat:v1:x",
	}); err != nil {
		t.Fatal(err)
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("解绑…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.confirmOpen.Get() || !a.syncOpen.Get() {
		t.Fatalf("confirmOpen=%v syncOpen=%v, want both true", a.confirmOpen.Get(), a.syncOpen.Get())
	}
	// The confirm card must be the top layer: its action button has to receive
	// the click while the sync dialog stays open behind it.
	if err := tt.Click("确认解绑"); err != nil {
		t.Fatalf("confirm button unreachable: %v", err)
	}
	if a.confirmOpen.Get() {
		t.Error("confirm dialog still open after confirming")
	}
	if col.Binding.IsBound() {
		t.Error("binding still present after confirming unbind")
	}
}
