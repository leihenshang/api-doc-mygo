package jsonview

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestParseTokens(t *testing.T) {
	body := `{"name":"neo","age":3,"ok":true,"none":null,"tags":["a","b"]}`
	doc, ok := Parse(body)
	if !ok {
		t.Fatal("valid JSON object should be formatted")
	}
	if !strings.Contains(doc.Text, "\n  \"name\": \"neo\",\n") {
		t.Fatalf("body is not indented with two spaces:\n%s", doc.Text)
	}
	if !json.Valid([]byte(doc.Text)) {
		t.Fatalf("joined tokens are not valid JSON:\n%s", doc.Text)
	}

	kinds := map[Kind][]string{}
	for _, tok := range doc.Tokens() {
		kinds[tok.Kind] = append(kinds[tok.Kind], tok.Text)
	}
	if !contains(kinds[Key], `"name"`) || !contains(kinds[Key], `"tags"`) {
		t.Errorf("keys = %q", kinds[Key])
	}
	if !contains(kinds[String], `"neo"`) || !contains(kinds[String], `"a"`) {
		t.Errorf("strings = %q", kinds[String])
	}
	if !contains(kinds[Number], "3") {
		t.Errorf("numbers = %q", kinds[Number])
	}
	if !contains(kinds[Literal], "true") || !contains(kinds[Literal], "null") {
		t.Errorf("literals = %q", kinds[Literal])
	}
	if !contains(kinds[Punct], "{") || !contains(kinds[Punct], ":") {
		t.Errorf("punctuation = %q", kinds[Punct])
	}
}

func TestParseEscapes(t *testing.T) {
	doc, ok := Parse(`{"quote":"say \"hi\"","n":1}`)
	if !ok {
		t.Fatal("valid JSON should be formatted")
	}
	found := false
	for _, tok := range doc.Tokens() {
		if tok.Text == "1" {
			found = true
			if tok.Kind != Number {
				t.Errorf("number token %q has kind %v", tok.Text, tok.Kind)
			}
		}
		if tok.Kind == Key && tok.Text == `"quote"` && !strings.Contains(doc.Text, `"say \"hi\""`) {
			t.Errorf("string literal was cut at an escaped quote: %q", tok.Text)
		}
	}
	if !found {
		t.Error("the number after the escaped string is missing")
	}
}

func TestParseRejectsNonJSON(t *testing.T) {
	for _, body := range []string{
		"",
		"plain text",
		"<root><a/></root>",
		`{"name": }`,
		"3",
		`"just a string"`,
	} {
		doc, ok := Parse(body)
		if ok || doc == nil || doc.Text != "" || doc.Tokens() != nil {
			t.Errorf("%q should not be highlighted, got %+v", body, doc)
		}
	}
}

func TestTintPairs(t *testing.T) {
	for _, kind := range []Kind{Key, String, Number, Literal, Punct} {
		light, dark := tint(kind, false), tint(kind, true)
		if light == dark {
			t.Errorf("kind %v has the same color in both themes: %v", kind, light)
		}
		if light.A == 0 || dark.A == 0 {
			t.Errorf("kind %v has a transparent color: %v / %v", kind, light, dark)
		}
	}
	if tint(Plain, false) != (style.Color{}) || tint(Plain, true) != (style.Color{}) {
		t.Error("plain spans should inherit the text color")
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

// Parse keeps only the formatted text: the tokens and each theme's spans cost
// nothing until a flat view asks. The tree view never asks, and it is what a
// JSON response shows by default.
func TestSpansAreLazy(t *testing.T) {
	doc, ok := Parse(`{"a":1,"b":[true,null],"c":{"d":"e"}}`)
	if !ok {
		t.Fatal("valid JSON should be formatted")
	}
	if doc.tokens != nil || doc.light != nil || doc.dark != nil {
		t.Error("Parse built tokens or spans")
	}
	if light := doc.Spans(false); len(light) == 0 {
		t.Fatal("no light spans")
	}
	if doc.dark != nil {
		t.Error("asking for the light theme built the dark one too")
	}
	if dark := doc.Spans(true); len(dark) == 0 {
		t.Fatal("no dark spans")
	}
	if len(doc.Tokens()) == 0 {
		t.Fatal("no tokens")
	}
}

// A large body costs its text until a flat view asks for colors; asking for
// one theme must not double it.
func TestLargeBodyStaysSmall(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"data":[`)
	for sb.Len() < 1<<20 {
		sb.WriteString(`{"id":123,"name":"用户名称","tags":["x","y"],"active":true},`)
	}
	sb.WriteString(`{}]}`)
	body := sb.String()

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	doc, ok := Parse(body)
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if !ok {
		t.Fatal("not json")
	}
	if grow := after.HeapAlloc - before.HeapAlloc; grow > 16<<20 {
		t.Errorf("a 1MB body costs %.1fMB before any span is asked for", float64(grow)/1e6)
	}
	if doc.light != nil {
		t.Error("spans were built without being asked for")
	}
	runtime.KeepAlive(doc)
}
