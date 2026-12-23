package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// treeAllMods is the modifier the native tree reads as "open or close all
// inside this branch": Option on macOS, Shift elsewhere.
func treeAllMods() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Alt
	}
	return ui.Shift
}

// The tree's Left and Right change its own expanded set: the app has to hear
// them and write treeOpen, or the next rebuild would fold the branches the
// keyboard just opened.
func TestTreeKeyboardExpandWritesBackToTreeOpen(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	colKey := collectionKey(col)
	folder := findFolder(col, "Beta 组")
	folderK := folderKey(col, folder)

	// Start folded, as at startup.
	a.collapseAtStartup()
	tt.Frame()
	if a.branchOpen(colKey) || a.branchOpen(folderK) {
		t.Fatal("collapseAtStartup should fold the tree")
	}
	if err := tt.Focus(T("请求树")); err != nil {
		t.Fatalf("focus tree: %v", err)
	}

	// Down chooses the first root, Right opens it.
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyRight)
	if !a.branchOpen(colKey) {
		t.Fatalf("Right on the root did not write it open: treeOpen=%v", a.treeOpen)
	}
	// Right moves to its first child (a folder), Right opens that.
	first := a.treeChildren(a.treeRoots()[0])[0]
	if first.kind != treeNodeFolder {
		t.Fatalf("fixture's first child = kind %d, want a folder", first.kind)
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	if !a.branchOpen(first.key) {
		t.Errorf("Right on the folder did not write it open: treeOpen=%v", a.treeOpen)
	}
	// Left closes it again.
	tt.Key(0, ui.KeyLeft)
	if a.branchOpen(first.key) {
		t.Errorf("Left did not write the folder closed: treeOpen=%v", a.treeOpen)
	}

	// Back on the root, the all-children modifier opens everything inside it.
	tt.Key(0, ui.KeyHome)
	tt.Key(treeAllMods(), ui.KeyRight)
	for _, f := range col.Folders {
		if !a.branchOpen(folderKey(col, f)) {
			t.Errorf("expand-all did not write folder %q open: treeOpen=%v", f.Name, a.treeOpen)
		}
	}

	// What the keyboard wrote survives a rebuild of the tree.
	tt.Frame()
	if !tt.HasText("删除用户") {
		t.Errorf("rebuild folded what the keyboard opened: %q", tt.Texts())
	}
}

// A search reveals branches of its own (see treeExpandedSet): the keys acting
// on those must not be written into treeOpen, and clearing the filter has to
// return to the folds the user left.
func TestTreeKeyboardWithFilterDoesNotWriteTreeOpen(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	colKey := collectionKey(col)
	folder := findFolder(col, "Beta 组")
	folderK := folderKey(col, folder)

	a.collapseAtStartup()
	tt.Frame()
	a.setFilter("删除用户")
	tt.Frame()
	if a.branchOpen(colKey) || a.branchOpen(folderK) {
		t.Fatal("setting a filter should not write treeOpen")
	}
	if !tt.HasText("删除用户") {
		t.Fatalf("search hit not shown: %q", tt.Texts())
	}
	if err := tt.Focus(T("请求树")); err != nil {
		t.Fatalf("focus tree: %v", err)
	}
	// The root is in the expanded set because the search revealed it: Left
	// and Right change the set, and nothing may reach treeOpen.
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	if a.branchOpen(colKey) || a.branchOpen(folderK) {
		t.Errorf("keys under a filter wrote treeOpen: %v", a.treeOpen)
	}

	a.setFilter("")
	tt.Frame()
	if tt.HasText("删除用户") {
		t.Errorf("clearing the filter left the tree expanded: %q", tt.Texts())
	}
}
