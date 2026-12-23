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

// hoverRow parks the pointer on a row and frames, which is what makes that
// row's "···" and gear appear.
func hoverRow(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("row %q not found", label)
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
}

// At rest a row shows neither "···" nor gear, but both keep their 20px slot: a
// row that collapsed the space would shuffle its name sideways on hover. Hidden
// also means no input, so a stray click on the row's right edge cannot open a
// menu nobody asked for.
func TestFolderRowActionsHiddenAtRest(t *testing.T) {
	_, f, tt, _ := folderRowContext(t)

	for _, name := range []string{"分组菜单 " + f.Name, "分组面板 " + f.Name} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%q is not in the layout at rest", name)
		}
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("%q reserves no space (%+v)", name, r)
		}
		if err := tt.Click(name); err == nil {
			t.Errorf("%q took a click while hidden", name)
		}
	}
}

// Hovering the row brings them back, and they are live: the ··· opens its menu.
func TestFolderMoreButtonAppearsOnHover(t *testing.T) {
	_, f, tt, _ := folderRowContext(t)
	hoverRow(t, tt, "分组行 "+f.Name)

	if err := tt.Click("分组菜单 " + f.Name); err != nil {
		t.Fatalf("the ··· of a hovered row is unreachable: %v", err)
	}
	tt.Frame()
	if len(menuLabels(tt)) == 0 {
		t.Fatal("the ··· of a hovered row opened no menu")
	}
}

// The gear is hideable too, and still opens the folder's settings — which also
// selects the row, so it stays visible afterwards.
func TestFolderGearOpensSettingsFromHover(t *testing.T) {
	a, f, tt, _ := folderRowContext(t)
	tabsBefore := len(a.tabs)

	if err := tt.Click("分组面板 " + f.Name); err == nil {
		t.Fatal("the gear took a click while hidden")
	}
	hoverRow(t, tt, "分组行 "+f.Name)
	if err := tt.Click("分组面板 " + f.Name); err != nil {
		t.Fatalf("the gear of a hovered row is unreachable: %v", err)
	}
	tt.Frame()
	if len(a.tabs) != tabsBefore+1 {
		t.Fatalf("gear opened %d tabs, want 1", len(a.tabs)-tabsBefore)
	}
	tb := a.activeTab()
	if tb == nil || tb.Scope == nil || tb.Scope.FolderPath != f.Path {
		t.Fatalf("gear did not open the folder's settings: %+v", tb)
	}
	if !a.folderSelected(a.collections[0], f) {
		t.Error("opening the folder settings did not select the folder")
	}
}

// Root, folder and request rows all follow the same rule: hidden at rest, shown
// on hover, and the menu they open outlives the pointer leaving the row. That
// last part is why the menu is drawn in the window instead of by the system:
// a deleted button node would take its menu with it.
func TestAllRowKindsShowActionsOnHover(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	f := col.Folders[0]
	r := f.Requests[0]
	a.setBranchOpen(collectionKey(col), true)
	a.setBranchOpen(folderKey(col, f), true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	cases := []struct{ row, menu string }{
		{"集合行 " + col.Name, "集合菜单 " + col.Name},
		{"分组行 " + f.Name, "分组菜单 " + f.Name},
		{"请求行 " + r.Name, "请求菜单 " + r.Name},
	}
	for _, c := range cases {
		if _, ok := tt.Find(c.menu); !ok {
			t.Errorf("%q is missing from the layout", c.menu)
		}
		if err := tt.Click(c.menu); err == nil {
			t.Errorf("%q took a click at rest", c.menu)
		}
		hoverRow(t, tt, c.row)
		if err := tt.Click(c.menu); err != nil {
			t.Errorf("%q is unreachable while hovered: %v", c.menu, err)
			continue
		}
		tt.MoveTo(ui.Point{X: 760, Y: 480})
		tt.Frame()
		if len(menuLabels(tt)) == 0 {
			t.Errorf("%q closed when the pointer left the row", c.menu)
		}
		closeMenu(tt)
		tt.Frame()
	}
}
