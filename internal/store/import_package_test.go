package store

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func packageFixture(t *testing.T) (*collection, string) {
	t.Helper()
	dir := t.TempDir()
	writeRawFile(t, filepath.Join(dir, "opencollection.yml"), `
opencollection: 1.0.0
info:
  name: 源集合
meta:
  uid: old-root
`)
	writeRawFile(t, filepath.Join(dir, "用户中心", "folder.yml"), `
info:
  name: 用户中心
  type: folder
  seq: 1
meta:
  uid: old-folder
`)
	writeRawFile(t, filepath.Join(dir, "用户中心", "列表.yml"), `
info:
  name: 列表
  type: http
  seq: 1
meta:
  uid: old-request
http:
  method: GET
  url: http://example.test/users
`)
	writeRawFile(t, filepath.Join(dir, "说明.md"), "---\nuid: old-doc\nname: 说明\nseq: 1\n---\n# 说明\n")
	writeRawFile(t, filepath.Join(dir, "environments", "dev.yml"), `
info:
  name: dev
vars:
  - name: host
    value: http://example.test
    enabled: true
`)
	writeRawFile(t, filepath.Join(dir, ".sync.json"), "{}")
	writeRawFile(t, filepath.Join(dir, "文档", "附录.md"), "---\nuid: old-appendix\nname: 附录\nseq: 1\n---\n# 附录\n")
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c, dir
}

func TestImportCollectionPackageDirAndZipRoundTrip(t *testing.T) {
	c, _ := packageFixture(t)
	parent := t.TempDir()
	exported, err := ExportRawDir(c, parent)
	if err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(parent, "源集合.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExportRawZip(c, f); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ name, src string }{
		{"dir", exported},
		{"zip", zipPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !IsCollectionPackage(tc.src) {
				t.Fatalf("IsCollectionPackage(%s) = false", tc.src)
			}
			dest, err := ImportCollectionPackage(t.TempDir(), tc.src, "")
			if err != nil {
				t.Fatalf("ImportCollectionPackage: %v", err)
			}
			back, err := LoadCollection(dest)
			if err != nil {
				t.Fatalf("LoadCollection: %v", err)
			}
			if len(AllRequests(back)) != 1 || len(AllDocs(back)) != 2 {
				t.Fatalf("reqs=%d docs=%d", len(AllRequests(back)), len(AllDocs(back)))
			}
			if len(back.EnvOrder) != 1 || back.Envs["dev"] == nil {
				t.Fatalf("envs=%v order=%v", back.Envs, back.EnvOrder)
			}
			env := back.Envs["dev"]
			if len(env.Vars) != 1 || env.Vars[0].Name != "host" || env.Vars[0].Value != "http://example.test" {
				t.Fatalf("env vars changed by import: %+v", env.Vars)
			}
			if _, err := os.Stat(filepath.Join(dest, ".sync.json")); !os.IsNotExist(err) {
				t.Errorf("local sync state copied into %s", dest)
			}
			if _, err := os.Stat(filepath.Join(dest, "用户中心", "folder.yml")); err != nil {
				t.Errorf("folder missing: %v", err)
			}
			// Documents stay where the package put them: root-level and
			// folder documents alike.
			if got := docNames(AllDocs(back)); !got["说明"] || !got["附录"] {
				t.Errorf("docs = %v", got)
			}
			if _, err := os.Stat(filepath.Join(dest, "说明.md")); err != nil {
				t.Errorf("root document moved unexpectedly: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dest, "文档", "附录.md")); err != nil {
				t.Errorf("nested document moved unexpectedly: %v", err)
			}
			if b, err := os.ReadFile(filepath.Join(dest, "用户中心", "folder.yml")); err == nil && strings.Contains(string(b), "old-folder") {
				t.Errorf("folder uid was not refreshed")
			}
		})
	}
}

func docNames(docs []*mdDoc) map[string]bool {
	out := map[string]bool{}
	for _, d := range docs {
		out[d.Name] = true
	}
	return out
}

func TestImportAndExportSkipLegacyGlobals(t *testing.T) {
	c, dir := packageFixture(t)
	writeRawFile(t, filepath.Join(dir, "globals.yml"), "info:\n  name: globals\nvars:\n  - name: region\n    value: old\n    enabled: true\n")

	exported, err := ExportRawDir(c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(exported, "globals.yml")); !os.IsNotExist(err) {
		t.Errorf("raw export copied the removed globals.yml: %v", err)
	}

	// An old package directory that still carries globals.yml must not import it.
	writeRawFile(t, filepath.Join(exported, "globals.yml"), "info:\n  name: globals\nvars:\n  - name: region\n    value: old\n    enabled: true\n")
	dest, err := ImportCollectionPackage(t.TempDir(), exported, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "globals.yml")); !os.IsNotExist(err) {
		t.Errorf("directory import kept the removed globals.yml: %v", err)
	}

	// Old ZIP packages skip it during extraction as well.
	zipPath := filepath.Join(t.TempDir(), "legacy-globals.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"legacy/opencollection.yml": "opencollection: 1.0.0\ninfo:\n  name: zipped\n",
		"legacy/globals.yml":        "info:\n  name: globals\nvars:\n  - name: region\n    value: old\n    enabled: true\n",
		"legacy/r.yml":              "info:\n  name: r\n  type: http\nhttp:\n  method: GET\n  url: http://example.test/x\n",
		"legacy/sub/globals.yml":    "info:\n  name: nested\n  type: http\n  seq: 1\nmeta:\n  uid: old-nested\nhttp:\n  method: GET\n  url: http://example.test/nested\n",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	dest, err = ImportCollectionPackage(t.TempDir(), zipPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "globals.yml")); !os.IsNotExist(err) {
		t.Errorf("zip import extracted the removed globals.yml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "r.yml")); err != nil {
		t.Errorf("zip import dropped the normal request: %v", err)
	}
	// A nested request that happens to be named globals.yml is still a normal
	// request and gets a fresh package uid during normalization.
	nested, err := os.ReadFile(filepath.Join(dest, "sub", "globals.yml"))
	if err != nil {
		t.Fatalf("zip import dropped nested globals.yml request: %v", err)
	}
	if strings.Contains(string(nested), "old-nested") {
		t.Errorf("nested globals.yml request kept the old uid: %s", nested)
	}
}
