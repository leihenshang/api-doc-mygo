package app

// MCP 写入可见性回归。
//
// 实测暴露的两类问题都在这里钉住：
//  1. 写工具返回成功，但下一次读取看不到结果（文档被当成仓库 README 隐藏、
//     请求因为异步 reload 还没跑完而查不到）；
//  2. 参数声明与实现不一致（update_request 没声明 headers、数组元素没有键名、
//     读取结构的大小写不能回写）。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

func mcpToolsFor(t *testing.T) (*app, []mcp.Tool) {
	t.Helper()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	return a, a.mcpTools(mcp.NewServer())
}

// 分组里新建的 readme 必须能在列表和详情里查到：加载时只有「没有 frontmatter
// 的 README」才是仓库说明文件。
func TestMCPDocReadmeInFolderStaysVisible(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]

	created, err := mcpInvoke(t, tools, "create_doc", map[string]any{
		"name": "readme", "folder": "Web应用防火墙", "content": "# 说明\n\n正文一行。\n",
	})
	if err != nil {
		t.Fatalf("create_doc: %v", err)
	}
	var obj struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(created), &obj); err != nil {
		t.Fatalf("create_doc 返回不可解析：%s（%v）", created, err)
	}
	if obj.Path != "Web应用防火墙/readme.md" {
		t.Fatalf("path = %q，应为 Web应用防火墙/readme.md", obj.Path)
	}

	// 紧接着读：这条路径过去返回「文档不存在」。
	if got, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": obj.Path}); err != nil {
		t.Fatalf("create_doc 之后 get_doc 失败：%v", err)
	} else if !strings.Contains(got, "正文一行") {
		t.Errorf("get_doc 内容不对：%s", got)
	}
	list, err := mcpInvoke(t, tools, "list_docs", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "Web应用防火墙/readme.md") {
		t.Errorf("list_docs 没有列出刚创建的文档：%s", list)
	}

	// 重启（从磁盘重新加载）后仍然在树里。
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range allDocs(reloaded) {
		if d.Path == "Web应用防火墙/readme.md" {
			found = true
		}
	}
	if !found {
		t.Error("重新加载集合后文档消失了")
	}
}

// name 带扩展名时不能写出 readme.md.md。
func TestMCPCreateDocStripsExtension(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]

	out, err := mcpInvoke(t, tools, "create_doc", map[string]any{"name": "接口说明.md", "content": "# x\n"})
	if err != nil {
		t.Fatal(err)
	}
	var obj struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatal(err)
	}
	if obj.Path != "docs/接口说明.md" {
		t.Fatalf("path = %q，应为 docs/接口说明.md", obj.Path)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "接口说明.md.md")); err == nil {
		t.Error("写出了 readme.md.md 形式的双扩展名文件")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "接口说明.md")); err != nil {
		t.Errorf("文档没落盘：%v", err)
	}
}

func TestTrimDocExt(t *testing.T) {
	// 逐个断言而不是写表：表里混着中英文键，手工对齐很容易和 gofmt 打架。
	if got := trimDocExt("readme"); got != "readme" {
		t.Errorf("无扩展名被改动：%q", got)
	}
	if got := trimDocExt("readme.md"); got != "readme" {
		t.Errorf("readme.md → %q", got)
	}
	if got := trimDocExt("README.MD"); got != "README" {
		t.Errorf("大写扩展名 → %q", got)
	}
	if got := trimDocExt("说明.markdown"); got != "说明" {
		t.Errorf(".markdown → %q", got)
	}
	if got := trimDocExt("v1.0"); got != "v1.0" {
		t.Errorf("非扩展名被截断：%q", got)
	}
	if got := trimDocExt("  readme.md  "); got != "readme" {
		t.Errorf("首尾空格 → %q", got)
	}
	if got := trimDocExt(".md"); got != "" {
		t.Errorf("只有扩展名 → %q，应为空", got)
	}
	if got := trimDocExt("a.md.md"); got != "a.md" {
		t.Errorf("只应去掉一层扩展名：%q", got)
	}
}

// 重命名同样不能补出双扩展名。
func TestRenameDocStripsExtension(t *testing.T) {
	c := testDiskCollection(t)
	d, err := createDoc(c, "", "旧名")
	if err != nil {
		t.Fatal(err)
	}
	if err := renameDocFile(c, d, "新名.md"); err != nil {
		t.Fatal(err)
	}
	if d.Name != "新名" {
		t.Errorf("name = %q，应为 新名", d.Name)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "新名.md")); err != nil {
		t.Errorf("重命名后文件不存在：%v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "docs", "新名.md.md")); err == nil {
		t.Error("重命名写出了双扩展名文件")
	}
}

// update_request 必须把可改字段声明出来，否则客户端静态校验会拒掉 headers。
func TestMCPUpdateRequestSchemaDeclaresFields(t *testing.T) {
	_, tools := mcpToolsFor(t)
	var schema map[string]any
	for _, tool := range tools {
		if tool.Name == "update_request" {
			schema = tool.InputSchema
		}
	}
	if schema == nil {
		t.Fatal("update_request 未注册")
	}
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{"headers", "params", "bodyRaw", "docs", "fields", "vars", "name", "url"} {
		if _, ok := props[key]; !ok {
			t.Errorf("update_request 的 schema 缺少 %q", key)
		}
	}
	required, _ := schema["required"].([]string)
	if len(required) != 1 || required[0] != "id" {
		t.Errorf("update_request required = %v，应只有 id", required)
	}

	// 数组元素也要把键写出来，客户端才知道 headers 行该用什么字段名。
	headers, _ := props["headers"].(map[string]any)
	items, _ := headers["items"].(map[string]any)
	itemProps, _ := items["properties"].(map[string]any)
	for _, key := range []string{"name", "value", "description", "enabled"} {
		if _, ok := itemProps[key]; !ok {
			t.Errorf("headers 的 items 缺少 %q", key)
		}
	}
}

// 把 get_request 读到的 headers 原样回写给 update_request 必须生效：
// 读取返回的是 Name/Value/Enabled（Go 字段名），写入曾经只认小写。
func TestMCPUpdateRequestAcceptsReadShape(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]

	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "hdr", "method": "GET", "url": "http://example.test/x",
		"headers": []any{map[string]any{"name": "X-Token", "value": "abc"}},
	}); err != nil {
		t.Fatal(err)
	}

	full, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "hdr.yml"})
	if err != nil {
		t.Fatal(err)
	}
	var read struct {
		Headers []map[string]any `json:"headers"`
	}
	if err := json.Unmarshal([]byte(full), &read); err != nil {
		t.Fatal(err)
	}
	if len(read.Headers) != 1 {
		t.Fatalf("读到的请求头 = %+v", read.Headers)
	}

	// 读到的结构直接回写（键名是大写）。
	if _, err := mcpInvoke(t, tools, "update_request", map[string]any{
		"id": "hdr.yml", "summary": "回写", "headers": read.Headers,
	}); err != nil {
		t.Fatal(err)
	}
	after, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "hdr.yml"})
	if err != nil {
		t.Fatal(err)
	}
	var again struct {
		Headers []struct {
			Name    string `json:"Name"`
			Value   string `json:"Value"`
			Enabled bool   `json:"Enabled"`
		} `json:"headers"`
	}
	if err := json.Unmarshal([]byte(after), &again); err != nil {
		t.Fatal(err)
	}
	if len(again.Headers) != 1 || again.Headers[0].Name != "X-Token" || again.Headers[0].Value != "abc" {
		t.Fatalf("回写后请求头丢失：%+v", again.Headers)
	}
	// 文件里也要有，不能只在内存里。
	raw, err := os.ReadFile(filepath.Join(c.Dir, "hdr.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "X-Token") {
		t.Errorf("请求头没落盘：\n%s", raw)
	}
}

// 没有键名的空行是编辑器的草稿行，不能写成空请求头。
func TestMCPKVsSkipsBlankRows(t *testing.T) {
	got := mcpKVs([]any{
		map[string]any{"name": "", "value": "orphan"},
		map[string]any{"name": "Accept", "value": "application/json"},
		map[string]any{"Name": "X-Read", "Value": "1", "Enabled": false},
	})
	if len(got) != 2 {
		t.Fatalf("rows = %+v", got)
	}
	if got[0].Name != "Accept" || !got[0].Enabled {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Name != "X-Read" || got[1].Enabled {
		t.Errorf("大小写键或 enabled=false 没生效：%+v", got[1])
	}
}

// writable:false 必须给出原因，否则客户端只会反复重试。
func TestMCPListCollectionsExplainsWritable(t *testing.T) {
	a, tools := mcpToolsFor(t)
	a.mcpWritable = false
	out, err := mcpInvoke(t, tools, "list_collections", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"writable": false`) || !strings.Contains(out, "global-write-off") {
		t.Fatalf("list_collections = %s", out)
	}

	a.mcpWritable = true
	a.mcpReadOnly = []string{a.collections[0].Name}
	out, err = mcpInvoke(t, tools, "list_collections", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "collection-read-only") {
		t.Fatalf("只读集合没给出原因：%s", out)
	}
}

// get_request 的精简模式省掉正文，并明确列出省掉了什么。
func TestMCPGetRequestCompact(t *testing.T) {
	_, tools := mcpToolsFor(t)
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "big", "method": "POST", "url": "http://example.test/big",
		"bodyType": "json", "bodyRaw": `{"a":1}`, "docs": "长说明",
	}); err != nil {
		t.Fatal(err)
	}

	full, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "big.yml"})
	if err != nil {
		t.Fatal(err)
	}
	var whole map[string]any
	if err := json.Unmarshal([]byte(full), &whole); err != nil {
		t.Fatal(err)
	}
	if whole["bodyRaw"] != `{"a":1}` || whole["docs"] != "长说明" {
		t.Fatalf("完整读取丢了正文：%+v", whole)
	}

	compact, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "big.yml", "compact": true})
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(compact), &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"bodyRaw", "docs", "bodyForm", "vars"} {
		if _, ok := obj[key]; ok {
			t.Errorf("精简模式仍返回了 %q", key)
		}
	}
	omitted, _ := obj["omitted"].([]any)
	if len(omitted) != 4 {
		t.Errorf("omitted = %v", obj["omitted"])
	}
	if obj["method"] != "POST" || obj["url"] != "http://example.test/big" {
		t.Errorf("精简模式丢了结构信息：%+v", obj)
	}
}

// create_request 落盘不能带编辑器的草稿行，uid 也不能是空串：
// 空行会被回读成「没有名字的请求头」，空 uid 在同步里是二等公民。
func TestMCPCreateRequestWritesCleanFile(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "clean", "method": "GET", "url": "http://example.test/clean",
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(c.Dir, "clean.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `name: ""`) {
		t.Errorf("文件里写进了空行：\n%s", raw)
	}
	if strings.Contains(string(raw), `uid: ""`) {
		t.Errorf("uid 是空串：\n%s", raw)
	}

	out, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "clean.yml"})
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"headers", "params", "vars", "bodyForm"} {
		if list, ok := obj[key].([]any); !ok || len(list) != 0 {
			t.Errorf("%s = %v，应为空数组", key, obj[key])
		}
	}
}

// 二级分组里创建的东西，用创建返回的 path/id 必须能回读：这是实测里
// 「create 成功、get 报不存在」的完整闭环。
func TestMCPNestedFolderRoundTrip(t *testing.T) {
	_, tools := mcpToolsFor(t)

	out, err := mcpInvoke(t, tools, "create_doc", map[string]any{"name": "说明", "folder": "a/b", "content": "# n\n"})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Path != "a/b/说明.md" {
		t.Fatalf("文档 path = %q，应为 a/b/说明.md", doc.Path)
	}
	if _, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": doc.Path}); err != nil {
		t.Fatalf("用创建返回的 path 读不到：%v", err)
	}

	out, err = mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "nested", "method": "GET", "url": "http://example.test/n", "folder": "a/b",
	})
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(out), &req); err != nil {
		t.Fatal(err)
	}
	if req.ID != "a/b/nested.yml" {
		t.Fatalf("请求 id = %q，应为 a/b/nested.yml", req.ID)
	}
	if _, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": req.ID}); err != nil {
		t.Fatalf("用创建返回的 id 读不到：%v", err)
	}
}

// 同名文档不能静默取第一篇：按名字操作必须唯一，否则会改到别的文档上。
func TestMCPDocNameAmbiguity(t *testing.T) {
	_, tools := mcpToolsFor(t)
	for _, folder := range []string{"A", "B"} {
		if _, err := mcpInvoke(t, tools, "create_doc", map[string]any{"name": "说明", "folder": folder}); err != nil {
			t.Fatalf("create_doc %s: %v", folder, err)
		}
	}
	if _, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": "说明"}); err == nil || !strings.Contains(err.Error(), "不唯一") {
		t.Fatalf("同名文档应报「不唯一」，实际 %v", err)
	}
	if _, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": "A/说明.md"}); err != nil {
		t.Fatalf("按路径读取失败：%v", err)
	}
}

// 按 folder 查询请求必须立刻能看到刚创建的请求（不依赖异步 reload）。
func TestMCPRequestVisibleInFolderRightAfterCreate(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if err := os.MkdirAll(filepath.Join(c.Dir, "WAF"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "WAF", "folder.yml"), []byte("info:\n  name: WAF\n  type: folder\n  seq: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = reloaded

	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "waf-list", "method": "GET", "url": "http://example.test/waf", "folder": "WAF",
	}); err != nil {
		t.Fatal(err)
	}
	out, err := mcpInvoke(t, tools, "list_requests", map[string]any{"folder": "WAF"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "waf-list") {
		t.Fatalf("创建后按 folder 查询为空：%s", out)
	}
}
