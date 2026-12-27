package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// exportTestCollection is a on-disk collection with one request, so every
// export format has something to write.
func exportTestCollection(t *testing.T) (*app, *collection) {
	t.Helper()
	dir := t.TempDir()
	if err := initCollectionDir(dir, "shop"); err != nil {
		t.Fatalf("建集合: %v", err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("加载集合: %v", err)
	}
	if _, err := createRequest(c, "", "导出请求"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return newApp([]*collection{c}), c
}

// Every row of the export table is dispatched to its own writer with its own
// default file name: adding a format cannot fall through to the markdown ZIP.
func TestEveryExportFormatIsDispatched(t *testing.T) {
	origSave, origDir := pickExportSave, pickDirectory
	t.Cleanup(func() { pickExportSave, pickDirectory = origSave, origDir })

	for i := range exportFormats {
		f := &exportFormats[i]
		t.Run(f.id, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "out-"+f.id)
			pickedName := ""
			parent := ""
			if f.dirPicker {
				parent = filepath.Join(dir, "parent")
				if err := os.MkdirAll(parent, 0o755); err != nil {
					t.Fatal(err)
				}
				pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{parent}, nil }
			} else {
				pickExportSave = func(name string) (string, error) {
					pickedName = name
					return target, nil
				}
			}

			a, col := exportTestCollection(t)
			a.runExport(col, f.id)
			if strings.Contains(a.transferMsg, "不支持的导出格式") {
				t.Fatalf("format %q was not dispatched: %s", f.id, a.transferMsg)
			}
			if f.id == fmtExportPDF {
				if _, err := findPDFFont(""); err != nil {
					// No CJK font on this machine: the dispatch still reached
					// the PDF writer, which reports the missing font.
					if a.transferMsg == "" {
						t.Fatal("PDF export reported nothing")
					}
					return
				}
			}
			if !strings.Contains(a.transferMsg, "已导出") {
				t.Fatalf("format %q failed: %s", f.id, a.transferMsg)
			}
			if f.dirPicker {
				if _, err := os.Stat(filepath.Join(parent, "shop", "opencollection.yml")); err != nil {
					t.Errorf("collection directory not exported: %v", err)
				}
				return
			}
			if !strings.HasSuffix(pickedName, f.suffix) {
				t.Errorf("default name %q does not end in %q", pickedName, f.suffix)
			}
			info, err := os.Stat(target)
			if err != nil {
				t.Fatalf("export output missing: %v", err)
			}
			if info.Size() == 0 {
				t.Error("export output is empty")
			}
		})
	}
}

// An unknown format is refused and never opens a save dialog or writes a file.
func TestUnknownExportFormatIsRejected(t *testing.T) {
	origSave := pickExportSave
	t.Cleanup(func() { pickExportSave = origSave })
	picked := ""
	pickExportSave = func(name string) (string, error) {
		picked = name
		return filepath.Join(t.TempDir(), "x"), nil
	}
	a, col := exportTestCollection(t)
	a.runExport(col, "tar-gz")
	if !strings.Contains(a.transferMsg, "不支持的导出格式") {
		t.Fatalf("msg = %q", a.transferMsg)
	}
	if picked != "" {
		t.Errorf("picker opened for an unknown format: %q", picked)
	}
	if !a.statusErr {
		t.Error("unknown format should be reported as an error")
	}
}
