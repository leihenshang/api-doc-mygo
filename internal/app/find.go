package app

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// findMatches returns byte ranges of query in text. Invalid regex simply has
// no matches; the UI reports 0 instead of failing the dialog.
func findMatches(text, query string, caseSensitive, regex bool) [][2]int {
	return findMatchesLower(text, "", query, caseSensitive, regex)
}

// findMatchesLower is findMatches with the caller's lower-case copy of text
// for the case-insensitive literal path, which otherwise lowercases the whole
// haystack on every call. lower is ignored when empty or when the options do
// not need it.
func findMatchesLower(text, lower, query string, caseSensitive, regex bool) [][2]int {
	if query == "" {
		return nil
	}
	if regex {
		expr := query
		if !caseSensitive {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil
		}
		raw := re.FindAllStringIndex(text, 1000)
		out := make([][2]int, 0, len(raw))
		for _, r := range raw {
			out = append(out, [2]int{r[0], r[1]})
		}
		return out
	}
	hay, needle := text, query
	if !caseSensitive {
		if lower == "" {
			lower = strings.ToLower(text)
		}
		hay, needle = lower, strings.ToLower(needle)
	}
	var out [][2]int
	for start := 0; start <= len(hay)-len(needle); {
		i := strings.Index(hay[start:], needle)
		if i < 0 {
			break
		}
		i += start
		out = append(out, [2]int{i, i + len(needle)})
		if len(out) >= 1000 {
			break
		}
		start = i + len(needle)
	}
	return out
}

// findTextCache is the response search text of one tab while its source is
// unchanged. Every part of the key shapes responseSearchText: a new result,
// the 原文 switch, the scope and the JSON tree's parse depth; the combined
// "all" scope would otherwise copy the whole body on each read.
type findTextCache struct {
	res   *result
	body  string
	raw   bool
	scope string
	depth int
	text  string
	valid bool
}

// findMatchCache is the last match run for a tab's response search: the text,
// its lower-case copy (the literal case-insensitive path lowercases the whole
// haystack), the query and its options, and the ranges found.
type findMatchCache struct {
	text     string
	lower    string
	query    string
	caseSens bool
	regex    bool
	matches  [][2]int
	valid    bool
}

// findTextFor is responseSearchTextFor cached on the tab. The pane rebuild,
// the count binding and the jump to the hit all ask for the same search in one
// keystroke.
func (a *app) findTextFor(t *tab, scope string) string {
	if t == nil || t.Res == nil {
		return ""
	}
	c := &t.findTextC
	if c.valid && c.res == t.Res && c.body == t.Res.Body && c.raw == t.Raw && c.scope == scope && c.depth == t.jsonTree.depth {
		return c.text
	}
	text := a.responseSearchTextFor(t, scope)
	*c = findTextCache{res: t.Res, body: t.Res.Body, raw: t.Raw, scope: scope, depth: t.jsonTree.depth, text: text, valid: true}
	return text
}

// findMatchesNow returns the current find bar's matches for the active tab,
// reusing the text and the match run while the inputs are unchanged. Both are
// keyed per tab on the main thread, so a different tab, result, scope, raw
// switch or query misses the cache.
func (a *app) findMatchesNow() [][2]int {
	t := a.activeTab()
	if t == nil || t.Res == nil {
		return nil
	}
	text := a.findTextFor(t, a.findScopeKey())
	query := a.findText
	caseSens, regex := a.findCase.Peek(), a.findRegex.Peek()
	c := &t.findMatchC
	if c.valid && c.text == text && c.query == query && c.caseSens == caseSens && c.regex == regex {
		return c.matches
	}
	lower := c.lower
	if c.text != text {
		lower = ""
	}
	if !regex && !caseSens && query != "" && lower == "" {
		lower = strings.ToLower(text)
	}
	matches := findMatchesLower(text, lower, query, caseSens, regex)
	*c = findMatchCache{text: text, lower: lower, query: query, caseSens: caseSens, regex: regex, matches: matches, valid: true}
	return matches
}

// The values a.findScope holds: what the search looks at. The zero value and
// anything unknown read as the body.
const (
	findScopeBody    = "body"
	findScopeHeaders = "headers"
	findScopeAll     = "all"
)

// findScopeKey reads the search scope, tracked as Get reads: the zero value
// and anything unknown are the body.
func (a *app) findScopeKey() string {
	if k := a.findScope.Get(); k == findScopeHeaders || k == findScopeAll {
		return k
	}
	return findScopeBody
}

// findScopeIndex is the scope as its index in the picker: 0 body, 1 headers,
// 2 all.
func (a *app) findScopeIndex() int {
	switch a.findScopeKey() {
	case findScopeHeaders:
		return 1
	case findScopeAll:
		return 2
	}
	return 0
}

// responseSearchText is what the find box searches: the body by default, the
// response headers, or both. The header part is flattened to "Name: Value"
// lines so a header name and its value are both findable.
func (a *app) responseSearchText() string {
	return a.responseSearchTextFor(a.activeTab(), a.findScopeKey())
}

// responseSearchTextFor is responseSearchText for one tab and scope, without
// the active-tab lookup, so the cache can key on the tab that asked.
func (a *app) responseSearchTextFor(t *tab, scope string) string {
	if t == nil || t.Res == nil {
		return ""
	}
	switch scope {
	case findScopeHeaders:
		return respHeaderText(t.Res)
	case findScopeAll:
		return a.responseBodyText(t) + "\n" + respHeaderText(t.Res)
	}
	return a.responseBodyText(t)
}

// respHeaderText flattens the headers (and gRPC trailers) into text.
func respHeaderText(res *result) string {
	var b strings.Builder
	for _, group := range [][]KV{res.Headers, res.RespHeaders, res.Trailers} {
		for _, kv := range group {
			b.WriteString(kv.Name)
			b.WriteString(": ")
			b.WriteString(kv.Value)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// responseBodyText is the body as it is rendered: pretty-printed JSON or XML
// when parsed, raw otherwise.
func (a *app) responseBodyText(t *tab) string {
	body := t.Res.Body
	if t.Raw {
		return body
	}
	if doc, ok := t.jsonTokens(body); ok {
		return doc.Text
	}
	if doc, ok := t.xmlTokens(body); ok {
		return doc.Text
	}
	return body
}

func (a *app) findStep(delta, count int) {
	if count <= 0 {
		a.setFindIndex(0)
		return
	}
	a.setFindIndex((a.findIndex + delta + count) % count)
}

// highlightRanges turns plain text into spans, marking every match and the
// current one more strongly. It is used only for non-JSON/XML bodies.
func highlightRanges(text string, ranges [][2]int, current int, accent, base s.Color) []ui.Span {
	if len(ranges) == 0 {
		return []ui.Span{{Text: text}}
	}
	out := make([]ui.Span, 0, len(ranges)*2+1)
	pos := 0
	for i, r := range ranges {
		if r[0] < pos || r[0] > len(text) || r[1] > len(text) {
			continue
		}
		if r[0] > pos {
			out = append(out, ui.Span{Text: text[pos:r[0]]})
		}
		color := accent.Alpha(0.22)
		if i == current {
			color = accent.Alpha(0.42)
		}
		out = append(out, ui.Span{Text: text[r[0]:r[1]], Style: s.Of(s.Background(color), s.TextColor(base))})
		pos = r[1]
	}
	if pos < len(text) {
		out = append(out, ui.Span{Text: text[pos:]})
	}
	return out
}

// lineRangeAt returns the byte range of the line that holds off. Both ends are
// exclusive of the newline, so a tint covers the line's text and not the break.
func lineRangeAt(text string, off int) (int, int) {
	if off < 0 || off > len(text) {
		return 0, 0
	}
	start := strings.LastIndexByte(text[:off], '\n') + 1
	end := strings.IndexByte(text[off:], '\n')
	if end < 0 {
		end = len(text)
	} else {
		end += off
	}
	return start, end
}

// tintLine paints the background of one line over an existing span list,
// splitting spans at the line's edges. The response body renders as syntax
// spans, so a match's line had no mark of its own — only the glyphs could be
// highlighted, and in syntax mode they were not.
func tintLine(spans []ui.Span, start, end int, bg s.Color) []ui.Span {
	if start >= end {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+2)
	pos := 0
	for _, sp := range spans {
		s0, s1 := pos, pos+len(sp.Text)
		pos = s1
		if s1 <= start || s0 >= end {
			out = append(out, sp)
			continue
		}
		if s0 < start {
			head := sp
			head.Text = sp.Text[:start-s0]
			out = append(out, head)
		}
		a, b := max(s0, start), min(s1, end)
		mid := sp
		mid.Text = sp.Text[a-s0 : b-s0]
		mid.Style = s.Of(mid.Style, s.Background(bg))
		out = append(out, mid)
		if b < s1 {
			tail := sp
			tail.Text = sp.Text[b-s0:]
			tail.Style = s.Of(tail.Style, s.Background(s.Transparent))
			out = append(out, tail)
		}
	}
	return out
}
