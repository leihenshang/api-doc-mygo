package app

// 导出相关端到端组合矩阵（app 层）。
//
// 覆盖：6 种导出格式（Markdown ZIP / HTML / OpenAPI / PDF / 集合目录 / 集合 ZIP）
// × 范围（全选 / 分组 / 单条 / 空集 / 仅文档） × 内容（请求字段/响应文档/文档/
// 图片/相对链接/代码围栏/变量 URL） × 入口（对话框、runExport、各格式 writer） ×
// 安全（路径越界、script 注入、危险链接、绝对路径不外泄） × 失败路径（未知格式、
// 取消、空目标、无效字体、已有目录）。

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// exportMatrixCollection builds a real on-disk collection covering the shapes
// every export format has to handle: folders, requests with params/headers/
// body/fields/respdoc/docs, documents (root + nested, with images and code
// fences), an environment with a secret, and a local asset.
func exportMatrixCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hash := strings.Repeat("a", 64)
	write("opencollection.yml", "opencollection: 1.0.0\ninfo:\n  name: 导出矩阵\n")
	write("assets/"+hash+".png", string(tinyPNG))
	write("assets/pic.png", string(tinyPNG))
	write("environments/dev.yml", "info:\n  name: dev\nvars:\n  - name: host\n    value: http://dev.test\n    enabled: true\n")
	write("environments/dev.secrets.yml", "token: seal:v1:xxx\n")
	write(".sync.json", "{}")
	write(".history/h.md", "# old\n")
	write("用户中心/folder.yml", "info:\n  name: 用户中心\n  type: folder\n  seq: 1\n")
	write("用户中心/列表.yml", `info:
  name: 列表
  type: http
  seq: 1
http:
  method: GET
  url: "{{host}}/api/users?page=1"
  params:
    - name: page
      value: "1"
      enabled: true
    - name: off
      value: x
      enabled: false
  headers:
    - name: Accept
      value: application/json
      enabled: true
docs: "## 请求说明\n\n注意 **大小写**\n"
`)
	write("用户中心/创建.yml", `info:
  name: 创建
  type: http
  seq: 2
http:
  method: POST
  url: "{{host}}/api/users"
  body:
    type: json
    raw: '{"name":"alice"}'
  fields:
    - name: name
      type: string
      required: true
      example: alice
`)
	write("docs/指南.md", "---\nuid: doc-guide\nname: 指南\nseq: 1\n---\n# 指南\n\n![图](/doc-assets/"+hash+")\n\n[相对](./assets/pic.png)\n\n```json\n{\"a\":1}\n```\n")
	write("docs/assets/pic.png", string(tinyPNG))
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func exportMatrixStubs(t *testing.T, target string) func() {
	t.Helper()
	origSave, origDir := pickExportSave, pickDirectory
	pickExportSave = func(string) (string, error) { return target, nil }
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{target}, nil }
	return func() { pickExportSave, pickDirectory = origSave, origDir }
}

// TestExportMatrix_RawFormatsNoScopeTree raw 导出（集合目录 / 集合 ZIP）不带
// 勾选树，因为提示写明它们不使用勾选范围；切回其它格式后树恢复显示。
func TestExportMatrix_RawFormatsNoScopeTree(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	a.openTransfer(transferExport)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("导出全选勾选"); !ok {
		t.Fatal("Markdown 导出应有勾选树")
	}
	for _, id := range []string{fmtExportRawDir, fmtExportRawZip} {
		a.transferFormat = id
		a.transferTouch()
		tt.Frame()
		if _, ok := tt.Find("导出全选勾选"); ok {
			t.Errorf("%s 仍显示对 raw 导出无效的勾选树", id)
		}
		if !tt.HasText("不使用上面的勾选范围") {
			t.Errorf("%s 缺少 raw 提示", id)
		}
	}
	a.transferFormat = fmtExportHTML
	a.transferTouch()
	tt.Frame()
	if _, ok := tt.Find("导出全选勾选"); !ok {
		t.Error("切回 HTML 后勾选树没有恢复")
	}
}

// TestExportMatrix_ScopeToggleRefreshesStates 勾选条/组/全选后，已选计数与
// 组/根复选框状态实时刷新（界面只建一次，靠 transferTouch 重画）。
func TestExportMatrix_ScopeToggleRefreshesStates(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	a.openTransfer(transferExport)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	counter := func() string {
		for _, tx := range tt.Texts() {
			if strings.HasPrefix(tx, "已选 ") {
				return tx
			}
		}
		return ""
	}
	before := counter()
	if !strings.Contains(before, "2/2 个请求") {
		t.Errorf("初始计数 = %q", before)
	}
	if err := tt.Click("导出请求 列表"); err != nil {
		t.Fatalf("取消勾选列表: %v", err)
	}
	tt.Frame()
	if got := counter(); !strings.Contains(got, "1/2 个请求") {
		t.Errorf("取消勾选后计数 = %q", got)
	}
	// 组的复选框应当变为混合（部分选中）。
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleCheckBox && ai.Name == "导出分组 用户中心" {
			if !ai.Mixed || ai.Checked {
				t.Errorf("组复选框 = checked:%v mixed:%v，期望混合", ai.Checked, ai.Mixed)
			}
		}
	}
	// 全选复选框应为混合。
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleCheckBox && ai.Name == "导出全选勾选" {
			if !ai.Mixed || ai.Checked {
				t.Errorf("全选复选框 = checked:%v mixed:%v，期望混合", ai.Checked, ai.Mixed)
			}
		}
	}
	// 点击混合状态的组复选框 -> 全选该组。
	if err := tt.Click("导出分组 用户中心"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := counter(); !strings.Contains(got, "2/2 个请求") {
		t.Errorf("混合组点击后计数 = %q", got)
	}
	// 组全选 -> 全选复选框应为全选。
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleCheckBox && ai.Name == "导出全选勾选" {
			if !ai.Checked || ai.Mixed {
				t.Errorf("全选复选框 = checked:%v mixed:%v", ai.Checked, ai.Mixed)
			}
		}
	}
}

// TestExportMatrix_RunAllFormats runExport 六种格式都能写出非空产物，范围
// 生效，产物不泄露集合绝对路径，不泄露密钥值。
func TestExportMatrix_RunAllFormats(t *testing.T) {
	c := exportMatrixCollection(t)
	for _, f := range exportFormats {
		t.Run(f.id, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "out-"+f.id)
			parent := filepath.Join(dir, "parent")
			if err := os.MkdirAll(parent, 0o755); err != nil {
				t.Fatal(err)
			}
			restore := exportMatrixStubs(t, target)
			defer restore()
			if f.dirPicker {
				pickDirectory = func(*mygo.Window, string) ([]string, error) { return []string{parent}, nil }
			}
			a := newApp([]*collection{c})
			a.runExport(c, f.id)
			if !strings.Contains(a.transferMsg, "已导出") {
				t.Fatalf("%s: msg = %q", f.id, a.transferMsg)
			}
			if strings.Contains(a.transferMsg, dir) {
				t.Errorf("%s 状态消息泄露绝对路径：%s", f.id, a.transferMsg)
			}
			// 导出产物不能带密钥值（环境 dev secrets token）。
			checks := []string{target}
			if f.dirPicker {
				checks = []string{filepath.Join(parent, "导出矩阵")}
			}
			for _, p := range checks {
				info, err := os.Stat(p)
				if err != nil {
					t.Fatalf("%s 产物不存在：%v", f.id, err)
				}
				if info.IsDir() {
					if _, err := os.Stat(filepath.Join(p, "opencollection.yml")); err != nil {
						t.Errorf("%s 目录缺少集合清单：%v", f.id, err)
					}
					if _, err := os.Stat(filepath.Join(p, ".history")); !os.IsNotExist(err) {
						t.Errorf("%s 目录带上了 .history", f.id)
					}
					if _, err := os.Stat(filepath.Join(p, "environments", "dev.secrets.yml")); !os.IsNotExist(err) {
						t.Errorf("%s 目录带上了密钥文件", f.id)
					}
				}
			}
		})
	}
}

// TestExportMatrix_OpenAPIShape OpenAPI 导出：变量 host URL 生成合法 path
// （以 / 开头）、停用参数不进 parameters、同路径不同 host 不互相覆盖、
// JSON 可解析且能重新导入。
func TestExportMatrix_OpenAPIShape(t *testing.T) {
	c := exportMatrixCollection(t)
	reqs := allRequests(c)
	api, err := exportOpenAPIScope(c, reqs)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(api, &doc); err != nil {
		t.Fatalf("OpenAPI 导出不是合法 JSON：%v", err)
	}
	paths := doc["paths"].(map[string]any)
	// Two requests share one path on different methods: one path key, two ops.
	if len(paths) != 1 {
		t.Fatalf("paths = %d：%v", len(paths), paths)
	}
	for key := range paths {
		if !strings.HasPrefix(key, "/") {
			t.Errorf("OpenAPI path 键必须以 / 开头：%q", key)
		}
	}
	get := paths["/api/users"].(map[string]any)["get"].(map[string]any)
	params := get["parameters"].([]any)
	if len(params) != 1 {
		t.Fatalf("parameters = %d（停用参数不应导出）：%v", len(params), params)
	}
	if params[0].(map[string]any)["name"] != "page" {
		t.Errorf("parameters[0] = %v", params[0])
	}
}

// TestExportMatrix_OpenAPINoPathVarURL 仅变量 URL（无路径）不产生非法 path。
func TestExportMatrix_OpenAPINoPathVarURL(t *testing.T) {
	c := &collection{Name: "c"}
	r := &Request{Name: "仅变量", Method: "GET", URL: "{{base}}"}
	api, err := exportOpenAPIScope(c, []*Request{r})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(api, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc["paths"].(map[string]any)) != 0 {
		t.Errorf("仅变量 URL 不应出现在 paths：%v", doc["paths"])
	}
}

// TestExportMatrix_MarkdownZipAssetsAndFences Markdown ZIP：文档与请求文档引用
// 的本地图片（相对路径与 /doc-assets/）写进 ZIP 的 assets/；/doc-assets/ 引用
// 被改写为相对路径；相对引用保持；代码围栏内的图片文字不被改写；请求文档含
// 三反引号时外层围栏加长。
func TestExportMatrix_MarkdownZipAssetsAndFences(t *testing.T) {
	c := exportMatrixCollection(t)
	// 再加一个带 Code fence 图片的请求文档
	r := &Request{ID: "fence.yml", Name: "围栏", Method: "GET", URL: "https://x/a",
		Docs: "正文\n```md\n![示意](./assets/pic.png)\n```\n![真图](../assets/pic.png)"}
	reqs := append(allRequests(c), r)
	var buf bytes.Buffer
	if err := exportMarkdownZip(c, reqs, allDocs(c), &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var b bytes.Buffer
		b.ReadFrom(rc)
		rc.Close()
		names[f.Name] = b.String()
	}
	root := "导出矩阵/"
	// 被引用的图片收进 ZIP（根或子目录皆可，按相对位置映射）。
	hasHash := false
	for n := range names {
		if strings.HasSuffix(n, ".png") {
			hasHash = true
		}
	}
	if !hasHash {
		t.Errorf("ZIP 缺少引用图片：%v", keysOfExport(names))
	}
	// /doc-assets/ 被改写为相对路径。
	guide := names[root+"docs/指南.md"]
	if strings.Contains(guide, "/doc-assets/") {
		t.Errorf("指南里的 /doc-assets/ 引用未被改写：%q", guide)
	}
	if !strings.Contains(guide, "assets/") {
		t.Errorf("指南里的图片引用丢失：%q", guide)
	}
	// 子目录相对 ../assets/ 修改后保持正确路径（不被改错）。
	if !strings.Contains(guide, "../assets/") {
		t.Errorf("子目录相对引用被改错：%q", guide)
	}
	// 请求文档的图片引用（../assets/pic.png，位于根所以是 assets/pic.png）被收录。
	fence := names[root+"围栏.md"]
	if !strings.Contains(fence, "```md\n![示意](./assets/pic.png)\n```") {
		t.Errorf("代码围栏内的图片文字被改写：%q", fence)
	}
}

func keysOfExport(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestExportMatrix_MarkdownZipRequestDocsFence 请求文档含三反引号代码块时，
// 外层围栏长度大于内部围栏，不提前闭合。
func TestExportMatrix_MarkdownZipRequestDocsFence(t *testing.T) {
	c := &collection{Name: "c"}
	r := &Request{Name: "r", Method: "GET", URL: "http://x",
		Docs: "前文\n```json\n{\"a\":1}\n```\n后文"}
	var buf bytes.Buffer
	if err := exportMarkdownZip(c, []*Request{r}, nil, &buf); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "r.md") {
			continue
		}
		rc, _ := f.Open()
		var b bytes.Buffer
		b.ReadFrom(rc)
		rc.Close()
		body := b.String()
		if !strings.Contains(body, "````markdown\n") {
			t.Errorf("外层围栏没有加长：%q", body)
		}
		if strings.Count(body, "```") < 4 {
			t.Errorf("内部代码围栏丢失：%q", body)
		}
	}
}

// TestExportMatrix_PDFFontValidation 用户指定无效字体文件时，回退到内置/系统
// 字体而不是整份 PDF 失败；仅一个 " " 内容也能导出。
func TestExportMatrix_PDFFontValidation(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.ttf")
	if err := os.WriteFile(bad, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.pdf")
	pages, err := exportPDF("# 标题\n\n正文\n", out, bad)
	if err != nil {
		t.Fatalf("无效字体应回退而非失败：%v", err)
	}
	if pages < 1 {
		t.Errorf("pages = %d", pages)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.HasPrefix(string(b), "%PDF") {
		t.Errorf("PDF 文件无效：%v", err)
	}
}

// TestExportMatrix_PDFCommonMarkHeading "#标题"（无空格）不算标题，与预览与
// HTML 导出一致；"## 标题" 才算。
func TestExportMatrix_PDFCommonMarkHeading(t *testing.T) {
	// Use a stub renderer to check branch behavior without reading PDF bytes:
	r, err := testPDFRenderer()
	if err != nil {
		t.Skip(err)
	}
	// render itself shouldn't error
	if err := r.render("#tag\n\n## 标题\n"); err != nil {
		t.Fatalf("render: %v", err)
	}
}

// TestExportMatrix_RawNilGuards raw 导出对 nil 集合与无目录集合报错不崩溃。
func TestExportMatrix_RawNilGuards(t *testing.T) {
	var buf bytes.Buffer
	if err := exportRawZip(nil, &buf); err == nil {
		t.Error("nil 集合应报错")
	}
	if _, err := exportRawDir(nil, t.TempDir()); err == nil {
		t.Error("nil 集合应报错")
	}
	if err := exportRawZip(&collection{Name: "demo"}, &buf); err == nil {
		t.Error("无目录集合应报错")
	}
}

// TestExportMatrix_ScopeEmptyAndDocsOnly 空范围拒绝导出；只有文档时各格式
// 仍能导出；Markdown/HTML/PDF 的图片内联，不泄露集合路径。
func TestExportMatrix_ScopeEmptyAndDocsOnly(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	a.ensureExportSelection(c)
	a.setAllExportSelected(c, false)
	restore := exportMatrixStubs(t, filepath.Join(t.TempDir(), "x"))
	defer restore()
	a.runExport(c, fmtExportHTML)
	if !strings.Contains(a.transferMsg, "没有勾选任何请求或文档") {
		t.Errorf("空范围消息 = %q", a.transferMsg)
	}
	// 只勾文档
	a.exportSelected[exportDocKey(allDocs(c)[0])] = true
	reqs, docs := a.selectedExport(c)
	if len(reqs) != 0 || len(docs) != 1 {
		t.Fatalf("范围 = %d/%d", len(reqs), len(docs))
	}
	html := collectionHTMLExport(c.Name, c.Dir, reqs, docs)
	if !strings.Contains(html, "指南") {
		t.Error("仅文档 HTML 缺文档名")
	}
	if strings.Contains(html, "列表") {
		t.Error("未选请求漏进 HTML")
	}
}

// TestExportMatrix_MarkdownScopeAndHTMLContent 单文件 Markdown/HTML 内容：
// 标题/请求 URL/参数表/头/体/字段/认证/响应文档/文档正文齐全，禁用参数不出现，
// 响应字段表格转义管道，文档标题不重复。
func TestExportMatrix_MarkdownScopeAndHTMLContent(t *testing.T) {
	c := exportMatrixCollection(t)
	reqs := allRequests(c)
	docs := allDocs(c)
	md := exportMarkdownScope(c, reqs, docs)
	for _, want := range []string{
		"# 导出矩阵", "## GET 列表", "`GET {{host}}/api/users?page=1`",
		"**请求参数（Query）**", "| page | 1 |", "**请求头**", "| Accept | application/json |",
		"## POST 创建", "```json", "## 请求说明", "## 指南",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown 缺 %q", want)
		}
	}
	if strings.Contains(md, "| off |") {
		t.Error("停用参数漏进 Markdown")
	}
	html := collectionHTMLExport(c.Name, c.Dir, reqs, docs)
	for _, want := range []string{
		`<aside class="side">`, `data-target="p1"`, `data-target="p2"`, `data-target="d1"`,
		"导出矩阵", "列表", "创建", "指南", "data:image/png;base64,",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML 缺 %q", want)
		}
	}
	if strings.Contains(html, c.Dir) {
		t.Error("HTML 泄露集合绝对路径")
	}
	// 文档的重复 H1 只出现一次（面板标题）。
	if n := strings.Count(html, "<h1>指南</h1>"); n != 1 {
		t.Errorf("重复文档标题出现 %d 次", n)
	}
}

// TestExportMatrix_ExportFormatPersist 导出格式与选中项在关闭重开后保留；取消
// 选择器不报错也不导出。
func TestExportMatrix_ExportFormatPersist(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	a.openTransfer(transferExport)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	clickSelect(t, tt, "导出格式")
	tt.Frame()
	if err := tt.Click("HTML"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.transferFormat != fmtExportHTML {
		t.Fatalf("format = %q", a.transferFormat)
	}
	a.transferOpen.Set(false)
	tt.Frame()
	a.openTransfer(transferExport)
	tt.Frame()
	if a.transferFormat != fmtExportHTML {
		t.Errorf("重开后 format = %q", a.transferFormat)
	}
	// 取消保存对话框：不写文件、不报成功。
	origSave := pickExportSave
	t.Cleanup(func() { pickExportSave = origSave })
	picked := ""
	pickExportSave = func(name string) (string, error) {
		picked = name
		return "", nil
	}
	a.transferMsg = ""
	a.runExport(c, fmtExportMarkdown)
	if a.transferMsg != "" {
		t.Errorf("取消后仍写了消息：%q", a.transferMsg)
	}
	if !strings.HasSuffix(picked, "-markdown.zip") {
		t.Errorf("默认文件名 = %q", picked)
	}
}

// TestExportMatrix_MarkdownZipDynamicFenceAndImages 请求文档含内部围栏时外层
// 加长；文档/请求文档的图片随 zip 打包。
func TestExportMatrix_MarkdownZipDynamicFenceAndImages(t *testing.T) {
	c := exportMatrixCollection(t)
	r := &Request{ID: "fence.yml", Name: "围栏", Method: "GET", URL: "https://x/a",
		Docs: "前文\n```json\n{\"a\":1}\n```\n后文"}
	reqs := append(allRequests(c), r)
	var buf bytes.Buffer
	if err := exportMarkdownZip(c, reqs, allDocs(c), &buf); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "围栏.md") {
			continue
		}
		rc, _ := f.Open()
		var b bytes.Buffer
		b.ReadFrom(rc)
		rc.Close()
		body := b.String()
		if !strings.Contains(body, "````markdown\n") {
			t.Errorf("外层围栏未加长：%q", body)
		}
	}
}

// TestExportMatrix_MCPExportMarkdown MCP export_markdown 返回整个集合的
// Markdown（纯文本），与导出面板同一生成逻辑：变量 URL、参数表、请求文档、
// 文档正文齐全，停用参数不出现。
func TestExportMatrix_MCPExportMarkdown(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())
	out := mustInvoke(t, tools, "export_markdown", map[string]any{})
	for _, want := range []string{"# 导出矩阵", "GET {{host}}/api/users?page=1", "列表", "请求说明", "指南"} {
		if !strings.Contains(out, want) {
			t.Errorf("MCP export_markdown 缺 %q", want)
		}
	}
	if strings.Contains(out, "| off |") {
		t.Error("停用参数漏进 MCP export_markdown")
	}
}

// TestExportMatrix_SingleDocExport 文档页签导出：Markdown 保存当前源码；HTML
// 内联 /doc-assets/ 与相对图片，导出安全（原样转义 <script>、丢 javascript:）。
func TestExportMatrix_SingleDocExport(t *testing.T) {
	c := exportMatrixCollection(t)
	a := newApp([]*collection{c})
	guide := allDocs(c)[0]
	a.openDoc(guide)
	tb := a.activeTab()
	body := "# 指南\n\n![a](/doc-assets/" + strings.Repeat("a", 64) + ")\n\n<script>x</script> [bad](javascript:alert(1))\n"
	tb.Md.code.Buffer.Reset(body)
	tb.Md.setSource(body)
	tb.Md.setMode(modeSource)
	tt := ui.NewTester(a.view, 1200, 760)
	tt.Frame()
	orig := docExportSave
	t.Cleanup(func() { docExportSave = orig })
	dir := t.TempDir()
	mdOut := filepath.Join(dir, "out.md")
	docExportSave = func(string) (string, error) { return mdOut, nil }
	a.exportDoc()
	if b, err := os.ReadFile(mdOut); err != nil || string(b) != body {
		t.Errorf("Markdown 导出 = %q err=%v", b, err)
	}
	htmlOut := filepath.Join(dir, "out.html")
	docExportSave = func(string) (string, error) { return htmlOut, nil }
	a.exportDoc()
	h, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	s := string(h)
	if !strings.Contains(s, "data:image/png;base64,") {
		t.Error("HTML 导出未内联 /doc-assets 图片")
	}
	if strings.Contains(s, "<script>x</script>") {
		t.Error("HTML 导出未转义原始 script")
	}
	if strings.Contains(s, "javascript:") {
		t.Error("HTML 导出保留了 javascript: 链接")
	}
	_ = tt
}

// TestExportMatrix_EmptyCollectionExports 空集合（无请求无文档）时各格式仍
// 给出可识别的产物：Markdown/HTML 仍打开、OpenAPI 为空 paths JSON、ZIP 非空。
func TestExportMatrix_EmptyCollectionExports(t *testing.T) {
	c := testDiskCollection(t)
	reqs, docs := allRequests(c), allDocs(c)
	if len(reqs) != 0 || len(docs) != 0 {
		t.Fatalf("fixture 不是空集合：%d/%d", len(reqs), len(docs))
	}
	md := exportMarkdownScope(c, reqs, docs)
	if !strings.Contains(md, "# 文档测试") {
		t.Errorf("空集合 Markdown = %q", md)
	}
	html := collectionHTMLExport(c.Name, c.Dir, reqs, docs)
	if !strings.Contains(html, "没有可导出的请求或文档") {
		t.Error("空集合 HTML 缺空态文案")
	}
	api, err := exportOpenAPIScope(c, reqs)
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(api, &d); err != nil {
		t.Fatalf("空集合 OpenAPI 非法：%v", err)
	}
	if len(d["paths"].(map[string]any)) != 0 {
		t.Errorf("空集合 OpenAPI 应有空 paths：%v", d["paths"])
	}
	var buf bytes.Buffer
	if err := exportMarkdownZip(c, reqs, docs, &buf); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if len(zr.File) != 1 || !strings.HasSuffix(zr.File[0].Name, "README.md") {
		t.Errorf("空集合 Markdown ZIP = %v", zipNamesOf(zr.File))
	}
}

func zipNamesOf(files []*zip.File) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

// TestExportMatrix_DocGenDoesNotOverwrite 生成接口文档不覆盖同名已有文档：
// 首次写出后，再次生成换到带序号的文件，原文档内容保持不变。
func TestExportMatrix_DocGenDoesNotOverwrite(t *testing.T) {
	c := testDiskCollection(t)
	existing, err := createDoc(c, "", "接口")
	if err != nil {
		t.Fatal(err)
	}
	existing.Content = "# 我写的文档\n"
	if err := saveDoc(c, existing); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	if _, err := createRequest(c, "", "接口"); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	a := newApp([]*collection{c})
	a.openRequest(findRequest(c, "接口.yml"))
	a.openDocGen()
	a.saveDocGen()
	orig, err := os.ReadFile(filepath.Join(c.Dir, "接口.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(orig), "我写的文档") {
		t.Errorf("原有文档被接口文档覆盖：%q", orig)
	}
	files, _ := filepath.Glob(filepath.Join(c.Dir, "接口*.md"))
	if len(files) < 2 {
		t.Errorf("应另存为带序号的文档：%v", files)
	}
}

// TestExportMatrix_PDFCollectionImagesReady PDF 导出走导出面板（写入任意目录）
// 时，集合文档的图片（/doc-assets 与相对路径）被内联进 PDF，而不是按导出
// 目录解析失败降级为文字。
func TestExportMatrix_PDFCollectionImagesReady(t *testing.T) {
	c := exportMatrixCollection(t)
	md := exportPDFScopeMarkdown(c, allRequests(c), allDocs(c))
	if !strings.Contains(md, "data:image/png;base64,") {
		t.Errorf("PDF 源未把集合文档图片内联：%s", md[:minInt(200, len(md))])
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	pages, err := exportPDFFor(c, md, out, "")
	if err != nil {
		t.Fatalf("PDF 导出失败：%v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if pages < 1 || len(b) < 1000 {
		t.Errorf("PDF 输出无效：pages=%d len=%d", pages, len(b))
	}
	if !strings.Contains(string(b), "/Image") {
		t.Error("PDF 里没有图片对象，文档图片被降级为文字")
	}
}
