package app

import (
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"
)

// clickWith clicks the center of the element labeled or showing s while
// holding mods, as a Shift-click. mygo 1.0's Tester has no ClickWith: Press
// and Release take a Point, so the target is looked up first. It sends
// nothing and returns an error when no element matches, as the old one did.
func clickWith(tt *ui.Tester, mods ui.Modifiers, s string) error {
	r, ok := tt.Find(s)
	if !ok {
		return fmt.Errorf("ui: no element labeled or showing %q", s)
	}
	p := r.Center()
	tt.Press(p, mods)
	tt.Release(p)
	return nil
}

// menuRow is one row of a menu drawn in the window, as the geometry tests
// read it (icon column ink, disabled rows). Choosing and closing go through
// Tester.Menu / ChooseMenuItem / CloseMenu, which cover the system's menu and
// the drawn one alike.
type menuRow struct {
	name     string
	disabled bool
	bounds   ui.Rect
}

// menuRows returns the rows of the menu drawn in the window, top to bottom.
func menuRows(tt *ui.Tester) []menuRow {
	infos := tt.AccessAll()
	var panel ui.Rect
	hasPanel := false
	for _, ai := range infos {
		if ai.Role == ui.RoleMenu && !ai.Offscreen && ai.Bounds.W > 0 {
			panel, hasPanel = ai.Bounds, true
		}
	}
	var rows []menuRow
	for _, ai := range infos {
		switch ai.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
		default:
			continue
		}
		if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
			continue
		}
		if hasPanel && !panel.Contains(ai.Bounds.Center()) {
			continue
		}
		rows = append(rows, menuRow{ai.Name, ai.Disabled, ai.Bounds})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].bounds.Y < rows[j].bounds.Y })
	return rows
}

// menuOpen reports whether a menu shows, the system's or one drawn in the
// window.
func menuOpen(tt *ui.Tester) bool {
	return len(tt.Menu()) > 0
}

// menuLabels returns the labels of the menu showing, in order, "-" for its
// separators, or nil while none shows.
func menuLabels(tt *ui.Tester) []string {
	return tt.Menu()
}

// chooseMenuItem activates the item labeled label of the menu showing, closing
// it, and reports the errors the Tester's does — no menu, no such item, a
// disabled item — so tests keep what they checked.
func chooseMenuItem(tt *ui.Tester, label string) error {
	return tt.ChooseMenuItem(label)
}

// closeMenu closes the menu showing without choosing an item.
func closeMenu(tt *ui.Tester) {
	tt.CloseMenu()
}
