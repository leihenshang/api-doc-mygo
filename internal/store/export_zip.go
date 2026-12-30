package store

// Markdown exports that keep the collection's folder structure: one .md per
// request, the documents as they are, all inside a ZIP. A single concatenated
// file loses the shape of the collection, and that shape is usually what a
// reader is after — which folder an endpoint lives in.

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/redact"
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
	// Picture references the selected documents/requests carry: copy those
	// files into the archive under assets/ so a reader who unpacks it still
	// sees the figures (the single-file HTML/PDF exports inline them instead).
	assets, err := collectMarkdownZipAssets(c, entries)
	if err != nil {
		return err
	}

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
	for _, a := range assets {
		// The archive mirrors the collection tree under root/: an asset lives
		// below root like any other collection file, so it is path.Join(root,
		// a.rel) (a.rel is collection-relative, e.g. "assets/x.png").
		f, err := zw.Create(path.Join(root, a.rel))
		if err != nil {
			return err
		}
		if _, err := f.Write(a.data); err != nil {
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

// zipAsset is one referenced image placed in the archive at rel (slash path).
type zipAsset struct {
	rel  string
	data []byte
}

// mdZipImageRE matches an inline Markdown image, including the balanced-paren
// form used for paths with parentheses.
var mdZipImageRE = regexp.MustCompile(`!\[([^\]]*)\]\((<[^>]*>|(?:[^()\s]|\([^()]*\))+)(?:\s+"[^"]*")?\)`)

// mdZipDocAssetRE matches the app's content-addressed references.
var mdZipDocAssetRE = regexp.MustCompile(`^/doc-assets/([0-9a-f]{64})(\.[a-z0-9]+)?$`)

// collectMarkdownZipAssets finds the local images referenced by the selected
// entries and returns them (deduplicated by archive path) plus rewrites the
// entry bodies so `/doc-assets/<hash>` and relative references resolve against
// the archive layout: both become a path relative to the entry's folder.
func collectMarkdownZipAssets(c *collection, entries []markdownEntry) ([]zipAsset, error) {
	if c == nil || c.Dir == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []zipAsset
	for i := range entries {
		body, changed := rewriteZipImages(c, entries[i].dir, entries[i].body, seen, &out)
		if changed {
			entries[i].body = body
		}
	}
	return out, nil
}

func rewriteZipImages(c *collection, entryDir, body string, seen map[string]bool, out *[]zipAsset) (string, bool) {
	changed := false
	var b strings.Builder
	last := 0
	// Code blocks and inline code spans are blanked before matching, so literal
	// image syntax inside them is never treated as a reference; offsets are
	// unchanged and map straight back to body.
	masked := maskMDCodeForImages(body)
	for _, loc := range mdZipImageRE.FindAllStringSubmatchIndex(masked, -1) {
		if len(loc) < 6 || len(masked) != len(body) {
			continue
		}
		src := body[loc[4]:loc[5]]
		src = strings.TrimPrefix(src, "<")
		src = strings.TrimSuffix(src, ">")
		resolved, rel, ok := resolveZipImage(c, entryDir, src)
		if !ok {
			continue
		}
		if seen[rel] == false {
			seen[rel] = true
			data, err := os.ReadFile(resolved)
			if err != nil {
				continue
			}
			*out = append(*out, zipAsset{rel: rel, data: data})
		}
		// The written reference is kept when it already resolves to the same
		// asset from the entry's folder (the archive mirrors the collection
		// tree). Only the app's /doc-assets form (and an absolute-looking one
		// that could not) is rewritten to a path relative to the entry folder.
		targetRel := relFromEntry(entryDir, rel)
		if src == targetRel {
			continue
		}
		if strings.HasPrefix(src, "/doc-assets/") || strings.HasPrefix(src, "<") {
			b.WriteString(body[last:loc[4]])
			b.WriteString(targetRel)
			last = loc[5]
			changed = true
		}
	}
	if !changed {
		return body, false
	}
	b.WriteString(body[last:])
	return b.String(), true
}

// maskMDCodeForImages blanks fenced code blocks and inline code spans with
// spaces while keeping every byte offset and newline, so regex matches on the
// result map back to the original and code contents are never rewritten.
func maskMDCodeForImages(content string) string {
	b := []byte(content)
	blank := func(s, e int) {
		for i := s; i < e && i < len(b); i++ {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
	}
	lineStart, inFence := 0, false
	var fence byte
	fenceLen := 0
	for i := 0; i <= len(content); i++ {
		if i < len(content) && content[i] != '\n' {
			continue
		}
		line := content[lineStart:i]
		trimmed := strings.TrimLeft(line, " \t")
		if inFence {
			blank(lineStart, i)
			if len(trimmed) >= fenceLen && strings.Trim(trimmed, string(fence)) == "" && len(trimmed) > 0 {
				inFence = false
			}
		} else if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if n >= 3 {
				inFence, fence, fenceLen = true, ch, n
				blank(lineStart, i)
			}
		}
		lineStart = i + 1
		if i == len(content) {
			break
		}
	}
	for i := 0; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		n := 0
		for i+n < len(b) && b[i+n] == '`' {
			n++
		}
		j := i + n
		found := -1
		for j < len(b) {
			if b[j] != '`' {
				j++
				continue
			}
			m := 0
			for j+m < len(b) && b[j+m] == '`' {
				m++
			}
			if m == n {
				found = j
				break
			}
			j += m
		}
		if found < 0 {
			i += n
			continue
		}
		blank(i, found+n)
		i = found + n
	}
	return string(b)
}

// relFromEntry computes the slash path from the entry's folder to a
// collection-relative path, e.g. entryDir "docs" + rel "assets/a.png" ->
// "../assets/a.png". Both inputs are cleaned before comparing.
func relFromEntry(entryDir, rel string) string {
	from := path.Clean(entryDir)
	if from == "." || from == "/" {
		from = ""
	}
	to := path.Clean(rel)
	if to == "." || to == ".." {
		return rel
	}
	if from == "" {
		return to
	}
	fseg := strings.Split(from, "/")
	tseg := strings.Split(to, "/")
	i := 0
	for i < len(fseg) && i < len(tseg) && fseg[i] == tseg[i] {
		i++
	}
	up := len(fseg) - i
	parts := make([]string, 0, up+len(tseg)-i)
	for j := 0; j < up; j++ {
		parts = append(parts, "..")
	}
	parts = append(parts, tseg[i:]...)
	if len(parts) == 0 {
		return rel
	}
	return path.Join(parts...)
}

// resolveZipImage maps an image reference of an entry in entryDir to the
// collection file it names and the archive path it should live at (relative
// to the entry's folder, or assets/<name> from the collection root).
func resolveZipImage(c *collection, entryDir, src string) (filePath, archiveRel string, ok bool) {
	if src == "" || strings.Contains(src, "://") || strings.HasPrefix(src, "data:") {
		return "", "", false
	}
	if m := mdZipDocAssetRE.FindStringSubmatch(src); m != nil {
		hash, ext := m[1], m[2]
		// The app stores assets/<hash><ext>; a bare hash may exist too.
		for _, e := range []string{ext, ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ""} {
			p := filepath.Join(c.Dir, "assets", hash+e)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, "assets/" + hash + e, true
			}
		}
		return "", "", false
	}
	if strings.HasPrefix(src, "/") || strings.HasPrefix(src, "\\") {
		return "", "", false
	}
	// Relative to the entry's folder inside the collection.
	base := c.Dir
	if entryDir != "" {
		base = filepath.Join(c.Dir, filepath.FromSlash(entryDir))
	}
	clean := filepath.Clean(filepath.Join(base, filepath.FromSlash(src)))
	root := filepath.Clean(c.Dir)
	if !redact.Under(clean, root) {
		return "", "", false
	}
	if st, err := os.Stat(clean); err != nil || st.IsDir() {
		return "", "", false
	}
	// Archive path is relative to the collection root so the asset sits inside
	// the exported collection folder.
	rel, err := filepath.Rel(root, clean)
	if err != nil {
		return "", "", false
	}
	return clean, filepath.ToSlash(rel), true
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
		// The docs may themselves contain triple-backtick fences (code blocks),
		// which would close a three-backtick fence early and spill the rest
		// into the page. Use a fence longer than any backtick run in the docs.
		fence := strings.Repeat("`", markdownFenceLen(docs))
		b.WriteString(fence + "markdown\n" + docs + "\n" + fence + "\n\n")
	}
	return b.String()
}

// markdownFenceLen returns a backtick fence length longer than any backtick run
// inside text, at least three.
func markdownFenceLen(text string) int {
	longest, cur := 0, 0
	for _, r := range text {
		if r == '`' {
			cur++
			if cur > longest {
				longest = cur
			}
		} else {
			cur = 0
		}
	}
	if longest < 3 {
		longest = 3
	}
	return longest + 1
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
