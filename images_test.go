package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPastedImageDedupAndRelativeLink(t *testing.T) {
	dir := t.TempDir()
	c := &collection{Name: "img", Dir: dir}
	a := testApp()
	a.collections = []*collection{c}
	doc := &mdDoc{ID: "d1", Name: "Doc", Path: "docs/doc.md", Content: "# hi"}
	tab := &tab{Doc: doc, Md: newMDEditor(doc.Content)}
	data := []byte("\x89PNG\r\n\x1a\nfake")
	link, err := a.attachPastedImage(tab, data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link, "![image](../assets/") {
		t.Errorf("link = %q", link)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "assets", "*.png"))
	if len(files) != 1 {
		t.Fatalf("assets = %v", files)
	}
	if _, err := a.attachPastedImage(tab, data); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(dir, "assets", "*.png"))
	if len(files) != 1 {
		t.Errorf("same image duplicated: %v", files)
	}
	if _, err := a.attachPastedImage(tab, []byte("other")); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(dir, "assets", "*.png"))
	if len(files) != 2 {
		t.Errorf("second image missing: %v", files)
	}
	if b, err := os.ReadFile(files[0]); err != nil || len(b) == 0 {
		t.Errorf("asset unreadable: %v", err)
	}
}
