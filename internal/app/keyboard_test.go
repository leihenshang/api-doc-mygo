package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestKeyboardPaletteAndSendShortcuts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	a := testApp()
	r := a.collections[0].Requests[0]
	r.URL = srv.URL
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.paletteOpen.Get() {
		t.Fatal("Cmd+K did not open the command palette")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.paletteOpen.Get() {
		t.Fatal("Escape did not close the command palette")
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if tb := a.activeTab(); tb == nil || tb.Res == nil || tb.Res.Status != http.StatusNoContent {
		t.Fatalf("send shortcut did not produce a response: %+v", tb)
	}
}

func TestCommandPaletteArrowAndEnter(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("设置")
	tt.Frame()
	if len(a.paletteCommands()) < 2 {
		t.Fatalf("query should match at least two commands: %+v", a.paletteCommands())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.paletteSelected != 1 {
		t.Fatalf("down selected %d, want 1", a.paletteSelected)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatalf("Enter on second match did not open settings (selected=%d)", a.paletteSelected)
	}
}

func TestGlobalShortcutsForNewCloseSettingsFind(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tabs := len(a.tabs)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if len(a.tabs) != tabs+1 {
		t.Fatalf("Cmd+N tabs = %d, want %d", len(a.tabs), tabs+1)
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(a.tabs) != tabs {
		t.Fatalf("Cmd+W tabs = %d, want %d", len(a.tabs), tabs)
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("Cmd+, did not open settings")
	}
	a.settingsOpen.Set(false)
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	a.activeTab().Res = &result{Status: 200}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.findOpen {
		t.Fatal("Cmd+F did not open find")
	}
}

func TestTreeRowsHaveAccessibleLabels(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	// Roots start folded, so expand the demo root before looking for a row.
	if err := tt.Click("集合行 示例集合"); err != nil {
		t.Fatal(err)
	}
	r := a.collections[0].Requests[0]
	if _, ok := tt.Find("请求行 " + r.Name); !ok {
		t.Fatalf("request row label missing: %q", tt.Texts())
	}
}
