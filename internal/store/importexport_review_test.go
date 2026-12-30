package store

// Regression tests for the import/export review:
// doc/api-doc-mygo优化记录/代码审核/20261214/导入导出代码审查.md.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func importTestCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	manifest := filepath.Join(dir, "opencollection.yml")
	if err := os.WriteFile(manifest, []byte("info:/n  name: 导入测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// S1: a folder argument must not write outside the collection.
func TestImportRejectsFolderEscape(t *testing.T) {
	c := importTestCollection(t)
	parent := filepath.Dir(c.Dir)

	for _, folder := range []string{"../../evil", "..", "../x"} {
		err := WriteImportedRequest(c, &Request{Name: "EVIL", Method: "GET", URL: "http://x", Folder: folder})
		if err == nil {
			t.Errorf("folder=%q 应当被拒绝", folder)
		}
	}
	// Nothing escaped.
	if _, err := os.Stat(filepath.Join(parent, "evil")); err == nil {
		t.Error("文件落在了集合目录之外")
	}
	// A path inside the collection still works.
	sub := filepath.Join(c.Dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteImportedRequest(c, &Request{Name: "OK", Method: "GET", URL: "http://x", Folder: "a/b"}); err != nil {
		t.Errorf("集合内的子目录应可用: %v", err)
	}
}

// S2: a path parameter becomes {{name}} so it can be resolved, not left as a
// literal {name} that 404s.
func TestOpenAPIPathParamBecomesVariable(t *testing.T) {
	c := importTestCollection(t)
	spec := `{"openapi":"3.0.0","info":{"title":"t","version":"1"},"servers":[{"url":"https://api.test"}],
"paths":{"/users/{id}":{"get":{"summary":"Get user","parameters":[
{"name":"id","in":"path","required":true},{"name":"page","in":"query"}]}}}}`
	if _, err := ImportOpenAPI(c, "", []byte(spec)); err != nil {
		t.Fatal(err)
	}
	back, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByNameIn(back, "Get user")
	if r == nil {
		t.Fatal("请求没导入")
	}
	if !strings.Contains(r.URL, "{{id}}") {
		t.Errorf("path 参数没变成变量：url=%q", r.URL)
	}
	if strings.Contains(r.URL, "{id}") && !strings.Contains(r.URL, "{{id}}") {
		t.Errorf("仍留着字面 {id}：%q", r.URL)
	}
}

// S3: two requests with the same path on different hosts must both survive the
// export, not overwrite each other.
func TestOpenAPIExportKeepsHostCollisions(t *testing.T) {
	c := importTestCollection(t)
	a := &Request{Name: "A", Method: "GET", URL: "https://a.test/api/x"}
	b := &Request{Name: "B", Method: "GET", URL: "https://b.test/api/x"}
	data, err := ExportOpenAPIScope(c, []*Request{a, b})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	paths, _ := doc["paths"].(map[string]any)
	if len(paths) != 2 {
		t.Fatalf("paths 只有 %d 条，两条请求应各占一条：%v", len(paths), paths)
	}
	summaries := map[string]bool{}
	for _, v := range paths {
		if op, ok := v.(map[string]any); ok {
			if g, ok := op["get"].(map[string]any); ok {
				if s, ok := g["summary"].(string); ok {
					summaries[s] = true
				}
			}
		}
	}
	if !summaries["A"] || !summaries["B"] {
		t.Errorf("导出丢了请求：%v", summaries)
	}
}

// M3: a body sample inside schema.example or examples.*.value must be found.
func TestOpenAPIExampleFallbacks(t *testing.T) {
	cases := []struct{ name, spec string }{
		{
			name: "schema.example",
			spec: `{"openapi":"3.0.0","info":{"title":"t","version":"1"},"servers":[{"url":"https://api.test"}],
"paths":{"/x":{"post":{"summary":"R","requestBody":{"content":{"application/json":{"schema":{"type":"object","example":{"k":"v"}}}}}}}}}`,
		},
		{
			name: "examples.value",
			spec: `{"openapi":"3.0.0","info":{"title":"t","version":"1"},"servers":[{"url":"https://api.test"}],
"paths":{"/x":{"post":{"summary":"R","requestBody":{"content":{"application/json":{"examples":{"one":{"value":{"k":"v"}}}}}}}}}}`,
		},
	}
	for _, tc := range cases {
		c := importTestCollection(t)
		if _, err := ImportOpenAPI(c, "", []byte(tc.spec)); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		back, err := LoadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		r := findRequestByNameIn(back, "R")
		if r == nil {
			t.Fatalf("%s: 请求没导入", tc.name)
		}
		if !strings.Contains(r.BodyRaw, `"k"`) {
			t.Errorf("%s: 请求体没读到：type=%q raw=%q", tc.name, r.BodyType, r.BodyRaw)
		}
	}
}

// M4: the block that closes a Bruno body is not part of the body.
func TestParseBruBodyHasNoExtraBrace(t *testing.T) {
	r, err := ParseBru([]byte("meta {\n  name: t\n}\n\nget {\n  url: https://x/y\n  body: json\n}\n\nbody:json {\n{\"k\":\"v\"}\n}\n"))
	if err != nil || r == nil {
		t.Fatalf("解析失败: %v", err)
	}
	if strings.Count(r.BodyRaw, "}") != 1 {
		t.Errorf("请求体的括号数不对：%q", r.BodyRaw)
	}
	if !json.Valid([]byte(r.BodyRaw)) {
		t.Errorf("请求体不是合法 JSON：%q", r.BodyRaw)
	}
}

// M5: a request nested two groups deep keeps its full folder path.
func TestInsomniaNestedFolderKeepsAncestors(t *testing.T) {
	c := importTestCollection(t)
	doc := `{"_type":"export","resources":[
{"_id":"g1","_type":"request_group","name":"外层","parentId":"wrk_1"},
{"_id":"g2","_type":"request_group","name":"内层","parentId":"g1"},
{"_id":"r1","_type":"request","name":"req","parentId":"g2","method":"GET","url":"https://x/y"}]}`
	if _, err := ImportInsomnia(c, "", []byte(doc)); err != nil {
		t.Fatal(err)
	}
	back, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByNameIn(back, "req")
	if r == nil {
		t.Fatal("请求没导入")
	}
	if !strings.Contains(r.Folder, "外层") || !strings.Contains(r.Folder, "内层") {
		t.Errorf("嵌套分组路径不对：%q", r.Folder)
	}
}

// M7: Postman form-data maps to multipart instead of being dropped.
func TestPostmanFormDataBecomesMultipart(t *testing.T) {
	c := importTestCollection(t)
	doc := `{"info":{"name":"t","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
"item":[{"name":"R","request":{"method":"POST","url":"https://x/y","body":{"mode":"formdata","formdata":[{"key":"a","value":"1","type":"text"}]}}}]}`
	if _, err := ImportPostman(c, "", []byte(doc)); err != nil {
		t.Fatal(err)
	}
	back, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByNameIn(back, "R")
	if r == nil {
		t.Fatal("请求没导入")
	}
	if r.BodyType != "multipart" {
		t.Errorf("BodyType = %q，应为 multipart", r.BodyType)
	}
	if len(r.BodyForm) != 1 || r.BodyForm[0].Name != "a" {
		t.Errorf("表单字段没导入：%+v", r.BodyForm)
	}
}

// findRequestByNameIn looks a request up by display name anywhere in the tree.
func findRequestByNameIn(c *collection, name string) *Request {
	for _, r := range AllRequests(c) {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// OpenAPI export skips disabled draft parameters, like the Markdown export,
// and a variable-host URL becomes a valid path key starting with "/".
func TestOpenAPIExportSkipsDisabledParamsAndNormalizesHost(t *testing.T) {
	c := importTestCollection(t)
	r := &Request{Name: "列表", Method: "GET", URL: "{{host}}/api/users",
		Params: []KV{{Name: "page", Value: "1", Enabled: true}, {Name: "off", Value: "x", Enabled: false}}}
	data, err := ExportOpenAPIScope(c, []*Request{r})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	paths, _ := doc["paths"].(map[string]any)
	if len(paths) != 1 {
		t.Fatalf("paths = %v", paths)
	}
	op, ok := paths["/api/users"].(map[string]any)
	if !ok {
		t.Fatalf("variable-host URL did not normalize to /api/users: %v", paths)
	}
	get := op["get"].(map[string]any)
	params := get["parameters"].([]any)
	if len(params) != 1 || params[0].(map[string]any)["name"] != "page" {
		t.Errorf("parameters = %v, want only the enabled page", params)
	}
}
