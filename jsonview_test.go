package main

import (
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

	if !tt.HasText("\"code\": 0") || !tt.HasText("\n  \"msg\": \"ok\",\n") {
		t.Fatalf("formatted JSON is not shown:\n%q", tt.Texts())
	}
	doc, ok := tab.jsonTokens(tab.Res.Body)
	if !ok || doc == nil || len(doc.Light) == 0 || len(doc.Dark) == 0 {
		t.Fatalf("no tokens cached for the response: %+v", doc)
	}
	if again, _ := tab.jsonTokens(tab.Res.Body); again != doc {
		t.Error("the body should be parsed once and reused")
	}
	if len(doc.Text) <= len(tab.Res.Body) {
		t.Errorf("formatted body should be indented, got %q", doc.Text)
	}

	tab.Raw = true
	tt.Frame()
	if tt.HasText("\n  \"msg\"") {
		t.Error("raw view should not show the formatted indentation")
	}
	if !tt.HasText(`{"code":0,"msg":"ok"`) {
		t.Errorf("raw body is not shown: %q", tt.Texts())
	}
}
