package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/ui"
)

// jsonKind is the lexical class of a JSON token. Colors are resolved at draw
// time from the theme, so the same parsed body renders in light and dark.
type jsonKind uint8

const (
	jsonPlain jsonKind = iota
	jsonKey
	jsonString
	jsonNumber
	jsonLiteral
	jsonPunct
)

// jsonToken is one run of same-colored text in the formatted body.
type jsonToken struct {
	text string
	kind jsonKind
}

// jsonDoc is a response body formatted once and kept on its tab: the
// tokenizer and the light/dark span lists are made when the body arrives,
// not on every frame.
type jsonDoc struct {
	body   string
	text   string // the formatted body, for search
	tokens []jsonToken
	light  []ui.Span
	dark   []ui.Span
}

// spans returns the drawable spans for the current theme.
func (d *jsonDoc) spans(dark bool) []ui.Span {
	if dark {
		return d.dark
	}
	return d.light
}

// jsonTokens returns the formatted body of tab, parsing it at most once per
// body; ok is false for non-JSON bodies, which the caller draws as plain
// text. Formatting mirrors the desktop client and the Viva build: only
// objects and arrays are reformatted, so a bare number or string response
// keeps its original shape.
func (t *tab) jsonTokens(body string) (*jsonDoc, bool) {
	if t.jsonDoc != nil && t.jsonDoc.body == body {
		return t.jsonDoc, t.jsonDoc.tokens != nil
	}
	doc := &jsonDoc{body: body}
	if tokens, ok := parseJSONBody(body); ok {
		doc.tokens = tokens
		doc.text = jsonTokensText(tokens)
		doc.light = jsonSpans(tokens, false)
		doc.dark = jsonSpans(tokens, true)
	}
	t.jsonDoc = doc
	return doc, doc.tokens != nil
}

// parseJSONBody indents a JSON object or array with two spaces and splits it
// into tokens. Anything else (text, XML, half-written JSON) returns false so
// the view keeps showing the body unchanged.
func parseJSONBody(body string) ([]jsonToken, bool) {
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
func tokenizeJSON(src string) []jsonToken {
	tokens := make([]jsonToken, 0, 32)
	push := func(text string, kind jsonKind) {
		if text == "" {
			return
		}
		if n := len(tokens); n > 0 && tokens[n-1].kind == kind {
			tokens[n-1].text += text
			return
		}
		tokens = append(tokens, jsonToken{text: text, kind: kind})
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
			push(src[i:end], jsonNumber)
			i = end
		case b == 't' || b == 'f' || b == 'n':
			end := i + 1
			for end < len(src) && src[end] >= 'a' && src[end] <= 'z' {
				end++
			}
			push(src[i:end], jsonLiteral)
			i = end
		case strings.IndexByte("{}[],:", b) >= 0:
			push(src[i:i+1], jsonPunct)
			i++
		default:
			end := i + 1
			for end < len(src) && strings.IndexByte("\"{}[],:-0123456789tfn", src[end]) < 0 {
				end++
			}
			push(src[i:end], jsonPlain)
			i = end
		}
	}
	return tokens
}

// readJSONString returns the end of the string literal starting at start and
// whether it is a key: a string followed by a colon is a key, not a value.
func readJSONString(src string, start int) (end int, kind jsonKind) {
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
	kind = jsonString
	if next < len(src) && src[next] == ':' {
		kind = jsonKey
	}
	return end, kind
}

// jsonTokensText joins tokens back into the formatted body.
func jsonTokensText(tokens []jsonToken) string {
	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString(tok.text)
	}
	return b.String()
}

// jsonSpans turns tokens into spans with the palette of the Viva build, so
// the two versions read the same: keys green, strings amber, numbers blue,
// literals brown and punctuation gray. Whitespace keeps the text's own color
// (a zero span color inherits it).
func jsonSpans(tokens []jsonToken, dark bool) []ui.Span {
	spans := make([]ui.Span, 0, len(tokens))
	for _, tok := range tokens {
		span := ui.Span{Text: tok.text}
		if tok.kind != jsonPlain {
			span.Color = jsonTint(tok.kind, dark)
		}
		spans = append(spans, span)
	}
	return spans
}

// jsonTint maps a token kind to its color, paired for light and dark themes.
func jsonTint(kind jsonKind, dark bool) ui.Color {
	if dark {
		switch kind {
		case jsonKey:
			return ui.RGB(0x36, 0xad, 0x6a)
		case jsonString:
			return ui.RGB(0xf2, 0xc9, 0x7d)
		case jsonNumber:
			return ui.RGB(0x8e, 0xc5, 0xff)
		case jsonLiteral:
			return ui.RGB(0xf2, 0xc9, 0x7d)
		case jsonPunct:
			return ui.RGB(0x9a, 0xa0, 0xa6)
		}
		return ui.Color{}
	}
	switch kind {
	case jsonKey:
		return ui.RGB(0x18, 0xa0, 0x58)
	case jsonString:
		return ui.RGB(0xd4, 0x6b, 0x08)
	case jsonNumber:
		return ui.RGB(0x05, 0x50, 0xae)
	case jsonLiteral:
		return ui.RGB(0xb2, 0x6a, 0x00)
	case jsonPunct:
		return ui.RGB(0x8a, 0x91, 0x99)
	}
	return ui.Color{}
}
