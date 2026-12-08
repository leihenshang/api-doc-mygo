package app

import (
	"testing"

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
	if !a.transferOpen || a.transferMode != transferImport {
		t.Fatalf("overview entry: open=%v mode=%q", a.transferOpen, a.transferMode)
	}
	if !tt.HasText("导入 / 导出") || !tt.HasText("开始导入") {
		t.Errorf("transfer dialog not shown: %q", tt.Texts())
	}
	a.transferOpen = false
	tt.Frame()
	if err := tt.Click("导入 / 导出"); err != nil {
		t.Fatalf("tree toolbar entry: %v", err)
	}
	tt.Frame()
	if !a.transferOpen || a.transferMode != transferImport {
		t.Fatalf("toolbar entry: open=%v mode=%q", a.transferOpen, a.transferMode)
	}
	a.transferOpen = false
	tt.Frame()

	if err := tt.Click("集合菜单 示例集合"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("导出集合…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.transferOpen || a.transferMode != transferExport {
		t.Fatalf("collection export entry: open=%v mode=%q", a.transferOpen, a.transferMode)
	}
	if !tt.HasText("导出格式") {
		t.Errorf("export controls not shown: %q", tt.Texts())
	}
}

// The export scope is a checkbox tree: no 全选/清空 buttons remain, and the
// root checkbox drives every group.
func TestExportScopeUsesCheckboxTree(t *testing.T) {
	a := testApp()
	a.transferOpen = true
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

// The export type and the export button share one line, and the button stays
// a compact action rather than a full-width band.
func TestExportTypeAndButtonOnOneLine(t *testing.T) {
	a := testApp()
	a.transferOpen = true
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
	if d := (sel.Y + sel.H/2) - (btn.Y + btn.H/2); d > 1 || d < -1 {
		t.Errorf("select centre %.1f and button centre %.1f are not on one line", sel.Y+sel.H/2, btn.Y+btn.H/2)
	}
	if btn.W > 120 {
		t.Errorf("export button width %.1f, want compact", btn.W)
	}
}
