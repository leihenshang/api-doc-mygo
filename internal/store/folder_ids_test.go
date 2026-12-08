package store

// 分组层级与 ID 的关系：请求/文档 ID 一律相对集合根。
//
// 这里钉的是一个实测出来的 bug：LoadFolder 递归时把「父目录」当成集合根传给
// LoadDocFile/LoadRequestFile，于是二级以下分组里的条目 ID 丢掉第一段
// （a/b/x.yml 变成 b/x.yml）。写入方返回的 ID 因此读不回来——
// 表现就是 create_request 成功、get_request 报「不存在」。

import (
	"os"
	"path/filepath"
	"testing"
)

func nestedCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNestedFolderIDsStayRootRelative(t *testing.T) {
	c := nestedCollection(t)

	d, err := CreateDoc(c, "a/b", "说明")
	if err != nil {
		t.Fatal(err)
	}
	if d.Path != "a/b/说明.md" {
		t.Fatalf("文档 path = %q，应为 a/b/说明.md", d.Path)
	}
	r, err := CreateRequest(c, "a/b", "列表")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "a/b/列表.yml" {
		t.Fatalf("请求 id = %q，应为 a/b/列表.yml", r.ID)
	}

	// 重新加载（相当于写工具之后的那次 reload）：ID 不能缩水。
	back, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if FindDoc(back, d.ID) == nil {
		var got []string
		for _, doc := range AllDocs(back) {
			got = append(got, doc.Path)
		}
		t.Fatalf("重新加载后按 uid 找不到文档，现有 path = %v", got)
	}
	found := false
	for _, doc := range AllDocs(back) {
		if doc.Path == "a/b/说明.md" {
			found = true
		}
	}
	if !found {
		t.Error("重新加载后文档 path 丢了前缀")
	}
	if FindRequest(back, "a/b/列表.yml") == nil {
		var got []string
		for _, req := range AllRequests(back) {
			got = append(got, req.ID)
		}
		t.Fatalf("重新加载后按 id 找不到请求，现有 id = %v", got)
	}
	for _, req := range AllRequests(back) {
		if req.ID == "b/列表.yml" {
			t.Errorf("请求 id 丢掉了第一段：%q", req.ID)
		}
	}
}
