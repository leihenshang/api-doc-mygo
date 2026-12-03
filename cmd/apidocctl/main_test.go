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
	res := runOne(t.Context(), http.DefaultClient, reqs[0], map[string]string{"token": "abc", "envName": "dev"}, false)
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

// init creates a collection the app can open, and refuses to overwrite one.
func TestCmdInitAndSend(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "新集合")
	if code := cmdInit([]string{"-dir", dir, "-name", "演示"}); code != 0 {
		t.Fatalf("init exit = %d", code)
	}
	for _, rel := range []string{"opencollection.yml", "environments/dev.yml", "示例请求.yml"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("init did not write %s: %v", rel, err)
		}
	}
	if code := cmdInit([]string{"-dir", dir}); code != 1 {
		t.Errorf("re-init exit = %d, want 1", code)
	}
	if code := cmdInit(nil); code != 2 {
		t.Errorf("init without -dir exit = %d, want 2", code)
	}

	// Point the sample request at a local server and send it.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("source") != "apidocctl" {
			t.Errorf("query not expanded: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	req := "info:\n  name: 示例请求\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: " + srv.URL + "/echo\n  params:\n    - name: source\n      value: apidocctl\n      enabled: true\n"
	if err := os.WriteFile(filepath.Join(dir, "示例请求.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := cmdSend([]string{"-collection", dir, "-request", "示例请求"}); code != 0 {
		t.Errorf("send exit = %d", code)
	}
	if code := cmdSend([]string{"-collection", dir, "-request", "不存在"}); code != 1 {
		t.Errorf("missing request exit = %d, want 1", code)
	}
	if code := cmdSend([]string{"-collection", dir}); code != 2 {
		t.Errorf("send without -request exit = %d, want 2", code)
	}

	// A 5xx response is an error exit, so a script can branch on it.
	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv500.Close()
	req500 := strings.Replace(req, srv.URL, srv500.URL, 1)
	if err := os.WriteFile(filepath.Join(dir, "示例请求.yml"), []byte(req500), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := cmdSend([]string{"-collection", dir, "-request", "示例请求"}); code != 1 {
		t.Errorf("500 exit = %d, want 1", code)
	}
}
