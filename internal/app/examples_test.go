package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResponseExamplesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c := &collection{Name: "ex", Dir: dir}
	r := &Request{ID: "folder/req.yml", Name: "req"}
	res := &result{
		Status: 201, StatusText: "Created", Body: `{"ok":true}`, ContentType: "application/json",
		Headers: []KV{
			{Name: "Content-Type", Value: "application/json"},
			{Name: "Set-Cookie", Value: "sid=secret"},
		},
	}
	ex, err := saveResponseExample(c, r, "created", res)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Name != "created" {
		t.Errorf("name = %q", ex.Name)
	}
	path := filepath.Join(dir, "examples", "folder", "req", "created.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("example file missing: %v", err)
	}
	loaded := loadResponseExamples(c, r)
	if len(loaded) != 1 {
		t.Fatalf("loaded = %+v", loaded)
	}
	for _, h := range loaded[0].Headers {
		if h.Name == "Set-Cookie" {
			t.Error("Set-Cookie was persisted")
		}
	}
	if got := exampleResult(loaded[0]); got.Status != 201 || got.Body != res.Body {
		t.Errorf("result = %+v", got)
	}
	if err := deleteResponseExample(c, r, "created"); err != nil {
		t.Fatal(err)
	}
	if len(loadResponseExamples(c, r)) != 0 {
		t.Error("example was not deleted")
	}
}
