package app

import (
	"github.com/egoist/mygo/ui"
)

// requestMenuKey and docMenuKey name a request's and a document's "···" menu in
// app.treeMenuOpen. Roots and folders already carry a key and reuse it; these
// two row kinds have none, so they get their own prefix.
func requestMenuKey(r *Request) string { return "reqmenu:" + r.ID }

// pruneTreeMenuOpen drops keys whose row no longer exists. The map is written
// every frame and used to grow for the life of the session: a deleted,
// renamed or moved row left its key behind (always false, never removed).
// Called after anything that can make rows disappear.
func (a *app) pruneTreeMenuOpen() {
	if len(a.treeMenuOpen) == 0 {
		return
	}
	live := make(map[string]bool, len(a.treeMenuOpen))
	for _, col := range a.collections {
		live[collectionKey(col)] = true
		for _, f := range allFolders(col) {
			live[folderKey(col, f)] = true
		}
		for _, r := range allRequests(col) {
			live[requestMenuKey(r)] = true
		}
		for _, d := range allDocs(col) {
			live[docMenuKey(d)] = true
		}
	}
	for k := range a.treeMenuOpen {
		if !live[k] {
			delete(a.treeMenuOpen, k)
		}
	}
}

func docMenuKey(d *mdDoc) string { return "docmenu:" + d.Path }

// menuSignal is the popover-open signal of the row keyed key, made the first
// time the row asks for it. The menu's own signal is what ui.Popover follows,
// so the map holds signals rather than bools: the view runs once, and a bool
// copied out of the map could never close the menu again.
func (a *app) menuSignal(key string) *ui.Signal[bool] {
	if a.treeMenuOpen == nil {
		a.treeMenuOpen = map[string]*ui.Signal[bool]{}
	}
	sig := a.treeMenuOpen[key]
	if sig == nil {
		sig = ui.NewSignal(false)
		a.treeMenuOpen[key] = sig
	}
	return sig
}

// menuShown reports whether the row keyed key currently shows its "···" menu.
// Read it before the row's background is picked: the row stays lit while the
// menu is up even though the pointer has left it.
func (a *app) menuShown(key string) bool { return a.menuSignal(key).Peek() }

// treeMenuButton draws a row's "···" whose popover follows the row's own open
// signal.
func (a *app) treeMenuButton(label, key string, menu func(*ui.Menu)) ui.Element {
	return rowMoreButton(label, a.menuSignal(key), menu)
}
