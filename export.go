package main

import (
	"html"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// docExportMarkdown returns the current editor source, syncing the active
// view first so source/richtext edits are not lost.
func docExportMarkdown(t *tab) string {
	if t == nil || !t.isDoc() {
		return ""
	}
	if t.Md != nil {
		return t.Md.currentSource()
	}
	return t.Doc.Content
}

func docExportHTML(title, markdown string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title><style>body{max-width:900px;margin:40px auto;font:16px/1.7 system-ui,sans-serif;padding:0 20px}pre{background:#f6f8fa;padding:12px;border-radius:6px;overflow:auto}code{font-family:ui-monospace,monospace}</style></head><body>")
	b.WriteString("<pre>")
	b.WriteString(html.EscapeString(markdown))
	b.WriteString("</pre></body></html>")
	return b.String()
}

func (a *app) exportDoc() {
	t := a.activeTab()
	if t == nil || !t.isDoc() {
		a.setStatus("请先打开一个文档", true)
		return
	}
	markdown := docExportMarkdown(t)
	defaultName := safeFileName(t.Doc.Name) + ".md"
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultName})
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if path == "" {
		return
	}
	content := markdown
	if strings.EqualFold(filepath.Ext(path), ".html") {
		content = docExportHTML(t.Doc.Name, markdown)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus("已导出文档 "+filepath.Base(path), false)
}
