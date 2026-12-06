package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// TestEmbeddedFontRegisters proves the embedded TTF is a font MyGo can add.
// Without this, a bad conversion would only show up as tofu in a real window.
func TestEmbeddedFontRegisters(t *testing.T) {
	if err := ui.RegisterFont(embeddedFontTTF, "ApiDoc Test Sans"); err != nil {
		t.Fatalf("register embedded font: %v", err)
	}
}

// TestEmbeddedFontCoversUIStrings walks every Chinese string the interface can
// show, so a subset that lacks a character the UI uses fails here instead of
// drawing a blank box in front of a user.
func TestEmbeddedFontCoversUIStrings(t *testing.T) {
	var texts []string
	texts = append(texts, i18n.Texts()...)
	texts = append(texts, demoCollection().Name)
	missing := missingGlyphs(strings.Join(texts, ""))
	if len(missing) > 0 {
		t.Fatalf("embedded font lacks %d UI characters: %q", len(missing), string(missing))
	}
}

// TestEmbeddedFontServesPDFWithoutSystemFont checks the whole point of the
// subset: a document of common Chinese exports with no system font involved.
func TestEmbeddedFontServesPDFWithoutSystemFont(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.pdf")
	markdown := "# 接口文档\n\n| 字段 | 类型 |\n| --- | --- |\n| 名称 | 字符串 |\n\n```json\n{\"名称\":\"张三\"}\n```\n"
	pages, err := exportPDF(markdown, path, filepath.Join(dir, "missing.ttf"))
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if pages < 1 {
		t.Fatalf("pages = %d", pages)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		t.Fatalf("pdf not written: %v", err)
	}
}
