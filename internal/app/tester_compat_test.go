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

// menuOpen reports whether a menu shows: the system's (tt.Menu) or one drawn
// in the window by a ui.PopoverMenuButton.
func menuOpen(tt *ui.Tester) bool {
	return len(tt.Menu()) > 0 || len(menuRows(tt)) > 0
}

// menuRow is one row of a menu drawn in the window.
type menuRow struct {
	name     string
	y, bot   float32
	disabled bool
	bounds   ui.Rect
}

// menuRows returns the rows of the menu drawn in the window, top to bottom. In
// mygo 1.0 PopoverMenuButton draws its menu in the window instead of handing
// it to the system, so its items show up as RoleMenuItem entries of the access
// tree rather than through Tester.Menu.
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
		rows = append(rows, menuRow{ai.Name, ai.Bounds.Y, ai.Bounds.Y + ai.Bounds.H, ai.Disabled, ai.Bounds})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].y < rows[j].y })
	return rows
}

// menuLabels returns the labels of the menu showing, in order: the system
// menu's from tt.Menu ("-" for its separators), or those of the menu drawn in
// the window, with "-" where two rows are set apart as groups are (a drawn
// separator is a gap between the rows, as the access tree has no separator
// role).
func menuLabels(tt *ui.Tester) []string {
	if m := tt.Menu(); len(m) > 0 {
		return m
	}
	rows := menuRows(tt)
	if len(rows) == 0 {
		return nil
	}
	const sepGap float32 = 2
	out := make([]string, 0, len(rows))
	for i, r := range rows {
		if i > 0 && r.y-rows[i-1].bot > sepGap {
			out = append(out, "-")
		}
		out = append(out, r.name)
	}
	return out
}

// chooseMenuItem activates the item labeled label of the menu showing: the
// system's through tt.ChooseMenuItem, or the row of a menu drawn in the
// window by a click on it. It reports the errors the system one does — no
// menu, no such item, a disabled item — so tests keep what they checked.
func chooseMenuItem(tt *ui.Tester, label string) error {
	if len(tt.Menu()) > 0 {
		return tt.ChooseMenuItem(label)
	}
	for _, r := range menuRows(tt) {
		if r.name != label {
			continue
		}
		if r.disabled {
			return fmt.Errorf("ui: menu item %q is disabled", label)
		}
		tt.ClickAt(r.bounds.Center())
		tt.Frame()
		return nil
	}
	if len(tt.AccessAll()) == 0 {
		return fmt.Errorf("ui: no menu shows")
	}
	return fmt.Errorf("ui: no menu item %q", label)
}

// closeMenu closes the menu showing without choosing an item: tt.CloseMenu
// for the system's, Escape for one drawn in the window (layerEscape).
func closeMenu(tt *ui.Tester) {
	if len(tt.Menu()) > 0 || tt.SystemMenu() != nil {
		tt.CloseMenu()
		return
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}
