package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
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
		return "", errors.New(T("当前文档没有可写的集合目录"))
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

// imageExt sniffs the first bytes and returns the extension for an image the
// app accepts, or "" for anything else. Writing whatever arrived as ".png" put
// non-image bytes in assets/ where the tree, exports and sync all trust it to
// be a picture; the editor's paste path and the MCP tool share this check.
func imageExt(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ""
}

// saveDocImage stores image bytes under the collection's assets/ directory
// (deduplicated by content hash) and returns the Markdown link relative to the
// document. It is the shared path for paste-in-editor and the MCP tool, so both
// produce identical links.
func saveDocImage(c *collection, d *mdDoc, data []byte, alt string) (string, error) {
	if c == nil || c.Dir == "" || d == nil || len(data) == 0 {
		return "", errors.New(T("文档没有可写的集合目录"))
	}
	ext := imageExt(data)
	if ext == "" {
		return "", errors.New(T("只接受 PNG、JPEG、GIF、WebP 图片"))
	}
	sum := sha256.Sum256(data)
	name := fmt.Sprintf("%x%s", sum[:4], ext)
	assetPath := filepath.Join(c.Dir, "assets", name)
	if err := os.MkdirAll(filepath.Dir(assetPath), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(assetPath); os.IsNotExist(err) {
		if err := os.WriteFile(assetPath, data, 0o644); err != nil {
			return "", err
		}
	}
	docDir := filepath.Dir(filepath.FromSlash(d.Path))
	rel, err := filepath.Rel(docDir, filepath.Join("assets", name))
	if err != nil {
		rel = filepath.Join("assets", name)
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, ".") && !strings.HasPrefix(rel, "/") {
		rel = "./" + rel
	}
	if strings.TrimSpace(alt) == "" {
		alt = "image"
	}
	return "![" + alt + "](" + rel + ")", nil
}
