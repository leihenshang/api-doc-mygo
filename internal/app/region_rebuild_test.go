package app

// 分区域重建用例：侧栏、标签栏与工作区各有自己的版本信号，树折叠/保存/重排标签
// 不重建正在编辑的工作区（URL 输入框保持焦点），该更新区域仍照常更新。

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// regionFixture builds a disk collection with two requests and opens the first.
func regionFixture(t *testing.T) (*app, *ui.Tester, *collection) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: 区域重建\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"甲请求", "乙请求"} {
		body := "info:\n  name: " + name + "\n  type: http\nhttp:\n  method: GET\n  url: http://example.test/" + name + "\n"
		if err := os.WriteFile(filepath.Join(dir, name+".yml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	for _, r := range c.Requests {
		if r.Name == "甲请求" {
			a.openRequest(r)
		}
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	return a, tt, c
}

// focusURL puts the keyboard focus in the URL field: a rebuilt workspace
// would dispose that field and lose the focus.
func focusURL(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("focus URL field: %v", err)
	}
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Fatal("the URL field did not take the focus")
	}
}

// Folding and expanding the tree redraws the sidebar alone: the request being
// edited keeps its URL field focused, while the tree rows appear and go.
func TestTreeFoldDoesNotRebuildWorkspace(t *testing.T) {
	a, tt, c := regionFixture(t)
	focusURL(t, tt)

	a.setBranchOpen(collectionKey(c), true)
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Error("expanding the tree rebuilt the workspace and dropped the URL field's focus")
	}
	if _, ok := tt.Find("请求行 甲请求"); !ok {
		t.Fatalf("expanded tree does not show the requests: %q", tt.Texts())
	}

	a.setBranchOpen(collectionKey(c), false)
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Error("folding the tree rebuilt the workspace and dropped the URL field's focus")
	}
	if _, ok := tt.Find("请求行 甲请求"); ok {
		t.Error("folded tree still shows the request rows")
	}
}

// Saving a request redraws the tree (its new name) and the tab strip (the
// dirty dot), and leaves the pane being edited alone: the URL field keeps its
// focus.
func TestSaveDoesNotRebuildWorkspace(t *testing.T) {
	a, tt, c := regionFixture(t)
	a.setBranchOpen(collectionKey(c), true)
	tt.Frame()
	focusURL(t, tt)

	tb := a.activeTab()
	tb.Req.Name = "甲请求改名"
	tb.Dirty = true
	tt.Frame()
	if _, err := a.saveTab(tb); err != nil {
		t.Fatalf("saveTab: %v", err)
	}
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Error("saving the request rebuilt the workspace and dropped the URL field's focus")
	}
	if _, ok := tt.Find("请求行 甲请求改名"); !ok {
		t.Errorf("the tree did not follow the renamed request: %q", tt.Texts())
	}
	if _, ok := tt.Find("标签：甲请求改名"); !ok {
		t.Errorf("the tab strip did not follow the renamed request: %q", tt.Texts())
	}
	if tb.Dirty {
		t.Error("saved tab is still dirty")
	}
}

// Reordering the tabs redraws the strip alone: the order changes and the URL
// field keeps its focus.
func TestMoveTabKeepsWorkspaceFocus(t *testing.T) {
	a, tt, c := regionFixture(t)
	for _, r := range c.Requests {
		if r.Name == "乙请求" {
			a.openRequest(r)
		}
	}
	tt.Frame()
	first, second := a.tabs[0].Seq, a.tabs[1].Seq
	if first == second {
		t.Fatal("two tabs share a sequence number")
	}
	focusURL(t, tt)

	a.moveTab(first, second)
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Error("moving a tab rebuilt the workspace and dropped the URL field's focus")
	}
	moved := false
	for _, tb := range a.tabs {
		if tb.Seq == first {
			moved = tb == a.tabs[1]
		}
	}
	if !moved {
		t.Fatalf("the tab did not move: %+v", a.tabs)
	}
}

// Duplicating a tab changes the strip and the work area (the copy becomes the
// active tab), which both still rebuild through their own bumps.
func TestDuplicateTabUpdatesStripAndWorkspace(t *testing.T) {
	a, tt, _ := regionFixture(t)
	a.duplicateTab(a.active)
	tt.Frame()
	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d, want 2 after duplicate", len(a.tabs))
	}
	if _, ok := tt.Find("副本"); !ok && !tt.HasText("甲请求 副本") {
		t.Errorf("the duplicated tab's name is not on screen: %q", tt.Texts())
	}
	if _, ok := tt.Find("请求地址"); !ok {
		t.Errorf("the duplicated tab's request pane was not drawn: %q", tt.Texts())
	}
}
