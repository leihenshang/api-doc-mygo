package store

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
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

	// A request file stands alone, so its heading is level one.
	body := files["示例集合/用户中心/新增用户.md"]
	if !strings.HasPrefix(body, "# POST 新增用户\n") {
		t.Errorf("request file should start with a level-one heading: %q", body)
	}
	if strings.Contains(body, "## POST 新增用户") {
		t.Errorf("standalone file should not use a level-two heading: %q", body)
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

// A request's own docs are free-form Markdown: headings and lists in them must
// not escape into the page, so they go inside a fenced block.
func TestExportMarkdownZipFencesRequestDocs(t *testing.T) {
	c := &collection{Name: "带文档"}
	docs := "## 这个标题会打乱页面\n\n- 列表项\n- 另一个"
	reqs := []*Request{{
		Name: "列表", Method: "GET", URL: "http://x/1", Docs: docs,
	}}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["带文档/列表.md"]

	if !strings.Contains(body, "```markdown\n"+docs+"\n```") {
		t.Fatalf("request docs should be fenced:/n%s", body)
	}
	// The fence means the docs' own heading appears once, inside the block;
	// outside it the only level-two heading would be a real one.
	if strings.Count(body, "## 这个标题会打乱页面") != 1 {
		t.Errorf("docs appear more than once: %s", body)
	}
	// And the file still opens with its own level-one heading.
	if !strings.HasPrefix(body, "# GET 列表\n") {
		t.Errorf("wrong opening heading: %q", body[:min(30, len(body))])
	}
}

// Without docs there is no empty fence left behind.
func TestExportMarkdownZipNoEmptyFence(t *testing.T) {
	c := &collection{Name: "无文档"}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, []*Request{{Name: "a", Method: "GET", URL: "http://x"}}, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["无文档/a.md"]
	if strings.Contains(body, "```markdown") {
		t.Errorf("empty docs left a fence: %s", body)
	}
}

// A request's response-side documentation (respdoc) must travel with the
// exported Markdown: status, content type, JSON shape, field table, headers
// and sample. Previously the export stopped after the request fields, so an
// endpoint's response was missing from every exported document.
func TestExportMarkdownZipIncludesRespDoc(t *testing.T) {
	c := &collection{Name: "响应文档"}
	reqs := []*Request{{
		Name: "查询", Method: "POST", URL: "https://x/query",
		Headers: []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
		RespDoc: &respDoc{
			Status:      200,
			ContentType: "application/json",
			Type:        "object",
			Sample:      `{"code":0,"data":[{"name":"张三"}]}`,
			Headers:     []KV{{Name: "X-Request-ID", Value: "req-001", Enabled: true}},
			Params: []respParam{
				{FieldName: "code", Type: "integer", Required: true, Description: "状态码 | 0 成功", Example: "0"},
				{FieldName: "data[].name", Type: "string", Description: "名称"},
			},
		},
	}}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["响应文档/查询.md"]
	for _, want := range []string{
		"### 响应",
		"- 状态码：`200`",
		"- 内容类型：`application/json`",
		"- 返回结构：`object`",
		"**响应字段**",
		"| 字段 | 类型 | 必填 | 说明 | 示例 |",
		"| code | integer | yes | 状态码 \\| 0 成功 | 0 |",
		"| data[].name | string | no | 名称 |  |",
		"**响应头**",
		"| X-Request-ID | req-001 |",
		"**响应示例**",
		"```json\n{\"code\":0,\"data\":[{\"name\":\"张三\"}]}\n```",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("exported markdown lacks %q:\n%s", want, body)
		}
	}
}

// Every request table carries a section title: a bare "| Param | Value |"
// table gave a reader no way to tell the parameter rows from the headers.
func TestExportMarkdownZipTitlesRequestTables(t *testing.T) {
	c := &collection{Name: "表格标题"}
	reqs := []*Request{{
		Name: "查询", Method: "GET", URL: "https://x/q",
		Params:  []KV{{Name: "page", Value: "1", Enabled: true}},
		Headers: []KV{{Name: "Accept", Value: "application/json", Enabled: true}},
		Fields:  []Field{{Name: "name", Type: "string", Required: true}},
	}}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["表格标题/查询.md"]
	for _, want := range []string{
		"**请求参数（Query）**", "| Param | Value |",
		"**请求头**", "| Header | Value |",
		"**请求体字段**", "| Field | Type | Required | Example |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("exported markdown lacks %q:\n%s", want, body)
		}
	}
	// The title must precede its own table, not follow it.
	if strings.Index(body, "**请求参数（Query）**") > strings.Index(body, "| page | 1 |") {
		t.Error("parameter title comes after its table")
	}
	if strings.Index(body, "**请求头**") > strings.Index(body, "| Accept | application/json |") {
		t.Error("header title comes after its table")
	}
}

// A table with only disabled or blank draft rows is left out entirely instead
// of printing a lonely header row.
func TestExportMarkdownZipSkipsEmptyRequestTables(t *testing.T) {
	c := &collection{Name: "空表"}
	reqs := []*Request{{
		Name: "查询", Method: "GET", URL: "https://x/q",
		Params:  []KV{{Name: "off", Value: "1"}},
		Headers: []KV{{Name: "", Value: ""}},
	}}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["空表/查询.md"]
	if strings.Contains(body, "**请求参数（Query）**") || strings.Contains(body, "**请求头**") {
		t.Errorf("empty table produced a title and header row:\n%s", body)
	}
}

// A request without respdoc must not get an empty response section.
func TestExportMarkdownZipOmitsEmptyRespDoc(t *testing.T) {
	c := &collection{Name: "无响应"}
	reqs := []*Request{{Name: "a", Method: "GET", URL: "http://x", RespDoc: &respDoc{}}}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, reqs, nil, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	body := zipFiles(t, buf.Bytes())["无响应/a.md"]
	if strings.Contains(body, "### 响应") || strings.Contains(body, "响应字段") {
		t.Errorf("empty respdoc produced a response section:\n%s", body)
	}
}

// Referenced local images travel with the Markdown ZIP under the collection
// root, and the app's /doc-assets/<hash> form is rewritten to a path relative
// to the document so a reader who unpacks the archive sees the figures.
func TestExportMarkdownZipIncludesReferencedImages(t *testing.T) {
	dir := t.TempDir()
	hash := strings.Repeat("a", 64)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", hash+".png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "pic.png"), []byte("png2"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &collection{Name: "img", Dir: dir}
	docs := []*mdDoc{
		{Name: "指南", Folder: "docs", Content: "# 指南\n\n![a](/doc-assets/" + hash + ")\n\n![b](./pic.png)\n"},
		{Name: "根", Content: "# 根\n\n![c](./assets/" + hash + ".png)\n"},
	}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, nil, docs, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	files := zipFiles(t, buf.Bytes())
	if _, ok := files["img/assets/"+hash+".png"]; !ok {
		t.Errorf("使用 /doc-assets 的图片没进 zip：%v", zipNames(files))
	}
	if _, ok := files["img/docs/pic.png"]; !ok {
		t.Errorf("相对图片没进 zip：%v", zipNames(files))
	}
	// 文档里引用被改写到解压后可达的相对位置。
	if !strings.Contains(files["img/docs/指南.md"], "![a](../assets/"+hash+".png)") {
		t.Errorf("/doc-assets 引用未改写到文档相对位置：%q", files["img/docs/指南.md"])
	}
	if !strings.Contains(files["img/docs/指南.md"], "![b](./pic.png)") {
		t.Errorf("相对引用不应被改动：%q", files["img/docs/指南.md"])
	}
	// 代码围栏内的字面图片语法不改写，也不收文件。
	codeDoc := &mdDoc{Name: "围栏", Content: "# 围栏\n\n```md\n![x](/doc-assets/" + hash + ")\n```\n"}
	var buf2 bytes.Buffer
	if err := ExportMarkdownZip(c, nil, []*mdDoc{codeDoc}, &buf2); err != nil {
		t.Fatal(err)
	}
	f2 := zipFiles(t, buf2.Bytes())
	if !strings.Contains(f2["img/围栏.md"], "/doc-assets/"+hash) {
		t.Errorf("代码围栏里的引用被改写：%q", f2["img/围栏.md"])
	}
	if _, ok := f2["img/assets/"+hash+".png"]; ok {
		t.Errorf("代码围栏里的引用被当成图片收进了 zip")
	}
}

// A request's docs containing a triple-backtick fence must not close the
// outer fenced block early.
func TestExportMarkdownZipFenceOutlivesInnerFence(t *testing.T) {
	c := &collection{Name: "fence"}
	r := &Request{Name: "r", Method: "GET", URL: "http://x", Docs: "前\n```json\n{\"a\":1}\n```\n后"}
	var buf bytes.Buffer
	if err := ExportMarkdownZip(c, []*Request{r}, nil, &buf); err != nil {
		t.Fatal(err)
	}
	body := zipFiles(t, buf.Bytes())["fence/r.md"]
	if !strings.Contains(body, "````markdown\n前\n```json\n{\"a\":1}\n```\n后\n````") {
		t.Errorf("外层围栏未按内部围栏加长：\n%s", body)
	}
}
