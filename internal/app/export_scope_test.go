package app

import (
	"strings"
	"testing"
)

func TestExportSelectionFiltersRequestsAndDocs(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	reqs := allRequests(c)
	if len(reqs) < 2 {
		t.Fatalf("need two requests, got %d", len(reqs))
	}
	a.ensureExportSelection(c)
	if got, _ := a.selectedExport(c); len(got) != len(reqs) {
		t.Fatalf("default selection = %d/%d", len(got), len(reqs))
	}
	a.setAllExportSelected(c, false)
	a.exportSelected[exportRequestKey(reqs[0])] = true
	got, docs := a.selectedExport(c)
	if len(got) != 1 || len(docs) != 0 {
		t.Fatalf("selection = %d,%d", len(got), len(docs))
	}
	md := exportMarkdownScope(c, got, docs)
	if !strings.Contains(md, reqs[0].Name) || strings.Contains(md, reqs[1].Name) {
		t.Errorf("markdown scope = %s", md)
	}
	api, err := exportOpenAPIScope(c, got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), reqs[0].Name) || strings.Contains(string(api), reqs[1].Name) {
		t.Errorf("openapi scope = %s", api)
	}
}

// The single-file Markdown (also the source for PDF) must include response
// documentation, just like the ZIP export.
func TestExportMarkdownScopeIncludesRespDoc(t *testing.T) {
	c := &collection{Name: "导出响应"}
	r := &Request{
		Name: "查询", Method: "POST", URL: "https://x/query",
		RespDoc: &respDoc{
			Status: 200, ContentType: "application/json", Type: "object",
			Sample:  `{"type":"collection"}`,
			Params:  []respParam{{FieldName: "type", Type: "string", Required: true, Description: "固定 collection"}},
			Headers: []KV{{Name: "X-Trace", Value: "1", Enabled: true}},
		},
	}
	md := exportMarkdownScope(c, []*Request{r}, nil)
	for _, want := range []string{
		"### 响应", "- 状态码：`200`", "- 返回结构：`object`",
		"**响应字段**", "| type | string | yes | 固定 collection |", "**响应头**", "X-Trace",
		"**响应示例**", `{"type":"collection"}`,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("single-file markdown lacks %q:\n%s", want, md)
		}
	}
}
