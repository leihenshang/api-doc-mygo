package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAPIHTMLExportEndToEnd is the "接口导出 HTML" path: the collection export
// builds a navigable site, so a reader can pick a request from the tree instead
// of scrolling one long page. The assertions cover escaping, tables, fenced
// code with its language, block quotes and ordered steps.
func TestAPIHTMLExportEndToEnd(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	r := c.Folders[0].Requests[0]
	r.Name = "创建 <用户>"
	r.Method = "POST"
	r.URL = "{{host}}/api/users?x=1&y=2"
	r.Summary = "含 <b> 与 & 符号"
	r.Headers = []KV{{Name: "X-Note", Value: "a|b", Enabled: true}}
	r.BodyType = "json"
	r.BodyRaw = `{"name":"<script>alert(1)</script>"}`
	r.Fields = []Field{{Name: "name", Type: "string", Required: true, Example: "张三|李四"}}
	r.Docs = "## 说明\n\n> 注意 <script>\n\n1. 第一步\n2. 第二步\n\n| 列 | 值 |\n| --- | --- |\n| a\\|b | c |\n"
	r.RespDoc = &respDoc{
		Status: 200, ContentType: "application/json", Type: "object",
		Sample:  `{"ok":true}`,
		Params:  []respParam{{FieldName: "ok", Type: "boolean", Required: true, Description: "是否成功 | 布尔", Example: "true"}},
		Headers: []KV{{Name: "X-Trace", Value: "t-1", Enabled: true}},
	}

	out := collectionHTMLExport("集合 <A>", t.TempDir(), []*Request{r}, nil)

	for _, want := range []string{
		"<!doctype html>",
		`<meta charset="utf-8">`,
		"<title>集合 &lt;A&gt;</title>",
		`<aside class="side">`,
		`data-target="p1"`,
		`<section class="page active" id="p1">`,
		"<h1>创建 &lt;用户&gt;</h1>",
		`<pre><code class="language-json">`,
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"<blockquote>",
		"<ol>",
		"<li>第一步</li>",
		"<td>张三|李四</td>",
		"<td>a|b</td>",
		"<td>X-Note</td>",
		// Response documentation travels with the exported page.
		"<h3>响应</h3>",
		"<strong>响应字段</strong>",
		"<td>ok</td>",
		"<td>boolean</td>",
		"<td>是否成功 | 布尔</td>",
		"<strong>响应头</strong>",
		"<td>X-Trace</td>",
		"<strong>响应示例</strong>",
		"&#34;ok&#34;:true",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("exported HTML lacks %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Error("request body was not escaped: a <script> element reached the page")
	}
	if strings.Contains(out, "<td>张三</td>") {
		t.Error("field example containing a pipe was split into two cells")
	}
	if strings.Contains(out, "<td>a</td>") {
		t.Error("escaped pipe in the docs table was treated as a cell separator")
	}
	if strings.Contains(out, "<td>是否成功 </td>") {
		t.Error("response description containing a pipe was split into two cells")
	}
}

// TestHTMLExportSanitizesLinks keeps Markdown links from becoming script
// vectors: only schemes a document can safely carry keep their href.
func TestHTMLExportSanitizesLinks(t *testing.T) {
	out := markdownToHTML("[危险](javascript:alert(1)) [正常](https://example.com/a?b=1&c=2) [相对](./doc.md)\n")
	if strings.Contains(out, "javascript:") {
		t.Errorf("javascript: link survived: %s", out)
	}
	if !strings.Contains(out, "危险") {
		t.Errorf("unsafe link lost its text: %s", out)
	}
	if !strings.Contains(out, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Errorf("safe https link not preserved: %s", out)
	}
	if !strings.Contains(out, `href="./doc.md"`) {
		t.Errorf("relative link not preserved: %s", out)
	}
}

// TestHTMLExportInlinesLocalImages covers the "one file, still readable after
// it is copied" promise, including a missing image that must not leave a broken
// <img> behind.
func TestHTMLExportInlinesLocalImages(t *testing.T) {
	dir := t.TempDir()
	// 1×1 transparent PNG.
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	out, inlined := docExportHTML("图", "![示意图](pic.png)\n\n![缺失](gone.png)\n", dir)
	if inlined != 1 {
		t.Fatalf("inlined = %d, want 1", inlined)
	}
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Error("local image was not inlined")
	}
	if strings.Contains(out, `src="pic.png"`) {
		t.Error("image still points at a local file")
	}
	if strings.Contains(out, `src="gone.png"`) {
		t.Error("missing image left a broken <img>")
	}
	if !strings.Contains(out, "缺失") {
		t.Error("missing image lost its alt text")
	}
}

// TestHTMLDocumentEscapesTitle keeps quotes and angle brackets out of <title>.
func TestHTMLDocumentEscapesTitle(t *testing.T) {
	out := docHTMLDocument(`A<B>"C"`, "<p>x</p>")
	if strings.Contains(out, "<title>A<B>") {
		t.Errorf("title not escaped: %s", out)
	}
	if !strings.Contains(out, "<title>A&lt;B&gt;&#34;C&#34;</title>") {
		t.Errorf("title escaped differently than html.EscapeString: %s", out)
	}
}

// TestHTMLExportUnclosedFenceStillRenders makes sure a half-written document
// exports its code instead of dropping everything after the fence.
func TestHTMLExportUnclosedFenceStillRenders(t *testing.T) {
	out := markdownToHTML("```go\nfunc main() {}\n")
	if !strings.Contains(out, "func main()") {
		t.Errorf("unclosed fence lost its code: %s", out)
	}
	if !strings.Contains(out, `class="language-go"`) {
		t.Errorf("unclosed fence lost its language: %s", out)
	}
}
