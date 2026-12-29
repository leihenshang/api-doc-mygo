package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 代码块、行内代码、外部链接和纯锚点都不算集合内相对链接。
func TestScanDocLinksSkipsCodeAndExternal(t *testing.T) {
	content := "# 标题\n\n" +
		"[a](one.md) `[b](two.md)` [c](<with space.md> \"title\")\n\n" +
		"```md\n[d](three.md)\n```\n\n" +
		"~~~\n[e](four.md)\n~~~\n\n" +
		"[f](https://example.com/x) [g](#anchor) ![img](assets/pic.png)\n"
	refs := scanDocLinks(content)
	var targets []string
	for _, r := range refs {
		targets = append(targets, r.target)
	}
	want := []string{"one.md", "with space.md", "https://example.com/x", "#anchor", "assets/pic.png"}
	if strings.Join(targets, "|") != strings.Join(want, "|") {
		t.Fatalf("targets = %v, want %v", targets, want)
	}
}

func TestRewriteMovedDocLinksPreservesCodeAndExternals(t *testing.T) {
	c := testDiskCollection(t)
	for _, name := range []string{"target.md", "a b.md"} {
		if err := os.WriteFile(filepath.Join(c.Dir, name), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	content := "[t](target.md \"title\")\n" +
		"[s](<a b.md>)\n" +
		"[p](a%20b.md)\n" +
		"`[code](target.md)`\n\n" +
		"```\n[fenced](target.md)\n```\n\n" +
		"[ext](https://example.com/target.md) [anc](#top)\n"
	got, changed := rewriteMovedDocLinks(c, content, "moved.md", "docs/sub/moved.md", map[string]string{"moved.md": "docs/sub/moved.md"})
	if !changed {
		t.Fatal("links were not rewritten")
	}
	for _, want := range []string{
		`[t](../../target.md "title")`,
		`[s](<../../a b.md>)`,
		`[p](<../../a b.md>)`,
		"`[code](target.md)`",
		"[fenced](target.md)",
		"[ext](https://example.com/target.md)",
		"[anc](#top)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten content missing %q:\n%s", want, got)
		}
	}
}

func TestCheckDocLinksReasons(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.MkdirAll(filepath.Join(c.Dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "assets", "ok.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(c.Dir, filepath.FromSlash(rel)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("guide.md", "---\nuid: guide\nname: guide\n---\n"+
		"[ok](other.md) [missing](nope.md) ![out](../../etc/passwd) ![img](assets/ok.png) ![bad](assets/no.png)\n")
	write("other.md", "---\nuid: other\nname: other\n---\n# ok\n")
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	issues := checkDocLinks(reloaded)
	if len(issues) != 3 {
		t.Fatalf("issues = %+v, want 3", issues)
	}
	reasons := map[string]int{}
	for _, is := range issues {
		reasons[is.Reason]++
	}
	if reasons["目标不存在"] != 2 || reasons["越出集合目录"] != 1 {
		t.Errorf("reasons = %v", reasons)
	}
}

// 界面拖拽移动文档也会修正文档里的相对链接（不只是 MCP 的 move_doc）。
func TestTreeMoveDocFixesLinks(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "资料"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(c, "", "目标"); err != nil {
		t.Fatal(err)
	}
	guide, err := createDoc(c, "", "指引")
	if err != nil {
		t.Fatal(err)
	}
	guide.Content = "# 指引\n\n[目标](目标.md)\n"
	if err := saveDoc(c, guide); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var doc *mdDoc
	for _, d := range allDocs(c) {
		if d.Name == "指引" {
			doc = d
		}
	}
	if doc == nil {
		t.Fatal("guide document missing")
	}
	a := newApp([]*collection{c})
	a.moveTreeEntryTo(treeDrag{kind: entryDoc, id: doc.ID, col: c}, c, "资料")
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var got *mdDoc
	for _, d := range allDocs(reloaded) {
		if d.Name == "指引" {
			got = d
		}
	}
	if got == nil || got.Path != "资料/指引.md" {
		t.Fatalf("moved doc = %+v", got)
	}
	if !strings.Contains(got.Content, "[目标](../目标.md)") {
		t.Errorf("tree drag did not rewrite links: %q", got.Content)
	}
}
