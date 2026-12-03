package main

import (
	"encoding/base64"
	"fmt"
	"html"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// mdImageRE matches a Markdown image. Only the simple inline form is supported:
// the export exists to make a document readable offline, not to be a full
// CommonMark implementation.
var mdImageRE = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)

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
	inCode, inList := false, false
	var code strings.Builder

	closeList := func() {
		if inList {
			b.WriteString("</ul>\n")
			inList = false
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				b.WriteString("<pre><code>" + html.EscapeString(code.String()) + "</code></pre>\n")
				code.Reset()
				inCode = false
			} else {
				closeList()
				inCode = true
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
			continue
		}
		if level, title, ok := mdHeading(trimmed); ok {
			closeList()
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, mdInline(title), level)
			continue
		}
		// A table needs its separator row to be recognised as one.
		if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1]) {
			closeList()
			html, next := mdTable(lines, i)
			b.WriteString(html)
			i = next - 1
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			if !inList {
				b.WriteString("<ul>\n")
				inList = true
			}
			b.WriteString("<li>" + mdInline(strings.TrimSpace(trimmed[2:])) + "</li>\n")
			continue
		}
		closeList()
		b.WriteString("<p>" + mdInline(trimmed) + "</p>\n")
	}
	if inCode {
		b.WriteString("<pre><code>" + html.EscapeString(code.String()) + "</code></pre>\n")
	}
	closeList()
	return b.String()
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
	cells := func(line string) []string {
		parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}
	head := cells(lines[start])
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
		for _, c := range cells(lines[i]) {
			b.WriteString("<td>" + mdInline(c) + "</td>")
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody></table>\n")
	return b.String(), i
}

var (
	mdBoldRE = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdCodeRE = regexp.MustCompile("`([^`]+)`")
	mdLinkRE = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
)

// mdInline escapes first, then adds the inline markup, so a value containing
// "<script>" is text and not an element.
func mdInline(s string) string {
	s = html.EscapeString(s)
	s = mdBoldRE.ReplaceAllString(s, "<strong>$1</strong>")
	s = mdCodeRE.ReplaceAllString(s, "<code>$1</code>")
	s = mdImageRE.ReplaceAllString(s, `<img alt="$1" src="$2">`)
	s = mdLinkRE.ReplaceAllString(s, `<a href="$2">$1</a>`)
	return s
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
