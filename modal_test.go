package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestModalFooterAndEscapeAtSmallWindow(t *testing.T) {
	a := testApp()
	a.settingsOpen = true
	tt := ui.NewTester(a.view, 800, 520)
	if _, ok := tt.Find("关闭设置"); !ok {
		t.Fatalf("settings footer is clipped at 800x520: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.settingsOpen {
		t.Fatal("Escape did not close the settings modal")
	}
}
