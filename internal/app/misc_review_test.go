package app

// Regression tests for the remaining-modules review:
// doc/api-doc-mygo优化记录/代码审核/20261214/其余模块代码审查.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M4: a relative image path must not inline a file from outside the document's
// directory.
func TestInlineImagesStayInsideDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "secret.png"), []byte("PNGDATA-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "docs")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "ok.png"), []byte("LOCAL"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, n := inlineLocalImages("![s](../secret.png)\n\n![l](ok.png)\n", sub)
	if strings.Contains(out, "PNGDATA-SECRET") {
		t.Error("../ 越界读到了集合外的文件")
	}
	if !strings.Contains(out, "data:") {
		t.Error("集合内的图片应能内联（data URI）")
	}
	if n != 1 {
		t.Errorf("内联了 %d 张，应为 1", n)
	}
}

// M1: sibling groups with the same title get distinct paths.
func TestShareGroupPathsDistinctForSameTitle(t *testing.T) {
	groups := []shareGroup{
		{ID: 1, PID: 0, Title: "同名"},
		{ID: 2, PID: 0, Title: "同名"},
	}
	paths := shareGroupPaths(groups)
	if paths[1] == paths[2] {
		t.Errorf("同名分组撞路径：%v", paths)
	}
	if paths[1] != "同名-1" || paths[2] != "同名-2" {
		t.Errorf("路径 = %v，应带 id", paths)
	}
}

// M2: a token with a slash is kept whole.
func TestParseShareLinkKeepsSlashInToken(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.example.com/share/tok/extra": "tok/extra",
		// url.Parse decodes %2F into a slash; the token is kept as the
		// decoded path segment rather than cut at the first slash.
		"https://h.test/share/a/b%2Fc": "a/b/c",
		"https://h.test/share/tok?x=1": "tok",
		"https://h.test/#/share/tok":   "tok",
	} {
		link, err := parseShareLink(in)
		if err != nil {
			t.Errorf("parseShareLink(%q): %v", in, err)
			continue
		}
		if link.Token != want {
			t.Errorf("parseShareLink(%q).Token = %q，应为 %q", in, link.Token, want)
		}
	}
}

// M5: github.com/owner/repo without a scheme resolves.
func TestUpdateRepoSlugBareHost(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/owner/repo":         "owner/repo",
		"https://github.com/owner/repo": "owner/repo",
		"owner/repo":                    "owner/repo",
	} {
		got, err := updateRepoSlug(in)
		if err != nil {
			t.Errorf("updateRepoSlug(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("updateRepoSlug(%q) = %q，应为 %q", in, got, want)
		}
	}
}

// M8: an array index in a JSON path.
func TestExtractValueArrayIndex(t *testing.T) {
	body := `{"data":{"list":[{"id":1},{"id":2}],"user":{"name":"a"}}}`
	r := &result{Body: body, Status: 200}
	for path, want := range map[string]string{
		"data.user.name": "a",
		"data.list.0.id": "1",
		"data.list.5.id": "",
	} {
		got, ok := extractValue(r, ExtractRule{JSONPath: path})
		if path == "data.list.5.id" {
			if ok {
				t.Errorf("越界下标应失败，实际 %q", got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("extractValue(%q) = %q ok=%v，应为 %q", path, got, ok, want)
		}
	}
}

// M3: the mdInline output cannot break out of the href attribute.
func TestMDSimpleLinkHasNoRawQuote(t *testing.T) {
	out := mdInline(`[x](https://a.test/" onclick="alert(1))`)
	if strings.Contains(out, `" onclick="`) {
		t.Errorf("属性未收敛：%s", out)
	}
	// javascript: is already rejected.
	js := mdInline("[x](javascript:alert(1))")
	if strings.Contains(js, "javascript:") {
		t.Errorf("javascript: 链接未被拒绝：%s", js)
	}
}
