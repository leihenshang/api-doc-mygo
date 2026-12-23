package app

// 维护指南两个诊断口的用例与工具箱信号用例：Untracked（在组件体里读了一次
// 的信号）与 StaticEffects（首次运行什么都没读的 Watch/Effect）为空；工具
// 箱的输入、输出与状态行直接绑定持久信号，改信号/操作不重建工作区。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// assertTesterClean checks the two diagnostics the mygo maintenance guide
// names: no signal was read once in a component body (it would never update),
// and no Watch or Effect returned before reading a signal (it would never run
// again). Call it after the frame that builds what the test exercises.
func assertTesterClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("signals read untracked in a component body: %v", u)
	}
	if e := tt.StaticEffects(); len(e) != 0 {
		t.Errorf("effects that cannot follow their signals: %v", e)
	}
}

// The main window builds without reading signals once in a body and without
// effects that would never run again.
func TestMainViewNoUntrackedReadsOrStaticEffects(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	assertTesterClean(t, tt)

	// Opening a request and the tools page adds their components: still clean.
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	tt.Frame()
	assertTesterClean(t, tt)

	a.setActivity(activityTools)
	tt.Frame()
	assertTesterClean(t, tt)
}

// The tools text areas bind the page's signals directly: an action or a write
// to the signal reaches the output pane and the status line without the work
// area being built again (the input keeps its focus), and clearing empties
// them.
func TestToolSignalsDrivePanesAndStatus(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolJSON
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// Focus the input text area, then change the signals from outside: the
	// bindings update the panes and the field keeps its focus (a rebuilt work
	// area would have disposed the field).
	if err := tt.Click("工具输入"); err != nil {
		t.Fatalf("focus tool input: %v", err)
	}
	tt.Frame()
	if !tt.Focused("工具输入") {
		t.Fatal("the tool input did not take the focus")
	}
	a.setToolInput(`{"b":2,"a":1}`)
	a.setToolResult("out", "已格式化 JSON", false)
	tt.Frame()
	if !tt.Focused("工具输入") {
		t.Error("writing the tool signals rebuilt the workspace and dropped the input's focus")
	}
	if !tt.HasText("out") || !tt.HasText("已格式化 JSON") {
		t.Fatalf("output or status did not follow the signals: %q", tt.Texts())
	}

	// The action reads the input's signal: format writes the output and the
	// status through the same bindings, with the workspace left standing.
	before := tt.Stats().Made
	if err := tt.Click("格式化 JSON"); err != nil {
		t.Fatalf("format: %v", err)
	}
	tt.Frame()
	if !strings.Contains(a.toolOutputText(), `"a": 1`) {
		t.Fatalf("format output = %q", a.toolOutputText())
	}
	if msg, isErr := a.toolStatus(); isErr || msg != "已格式化 JSON" {
		t.Errorf("status = %q / %v", msg, isErr)
	}
	if made := tt.Stats().Made - before; made > 40 {
		t.Errorf("a tool action made %d nodes, want only the bindings' text updated", made)
	}

	// Typing in the input text area updates the signal it binds directly.
	tt.Click("工具输入")
	tt.Type(" x")
	tt.Frame()
	if !strings.Contains(a.toolInputText(), `"b":2`) {
		t.Errorf("typing in the tool input did not reach its signal: %q", a.toolInputText())
	}

	// 清空 empties every signal, and the status line goes with its message.
	if err := tt.Click("清空工具"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	tt.Frame()
	if a.toolInputText() != "" || a.toolOutputText() != "" {
		t.Errorf("clear left input %q / output %q", a.toolInputText(), a.toolOutputText())
	}
	if msg, _ := a.toolStatus(); msg != "" {
		t.Errorf("clear left the status message %q", msg)
	}
	if tt.HasText("已格式化 JSON") {
		t.Errorf("the status line stayed after clearing: %q", tt.Texts())
	}
}
