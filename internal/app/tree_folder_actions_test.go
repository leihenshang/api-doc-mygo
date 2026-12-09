package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// folderRowContext expands the demo root and its first folder: it returns the
// app, the folder, the tester already framed once, and that folder's row.
func folderRowContext(t *testing.T) (*app, *folder, *ui.Tester, ui.Rect) {
	t.Helper()
	a := testApp()
	col := a.collections[0]
	if len(col.Folders) == 0 {
		t.Fatal("demo collection has no folder")
	}
	f := col.Folders[0]
	a.setBranchOpen(collectionKey(col), true)
	a.setBranchOpen(folderKey(col, f), true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	row, ok := tt.Find("分组行 " + f.Name)
	if !ok {
		t.Fatalf("folder row %q not found", f.Name)
	}
	return a, f, tt, row
}

// A folder row's "···" and gear must survive their own menu opening. That menu
// is a native popup: it takes the pointer, so row.Hovered() is false the moment
// it shows. The two buttons used to be Opacity(0)+IgnoreInput(true) whenever the
// row was not hovered, so they disappeared under their own menu — the one thing
// request and collection rows never did. They are drawn with only a fade now.
func TestFolderRowActionsSurviveHoverLoss(t *testing.T) {
	_, f, tt, row := folderRowContext(t)
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	tt.Move(600, 400)
	tt.Frame()

	if err := tt.Click("分组菜单 " + f.Name); err != nil {
		t.Fatalf("menu button unreachable once the row is not hovered: %v", err)
	}
	tt.Frame()
	if menu := tt.Menu(); len(menu) == 0 {
		t.Fatal("clicking the folder's ··· after hover loss opened no menu")
	}
}

// The same for the gear: it stays clickable and still opens the folder's
// settings tab, which also selects the row.
func TestFolderGearReachableWhenNotHovered(t *testing.T) {
	a, f, tt, _ := folderRowContext(t)
	tabsBefore := len(a.tabs)

	if err := tt.Click("分组面板 " + f.Name); err != nil {
		t.Fatalf("gear unreachable at rest: %v", err)
	}
	tt.Frame()
	if len(a.tabs) != tabsBefore+1 {
		t.Fatalf("gear opened %d tabs, want 1", len(a.tabs)-tabsBefore)
	}
	tb := a.activeTab()
	if tb == nil || tb.Scope == nil || tb.Scope.FolderPath != f.Path {
		t.Fatalf("gear did not open the folder's settings: %+v", tb)
	}
	// Opening the settings selects the row, so it is lit rather than resting.
	if !a.folderSelected(a.collections[0], f) {
		t.Error("opening the folder settings did not select the folder")
	}
}

// At rest the buttons are dimmed but present: the row keeps its two actions in
// the layout rather than reserving space for something invisible.
func TestFolderRowActionsAreDimmedNotHidden(t *testing.T) {
	_, f, tt, _ := folderRowContext(t)

	for _, name := range []string{"分组菜单 " + f.Name, "分组面板 " + f.Name} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%q has no layout box at rest", name)
		}
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("%q is laid out with no size (%+v)", name, r)
		}
	}
	// 0.45 is a fade, not a hide; anything at or below ~0 would light nothing.
	if appTreeRowActionResting <= 0 || appTreeRowActionResting >= 1 {
		t.Errorf("appTreeRowActionResting = %v, want 0 < v < 1", appTreeRowActionResting)
	}
}

// Collection and request rows already kept their actions across the same
// transition; this pins that all three row kinds behave alike now.
func TestAllRowActionsSurviveHoverLoss(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	a.setBranchOpen(collectionKey(col), true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	labels := []string{"集合菜单 " + col.Name, "集合面板 " + col.Name}
	if len(col.Folders) > 0 {
		f := col.Folders[0]
		a.setBranchOpen(folderKey(col, f), true)
		tt.Frame()
		labels = append(labels, "分组菜单 "+f.Name, "分组面板 "+f.Name)
	}
	if len(col.Requests) > 0 {
		r := col.Requests[0]
		a.openRequest(r) // selecting shows its ··· even without hover
		tt.Frame()
		labels = append(labels, "请求菜单 "+r.Name)
	}

	for _, name := range labels {
		if _, ok := tt.Find(name); !ok {
			t.Errorf("%q is missing from the layout", name)
		}
	}
}
