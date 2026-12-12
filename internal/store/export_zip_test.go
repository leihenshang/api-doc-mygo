package store

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"testing"
)

func zipFiles(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		out[f.Name] = string(b)
	}
	return out
}

func zipNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func TestExportMarkdownZipKeepsFolderTree(t *testing.T) {
	c := &collection{Name: "示例集合"}
	reqs := []*Request{
		{Name: "用户列表", Method: "GET", URL: "http://x/users", Folder: ""},
		{Name: "新增用户", Method: "POST", URL: "http://x/users", Folder: "用户中心"},
		{Name: "用户详情", Method: "GET", URL: "http://x/users/1", Folder: "用户中心/子组"},
	}
	docs := []*mdDoc{
		{Name: "快速开始", Folder: "", Content: "# 快速开始\n"},
		{Name: "约定", Folder: "用户中心", Content: "# 约定\n"},
	}

	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, docs, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	files := zipFiles(t, buf.Bytes())

	// Sorted by byte order: entries at the root first, then the folders.
	want := []string{
		"示例集合/README.md",
		"示例集合/快速开始.md",
		"示例集合/用户中心/子组/用户详情.md",
		"示例集合/用户中心/新增用户.md",
		"示例集合/用户中心/约定.md",
		"示例集合/用户列表.md",
	}
	got := zipNames(files)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("zip entries:\n got %v\nwant %v", got, want)
	}

	// A request file is the same Markdown the single-file export writes.
	if !strings.Contains(files["示例集合/用户中心/新增用户.md"], "## POST 新增用户") {
		t.Errorf("request markdown missing heading: %q", files["示例集合/用户中心/新增用户.md"])
	}
	// A document is copied as it is.
	if files["示例集合/快速开始.md"] != "# 快速开始\n" {
		t.Errorf("document content changed: %q", files["示例集合/快速开始.md"])
	}
	// The index links every file.
	idx := files["示例集合/README.md"]
	for _, name := range []string{"用户列表.md", "用户中心/新增用户.md", "用户中心/子组/用户详情.md"} {
		if !strings.Contains(idx, name) {
			t.Errorf("index does not link %s:\n%s", name, idx)
		}
	}
}

func TestExportMarkdownZipRenamesDuplicateNames(t *testing.T) {
	c := &collection{Name: "重复"}
	reqs := []*Request{
		{Name: "列表", Method: "GET", URL: "http://x/a", Folder: "组"},
		{Name: "列表", Method: "POST", URL: "http://x/b", Folder: "组"},
		{Name: "列表", Method: "PUT", URL: "http://x/c", Folder: ""},
	}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	got := zipNames(zipFiles(t, buf.Bytes()))
	// Same name twice in one folder gets a suffix; the root has only one, so
	// it keeps its plain name.
	want := []string{
		"重复/README.md",
		"重复/列表.md",
		"重复/组/列表 (2).md",
		"重复/组/列表.md",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("duplicate handling:\n got %v\nwant %v", got, want)
	}
}

func TestExportMarkdownZipCleansUnsafeNames(t *testing.T) {
	c := &collection{Name: "非法/名称"}
	reqs := []*Request{
		{Name: `a:b*c?"d<e>f|g`, Method: "GET", URL: "http://x/1", Folder: ".."},
		{Name: "CON", Method: "GET", URL: "http://x/2"},
		{Name: "末尾点.", Method: "GET", URL: "http://x/3"},
	}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	names := zipNames(zipFiles(t, buf.Bytes()))
	for _, n := range names {
		if strings.ContainsAny(n, `:*?"<>|`) {
			t.Errorf("unsafe character left in %q", n)
		}
		if strings.Contains(n, "/../") || strings.HasPrefix(n, "../") {
			t.Errorf("path traversal left in %q", n)
		}
		if strings.Contains(n, ".md.") || strings.HasSuffix(n, ".") {
			t.Errorf("trailing dot in %q", n)
		}
	}
	// The collection name carried a slash, which cannot be one path component.
	for _, n := range names {
		if !strings.HasPrefix(n, "非法_名称/") {
			t.Errorf("root folder not cleaned: %q", n)
		}
	}
	joined := strings.Join(names, "|")
	if !strings.Contains(joined, "_CON.md") {
		t.Errorf("Windows device name not escaped: %v", names)
	}
}

func TestExportMarkdownZipEmptySelection(t *testing.T) {
	c := &collection{Name: "空集合"}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, nil, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	files := zipFiles(t, buf.Bytes())
	if len(files) != 1 || files["空集合/README.md"] == "" {
		t.Fatalf("empty selection should still give a README, got %v", zipNames(files))
	}
}

func TestExportMarkdownZipNilCollection(t *testing.T) {
	var buf bytes.Buffer
	if err := ExportMarkdownZip(nil, nil, nil, &buf); err == nil {
		t.Fatal("nil collection should fail")
	}
}

// The zip must be readable by anything, not just Go's reader: check the local
// headers start with PK and the archive is not truncated.
func TestExportMarkdownZipIsValidArchive(t *testing.T) {
	c := &collection{Name: "valid"}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, []*Request{{Name: "a", Method: "GET", URL: "http://x"}}, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	data := buf.Bytes()
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		t.Fatalf("not a zip: %x", data[:4])
	}
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("archive invalid: %v", err)
	}
	_ = json.Valid
}
