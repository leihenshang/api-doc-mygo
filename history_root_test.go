package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// History rows carry their root, so switching roots shows only that root's
// traffic. Rows written before roots existed stay visible everywhere.
func TestHistoryScopedByRoot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirA := t.TempDir()
	dirB := t.TempDir()
	a := newApp([]*collection{
		{Name: "A", Dir: dirA},
		{Name: "B", Dir: dirB},
	})

	a.addHistory(&result{Method: "GET", URL: "http://a/1", Status: 200, Root: dirA, RootName: "A"})
	a.addHistory(&result{Method: "POST", URL: "http://b/1", Status: 201, Root: dirB, RootName: "B"})
	a.addHistory(&result{Method: "GET", URL: "http://legacy/1", Status: 200})

	a.activeCol = 0
	rows := a.historyMatches("")
	if len(rows) != 2 {
		t.Fatalf("root A rows = %d (%v)", len(rows), historyURLs(rows))
	}
	for _, h := range rows {
		if h.Root == dirB {
			t.Errorf("root A shows root B's row %s", h.URL)
		}
	}

	a.activeCol = 1
	rows = a.historyMatches("")
	if len(rows) != 2 {
		t.Fatalf("root B rows = %d (%v)", len(rows), historyURLs(rows))
	}
	for _, h := range rows {
		if h.Root == dirA {
			t.Errorf("root B shows root A's row %s", h.URL)
		}
	}

	a.historyAllRoots = true
	if got := len(a.historyMatches("")); got != 3 {
		t.Errorf("all-roots rows = %d, want 3", got)
	}

	// The text box also matches the root name.
	a.historyAllRoots = false
	if got := a.historyMatches("B"); len(got) != 1 || got[0].Root != dirB {
		t.Errorf("filter by root name = %v", historyURLs(got))
	}
}

// Root and the request identity survive a JSONL round trip, so a restart keeps
// isolating history and can still jump back to the saved request.
func TestHistoryRootRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newApp(nil)
	a.addHistory(&result{
		Method: "PUT", URL: "http://x/1", Status: 200, Root: "/r/a", RootName: "A",
		ReqID: "folder/req.yml", ReqName: "更新用户",
		ContentType: "application/json", Proto: "HTTP/2.0", TLS: "TLS 1.3",
		Headers: []KV{{Name: "X-Trace", Value: "abc", Enabled: true}},
	})
	back := loadHistoryFile()
	if len(back) != 1 {
		t.Fatalf("reloaded = %d", len(back))
	}
	h := back[0]
	if h.Root != "/r/a" || h.RootName != "A" || h.ReqID != "folder/req.yml" || h.ReqName != "更新用户" {
		t.Errorf("identity lost: %+v", h)
	}
	if len(h.Headers) != 1 || h.Headers[0].Name != "X-Trace" || h.Proto != "HTTP/2.0" || h.TLS != "TLS 1.3" {
		t.Errorf("snapshot lost: %+v", h)
	}
}

// Jumping from history switches to the row's root and opens the saved request.
func TestHistoryLocatesRequestInItsRoot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirA, dirB := t.TempDir(), t.TempDir()
	for _, d := range []string{dirA, dirB} {
		if err := os.WriteFile(filepath.Join(d, "opencollection.yml"), []byte("info:\n  name: "+filepath.Base(d)+"\nopencollection: 1.0.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dirB, "list.yml"), []byte(
		"info:\n  name: 列表\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: 'http://example.com'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	colA, err := loadCollection(dirA)
	if err != nil {
		t.Fatal(err)
	}
	colB, err := loadCollection(dirB)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{colA, colB})
	a.activeCol = 0

	h := &result{Method: "GET", URL: "http://example.com", Status: 200, At: time.Now(),
		Root: dirB, RootName: colB.Name, ReqID: "list.yml", ReqName: "列表"}
	a.addHistory(h)

	if !a.locateHistoryRequest(h) {
		t.Fatal("locate failed")
	}
	if a.activeCol != 1 {
		t.Errorf("active root = %d, want 1", a.activeCol)
	}
	tab := a.activeTab()
	if tab == nil || tab.Req == nil || tab.Req.ID != "list.yml" {
		t.Fatalf("opened tab = %+v", tab)
	}
	if a.selected != "list.yml" {
		t.Errorf("tree selection = %q", a.selected)
	}

	// A deleted request no longer locates, and the caller can fall back.
	h2 := &result{Method: "GET", URL: "http://gone", Root: dirB, ReqID: "gone.yml"}
	if a.locateHistoryRequest(h2) {
		t.Error("locate should fail for a missing request")
	}
}

func historyURLs(rows []*result) []string {
	out := make([]string, 0, len(rows))
	for _, h := range rows {
		out = append(out, fmt.Sprint(h.Method, " ", h.URL, " @", h.RootName))
	}
	return out
}
