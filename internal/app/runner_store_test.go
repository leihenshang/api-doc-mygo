package app

// Runner 的 Store 试点与 ui.Table 表格用例：记录放进 ui.Store，弹窗的进度、
// 结果、断言汇总、失败明细与表格行都跟随 Store/信号更新，不必重建弹窗。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A record landing in the store redraws what shows it while the dialog stays
// open, and replacing a batch reconciles by key: the row for the same request
// takes the new status instead of a stale one staying behind.
func TestRunnerDialogFollowsStore(t *testing.T) {
	a := testApp()
	reqs := allRequests(a.collections[0])
	if len(reqs) < 2 {
		t.Fatalf("demo collection has %d requests, want at least 2", len(reqs))
	}
	a.runnerOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	for _, want := range []string{"方法", "请求", "结果", "耗时"} {
		if !tt.HasText(want) {
			t.Fatalf("runner table header missing %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("—") {
		t.Fatalf("rows before a run should show an em dash: %q", tt.Texts())
	}

	// One record arrives (as a run appends it): its row shows the result and
	// duration without the dialog being made again.
	before := tt.Stats().Made
	a.runnerRecords.Update(func(l *[]runnerRecord) {
		*l = append(*l, runnerRecord{
			ReqID: reqs[0].ID, Name: reqs[0].Name, Method: reqs[0].Method,
			Status: 200, Passed: 2, Duration: 12 * time.Millisecond,
		})
	})
	tt.Frame()
	if !tt.HasText("200 · 2/2") {
		t.Fatalf("result cell did not follow the store: %q", tt.Texts())
	}
	if !tt.HasText("12ms") {
		t.Fatalf("duration cell did not follow the store: %q", tt.Texts())
	}
	if made := tt.Stats().Made - before; made > 700 {
		t.Errorf("a record update made %d nodes, want only the row and toolbar redrawn", made)
	}

	// Replacing the batch reconciles by request key: the same request's row
	// now shows the newer status and duration, and the old text is gone.
	a.setRunnerRecords([]runnerRecord{{
		ReqID: reqs[0].ID, Name: reqs[0].Name, Method: reqs[0].Method,
		Status: 201, Passed: 1, Duration: 25 * time.Millisecond,
	}})
	tt.Frame()
	if !tt.HasText("201 · 1/1") || !tt.HasText("25ms") {
		t.Fatalf("reconciled records did not reach the table: %q", tt.Texts())
	}
	if tt.HasText("200 · 2/2") {
		t.Errorf("the old record text stayed behind after reconciling: %q", tt.Texts())
	}
}

// The toolbar and the stop note follow the run's signal: a dialog opened
// during a run shows the progress and the stop button, a finished run brings
// the run actions back, and a run stopped on a failure says so.
func TestRunnerRunStateFollowsSignal(t *testing.T) {
	a := testApp()
	a.runnerRun.Set(runnerRun{Running: true, Done: 1, Total: 3})
	a.runnerOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("执行中 1 / 3") {
		t.Fatalf("running progress missing: %q", tt.Texts())
	}
	if _, ok := tt.Find("停止 Runner"); !ok {
		t.Fatalf("stop button missing while running: %q", tt.Texts())
	}
	if tt.HasText("运行选中请求") {
		t.Errorf("run button should be replaced by stop while running: %q", tt.Texts())
	}

	// The run finishes: the toolbar swaps back to the run actions.
	a.runnerRun.Set(runnerRun{Done: 3, Total: 3})
	tt.Frame()
	if tt.HasText("执行中") {
		t.Errorf("progress stayed after the run finished: %q", tt.Texts())
	}
	if _, ok := tt.Find("运行选中请求"); !ok {
		t.Fatalf("run button did not come back: %q", tt.Texts())
	}

	// A run stopped on a failure says so in the footer.
	a.runnerRun.Set(runnerRun{Stopped: true})
	tt.Frame()
	if !tt.HasText("已在失败项停止") {
		t.Errorf("stopped note missing: %q", tt.Texts())
	}
}

// The table keeps the labels the old hand-built rows had (select all, select
// one row), clicking the header box selects or clears every row, and a failed
// record's failure lines and assertion summary show under the table.
func TestRunnerTableSelectionAndFailures(t *testing.T) {
	a := testApp()
	reqs := allRequests(a.collections[0])
	if len(reqs) < 2 {
		t.Fatalf("demo collection has %d requests, want at least 2", len(reqs))
	}
	a.runnerOpen.Set(true)
	a.setRunnerRecords([]runnerRecord{{
		ReqID: reqs[0].ID, Name: reqs[0].Name, Method: reqs[0].Method,
		Status: 422, Passed: 1, Failed: 1, Duration: 8 * time.Millisecond,
		Failures: []string{"断言 状态 201 失败：实际 422"},
		Assertions: []AssertionOutcome{
			{Name: "状态 201", Expr: "response.status === 201", Pass: false},
			{Name: "正文包含 id", Expr: `response.body contains "id"`, Pass: true},
		},
	}})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// Accessible labels the old table gave stay on the check boxes.
	var all, row bool
	for _, ai := range tt.AccessAll() {
		if ai.Role != ui.RoleCheckBox {
			continue
		}
		if ai.Name == "Runner 全选" {
			all = true
		}
		if ai.Name == "Runner 选择 "+reqs[0].Name {
			row = true
		}
	}
	if !all {
		t.Errorf("Runner 全选 check box missing: %q", tt.Texts())
	}
	if !row {
		t.Errorf("Runner 选择 %s check box missing", reqs[0].Name)
	}

	// Failure detail and the assertion tally follow the records' store.
	if !tt.HasText("✗ 断言 状态 201 失败：实际 422") {
		t.Errorf("failure line missing under the table: %q", tt.Texts())
	}
	if !tt.HasText("断言汇总") {
		t.Errorf("assertion summary missing: %q", tt.Texts())
	}

	// Rows start selected; clicking the header box clears every one of them,
	// and clicking it again selects all.
	if !a.runnerAllSelected() {
		t.Fatalf("rows should start selected: %v", a.runnerSelected)
	}
	clickRole(t, tt, "Runner 全选", ui.RoleCheckBox)
	tt.Frame()
	if a.runnerAllSelected() {
		t.Errorf("select-all click did not clear the selection: %v", a.runnerSelected)
	}
	clickRole(t, tt, "Runner 全选", ui.RoleCheckBox)
	tt.Frame()
	if !a.runnerAllSelected() {
		t.Errorf("second select-all click did not select every row: %v", a.runnerSelected)
	}
}
