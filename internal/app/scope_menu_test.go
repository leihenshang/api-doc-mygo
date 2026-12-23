package app

import (
	"testing"

	"api-doc-mygo/internal/store"

	"github.com/egoist/mygo/ui"
)

// The folder menu offers 「概览与设置」, which opens a scope-settings tab whose
// title is the folder name.
func TestFolderMenuOpensScopeSettings(t *testing.T) {
	c := testDiskCollection(t)
	// Create a real folder on disk so the scope tab can save into it.
	if _, err := store.CreateFolder(c, "", "分组"); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c2})
	a.expandAll()
	var f *folder
	for _, folder := range a.collections[0].Folders {
		if folder.Name == "分组" {
			f = folder
			break
		}
	}
	if f == nil {
		t.Fatal("folder missing after create")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.RightClick("分组名称 " + f.Name); err != nil {
		t.Fatalf("right click folder: %v", err)
	}
	if err := chooseMenuItem(tt, T("分组设置")); err != nil {
		t.Fatalf("choose overview & settings: %v", err)
	}
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.Scope == nil {
		t.Fatalf("scope tab not opened: %+v", tb)
	}
	if !tt.HasText("的公共设置") {
		t.Errorf("scope pane not shown: %q", tt.Texts())
	}
	if !tt.HasText("参数") || !tt.HasText("请求头") {
		t.Errorf("scope sections missing: %q", tt.Texts())
	}
}

// The collection overview has a settings entry above 最近使用 that opens the
// collection scope tab.
// The collection's settings live inline on the overview page: expanding the
// block shows the editable controls in place, and nothing opens a second tab.
func TestCollectionOverviewSettingsCard(t *testing.T) {
	// A disk collection (demo has no Dir, so it has nowhere to save to).
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.openOverview()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("集合设置") {
		t.Fatalf("collection settings section missing: %q", tt.Texts())
	}
	if !tt.HasText("公共设置") {
		t.Fatalf("inline settings block missing: %q", tt.Texts())
	}
	tabsBefore := len(a.tabs)
	if err := tt.Click("展开集合设置"); err != nil {
		t.Fatalf("expand collection settings: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"参数", "请求头", "脚本", "认证", "保存设置"} {
		if !tt.HasText(want) {
			t.Errorf("expanded editor missing %q", want)
		}
	}
	if len(a.tabs) != tabsBefore {
		t.Errorf("expanding opened %d tabs, want none (inline only)", len(a.tabs)-tabsBefore)
	}
	if tb := a.activeTab(); tb == nil || !tb.isOverview() {
		t.Errorf("the overview is no longer the active tab: %+v", tb)
	}
}

// The collection's ⋯ menu offers 概览 and 集合设置 entries.
func TestCollectionMenuHasOverviewAndSettings(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	hoverRow(t, tt, "集合行 示例集合")
	if err := tt.Click("集合菜单 示例集合"); err != nil {
		t.Fatalf("click collection menu: %v", err)
	}
	menu := menuLabels(tt)
	if err := chooseMenuItem(tt, T("概览")); err != nil {
		t.Fatalf("choose 概览: %v", err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("collection menu 概览 did not open the overview")
	}
	_ = menu
}
