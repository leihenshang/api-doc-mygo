package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Dragging the divider in a table header changes the name column width and
// the body inputs follow it.
func TestTableNameColumnResize(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	tb.tableWidths = nil
	tt.Frame() // initialize the default through the first table build

	name, ok := tt.Find("query 名称 1")
	if !ok {
		t.Fatal("query name input missing")
	}
	var split ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleSplitter && n.Bounds.H > 25 && n.Bounds.H < 40 && n.Bounds.W < 20 {
			split = n.Bounds
			break
		}
	}
	if split.W == 0 {
		t.Fatal("table column splitter missing")
	}
	before := *tableNameWidth(tb, "query", 150)
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(x, y)
	tt.Move(x+35, y)
	tt.Release(x+35, y)
	tt.Frame()

	after := *tableNameWidth(tb, "query", 150)
	if after <= before+10 {
		t.Errorf("table name width did not grow: before=%v after=%v", before, after)
	}
	grown, ok := tt.Find("query 名称 1")
	if !ok {
		t.Fatal("query name input missing after resize")
	}
	if grown.W <= name.W+5 {
		t.Errorf("name input did not follow the divider: before=%.1f after=%.1f", name.W, grown.W)
	}
}

// The body field table has the same draggable name column.
func TestFieldTableNameColumnResize(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tb := a.activeTab()
	tb.Req.Fields = []Field{{Name: "id", Type: "string", Required: true}}
	tb.Section, tb.BodyMode = 1, 1
	tt.Frame()

	name, ok := tt.Find("字段名 1")
	if !ok {
		t.Fatal("field name input missing")
	}
	var split ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleSplitter && n.Bounds.H > 25 && n.Bounds.H < 40 && n.Bounds.W < 20 {
			split = n.Bounds
			break
		}
	}
	if split.W == 0 {
		t.Fatal("field table splitter missing")
	}
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(x, y)
	tt.Move(x+25, y)
	tt.Release(x+25, y)
	tt.Frame()
	grown, ok := tt.Find("字段名 1")
	if !ok {
		t.Fatal("field name input missing after resize")
	}
	if grown.W <= name.W+3 {
		t.Errorf("field name did not follow the divider: before=%.1f after=%.1f", name.W, grown.W)
	}
}
