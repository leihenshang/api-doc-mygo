package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestDynamicMockRoutesAndFields(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	m.setRoutes([]mockRoute{{
		Method: "GET", Path: "/api/orders", Name: "订单",
		Fields: []Field{
			{Name: "id", Type: "number", Example: "7"},
			{Name: "ok", Type: "boolean", Example: "true"},
			{Name: "name", Type: "string", Example: "demo"},
		},
	}})
	req, _ := http.NewRequest("GET", "/api/orders", nil)
	w := newRecorder()
	m.serve(w, req)
	body := w.body.String()
	if w.status != http.StatusOK || !strings.Contains(w.header.Get("X-Mock"), "mygo") {
		t.Fatalf("status=%d headers=%v", w.status, w.header)
	}
	for _, want := range []string{`"id":7`, `"ok":true`, `"name":"demo"`, `"request":"订单"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s: %s", want, body)
		}
	}

	req, _ = http.NewRequest("GET", "/__mock/routes", nil)
	w = newRecorder()
	m.serve(w, req)
	if !strings.Contains(w.body.String(), "GET /api/orders") {
		t.Errorf("route list = %s", w.body.String())
	}
}

type recorder struct {
	header http.Header
	body   strings.Builder
	status int
}

func newRecorder() *recorder                    { return &recorder{header: http.Header{}, status: 200} }
func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(code int)        { r.status = code }

func TestMockExampleTakesPriority(t *testing.T) {
	dir := t.TempDir()
	c := &collection{Name: "m", Dir: dir}
	r := &Request{ID: "orders.yml", Name: "orders", Method: "GET", URL: "http://example.test/api/orders"}
	c.Requests = []*Request{r}
	if _, err := saveResponseExample(c, r, "saved", "", &result{Status: 202, Body: `{"from":"example"}`, ContentType: "application/json", Headers: []KV{{Name: "X-Example", Value: "1", Enabled: true}}}); err != nil {
		t.Fatal(err)
	}
	routes := mockRoutesFromCollections([]*collection{c})
	if len(routes) != 1 || routes[0].Example == nil {
		t.Fatalf("routes = %+v", routes)
	}
	m := newMockServer("127.0.0.1:0")
	m.setRoutes(routes)
	req, _ := http.NewRequest("GET", "/api/orders", nil)
	w := newRecorder()
	m.serve(w, req)
	if w.status != 202 || !strings.Contains(w.body.String(), "example") || w.header.Get("X-Example") != "1" {
		t.Fatalf("status=%d body=%s headers=%v", w.status, w.body.String(), w.header)
	}
}
