package app

import (
	"fmt"
	"html"
	"path/filepath"
	"strings"
)

// collectionHTMLExport renders the selected requests and documents as one
// self-contained, navigable page: a collection tree on the left and one
// content pane per entry on the right. It replaces the old single-scroll
// document so a reader can jump straight to an interface instead of searching
// a long page.
func collectionHTMLExport(title, baseDir string, reqs []*Request, docs []*mdDoc) string {
	pages := make([]*htmlPage, 0, len(reqs)+len(docs))
	for i, r := range reqs {
		if r == nil {
			continue
		}
		dir := baseDir
		if r.Root != "" {
			dir = r.Root
		}
		markdown, _ := inlineLocalImages(requestBodyMarkdown(r), pageDir(dir, r.ID))
		pages = append(pages, &htmlPage{
			ID:     fmt.Sprintf("p%d", i+1),
			Name:   r.Name,
			Kind:   "req",
			Method: strings.ToUpper(strings.TrimSpace(r.Method)),
			Folder: strings.Trim(r.Folder, "/"),
			Body:   markdownToHTML(markdown),
		})
	}
	for i, d := range docs {
		if d == nil {
			continue
		}
		markdown := stripDocTitleIfRepeated(d.Content, d.Name)
		// Resolve `/doc-assets/<hash>` (the form the app stores) as well as
		// relative links: inlineLocalImages alone drops the former.
		col := collectionAtDir(baseDir, docs)
		if col != nil {
			markdown, _ = inlineDocImages(markdown, col, d.Path)
		} else {
			markdown, _ = inlineLocalImages(markdown, pageDir(baseDir, d.Path))
		}
		pages = append(pages, &htmlPage{
			ID:     fmt.Sprintf("d%d", i+1),
			Name:   d.Name,
			Kind:   "doc",
			Folder: strings.Trim(d.Folder, "/"),
			Body:   markdownToHTML(markdown),
		})
	}
	return htmlSiteDocument(title, pages)
}

// pageDir resolves the directory a request or document lives in, so relative
// image links still inline when the export runs from another directory.
func pageDir(base, rel string) string {
	if base == "" {
		return ""
	}
	if strings.TrimSpace(rel) == "" {
		return base
	}
	return filepath.Dir(filepath.Join(base, filepath.FromSlash(rel)))
}

// stripDocTitleIfRepeated drops a leading H1 that just repeats the pane title;
// the pane header already shows the name, so keeping both reads as a duplicate.
func stripDocTitleIfRepeated(markdown, name string) string {
	lines := strings.Split(markdown, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") && strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")) == name {
			return strings.Join(lines[i+1:], "\n")
		}
		break
	}
	return markdown
}

// collectionAtDir builds a synthetic collection for image resolution when the
// caller only passed the base directory (collectionHTMLExport takes a dir, not
// a *collection). Relative links still resolve against docs[0] when no asset
// reference is present.
func collectionAtDir(baseDir string, docs []*mdDoc) *collection {
	if baseDir == "" {
		return nil
	}
	return &collection{Dir: baseDir}
}

type htmlPage struct {
	ID     string
	Name   string
	Kind   string // req | doc
	Method string // upper case, empty for documents
	Folder string
	Body   string
}

type htmlNav struct {
	Name     string
	Children []*htmlNav
	Pages    []*htmlPage
	seen     map[string]*htmlNav
}

func (n *htmlNav) child(name string) *htmlNav {
	if n.seen == nil {
		n.seen = map[string]*htmlNav{}
	}
	if c, ok := n.seen[name]; ok {
		return c
	}
	c := &htmlNav{Name: name}
	n.seen[name] = c
	n.Children = append(n.Children, c)
	return c
}

func buildHTMLNav(pages []*htmlPage) *htmlNav {
	root := &htmlNav{}
	for _, p := range pages {
		node := root
		for _, seg := range strings.Split(strings.Trim(p.Folder, "/"), "/") {
			if seg = strings.TrimSpace(seg); seg != "" {
				node = node.child(seg)
			}
		}
		node.Pages = append(node.Pages, p)
	}
	return root
}

func htmlSiteDocument(title string, pages []*htmlPage) string {
	nav := buildHTMLNav(pages)
	var sidebar, main strings.Builder
	renderHTMLNav(&sidebar, nav)
	for _, p := range pages {
		active := ""
		if p.ID == pages[0].ID {
			active = " active"
		}
		main.WriteString(`<section class="page` + active + `" id="` + p.ID + `">`)
		main.WriteString(`<header class="pane-head">` + htmlBadge(p) + `<h1>` + html.EscapeString(p.Name) + `</h1></header>`)
		main.WriteString(p.Body)
		main.WriteString("</section>\n")
	}
	if len(pages) == 0 {
		sidebar.WriteString(`<p class="empty">没有可导出的请求或文档。</p>`)
		main.WriteString(`<p class="empty">没有可导出的请求或文档。</p>`)
	}
	return `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>` + html.EscapeString(title) + `</title>
<style>
*{box-sizing:border-box}
body{margin:0;padding:0;font:15px/1.7 "HarmonyOS Sans SC",system-ui,-apple-system,"Segoe UI",sans-serif;color:#1f2328;background:#fff}
.shell{display:flex;min-height:100vh}
.side{width:300px;flex:0 0 300px;height:100vh;position:sticky;top:0;display:flex;flex-direction:column;background:#f6f8fa;border-right:1px solid #d0d7de}
.brand{padding:18px 16px 12px;font-weight:600;font-size:15px;line-height:1.4;border-bottom:1px solid #d0d7de}
.filter{padding:10px 12px}
.filter input{width:100%;padding:7px 10px;border:1px solid #d0d7de;border-radius:6px;font:inherit;font-size:13px;background:#fff}
nav{flex:1;overflow:auto;padding:6px 8px 24px}
.tree{list-style:none;margin:0;padding:0}
.tree .tree{margin-left:10px;padding-left:6px;border-left:1px solid #d0d7de}
.group-title{padding:10px 8px 4px;font-size:11px;letter-spacing:.04em;text-transform:uppercase;color:#59636e}
.item{display:flex;width:100%;align-items:center;gap:8px;padding:7px 8px;border:0;border-radius:6px;background:none;font:inherit;font-size:13px;color:#1f2328;text-align:left;cursor:pointer}
.item:hover{background:#eaeef2}
.item.active{background:#dbeafe;color:#1d4ed8;font-weight:600}
.badge{flex:0 0 auto;min-width:40px;padding:2px 4px;border-radius:4px;font:600 10px/1.4 ui-monospace,SFMono-Regular,monospace;text-align:center;background:#eaeef2;color:#57606a}
.m-get{background:#dcfce7;color:#166534}.m-post{background:#dbeafe;color:#1d4ed8}.m-put{background:#ffedd5;color:#9a3412}.m-delete{background:#fee2e2;color:#b91c1c}.m-patch{background:#f3e8ff;color:#6b21a8}
main{flex:1;min-width:0;padding:36px 40px;max-width:980px}
.page{display:none}.page.active{display:block}
.pane-head{display:flex;align-items:center;gap:10px;margin:0 0 20px;padding-bottom:12px;border-bottom:1px solid #d0d7de}
.pane-head h1{font-size:22px;line-height:1.3;margin:0}
h2,h3{line-height:1.35;margin:1.4em 0 .5em}
p{margin:.6em 0}
code{font-family:ui-monospace,SFMono-Regular,monospace;font-size:.92em}
pre{background:#f6f8fa;padding:12px;border-radius:6px;overflow:auto}
pre code{font-size:12.5px}
table{border-collapse:collapse;width:100%;margin:1em 0}
th,td{border:1px solid #d0d7de;padding:6px 10px;text-align:left;vertical-align:top}
th{background:#f6f8fa}
img{max-width:100%}
blockquote{border-left:4px solid #d0d7de;margin:1em 0;padding-left:12px;color:#59636e}
a{color:#2563eb}
.empty{padding:24px;color:#59636e}
@media(max-width:760px){
 .shell{display:block}
 .side{position:static;width:auto;height:auto;border-right:0;border-bottom:1px solid #d0d7de}
 nav{max-height:38vh}
 main{padding:20px}
}
@media print{.side{display:none}.page{display:block}main{max-width:none;padding:0}}
</style></head>
<body><div class="shell">
<aside class="side">
<div class="brand">` + html.EscapeString(title) + `</div>
<div class="filter"><input id="filter" type="search" placeholder="筛选接口与文档" aria-label="筛选接口与文档"></div>
<nav id="nav" aria-label="接口目录">` + sidebar.String() + `</nav>
</aside>
<main id="main">` + main.String() + `</main>
</div>
<script>
(function () {
  var pages = Array.prototype.slice.call(document.querySelectorAll(".page"));
  var items = Array.prototype.slice.call(document.querySelectorAll(".item"));
  function show(id, remember) {
    if (!id || !document.getElementById(id)) return;
    pages.forEach(function (p) { p.classList.toggle("active", p.id === id); });
    items.forEach(function (i) { i.classList.toggle("active", i.dataset.target === id); });
    if (remember !== false) history.replaceState(null, "", "#" + id);
    window.scrollTo(0, 0);
  }
  items.forEach(function (item) {
    item.addEventListener("click", function () { show(item.dataset.target); });
  });
  var start = decodeURIComponent(location.hash.slice(1));
  show(start || (pages[0] && pages[0].id), false);
  var filter = document.getElementById("filter");
  if (filter) filter.addEventListener("input", function () {
    var q = filter.value.trim().toLowerCase();
    items.forEach(function (i) { i.hidden = q !== "" && i.textContent.toLowerCase().indexOf(q) < 0; });
    document.querySelectorAll(".group").forEach(function (g) {
      var any = Array.prototype.some.call(g.querySelectorAll(".item"), function (i) { return !i.hidden; });
      g.hidden = !any;
    });
  });
})();
</script>
</body></html>`
}

func htmlBadge(p *htmlPage) string {
	if p == nil {
		return ""
	}
	if p.Kind == "doc" {
		return `<span class="badge">MD</span>`
	}
	method := p.Method
	if method == "" {
		method = "REQ"
	}
	class := "m-" + strings.ToLower(method)
	switch strings.ToLower(method) {
	case "get", "post", "put", "delete", "patch":
	default:
		class = "badge"
	}
	if class == "badge" {
		return `<span class="badge">` + html.EscapeString(method) + `</span>`
	}
	return `<span class="badge ` + class + `">` + html.EscapeString(method) + `</span>`
}

func renderHTMLNav(b *strings.Builder, n *htmlNav) {
	b.WriteString(`<ul class="tree">`)
	for _, p := range n.Pages {
		b.WriteString(`<li><button class="item" data-target="` + p.ID + `" aria-controls="` + p.ID + `">`)
		b.WriteString(htmlBadge(p))
		b.WriteString(`<span class="label">` + html.EscapeString(p.Name) + `</span></button></li>`)
	}
	for _, c := range n.Children {
		b.WriteString(`<li class="group"><div class="group-title">` + html.EscapeString(c.Name) + `</div>`)
		renderHTMLNav(b, c)
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
}
