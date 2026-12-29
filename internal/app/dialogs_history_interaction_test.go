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

// 历史列表默认按时间倒序（最新在前），可切换正序；切换后选中记录和详情
// 保持在原来那条上。
func TestHistorySortOrderToggle(t *testing.T) {
	a := testApp()
	a.tabs = nil
	a.overview = false
	// 与磁盘加载顺序一致：旧 → 新。
	rows := histRows()
	a.history = []*result{rows[2], rows[1], rows[0]}
	a.historyOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	// 排序图标与集合下拉框等高且垂直对齐。
	icon := mustAccess(t, tt, "切换历史排序")
	scope := mustAccess(t, tt, "集合范围")
	if absF32(icon.Bounds.Y-scope.Bounds.Y) > 1 || absF32(icon.Bounds.H-scope.Bounds.H) > 1 {
		t.Errorf("order icon (%+v) not aligned with scope dropdown (%+v)", icon.Bounds, scope.Bounds)
	}

	got := a.historyRows()
	if len(got) != 3 {
		t.Fatalf("rows = %d, want 3", len(got))
	}
	if got[0].URL != "http://127.0.0.1:2027/echo?a=1" || got[2].URL != "http://127.0.0.1:2027/fail" {
		t.Fatalf("default order = %q .. %q, want newest first", got[0].URL, got[2].URL)
	}
	if a.historySelected != 0 {
		t.Fatalf("default selection = %d, want 0", a.historySelected)
	}

	if err := tt.Click("切换历史排序"); err != nil {
		t.Fatalf("click order toggle: %v", err)
	}
	tt.Frame()
	got = a.historyRows()
	if got[0].URL != "http://127.0.0.1:2027/fail" || got[2].URL != "http://127.0.0.1:2027/echo?a=1" {
		t.Fatalf("ascending order = %q .. %q, want oldest first", got[0].URL, got[2].URL)
	}
	// 选中的仍是切换前那条（echo，正序后在第 3 行），详情不跳走。
	if a.historySelected != 2 {
		t.Errorf("selection after switching to ascending = %d, want 2", a.historySelected)
	}
	if !tt.HasText("http://127.0.0.1:2027/echo?a=1") {
		t.Error("detail lost the selected record after switching to ascending")
	}

	if err := tt.Click("历史记录 1"); err != nil {
		t.Fatalf("click oldest row: %v", err)
	}
	tt.Frame()
	if err := tt.Click("切换历史排序"); err != nil {
		t.Fatalf("click order toggle: %v", err)
	}
	tt.Frame()
	got = a.historyRows()
	if got[0].URL != "http://127.0.0.1:2027/echo?a=1" {
		t.Errorf("descending order first = %q, want newest", got[0].URL)
	}
	// 选中的 fail 记录跟着移到第 3 行，详情仍是它。
	if a.historySelected != 2 {
		t.Errorf("selection after switching to descending = %d, want 2", a.historySelected)
	}
	if !tt.HasText("http://127.0.0.1:2027/fail") {
		t.Error("detail lost the selected record after switching to descending")
	}
}
