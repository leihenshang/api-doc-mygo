package app

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// docLinkRE finds Markdown links and images, with optional angle brackets or a
// title. It runs on a masked copy where code blocks and inline code are blank,
// so examples inside code are never treated as links.
var docLinkRE = regexp.MustCompile(`!?\[[^\]]*\]\(\s*(<[^>]*>|[^)\s]+)(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)

// docLinkRef is one link destination outside code: the byte range of the
// destination token as written (including angle brackets when present) and the
// bare destination.
type docLinkRef struct {
	start, end int
	target     string
	angle      bool
}

// scanDocLinks returns the relative-looking links of a Markdown document in
// source order. Callers decide which destinations are local and which are
// external.
func scanDocLinks(content string) []docLinkRef {
	if content == "" {
		return nil
	}
	masked := maskDocCode(content)
	locs := docLinkRE.FindAllStringSubmatchIndex(masked, -1)
	var out []docLinkRef
	for _, loc := range locs {
		if len(loc) < 4 {
			continue
		}
		s, e := loc[2], loc[3]
		if s < 0 || e <= s || e > len(content) {
			continue
		}
		raw := content[s:e]
		angle := false
		if len(raw) >= 2 && raw[0] == '<' && raw[len(raw)-1] == '>' {
			angle = true
			raw = raw[1 : len(raw)-1]
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		out = append(out, docLinkRef{start: s, end: e, target: raw, angle: angle})
	}
	return out
}

// maskDocCode replaces fenced code blocks and inline code spans with spaces
// while keeping every byte offset and newline in place, so regex matches on the
// result map straight back to the original text.
func maskDocCode(content string) string {
	b := []byte(content)
	blank := func(s, e int) {
		for i := s; i < e && i < len(b); i++ {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
	}
	lineStart := 0
	var fence byte
	fenceLen := 0
	inFence := false
	for i := 0; i <= len(content); i++ {
		if i < len(content) && content[i] != '\n' {
			continue
		}
		line := content[lineStart:i]
		trimmed := strings.TrimLeft(line, " \t")
		if inFence {
			blank(lineStart, i)
			if ch, n, rest := fenceMarker(trimmed); ch == fence && n >= fenceLen && rest == "" {
				inFence = false
				fence = 0
				fenceLen = 0
			}
		} else if ch, n, _ := fenceMarker(trimmed); ch != 0 {
			inFence = true
			fence, fenceLen = ch, n
			blank(lineStart, i)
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

// fenceMarker reports whether a left-trimmed line begins with ``` or ~~~.
func fenceMarker(line string) (byte, int, string) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0, ""
	}
	ch := line[0]
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, ""
	}
	return ch, n, strings.TrimSpace(line[n:])
}

// splitDocTarget separates the path from its #anchor or ?query suffix.
func splitDocTarget(raw string) (string, string) {
	cut := len(raw)
	if i := strings.IndexAny(raw, "?#"); i >= 0 && i < cut {
		cut = i
	}
	return raw[:cut], raw[cut:]
}

// isExternalDocTarget reports destinations that are not relative file paths:
// empty or anchor-only links, root-relative and scheme-qualified URLs.
func isExternalDocTarget(pathPart string) bool {
	if pathPart == "" || strings.HasPrefix(pathPart, "#") ||
		strings.HasPrefix(pathPart, "//") || strings.HasPrefix(pathPart, "/") {
		return true
	}
	if i := strings.IndexByte(pathPart, ':'); i > 0 {
		return true
	}
	return false
}

// resolveDocLinkPath resolves a relative destination against the source
// document's folder and reports whether the result stays inside the collection.
func resolveDocLinkPath(srcRel, pathPart string) (string, bool) {
	decoded, err := url.PathUnescape(pathPart)
	if err != nil {
		decoded = pathPart
	}
	base := path.Dir(filepath.ToSlash(srcRel))
	rel := path.Clean(path.Join(base, decoded))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
		return rel, false
	}
	return rel, true
}

// docRelativeTarget is the slash-separated path from one folder to a target
// inside the collection.
func docRelativeTarget(fromDirRel, targetRel string) string {
	from := filepath.FromSlash(fromDirRel)
	if from == "" {
		from = "."
	}
	rel, err := filepath.Rel(from, filepath.FromSlash(targetRel))
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

// formatDocTarget writes a destination back into Markdown, using angle
// brackets when the path has spaces or parentheses.
func formatDocTarget(target string, angle bool) string {
	if angle || strings.ContainsAny(target, " ()<>") {
		return "<" + target + ">"
	}
	return target
}

// rewriteDocLinks replaces the destination of selected links in place.
func rewriteDocLinks(content string, fn func(docLinkRef) (string, bool)) (string, bool) {
	refs := scanDocLinks(content)
	if len(refs) == 0 {
		return content, false
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, ref := range refs {
		if ref.start < last || ref.end > len(content) {
			continue
		}
		repl, ok := fn(ref)
		if !ok {
			continue
		}
		b.WriteString(content[last:ref.start])
		b.WriteString(repl)
		last = ref.end
		changed = true
	}
	if !changed {
		return content, false
	}
	b.WriteString(content[last:])
	return b.String(), true
}

// rewriteMovedDocLinks updates a moved document's own relative links and
// images so they still point at the same files. moved maps every document path
// that moved in this operation (old -> new) so links between two moved
// documents follow too. Only links that resolve to an existing file or a moved
// document are touched; external links and broken links are left alone.
func rewriteMovedDocLinks(c *collection, content, oldRel, newRel string, moved map[string]string) (string, bool) {
	if c == nil || c.Dir == "" {
		return content, false
	}
	oldBase := path.Dir(filepath.ToSlash(oldRel))
	newBase := path.Dir(filepath.ToSlash(newRel))
	if oldBase == newBase && len(moved) == 0 {
		return content, false
	}
	return rewriteDocLinks(content, func(ref docLinkRef) (string, bool) {
		pathPart, suffix := splitDocTarget(ref.target)
		if isExternalDocTarget(pathPart) {
			return "", false
		}
		target, inside := resolveDocLinkPath(oldRel, pathPart)
		if !inside {
			return "", false
		}
		next, isMoved := moved[target]
		if isMoved {
			target = next
		} else if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(target))); err != nil {
			return "", false
		}
		if oldBase == newBase && !isMoved {
			return "", false
		}
		newTarget := docRelativeTarget(newBase, target)
		if newTarget == "" {
			return "", false
		}
		bare := newTarget + suffix
		if bare == ref.target {
			return "", false
		}
		return formatDocTarget(bare, ref.angle), true
	})
}

// rewriteIncomingDocLinks updates relative links in another document that
// pointed at a document which moved (moved maps old path -> new path).
func rewriteIncomingDocLinks(content, srcRel string, moved map[string]string) (string, bool) {
	if len(moved) == 0 {
		return content, false
	}
	base := path.Dir(filepath.ToSlash(srcRel))
	return rewriteDocLinks(content, func(ref docLinkRef) (string, bool) {
		pathPart, suffix := splitDocTarget(ref.target)
		if isExternalDocTarget(pathPart) {
			return "", false
		}
		target, inside := resolveDocLinkPath(srcRel, pathPart)
		if !inside {
			return "", false
		}
		next, ok := moved[target]
		if !ok {
			return "", false
		}
		newTarget := docRelativeTarget(base, next)
		if newTarget == "" {
			return "", false
		}
		bare := newTarget + suffix
		if bare == ref.target {
			return "", false
		}
		return formatDocTarget(bare, ref.angle), true
	})
}

// docsMovedUnderFolder maps every document under oldFolderPrefix to its path
// under newFolderPrefix, for rewriting links after a folder is renamed or
// moved. It only reports documents the collection holds right now.
func docsMovedUnderFolder(c *collection, oldFolderPrefix, newFolderPrefix string) map[string]string {
	oldPrefix := strings.Trim(filepath.ToSlash(oldFolderPrefix), "/") + "/"
	newPrefix := strings.Trim(filepath.ToSlash(newFolderPrefix), "/")
	if newPrefix == "" || oldPrefix == "/" {
		return nil
	}
	newPrefix += "/"
	moved := map[string]string{}
	for _, d := range allDocs(c) {
		if d == nil || d.Path == "" || !strings.HasPrefix(d.Path, oldPrefix) {
			continue
		}
		moved[d.Path] = newPrefix + strings.TrimPrefix(d.Path, oldPrefix)
	}
	return moved
}

// rewriteDocLinksAfterMove rewrites relative links after files were moved on
// disk: a moved document's own links follow its new folder, and other
// documents' links that pointed at a moved document follow too. c must be
// loaded fresh after the files moved, so every document has its new path and
// its on-disk content. It saves each changed document and reports how many
// documents changed.
func rewriteDocLinksAfterMove(c *collection, moved map[string]string) (int, error) {
	if c == nil || len(moved) == 0 {
		return 0, nil
	}
	oldByNew := make(map[string]string, len(moved))
	for old, next := range moved {
		oldByNew[next] = old
	}
	changed := 0
	for _, d := range allDocs(c) {
		if d == nil || d.Path == "" {
			continue
		}
		if old, ok := oldByNew[d.Path]; ok {
			next, ch := rewriteMovedDocLinks(c, d.Content, old, d.Path, moved)
			if !ch {
				continue
			}
			d.Content = next
			if err := saveDoc(c, d); err != nil {
				return changed, err
			}
			changed++
			continue
		}
		next, ch := rewriteIncomingDocLinks(d.Content, d.Path, moved)
		if !ch {
			continue
		}
		d.Content = next
		if err := saveDoc(c, d); err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

// rewriteDocLinksOnDisk loads c fresh from disk (the files were just renamed or
// moved), rewrites the relative links those moves invalidated and reports how
// many documents changed.
func rewriteDocLinksOnDisk(dir string, moved map[string]string) (int, error) {
	if dir == "" || len(moved) == 0 {
		return 0, nil
	}
	dropCollectionCache(dir)
	fresh, err := loadCollection(dir)
	if err != nil {
		return 0, err
	}
	return rewriteDocLinksAfterMove(fresh, moved)
}

// docLinkIssue is one broken relative link or image found in a document.
type docLinkIssue struct {
	Source string `json:"source"`
	Link   string `json:"link"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

// checkDocLinks scans every document for relative links and images that point
// outside the collection or at a file that does not exist.
func checkDocLinks(c *collection) []docLinkIssue {
	issues := make([]docLinkIssue, 0)
	if c == nil || c.Dir == "" {
		return issues
	}
	for _, d := range allDocs(c) {
		for _, ref := range scanDocLinks(d.Content) {
			pathPart, _ := splitDocTarget(ref.target)
			if pathPart == "" {
				continue
			}
			if strings.HasPrefix(pathPart, "/doc-assets/") {
				if docAssetPath(c, d.Path, pathPart) == "" {
					issues = append(issues, docLinkIssue{Source: d.Path, Link: ref.target, Target: pathPart, Reason: T("目标不存在")})
				}
				continue
			}
			if isExternalDocTarget(pathPart) {
				continue
			}
			target, inside := resolveDocLinkPath(d.Path, pathPart)
			if !inside {
				issues = append(issues, docLinkIssue{Source: d.Path, Link: ref.target, Target: pathPart, Reason: T("越出集合目录")})
				continue
			}
			if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(target))); err != nil {
				issues = append(issues, docLinkIssue{Source: d.Path, Link: ref.target, Target: target, Reason: T("目标不存在")})
			}
		}
	}
	return issues
}

// moveDocWithLinkFix moves one document into targetFolder and rewrites its own
// relative links and images; fixIncoming also rewrites links in other documents
// that pointed at the moved one. It returns how many other documents changed.
// The caller reloads the collection.
func (a *app) moveDocWithLinkFix(c *collection, d *mdDoc, targetFolder string, fixIncoming bool) (int, error) {
	if c == nil || d == nil {
		return 0, errNotFound(T("文档不存在"))
	}
	oldPath := d.Path
	if err := moveDocFile(c, d, targetFolder); err != nil {
		return 0, err
	}
	if oldPath == "" || d.Path == oldPath {
		return 0, nil
	}
	moved := map[string]string{oldPath: d.Path}
	if next, changed := rewriteMovedDocLinks(c, d.Content, oldPath, d.Path, moved); changed {
		d.Content = next
		if err := saveDoc(c, d); err != nil {
			return 0, err
		}
	}
	if !fixIncoming {
		return 0, nil
	}
	changedDocs := 0
	for _, other := range allDocs(c) {
		if other == nil || other == d || other.Path == "" {
			continue
		}
		next, changed := rewriteIncomingDocLinks(other.Content, other.Path, moved)
		if !changed {
			continue
		}
		other.Content = next
		if err := saveDoc(c, other); err != nil {
			return changedDocs, err
		}
		changedDocs++
	}
	return changedDocs, nil
}
