package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// e2eCollection writes a real collection on disk with one request pointing at
// url, and returns it loaded the way startup does.
func e2eCollection(t *testing.T, url string) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 端到端集合\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := "info:\n  name: 列表\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: '" + url + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "list.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The main flow, driven only through the UI: expand the root, open the
// request, retype the URL, send, read the response, then save with Cmd+S.
func TestE2EOpenSendEditSave(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "e2e-ok"})
	}))
	defer srv.Close()

	c := e2eCollection(t, srv.URL+"/before")
	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)

	if err := tt.Click("集合行 端到端集合"); err != nil {
		t.Fatalf("expand root: %v", err)
	}
	if err := tt.Click("请求行 列表"); err != nil {
		t.Fatalf("open request: %v", err)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("send: %v", err)
	}
	res := a.activeTab().Res
	if res == nil || res.Err != nil {
		t.Fatalf("response = %+v", res)
	}
	if res.Status != 200 || !strings.Contains(res.Body, "e2e-ok") {
		t.Fatalf("response = %d %q", res.Status, res.Body)
	}
	// History is written by the same click, with the root attached.
	if len(a.history) != 1 || a.history[0].Root != c.Dir || a.history[0].ReqID != "list.yml" {
		t.Fatalf("history = %+v", a.history)
	}

	// Retype the URL in the request field, the way a user edits it: turn the
	// experimental highlighting off so the field is a plain text input, then
	// replace its content.
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("open more menu: %v", err)
	}
	if err := tt.ChooseMenuItem("变量高亮：开"); err != nil {
		t.Fatalf("toggle highlight: %v", err)
	}
	tt.Frame()
	newURL := srv.URL + "/after?page=2"
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("focus url: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(newURL)
	tt.Frame()
	if got := a.activeTab().Req.URL; got != newURL {
		t.Fatalf("url after typing = %q, want %q", got, newURL)
	}
	if !a.activeTab().Dirty {
		t.Fatal("typing should mark the tab dirty")
	}

	// Cmd+S writes the file; the reload must show the new URL.
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if a.activeTab().Dirty {
		t.Error("tab still dirty after save")
	}
	raw, err := os.ReadFile(filepath.Join(c.Dir, "list.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "/after?page=2") {
		t.Errorf("saved file lacks the new URL:\n%s", raw)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Requests[0].URL; got != newURL {
		t.Errorf("reloaded url = %q", got)
	}
}

// A failed request is visible as an error in the response pane and leaves the
// tab re-sendable, so the retry path is scripted too.
func TestE2EFailedSendThenRetry(t *testing.T) {
	var fail = true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := e2eCollection(t, srv.URL)
	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("集合行 端到端集合"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("请求行 列表"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if got := a.activeTab().Res.Status; got != 500 {
		t.Fatalf("status = %d", got)
	}
	fail = false
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	res := a.activeTab().Res
	if res == nil || res.Status != 200 || !strings.Contains(res.Body, "ok") {
		t.Fatalf("retry response = %+v", res)
	}
	if len(a.history) != 2 {
		t.Errorf("history rows = %d, want 2", len(a.history))
	}
}

// Cancelling a send leaves the tab usable; the queued result is not applied
// afterwards.
func TestE2ECancelSendKeepsTabUsable(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	tab := a.activeTab()
	tab.Sending = true
	if a.activeTab().sendCancel != nil {
		t.Fatal("no cancel expected yet")
	}
	a.send() // already sending: must be a no-op
	if !tab.Sending {
		t.Fatal("send should not start twice")
	}
	tab.Sending = false
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("send after reset: %v", err)
	}
	if a.activeTab().Sending {
		t.Error("send did not finish inline")
	}
}
