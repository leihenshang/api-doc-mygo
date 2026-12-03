package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanAndRunOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "abc" || r.Header.Get("X-Env") != "dev" {
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: cli\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := `info:
  name: Run
  type: http
http:
  method: GET
  url: ` + srv.URL + `/check
  params:
    - name: token
      value: '{{token}}'
      enabled: true
  headers:
    - name: X-Env
      value: '{{envName}}'
      enabled: true
`
	if err := os.WriteFile(filepath.Join(dir, "run.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}
	reqs, err := scanRequests(dir)
	if err != nil || len(reqs) != 1 {
		t.Fatalf("scan = %+v,%v", reqs, err)
	}
	res := runOne(t.Context(), http.DefaultClient, reqs[0], map[string]string{"token": "abc", "envName": "dev"})
	if !res.Passed || res.Status != 200 {
		t.Fatalf("result = %+v", res)
	}
	j, err := junit([]runResult{res})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(j), "tests=\"1\"") || !strings.Contains(string(j), "Run") {
		t.Errorf("junit = %s", j)
	}
}
