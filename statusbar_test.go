package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The bottom bar shows the status line, the last save time, and the panels
// that have no other entry. The collection's size lives on the overview page.
func TestStatusBarCountsActionsAndSavedTime(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	a.lastSaved = time.Date(2026, 12, 3, 9, 5, 0, 0, time.Local)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if !tt.HasText("已保存 09:05") {
		t.Errorf("saved time missing: %q", tt.Texts())
	}

	if err := tt.Click("请求历史"); err != nil {
		t.Fatalf("history action: %v", err)
	}
	if !a.historyOpen || !tt.HasText("请求历史") {
		t.Errorf("history dialog not opened")
	}
	a.historyOpen = false
	tt.Frame()

	if err := tt.Click("回收站"); err != nil {
		t.Fatalf("trash action: %v", err)
	}
	if !a.trashOpen {
		t.Error("trash dialog not opened")
	}
}
