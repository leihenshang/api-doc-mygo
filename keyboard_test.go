package main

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
	if !a.paletteOpen {
		t.Fatal("Cmd+K did not open the command palette")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.paletteOpen {
		t.Fatal("Escape did not close the command palette")
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if tb := a.activeTab(); tb == nil || tb.Res == nil || tb.Res.Status != http.StatusNoContent {
		t.Fatalf("send shortcut did not produce a response: %+v", tb)
	}
}
