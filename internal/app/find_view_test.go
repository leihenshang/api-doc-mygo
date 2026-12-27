package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A large JSON body with the find dialog open must not lay out tens of
// thousands of syntax spans in one RichText: only the lines in view are
// built, each keystroke stays cheap and the matches are still found and
// highlighted.
func TestFindVirtualViewLargeBodyStaysResponsive(t *testing.T) {
	if testing.Short() {
		t.Skip("large body skipped in -short")
	}
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	var b strings.Builder
	b.WriteString(`{"data":[`)
	for b.Len() < 400<<10 {
		b.WriteString(`{"id":123,"name":"用户名称","tags":["x","y"]},`)
	}
	b.WriteString(`{}]}`)
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api", Body: b.String(), ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	start := time.Now()
	a.setFindOpen(true)
	a.setFindText("name")
	tt.Frame()
	first := time.Since(start)
	if first > 3*time.Second {
		t.Fatalf("first find frame took %v; the body is not virtualized", first)
	}
	if !tt.HasText(`"name": "用户名称"`) {
		t.Errorf("matched line not rendered: %q", tt.Texts()[:min(20, len(tt.Texts()))])
	}
	if tab.findView == nil || len(tab.findView.lines) < 1000 {
		t.Fatalf("find view cache missing or not split into lines: %+v", tab.findView)
	}
	start = time.Now()
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if avg := time.Since(start) / 5; avg > 200*time.Millisecond {
		t.Errorf("steady find frame %v; want < 200ms", avg)
	}

	// Typing the rest of the query and stepping through matches stays fast and
	// moves the visible window to the current match line.
	for _, q := range []string{"na", "nam", "name"} {
		start = time.Now()
		a.setFindText(q)
		tt.Frame()
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("typing %q frame took %v", q, d)
		}
	}
	start = time.Now()
	a.setFindIndex(400)
	tt.Frame()
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("next match frame took %v", d)
	}
	if !tt.HasText(`"name": "用户名称"`) {
		t.Error("a match line in view should stay rendered after scrolling")
	}
}

// The inline find bar opens from the magnifier and from Ctrl/Cmd+F, focuses
// the search field, and stepping through hits scrolls the virtual view to the
// matched line and highlights the matched range.
func TestInFindBarOpensAndNavigates(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	var b strings.Builder
	b.WriteString("{\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, `  "k%03d": "hit-%03d"`, i, i)
		if i < 199 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://x/api", Body: b.String(), ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if err := tt.Click("查找响应"); err != nil {
		t.Fatalf("click find: %v", err)
	}
	tt.Frame()
	if !a.findOpen || !tt.Focused("查找内容") {
		t.Fatalf("inline find bar not open/focused: open=%v focused=%v", a.findOpen, tt.Focused("查找内容"))
	}
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "查找响应") && tt.Focused("关闭对话框") {
		t.Fatal("find should be inline, not a modal")
	}

	tt.Type("hit-")
	tt.Frame()
	if a.findIndex != 0 {
		t.Fatalf("initial index = %d", a.findIndex)
	}
	if err := tt.Click("查找下一处"); err != nil {
		t.Fatalf("next: %v", err)
	}
	tt.Frame()
	if a.findIndex != 1 {
		t.Fatalf("next index = %d, want 1", a.findIndex)
	}

	// Jumping to a distant hit scrolls the virtual list to its line.
	a.setFindIndex(150)
	tt.Frame()
	first, last := tab.findList.Visible()
	if 150 < first || 150 > last {
		t.Errorf("hit line 150 not in view %d..%d", first, last)
	}
	if !tt.HasText("hit-150") {
		t.Errorf("matched line not rendered: %q", tt.Texts())
	}

	// Escape in the field closes the inline bar.
	tt.Click("查找内容")
	if err := tt.Click("查找内容"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.findOpen {
		t.Error("Escape did not close the inline find bar")
	}
}

// Ctrl/Cmd+F opens the same inline bar and focuses the search field.
func TestFindModFIsInlineAndFocused(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	a.activeTab().Res = &result{Status: 200, StatusText: "OK", Body: "{\"code\":0}", ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.findOpen || !tt.Focused("查找内容") {
		t.Fatalf("Cmd+F: open=%v focused=%v", a.findOpen, tt.Focused("查找内容"))
	}
}

// Plain (non-JSON) large bodies use the same virtualized find view and still
// mark every match on a line.
func TestFindVirtualViewPlainBody(t *testing.T) {
	if testing.Short() {
		t.Skip("large body skipped in -short")
	}
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	lines := make([]string, 0, 5000)
	for i := 0; i < 5000; i++ {
		lines = append(lines, "line payload value 12345")
	}
	body := strings.Join(lines, "\n")
	tab.setRaw(true)
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api", Body: body, ContentType: "text/plain"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	start := time.Now()
	a.setFindOpen(true)
	a.setFindText("payload")
	tt.Frame()
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("plain find frame took %v", d)
	}
	if !tt.HasText("line payload value 12345") {
		t.Errorf("plain line missing: %q", tt.Texts()[:min(20, len(tt.Texts()))])
	}
	if tab.findView == nil || len(tab.findView.lines) != 5000 {
		t.Fatalf("plain find view lines = %+v", tab.findView)
	}
}

// The response search reuses its text and match run while the inputs are the
// same: one keystroke asks for the matches from the pane, the count binding
// and the jump to the hit, and only the first may pay for lower-casing and
// scanning the body.
func TestFindMatchesCachedAcrossCalls(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.setRaw(true)
	tab.Res = &result{Status: 200, Body: "Alpha alpha ALPHA", ContentType: "text/plain"}
	a.findText = "alpha"
	first := a.findMatchesNow()
	if len(first) != 3 {
		t.Fatalf("case-insensitive matches = %d, want 3", len(first))
	}
	second := a.findMatchesNow()
	if len(second) != 3 || &second[0] != &first[0] {
		t.Fatal("unchanged search should reuse the cached matches")
	}
	if got := testing.AllocsPerRun(50, func() { a.findMatchesNow() }); got != 0 {
		t.Errorf("cached find allocates %.1f times per call, want 0", got)
	}

	// A different query, option, scope or result misses the cache.
	a.findText = "ALPHA"
	if got := a.findMatchesNow(); len(got) != 3 || &got[0] == &first[0] {
		t.Errorf("new query did not recompute: %d matches", len(got))
	}
	a.findText = "alpha"
	a.findCase.Set(true)
	if got := a.findMatchesNow(); len(got) != 1 {
		t.Errorf("case-sensitive matches = %d, want 1", len(got))
	}
	a.findCase.Set(false)
	tab.Res.Headers = []KV{{Name: "X-Tag", Value: "alpha-header"}}
	a.findScope.Set(findScopeAll)
	if got := a.findMatchesNow(); len(got) != 4 {
		t.Errorf("all-scope matches = %d, want 4 (3 in the body, 1 in the headers)", len(got))
	}
	tab.Res = &result{Status: 200, Body: "nothing here", ContentType: "text/plain"}
	if got := a.findMatchesNow(); len(got) != 0 {
		t.Errorf("a new response reused the old matches: %d", len(got))
	}
}
