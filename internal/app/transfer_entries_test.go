package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Import/export has visible entries again: overview and the collection menu.
func TestTransferEntriesOpenDialog(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("概览导入导出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.transferOpen.Get() || a.transferMode != transferImport {
		t.Fatalf("overview entry: open=%v mode=%q", a.transferOpen.Get(), a.transferMode)
	}
	if !tt.HasText("导入 / 导出") || !tt.HasText("开始导入") {
		t.Errorf("transfer dialog not shown: %q", tt.Texts())
	}
	a.transferOpen.Set(false)
	tt.Frame()
	if err := tt.Click("导入 / 导出"); err != nil {
		t.Fatalf("tree toolbar entry: %v", err)
	}
	tt.Frame()
	if !a.transferOpen.Get() || a.transferMode != transferImport {
		t.Fatalf("toolbar entry: open=%v mode=%q", a.transferOpen.Get(), a.transferMode)
	}
	a.transferOpen.Set(false)
	tt.Frame()

	hoverRow(t, tt, "集合行 示例集合")
	if err := tt.Click("集合菜单 示例集合"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "导出集合…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.transferOpen.Get() || a.transferMode != transferExport {
		t.Fatalf("collection export entry: open=%v mode=%q", a.transferOpen.Get(), a.transferMode)
	}
	if !tt.HasText("导出格式") {
		t.Errorf("export controls not shown: %q", tt.Texts())
	}
}

// The export scope is a checkbox tree: no 全选/清空 buttons remain, and the
// root checkbox drives every group.
func TestExportScopeUsesCheckboxTree(t *testing.T) {
	a := testApp()
	a.transferOpen.Set(true)
	a.transferMode = transferExport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, gone := range []string{"导出清空", "导出全选", "分组全选"} {
		if _, ok := tt.Find(gone); ok {
			t.Errorf("old button %q still present", gone)
		}
	}
	if _, ok := tt.Find("导出全选勾选"); !ok {
		t.Fatalf("root checkbox missing: %q", tt.Texts())
	}
	if err := tt.Click("导出全选勾选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	reqs, docs := a.selectedExport(a.currentCollection())
	if len(reqs) != 0 || len(docs) != 0 {
		t.Fatalf("root uncheck did not clear: reqs=%d docs=%d", len(reqs), len(docs))
	}
	if err := tt.Click("导出全选勾选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	reqs, docs = a.selectedExport(a.currentCollection())
	if len(reqs) == 0 && len(docs) == 0 {
		t.Fatal("root check did not select the tree")
	}
}

// Export groups collapse and expand from their own chevrons, hiding only their
// own rows.
func TestExportTreeGroupsCollapse(t *testing.T) {
	a := testApp()
	a.transferOpen.Set(true)
	a.transferMode = transferExport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("导出请求 404 错误"); !ok {
		t.Fatal("export row missing before collapse")
	}
	closeBefore, ok := tt.Find("关闭导入导出")
	if !ok {
		t.Fatal("close button missing")
	}
	if err := tt.Click("折叠导出分组 工具"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("导出请求 404 错误"); ok {
		t.Error("collapsed group still shows its rows")
	}
	closeAfter, ok := tt.Find("关闭导入导出")
	if !ok {
		t.Fatal("close button missing after collapse")
	}
	if closeAfter.Y != closeBefore.Y {
		t.Errorf("dialog height changed on collapse: close y %.1f -> %.1f", closeBefore.Y, closeAfter.Y)
	}
	if err := tt.Click("展开导出分组 工具"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("导出请求 404 错误"); !ok {
		t.Error("expanded group does not show its rows")
	}
}

// The export format is a full-width field in the body; the action sits in the
// footer next to 取消 (ui设计/01 §2.1: the body never carries the submit).
func TestExportFormatAndActionInFooter(t *testing.T) {
	a := testApp()
	a.transferOpen.Set(true)
	a.transferMode = transferExport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sel, ok := tt.Find("导出格式")
	if !ok {
		t.Fatal("export format select missing")
	}
	btn, ok := tt.Find("导出集合")
	if !ok {
		t.Fatal("export button missing")
	}
	if sel.W < 300 {
		t.Errorf("export format width %.1f, want a full-width field", sel.W)
	}
	cancel, ok := tt.Find("关闭导入导出")
	if !ok {
		t.Fatal("cancel button missing")
	}
	if d := (btn.Y + btn.H/2) - (cancel.Y + cancel.H/2); d > 1 || d < -1 {
		t.Errorf("export button and cancel are not on the footer line")
	}
	if btn.Y < sel.Y+sel.H {
		t.Errorf("export button sits above the field: btn.y %.1f, field bottom %.1f", btn.Y, sel.Y+sel.H)
	}
	if btn.W > 120 {
		t.Errorf("export button width %.1f, want compact", btn.W)
	}
}

// Import paths come from the system picker; the text field only displays the
// chosen file or folder.
func TestImportPathUsesPickers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "collection.json")
	dir := t.TempDir()
	origFile, origDir := pickImportFile, pickDirectory
	pickImportFile = func() (string, error) { return file, nil }
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{dir}, nil }
	t.Cleanup(func() { pickImportFile, pickDirectory = origFile, origDir })

	a := testApp()
	a.transferOpen.Set(true)
	a.transferMode = transferImport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if err := tt.Click("选择导入文件"); err != nil {
		t.Fatal(err)
	}
	if a.transferPath != file {
		t.Errorf("file picker path = %q, want %q", a.transferPath, file)
	}
	if err := tt.Click("选择导入目录"); err != nil {
		t.Fatal(err)
	}
	if a.transferPath != dir {
		t.Errorf("folder picker path = %q, want %q", a.transferPath, dir)
	}
}

// The import/export segmented control must actually switch tabs.
func TestTransferTabsSwitch(t *testing.T) {
	a := testApp()
	a.transferOpen.Set(true)
	a.transferMode = transferImport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("导出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.transferMode != transferExport {
		t.Fatalf("mode after clicking 导出 = %q", a.transferMode)
	}
	if !tt.HasText("导出格式") {
		t.Errorf("export controls not shown: %q", tt.Texts())
	}
	if err := tt.Click("导入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.transferMode != transferImport {
		t.Fatalf("mode after clicking 导入 = %q", a.transferMode)
	}
	if !tt.HasText("开始导入") {
		t.Errorf("import controls not shown: %q", tt.Texts())
	}
}
