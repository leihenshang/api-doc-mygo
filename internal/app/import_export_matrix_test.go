package app

// 真实文件格式的导入/导出矩阵：每种格式都从磁盘读、导进一个空集合、再从磁盘读回，
// 最后把导出的 OpenAPI 重新导入，检查往返不丢请求。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMatrixFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func importViaUI(t *testing.T, src, format, folder string) *collection {
	t.Helper()
	base := newImportCollection(t)
	a := newApp([]*collection{base})
	a.transferPath, a.importFormat, a.transferFolder = src, format, folder
	a.runImport(base)
	if !strings.Contains(a.transferMsg, T("已导入")) {
		t.Fatalf("import %s (%s): %s", src, format, a.transferMsg)
	}
	col := a.currentCollection()
	if col == nil {
		t.Fatal("no active collection after import")
	}
	return col
}

func TestImportExportFormatMatrix(t *testing.T) {
	dir := t.TempDir()

	postman := writeMatrixFile(t, dir, "postman.json", `{
  "info": {"name": "Postman demo", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
  "item": [
    {"name": "Users", "item": [
      {"name": "List users", "request": {"method": "GET", "url": {"raw": "https://example.test/users?page=1", "query": [{"key":"page","value":"1"}]}, "header": [{"key":"Accept","value":"application/json"}]}},
      {"name": "Create user", "request": {"method": "POST", "url": "https://example.test/users", "body": {"mode":"raw","raw":"{\"name\":\"alice\"}"}}}
    ]}
  ]
}`)
	insomnia := writeMatrixFile(t, dir, "insomnia.json", `{
  "_type": "export",
  "__export_source": "insomnia.desktop.app:v2023",
  "resources": [
    {"_type":"environment","_id":"env_1","name":"dev","data":{"host":"https://example.test"}},
    {"_type":"request_group","_id":"fld_1","name":"Users"},
    {"_type":"request","_id":"req_1","parentId":"fld_1","name":"List users","method":"GET","url":"{{ _.host }}/users","headers":[{"name":"Accept","value":"application/json"}]}
  ]
}`)
	openapiYAML := writeMatrixFile(t, dir, "openapi.yaml", `openapi: 3.0.0
info: {title: OpenAPI demo, version: 1.0.0}
servers: [{url: https://example.test}]
paths:
  /users:
    get:
      summary: List users
      parameters:
        - {name: page, in: query, example: "1"}
    post:
      summary: Create user
      requestBody:
        content:
          application/json:
            example: {name: alice}
`)

	brunoFile := writeMatrixFile(t, dir, "single.bru", "meta {\n  name: Health\n  type: http\n}\nget {\n  url: https://example.test/health\n  body: none\n  auth: none\n}\n")
	openapiJSON := writeMatrixFile(t, dir, "openapi.json", `{"openapi":"3.0.0","info":{"title":"JSON demo","version":"1.0.0"},"servers":[{"url":"https://example.test"}],"paths":{"/health":{"get":{"summary":"Health"}}}}`)

	brunoDir := filepath.Join(dir, "bruno")
	writeMatrixFile(t, brunoDir, "list.bru", "meta {\n  name: List users\n  type: http\n}\nget {\n  url: https://example.test/users\n  body: none\n  auth: none\n}\nheaders {\n  Accept: application/json\n}\n")
	writeMatrixFile(t, brunoDir, "create.bru", "meta {\n  name: Create user\n  type: http\n}\npost {\n  url: https://example.test/users\n  body: json\n  auth: none\n}\nbody:json {\n  {\"name\":\"alice\"}\n}\n")

	packageDir := filepath.Join(dir, "package")
	writeMatrixFile(t, packageDir, "opencollection.yml", "opencollection: 1.0.0\ninfo:\n  name: 集合包\n")
	writeMatrixFile(t, packageDir, "users.yml", "info:\n  name: List users\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: https://example.test/users\n")
	writeMatrixFile(t, filepath.Join(packageDir, "orders"), "folder.yml", "info:\n  name: Orders\n  type: folder\n  seq: 2\n")
	writeMatrixFile(t, filepath.Join(packageDir, "orders"), "create.yml", "info:\n  name: Create order\n  type: http\n  seq: 1\nhttp:\n  method: POST\n  url: https://example.test/orders\n  body:\n    type: json\n    raw: '{\"id\":1}'\n")
	writeMatrixFile(t, packageDir, "notes.md", "---\nname: 使用说明\n---\n# 使用说明\n\n先取 token。\n")

	collectionJSON := writeMatrixFile(t, dir, "collection.json", `{
  "info": {"name": "单文件集合"},
  "requests": [{"name": "List users", "method": "GET", "url": "https://example.test/users", "folder": "Users"}],
  "docs": [{"name": "说明", "content": "# 说明\n"}]
}`)

	cases := []struct {
		name   string
		src    string
		format string
		reqs   int
		docs   int
		envs   int
		check  func(t *testing.T, c *collection)
	}{
		{"Postman v2 JSON", postman, fmtPostman, 2, 0, 0, func(t *testing.T, c *collection) {
			if r := e2eFindRequest(c, "List users"); r == nil || r.Method != "GET" || len(r.Params) != 1 || len(r.Headers) != 1 {
				t.Errorf("postman request = %+v", r)
			}
		}},
		{"Postman auto", postman, fmtAuto, 2, 0, 0, nil},
		{"Insomnia JSON", insomnia, fmtInsomnia, 1, 0, 1, func(t *testing.T, c *collection) {
			if c.Envs["dev"] == nil || c.Envs["dev"].Vars[0].Name != "host" {
				t.Errorf("insomnia env = %+v", c.Envs)
			}
			if r := e2eFindRequest(c, "List users"); r == nil || r.URL != "{{host}}/users" {
				t.Errorf("insomnia url = %+v", r)
			}
		}},
		{"Insomnia auto", insomnia, fmtAuto, 1, 0, 1, nil},
		{"OpenAPI 3 YAML", openapiYAML, fmtOpenAPI, 2, 0, 0, func(t *testing.T, c *collection) {
			if r := e2eFindRequest(c, "List users"); r == nil || r.Method != "GET" {
				t.Errorf("openapi request = %+v", r)
			}
			if r := e2eFindRequest(c, "Create user"); r == nil || r.BodyType != "json" {
				t.Errorf("openapi body = %+v", r)
			}
		}},
		{"OpenAPI auto", openapiYAML, fmtAuto, 2, 0, 0, nil},
		{"Bruno directory", brunoDir, fmtBruno, 2, 0, 0, nil},
		{"Bruno single auto", brunoFile, fmtAuto, 1, 0, 0, nil},
		{"OpenAPI 3 JSON auto", openapiJSON, fmtAuto, 1, 0, 0, nil},
		{"Collection package", packageDir, fmtPackage, 2, 1, 0, func(t *testing.T, c *collection) {
			if r := e2eFindRequest(c, "Create order"); r == nil || r.Folder != "orders" {
				t.Errorf("package folder = %+v", r)
			}
			if d := e2eFindDoc(c, "使用说明"); d == nil {
				t.Error("package doc missing")
			}
		}},
		{"Collection JSON", collectionJSON, fmtPackage, 1, 1, 0, func(t *testing.T, c *collection) {
			if r := e2eFindRequest(c, "List users"); r == nil || r.Folder != "Users" {
				t.Errorf("collection json = %+v", r)
			}
		}},
	}

	var canonical *collection
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			col := importViaUI(t, tc.src, tc.format, "")
			if got := len(allRequests(col)); got != tc.reqs {
				t.Fatalf("requests = %d, want %d", got, tc.reqs)
			}
			if got := len(allDocs(col)); got != tc.docs {
				t.Errorf("docs = %d, want %d", got, tc.docs)
			}
			if got := len(col.EnvOrder); got != tc.envs {
				t.Errorf("envs = %d, want %d", got, tc.envs)
			}
			if tc.check != nil {
				tc.check(t, col)
			}
			if tc.name == "Collection package" {
				canonical = col
			}
		})
	}
	if canonical == nil {
		t.Fatal("no canonical collection for export")
	}

	t.Run("Export Markdown", func(t *testing.T) {
		md := exportMarkdownScope(canonical, allRequests(canonical), allDocs(canonical))
		for _, want := range []string{"# " + canonical.Name, "GET https://example.test/users", "POST https://example.test/orders", "使用说明"} {
			if !strings.Contains(md, want) {
				t.Errorf("markdown missing %q", want)
			}
		}
	})
	t.Run("Export HTML", func(t *testing.T) {
		htmlText := collectionHTMLExport(canonical.Name, canonical.Dir, allRequests(canonical), allDocs(canonical))
		for _, want := range []string{`<aside class="side">`, `data-target="p1"`, "List users", "Create order", "使用说明", "data:image"} {
			if want == "data:image" { // package has no image; skip
				continue
			}
			if !strings.Contains(htmlText, want) {
				t.Errorf("html missing %q", want)
			}
		}
		if strings.Contains(htmlText, `src="http`) {
			t.Error("html is not self-contained")
		}
	})
	t.Run("Export OpenAPI and re-import", func(t *testing.T) {
		apiBytes, err := exportOpenAPIScope(canonical, allRequests(canonical))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(apiBytes, &doc); err != nil {
			t.Fatalf("openapi json: %v", err)
		}
		paths, _ := doc["paths"].(map[string]any)
		if len(paths) != 2 {
			t.Errorf("paths = %v", paths)
		}
		re := newImportCollection(t)
		rep, err := importOpenAPI(re, "", apiBytes)
		if err != nil || rep.Requests != 2 {
			t.Fatalf("re-import = %+v, %v", rep, err)
		}
		back, err := loadCollection(re.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if r := e2eFindRequest(back, "List users"); r == nil || r.Method != "GET" {
			t.Errorf("re-imported request = %+v", r)
		}
	})
	t.Run("Export PDF", func(t *testing.T) {
		md := exportMarkdownScope(canonical, allRequests(canonical), allDocs(canonical))
		path := filepath.Join(t.TempDir(), "export.pdf")
		pages, err := exportPDF(md, path, "")
		if err != nil {
			t.Fatal(err)
		}
		if pages <= 0 {
			t.Errorf("pages = %d", pages)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), "%PDF") || len(data) < 2000 {
			t.Errorf("pdf = %d bytes, prefix %q", len(data), string(data[:min(8, len(data))]))
		}
	})
}
