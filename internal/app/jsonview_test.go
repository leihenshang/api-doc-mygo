package app

import (
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The response pane draws the formatted, colored body; the raw toggle shows
// the body as it arrived, and both read from the same cached parse.
func TestResponseJSONHighlightAndRawToggle(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{
		Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body:        `{"code":0,"msg":"ok","tags":["a"],"ok":true}`,
		ContentType: "application/json",
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if !tt.HasText("\"code\": 0") || !tt.HasText("\"msg\": \"ok\"") {
		t.Fatalf("formatted JSON is not shown:\n%q", tt.Texts())
	}
	doc, ok := tab.jsonTokens(tab.Res.Body)
	if !ok || doc == nil || len(doc.Spans(false)) == 0 || len(doc.Spans(true)) == 0 {
		t.Fatalf("no tokens cached for the response: %+v", doc)
	}
	if again, _ := tab.jsonTokens(tab.Res.Body); again != doc {
		t.Error("the body should be parsed once and reused")
	}
	if len(doc.Text) <= len(tab.Res.Body) {
		t.Errorf("formatted body should be indented, got %q", doc.Text)
	}

	tab.setRaw(true)
	tt.Frame()
	if tt.HasText("\"msg\": \"ok\"") {
		t.Error("raw view should not show formatted key/value rows")
	}
	if !tt.HasText(`{"code":0,"msg":"ok"`) {
		t.Errorf("raw body is not shown: %q", tt.Texts())
	}
}

// A JSON response shows as a tree, and the tree does not need colors: opening a
// large body must not parse tokens and build two span lists on the way.
func TestTreeViewLeavesBodyUnparsed(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	body := `{"data":[{"id":1,"name":"a"},{"id":2,"name":"b"}]}`
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api", Body: body, ContentType: "application/json"}

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if tab.jsonTree.root == nil {
		t.Fatal("the tree view did not build the tree")
	}
	if tab.jsonDoc != nil {
		t.Errorf("the tree view parsed colors for nothing: %+v", tab.jsonDoc)
	}
	if tab.formattedBody != "" {
		t.Errorf("the tree view formatted the body again: %d bytes", len(tab.formattedBody))
	}
}

// A hidden tab gives up its derived views once its body is large enough that
// keeping them costs more than rebuilding; the body itself stays.
func TestTrimInactiveResponseCaches(t *testing.T) {
	a := testApp()
	big := strings.Repeat("x", cacheTrimBytes+1)
	hidden := &tab{
		Res:     &result{Body: big},
		jsonDoc: &jsonDoc{Body: big, Text: big},
		jsonTree: jsonTree{
			root:      &jsonTreeNode{},
			body:      big,
			collapsed: map[string]bool{"$.a": true},
		},
		formattedBody: big,
		formattedSrc:  big,
	}
	small := &tab{Res: &result{Body: "{}"}, jsonDoc: &jsonDoc{Body: "{}"}}
	shown := &tab{Res: &result{Body: big}, jsonDoc: &jsonDoc{Body: big}}
	a.tabs = []*tab{hidden, small, shown}

	a.trimInactiveResponseCaches(shown)

	if hidden.jsonDoc != nil || hidden.jsonTree.root != nil || hidden.jsonTree.body != "" ||
		hidden.formattedBody != "" || hidden.jsonTree.collapsed != nil {
		t.Errorf("hidden tab kept its caches: %+v", hidden)
	}
	if small.jsonDoc == nil {
		t.Error("a small body should stay parsed: rebuilding costs more than keeping")
	}
	if shown.jsonDoc == nil {
		t.Error("the tab on screen must keep its caches")
	}
	if hidden.Res == nil || hidden.Res.Body != big {
		t.Error("the body itself must stay, or the view cannot come back")
	}
}

// Three open tabs with large JSON responses must not each hold a parsed copy:
// only the one on screen is parsed, and a hidden one lets go of its caches.
func TestManyLargeResponsesShareOneParse(t *testing.T) {
	// 400KB × 3 through the parse path is the single most expensive test in the
	// package (25s of the 70s race pass) and it measures memory, not races.
	if raceEnabled {
		t.Skip("memory-cost test: skipped under -race")
	}
	gen := func(tag string) string {
		var sb strings.Builder
		sb.WriteString(`{"data":[`)
		for sb.Len() < 400<<10 {
			sb.WriteString(`{"id":123,"tag":"` + tag + `","name":"用户名称","tags":["x","y"]},`)
		}
		sb.WriteString(`{}]}`)
		return sb.String()
	}
	a := testApp()
	reqs := allRequests(a.collections[0])
	if len(reqs) < 3 {
		t.Skip("demo collection has too few requests")
	}
	for i := 0; i < 3; i++ {
		a.openRequest(reqs[i])
		a.activeTab().Res = &result{
			Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
			Body: gen(string(rune('a' + i))), ContentType: "application/json",
		}
	}

	tt := ui.NewTester(a.view, 1120, 760)
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	tt.Frame()
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	if grow := int64(after.HeapAlloc) - int64(before.HeapAlloc); grow > 40<<20 {
		t.Errorf("three 400KB responses cost %.1fMB; only the visible one should be parsed", float64(grow)/1e6)
	}
	for i, tb := range a.tabs {
		if i == a.active {
			if tb.jsonTree.root == nil {
				t.Error("the visible tab did not build its tree")
			}
			continue
		}
		if tb.jsonTree.root != nil || tb.jsonDoc != nil || tb.formattedBody != "" {
			t.Errorf("tab %d kept a parsed copy of its body", i)
		}
	}
}
