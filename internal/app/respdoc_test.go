package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The respdoc block round-trips through the same file shape the desktop client
// writes: camelCase keys under a top-level respdoc segment.
func TestRespDocRoundTrip(t *testing.T) {
	c := testDiskCollection(t)
	r, err := createRequest(c, "", "带样例")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r = findRequest(c, r.ID)
	r.RespDoc = &respDoc{
		Type:        "object",
		ContentType: respTypeJSON,
		Sample:      `{"code":0}`,
		Status:      200,
		Headers:     []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
	}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(c.Dir, filepath.FromSlash(r.ID)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"respdoc:", "type: object", "contentType: json", "sample:", "status: 200"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("saved file lacks %q:\n%s", want, raw)
		}
	}

	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got := findRequest(back, r.ID)
	if got.RespDoc == nil {
		t.Fatal("respdoc not loaded")
	}
	if got.RespDoc.ContentType != respTypeJSON || got.RespDoc.Type != "object" ||
		got.RespDoc.Sample != `{"code":0}` || got.RespDoc.Status != 200 {
		t.Errorf("respdoc = %+v", got.RespDoc)
	}
	if len(got.RespDoc.Headers) != 1 || got.RespDoc.Headers[0].Name != "Content-Type" {
		t.Errorf("headers = %+v", got.RespDoc.Headers)
	}
}

// A block written by a newer client keeps its unknown keys and params when
// this build saves the request for another reason.
func TestRespDocKeepsForeignFields(t *testing.T) {
	c := testDiskCollection(t)
	path := filepath.Join(c.Dir, "foreign.yml")
	original := `info:
  name: 外部
  type: http
  seq: 1
http:
  method: GET
  url: 'http://example.com/old'
respdoc:
  type: array
  contentType: json
  sample: '[{"id":1}]'
  params:
    - fieldName: '[].id'
      type: number
      required: true
      extraFlag: keep
  x-note: from-newer-build
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	cc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(cc, "foreign.yml")
	if r == nil || r.RespDoc == nil || r.RespDoc.Type != "array" {
		t.Fatalf("loaded request = %+v", r)
	}
	r.URL = "http://example.com/new"
	if err := saveRequest(cc, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/new", "x-note: from-newer-build", "extraFlag: keep", "fieldName: '[].id'"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("save lost %q:\n%s", want, b)
		}
	}
}

// Clearing the documentation removes the block instead of writing an empty one.
func TestRespDocClearedRemovesBlock(t *testing.T) {
	c := testDiskCollection(t)
	r, err := createRequest(c, "", "清空")
	if err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	r = findRequest(c, r.ID)
	r.RespDoc = &respDoc{ContentType: respTypeJSON}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "respdoc:") {
		t.Fatalf("respdoc missing after first save:\n%s", raw)
	}
	r.RespDoc = &respDoc{}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "respdoc:") {
		t.Errorf("empty respdoc should be removed:\n%s", raw)
	}
}

// Saving the response as a sample records the media type, status and body
// without discarding the documented field table.
func TestSaveResponseSample(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	a.openRequest(r)
	tab := a.activeTab()
	tab.Req.RespDoc = &respDoc{Params: []respParam{{FieldName: "id", Type: "number"}}}
	tab.Res = &result{
		Status: 200, Body: `{"code":0,"data":[]}`, ContentType: "application/json; charset=utf-8",
		Headers: []KV{
			{Name: "Content-Type", Value: "application/json", Enabled: true},
			{Name: "Date", Value: "Thu, 04 Dec 2026", Enabled: true},
			{Name: "X-Trace", Value: "abc", Enabled: true},
		},
	}
	tt := ui.NewTester(a.view, 1120, 760)
	// The three example actions moved into one menu on the tool row, so the
	// test opens it the way a reader would.
	if err := tt.Click("响应示例菜单"); err != nil {
		t.Fatalf("open examples menu: %v", err)
	}
	if err := tt.ChooseMenuItem("存为文档样例"); err != nil {
		t.Fatalf("choose save doc sample: %v", err)
	}
	doc := tab.Req.RespDoc
	if doc == nil {
		t.Fatal("no respdoc after save")
	}
	if doc.ContentType != respTypeJSON || doc.Type != "object" || doc.Status != 200 {
		t.Errorf("doc = %+v", doc)
	}
	if !strings.Contains(doc.Sample, `"code":0`) {
		t.Errorf("sample = %q", doc.Sample)
	}
	if len(doc.Params) != 1 || doc.Params[0].FieldName != "id" {
		t.Errorf("params lost: %+v", doc.Params)
	}
	var names []string
	for _, h := range doc.Headers {
		names = append(names, h.Name)
	}
	joined := strings.Join(names, ",")
	if !strings.Contains(joined, "Content-Type") || !strings.Contains(joined, "X-Trace") {
		t.Errorf("headers = %v", names)
	}
	if strings.Contains(joined, "Date") {
		t.Errorf("volatile Date header should not be stored: %v", names)
	}
	if !tab.Dirty {
		t.Error("sample save should mark the tab dirty")
	}
}

// With no live response, a stored sample is what the response pane shows.
func TestResponseSampleShownBeforeSending(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	r.RespDoc = &respDoc{ContentType: respTypeJSON, Sample: `{"sample":true}`, Status: 200}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, `{"sample":true}`) {
		t.Errorf("sample not rendered: %q", joined)
	}
	if !strings.Contains(joined, "这是随请求保存的响应样例") {
		t.Errorf("sample hint missing: %q", joined)
	}
	// The response pane shows the stored type as a badge; editing it lives in
	// the request's 响应字段 segment, so there is one editable control, not two.
	if !tt.HasText("JSON") {
		t.Errorf("response type badge missing: %q", tt.Texts())
	}
	tb := a.activeTab()
	tb.Section = 4
	tt.Frame()
	if _, ok := tt.Find("响应类型"); !ok {
		t.Errorf("the 响应字段 segment should carry the editable response type: %q", tt.Texts())
	}
}

// mediaTypeLabel drives the badge for real responses.
func TestMediaTypeLabel(t *testing.T) {
	cases := map[string]string{
		"application/json; charset=utf-8": "JSON",
		"application/xml":                 "XML",
		"text/html; charset=utf-8":        "HTML",
		"text/plain":                      "文本",
		"image/png":                       "二进制",
		"":                                "",
	}
	for in, want := range cases {
		if got := mediaTypeLabel(in); got != want {
			t.Errorf("mediaTypeLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
