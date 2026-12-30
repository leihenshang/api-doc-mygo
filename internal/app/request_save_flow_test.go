package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A request created from the tree already has an ID, so Ctrl/Cmd+S must write
// it without asking for a name.
func TestNewRequestSaveShortcut(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.newRequestInFolder("")
	tb := a.activeTab()
	if tb == nil {
		t.Fatalf("new request status=%q collections=%d", a.status, len(a.collections))
	}
	if tb.Req == nil || tb.Req.ID == "" {
		t.Fatalf("new request tab = %+v", tb)
	}
	if tb.Req.URL != "" {
		t.Fatalf("new request URL = %q, want empty", tb.Req.URL)
	}
	tb.Req.URL = "https://example.test/new"
	tb.Dirty = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if tb.Dirty {
		t.Error("tab still dirty after Ctrl/Cmd+S")
	}
	data, err := os.ReadFile(filepath.Join(a.collections[0].Dir, filepath.FromSlash(tb.Req.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "https://example.test/new") {
		t.Errorf("saved file lacks new URL:\n%s", data)
	}
}

// Editing the title in the request detail and saving must rename the request
// in the collection tree right away: the tree reads the collection objects,
// while the editor edits a draft clone.
func TestSaveRequestNameUpdatesTree(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "旧名字"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.treeOpen = map[string]bool{collectionKey(c): true}
	r := c.Requests[0]
	old := r.Name
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	const renamed = "改名后的请求"
	if err := tt.Click("请求名称"); err != nil {
		t.Fatalf("focus title: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(renamed)
	tt.Frame()
	if !a.activeTab().Dirty {
		t.Fatal("editing the title should mark the tab dirty")
	}

	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()

	if got := a.collections[0].Requests[0].Name; got != renamed {
		t.Errorf("in-memory request name = %q, want %q", got, renamed)
	}
	if !tt.HasText("请求行 "+renamed) || tt.HasText("请求行 "+old) {
		t.Errorf("tree did not follow the rename: %q", tt.Texts())
	}
	if a.activeTab().Dirty {
		t.Error("tab still dirty after save")
	}
	data, err := os.ReadFile(filepath.Join(c.Dir, filepath.FromSlash(r.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), renamed) {
		t.Errorf("saved file lacks the new name:\n%s", data)
	}
}

// 请求标题行的保存图标位于历史时钟右侧；编辑请求后高亮，保存后恢复。
func TestRequestSaveButtonInTitleAndHighlightsDirty(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "高亮测试"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.treeOpen = map[string]bool{collectionKey(c): true}
	a.openRequest(c.Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	hist := mustAccess(t, tt, "历史记录")
	save := mustAccess(t, tt, "保存")
	if save.Bounds.X <= hist.Bounds.X {
		t.Fatalf("save not to the right of history: save=%+v history=%+v", save.Bounds, hist.Bounds)
	}
	if absF32(save.Bounds.Y-hist.Bounds.Y) > 1 {
		t.Errorf("save/history not aligned: save=%+v history=%+v", save.Bounds, hist.Bounds)
	}
	bg := func() (uint8, uint8, uint8) {
		return visColorAt(tt.Image(), save.Bounds.X+4, save.Bounds.Y+save.Bounds.H/2)
	}
	if r, g, b := bg(); r < 200 || g < 200 || b < 200 {
		t.Fatalf("clean save button background = (%d,%d,%d), want light surface", r, g, b)
	}

	if err := tt.Click("请求名称"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("改了名字")
	tt.Frame()
	if !a.activeTab().Dirty {
		t.Fatal("editing title should mark the tab dirty")
	}
	if r, g, b := bg(); !(b > 150 && r < 120) {
		t.Fatalf("dirty save button background = (%d,%d,%d), want accent blue", r, g, b)
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.activeTab().Dirty {
		t.Fatal("save did not clear dirty")
	}
	if r, g, b := bg(); r < 200 || g < 200 || b < 200 {
		t.Errorf("save button background after save = (%d,%d,%d), want light surface", r, g, b)
	}
}

// A scratch tab has no path; Ctrl/Cmd+S opens Save As instead of failing.
func TestScratchSaveShortcutOpensSaveAs(t *testing.T) {
	a := testApp()
	a.newScratch()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !a.saveAsOpen.Get() {
		t.Fatalf("save-as did not open: status=%q", a.status)
	}
	if a.saveAsName == "" {
		t.Error("save-as name is empty")
	}
}
