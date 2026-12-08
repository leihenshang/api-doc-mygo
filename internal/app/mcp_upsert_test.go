package app

// M06 批量与幂等导入：upsert 按「目录 + 方法 + URL」定位接口，重复导入不产生
// 第二份；dryRun 只校验不写盘；批量里一条失败不影响其余。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func upsertResult(t *testing.T, out string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("返回不可解析：%s（%v）", out, err)
	}
	return v
}

func requestCount(t *testing.T, a *app) int {
	t.Helper()
	return len(allRequests(a.collections[0]))
}

func TestMCPUpsertCreatesThenUpdates(t *testing.T) {
	a, tools := mcpToolsFor(t)
	args := map[string]any{
		"name": "waf-list", "method": "GET", "url": "https://example.test/waf",
		"summary": "第一版", "folder": "WAF",
	}

	out, err := mcpInvoke(t, tools, "upsert_request", args)
	if err != nil {
		t.Fatal(err)
	}
	res := upsertResult(t, out)
	if res["action"] != "created" || res["id"] != "WAF/waf-list.yml" {
		t.Fatalf("首次 upsert = %+v", res)
	}
	if n := requestCount(t, a); n != 1 {
		t.Fatalf("请求数 = %d，应为 1", n)
	}

	// 同一身份再导一次：更新，不新增。
	args["summary"] = "第二版"
	out, err = mcpInvoke(t, tools, "upsert_request", args)
	if err != nil {
		t.Fatal(err)
	}
	res = upsertResult(t, out)
	if res["action"] != "updated" || res["id"] != "WAF/waf-list.yml" {
		t.Fatalf("二次 upsert = %+v", res)
	}
	if n := requestCount(t, a); n != 1 {
		t.Fatalf("二次导入后请求数 = %d，应仍为 1", n)
	}
	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "WAF/waf-list.yml"})
	if err != nil || !strings.Contains(got, "第二版") {
		t.Fatalf("更新没生效：%s（%v）", got, err)
	}

	// 内容完全一致：unchanged，不写盘。
	out, err = mcpInvoke(t, tools, "upsert_request", args)
	if err != nil {
		t.Fatal(err)
	}
	if res = upsertResult(t, out); res["action"] != "unchanged" {
		t.Fatalf("三次 upsert = %+v，应为 unchanged", res)
	}
}

func TestMCPUpsertDryRunWritesNothing(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]

	out, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"name": "dry", "method": "POST", "url": "https://example.test/dry", "dryRun": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := upsertResult(t, out); res["action"] != "created" || res["dryRun"] != true {
		t.Fatalf("dryRun = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "dry.yml")); err == nil {
		t.Error("dryRun 仍然写了文件")
	}
	if n := requestCount(t, a); n != 0 {
		t.Errorf("dryRun 之后请求数 = %d，应为 0", n)
	}

	// 已存在的接口 dryRun 只报 updated。
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "exist", "method": "GET", "url": "https://example.test/exist",
	}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(c.Dir, "exist.yml"))
	if err != nil {
		t.Fatal(err)
	}
	out, err = mcpInvoke(t, tools, "upsert_request", map[string]any{
		"method": "GET", "url": "https://example.test/exist", "summary": "不该落盘", "dryRun": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := upsertResult(t, out); res["action"] != "updated" {
		t.Fatalf("已存在接口的 dryRun = %+v", res)
	}
	after, err := os.ReadFile(filepath.Join(c.Dir, "exist.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("dryRun 改动了文件")
	}
}

func TestMCPUpsertRejectsAmbiguousIdentity(t *testing.T) {
	_, tools := mcpToolsFor(t)
	for _, name := range []string{"one", "two"} {
		if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
			"name": name, "method": "GET", "url": "https://example.test/same",
		}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"method": "GET", "url": "https://example.test/same", "summary": "x",
	})
	if err == nil || !strings.Contains(err.Error(), "匹配到 2 个请求") {
		t.Fatalf("同身份两条应报错，实际 %v", err)
	}
}

func TestMCPImportRequestsBatchIsIdempotent(t *testing.T) {
	a, tools := mcpToolsFor(t)
	batch := []any{
		map[string]any{"name": "a", "method": "GET", "url": "https://example.test/a", "folder": "批量"},
		map[string]any{"name": "b", "method": "POST", "url": "https://example.test/b", "folder": "批量"},
		// 与第一条同身份：同一批里也必须认成同一条，而不是再造一份。
		map[string]any{"name": "a", "method": "GET", "url": "https://example.test/a", "folder": "批量", "summary": "合并"},
	}
	out, err := mcpInvoke(t, tools, "import_requests", map[string]any{"requests": batch})
	if err != nil {
		t.Fatal(err)
	}
	res := upsertResult(t, out)
	if res["created"] != float64(2) || res["updated"] != float64(1) || res["failed"] != float64(0) {
		t.Fatalf("首次批量 = %+v", res)
	}
	if n := requestCount(t, a); n != 2 {
		t.Fatalf("批量导入后请求数 = %d，应为 2", n)
	}

	// 同一份清单再导一次：三条都 unchanged，接口数不变。
	out, err = mcpInvoke(t, tools, "import_requests", map[string]any{"requests": batch})
	if err != nil {
		t.Fatal(err)
	}
	res = upsertResult(t, out)
	if res["created"] != float64(0) || res["updated"] != float64(0) || res["unchanged"] != float64(3) {
		t.Fatalf("二次批量 = %+v", res)
	}
	if n := requestCount(t, a); n != 2 {
		t.Errorf("重复导入后请求数 = %d，应仍为 2", n)
	}
}

func TestMCPImportRequestsKeepsGoingAfterOneFailure(t *testing.T) {
	a, tools := mcpToolsFor(t)
	batch := []any{
		map[string]any{"name": "ok1", "method": "GET", "url": "https://example.test/ok1"},
		map[string]any{"name": "broken", "method": "GET"}, // 缺 url
		map[string]any{"name": "ok2", "method": "GET", "url": "https://example.test/ok2"},
	}
	out, err := mcpInvoke(t, tools, "import_requests", map[string]any{"requests": batch})
	if err != nil {
		t.Fatal(err)
	}
	res := upsertResult(t, out)
	if res["created"] != float64(2) || res["failed"] != float64(1) {
		t.Fatalf("批量结果 = %+v", res)
	}
	items, _ := res["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	second, _ := items[1].(map[string]any)
	if msg, _ := second["error"].(string); !strings.Contains(msg, "url") {
		t.Errorf("第二条的错误没点名 url：%+v", second)
	}
	if n := requestCount(t, a); n != 2 {
		t.Errorf("请求数 = %d，应为 2（失败的一条不落盘）", n)
	}
}

func TestMCPImportRequestsRejectsOversizeBatch(t *testing.T) {
	_, tools := mcpToolsFor(t)
	batch := make([]any, 0, mcpImportLimit+1)
	for i := 0; i <= mcpImportLimit; i++ {
		batch = append(batch, map[string]any{"url": "https://example.test/x"})
	}
	_, err := mcpInvoke(t, tools, "import_requests", map[string]any{"requests": batch})
	if err == nil || !strings.Contains(err.Error(), "最多导入") {
		t.Fatalf("超量批量应报错，实际 %v", err)
	}
	if _, err := mcpInvoke(t, tools, "import_requests", map[string]any{}); err == nil {
		t.Error("空 requests 应报错")
	}
}
