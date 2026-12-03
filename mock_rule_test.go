package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMockRuleLoadSaveAndServe(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reqPath := filepath.Join(dir, "rule.yml")
	if err := os.WriteFile(reqPath, []byte(`info:
  name: rule
  type: http
http:
  method: GET
  url: http://example.test/api/rule
mock:
  status: 418
  delayMs: 20
  body: '{"stub":true}'
`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	if r.Mock == nil || r.Mock.Status != 418 || r.Mock.DelayMs != 20 {
		t.Fatalf("mock = %+v", r.Mock)
	}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(reqPath)
	if !strings.Contains(string(data), "delayMs: 20") || !strings.Contains(string(data), "status: 418") {
		t.Errorf("mock rule not saved: %s", data)
	}

	routes := mockRoutesFromCollections([]*collection{c})
	m := newMockServer("127.0.0.1:0")
	m.setRoutes(routes)
	req, _ := http.NewRequest("GET", "/api/rule", nil)
	w := newRecorder()
	start := time.Now()
	m.serve(w, req)
	if w.status != 418 || !strings.Contains(w.body.String(), "stub") {
		t.Fatalf("status=%d body=%s", w.status, w.body.String())
	}
	if time.Since(start) < 15*time.Millisecond {
		t.Error("delay not applied")
	}
}
