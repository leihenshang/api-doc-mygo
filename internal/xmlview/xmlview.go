// Package xmlview colors XML response bodies with the same theme-aware span
// pipeline as JSON. It is a tokenizer, not a validating parser: half-written
// XML still renders.
package xmlview

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Kind uint8

const (
	Text Kind = iota
	Tag
	Attr
	Value
	Punct
)

type Token struct {
	Text string
	Kind Kind
}

// Doc is an XML body kept for drawing. The text is what a large body costs
// until a flat view asks for colors: the tokens and the two span lists are made
// on first use, and each theme's list only when that theme is shown.
type Doc struct {
	Body string
	Text string
	// OK tells that Body parsed as XML; a body that did not is drawn as plain
	// text, and asking it for tokens or spans gives none.
	OK    bool
	Depth int

	tokens      []Token
	light, dark []ui.Span
}

// Tokens returns the body's tokens, splitting the text on first use.
func (d *Doc) Tokens() []Token {
	if d.tokens == nil && d.OK {
		d.tokens = tokenize(d.Text)
	}
	return d.tokens
}

// Spans returns the drawable spans for the theme, making that theme's list on
// first use.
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

func Parse(body string) (*Doc, bool) {
	return ParseDepth(body, 0)
}

// ParseDepth collapses element content deeper than depth. depth 0 preserves
// the source; 1+ replaces nested children with an ellipsis.
func ParseDepth(body string, depth int) (*Doc, bool) {
	src := body
	if depth > 0 {
		if collapsed, ok := collapseXML(body, depth); ok {
			src = collapsed
		}
	}
	trimmed := strings.TrimSpace(src)
	if !strings.HasPrefix(trimmed, "<") || !strings.Contains(trimmed, ">") {
		return &Doc{Body: body, Depth: depth}, false
	}
	// The text is the source itself: tokenize only splits it, and joining the
	// tokens gives the same bytes back.
	return &Doc{Body: body, Text: src, Depth: depth, OK: true}, true
}

func tokenize(src string) []Token {
	var out []Token
	for i := 0; i < len(src); {
		if src[i] != '<' {
			end := strings.IndexByte(src[i:], '<')
			if end < 0 {
				end = len(src)
			} else {
				end += i
			}
			out = append(out, Token{Text: src[i:end], Kind: Text})
			i = end
			continue
		}
		end := strings.IndexByte(src[i:], '>')
		if end < 0 {
			out = append(out, Token{Text: src[i:], Kind: Text})
			break
		}
		end += i + 1
		tokenizeTag(src[i:end], &out)
		i = end
	}
	return out
}

func tokenizeTag(tag string, out *[]Token) {
	if strings.HasPrefix(tag, "<!--") || strings.HasPrefix(tag, "<![CDATA[") {
		*out = append(*out, Token{Text: tag, Kind: Punct})
		return
	}
	i := 0
	for i < len(tag) {
		switch {
		case tag[i] == '<' || tag[i] == '>' || tag[i] == '/' || tag[i] == '=':
			*out = append(*out, Token{Text: tag[i : i+1], Kind: Punct})
			i++
		case tag[i] == '"' || tag[i] == '\'':
			q := tag[i]
			j := i + 1
			for j < len(tag) && tag[j] != q {
				j++
			}
			if j < len(tag) {
				j++
			}
			*out = append(*out, Token{Text: tag[i:j], Kind: Value})
			i = j
		case tag[i] == ' ' || tag[i] == '\t' || tag[i] == '\n' || tag[i] == '\r':
			j := i + 1
			for j < len(tag) && (tag[j] == ' ' || tag[j] == '\t' || tag[j] == '\n' || tag[j] == '\r') {
				j++
			}
			*out = append(*out, Token{Text: tag[i:j], Kind: Text})
			i = j
		default:
			j := i + 1
			for j < len(tag) && !strings.ContainsRune(" \t\r\n<>/=\"'", rune(tag[j])) {
				j++
			}
			*out = append(*out, Token{Text: tag[i:j], Kind: Tag})
			i = j
		}
	}
}

func tokensText(tokens []Token) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteString(t.Text)
	}
	return b.String()
}

func spans(tokens []Token, dark bool) []ui.Span {
	out := make([]ui.Span, 0, len(tokens))
	for _, t := range tokens {
		span := ui.Span{Text: t.Text}
		if t.Kind != Text {
			span.Style = s.TextColor(tint(t.Kind, dark))
		}
		out = append(out, span)
	}
	return out
}

func tint(kind Kind, dark bool) s.Color {
	if dark {
		switch kind {
		case Tag:
			return s.RGB(0x7e, 0xc7, 0xff)
		case Attr:
			return s.RGB(0xc4, 0xa7, 0xff)
		case Value:
			return s.RGB(0xf2, 0xc9, 0x7d)
		case Punct:
			return s.RGB(0x9a, 0xa0, 0xa6)
		}
	}
	switch kind {
	case Tag:
		return s.RGB(0x05, 0x50, 0xae)
	case Attr:
		return s.RGB(0x82, 0x50, 0xdf)
	case Value:
		return s.RGB(0xd4, 0x6b, 0x08)
	case Punct:
		return s.RGB(0x8a, 0x91, 0x99)
	}
	return s.Color{}
}

func collapseXML(src string, max int) (string, bool) {
	if !strings.Contains(src, "<") {
		return src, false
	}
	var b strings.Builder
	depth := 0
	for i := 0; i < len(src); {
		if src[i] != '<' {
			end := strings.IndexByte(src[i:], '<')
			if end < 0 {
				b.WriteString(src[i:])
				break
			}
			end += i
			b.WriteString(src[i:end])
			i = end
			continue
		}
		end := strings.IndexByte(src[i:], '>')
		if end < 0 {
			b.WriteString(src[i:])
			break
		}
		end += i + 1
		tag := src[i:end]
		b.WriteString(tag)
		i = end
		if strings.HasPrefix(tag, "</") {
			depth--
			continue
		}
		if strings.HasPrefix(tag, "<!") || strings.HasPrefix(tag, "<?") || strings.HasSuffix(strings.TrimSpace(tag), "/>") {
			continue
		}
		depth++
		if depth < max {
			continue
		}
		name := tagName(tag)
		depth--
		for i < len(src) {
			next := strings.IndexByte(src[i:], '<')
			if next < 0 {
				break
			}
			next += i
			close := strings.IndexByte(src[next:], '>')
			if close < 0 {
				break
			}
			close += next + 1
			t := src[next:close]
			i = close
			if strings.HasPrefix(t, "</") {
				depth--
				if depth < 0 {
					break
				}
				continue
			}
			if strings.HasPrefix(t, "<!") || strings.HasPrefix(t, "<?") || strings.HasSuffix(strings.TrimSpace(t), "/>") {
				continue
			}
			depth++
		}
		b.WriteString("…")
		if name != "" {
			b.WriteString("</" + name + ">")
		}
	}
	return b.String(), true
}

func tagName(tag string) string {
	tag = strings.TrimSpace(strings.TrimPrefix(tag, "<"))
	if i := strings.IndexAny(tag, " \t\r\n/>"); i >= 0 {
		tag = tag[:i]
	}
	return tag
}
