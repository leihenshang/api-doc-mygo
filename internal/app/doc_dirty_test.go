package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A document being edited must show the unsaved dot on its tab, the same way a
// request does. The bug this covers: the editor compared the buffer version
// with a reading taken in the same frame, and a keystroke is applied while the
// frame is built, so both readings were the new one and the edit went unseen.
func TestDocumentEditShowsUnsavedDot(t *testing.T) {
	a, tt, tb := openDocForTyping(t)

	tt.Type("XY")
	tt.Frame()

	if !a.tabDirty(tb) {
		t.Fatal("editing a document did not mark the tab dirty")
	}
	if !tt.HasText("未保存") {
		t.Errorf("the tab shows no unsaved dot; texts=%q", tt.Texts())
	}
	if tb.Md.source != "# 文档XY\n\n" {
		t.Errorf("editor source = %q, want the typed text", tb.Md.source)
	}
}

// Opening a document, or switching to source view, must not mark it dirty: the
// mode switch resets the buffer, and that bump is not an edit.
func TestOpeningDocumentAndSwitchingModeStayClean(t *testing.T) {
	a, tt, tb := openDocReady(t)

	if a.tabDirty(tb) {
		t.Error("a freshly opened document is marked dirty")
	}

	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.tabDirty(tb) {
		t.Error("switching to source view marked the document dirty")
	}
	if tt.HasText("未保存") {
		t.Error("the unsaved dot appeared without an edit")
	}
}

// Saving clears the dot, and further typing brings it back: the indicator has
// to follow the saved state, not just go on once.
func TestSavingClearsUnsavedDot(t *testing.T) {
	a, tt, tb := openDocForTyping(t)

	tt.Type("X")
	tt.Frame()
	if !a.tabDirty(tb) {
		t.Fatal("typing did not mark the document dirty")
	}

	if _, err := a.saveTab(tb); err != nil {
		t.Fatalf("save: %v", err)
	}
	tt.Frame()
	if a.tabDirty(tb) {
		t.Error("the tab is still dirty after saving")
	}
	if tt.HasText("未保存") {
		t.Error("the unsaved dot is still shown after saving")
	}

	// Typing again must raise it again.
	r, ok := tt.Find("Code editor")
	if !ok {
		t.Fatal("editor not found")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + 20})
	tt.Frame()
	tt.Type("Y")
	tt.Frame()
	if !a.tabDirty(tb) {
		t.Error("typing after a save did not mark the document dirty again")
	}
}

// openDocReady opens a new document in source mode with the editor focused, so
// a test can type straight away.
func openDocReady(t *testing.T) (*app, *ui.Tester, *tab) {
	t.Helper()
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newDocAt("", "文档")
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.Md == nil {
		t.Fatal("no document editor")
	}
	return a, tt, tb
}

// openDocForTyping is openDocReady switched to source view with the caret in
// the editor, the state a keystroke needs.
func openDocForTyping(t *testing.T) (*app, *ui.Tester, *tab) {
	t.Helper()
	a, tt, tb := openDocReady(t)
	if err := tt.Click("源码"); err != nil {
		t.Fatalf("switch to source: %v", err)
	}
	tt.Frame()
	rect, ok := tt.Find("Code editor")
	if !ok {
		t.Fatal("source editor not on screen")
	}
	tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + 20})
	tt.Frame()
	return a, tt, tb
}
