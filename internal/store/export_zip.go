package store

// Markdown exports that keep the collection's folder structure: one .md per
// request, the documents as they are, all inside a ZIP. A single concatenated
// file loses the shape of the collection, and that shape is usually what a
// reader is after — which folder an endpoint lives in.

import (
	"archive/zip"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"api-doc-mygo/internal/i18n"
)

// ExportMarkdownZip writes the selected requests and documents as a folder
// tree inside a ZIP, rooted at a directory named after the collection, with a
// README.md listing every file.
func ExportMarkdownZip(c *collection, reqs []*Request, docs []*mdDoc, w io.Writer) error {
	if c == nil {
		return fmt.Errorf("%s", i18n.T("没有集合"))
	}
	root := zipDirName(c.Name)
	entries := markdownEntries(reqs, docs)

	zw := zip.NewWriter(w)
	for _, e := range entries {
		f, err := zw.Create(path.Join(root, e.dir, e.name))
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, e.body); err != nil {
			return err
		}
	}
	// The index goes in last so it can list everything above it.
	f, err := zw.Create(path.Join(root, "README.md"))
	if err != nil {
		return err
	}
	if _, err := io.WriteString(f, markdownIndex(c.Name, entries)); err != nil {
		return err
	}
	return zw.Close()
}

// markdownEntry is one file: the folder it sits in, its file name, and its
// text. dir is a slash path below the collection root, empty at the top.
type markdownEntry struct {
	dir   string
	name  string
	body  string
	title string
}

// markdownEntries turns the selection into files, one per request and one per
// document, placed where the item sits in the collection tree.
func markdownEntries(reqs []*Request, docs []*mdDoc) []markdownEntry {
	out := make([]markdownEntry, 0, len(reqs)+len(docs))
	// Two items in one folder can share a name; the suffix keeps both. Names
	// are claimed in a sorted pass so exporting twice yields the same files.
	taken := map[string]bool{}
	for _, r := range reqs {
		if r == nil {
			continue
		}
		dir := cleanZipDir(r.Folder)
		name := uniqueName(taken, dir, safeZipName(r.Name, r.Method))
		out = append(out, markdownEntry{
			dir:   dir,
			name:  name,
			title: r.Method + " " + r.Name,
			body:  requestFileMarkdown(r),
		})
	}
	for _, d := range docs {
		if d == nil {
			continue
		}
		dir := cleanZipDir(d.Folder)
		name := uniqueName(taken, dir, safeZipName(d.Name, "document"))
		out = append(out, markdownEntry{
			dir:   dir,
			name:  name,
			title: d.Name,
			body:  d.Content,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir < out[j].dir
		}
		return out[i].name < out[j].name
	})
	return out
}

// requestFileMarkdown renders one request as a standalone file: a level-one
// heading, then the body. The request's own docs go in a fenced block, because
// that text is free-form Markdown written for the app's editor — left inline it
// can open its own headings or lists and reorder the page.
//
// Separate from RequestMarkdown, which keeps "## " because it is concatenated
// under a collection heading in the single-file export.
func requestFileMarkdown(r *Request) string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# " + r.Method + " " + r.Name + "\n\n")
	b.WriteString(requestBodyMarkdown(r))
	if docs := strings.TrimSpace(r.Docs); docs != "" {
		b.WriteString("```markdown\n" + docs + "\n```\n\n")
	}
	return b.String()
}

// markdownIndex is the README: one linked line per file, grouped by folder so
// the list reads like the tree.
func markdownIndex(title string, entries []markdownEntry) string {
	var b strings.Builder
	b.WriteString("# " + title + "\n\n")
	for i, e := range entries {
		// A folder heading once per group, not once per file.
		if i == 0 || entries[i-1].dir != e.dir {
			if e.dir == "" {
				b.WriteString("\n## 根目录\n\n")
			} else {
				b.WriteString("\n## " + e.dir + "\n\n")
			}
		}
		rel := e.name
		if e.dir != "" {
			rel = path.Join(e.dir, e.name)
		}
		b.WriteString("- [" + e.title + "](" + rel + ")\n")
	}
	return b.String()
}

// uniqueName appends " (2)", " (3)" until the name is free within dir.
func uniqueName(taken map[string]bool, dir, name string) string {
	base := strings.TrimSuffix(name, ".md")
	candidate := name
	for i := 2; taken[dir+"/"+candidate]; i++ {
		candidate = fmt.Sprintf("%s (%d).md", base, i)
	}
	taken[dir+"/"+candidate] = true
	return candidate
}

// cleanZipDir normalizes a folder path, dropping the segments a zip reader
// would reject and cleaning each one for use as a directory name.
func cleanZipDir(folder string) string {
	parts := strings.Split(strings.Trim(folder, "/"), "/")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		kept = append(kept, zipSegment(p))
	}
	return path.Join(kept...)
}

// safeZipName turns an item name into a Windows/macOS/Linux safe file name.
func safeZipName(name, fallback string) string {
	name = zipSegment(strings.TrimSpace(name))
	if name == "" || name == "_" {
		name = zipSegment(fallback)
	}
	if name == "" || name == "_" {
		name = "untitled"
	}
	return name + ".md"
}

// zipSegment replaces characters a file system refuses, trims the trailing dot
// or space Windows drops, and escapes the reserved device names.
func zipSegment(s string) string {
	const bad = `/\:*?"<>|`
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r < 0x20 || strings.ContainsRune(bad, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if isWindowsDeviceName(out) {
		out = "_" + out
	}
	return out
}

// isWindowsDeviceName reports whether name is CON, PRN, AUX, NUL or COMn/LPTn,
// which Windows refuses even when an extension follows.
func isWindowsDeviceName(name string) bool {
	upper := strings.ToUpper(name)
	if i := strings.IndexByte(upper, '.'); i >= 0 {
		upper = upper[:i]
	}
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upper) == 4 && (upper[:3] == "COM" || upper[:3] == "LPT") {
		return upper[3] >= '1' && upper[3] <= '9'
	}
	return false
}

// zipDirName is the top folder: the collection's name, cleaned for one path
// component.
func zipDirName(name string) string {
	if s := zipSegment(strings.TrimSpace(name)); s != "" && s != "_" {
		return s
	}
	return "collection"
}
