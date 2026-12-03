package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCollectionDefaultsAndInheritAuth(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(`opencollection: 1.0.0
info:
  name: defaults
defaults:
  headers:
    - name: X-Tenant
      value: "{{tenant}}"
      enabled: true
    - name: X-Off
      value: no
      enabled: false
  auth:
    type: bearer
    token: "{{token}}"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "req.yml"), []byte(`info:
  name: inherited
  type: http
http:
  method: GET
  url: http://example.test
  auth: inherit
`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Requests) != 1 || c.Requests[0].DefaultAuth == nil {
		t.Fatalf("defaults not applied: %+v", c.Requests)
	}
	c.Requests[0].DefaultHeaders = append(c.Requests[0].DefaultHeaders, KV{Name: "X-Tenant", Value: "override", Enabled: true})

	var gotTenant, gotAuth, gotOff string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTenant, gotAuth, gotOff = r.Header.Get("X-Tenant"), r.Header.Get("Authorization"), r.Header.Get("X-Off")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c.Requests[0].URL = srv.URL
	c.Requests[0].DefaultAuth = &authDefaults{Type: "bearer", Token: "token"}
	res := send(context.Background(), c.Requests[0], nil, nil)
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if gotTenant != "override" || gotAuth != "Bearer token" || gotOff != "" {
		t.Errorf("tenant=%q auth=%q off=%q", gotTenant, gotAuth, gotOff)
	}
}

func TestUndoRedoAndAutoSave(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: undo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r.yml"), []byte("info:\n  name: old\n  type: http\nhttp:\n  method: GET\n  url: http://example.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := testApp()
	a.collections = []*collection{c}
	a.openRequest(c.Requests[0])
	tb := a.activeTab()
	a.trackUndo(tb)
	tb.Req.Name = "new"
	tb.Dirty = true
	a.trackUndo(tb)
	a.undoActive()
	if tb.Req.Name != "old" {
		t.Fatalf("undo name = %q", tb.Req.Name)
	}
	a.redoActive()
	if tb.Req.Name != "new" {
		t.Fatalf("redo name = %q", tb.Req.Name)
	}

	tb.lastEdit = time.Now().Add(-2 * time.Second)
	a.prefs.AutoSaveSec = 1
	a.autoSaveTick()
	if tb.Dirty {
		t.Error("autosave left the tab dirty")
	}
	data, err := os.ReadFile(filepath.Join(dir, "r.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: new") {
		t.Errorf("autosave did not write name: %s", data)
	}

	if err := os.WriteFile(filepath.Join(dir, "r.yml"), []byte("external: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tb.Req.Name = "conflict"
	if err := saveRequest(c, tb.Req); err == nil {
		t.Fatal("save should reject an externally modified file")
	}
}
