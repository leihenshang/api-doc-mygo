package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A manifest without a version predates the field and loads as 1.0.0; a newer
// major loads with a visible warning rather than refusing the collection.
func TestCollectionVersionCompat(t *testing.T) {
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "opencollection.yml"), []byte("info:\n  name: 老集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(old)
	if err != nil {
		t.Fatalf("old manifest should load: %v", err)
	}
	if c.Version != "1.0.0" || c.VersionWarning != "" {
		t.Errorf("old manifest version=%q warning=%q", c.Version, c.VersionWarning)
	}

	future := t.TempDir()
	if err := os.WriteFile(filepath.Join(future, "opencollection.yml"), []byte("opencollection: 2.0.0\ninfo:\n  name: 新集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(future)
	if err != nil {
		t.Fatalf("future manifest should load: %v", err)
	}
	if c.Version != "2.0.0" {
		t.Errorf("version = %q", c.Version)
	}
	if !strings.Contains(c.VersionWarning, "高于本版本支持") {
		t.Errorf("warning = %q", c.VersionWarning)
	}

	// The overview shows the warning so a user knows why a field is inert.
	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	found := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "高于本版本支持") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("overview does not show the version warning: %q", tt.Texts())
	}
}

// Saving a request keeps unknown fields nested in blocks mygo models, so a
// file written by a newer build survives an edit here.
func TestSaveRequestKeepsNestedUnknown(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: 兼容集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "list.yml")
	original := `info:
  name: 列表
  type: http
  owner: platform
http:
  method: GET
  url: 'http://example.com'
  graphql:
    operation: List
custom_top: keep
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	r.Name = "列表 v2"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"列表 v2", "owner: platform", "graphql:", "operation: List", "custom_top: keep"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("save lost %q:\n%s", want, b)
		}
	}
}
