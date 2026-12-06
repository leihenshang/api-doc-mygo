package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func siteFixture() (*Request, *Request, *mdDoc) {
	r1 := &Request{
		ID: "用户中心/创建用户.yml", Name: "创建用户", Method: "POST",
		URL: "{{host}}/api/users?x=1&y=2", Summary: "创建用户。",
		Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
		BodyType: "json", BodyRaw: `{"name":"张三"}`,
		Fields: []Field{{Name: "name", Type: "string", Required: true, Example: "张三"}},
		Docs:   "## 说明\n\n> 注意大小写\n\n1. 第一步\n",
		Folder: "用户中心",
	}
	r2 := &Request{
		ID: "用户中心/子分组/删除用户.yml", Name: "删除用户", Method: "DELETE",
		URL: "{{host}}/api/users/1", Folder: "用户中心/子分组",
	}
	d := &mdDoc{ID: "d1", Name: "快速开始", Path: "docs/快速开始.md", Folder: "用户中心",
		Content: "# 快速开始\n\n先读这里。"}
	return r1, r2, d
}

// TestCollectionHTMLSiteNavigates checks the shape the user asked for: a
// collection-like tree on the left, one pane on the right, the first pane
// active, and script wiring that switches panes (including from the hash).
func TestCollectionHTMLSiteNavigates(t *testing.T) {
	r1, r2, d := siteFixture()
	out := collectionHTMLExport("示例集合", t.TempDir(), []*Request{r1, r2}, []*mdDoc{d})

	for _, want := range []string{
		`<aside class="side">`, `<nav id="nav"`, `<div class="brand">示例集合</div>`,
		`data-target="p1"`, `data-target="p2"`, `data-target="d1"`,
		`<section class="page active" id="p1">`,
		`<section class="page" id="p2">`,
		`<section class="page" id="d1">`,
		`<div class="group-title">用户中心</div>`,
		`<div class="group-title">子分组</div>`,
		`addEventListener("click"`, `location.hash`,
		`<span class="badge m-post">POST</span>`,
		`<span class="badge m-delete">DELETE</span>`,
		`<span class="badge">MD</span>`,
		`<h1>创建用户</h1>`,
		`<code>POST {{host}}/api/users?x=1&amp;y=2</code>`,
		`<td>Content-Type</td>`,
		`<td>张三</td>`,
		`<h2>说明</h2>`,
		`<blockquote>`,
		`<ol>`,
		`先读这里。`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("site lacks %q", want)
		}
	}
	// The document's leading H1 repeats the pane title, so only the header may
	// carry it: a duplicated <h1> reads as a second page title.
	if n := strings.Count(out, "<h1>快速开始</h1>"); n != 1 {
		t.Errorf("repeated doc title rendered %d times, want 1", n)
	}
}

// TestCollectionHTMLSiteEscapesAndSanitizes keeps user text out of markup and
// links out of script schemes, while escaped table pipes stay in one cell.
func TestCollectionHTMLSiteEscapesAndSanitizes(t *testing.T) {
	r := &Request{
		Name: "创建 <script>alert(1)</script>", Method: "POST",
		URL: "https://example.com/?a=1&b=2", BodyType: "json",
		BodyRaw: `{"x":"<script>alert(1)</script>"}`,
		Docs:    "| 值 | 说明 |\n| --- | --- |\n| a\\|b | 管道 |\n\n[危险](javascript:alert(1)) [正常](https://example.com/a?b=1&c=2)\n",
	}
	out := collectionHTMLExport("集合 <A>", t.TempDir(), []*Request{r}, nil)

	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Error("user text reached the page as a script element")
	}
	for _, want := range []string{
		`创建 &lt;script&gt;alert(1)&lt;/script&gt;`,
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		`<td>a|b</td>`,
		`href="https://example.com/a?b=1&amp;c=2"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("site lacks %q", want)
		}
	}
	if strings.Contains(out, "javascript:") {
		t.Error("javascript: link survived in the exported site")
	}
	if strings.Contains(out, "<td>a</td>") {
		t.Error("escaped pipe split the table cell")
	}
}

// TestCollectionHTMLSiteInlinesImages keeps the site one file: a document image
// becomes a data URI, and a missing one degrades to its alt text.
func TestCollectionHTMLSiteInlinesImages(t *testing.T) {
	dir := t.TempDir()
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "pic.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	d := &mdDoc{Name: "图示", Path: "docs/图示.md", Folder: "文档",
		Content: "![示意图](pic.png)\n\n![缺失](gone.png)\n"}
	out := collectionHTMLExport("集合", dir, nil, []*mdDoc{d})
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Error("local image was not inlined")
	}
	if strings.Contains(out, `src="pic.png"`) || strings.Contains(out, `src="gone.png"`) {
		t.Error("site still references a local image file")
	}
	if !strings.Contains(out, "缺失") {
		t.Error("missing image lost its alt text")
	}
}

// TestCollectionHTMLSiteIsSelfContained guards the "copy one file" promise.
func TestCollectionHTMLSiteIsSelfContained(t *testing.T) {
	_, _, d := siteFixture()
	out := collectionHTMLExport("集合", t.TempDir(), nil, []*mdDoc{d})
	for _, bad := range []string{"<link ", `<script src=`, `src="http`} {
		if strings.Contains(out, bad) {
			t.Errorf("self-contained site contains %q", bad)
		}
	}
	if !strings.Contains(out, "<style>") || !strings.Contains(out, "<script>") {
		t.Error("site lost its inline style or script")
	}
}

// TestCollectionHTMLSiteOnlyShowsSelection keeps unselected entries out.
func TestCollectionHTMLSiteOnlyShowsSelection(t *testing.T) {
	_, r2, _ := siteFixture()
	out := collectionHTMLExport("集合", t.TempDir(), []*Request{r2}, nil)
	if strings.Contains(out, "创建用户") || strings.Contains(out, "快速开始") {
		t.Error("unselected request or document leaked into the export")
	}
	if !strings.Contains(out, "删除用户") {
		t.Error("selected request missing")
	}
}
