package app

// 导出面板里要能选到两种原始导出，且它们在无窗口测试里真的落盘。

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func rawExportTestApp(t *testing.T) (*app, *collection) {
	t.Helper()
	dir := t.TempDir()
	if err := initCollectionDir(dir, "shop"); err != nil {
		t.Fatalf("建集合: %v", err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("加载集合: %v", err)
	}
	return newApp([]*collection{c}), c
}

func TestRawExportFormatsInDialog(t *testing.T) {
	a, _ := rawExportTestApp(t)
	a.transferOpen.Set(true)
	a.transferMode = transferExport
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	clickSelect(t, tt, "导出格式")
	tt.Frame()
	for _, label := range []string{"集合目录", "集合 ZIP"} {
		if !tt.HasText(label) {
			t.Errorf("导出格式里缺少 %q；当前文案：%q", label, tt.Texts())
		}
	}
}

func TestRunExportRawDirUsesPicker(t *testing.T) {
	a, c := rawExportTestApp(t)
	parent := t.TempDir()
	original := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{parent}, nil }
	t.Cleanup(func() { pickDirectory = original })

	a.runExport(c, fmtExportRawDir)
	target := filepath.Join(parent, "shop")
	if _, err := os.Stat(filepath.Join(target, "opencollection.yml")); err != nil {
		t.Fatalf("原始目录未导出: %v", err)
	}
	if strings.Contains(a.transferMsg, parent) {
		t.Errorf("状态里出现了真实目录：%s", a.transferMsg)
	}
}

func TestRunExportRawZipUsesSavePicker(t *testing.T) {
	a, c := rawExportTestApp(t)
	path := filepath.Join(t.TempDir(), "shop.zip")
	original := pickExportSave
	pickExportSave = func(string) (string, error) { return path, nil }
	t.Cleanup(func() { pickExportSave = original })

	a.runExport(c, fmtExportRawZip)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("zip 未落盘: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("zip 无效: %v", err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "shop/opencollection.yml" {
			found = true
		}
	}
	if !found {
		t.Errorf("zip 里没有集合清单")
	}
	if strings.Contains(a.transferMsg, filepath.Dir(path)) {
		t.Errorf("状态里出现了真实目录：%s", a.transferMsg)
	}
}
