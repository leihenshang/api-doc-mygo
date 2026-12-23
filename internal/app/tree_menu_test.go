package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func hasItem(menu []string, want string) bool {
	for _, item := range menu {
		if item == want {
			return true
		}
	}
	return false
}

// The collection row offers the same actions on right-click.
func TestCollectionContextMenu(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.RightClick("集合行 示例集合"); err != nil {
		t.Fatalf("right click collection: %v", err)
	}
	menu := menuLabels(tt)
	for _, want := range []string{"新建请求", "新建 MD 文档", "刷新集合", "在文件管理器中打开", "关闭集合"} {
		if !hasItem(menu, want) {
			t.Errorf("context menu %q missing %q", menu, want)
		}
	}
	closeMenu(tt)
}

// The ⋯ button opens the very same menu; choosing from it acts on the app. It
// shows only while the row is hovered, so the pointer goes there first.
func TestCollectionMoreButtonMenu(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	hoverRow(t, tt, "集合行 示例集合")
	if err := tt.Click("集合菜单 示例集合"); err != nil {
		t.Fatalf("click collection menu: %v", err)
	}
	menu := menuLabels(tt)
	if !hasItem(menu, "刷新集合") || !hasItem(menu, "新建请求") {
		t.Fatalf("more menu %q lacks the collection actions", menu)
	}
	if err := chooseMenuItem(tt, "新建请求"); err != nil {
		t.Fatalf("choose new request: %v", err)
	}
	tt.Frame()
	if len(a.tabs) != 1 || a.activeTab() == nil || a.activeTab().Req == nil {
		t.Fatalf("new request not opened: tabs %d", len(a.tabs))
	}
}

// "打开集合" goes through the system directory picker, not a text field.
func TestOpenCollectionUsesDirectoryPicker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 选择器集合\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{dir}, nil }
	t.Cleanup(func() { pickDirectory = orig })

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("切换集合"); err != nil {
		t.Fatalf("open collection chip: %v", err)
	}
	if err := chooseMenuItem(tt, "打开集合…"); err != nil {
		t.Fatalf("choose open collection: %v", err)
	}
	if len(a.collections) != 2 {
		t.Fatalf("collections = %d, want 2", len(a.collections))
	}
	if a.collections[1].Name != "选择器集合" {
		t.Errorf("opened collection %q", a.collections[1].Name)
	}
}

// A picker failure reports itself and opens nothing: the button leads straight
// to the system dialog now, so this is the only place an error can surface.
func TestOpenCollectionPickerError(t *testing.T) {
	orig := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return nil, os.ErrPermission }
	t.Cleanup(func() { pickDirectory = orig })

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("切换集合"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "打开集合…"); err != nil {
		t.Fatal(err)
	}
	if len(a.collections) != 1 {
		t.Errorf("collections = %d, want 1", len(a.collections))
	}
	if !toastMentions(a, "选择目录失败") || !a.statusErr {
		t.Errorf("toasts = %+v (err=%v), want a 选择目录失败 error", a.errToasts, a.statusErr)
	}
}

// Picking a folder that is not a collection asks whether to initialise it, and
// adds nothing until the user answers.
func TestOpenCollectionAsksToInitPlainFolder(t *testing.T) {
	dir := t.TempDir()
	orig := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{dir}, nil }
	t.Cleanup(func() { pickDirectory = orig })

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("切换集合"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "打开集合…"); err != nil {
		t.Fatal(err)
	}
	if len(a.collections) != 1 {
		t.Errorf("collections = %d, want 1: a plain folder must not open before the user agrees", len(a.collections))
	}
	// The plain folder now leads to a question rather than an error: it is the
	// one outcome the user can act on. See TestConfirmingInitCreatesManifestAndOpens
	// for the yes path and TestDecliningInitLeavesDirectoryUntouched for the no path.
	if !a.confirmOpen.Get() || a.confirmOK != "初始化" {
		t.Errorf("want an initialise confirmation, got open=%v ok=%q status=%q", a.confirmOpen.Get(), a.confirmOK, a.status)
	}
	if a.statusErr {
		t.Errorf("status %q marked as error; a missing manifest is a question, not a failure", a.status)
	}
}

// Folders, requests and documents sort together by info.seq, and filtering
// keeps a folder whose descendant matches (documents included).
func TestTreeEntriesOrderAndFilter(t *testing.T) {
	f := &folder{Name: "分组", Path: "分组", Seq: 1,
		Requests: []*Request{{Name: "r2", Folder: "分组", Seq: 2}},
		Docs:     []*mdDoc{{Name: "d1", Folder: "分组", Seq: 1}},
	}
	c := &collection{Name: "c", Folders: []*folder{f}, Requests: []*Request{{Name: "r3", Seq: 3}}}
	a := newApp([]*collection{c})

	got := a.treeEntries(c, f)
	if len(got) != 2 || got[0].name != "d1" || got[1].name != "r2" {
		t.Fatalf("folder order = %+v", got)
	}
	root := a.treeEntries(c, nil)
	if len(root) != 2 || root[0].name != "分组" || root[1].name != "r3" {
		t.Fatalf("root order = %+v", root)
	}

	a.setFilter("d1")
	vis := a.visibleEntries(c, nil)
	if len(vis) != 1 || vis[0].kind != entryFolder {
		t.Fatalf("filter should keep the folder for a matching document: %+v", vis)
	}
}

// Renaming rewrites the file name and info.name; deleting removes the file.
func TestRenameAndDeleteRequestFile(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "list.yml"), []byte(
		"info:\n  name: 列表\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: 'http://example.com'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	if err := renameRequestFile(c, r, "改名"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "改名.yml")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "list.yml")); err == nil {
		t.Error("old file still exists")
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Requests) != 1 || c2.Requests[0].Name != "改名" {
		t.Fatalf("reloaded request = %+v", c2.Requests)
	}
	if err := deleteRequestFile(c2, c2.Requests[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "改名.yml")); err == nil {
		t.Error("request file was not deleted")
	}
}

// A document keeps its uid and body when renamed; the frontmatter name and
// the file name both change.
func TestRenameDocFile(t *testing.T) {
	c := testDiskCollection(t)
	d, err := createDoc(c, "", "旧名")
	if err != nil {
		t.Fatal(err)
	}
	if err := renameDocFile(c, d, "新名"); err != nil {
		t.Fatal(err)
	}
	if d.Path != "新名.md" {
		t.Errorf("path = %q", d.Path)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	docs := allDocs(c2)
	if len(docs) != 1 || docs[0].Name != "新名" || docs[0].ID != d.ID {
		t.Fatalf("reloaded docs = %+v", docs)
	}
	if !strings.Contains(docs[0].Content, "# 旧名") {
		t.Errorf("body should be untouched: %q", docs[0].Content)
	}
}

// Creating a folder writes folder.yml with the next seq, and reloads as a
// regular folder (top level and nested).
func TestCreateFolderWritesFolderYML(t *testing.T) {
	c := testDiskCollection(t)
	rel, err := createFolder(c, "", "新分组")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "新分组" {
		t.Fatalf("rel = %q", rel)
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, "新分组", "folder.yml"))
	if err != nil {
		t.Fatalf("folder.yml missing: %v", err)
	}
	if !strings.Contains(string(b), "name: 新分组") || !strings.Contains(string(b), "seq: 1") {
		t.Errorf("folder.yml = %q", b)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Folders) != 1 || c2.Folders[0].Name != "新分组" || c2.Folders[0].Seq != 1 {
		t.Fatalf("folders = %+v", c2.Folders)
	}
	child, err := createFolder(c2, "新分组", "子分组")
	if err != nil {
		t.Fatal(err)
	}
	if child != "新分组/子分组" {
		t.Errorf("nested rel = %q", child)
	}
}

// Cancelling the picker changes nothing.
func TestOpenCollectionCancelled(t *testing.T) {
	orig := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return nil, nil }
	t.Cleanup(func() { pickDirectory = orig })

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("切换集合"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "打开集合…"); err != nil {
		t.Fatal(err)
	}
	if len(a.collections) != 1 {
		t.Errorf("cancel added a collection: %d", len(a.collections))
	}
}

// The folder ··· menu must survive the pointer leaving the row for the menu,
// and its protocol entries must create the right kind.
func TestFolderMenuStaysOpenAndCreatesGRPC(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "用户"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.expandAll()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	row, ok := tt.Find("分组行 用户")
	if !ok {
		t.Fatal("folder row missing")
	}
	tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	if err := tt.Click("分组菜单 用户"); err != nil {
		t.Fatal(err)
	}
	// Leaving the row must not close the menu: the ··· node stays alive.
	tt.MoveTo(ui.Point{X: 760, Y: 480})
	tt.Frame()
	if len(menuLabels(tt)) == 0 {
		t.Fatal("folder menu closed when the pointer left the row")
	}
	if err := chooseMenuItem(tt, "在此新建 gRPC 请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	found := false
	for _, f := range a.collections[0].Folders {
		for _, r := range f.Requests {
			if r.Kind == "grpc" {
				found = true
			}
		}
	}
	if !found {
		t.Error("folder menu did not create a gRPC request")
	}
}
