package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The numbers here are not a benchmark suite for its own sake: each one guards
// a specific "the UI must stay usable with a real collection" claim from R05.
// Thresholds are deliberately loose (a CI box is several times slower than a
// laptop) but far below the point where a user would call the app stuck, so a
// regression that reintroduces per-frame parsing or an O(n²) scan fails here
// instead of in a bug report.
const (
	// A 1000-request collection is the largest realistic hand-maintained one.
	// Loading it means reading 1000 YAML files, so the bar is generous.
	//
	// The budget scales on Windows: creating and closing 1000 small files there
	// is several times slower than on Linux, and the antivirus filter driver
	// adds a burst of variance — the same unchanged run measured 5.8s and 14.1s
	// back to back. Wall-clock I/O is not the property this guards, so the
	// Windows budget is looser rather than the test being skipped; an O(n²)
	// regression still blows past it.
	largeLoadBudgetBase = 8 * time.Second
	// One frame of the tree with 1000 rows. Text layout dominates; a frame
	// budget keeps the app at least around 10 fps while scrolling, and a
	// per-frame re-parse of every request would blow far past it.
	largeFrameBudget = 900 * time.Millisecond
	// Formatting a 1 MB JSON body once, on demand.
	largeFormatBudget = 3 * time.Second
	// Searching across 30 tags and 1000 rows, per keystroke.
	largeSearchBudget = 200 * time.Millisecond
)

// largeLoadBudget is the wall-clock ceiling for loading 1000 request files. It
// is looser on Windows: creating and closing 1000 small files costs several
// times more there than on Linux, and the antivirus filter driver makes the same
// unchanged run swing from ~6s to ~14s. The number guards against an O(n²)
// regression, not against I/O speed, so widening it on Windows keeps the gate
// honest without skipping the check.
func largeLoadBudget() time.Duration {
	if runtime.GOOS == "windows" {
		return 3 * largeLoadBudgetBase
	}
	return largeLoadBudgetBase
}

// buildLargeCollection writes a collection with n requests spread over folders
// and returns its directory. Each request has params, headers, a body and an
// assertion, so loading exercises the full decoder rather than an empty file.
func buildLargeCollection(tb testing.TB, n int) string {
	tb.Helper()
	dir := tb.TempDir()
	write := func(rel, content string) {
		tb.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	write("opencollection.yml", "info:\n  name: 大集合\nopencollection: 1.0.0\n")

	const perFolder = 50
	for i := 0; i < n; i++ {
		folder := fmt.Sprintf("分组%02d", i/perFolder)
		write(folder+"/folder.yml", "info:\n  name: "+folder+"\n")
		name := fmt.Sprintf("请求%04d", i)
		body := fmt.Sprintf(`meta:
  name: %s
  seq: %d
http:
  method: POST
  url: "{{host}}/api/items/%d"
  params:
    - name: page
      value: "1"
    - name: size
      value: "20"
  headers:
    - name: Content-Type
      value: application/json
    - name: Authorization
      value: "Bearer {{token}}"
  body:
    type: json
    data: |
      {"name": "%s", "index": %d}
  auth:
    type: bearer
    token: "{{token}}"
docs: 第 %d 个请求的说明。
assert:
  - name: 状态码 200
    expr: response.status === 200
`, name, i, i, name, i, i)
		write(fmt.Sprintf("%s/%s.yml", folder, name), body)
	}
	return dir
}

func TestLargeCollectionStaysResponsive(t *testing.T) {
	if testing.Short() {
		t.Skip("large collection build skipped in -short")
	}
	const n = 1000
	dir := buildLargeCollection(t, n)

	start := time.Now()
	col, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	loadTook := time.Since(start)
	if got := len(allRequests(col)); got != n {
		t.Fatalf("loaded %d requests, want %d", got, n)
	}
	t.Logf("load %d requests: %v", n, loadTook)
	if loadTook > largeLoadBudget() {
		t.Errorf("loading %d requests took %v, budget %v", n, loadTook, largeLoadBudget())
	}

	a := newApp([]*collection{col})
	tt := ui.NewTester(a.view, 1120, 760)
	start = time.Now()
	tt.Frame()
	firstFrame := time.Since(start)
	t.Logf("first frame, %d rows: %v", n, firstFrame)
	if firstFrame > largeFrameBudget {
		t.Errorf("first frame with %d rows took %v, budget %v", n, firstFrame, largeFrameBudget)
	}

	// A second frame must not cost more than the first: that is what a
	// per-frame re-parse of the collection would look like. Some growth is
	// normal (warm caches make it faster, layout caches make it slower), so
	// the bar is "not several times worse".
	start = time.Now()
	tt.Frame()
	secondFrame := time.Since(start)
	t.Logf("second frame: %v", secondFrame)
	if secondFrame > 3*firstFrame+200*time.Millisecond {
		t.Errorf("second frame %v is much slower than the first %v; is the tree re-parsed every frame?",
			secondFrame, firstFrame)
	}

	// Filtering the tree is a per-keystroke path.
	start = time.Now()
	a.setFilter("请求05")
	tt.Frame()
	filterTook := time.Since(start)
	t.Logf("filter to 请求05: %v", filterTook)
	if filterTook > largeSearchBudget {
		t.Errorf("filtering %d rows took %v, budget %v", n, filterTook, largeSearchBudget)
	}
	if a.filter != "请求05" {
		t.Fatal("filter was cleared by the frame")
	}
}

// TestFormatLargeJSON pins the response formatter: 1 MB of nested JSON must
// format in one pass, keep every key, and not be re-done on the next frame.
func TestFormatLargeJSON(t *testing.T) {
	raw := buildLargeJSON(1 << 20)
	if len(raw) < 1<<20 {
		t.Fatalf("built %d bytes, want at least 1 MB", len(raw))
	}
	start := time.Now()
	out, err := formatJSON(raw)
	if err != nil {
		t.Fatalf("format: %v", err)
	}
	took := time.Since(start)
	t.Logf("format %d bytes: %v", len(raw), took)
	if took > largeFormatBudget {
		t.Errorf("formatting %d bytes took %v, budget %v", len(raw), took, largeFormatBudget)
	}
	if len(out) < len(raw) {
		t.Errorf("formatted output shrank from %d to %d bytes", len(raw), len(out))
	}
	// Indented output must still parse back to the same document.
	var back any
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatalf("formatted output is not valid JSON: %v", err)
	}
}

// buildLargeJSON makes a JSON array of objects until it passes size bytes.
func buildLargeJSON(size int) string {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; b.Len() < size; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"item-%d","tags":["a","b","c"],"nested":{"ok":true,"n":%d}}`, i, i, i)
	}
	b.WriteString("]")
	return b.String()
}

// TestManyTabsStayResponsive covers the 30-tab case: opening thirty requests
// keeps one editor per tab alive, so a frame must not re-parse every request.
func TestManyTabsStayResponsive(t *testing.T) {
	if testing.Short() {
		t.Skip("large collection build skipped in -short")
	}
	dir := buildLargeCollection(t, 300)
	col, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{col})
	for i, r := range allRequests(col) {
		if i >= 30 {
			break
		}
		a.openRequest(r)
	}
	if len(a.tabs) != 30 {
		t.Fatalf("opened %d tabs, want 30", len(a.tabs))
	}
	tt := ui.NewTester(a.view, 1120, 760)
	start := time.Now()
	tt.Frame()
	first := time.Since(start)
	t.Logf("first frame with 30 tabs: %v", first)
	if first > largeFrameBudget {
		t.Errorf("first frame with 30 tabs took %v, budget %v", first, largeFrameBudget)
	}
	// Switching tabs is the hot path: it must stay well under a second even
	// with thirty editors alive.
	start = time.Now()
	a.active = 29
	tt.Frame()
	switchTook := time.Since(start)
	t.Logf("switch to tab 30: %v", switchTook)
	if switchTook > largeFrameBudget {
		t.Errorf("switching to the 30th tab took %v, budget %v", switchTook, largeFrameBudget)
	}
}

// BenchmarkLoadCollection measures the decoder on a realistic collection.
func BenchmarkLoadCollection(b *testing.B) {
	dir := buildLargeCollection(b, 500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := loadCollection(dir); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkTreeFrame measures one frame of the tree with 500 rows, which is the
// cost a user feels while scrolling.
func BenchmarkTreeFrame(b *testing.B) {
	dir := buildLargeCollection(b, 500)
	col, err := loadCollection(dir)
	if err != nil {
		b.Fatal(err)
	}
	a := newApp([]*collection{col})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

// BenchmarkFormatJSON1MB is the on-demand "格式化" action.
func BenchmarkFormatJSON1MB(b *testing.B) {
	raw := buildLargeJSON(1 << 20)
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := formatJSON(raw); err != nil {
			b.Fatal(err)
		}
	}
}
