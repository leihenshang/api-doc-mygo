package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// menuGroups splits menuLabels(tt) into the blocks between separators, so a test can
// assert which actions share a group rather than only that they exist.
func menuGroups(menu []string) [][]string {
	var out [][]string
	var cur []string
	for _, it := range menu {
		if it == "-" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, it)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// groupOf returns the index of the block that holds item, or -1.
func groupOf(groups [][]string, item string) int {
	for i, g := range groups {
		for _, it := range g {
			if it == item {
				return i
			}
		}
	}
	return -1
}

func assertSameGroup(t *testing.T, groups [][]string, what, a, b string) {
	t.Helper()
	ga, gb := groupOf(groups, a), groupOf(groups, b)
	if ga < 0 || gb < 0 {
		t.Fatalf("%s: %q (block %d) or %q (block %d) missing from %v", what, a, ga, b, gb, groups)
	}
	if ga != gb {
		t.Errorf("%s: %q and %q should share a group, got blocks %d and %d (%v)", what, a, b, ga, gb, groups)
	}
}

func assertDifferentGroup(t *testing.T, groups [][]string, what, a, b string) {
	t.Helper()
	ga, gb := groupOf(groups, a), groupOf(groups, b)
	if ga < 0 || gb < 0 {
		t.Fatalf("%s: %q (block %d) or %q (block %d) missing from %v", what, a, ga, b, gb, groups)
	}
	if ga == gb {
		t.Errorf("%s: %q and %q must be separated, both in block %d (%v)", what, a, b, ga, groups)
	}
}

// The collection menu groups actions by kind: view/settings, create,
// import/export, tree & file, close. Only the lines changed; every item is
// still there, in its old relative order.
func TestCollectionMenuGrouped(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.RightClick("集合行 示例集合"); err != nil {
		t.Fatalf("right click collection: %v", err)
	}
	menu := menuLabels(tt)
	closeMenu(tt)

	assertSameGroup(t, menuGroups(menu), "集合菜单", "概览", "集合设置")
	assertSameGroup(t, menuGroups(menu), "集合菜单", "新建请求", "新建分组")
	assertSameGroup(t, menuGroups(menu), "集合菜单", "导入集合…", "导出集合…")
	assertSameGroup(t, menuGroups(menu), "集合菜单", "刷新集合", "在文件管理器中打开")

	assertDifferentGroup(t, menuGroups(menu), "集合菜单", "集合设置", "新建请求")
	assertDifferentGroup(t, menuGroups(menu), "集合菜单", "新建分组", "导入集合…")
	assertDifferentGroup(t, menuGroups(menu), "集合菜单", "导出集合…", "刷新集合")
	assertDifferentGroup(t, menuGroups(menu), "集合菜单", "在文件管理器中打开", "关闭集合")

	// Order preserved: the original sequence is still a subsequence.
	want := []string{"概览", "集合设置", "复制提示信息", "新建请求", "新建 gRPC 请求", "新建 WebSocket 请求",
		"新建 SSE 请求", "新建 MD 文档", "新建分组", "导入集合…", "导出集合…",
		"刷新集合", "展开全部", "折叠全部", "在文件管理器中打开", "关闭集合"}
	var got []string
	for _, it := range menu {
		if it != "-" {
			got = append(got, it)
		}
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("collection menu items or order changed:\n got  %v\n want %v", got, want)
	}
}

// The folder menu now puts 在文件管理器中打开 in its own group instead of
// inside the create block; clone/rename/delete form the manage group.
func TestFolderMenuGrouped(t *testing.T) {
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
	if err := tt.RightClick("分组行 " + f.Name); err != nil {
		t.Fatalf("right click folder: %v", err)
	}
	menu := menuLabels(tt)
	closeMenu(tt)

	groups := menuGroups(menu)
	assertSameGroup(t, groups, "分组菜单", "新建子分组", "在此新建 MD 文档")
	assertSameGroup(t, groups, "分组菜单", "克隆分组", "删除分组…")
	assertDifferentGroup(t, groups, "分组菜单", "分组设置", "新建子分组")
	assertDifferentGroup(t, groups, "分组菜单", "在此新建 MD 文档", "在文件管理器中打开")
	assertDifferentGroup(t, groups, "分组菜单", "在文件管理器中打开", "克隆分组")
	assertDifferentGroup(t, groups, "分组菜单", "删除分组…", "刷新集合")
}

// The request menu: open/copy/browse · rename+save-as · delete.
func TestRequestMenuGrouped(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	a.setBranchOpen(collectionKey(col), true)
	r := col.Requests[0]
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.RightClick("请求行 " + r.Name); err != nil {
		t.Fatalf("right click request: %v", err)
	}
	menu := menuLabels(tt)
	closeMenu(tt)

	groups := menuGroups(menu)
	assertSameGroup(t, groups, "请求菜单", "打开", "复制 URL")
	assertSameGroup(t, groups, "请求菜单", "重命名…", "另存为…")
	assertDifferentGroup(t, groups, "请求菜单", "在文件管理器中打开", "重命名…")
	assertDifferentGroup(t, groups, "请求菜单", "另存为…", "删除…")
}

// The separators are presentation only: choosing an item still runs its action.
// 在文件管理器中打开 moved into its own group and must still resolve the same
// path it did before.
func TestTreeMenuItemsStillAct(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	if len(col.Folders) == 0 {
		t.Fatal("demo collection has no folder")
	}
	f := col.Folders[0]
	// Give the collection a directory so the file-manager entry is enabled.
	col.Dir = t.TempDir()

	var opened []string
	orig := openPath
	openPath = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openPath = orig })

	a.setBranchOpen(collectionKey(col), true)
	a.setBranchOpen(folderKey(col, f), true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if err := tt.RightClick("分组行 " + f.Name); err != nil {
		t.Fatalf("right click folder: %v", err)
	}
	if err := chooseMenuItem(tt, "在文件管理器中打开"); err != nil {
		t.Fatalf("choose 在文件管理器中打开: %v", err)
	}
	tt.Frame()
	want := col.Dir + "/" + f.Path
	if len(opened) != 1 || opened[0] != want {
		t.Errorf("opened %v, want [%q]", opened, want)
	}

	// Closing a folder group's neighbours is untouched too: 分组设置 still opens
	// its settings tab.
	tt.Frame()
	if err := tt.RightClick("分组行 " + f.Name); err != nil {
		t.Fatalf("right click folder again: %v", err)
	}
	if err := chooseMenuItem(tt, "分组设置"); err != nil {
		t.Fatalf("choose 分组设置: %v", err)
	}
	tt.Frame()
	if tb := a.activeTab(); tb == nil || tb.Scope == nil {
		t.Error("分组设置 no longer opens a scope tab")
	}
}
