package app

// M09 响应文档（UI 的「响应字段」）的 MCP 面。
//
// 实测反馈：Agent 用 fields 写「响应字段」，UI 的响应字段页却是空的。
// 原因是 fields 落的是请求体字段表（http.body.fields），响应字段读的是
// respdoc.params —— 两者不是一个东西，而 respdoc 之前根本没有 MCP 入口。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPWritesResponseDoc(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]

	out, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "respdoc", "method": "GET", "url": "https://example.test/rd",
		"response": map[string]any{
			"status":      float64(200),
			"contentType": "application/json",
			"type":        "object",
			"sample":      `{"code":0}`,
			"headers":     []any{map[string]any{"name": "X-Trace", "value": "1"}},
			"fields": []any{
				map[string]any{"name": "code", "type": "int", "required": true, "description": "0 成功", "example": "0"},
				map[string]any{"name": "msg", "type": "string"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		t.Fatal(err)
	}

	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": created.ID})
	if err != nil {
		t.Fatal(err)
	}
	var full struct {
		Response map[string]any `json:"response"`
		Fields   []any          `json:"fields"`
	}
	if err := json.Unmarshal([]byte(got), &full); err != nil {
		t.Fatal(err)
	}
	if len(full.Fields) != 0 {
		t.Errorf("响应字段不该写进请求体字段表：%+v", full.Fields)
	}
	resp := full.Response
	if resp["status"] != float64(200) || resp["contentType"] != "application/json" ||
		resp["type"] != "object" || resp["sample"] != `{"code":0}` {
		t.Fatalf("响应文档没读全：%+v", resp)
	}
	fields, _ := resp["fields"].([]any)
	if len(fields) != 2 {
		t.Fatalf("响应字段数 = %d，应为 2：%+v", len(fields), resp["fields"])
	}
	first, _ := fields[0].(map[string]any)
	if first["name"] != "code" || first["required"] != true || first["description"] != "0 成功" {
		t.Errorf("第一个响应字段 = %+v", first)
	}

	// 落盘的是 respdoc 块，且能被重新加载回 RespDoc（UI 读的就是它）。
	raw, err := os.ReadFile(filepath.Join(c.Dir, created.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "respdoc:") || !strings.Contains(string(raw), "fieldName: code") {
		t.Errorf("文件里没有 respdoc 块：\n%s", raw)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	doc := findRequest(reloaded, created.ID)
	if doc == nil || doc.RespDoc == nil || len(doc.RespDoc.Params) != 2 {
		t.Fatalf("重新加载后响应文档丢了：%+v", doc)
	}
	if doc.RespDoc.Status != 200 || doc.RespDoc.ContentType != "application/json" {
		t.Errorf("重新加载后状态/类型不对：%+v", doc.RespDoc)
	}
}

// fields 与 response.fields 是两张表，互不覆盖。
func TestMCPBodyFieldsAndResponseFieldsAreSeparate(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	out, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "both", "method": "POST", "url": "https://example.test/both",
		"bodyType": "json", "bodyRaw": `{"name":"x"}`,
		"fields":   []any{map[string]any{"name": "name", "type": "string"}},
		"response": map[string]any{"fields": []any{map[string]any{"name": "id", "type": "int"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(out), &created)

	raw, err := os.ReadFile(filepath.Join(c.Dir, created.ID))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "body:") || !strings.Contains(text, "fields:") {
		t.Fatalf("文件结构不对：\n%s", text)
	}
	// 请求体字段表在 http.body.fields 下，响应字段在 respdoc.params 下。
	bodyIdx := strings.Index(text, "    body:")
	respIdx := strings.Index(text, "respdoc:")
	if bodyIdx < 0 || respIdx < 0 || bodyIdx > respIdx {
		t.Fatalf("两张表的位置不对：body=%d respdoc=%d\n%s", bodyIdx, respIdx, text)
	}
	if !strings.Contains(text[bodyIdx:respIdx], "name: name") {
		t.Error("请求体字段表没写进 http.body.fields")
	}
	if !strings.Contains(text[respIdx:], "fieldName: id") {
		t.Error("响应字段没写进 respdoc.params")
	}

	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": created.ID})
	if err != nil {
		t.Fatal(err)
	}
	var full struct {
		Fields   []any          `json:"fields"`
		Response map[string]any `json:"response"`
	}
	if err := json.Unmarshal([]byte(got), &full); err != nil {
		t.Fatal(err)
	}
	if len(full.Fields) != 1 {
		t.Errorf("请求体字段表 = %+v", full.Fields)
	}
	if rf, _ := full.Response["fields"].([]any); len(rf) != 1 {
		t.Errorf("响应字段 = %+v", full.Response["fields"])
	}
}

// response 支持部分更新：只给 status 时其余字段保留。
func TestMCPUpdateResponseDocPartial(t *testing.T) {
	_, tools := mcpToolsFor(t)
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "partial", "method": "GET", "url": "https://example.test/p",
		"response": map[string]any{
			"status": float64(200), "contentType": "application/json",
			"fields": []any{map[string]any{"name": "code"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mcpInvoke(t, tools, "update_request", map[string]any{
		"id": "partial.yml", "response": map[string]any{"status": float64(201)},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "partial.yml"})
	if err != nil {
		t.Fatal(err)
	}
	var full struct {
		Response map[string]any `json:"response"`
	}
	if err := json.Unmarshal([]byte(got), &full); err != nil {
		t.Fatal(err)
	}
	if full.Response["status"] != float64(201) {
		t.Errorf("status 没更新：%+v", full.Response)
	}
	if full.Response["contentType"] != "application/json" {
		t.Errorf("没传的字段被清掉了：%+v", full.Response)
	}
	if rf, _ := full.Response["fields"].([]any); len(rf) != 1 {
		t.Errorf("响应字段被清掉了：%+v", full.Response["fields"])
	}
}

// 打开请求时默认落在「有内容的那一页」，否则写进去的字段看起来像没生效。
func TestOpenRequestDefaultsToThePageWithContent(t *testing.T) {
	a := testApp()

	a.openRequest(&Request{ID: "f.yml", Name: "f", Method: "GET", URL: "http://example.test/f",
		BodyType: "none", Fields: []Field{{Name: "code"}}})
	if got := a.activeTab().BodyMode; got != 1 {
		t.Errorf("只有请求体字段表时应显示字段表格，BodyMode=%d", got)
	}

	a.openRequest(&Request{ID: "r.yml", Name: "r", Method: "GET", URL: "http://example.test/r",
		RespDoc: &respDoc{Params: []respParam{{FieldName: "code"}}}})
	if got := a.activeTab().RespFieldsMode; got != 0 {
		t.Errorf("响应字段默认停在响应数据页（下方带字段表格），RespFieldsMode=%d", got)
	}

	a.openRequest(&Request{ID: "s.yml", Name: "s", Method: "GET", URL: "http://example.test/s",
		RespDoc: &respDoc{Sample: `{"code":0}`, Params: []respParam{{FieldName: "code"}}}})
	if got := a.activeTab().RespFieldsMode; got != 0 {
		t.Errorf("有响应示例时应停在响应数据，RespFieldsMode=%d", got)
	}
}
