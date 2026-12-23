package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Clicking a history row and filtering the list redraw the detail pane and
// the rows through the history signal and the keyed ui.For list.
func TestHistorySelectionAndFilterRedraw(t *testing.T) {
	a := testApp()
	a.tabs = nil
	a.overview = false
	a.history = histRows()
	a.historyOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	if tt.HasText("创建资源") {
		t.Fatal("second history row should not be in the detail pane before selection")
	}
	if err := tt.Click("历史记录 2"); err != nil {
		t.Fatalf("click history row: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.historySelected != 1 {
		t.Fatalf("historySelected = %d, want 1", a.historySelected)
	}
	if !tt.HasText("创建资源") {
		t.Errorf("detail pane did not follow the selected history row")
	}

	if err := tt.Click("历史过滤"); err != nil {
		t.Fatalf("click history filter: %v", err)
	}
	tt.Type("/fail")
	tt.Frame()
	if a.historyFilter != "/fail" {
		t.Fatalf("historyFilter = %q, want /fail", a.historyFilter)
	}
	if _, ok := tt.AccessNamed("历史记录 2"); ok {
		t.Errorf("filtered history list still shows a second row")
	}
	if !tt.HasText("http://127.0.0.1:2027/fail") {
		t.Errorf("filtered history detail does not show the matched row")
	}
}
