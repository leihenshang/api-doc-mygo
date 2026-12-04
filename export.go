package main

import (
	"fmt"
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

// docExportHTML renders the document as a self-contained HTML file. Local
// images are inlined as data URIs, so the file still shows them after it is
// copied to another machine or opened without the collection.
func docExportHTML(title, markdown, docDir string) (string, int) {
	markdown, inlined := inlineLocalImages(markdown, docDir)
	return docHTMLDocument(title, markdownToHTML(markdown)), inlined
}

func (a *app) exportDoc() {
	t := a.activeTab()
	if t == nil || !t.isDoc() {
		a.setStatus(T("请先打开一个文档"), true)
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
	inlined := 0
	if strings.EqualFold(filepath.Ext(path), ".html") {
		docDir := filepath.Dir(filepath.Join(t.Req.Root, filepath.FromSlash(t.Doc.Path)))
		if c := a.currentCollection(); c != nil && c.Dir != "" {
			docDir = filepath.Dir(filepath.Join(c.Dir, filepath.FromSlash(t.Doc.Path)))
		}
		content, inlined = docExportHTML(t.Doc.Name, markdown, docDir)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	msg := T("已导出文档 ") + filepath.Base(path)
	if inlined > 0 {
		msg += fmt.Sprintf(T("（内联 %d 张图片）"), inlined)
	}
	a.setStatus(msg, false)
}
