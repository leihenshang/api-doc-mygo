package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newImportCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: import\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestImportPostmanAndDedup(t *testing.T) {
	c := newImportCollection(t)
	data := []byte(`{
  "info": {"name": "demo"},
  "item": [
    {"name": "Users", "item": [
      {"name": "List", "request": {"method": "GET", "url": {"raw": "http://example.test/users", "query": [{"key":"page","value":"1"}]}, "header":[{"key":"Accept","value":"application/json"}]}},
      {"name": "Create", "request": {"method": "POST", "url": "http://example.test/users", "body":{"mode":"raw","raw":"{\"name\":\"a\"}"}}}
    ]}
  ]
}`)
	rep, err := importPostman(c, "imported", data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Requests != 2 {
		t.Fatalf("report = %+v", rep)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(allRequests(back)) != 2 {
		t.Fatalf("requests = %d", len(allRequests(back)))
	}
	var list *Request
	for _, r := range allRequests(back) {
		if r.Name == "List" {
			list = r
		}
	}
	if list == nil || list.Folder != "imported/Users" || len(list.Params) != 1 || len(list.Headers) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if _, err := importPostman(c, "imported", data); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(c.Dir, "imported", "Users", "*.yml"))
	if len(files) != 4 {
		t.Errorf("dedup files = %v", files)
	}
}

func TestImportOpenAPIAndExport(t *testing.T) {
	c := newImportCollection(t)
	yamlDoc := []byte(`openapi: 3.0.0
info: {title: demo, version: 1.0.0}
servers: [{url: http://example.test}]
paths:
  /pets:
    get:
      summary: List pets
      parameters:
        - {name: limit, in: query, example: "10"}
    post:
      operationId: createPet
      requestBody:
        content:
          application/json:
            example: {name: cat}
`)
	rep, err := importOpenAPI(c, "", yamlDoc)
	if err != nil || rep.Requests != 2 {
		t.Fatalf("import = %+v,%v", rep, err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(allRequests(back)) != 2 {
		t.Fatalf("requests = %d", len(allRequests(back)))
	}
	md := exportMarkdownCollection(back)
	if !strings.Contains(md, "List pets") || !strings.Contains(md, "```json") {
		t.Errorf("markdown export = %s", md)
	}
	api, err := exportOpenAPI(back)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), `"/pets"`) || !strings.Contains(string(api), `"summary": "List pets"`) {
		t.Errorf("openapi = %s", api)
	}
}
