package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The URL editor must tokenize {{var}} as TokenVariable while leaving the
// rest as plain text, so mygo's theme paints only the variable inline.
func TestURLVariableTokenizer(t *testing.T) {
	line := "{{host}}/api/users?token={{ token }}"
	tokens, state := urlVarLanguage.Tokenizer.Tokenize(line, 0, nil)
	if state != 0 {
		t.Errorf("state = %d, want 0", state)
	}
	matches := varPattern.FindAllStringIndex(line, -1)
	if len(matches) != 2 {
		t.Fatalf("test line has %d vars", len(matches))
	}
	var ends []int
	for _, tok := range tokens {
		if tok.Kind == editor.TokenVariable {
			ends = append(ends, tok.End)
		}
	}
	if len(ends) != len(matches) {
		t.Fatalf("variable tokens = %v, want ends %v", ends, matches)
	}
	for i, m := range matches {
		if ends[i] != m[1] {
			t.Errorf("token %d ends at %d, want %d", i, ends[i], m[1])
		}
	}
}

// Typing in the buffer updates the request draft; changing Request.URL from
// outside (load, save-as, tests) resets the buffer instead.
func TestURLHighlightSync(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	tb := &tab{Req: r.Clone(), Seq: 1}
	h := newURLHighlight(tb.Req.URL)
	tb.URLHL = h

	h.state.Buffer.Set("{{host}}/typed")
	if !h.sync(tb) {
		t.Fatal("typing should be reported as a change")
	}
	if tb.Req.URL != "{{host}}/typed" || !tb.Dirty {
		t.Errorf("URL = %q dirty=%v", tb.Req.URL, tb.Dirty)
	}

	tb.Req.URL = "http://example.com/external"
	if !h.sync(tb) {
		t.Fatal("external URL change should be reported")
	}
	if got := h.state.Buffer.String(); got != "http://example.com/external" {
		t.Errorf("buffer = %q after external change", got)
	}
}

// Defined and undefined variables both get a background range; defined ones
// use the accent color, undefined ones danger. This test checks the ranges
// line up with the URL's {{var}} spans.
func TestURLHighlightBackgrounds(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	if tb.URLHL == nil {
		t.Fatal("URL editor state was not created")
	}
	matches := varPattern.FindAllStringIndex(tb.Req.URL, -1)
	bgs := tb.URLHL.state.TextBackgrounds
	if len(bgs) != len(matches) {
		t.Fatalf("backgrounds = %d, vars = %d in %q", len(bgs), len(matches), tb.Req.URL)
	}
	for i, m := range matches {
		if bgs[i].Start != m[0] || bgs[i].End != m[1] {
			t.Errorf("background %d = %+v, want %v", i, bgs[i], m)
		}
	}
}

// Enter in the URL editor publishes the draft and sends, like the original
// text input's Submitted event.
func TestURLHighlightEnterSends(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	h := tb.URLHL
	h.state.Buffer.Set("{{host}}/echo?from=hl")
	if !h.state.OnInput(editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter should be consumed by the URL field")
	}
	if tb.Req.URL != "{{host}}/echo?from=hl" {
		t.Errorf("URL not synced before send: %q", tb.Req.URL)
	}
	if tb.Res == nil {
		t.Error("Enter should trigger a send")
	}
}

// Hovering a {{var}} shows its resolved value and source; moving off the
// token clears the hover so mygo dismisses the card.
func TestURLVariableHover(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	src := tb.Req.URL
	inside := strings.Index(src, "host")
	if inside < 0 {
		t.Fatalf("URL has no host variable: %q", src)
	}
	info, ok := a.urlVarAt(tb, src, inside)
	if !ok || info.Name != "host" || !info.OK {
		t.Fatalf("var info = %+v ok=%v", info, ok)
	}

	tb.URLHL.state.OnHover(editor.HoverRequest{Offset: inside})
	want := Tf("来自 %s：%s", info.Source, info.Value)
	if tb.URLHL.hoverText != want {
		t.Errorf("hover text = %q, want %q", tb.URLHL.hoverText, want)
	}

	outside := strings.Index(src, "/echo")
	if outside < 0 {
		t.Fatalf("URL has no text outside variables: %q", src)
	}
	if _, ok := a.urlVarAt(tb, src, outside); ok {
		t.Errorf("offset %d outside variable should not match", outside)
	}
	tb.URLHL.state.OnHover(editor.HoverRequest{Offset: outside})
	if tb.URLHL.hoverText != "" {
		t.Errorf("hover should be cleared, got %q", tb.URLHL.hoverText)
	}
}

// An undefined variable still shows a useful hover instead of an empty card.
func TestURLVariableHoverUndefined(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	tb.Req.URL = "{{missingForHover}}"
	tt.Frame()
	tb.URLHL.state.OnHover(editor.HoverRequest{Offset: 3})
	if tb.URLHL.hoverText != "未匹配到变量" {
		t.Errorf("undefined hover = %q", tb.URLHL.hoverText)
	}
}

// A request variable resolves in the hover and names its scope, so an
// overlapping variable shows where the effective value came from.
func TestURLVariableHoverShowsRequestSource(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	tb.Req.URL = "{{onlyInRequest}}"
	tb.Req.Vars = []KV{{Name: "onlyInRequest", Value: "from-request", Enabled: true}}
	tt.Frame()
	info, ok := a.urlVarAt(tb, tb.Req.URL, 3)
	if !ok || !info.OK || info.Source != "请求变量" {
		t.Fatalf("request variable should resolve in hover: %+v ok=%v", info, ok)
	}
	tb.URLHL.state.OnHover(editor.HoverRequest{Offset: 3})
	if want := Tf("来自 %s：%s", info.Source, info.Value); tb.URLHL.hoverText != want {
		t.Errorf("hover = %q, want %q", tb.URLHL.hoverText, want)
	}
	// The token must not be flagged invalid once a non-env scope defines it.
	tokens, _ := a.urlVarLanguageFor(tb).Tokenizer.Tokenize(tb.Req.URL, 0, nil)
	if len(tokens) == 0 || tokens[0].Kind != editor.TokenVariable {
		t.Errorf("request variable token kinds = %+v", tokens)
	}
}

// The narrowest scope wins and the hover names it, even when the same name
// exists in the environment and in the collection's globals.
func TestURLVariableHoverShowsWinningScope(t *testing.T) {
	c := testDiskCollection(t)
	c.Globals = []KV{{Name: "region", Value: "global-cn", Enabled: true}}
	env := &environment{Name: "dev", Vars: []KV{{Name: "region", Value: "env-us", Enabled: true}}}
	c.Envs["dev"], c.EnvOrder = env, []string{"dev"}
	a := newApp([]*collection{c})
	a.envNames[c.Name] = "dev"
	r := &Request{ID: "r.yml", Name: "r", URL: "{{region}}", Method: "GET", Kind: "http"}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()

	info, _ := a.urlVarAt(tb, tb.Req.URL, 3)
	if info.Value != "env-us" || info.Source != "环境 dev" {
		t.Fatalf("env should win over global: %+v", info)
	}
	env.Vars = nil
	info, _ = a.urlVarAt(tb, tb.Req.URL, 3)
	if info.Value != "global-cn" || info.Source != "全局变量" {
		t.Fatalf("global should win when env drops the name: %+v", info)
	}
	tb.Req.Vars = []KV{{Name: "region", Value: "request-eu", Enabled: true}}
	info, _ = a.urlVarAt(tb, tb.Req.URL, 3)
	if info.Value != "request-eu" || info.Source != "请求变量" {
		t.Fatalf("request variable should win over all: %+v", info)
	}
}

// The command palette toggle keeps the plain input available for comparison.
func TestViewToggleURLHighlight(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	a.paletteOpen.Set(true)
	a.paletteQuery = "变量高亮"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.urlHighlight {
		t.Error("toggle should turn highlighting off")
	}
	a.paletteOpen.Set(true)
	a.paletteQuery = "变量高亮"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.urlHighlight {
		t.Error("toggle should turn highlighting back on")
	}
}

// Missing environment variables are TokenInvalid, which the URL theme paints
// danger red; variables the selected environment defines stay TokenVariable.
func TestURLVariableTokensMarkMissingAsInvalid(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	line := "{{host}}/{{missingForToken}}"
	tokens, _ := a.urlVarLanguageFor(tb).Tokenizer.Tokenize(line, 0, nil)
	want := []struct {
		text string
		kind editor.TokenKind
	}{
		{"{{host}}", editor.TokenVariable},
		{"/", editor.TokenText},
		{"{{missingForToken}}", editor.TokenInvalid},
	}
	pos := 0
	for i, w := range want {
		if i >= len(tokens) {
			t.Fatalf("tokens = %+v, missing %q", tokens, w.text)
		}
		end := pos + len(w.text)
		if tokens[i].End != end || tokens[i].Kind != w.kind {
			t.Errorf("token %d = %+v, want end=%d kind=%d", i, tokens[i], end, w.kind)
		}
		pos = end
	}
}
