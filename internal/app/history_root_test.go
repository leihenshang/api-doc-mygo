package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// History rows carry their root, and the collection dropdown narrows the list to
// one root. The default scope is "every collection": the usual question is what
// was sent from the other collection, not what was sent from this one.
// Rows written before roots existed stay visible in every scope.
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

	// 默认：全部集合
	if got := len(a.historyMatches("")); got != 3 {
		t.Fatalf("default scope rows = %d (%v), want 3", got, historyURLs(a.historyMatches("")))
	}

	// 收窄到 A：A 自己的 + 无 root 的老记录
	a.historyRootFilter = dirA
	rows := a.historyMatches("")
	if len(rows) != 2 {
		t.Fatalf("scope A rows = %d (%v)", len(rows), historyURLs(rows))
	}
	for _, h := range rows {
		if h.Root == dirB {
			t.Errorf("scope A shows root B's row %s", h.URL)
		}
	}

	// 收窄到 B
	a.historyRootFilter = dirB
	rows = a.historyMatches("")
	if len(rows) != 2 {
		t.Fatalf("scope B rows = %d (%v)", len(rows), historyURLs(rows))
	}
	for _, h := range rows {
		if h.Root == dirA {
			t.Errorf("scope B shows root A's row %s", h.URL)
		}
	}

	// 未知 root：老记录仍然出现，不会因为选中一个已删除的集合就整片空白
	a.historyRootFilter = "/gone"
	if got := len(a.historyMatches("")); got != 1 {
		t.Errorf("unknown scope rows = %d, want only the legacy row", got)
	}

	// 搜索框同时匹配集合名
	a.historyRootFilter = ""
	if got := a.historyMatches("B"); len(got) != 1 || got[0].Root != dirB {
		t.Errorf("filter by root name = %v", historyURLs(got))
	}
}

// The dropdown offers every collection that appears in history, "all" first and
// the rest by row count. Rows from a collection that is no longer loaded still
// get an entry, otherwise their history would be unreachable.
func TestHistoryScopesListCollections(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirA, dirB, dirGone := t.TempDir(), t.TempDir(), t.TempDir()
	a := newApp([]*collection{{Name: "A", Dir: dirA}, {Name: "B", Dir: dirB}})

	a.addHistory(&result{Method: "GET", URL: "http://a/1", Root: dirA, RootName: "A"})
	a.addHistory(&result{Method: "GET", URL: "http://a/2", Root: dirA, RootName: "A"})
	a.addHistory(&result{Method: "GET", URL: "http://b/1", Root: dirB, RootName: "B"})
	a.addHistory(&result{Method: "GET", URL: "http://gone/1", Root: dirGone, RootName: "已删除的集合"})
	a.addHistory(&result{Method: "GET", URL: "http://legacy/1"})

	scopes := a.historyScopes()
	if len(scopes) != 4 {
		t.Fatalf("scopes = %d (%+v), want all + 3 collections", len(scopes), scopes)
	}
	if scopes[0].Root != "" || scopes[0].Count != 5 {
		t.Errorf("first scope should be 全部集合 with 5 rows, got %+v", scopes[0])
	}
	if scopes[1].Root != dirA || scopes[1].Count != 2 {
		t.Errorf("busiest collection first: %+v", scopes[1])
	}
	// 已删除集合仍要能筛到它自己的记录
	found := false
	for _, sc := range scopes {
		if sc.Root == dirGone && sc.Name == "已删除的集合" {
			found = true
		}
	}
	if !found {
		t.Errorf("deleted collection missing from scopes: %+v", scopes)
	}

	labels := historyScopeLabels(scopes)
	if len(labels) != len(scopes) {
		t.Fatalf("labels = %d, want %d", len(labels), len(scopes))
	}
	seen := map[string]bool{}
	for _, lbl := range labels {
		if seen[lbl] {
			t.Errorf("duplicate dropdown label %q", lbl)
		}
		seen[lbl] = true
	}
}

// Root and the request identity survive a JSONL round trip, so a restart keeps
// isolating history and can still jump back to the saved request. The root is
// stored as the directory's name only: history.jsonl is a plain file that
// backups and MCP can read, and the absolute path is the user's own layout.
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
	if h.Root != "a" {
		t.Errorf("stored root should be the directory name only, got %q", h.Root)
	}
	if h.RootName != "A" || h.ReqID != "folder/req.yml" || h.ReqName != "更新用户" {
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
