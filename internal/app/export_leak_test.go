package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exports are documents that leave the machine: an HTML site or a Markdown
// file gets mailed around and committed. None of them may carry the absolute
// directory the collection happens to live in.
func TestExportNeverWritesCollectionPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:/n  name: 导出路径\ntitle: 导出路径\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "说明.md"), []byte("# 说明\n\n正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	newApp([]*collection{c})

	var reqs []*Request
	for _, r := range allRequests(c) {
		reqs = append(reqs, r)
	}
	var docs []*mdDoc
	for _, d := range allDocs(c) {
		docs = append(docs, d)
	}

	html := collectionHTMLExport(c.Name, c.Dir, reqs, docs)
	if strings.Contains(html, dir) || strings.Contains(html, filepath.ToSlash(dir)) {
		t.Fatal("the HTML export carries the collection's absolute path")
	}

	for _, r := range reqs {
		md := docExportMarkdown(&tab{Req: r})
		if strings.Contains(md, dir) || strings.Contains(md, filepath.ToSlash(dir)) {
			t.Errorf("the Markdown export of %q carries the collection's absolute path", r.Name)
		}
	}
}
