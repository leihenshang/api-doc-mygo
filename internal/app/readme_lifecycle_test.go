package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A subfolder README is repository documentation, not a spec document; the
// collection-root README is a document.
func TestSubfolderReadmeExcludedRootReadmeKept(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "用户"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("---\nuid: root-readme\nname: 概览\nseq: 1\n---\n根说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "用户", "README.md"), []byte("# 开发说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range allDocs(c) {
		names = append(names, d.Name)
	}
	if len(names) != 1 || names[0] != "概览" {
		t.Errorf("docs = %v, want only the root README", names)
	}
}

// Lifecycle metadata is read from the file, shown as a badge, and preserved on
// save: the server owns it and a local edit must not erase it.
func TestLifecycleBadgeAndPreserve(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: life\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := "info:\n  name: 老接口\n  type: http\n  seq: 1\nmeta:\n  uid: api-old\n  status: 3\n  version: v1.2.0\n  deprecated_at: '2026-01-01T00:00:00Z'\nhttp:\n  method: GET\n  url: https://example.com/old\n"
	if err := os.WriteFile(filepath.Join(dir, "老接口.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	if r.LifecycleStatus != lifecycleDeprecated || r.Version != "v1.2.0" {
		t.Fatalf("lifecycle not loaded: %+v", r)
	}
	label, kind := lifecycleLabel(r)
	if label != "已废弃" || kind != "deprecated" {
		t.Errorf("label = %q/%q", label, kind)
	}

	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("已废弃") {
		t.Errorf("tree badge missing: %q", tt.Texts())
	}

	// Saving must keep the meta block intact.
	r.Name = "老接口（改名）"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "老接口.yml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"status: 3", "version: v1.2.0", "deprecated_at:"} {
		if !strings.Contains(s, want) {
			t.Errorf("save dropped %q:\n%s", want, s)
		}
	}
}
