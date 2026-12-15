package app

// Regression tests for the four issues reported after the 20261214 review.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 1a: collection and folder 公共 headers both reach the request (merge by name,
// not folder-replaces-collection).
func TestFolderScopeHeadersMergeWithCollection(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(`opencollection: 1.0.0
info:
  name: h
mygoDefaults:
  headers:
    - name: X-Common
      value: v1
      enabled: true
`), 0o644)
	os.MkdirAll(filepath.Join(dir, "g1"), 0o755)
	os.WriteFile(filepath.Join(dir, "g1", "folder.yml"), []byte(`info:
  name: g1
  type: folder
mygoSettings:
  headers:
    - name: X-Group
      value: g1v
      enabled: true
`), 0o644)
	os.WriteFile(filepath.Join(dir, "g1", "r.yml"), []byte(`info:
  name: R
  type: http
http:
  method: GET
  url: "https://example.test"
`), 0o644)
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Folders[0].Requests[0]
	if !hasKV(r.DefaultHeaders, "X-Common", "v1") {
		t.Errorf("collection header lost when folder has its own: %+v", r.DefaultHeaders)
	}
	if !hasKV(r.DefaultHeaders, "X-Group", "g1v") {
		t.Errorf("folder header missing: %+v", r.DefaultHeaders)
	}
}

// 1b: saving the scope settings refreshes the already-open tabs of that
// collection, so the header is sent without reopening the request.
func TestScopeSaveRefreshesOpenTabs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(`opencollection: 1.0.0
info:
  name: h
`), 0o644)
	os.WriteFile(filepath.Join(dir, "r.yml"), []byte(`info:
  name: R
  type: http
http:
  method: GET
  url: "https://example.test"
`), 0o644)
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.openRequest(c.Requests[0])
	if len(a.tabs[0].Req.DefaultHeaders) != 0 {
		t.Fatalf("precondition: %+v", a.tabs[0].Req.DefaultHeaders)
	}
	s := a.collectionScopeState(c)
	s.Settings.Headers = []KV{{Name: "X-Common", Value: "v1", Enabled: true}}
	if err := s.save(s.Settings); err != nil {
		t.Fatal(err)
	}
	if !hasKV(a.tabs[0].Req.DefaultHeaders, "X-Common", "v1") {
		t.Errorf("open tab did not refresh after scope save: %+v", a.tabs[0].Req.DefaultHeaders)
	}
}

// 3: environment variables resolve in header values for SSE/WS as well (they
// already did for plain HTTP), including globals.
func TestStreamHeaderResolvesGlobals(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Tok")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: ok\n\n"))
	}))
	defer srv.Close()
	env := &environment{Name: "dev", Vars: []KV{{Name: "tok", Value: "abc", Enabled: true}}}
	r := &Request{URL: srv.URL, Method: "GET",
		Headers: []KV{{Name: "X-Tok", Value: "{{tok}}", Enabled: true}},
		Globals: []KV{{Name: "gtok", Value: "G", Enabled: true}},
	}
	if res := sendSSE(t.Context(), r, env, srv.Client(), nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if got != "abc" {
		t.Errorf("SSE header env var = %q", got)
	}
	r2 := &Request{URL: srv.URL, Method: "GET",
		Headers: []KV{{Name: "X-Tok", Value: "{{gtok}}", Enabled: true}},
		Globals: []KV{{Name: "gtok", Value: "G", Enabled: true}},
	}
	if res := sendSSE(t.Context(), r2, env, srv.Client(), nil); res.Err != nil {
		t.Fatal(res.Err)
	}
	if got != "G" {
		t.Errorf("SSE header global var = %q", got)
	}
}

// 4: a long JSON value that wraps must not overlap the row below it.
func TestJSONTreeLongValueWrapsWithoutOverlap(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	longVal := strings.Repeat("x", 200)
	tab.Res = &result{
		Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body:        `{"a":"` + longVal + `","b":2}`,
		ContentType: "application/json",
	}
	tt := ui.NewTester(a.view, 640, 760)
	tt.Frame()
	var ra, rb ui.Rect
	var okA, okB bool
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, `"a"`) {
			ra, okA = tt.Find(s)
		}
		if s == `"b": 2` {
			rb, okB = tt.Find(s)
		}
	}
	if !okA || !okB {
		t.Fatalf("rows missing: a=%v b=%v", okA, okB)
	}
	if ra.Y+ra.H > rb.Y {
		t.Errorf("long JSON value overlaps the next row: a.bottom=%.1f b.y=%.1f", ra.Y+ra.H, rb.Y)
	}
}
