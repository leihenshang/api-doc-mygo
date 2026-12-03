package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// attachPastedImage stores a PNG under the collection's assets/ directory,
// deduplicated by content hash, and returns the Markdown link relative to the
// document being edited.
func (a *app) attachPastedImage(t *tab, data []byte) (string, error) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" || t == nil || !t.isDoc() || len(data) == 0 {
		return "", fmt.Errorf("当前文档没有可写的集合目录")
	}
	sum := sha256.Sum256(data)
	name := fmt.Sprintf("%x.png", sum[:4])
	assetPath := filepath.Join(c.Dir, "assets", name)
	if err := os.MkdirAll(filepath.Dir(assetPath), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(assetPath); os.IsNotExist(err) {
		if err := os.WriteFile(assetPath, data, 0o644); err != nil {
			return "", err
		}
	}
	docDir := filepath.Dir(filepath.FromSlash(t.Doc.Path))
	rel, err := filepath.Rel(docDir, filepath.Join("assets", name))
	if err != nil {
		rel = filepath.Join("assets", name)
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, ".") && !strings.HasPrefix(rel, "/") {
		rel = "./" + rel
	}
	return "![image](" + rel + ")", nil
}
