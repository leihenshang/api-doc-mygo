package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// cellFieldValue reads the text of a table cell through its accessible name.
func cellFieldValue(tt *ui.Tester, name string) (string, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == ui.RoleTextField && !ai.Offscreen && ai.Bounds.H > 0 {
			return ai.Value, true
		}
	}
	return "", false
}

// cellChecked reads a check box's state by accessible name and role.
func cellChecked(tt *ui.Tester, name string, role ui.AccessRole) (bool, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == role && !ai.Offscreen && ai.Bounds.H > 0 {
			return ai.Checked, true
		}
	}
	return false, false
}

// hoverCell moves the pointer to the middle of the cell named name, so the row
// shows its reorder/delete controls (they are pressable only while hovered).
func hoverCell(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	var rect ui.Rect
	found := false
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && !ai.Offscreen && ai.Bounds.W > 1 {
			rect, found = ai.Bounds, true
			break
		}
	}
	if !found {
		t.Fatalf("cell %q not found to hover", name)
	}
	tt.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tt.Frame()
}

// The parameter table's cells bind the tab's persistent row signals: editing
// a name, value, description or the enabled tick writes the model row back.
func TestKVTableCellsWriteModel(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Params = []KV{{Name: "a", Value: "1", Description: "d", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	if err := tt.Click("query 名称 1"); err != nil {
		t.Fatalf("click name cell: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("q")
	tt.Frame()
	if got := tb.Req.Params[0].Name; got != "q" {
		t.Errorf("name cell wrote %q, want q", got)
	}

	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("click value cell: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2")
	tt.Frame()
	if got := tb.Req.Params[0].Value; got != "2" {
		t.Errorf("value cell wrote %q, want 2", got)
	}

	if err := tt.Click("query 说明 1"); err != nil {
		t.Fatalf("click description cell: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("explain")
	tt.Frame()
	if got := tb.Req.Params[0].Description; got != "explain" {
		t.Errorf("description cell wrote %q, want explain", got)
	}

	clickRole(t, tt, "query 启用 1", ui.RoleCheckBox)
	tt.Frame()
	if tb.Req.Params[0].Enabled {
		t.Error("the enabled tick did not reach the model")
	}
}

// Rows added with 添加一行 keep their cells while the slice grows past its
// capacity: an edit to an older row after another add still lands on that row,
// and a change made to the model from outside (with touchRows, the revision
// test fixtures and sync paths use) is shown by the row it belongs to.
func TestKVTableRowsKeepCellsThroughAddAndExternalWrite(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Params = nil
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	for i := 0; i < 2; i++ {
		if err := tt.Click("添加一行"); err != nil {
			t.Fatalf("add row %d: %v", i+1, err)
		}
		tt.Frame()
	}
	if len(tb.Req.Params) != 2 {
		t.Fatalf("after two adds: %d rows", len(tb.Req.Params))
	}

	if err := tt.Click("query 名称 1"); err != nil {
		t.Fatalf("click name 1: %v", err)
	}
	tt.Type("user")
	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("click value 1: %v", err)
	}
	tt.Type("bob")
	tt.Frame()
	if tb.Req.Params[0].Name != "user" || tb.Req.Params[0].Value != "bob" {
		t.Fatalf("first row edit = %+v", tb.Req.Params[0])
	}

	// One more add (the slice grows), then edit the first row again: the write
	// must reach the slice the model holds now, not the array it replaced.
	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("add third: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Params) != 3 {
		t.Fatalf("after third add: %d rows", len(tb.Req.Params))
	}
	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("click value 1 again: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("alice")
	tt.Frame()
	if tb.Req.Params[0].Value != "alice" {
		t.Errorf("edit after add wrote %q, want alice", tb.Req.Params[0].Value)
	}
	if tb.Req.Params[1].Name != "" || tb.Req.Params[2].Name != "" {
		t.Errorf("other rows changed: %+v", tb.Req.Params)
	}

	// An edit from outside (a test, a sync applying a payload) followed by the
	// row revision is drawn by the row it belongs to.
	tb.Req.Params[0].Value = "carol"
	tb.touchRows()
	tt.Frame()
	if got, ok := cellFieldValue(tt, "query 值 1"); !ok || got != "carol" {
		t.Errorf("row shows %q (found=%v) after the external write, want carol", got, ok)
	}
	// And the row is editable again over the new value.
	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("click value 1 after external write: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("dave")
	tt.Frame()
	if tb.Req.Params[0].Value != "dave" {
		t.Errorf("edit after the external write wrote %q, want dave", tb.Req.Params[0].Value)
	}
}

// Reordering and deleting rows keeps the rows in the table showing the model:
// after 下移 the moved values swap places in the fields, and after 删除 the
// rows renumber and show the rows that remain.
func TestKVTableReorderAndDeleteShowModel(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}, {Name: "b", Value: "2", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	hoverCell(t, tt, "query 名称 1")
	if err := tt.Click("下移query1"); err != nil {
		t.Fatalf("move row 1 down: %v", err)
	}
	tt.Frame()
	if tb.Req.Params[0].Name != "b" || tb.Req.Params[1].Name != "a" {
		t.Fatalf("model not reordered: %+v", tb.Req.Params)
	}
	if got, ok := cellFieldValue(tt, "query 名称 1"); !ok || got != "b" {
		t.Errorf("row 1 shows %q (found=%v), want b", got, ok)
	}
	if got, ok := cellFieldValue(tt, "query 名称 2"); !ok || got != "a" {
		t.Errorf("row 2 shows %q (found=%v), want a", got, ok)
	}

	hoverCell(t, tt, "query 名称 1")
	if err := tt.Click("删除query1"); err != nil {
		t.Fatalf("delete row 1: %v", err)
	}
	tt.Frame()
	if len(tb.Req.Params) != 1 || tb.Req.Params[0].Name != "a" {
		t.Fatalf("model after delete: %+v", tb.Req.Params)
	}
	if got, ok := cellFieldValue(tt, "query 名称 1"); !ok || got != "a" {
		t.Errorf("row 1 shows %q (found=%v), want a", got, ok)
	}
	if got, ok := cellFieldValue(tt, "query 值 1"); !ok || got != "1" {
		t.Errorf("row 1 value shows %q (found=%v), want 1", got, ok)
	}
}

// The form table's file tick binds the row's signal too: ticking it writes
// Type=="file" into the model row and marks the tab dirty.
func TestKVTableFormFileCell(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.BodyType = "multipart"
	r.BodyForm = []KV{{Name: "f", Value: "p", Type: "file", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(1) // 请求体
	tt.Frame()

	if on, ok := cellChecked(tt, "form 文件 1", ui.RoleCheckBox); !ok || !on {
		t.Fatalf("file tick shows %v (found=%v), want checked", on, ok)
	}
	clickRole(t, tt, "form 文件 1", ui.RoleCheckBox)
	tt.Frame()
	if tb.Req.BodyForm[0].Type != "" {
		t.Errorf("unticking file left Type=%q", tb.Req.BodyForm[0].Type)
	}
	clickRole(t, tt, "form 文件 1", ui.RoleCheckBox)
	tt.Frame()
	if tb.Req.BodyForm[0].Type != "file" {
		t.Errorf("ticking file set Type=%q", tb.Req.BodyForm[0].Type)
	}
	if !tb.Dirty {
		t.Error("file tick did not mark the tab dirty")
	}
}

// Applying the batch editor replaces the rows wholesale; the table follows the
// new model rows rather than the ones it was showing.
func TestKVTableBulkEditShowsNewRows(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	a.bulkKey = "query"
	a.bulkText = "x: 9\ny: 10"
	a.applyBulkEdit()
	tt.Frame()
	if len(tb.Req.Params) != 2 || tb.Req.Params[0].Name != "x" || tb.Req.Params[1].Value != "10" {
		t.Fatalf("model after bulk edit: %+v", tb.Req.Params)
	}
	if got, ok := cellFieldValue(tt, "query 名称 1"); !ok || got != "x" {
		t.Errorf("row 1 name shows %q (found=%v), want x", got, ok)
	}
	if got, ok := cellFieldValue(tt, "query 值 2"); !ok || got != "10" {
		t.Errorf("row 2 value shows %q (found=%v), want 10", got, ok)
	}
}

// The environment table's cells are persistent too: an edit writes env.Vars,
// a model change from outside (with envTouch) is shown, and the secret tick
// hides the value cell in place through the row's own signal.
func TestEnvTableCellsFollowModelAndSecret(t *testing.T) {
	a := testApp()
	col := a.currentCollection()
	if col == nil {
		t.Fatal("testApp should have a collection")
	}
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	env := a.currentEnv()
	if env == nil {
		t.Fatal("no selected environment")
	}
	env.Vars = []KV{{Name: "host", Value: "1", Enabled: true}}
	a.envTouch()
	tt.Frame()

	nameLabel := fmt.Sprintf(T("环境变量名 %d"), 1)
	valueLabel := fmt.Sprintf(T("环境变量值 %d"), 1)

	// An edit through the table writes the model.
	if err := tt.Click(valueLabel); err != nil {
		t.Fatalf("click value: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("via-ui")
	tt.Frame()
	if env.Vars[0].Value != "via-ui" {
		t.Fatalf("value edit wrote %q, want via-ui", env.Vars[0].Value)
	}

	// A change from outside, announced with envTouch (the revision the dialog
	// follows), is shown by the row.
	env.Vars[0].Value = "external"
	env.Vars[0].Name = "host2"
	a.envTouch()
	tt.Frame()
	if got, ok := cellFieldValue(tt, valueLabel); !ok || got != "external" {
		t.Errorf("value cell shows %q (found=%v), want external", got, ok)
	}
	if got, ok := cellFieldValue(tt, nameLabel); !ok || got != "host2" {
		t.Errorf("name cell shows %q (found=%v), want host2", got, ok)
	}

	// Ticking the row's secret box writes the model and swaps the value cell
	// for dots in place (the branch follows the row's own signal).
	clickRole(t, tt, fmt.Sprintf(T("环境变量敏感 %d"), 1), ui.RoleCheckBox)
	tt.Frame()
	if !env.Vars[0].Secret {
		t.Error("secret tick did not reach the model")
	}
	if got, ok := cellFieldValue(tt, valueLabel); ok {
		t.Errorf("secret value still shown as a field: %q", got)
	}

	// The dialog's "show secrets" switch brings the field back with the value
	// the row holds.
	clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
	tt.Frame()
	if got, ok := cellFieldValue(tt, valueLabel); !ok || got != "external" {
		t.Errorf("value after showing secrets = %q (found=%v), want external", got, ok)
	}

	// Editing the row again still writes the same variable.
	if err := tt.Click(valueLabel); err != nil {
		t.Fatalf("click value again: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("again")
	tt.Frame()
	if env.Vars[0].Value != "again" {
		t.Errorf("value after second edit = %q, want again", env.Vars[0].Value)
	}
}
