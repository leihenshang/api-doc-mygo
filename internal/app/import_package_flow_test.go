package app

import (
	"os"
	"path/filepath"
	"testing"
)

// flowFixture creates a collection with a folder, request, env and doc, then
// exports it as both a raw directory and a raw ZIP.
func collectionImportFixture(t *testing.T) (*app, *collection, string, string) {
	t.Helper()
	srcDir := t.TempDir()
	if err := initCollectionDir(srcDir, "源集合"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createFolder(c, "", "用户中心"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "用户中心", "列表"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "说明.md"), []byte("---\nuid: doc-1\nname: 说明\nseq: 1\n---\n# 说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	env := &environment{Name: "dev", Vars: []KV{{Name: "host", Value: "http://example.test", Enabled: true}}, Secrets: map[string]string{}}
	if err := saveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(srcDir)
	if err != nil {
		t.Fatal(err)
	}

	parent := t.TempDir()
	exportedDir, err := exportRawDir(c, parent)
	if err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(parent, "源集合.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := exportRawZip(c, f); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	otherDir := t.TempDir()
	if err := initCollectionDir(otherDir, "目标集合"); err != nil {
		t.Fatal(err)
	}
	other, err := loadCollection(otherDir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{other})
	return a, other, exportedDir, zipPath
}

// An exported collection directory and the exported raw ZIP both import back
// through the auto format into a separate collection with requests, docs and
// environments intact.
func TestImportExportedCollectionIntoAnotherAuto(t *testing.T) {
	for _, tc := range []struct{ name, pick string }{
		{"directory", "dir"},
		{"zip", "zip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, other, dir, zipPath := collectionImportFixture(t)
			src := dir
			if tc.pick == "zip" {
				src = zipPath
			}
			a.transferPath, a.importFormat = src, ""
			a.runImport(other)
			if len(a.collections) != 2 {
				t.Fatalf("collections = %d, msg=%q", len(a.collections), a.transferMsg)
			}
			if a.activeCol != 1 {
				t.Fatalf("activeCol = %d, want the imported collection", a.activeCol)
			}
			nc := a.collections[1]
			if len(allRequests(nc)) != 1 || len(allDocs(nc)) != 1 {
				t.Errorf("imported reqs=%d docs=%d", len(allRequests(nc)), len(allDocs(nc)))
			}
			if len(nc.EnvOrder) != 1 || nc.Envs["dev"] == nil {
				t.Errorf("imported envs=%v", nc.Envs)
			}
			if a.transferMsg != "已导入集合包 源集合" {
				t.Errorf("message = %q", a.transferMsg)
			}
		})
	}
}

// Explicit 集合包 selection still works, and a non-package JSON path remains
// on the ordinary import path.
func TestImportPackageExplicitStillRoutes(t *testing.T) {
	a, other, _, _ := collectionImportFixture(t)
	bad := filepath.Join(t.TempDir(), "pkg.json")
	if err := os.WriteFile(bad, []byte(`{"info":{"name":"json-pkg"},"requests":[{"name":"List","method":"GET","url":"http://example.test/users","folder":"Users"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.transferPath, a.importFormat = bad, fmtPackage
	a.runImport(other)
	if len(a.collections) != 2 {
		t.Fatalf("explicit package selection did not add a collection: msg=%q", a.transferMsg)
	}
	if got := a.collections[1]; got.Name != "pkg" || len(allRequests(got)) != 1 {
		t.Errorf("imported = %+v requests=%d", got, len(allRequests(got)))
	}
}
