package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarkdownToHTML(t *testing.T) {
	md := `# 标题

段落 **加粗** 与 ` + "`代码`" + `。

- 一
- 二

| 名称 | 说明 |
| --- | --- |
| a | b |

` + "```json\n{\"a\":1}\n```" + `
`
	out := markdownToHTML(md)
	for _, want := range []string{
		"<h1>标题</h1>", "<strong>加粗</strong>", "<code>代码</code>",
		"<ul>", "<li>一</li>", "<table>", "<th>名称</th>", "<td>b</td>",
		"<pre><code class=\"language-json\">", "&#34;a&#34;:1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered HTML missing %q:\n%s", want, out)
		}
	}
	// Raw HTML in the source is text, not markup.
	if strings.Contains(markdownToHTML("<script>alert(1)</script>"), "<script>alert") {
		t.Error("raw HTML was not escaped")
	}
}

// Local images become data URIs so the exported file works offline; a missing
// image degrades to its alt text instead of a broken link.
func TestInlineLocalImages(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nfake")
	if err := os.WriteFile(filepath.Join(dir, "assets", "a.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	md := "![示意图](./assets/a.png)\n\n![缺失](./assets/missing.png)\n\n![远端](https://example.com/x.png)"
	out, n := inlineLocalImages(md, dir)
	if n != 1 {
		t.Fatalf("inlined = %d", n)
	}
	if !strings.Contains(out, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(png)) {
		t.Errorf("image not inlined: %s", out)
	}
	if !strings.Contains(out, "**[缺失]**") {
		t.Errorf("missing image should degrade to alt text: %s", out)
	}
	if !strings.Contains(out, "https://example.com/x.png") {
		t.Errorf("remote image should be untouched: %s", out)
	}
}
