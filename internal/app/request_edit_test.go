package app

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestRequestTitleAndKVReorder(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}, {Name: "b", Value: "2", Enabled: true}}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("请求名称") || !tt.HasText("请求概述") {
		t.Fatalf("request title fields missing: %q", tt.Texts())
	}
	// The reorder arrows show while the pointer is on the row, so the row is
	// hovered first, as a user's pointer does before the click.
	var row ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Name == "query 名称 1" {
			row = ai.Bounds
		}
	}
	tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	if err := tt.Click("下移query1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	params := a.activeTab().Req.Params
	if params[0].Name != "b" || params[1].Name != "a" {
		t.Fatalf("params not reordered: %+v", params)
	}
	if !a.activeTab().Dirty {
		t.Error("reorder did not mark the tab dirty")
	}
}

func TestSendRawFormMultipart(t *testing.T) {
	var gotType, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotType = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	raw := &Request{Method: "POST", URL: srv.URL, BodyType: "raw", BodyRaw: "hello", TimeoutSec: 5}
	if res := send(context.Background(), raw, nil, nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if gotBody != "hello" {
		t.Errorf("raw body = %q", gotBody)
	}

	form := &Request{Method: "POST", URL: srv.URL, BodyType: "form", BodyForm: []KV{{Name: "a", Value: "1", Enabled: true}}, TimeoutSec: 5}
	if res := send(context.Background(), form, nil, nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if !strings.Contains(gotType, "application/x-www-form-urlencoded") || gotBody != "a=1" {
		t.Errorf("form type=%q body=%q", gotType, gotBody)
	}

	multipartReq := &Request{Method: "POST", URL: srv.URL, BodyType: "multipart", BodyForm: []KV{{Name: "x", Value: "y", Enabled: true}}, TimeoutSec: 5}
	if res := send(context.Background(), multipartReq, nil, nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if !strings.Contains(gotType, "multipart/form-data") || !strings.Contains(gotBody, `name="x"`) {
		t.Errorf("multipart type=%q body=%q", gotType, gotBody)
	}
	filePath := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(filePath, []byte("file-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	multipartReq.BodyForm = append(multipartReq.BodyForm, KV{Name: "upload", Value: filePath, Type: "file", Enabled: true})
	if res := send(context.Background(), multipartReq, nil, nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if !strings.Contains(gotBody, "file-content") || !strings.Contains(gotBody, `filename="upload.txt"`) {
		t.Errorf("multipart file body=%q", gotBody)
	}
	_, params, err := mime.ParseMediaType(gotType)
	if err != nil || params["boundary"] == "" {
		t.Errorf("multipart boundary missing: %v", err)
	}
}

func TestURLParamSyncAndBuiltins(t *testing.T) {
	r := &Request{URL: "https://example.test/api?b=2&a=1", Params: []KV{{Name: "b", Value: "2", Enabled: true}}}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 2 || r.Params[0].Name != "a" {
		t.Fatalf("params = %+v", r.Params)
	}
	r.Params = append(r.Params, KV{Name: "c", Value: "3", Enabled: true})
	if err := syncParamsToURL(r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.URL, "c=3") {
		t.Errorf("url = %s", r.URL)
	}
	for _, name := range []string{"$uuid", "$timestamp", "$isoTimestamp", "$randomInt"} {
		if v, ok := builtinVar(name); !ok || v == "" {
			t.Errorf("builtin %s = %q,%v", name, v, ok)
		}
	}
}

func TestPreScriptAndJSAssertion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"ok"}`))
	}))
	defer srv.Close()
	r := &Request{
		Method: "GET", URL: srv.URL + "/{{path}}", TimeoutSec: 5,
		ScriptPre:  "bru.setVar('path', 'token')",
		ScriptPost: "bru.setVar('seen', response.json.name)",
		Assertions: []Assertion{{Name: "JS", Expr: "response.json.name === 'ok'"}},
	}
	res := send(context.Background(), r, nil, nil)
	if res.Err != nil || res.Status != http.StatusOK {
		t.Fatalf("result = %+v", res)
	}
	if res.Passed != 1 || res.Failed != 0 {
		t.Fatalf("assertions = %d/%d (%v)", res.Passed, res.Failed, res.Failures)
	}
}

func TestURLCompletions(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	tab := a.activeTab()
	tab.Req.Vars = []KV{{Name: "token", Value: "x", Enabled: true}}
	items := a.urlCompletionItems(tab, "to")
	if len(items) != 1 || items[0].Label != "token" || !strings.HasSuffix(items[0].Insert, "}}") {
		t.Fatalf("items = %+v", items)
	}
	if got := a.urlCompletionItems(tab, "$u"); len(got) != 1 || got[0].Label != "$uuid" {
		t.Fatalf("builtin items = %+v", got)
	}
}

// Accepting a variable completion inside existing "{{name}}" must replace
// the closing braces rather than leaving a duplicate "}}".
func TestURLCompletionRangeIncludesClosingBraces(t *testing.T) {
	cases := []struct {
		src         string
		open, caret int
		want        editor.Range
	}{
		{"{{to", 0, 4, editor.Range{Start: 2, End: 4}},
		{"{{to}}", 0, 4, editor.Range{Start: 2, End: 6}},
		{"{{to}}/api", 0, 4, editor.Range{Start: 2, End: 6}},
		{"{{to}}", 0, 3, editor.Range{Start: 2, End: 6}},
	}
	for _, tc := range cases {
		got := urlCompletionRange(tc.src, tc.open, tc.caret)
		if got == nil || *got != tc.want {
			t.Errorf("range for %q caret %d = %+v, want %+v", tc.src, tc.caret, got, tc.want)
		}
	}
}

func TestFindMatches(t *testing.T) {
	text := "Alpha alpha ALPHA"
	if got := findMatches(text, "alpha", false, false); len(got) != 3 {
		t.Fatalf("case-insensitive matches = %d", len(got))
	}
	if got := findMatches(text, "alpha", true, false); len(got) != 1 {
		t.Fatalf("case-sensitive matches = %d", len(got))
	}
	if got := findMatches("a1 b22", `\d+`, true, true); len(got) != 2 {
		t.Fatalf("regex matches = %d", len(got))
	}
	if got := findMatches(text, "[", false, true); len(got) != 0 {
		t.Fatalf("invalid regex matches = %d", len(got))
	}
}

func TestNestedVariablesAndCycle(t *testing.T) {
	env := &environment{Name: "dev", Vars: []KV{
		{Name: "host", Value: "https://{{domain}}", Enabled: true},
		{Name: "domain", Value: "example.test", Enabled: true},
		{Name: "a", Value: "{{b}}", Enabled: true},
		{Name: "b", Value: "{{a}}", Enabled: true},
	}}
	got, missing := resolve("{{host}}/{{a}}/{{nope}}", env, nil)
	if !strings.Contains(got, "https://example.test") {
		t.Errorf("nested resolve = %q", got)
	}
	if len(missing) == 0 {
		t.Error("cycle/missing variable not reported")
	}
}

func TestVarChipsCollectsAllRequestSections(t *testing.T) {
	a := testApp()
	r := &Request{
		URL: "{{host}}/x", Headers: []KV{{Name: "X", Value: "{{token}}", Enabled: true}},
		BodyRaw: `{"id":"{{id}}"}`, ScriptPre: "bru.setVar('s', '{{scriptVar}}')",
	}
	a.openRequest(r)
	tab := a.activeTab()
	names := requestVarNames(tab)
	for _, want := range []string{"host", "token", "id", "scriptVar"} {
		found := false
		for _, got := range names {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s in %v", want, names)
		}
	}
}

// The request header no longer repeats resolved variables under the URL; the
// 变量 section still exists for editing them.
func TestRequestHeaderHasNoVariableChips(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, text := range tt.Texts() {
		if strings.Contains(text, "host =") || strings.Contains(text, "token =") {
			t.Errorf("resolved variable chip still visible: %q", text)
		}
	}
	if !tt.HasText("变量") {
		t.Error("变量 section tab disappeared")
	}
}

// Request settings keep only editable controls: the lifecycle and response-doc
// mirror lines were removed.
func TestRequestSettingsDropsReadOnlyLifecycleAndRespDoc(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	a.activeTab().setSection(9)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, gone := range []string{"生命周期", "响应文档"} {
		if tt.HasText(gone) {
			t.Errorf("request settings still show %q", gone)
		}
	}
	if !tt.HasText("证书校验") {
		t.Error("editable settings disappeared too")
	}
}
