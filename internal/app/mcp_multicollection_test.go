package app

// MCP 多集合与权限：同名集合的解析、白名单可见性、逐集合只读、跨集合隔离，
// 以及 list_collections 报出的能力标记。这些是「一个工作区里开了好几个集合」时
// 最容易出错的地方 —— 静默改错集合比拒绝更糟。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/redact"
)

// mcpMultiApp builds an app with two collections, each with its own temp dir
// so name/dir collisions can be set up deliberately.
func mcpMultiApp(t *testing.T) (*app, []mcp.Tool, *collection, *collection) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	mk := func(name string) *collection {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
			[]byte("opencollection: 1.0.0\ninfo:\n  name: "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := loadCollection(dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a1, b1 := mk("集合甲"), mk("集合乙")
	a := newApp([]*collection{a1, b1})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	return a, a.mcpTools(mcp.NewServer()), a1, b1
}

// TestMCPMultiCollectionVisibility 覆盖白名单：可见性同时决定 list 与 get。
func TestMCPMultiCollectionVisibility(t *testing.T) {
	a, tools, _, b := mcpMultiApp(t)

	list, err := mcpInvoke(t, tools, "list_collections", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	var cols []map[string]any
	if err := json.Unmarshal([]byte(list), &cols); err != nil {
		t.Fatalf("list_collections 不是 JSON：%s", list)
	}
	if len(cols) != 2 {
		t.Fatalf("未设白名单时应看到 2 个集合，实际 %d：%s", len(cols), list)
	}
	for _, c := range cols {
		if w, _ := c["writable"].(bool); !w {
			t.Errorf("%v 的 writable 应为 true（全局写入已开）", c["name"])
		}
		// dir 一律留空：集合目录不进 MCP 返回值。
		if d, _ := c["dir"].(string); d != "" {
			t.Errorf("%v 的 dir 应为空，实际 %q", c["name"], d)
		}
	}

	// 只授权乙：甲既不在列表里，也不能被直接访问。
	a.mcpRoots = []string{b.Name}
	list, err = mcpInvoke(t, tools, "list_collections", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	cols = nil
	_ = json.Unmarshal([]byte(list), &cols)
	if len(cols) != 1 || cols[0]["name"] != b.Name {
		t.Fatalf("白名单只剩乙，实际：%s", list)
	}
	if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": "集合甲"}); err == nil ||
		!strings.Contains(err.Error(), "未授权") {
		t.Fatalf("未授权集合应报「未授权」，实际 %v", err)
	}
	// 读也拦：白名单是可见性，不是写权限。
	if _, err := mcpInvoke(t, tools, "list_requests", map[string]any{"collection": "集合甲"}); err == nil {
		t.Error("未授权集合的 list_requests 应该失败")
	}
}

// TestMCPAmbiguousCollectionName 同名集合不能被静默挑走一个。
func TestMCPAmbiguousCollectionName(t *testing.T) {
	a, tools, a1, b := mcpMultiApp(t)
	// 造两个同名集合。
	a1.Name = "同名"
	b.Name = "同名"

	_, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": "同名"})
	if err == nil {
		t.Fatal("同名集合应报歧义，而不是取第一个")
	}
	if !strings.Contains(err.Error(), "不唯一") || !strings.Contains(err.Error(), redact.Path(a1.Dir)) {
		t.Errorf("错误应说明歧义并给出候选目录名，实际：%v", err)
	}
	// 这条错误会原样回给 MCP 客户端：候选只能给目录名，不能给完整路径。
	if strings.Contains(err.Error(), a1.Dir) {
		t.Errorf("歧义错误泄露了绝对路径：%v", err)
	}

	// 想要「当前集合」就别传 collection：空参数永远落到当前集合，不受重名影响。
	a.active = 1 // 乙
	outCur, err := mcpInvoke(t, tools, "get_collection", map[string]any{})
	if err != nil {
		t.Fatalf("空 collection 应解析到当前集合：%v", err)
	}
	if !strings.Contains(outCur, "同名") {
		t.Errorf("空 collection 落到了别处：%s", outCur)
	}
	// get_collection 的 dir 留空：集合目录不进 MCP 返回值。
	// 按字段判断，不用子串：redact.Path(b.Dir) 可能是 "003" 这类短数字，
	// 会撞上 uid 里的随机数字而误报。
	var info map[string]any
	if err := json.Unmarshal([]byte(outCur), &info); err != nil {
		t.Fatalf("get_collection 不是 JSON：%v", err)
	}
	if dir, ok := info["dir"]; !ok || dir != "" {
		t.Errorf("集合概况的 dir 应为空字符串，实际 %v（原文 %s）", dir, outCur)
	}
	// 用目录仍然精确。
	out, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": a1.Dir})
	if err != nil {
		t.Fatalf("用目录指定应成功：%v", err)
	}
	if !strings.Contains(out, a1.Name) {
		t.Errorf("按目录解析到了别的集合：%s", out)
	}
}

// TestMCPPerCollectionReadOnly 逐集合只读：读得到、写不了，别的集合照常写。
func TestMCPPerCollectionReadOnly(t *testing.T) {
	a, tools, a1, b := mcpMultiApp(t)
	a.mcpReadOnly = []string{a1.Name}

	// 读没问题。
	if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": a1.Name}); err != nil {
		t.Fatalf("只读集合应当可读：%v", err)
	}
	// 写被拦，且错误指向具体集合。
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": a1.Name, "name": "x", "method": "GET", "url": "http://example.test",
	})
	if err == nil || !strings.Contains(err.Error(), "只读") {
		t.Fatalf("只读集合的写入应被拒绝，实际 %v", err)
	}
	// 另一个集合不受影响。
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": b.Name, "name": "ok", "method": "GET", "url": "http://example.test",
	}); err != nil {
		t.Fatalf("未标只读的集合应能写：%v", err)
	}

	// list_collections 的能力标记要反映这一点。
	list, _ := mcpInvoke(t, tools, "list_collections", map[string]any{})
	var cols []map[string]any
	_ = json.Unmarshal([]byte(list), &cols)
	for _, c := range cols {
		w, _ := c["writable"].(bool)
		if c["name"] == a1.Name && w {
			t.Errorf("只读集合的 writable 应为 false：%v", c)
		}
		if c["name"] == b.Name && !w {
			t.Errorf("可写集合的 writable 应为 true：%v", c)
		}
	}
}

// TestMCPReadOnlySurvivesGlobalSwitch 全局写入关掉时，只读列表不是唯一防线：
// 两层都要报错，且错误区分开（否则用户不知道是哪个开关挡住了）。
func TestMCPReadOnlySurvivesGlobalSwitch(t *testing.T) {
	a, tools, a1, _ := mcpMultiApp(t)
	a.mcpReadOnly = []string{a1.Name}
	a.mcpWritable = false
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": a1.Name, "name": "x", "method": "GET", "url": "http://example.test",
	})
	if err == nil || !strings.Contains(err.Error(), "写入未启用") {
		t.Fatalf("全局关闭时应先报全局，实际 %v", err)
	}
}

// TestMCPCrossCollectionIsolation 一个集合里的请求不能从另一个集合访问到。
func TestMCPCrossCollectionIsolation(t *testing.T) {
	_, tools, a1, b := mcpMultiApp(t)
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": a1.Name, "name": "only-in-a", "method": "GET", "url": "http://example.test/a",
	}); err != nil {
		t.Fatal(err)
	}
	// 同名参数在甲里能找到。
	if _, err := mcpInvoke(t, tools, "get_request", map[string]any{
		"collection": a1.Name, "id": "only-in-a.yml",
	}); err != nil {
		t.Fatalf("甲里应能读到：%v", err)
	}
	// 到乙里找同一个 id：必须是「不存在」，不能串过去。
	_, err := mcpInvoke(t, tools, "get_request", map[string]any{
		"collection": b.Name, "id": "only-in-a.yml",
	})
	if err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("跨集合访问应报不存在，实际 %v", err)
	}
	// 乙的列表里也不能出现它。
	list, _ := mcpInvoke(t, tools, "list_requests", map[string]any{"collection": b.Name})
	if strings.Contains(list, "only-in-a") {
		t.Errorf("乙的列表里出现了甲的请求：%s", list)
	}
}
