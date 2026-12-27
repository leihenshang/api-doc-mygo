package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// formCellFieldValue reads the visible text field with accessible name name.
func formCellFieldValue(tt *ui.Tester, name string) (string, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == ui.RoleTextField && !ai.Offscreen && ai.Bounds.H > 0 {
			return ai.Value, true
		}
	}
	return "", false
}

// The body field table binds persistent cells and its row controls are real
// buttons: hovering a row makes its delete cross pressable, editing a cell
// writes the model row, and a row added or changed from outside follows the
// model.
func TestFieldTableHoverDeleteAndCells(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.BodyType = "json"
	r.BodyRaw = `{"a":1,"b":2}`
	r.Fields = []Field{{Name: "a", Type: "number", Required: true, Example: "1"}, {Name: "b", Type: "number"}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(1) // 请求体
	tb.BodyMode = 1  // 字段表格
	tb.touchEditor()
	tt.Frame()

	// Edit the first row's name through the cell.
	if err := tt.Click("字段名 1"); err != nil {
		t.Fatalf("click field name 1: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("alpha")
	tt.Frame()
	if tb.Req.Fields[0].Name != "alpha" {
		t.Errorf("field name cell wrote %q, want alpha", tb.Req.Fields[0].Name)
	}
	if got, ok := formCellFieldValue(tt, "字段名 1"); !ok || got != "alpha" {
		t.Errorf("field name 1 shows %q (found=%v), want alpha", got, ok)
	}

	// The required tick writes the row.
	clickRole(t, tt, "字段必填 1", ui.RoleCheckBox)
	tt.Frame()
	if tb.Req.Fields[0].Required {
		t.Error("required tick did not clear the field")
	}

	// Add a row: the new row shows, the existing rows stay.
	if err := tt.Click("添加字段"); err != nil {
		t.Fatalf("add field: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Fields) != 3 {
		t.Fatalf("after add: %d fields", len(tb.Req.Fields))
	}
	if !tt.HasText("字段名 3") {
		t.Errorf("new field row missing: %q", tt.Texts())
	}

	// Hover the first row and press its delete cross: the row goes and the
	// rows below shift up.
	hoverCell(t, tt, "字段名 1")
	if err := tt.Click("删除字段1"); err != nil {
		t.Fatalf("delete field 1 after hover: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Fields) != 2 || tb.Req.Fields[0].Name != "b" {
		t.Fatalf("after delete: %+v", tb.Req.Fields)
	}
	if got, ok := formCellFieldValue(tt, "字段名 1"); !ok || got != "b" {
		t.Errorf("row 1 shows %q (found=%v), want b", got, ok)
	}

	// A value written from outside (a derive, an undo, a test), announced with
	// the row revision, is what the row shows.
	tb.Req.Fields[0].Example = "outside"
	tb.touchRows()
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "字段示例 1"); !ok || got != "outside" {
		t.Errorf("row 1 example shows %q (found=%v), want outside", got, ok)
	}
}

// The response field table has the same persistent cells and hover actions:
// add, edit, hover-delete and an outside change all follow the model.
func TestRespFieldTableCellsAndHoverDelete(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.EnsureRespDoc().Params = []respParam{{FieldName: "id", Type: "string", Required: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(4) // 响应字段
	tt.Frame()
	doc := tb.Req.EnsureRespDoc()

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("add response field: %v", err)
	}
	tt.Frame()
	if len(doc.Params) != 2 {
		t.Fatalf("after add: %d params", len(doc.Params))
	}
	if err := tt.Click("响应字段名 2"); err != nil {
		t.Fatalf("click response field name 2: %v", err)
	}
	tt.Type("count")
	tt.Frame()
	if doc.Params[1].FieldName != "count" {
		t.Errorf("response name cell wrote %q, want count", doc.Params[1].FieldName)
	}
	if got, ok := formCellFieldValue(tt, "响应字段名 2"); !ok || got != "count" {
		t.Errorf("response row 2 shows %q (found=%v), want count", got, ok)
	}

	hoverCell(t, tt, "响应字段名 1")
	if err := tt.Click("删除响应字段1"); err != nil {
		t.Fatalf("delete response field 1 after hover: %v", err)
	}
	tt.Frame()
	if len(doc.Params) != 1 || doc.Params[0].FieldName != "count" {
		t.Fatalf("after delete: %+v", doc.Params)
	}
	if got, ok := formCellFieldValue(tt, "响应字段名 1"); !ok || got != "count" {
		t.Errorf("response row 1 shows %q (found=%v), want count", got, ok)
	}
}

// The assertion table's cells are persistent too: edits write, add appends,
// hovering shows the delete cross and an outside change redraws the row.
func TestAssertTableCellsAndHoverDelete(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Assertions = []Assertion{{Name: "ok", Expr: "response.status === 200"}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(7) // 断言
	tt.Frame()

	if err := tt.Click("断言表达式 1"); err != nil {
		t.Fatalf("click assertion expr 1: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("response.status === 201")
	tt.Frame()
	if tb.Req.Assertions[0].Expr != "response.status === 201" {
		t.Errorf("assertion expr wrote %q", tb.Req.Assertions[0].Expr)
	}
	if got, ok := formCellFieldValue(tt, "断言表达式 1"); !ok || got != "response.status === 201" {
		t.Errorf("assertion expr 1 shows %q (found=%v)", got, ok)
	}

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("add assertion: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Assertions) != 2 {
		t.Fatalf("after add: %d assertions", len(tb.Req.Assertions))
	}

	hoverCell(t, tt, "断言名称 1")
	if err := tt.Click("删除断言1"); err != nil {
		t.Fatalf("delete assertion 1 after hover: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Assertions) != 1 || tb.Req.Assertions[0].Expr != "response.status === 200" {
		t.Fatalf("after delete: %+v", tb.Req.Assertions)
	}

	tb.Req.Assertions[0].Expr = "outside"
	tb.touchRows()
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "断言表达式 1"); !ok || got != "outside" {
		t.Errorf("assertion row 1 shows %q (found=%v), want outside", got, ok)
	}
}

// Undo and redo swap the whole request: the tables follow the swapped model on
// the row revision without waiting for an unrelated rebuild, and the bound
// request fields follow too.
func TestUndoRedoUpdatesTablesAndFields(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Name = "Before"
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	// An edit that records a snapshot, then the change itself: the title is
	// typed through its bound field, the parameter is written outside and
	// announced with the row revision.
	prev := tb.Req.Clone()
	if err := tt.Click("请求名称"); err != nil {
		t.Fatalf("click title: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("After")
	tt.Frame()
	tb.Req.Params[0].Value = "2"
	tb.Dirty = true
	a.pushUndoSnapshot(tb, prev)
	tb.touchRows()
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "query 值 1"); !ok || got != "2" {
		t.Fatalf("edited table shows %q (found=%v), want 2", got, ok)
	}
	if got, ok := formCellFieldValue(tt, "请求名称"); !ok || got != "After" {
		t.Fatalf("title shows %q (found=%v), want After", got, ok)
	}

	a.undoActive()
	tt.Frame()
	if tb.Req.Name != "Before" || tb.Req.Params[0].Value != "1" {
		t.Fatalf("undo model = %q %+v", tb.Req.Name, tb.Req.Params)
	}
	if got, ok := formCellFieldValue(tt, "query 值 1"); !ok || got != "1" {
		t.Errorf("table after undo shows %q (found=%v), want 1", got, ok)
	}
	if got, ok := formCellFieldValue(tt, "请求名称"); !ok || got != "Before" {
		t.Errorf("title after undo shows %q (found=%v), want Before", got, ok)
	}

	a.redoActive()
	tt.Frame()
	if tb.Req.Name != "After" || tb.Req.Params[0].Value != "2" {
		t.Fatalf("redo model = %q %+v", tb.Req.Name, tb.Req.Params)
	}
	if got, ok := formCellFieldValue(tt, "query 值 1"); !ok || got != "2" {
		t.Errorf("table after redo shows %q (found=%v), want 2", got, ok)
	}
	if got, ok := formCellFieldValue(tt, "请求名称"); !ok || got != "After" {
		t.Errorf("title after redo shows %q (found=%v), want After", got, ok)
	}
}

// The environment name field binds a persistent signal too: an edit writes
// the model, and a rename from outside (with envTouch) is what the field
// shows when the pane is built again.
func TestEnvNameFieldBindsSignal(t *testing.T) {
	a := testApp()
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	env := a.currentEnv()
	if env == nil {
		t.Fatal("no selected environment")
	}

	if err := tt.Click("环境名"); err != nil {
		t.Fatalf("click env name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("renamed")
	tt.Frame()
	if env.Name != "renamed" {
		t.Fatalf("env name written = %q, want renamed", env.Name)
	}

	env.Name = "external"
	a.envTouch()
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "环境名"); !ok || got != "external" {
		t.Errorf("env name field shows %q (found=%v), want external", got, ok)
	}
}
