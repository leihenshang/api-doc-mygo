package main

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
)

// findMatches returns byte ranges of query in text. Invalid regex simply has
// no matches; the UI reports 0 instead of failing the dialog.
func findMatches(text, query string, caseSensitive, regex bool) [][2]int {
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
		hay, needle = strings.ToLower(hay), strings.ToLower(needle)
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

func (a *app) responseSearchText() string {
	t := a.activeTab()
	if t == nil || t.Res == nil {
		return ""
	}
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
		a.findIndex = 0
		return
	}
	a.findIndex = (a.findIndex + delta + count) % count
}

// highlightRanges turns plain text into spans, marking every match and the
// current one more strongly. It is used only for non-JSON/XML bodies.
func highlightRanges(text string, ranges [][2]int, current int, accent, base ui.Color) []ui.Span {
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
		out = append(out, ui.Span{Text: text[r[0]:r[1]], Background: color, Color: base})
		pos = r[1]
	}
	if pos < len(text) {
		out = append(out, ui.Span{Text: text[pos:]})
	}
	return out
}
