package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A JSON object is reformatted with two spaces and split into the five kinds
// the highlighter paints; joining the tokens gives the formatted body back.
func TestParseJSONBodyTokens(t *testing.T) {
	body := `{"name":"neo","age":3,"ok":true,"none":null,"tags":["a","b"]}`
	tokens, ok := parseJSONBody(body)
	if !ok {
		t.Fatal("valid JSON object should be formatted")
	}
	text := jsonTokensText(tokens)
	if !strings.Contains(text, "\n  \"name\": \"neo\",\n") {
		t.Fatalf("body is not indented with two spaces:\n%s", text)
	}
	if !json.Valid([]byte(text)) {
		t.Fatalf("joined tokens are not valid JSON:\n%s", text)
	}

	kinds := map[jsonKind][]string{}
	for _, tok := range tokens {
		kinds[tok.kind] = append(kinds[tok.kind], tok.text)
	}
	if !contains(kinds[jsonKey], `"name"`) || !contains(kinds[jsonKey], `"tags"`) {
		t.Errorf("keys = %q", kinds[jsonKey])
	}
	if !contains(kinds[jsonString], `"neo"`) || !contains(kinds[jsonString], `"a"`) {
		t.Errorf("strings = %q", kinds[jsonString])
	}
	if !contains(kinds[jsonNumber], "3") {
		t.Errorf("numbers = %q", kinds[jsonNumber])
	}
	if !contains(kinds[jsonLiteral], "true") || !contains(kinds[jsonLiteral], "null") {
		t.Errorf("literals = %q", kinds[jsonLiteral])
	}
	if !contains(kinds[jsonPunct], "{") || !contains(kinds[jsonPunct], ":") {
		t.Errorf("punctuation = %q", kinds[jsonPunct])
	}
}

// Escaped quotes do not end a string early, so the token after it is still a
// number rather than part of a broken string.
func TestParseJSONBodyEscapes(t *testing.T) {
	tokens, ok := parseJSONBody(`{"quote":"say \"hi\"","n":1}`)
	if !ok {
		t.Fatal("valid JSON should be formatted")
	}
	found := false
	for _, tok := range tokens {
		if tok.text == "1" {
			found = true
			if tok.kind != jsonNumber {
				t.Errorf("number token %q has kind %v", tok.text, tok.kind)
			}
		}
		if tok.kind == jsonKey && tok.text == `"quote"` && !strings.Contains(jsonTokensText(tokens), `"say \"hi\""`) {
			t.Errorf("string literal was cut at an escaped quote: %q", tok.text)
		}
	}
	if !found {
		t.Error("the number after the escaped string is missing")
	}
}

// Text, XML, broken JSON and bare scalars keep their original shape.
func TestParseJSONBodyRejectsNonJSON(t *testing.T) {
	for _, body := range []string{
		"",
		"plain text",
		"<root><a/></root>",
		`{"name": }`,
		"3",
		`"just a string"`,
	} {
		if tokens, ok := parseJSONBody(body); ok || tokens != nil {
			t.Errorf("%q should not be highlighted, got %v", body, tokens)
		}
	}
}

// Every token kind has a light and a dark color; whitespace keeps the text's
// own color so it is not painted with an invisible token color.
func TestJSONTintPairs(t *testing.T) {
	for _, kind := range []jsonKind{jsonKey, jsonString, jsonNumber, jsonLiteral, jsonPunct} {
		light, dark := jsonTint(kind, false), jsonTint(kind, true)
		if light == dark {
			t.Errorf("kind %v has the same color in both themes: %v", kind, light)
		}
		if light.A == 0 || dark.A == 0 {
			t.Errorf("kind %v has a transparent color: %v / %v", kind, light, dark)
		}
	}
	if jsonTint(jsonPlain, false) != (ui.Color{}) || jsonTint(jsonPlain, true) != (ui.Color{}) {
		t.Error("plain spans should inherit the text color")
	}
}

// The response pane draws the formatted, colored body; the raw toggle shows
// the body as it arrived, and both read from the same cached parse.
func TestResponseJSONHighlightAndRawToggle(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{
		Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body:        `{"code":0,"msg":"ok","tags":["a"],"ok":true}`,
		ContentType: "application/json",
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if !tt.HasText("\"code\": 0") || !tt.HasText("\n  \"msg\": \"ok\",\n") {
		t.Fatalf("formatted JSON is not shown:\n%q", tt.Texts())
	}
	doc, ok := tab.jsonTokens(tab.Res.Body)
	if !ok || doc == nil || len(doc.light) == 0 || len(doc.dark) == 0 {
		t.Fatalf("no tokens cached for the response: %+v", doc)
	}
	if again, _ := tab.jsonTokens(tab.Res.Body); again != doc {
		t.Error("the body should be parsed once and reused")
	}
	if len(doc.text) <= len(tab.Res.Body) {
		t.Errorf("formatted body should be indented, got %q", doc.text)
	}

	tab.Raw = true
	tt.Frame()
	if tt.HasText("\n  \"msg\"") {
		t.Error("raw view should not show the formatted indentation")
	}
	if !tt.HasText(`{"code":0,"msg":"ok"`) {
		t.Errorf("raw body is not shown: %q", tt.Texts())
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
