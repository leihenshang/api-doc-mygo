package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if r.Folder != "ins/Users" || r.URL != "{{ _.host }}/users" || len(r.Headers) != 1 {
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
