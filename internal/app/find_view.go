package app

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// findViewLine is one line of the flat response as the find view draws it:
// either styled spans (JSON/XML syntax coloring) or plain text.
type findViewLine struct {
	text  string
	spans []ui.Span
}

// findViewRow wraps a line with its index, which ui.List keys rows by.
type findViewRow struct {
	idx  int
	line findViewLine
}

// Equal tells ui.List whether a row under the same index changed its line.
// The line's spans are a slice of ui.Span, which carries a style.Attr that
// can't be compared with ==, so the framework would otherwise fall back to
// reflect.DeepEqual for every visible row; comparing the text first (which
// settles most rows) and walking the spans by their fields keeps the check
// cheap.
func (r findViewRow) Equal(o findViewRow) bool {
	if r.idx != o.idx || r.line.text != o.line.text || len(r.line.spans) != len(o.line.spans) {
		return false
	}
	for i := range r.line.spans {
		a, b := r.line.spans[i], o.line.spans[i]
		if a.Text != b.Text || a.ObjectWidth != b.ObjectWidth || a.ObjectHeight != b.ObjectHeight ||
			a.ObjectDescent != b.ObjectDescent || a.Box != b.Box || !reflect.DeepEqual(a.Style, b.Style) {
			return false
		}
	}
	return true
}

// findViewCache is the line-split projection of a flat body while the find
// bar is active. Lines are split once per body/theme; only rows in view are
// built. When the body is not JSON or XML, the lines are plain text.
type findViewCache struct {
	src    string
	dark   bool
	styled bool // spans were supplied, so lines carry syntax spans
	lines  []findViewLine
	starts []int // byte offset of each line start in src
}

func buildFindViewLines(text string, spans []ui.Span) ([]findViewLine, []int) {
	var starts []int
	pos := 0
	for {
		starts = append(starts, pos)
		i := strings.IndexByte(text[pos:], '\n')
		if i < 0 {
			break
		}
		pos += i + 1
	}
	lines := make([]findViewLine, len(starts))
	for i, start := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1] - 1
		}
		lines[i].text = text[start:end]
	}
	if spans == nil {
		return lines, starts
	}
	line := 0
	for _, sp := range spans {
		t := sp.Text
		for len(t) > 0 && line < len(lines) {
			nl := strings.IndexByte(t, '\n')
			if nl < 0 {
				c := sp
				c.Text = t
				lines[line].spans = append(lines[line].spans, c)
				break
			}
			if nl > 0 {
				c := sp
				c.Text = t[:nl]
				lines[line].spans = append(lines[line].spans, c)
			}
			line++
			t = t[nl+1:]
		}
	}
	return lines, starts
}

// findViewFor returns the cached line projection for text, rebuilding it only
// when the body or the theme changed.
func (t *tab) findViewFor(text string, dark bool, spans []ui.Span) *findViewCache {
	styled := spans != nil
	if t.findView != nil && t.findView.src == text && t.findView.dark == dark && t.findView.styled == styled {
		return t.findView
	}
	lines, starts := buildFindViewLines(text, spans)
	t.findView = &findViewCache{src: text, dark: dark, styled: styled, lines: lines, starts: starts}
	t.findList = nil
	t.findScrollKey = ""
	return t.findView
}

// lineForOffset maps a byte offset into the source text to its line index.
func lineForOffset(starts []int, off int) int {
	i := sort.Search(len(starts), func(i int) bool { return starts[i] > off }) - 1
	if i < 0 {
		return 0
	}
	if i >= len(starts) {
		return len(starts) - 1
	}
	return i
}

// findVirtualView draws the flat body as a virtualized line list while the
// find bar is open. The current match is marked on its own line and the list
// scrolls to it, so 上一处/下一处 visibly move through the body. Styled lines
// (JSON/XML) keep their syntax colors; plain bodies are highlighted per range.
func (a *app) findVirtualView(tab *tab, text string, dark bool, spans []ui.Span, matches [][2]int, current int, styled bool) {
	cache := tab.findViewFor(text, dark, spans)
	lines := cache.lines
	if len(lines) == 0 {
		return
	}
	lineOfMatch := make([]int, len(matches))
	localMatch := make([][2]int, len(matches))
	byLine := map[int][]int{}
	for mi, m := range matches {
		li := lineForOffset(cache.starts, m[0])
		lineOfMatch[mi] = li
		start := cache.starts[li]
		localMatch[mi] = [2]int{m[0] - start, m[1] - start}
		byLine[li] = append(byLine[li], mi)
	}
	if current < 0 || current >= len(matches) {
		current = -1
	}
	if current >= 0 {
		key := findScrollKey(a.findText, current)
		if tab.findScrollKey != key {
			tab.findScrollKey = key
			if tab.findList != nil {
				tab.findList.ScrollTo(lineOfMatch[current], s.Center)
			}
		}
	}
	rows := make([]findViewRow, len(lines))
	for i := range lines {
		rows[i] = findViewRow{idx: i, line: lines[i]}
	}
	list := ui.List(rows, func(r findViewRow) int { return r.idx }, func(r findViewRow, _ ui.ListRow) {
		i := r.idx
		line := r.line
		idxs := byLine[i]
		curLocal := -1
		local := make([][2]int, 0, len(idxs))
		for _, mi := range idxs {
			local = append(local, localMatch[mi])
			if mi == current {
				curLocal = len(local) - 1
			}
		}
		if styled {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				ui.Spans(markSpanRanges(line.spans, local, curLocal, s.Palette.Accent)).
					Style(s.Font("monospace"), s.FontSize(12)).Selectable()
			})
			return
		}
		if len(local) > 0 {
			ui.Spans(highlightRanges(line.text, local, curLocal, s.Palette.Accent, s.Palette.Text)).
				Style(s.Font("monospace"), s.FontSize(12)).Selectable()
			return
		}
		ui.Text(line.text).Style(s.Font("monospace"), s.FontSize(12)).Selectable()
	})
	list.Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Background(s.Palette.Background), s.Radius(8))
	tab.findList = list
}

// findScrollKey identifies the hit the list last scrolled to: a new query or
// another hit moves the visible window, scrolling by hand does not.
func findScrollKey(query string, index int) string {
	return fmt.Sprintf("%s|%d", query, index)
}

// markSpanRanges paints the matched ranges over styled spans, splitting a
// span where a range starts or ends. The current match gets the stronger
// highlight; the others a faint one, as the plain-text path draws them.
func markSpanRanges(spans []ui.Span, ranges [][2]int, current int, accent s.Color) []ui.Span {
	if len(ranges) == 0 || len(spans) == 0 {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+len(ranges))
	ri, off := 0, 0
	for _, sp := range spans {
		text, pos := sp.Text, off
		off += len(text)
		for len(text) > 0 {
			for ri < len(ranges) && ranges[ri][1] <= pos {
				ri++
			}
			if ri >= len(ranges) {
				c := sp
				c.Text = text
				c.Style = s.Of(c.Style, s.Background(s.Transparent))
				out = append(out, c)
				break
			}
			r := ranges[ri]
			if r[0] >= off {
				c := sp
				c.Text = text
				c.Style = s.Of(c.Style, s.Background(s.Transparent))
				out = append(out, c)
				break
			}
			start, end := max(r[0], pos), min(r[1], off)
			if start > pos {
				c := sp
				c.Text = text[:start-pos]
				c.Style = s.Of(c.Style, s.Background(s.Transparent))
				out = append(out, c)
			}
			bg := accent.Alpha(0.22)
			if ri == current {
				bg = accent.Alpha(0.42)
			}
			c := sp
			c.Text = text[start-pos : end-pos]
			c.Style = s.Of(c.Style, s.Background(bg))
			out = append(out, c)
			text, pos = text[end-pos:], end
			if end >= r[1] {
				ri++
			}
		}
	}
	return out
}
