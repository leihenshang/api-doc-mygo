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
