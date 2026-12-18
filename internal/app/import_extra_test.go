package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/explorer"
)

func TestImportInsomnia(t *testing.T) {
	c := newImportCollection(t)
	data := []byte(`{
  "resources": [
    {"_type":"environment","_id":"env_1","name":"dev","data":{"host":"http://example.test"}},
    {"_type":"request_group","_id":"fld_1","name":"Users"},
    {"_type":"request","_id":"req_1","parentId":"fld_1","name":"List","method":"GET","url":"{{ _.host }}/users","headers":[{"name":"Accept","value":"application/json"}]}
  ]
}`)
	rep, err := importInsomnia(c, "ins", data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Requests != 1 {
		t.Fatalf("report = %+v", rep)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.EnvOrder) != 1 || back.Envs["dev"] == nil {
		t.Fatalf("envs = %v", back.EnvOrder)
	}
	r := allRequests(back)[0]
	if r.Folder != "ins/Users" || r.URL != "{{host}}/users" || len(r.Headers) != 1 {
		t.Fatalf("request = %+v", r)
	}
}

func TestParseBrunoAndImportDir(t *testing.T) {
	bru := `meta {
  name: List users
  type: http
}
get {
  url: http://example.test/users
  body: none
  auth: none
}
headers {
  Accept: application/json
  ~X-Old: 1
}
params:query {
  page: 1
}
`
	r, err := parseBru([]byte(bru))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "List users" || r.Method != "GET" || len(r.Headers) != 2 || r.Headers[1].Enabled {
		t.Fatalf("request = %+v", r)
	}
	if len(r.Params) != 1 || r.Params[0].Value != "1" {
		t.Fatalf("params = %+v", r.Params)
	}

	c := newImportCollection(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.bru"), []byte(bru), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := importBruno(c, "bruno", dir)
	if err != nil || rep.Requests != 1 {
		t.Fatalf("import = %+v,%v", rep, err)
	}
	back, _ := loadCollection(c.Dir)
	if len(allRequests(back)) != 1 {
		t.Fatalf("requests = %d", len(allRequests(back)))
	}
}

func TestImportCollectionPackageCopiesTree(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.yml"), []byte("info:\n  name: A\n  type: http\nhttp:\n  method: GET\n  url: http://x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	dest, err := importCollectionPackage(parent, src, "imported")
	if err != nil {
		t.Fatal(err)
	}
	got := filepath.Join(dest, "a.yml")
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(got)
	if !strings.Contains(string(data), "name: A") {
		t.Errorf("copy = %s", data)
	}
}

func TestCollectionPackageRenewsUIDAndMovesDocs(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: pkg\nmeta:\n  uid: old-root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := "info:\n  name: A\n  type: http\nmeta:\n  uid: old-request\nhttp:\n  method: GET\n  url: http://x\n"
	if err := os.WriteFile(filepath.Join(src, "a.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "notes.md"), []byte("# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest, err := importCollectionPackage(t.TempDir(), src, "pkg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "notes.md")); err != nil {
		t.Fatalf("root document lost: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "docs")); err == nil {
		t.Error("import created a docs directory; docs is no longer special")
	}
	data, _ := os.ReadFile(filepath.Join(dest, "a.yml"))
	if strings.Contains(string(data), "old-request") {
		t.Errorf("uid not regenerated: %s", data)
	}
	mf, err := explorer.ReadManifest(filepath.Join(dest, "opencollection.yml"))
	if err != nil || mf.Meta.UID == "" || mf.Meta.UID == "old-root" {
		t.Fatalf("manifest uid = %+v,%v", mf, err)
	}
}

func TestImportCollectionJSON(t *testing.T) {
	parent := t.TempDir()
	data := []byte(`{
	  "info":{"name":"json-pkg"},
	  "requests":[{"name":"List","method":"GET","url":"http://example.test/users","folder":"Users"}],
	  "docs":[{"name":"Guide","content":"# Guide"}]
	}`)
	dest, err := importCollectionPackage(parent, filepath.Join(writeTempJSON(t, data), "pkg.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(allRequests(back)) != 1 || allRequests(back)[0].Name != "List" {
		t.Fatalf("requests = %+v", allRequests(back))
	}
	if got := allDocs(back); len(got) != 1 || got[0].Name != "Guide" {
		t.Fatalf("docs = %+v", got)
	}
}

func writeTempJSON(t *testing.T, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pkg.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
