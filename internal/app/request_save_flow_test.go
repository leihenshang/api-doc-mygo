package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A request created from the tree already has an ID, so Ctrl/Cmd+S must write
// it without asking for a name.
func TestNewRequestSaveShortcut(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.newRequestInFolder("")
	tb := a.activeTab()
	if tb == nil {
		t.Fatalf("new request status=%q collections=%d", a.status, len(a.collections))
	}
	if tb.Req == nil || tb.Req.ID == "" {
		t.Fatalf("new request tab = %+v", tb)
	}
	if tb.Req.URL != "" {
		t.Fatalf("new request URL = %q, want empty", tb.Req.URL)
	}
	tb.Req.URL = "https://example.test/new"
	tb.Dirty = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if tb.Dirty {
		t.Error("tab still dirty after Ctrl/Cmd+S")
	}
	data, err := os.ReadFile(filepath.Join(a.collections[0].Dir, filepath.FromSlash(tb.Req.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "https://example.test/new") {
		t.Errorf("saved file lacks new URL:\n%s", data)
	}
}

// A scratch tab has no path; Ctrl/Cmd+S opens Save As instead of failing.
func TestScratchSaveShortcutOpensSaveAs(t *testing.T) {
	a := testApp()
	a.newScratch()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !a.saveAsOpen {
		t.Fatalf("save-as did not open: status=%q", a.status)
	}
	if a.saveAsName == "" {
		t.Error("save-as name is empty")
	}
}
