// Package jsonview formats JSON response bodies and builds theme-aware spans.
package jsonview

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Kind is the lexical class of a JSON token. Colors are resolved at draw
// time from the theme, so the same parsed body renders in light and dark.
type Kind uint8

const (
	Plain Kind = iota
	Key
	String
	Number
	Literal
	Punct
)

// Token is one run of same-colored text in the formatted body.
type Token struct {
	Text string
	Kind Kind
}

// Doc is a response body formatted once. The formatted text is what a large
// body actually costs until a flat view or the find bar asks for colors: the
// tokens and the two span lists are built on first use, and each theme's list
// only when that theme is shown. The tree view never asks for either, and it is
// the default for JSON.
type Doc struct {
	Body string
	Text string // the formatted body, for search
	// OK tells that Body parsed as JSON; a body that did not is drawn as plain
	// text, and asking it for tokens or spans gives none.
	OK    bool
	Depth int

	tokens      []Token
	light, dark []ui.Span
}

// Tokens returns the body's tokens, splitting the formatted text on first use.
func (d *Doc) Tokens() []Token {
	if d.tokens == nil && d.OK {
		d.tokens = tokenizeJSON(d.Text)
	}
	return d.tokens
}

// Spans returns the drawable spans for the theme, making that theme's list on
// first use. The other theme is not built until something asks for it, which
// halves the cost of viewing a body in one theme.
func (d *Doc) Spans(dark bool) []ui.Span {
	if !d.OK {
		return nil
	}
	if dark {
		if d.dark == nil {
			d.dark = spans(d.Tokens(), true)
		}
		return d.dark
	}
	if d.light == nil {
		d.light = spans(d.Tokens(), false)
	}
	return d.light
}

// Parse formats a JSON object or array with two spaces and builds its spans.
// ok is false for non-JSON bodies, which the caller draws as plain text.
func Parse(body string) (*Doc, bool) {
	return ParseDepth(body, 0)
}

// ParseDepth formats JSON and collapses containers deeper than depth. depth 0
// keeps every level; depth 1/2/3 replaces deeper objects and arrays with
// {…}/[…], which keeps very large responses cheap to draw.
func ParseDepth(body string, depth int) (*Doc, bool) {
	var v any
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') || json.Unmarshal([]byte(trimmed), &v) != nil {
		return &Doc{Body: body, Depth: depth}, false
	}
	return &Doc{Body: body, Text: pretty(v, 0, depth), Depth: depth, OK: true}, true
}

func pretty(v any, level, max int) string {
	if max > 0 && level >= max {
		switch v.(type) {
		case map[string]any:
			return "{…}"
		case []any:
			return "[…]"
		}
	}
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return "{}"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteString("{\n")
		for i, k := range keys {
			b.WriteString(strings.Repeat("  ", level+1))
			b.WriteString(quote(k))
			b.WriteString(": ")
			b.WriteString(pretty(x[k], level+1, max))
			if i < len(keys)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", level))
		b.WriteByte('}')
		return b.String()
	case []any:
		if len(x) == 0 {
			return "[]"
		}
		var b strings.Builder
		b.WriteString("[\n")
		for i, item := range x {
			b.WriteString(strings.Repeat("  ", level+1))
			b.WriteString(pretty(item, level+1, max))
			if i < len(x)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", level))
		b.WriteByte(']')
		return b.String()
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// parseJSONBody indents a JSON object or array with two spaces and splits it
// into tokens. Anything else (text, XML, half-written JSON) returns false so
// the view keeps showing the body unchanged.
func parseJSONBody(body string) ([]Token, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return nil, false
	}
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(trimmed), "", "  "); err != nil {
		return nil, false
	}
	return tokenizeJSON(out.String()), true
}

// tokenizeJSON splits formatted JSON into keys, strings, numbers, literals
// and punctuation. Whitespace stays in plain runs so joining every token's
// text gives the formatted body back byte for byte.
func tokenizeJSON(src string) []Token {
	tokens := make([]Token, 0, 32)
	push := func(text string, kind Kind) {
		if text == "" {
			return
		}
		if n := len(tokens); n > 0 && tokens[n-1].Kind == kind {
			tokens[n-1].Text += text
			return
		}
		tokens = append(tokens, Token{Text: text, Kind: kind})
	}
	for i := 0; i < len(src); {
		switch b := src[i]; {
		case b == '"':
			end, kind := readJSONString(src, i)
			push(src[i:end], kind)
			i = end
		case b == '-' || (b >= '0' && b <= '9'):
			end := i + 1
			for end < len(src) && strings.IndexByte("0123456789.eE+-", src[end]) >= 0 {
				end++
			}
			push(src[i:end], Number)
			i = end
		case b == 't' || b == 'f' || b == 'n':
			end := i + 1
			for end < len(src) && src[end] >= 'a' && src[end] <= 'z' {
				end++
			}
			push(src[i:end], Literal)
			i = end
		case strings.IndexByte("{}[],:", b) >= 0:
			push(src[i:i+1], Punct)
			i++
		default:
			end := i + 1
			for end < len(src) && strings.IndexByte("\"{}[],:-0123456789tfn", src[end]) < 0 {
				end++
			}
			push(src[i:end], Plain)
			i = end
		}
	}
	return tokens
}

// readJSONString returns the end of the string literal starting at start and
// whether it is a key: a string followed by a colon is a key, not a value.
func readJSONString(src string, start int) (end int, kind Kind) {
	end = start + 1
	for end < len(src) {
		if src[end] == '\\' {
			end += 2
			continue
		}
		if src[end] == '"' {
			end++
			break
		}
		end++
	}
	next := end
	for next < len(src) && (src[next] == ' ' || src[next] == '\t') {
		next++
	}
	kind = String
	if next < len(src) && src[next] == ':' {
		kind = Key
	}
	return end, kind
}

// spans turns tokens into spans; whitespace keeps the text's own color.
func spans(tokens []Token, dark bool) []ui.Span {
	out := make([]ui.Span, 0, len(tokens))
	for _, tok := range tokens {
		span := ui.Span{Text: tok.Text}
		if tok.Kind != Plain {
			span.Style = style.TextColor(tint(tok.Kind, dark))
		}
		out = append(out, span)
	}
	return out
}

// Color returns the draw color of a token kind for the given theme, so a
// caller that builds its own rows (a collapsible tree) stays in step with the
// flat renderer.
func Color(kind Kind, dark bool) style.Color { return tint(kind, dark) }

// tint maps a token kind to its color, paired for light and dark themes.
func tint(kind Kind, dark bool) style.Color {
	if dark {
		switch kind {
		case Key:
			return style.RGB(0x36, 0xad, 0x6a)
		case String:
			return style.RGB(0xf2, 0xc9, 0x7d)
		case Number:
			return style.RGB(0x8e, 0xc5, 0xff)
		case Literal:
			return style.RGB(0xf2, 0xc9, 0x7d)
		case Punct:
			return style.RGB(0x9a, 0xa0, 0xa6)
		}
		return style.Color{}
	}
	switch kind {
	case Key:
		return style.RGB(0x18, 0xa0, 0x58)
	case String:
		return style.RGB(0xd4, 0x6b, 0x08)
	case Number:
		return style.RGB(0x05, 0x50, 0xae)
	case Literal:
		return style.RGB(0xb2, 0x6a, 0x00)
	case Punct:
		return style.RGB(0x8a, 0x91, 0x99)
	}
	return style.Color{}
}
