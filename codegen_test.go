package main

import (
	"strings"
	"testing"
)

func TestCurlRoundTrip(t *testing.T) {
	r := &Request{
		Method: "POST", URL: "https://example.test/users",
		Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
		BodyType: "json", BodyRaw: `{"name":"a"}`,
	}
	cmd := cURLCommand(r)
	if !strings.Contains(cmd, "curl -X POST") || !strings.Contains(cmd, "Content-Type: application/json") {
		t.Fatalf("curl = %s", cmd)
	}
	got, err := parseCurlImport(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != "POST" || got.URL != r.URL || got.BodyRaw != r.BodyRaw || len(got.Headers) != 1 {
		t.Fatalf("parsed = %+v", got)
	}
}

func TestCodeSnippetLanguages(t *testing.T) {
	r := &Request{Method: "GET", URL: "https://example.test", Headers: []KV{{Name: "X", Value: "1", Enabled: true}}}
	for _, lang := range []string{"curl", "fetch", "axios", "go", "python"} {
		if got := codeSnippet(r, lang); !strings.Contains(got, "example.test") {
			t.Errorf("%s snippet = %q", lang, got)
		}
	}
}
