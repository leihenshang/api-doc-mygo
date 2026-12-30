package app

import (
	"encoding/base64"
	"fmt"
	"html"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"api-doc-mygo/internal/redact"
)

// mdImageRE matches a Markdown image. Only the simple inline form is supported:
// the export exists to make a document readable offline, not to be a full
// CommonMark implementation. The destination may contain balanced
// parentheses (a URL with "(" or a dropped javascript: expression), so it
// consumes one level of nested parens rather than stopping at the first ")".
var mdImageRE = regexp.MustCompile(`!\[([^\]]*)\]\(((?:[^()\s]|\([^()]*\))+)(?:\s+"[^"]*")?\)`)

// inlineLocalImages replaces local image links with data URIs, so the exported
// HTML is one self-contained file. A link that cannot be read is left alone
// (with its alt text) rather than silently dropped.
func inlineLocalImages(markdown, docDir string) (string, int) {
	inlined := 0
	out := mdImageRE.ReplaceAllStringFunc(markdown, func(m string) string {
		sub := mdImageRE.FindStringSubmatch(m)
		alt, src := sub[1], sub[2]
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") ||
			strings.HasPrefix(src, "data:") || strings.HasPrefix(src, "/") {
			return m
		}
		path := filepath.Join(docDir, filepath.FromSlash(src))
		// A "../" in a document must not pull a file from outside the
		// collection into the exported HTML: the export is a file people send
		// to others, and the image would carry whatever the path pointed at.
		if !redact.Under(filepath.Clean(path), filepath.Clean(docDir)) {
			return "**[" + alt + "]**"
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return "**[" + alt + "]**"
		}
		mt := mime.TypeByExtension(filepath.Ext(path))
		if mt == "" {
			mt = "application/octet-stream"
		}
		inlined++
		return fmt.Sprintf("![%s](data:%s;base64,%s)", alt, mt, base64.StdEncoding.EncodeToString(b))
	})
	return out, inlined
}

// inlineDocImages replaces the local images of a document with data URIs for
// offline export, resolving both relative links (against the document's
// folder) and the app's `/doc-assets/<hash>` references (against the
// collection's assets/ directory). Anything it cannot resolve stays literal
// and degrades to alt text in the rendered HTML.
func inlineDocImages(markdown string, col *collection, docPath string) (string, int) {
	if col == nil || col.Dir == "" {
		return markdown, 0
	}
	inlined := 0
	out := mdImageRE.ReplaceAllStringFunc(markdown, func(m string) string {
		sub := mdImageRE.FindStringSubmatch(m)
		alt, src := sub[1], sub[2]
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:") {
			return m
		}
		var path string
		if strings.HasPrefix(src, docAssetURLPrefix) {
			path = docAssetPath(col, docPath, src)
		} else if strings.HasPrefix(src, "/") {
			// Root-relative paths other than /doc-assets/ are not ours.
			return m
		} else {
			path = docAssetPath(col, docPath, src)
		}
		if path == "" {
			return "**[" + alt + "]**"
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return "**[" + alt + "]**"
		}
		mt := mime.TypeByExtension(filepath.Ext(path))
		if mt == "" {
			mt = "application/octet-stream"
		}
		inlined++
		return fmt.Sprintf("![%s](data:%s;base64,%s)", alt, mt, base64.StdEncoding.EncodeToString(b))
	})
	return out, inlined
}

// markdownToHTML renders the subset the documents use: headings, fenced code,
// tables, lists, images, bold and inline code. Anything else stays as a
// paragraph, which is a readable fallback.
func markdownToHTML(markdown string) string {
	lines := strings.Split(markdown, "\n")
	var b strings.Builder
	inCode := false
	codeLang := ""
	var code strings.Builder
	listTag := ""
	closeList := func() {
		if listTag != "" {
			b.WriteString("</" + listTag + ">\n")
			listTag = ""
		}
	}
	inQuote := false
	closeQuote := func() {
		if inQuote {
			b.WriteString("</blockquote>\n")
			inQuote = false
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				b.WriteString(codeBlock(code.String(), codeLang))
				code.Reset()
				inCode = false
				codeLang = ""
			} else {
				closeList()
				closeQuote()
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			}
			continue
		}
		if inCode {
			code.WriteString(line)
			code.WriteString("\n")
			continue
		}
		if trimmed == "" {
			closeList()
			closeQuote()
			continue
		}
		if level, title, ok := mdHeading(trimmed); ok {
			closeList()
			closeQuote()
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, mdInline(title), level)
			continue
		}
		// Blockquotes keep their paragraphs and close on the first line that
		// is not a quote; the CSS for them existed but nothing emitted them.
		if strings.HasPrefix(trimmed, ">") {
			closeList()
			if !inQuote {
				b.WriteString("<blockquote>\n")
				inQuote = true
			}
			if q := strings.TrimSpace(strings.TrimPrefix(trimmed, ">")); q != "" {
				b.WriteString("<p>" + mdInline(q) + "</p>\n")
			}
			continue
		}
		// A table needs its separator row to be recognised as one.
		if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1]) {
			closeList()
			closeQuote()
			html, next := mdTable(lines, i)
			b.WriteString(html)
			i = next - 1
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			closeQuote()
			if listTag != "ul" {
				closeList()
				b.WriteString("<ul>\n")
				listTag = "ul"
			}
			item := strings.TrimSpace(trimmed[2:])
			// GFM task list item: "- [x] done" / "- [ ] todo".
			switch {
			case strings.HasPrefix(item, "[x] ") || strings.HasPrefix(item, "[X] "):
				b.WriteString("<li><input type=\"checkbox\" checked disabled> " + mdInline(strings.TrimSpace(item[4:])) + "</li>\n")
			case strings.HasPrefix(item, "[ ] "):
				b.WriteString("<li><input type=\"checkbox\" disabled> " + mdInline(strings.TrimSpace(item[4:])) + "</li>\n")
			default:
				b.WriteString("<li>" + mdInline(item) + "</li>\n")
			}
			continue
		}
		if marker, rest := splitOrdered(trimmed); marker != "" {
			closeQuote()
			if listTag != "ol" {
				closeList()
				b.WriteString("<ol>\n")
				listTag = "ol"
			}
			b.WriteString("<li>" + mdInline(rest) + "</li>\n")
			continue
		}
		closeList()
		closeQuote()
		b.WriteString("<p>" + mdInline(trimmed) + "</p>\n")
	}
	if inCode {
		b.WriteString(codeBlock(code.String(), codeLang))
	}
	closeList()
	closeQuote()
	return b.String()
}

// codeBlock emits a fenced block; the language becomes a class so a reader's
// syntax highlighter can pick it up, and unknown words are reduced to letters,
// digits and +#-_ so the attribute cannot carry markup.
func codeBlock(code, info string) string {
	class := ""
	if lang := fenceLanguage(info); lang != "" {
		class = ` class="language-` + lang + `"`
	}
	return "<pre><code" + class + ">" + html.EscapeString(code) + "</code></pre>\n"
}

func fenceLanguage(info string) string {
	fields := strings.Fields(info)
	if len(fields) == 0 {
		return ""
	}
	var out strings.Builder
	for _, r := range strings.ToLower(fields[0]) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' || r == '#' || r == '-' || r == '_' {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func mdHeading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(line) || line[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(line[level:]), true
}

func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") {
		return false
	}
	for _, cell := range strings.Split(strings.Trim(t, "|"), "|") {
		c := strings.TrimSpace(cell)
		if c == "" || strings.Trim(c, "-:") != "" {
			return false
		}
	}
	return true
}

// mdTable renders a pipe table and returns the line after it.
func mdTable(lines []string, start int) (string, int) {
	var b strings.Builder
	head := splitTableCells(lines[start])
	b.WriteString("<table><thead><tr>")
	for _, c := range head {
		b.WriteString("<th>" + mdInline(c) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>\n")
	i := start + 2
	for ; i < len(lines); i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			break
		}
		b.WriteString("<tr>")
		for _, c := range splitTableCells(lines[i]) {
			b.WriteString("<td>" + mdInline(c) + "</td>")
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody></table>\n")
	return b.String(), i
}

// splitTableCells splits on unescaped pipes and drops the escape, so a value
// that contains "|" (ExportMarkdownScope writes it as "\|") stays in one cell
// instead of shifting every later column.
func splitTableCells(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	var cur strings.Builder
	escaped := false
	for _, r := range s {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

var (
	mdBoldRE   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalicRE = regexp.MustCompile(`(^|[^*\w])\*([^*\s][^*]*?)\*([^*\w]|$)`)
	mdStrikeRE = regexp.MustCompile(`~~([^~]+)~~`)
	mdCodeRE   = regexp.MustCompile("`([^`]+)`")
	// mdLinkRE matches a link destination with one level of balanced parens,
	// so "[x](javascript:alert(1))" keeps its whole destination (and is then
	// dropped by safeURL) instead of leaving a stray ")" in the output.
	mdLinkRE = regexp.MustCompile(`\[([^\]]+)\]\(((?:[^()\s]|\([^()]*\))+)\)`)
)

// mdInline escapes first, then adds the inline markup, so a value containing
// "<script>" is text and not an element. Links and images keep their href only
// when the scheme is safe: a document opened from a local file must not become
// a javascript: launcher.
func mdInline(s string) string {
	s = html.EscapeString(s)
	// Inline code is taken out first: emphasis markers inside a code span are
	// literal text, and replacing bold before code turned `**x**` into
	// <code><strong>x</strong></code>.
	var codes []string
	s = mdCodeRE.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+m[1:len(m)-1]+"</code>")
		return "\x00CODE" + itoa(len(codes)-1) + "\x00"
	})
	s = mdStrikeRE.ReplaceAllString(s, "<del>$1</del>")
	s = mdBoldRE.ReplaceAllString(s, "<strong>$1</strong>")
	s = mdItalicRE.ReplaceAllString(s, "$1<em>$2</em>$3")
	s = mdImageRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := mdImageRE.FindStringSubmatch(m)
		if len(sub) < 3 || !safeImageURL(sub[2]) {
			return sub[1]
		}
		return `<img alt="` + sub[1] + `" src="` + sub[2] + `">`
	})
	s = mdLinkRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := mdLinkRE.FindStringSubmatch(m)
		if len(sub) < 3 || !safeURL(sub[2]) {
			return sub[1]
		}
		// The target came through html.EscapeString, so a literal " is &#34;,
		// which does NOT end the attribute when a conforming parser decodes it.
		// Verified with golang.org/x/net/html: it stays inside href. This is
		// defence in depth for parsers that behave differently, not a fix for
		// an exploitable injection — safeURL already rejects javascript:.
		return `<a href="` + escapeAttr(sub[2]) + `">` + sub[1] + `</a>`
	})
	for i, c := range codes {
		s = strings.ReplaceAll(s, "\x00CODE"+itoa(i)+"\x00", c)
	}
	return s
}

// safeURL reports whether a link can keep its href. A colon before the first
// slash, question mark or fragment is a scheme; only http, https and mailto
// are allowed. Relative links and fragments have no scheme.
func safeURL(u string) bool {
	low := strings.ToLower(strings.TrimSpace(u))
	if low == "" {
		return false
	}
	if strings.HasPrefix(low, "#") || strings.HasPrefix(low, "/") ||
		strings.HasPrefix(low, "./") || strings.HasPrefix(low, "../") {
		return true
	}
	i := strings.Index(low, ":")
	if i < 0 {
		return true
	}
	if j := strings.IndexAny(low, "/?#"); j >= 0 && j < i {
		return true
	}
	switch low[:i] {
	case "http", "https", "mailto":
		return true
	}
	return false
}

// safeImageURL allows what a document can display offline plus the same safe
// schemes as links; data: is limited to images.
func safeImageURL(u string) bool {
	low := strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(low, "data:image/") || safeURL(u)
}

// docHTMLDocument wraps rendered markdown in a printable page.
func docHTMLDocument(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + html.EscapeString(title) +
		`</title><style>
body{max-width:900px;margin:40px auto;font:16px/1.7 system-ui,-apple-system,"Segoe UI",sans-serif;padding:0 20px;color:#1f2328}
h1,h2,h3{line-height:1.3;margin:1.4em 0 .5em}
pre{background:#f6f8fa;padding:12px;border-radius:6px;overflow:auto}
code{font-family:ui-monospace,SFMono-Regular,monospace;font-size:.92em}
table{border-collapse:collapse;width:100%;margin:1em 0}
th,td{border:1px solid #d0d7de;padding:6px 10px;text-align:left}
th{background:#f6f8fa}
img{max-width:100%}
blockquote{border-left:4px solid #d0d7de;margin:0;padding-left:12px;color:#59636e}
@media print{body{margin:0}}
</style></head><body>` + body + `</body></html>`
}

// escapeAttr is the attribute-value encoding for the MD-rendered links. It
// turns stray quotes into an inert form (the target is already escaped once by
// html.EscapeString, which leaves &#34; inside the value).
func escapeAttr(s string) string {
	s = strings.ReplaceAll(s, `"`, "%22")
	s = strings.ReplaceAll(s, "'", "%27")
	return s
}
