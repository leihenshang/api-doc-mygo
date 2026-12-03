package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocSplitSourceAndHTMLExport(t *testing.T) {
	e := newMDEditor("# old\n")
	e.mode, e.lastMode = modeSplit, modeSplit
	e.code.Buffer.Reset("# new\n")
	if got := e.currentSource(); got != "# new\n" {
		t.Errorf("split source = %q", got)
	}
	html := docExportHTML("标题", "# hi\n<script>x</script>")
	if !strings.Contains(html, "&lt;script&gt;") || strings.Contains(html, "<script>x") {
		t.Errorf("html not escaped: %s", html)
	}
	if !strings.Contains(html, "&lt;h1&gt;") && !strings.Contains(html, "# hi") {
		t.Errorf("markdown missing: %s", html)
	}
}

func TestDocAutoSaveAndConflict(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "docs", "a.md")
	if err := os.WriteFile(path, []byte("---\nuid: u1\nname: A\nseq: 1\n---\nold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := testApp()
	a.collections = []*collection{c}
	a.openDoc(c.Folders[0].Docs[0])
	tb := a.activeTab()
	tb.Md.mode, tb.Md.lastMode = modeSource, modeSource
	tb.Md.code.Buffer.Reset("new content")
	tb.Md.markEdited()
	tb.lastEdit = time.Now().Add(-2 * time.Second)
	a.prefs.AutoSaveSec = 1
	a.autoSaveTick()
	if tb.Dirty {
		t.Error("doc autosave left tab dirty")
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "new content") {
		t.Errorf("doc not saved: %s", data)
	}
	if err := os.WriteFile(path, []byte("external\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tb.Doc.Content = "conflict"
	if err := saveDoc(c, tb.Doc); err == nil {
		t.Fatal("doc save should reject an externally modified file")
	}
}
