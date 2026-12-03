package jsonview

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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
	for _, tok := range doc.Tokens {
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
	for _, tok := range doc.Tokens {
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
		if ok || doc == nil || doc.Text != "" || doc.Tokens != nil {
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
	if tint(Plain, false) != (ui.Color{}) || tint(Plain, true) != (ui.Color{}) {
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
