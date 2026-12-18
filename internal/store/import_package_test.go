package store

import (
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
