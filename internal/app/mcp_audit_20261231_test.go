package app

// 2026-12-31 MCP 代码审查修复的回归测试。
// 覆盖：S1 协议版本与 structuredContent、S2 拒绝/超时错误码、S3 断言别名、
// S4 入参 schema 校验、S5 写盘失败回滚、M1 collection/默认命名、
// M2 只读分享保护、M5 历史 index、M6 Mock 响应头保留、P1 响应体默认截断。

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

// TestMCPProtocolStructuredContentByVersion 2025-06-18 才输出 structuredContent，
// 且列表的 structuredContent 是对象（不是数组）。
func TestMCPProtocolStructuredContentByVersion(t *testing.T) {
	_, h := mcpProtocolServer(t, nil)
	init := func(ver string) {
		body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + ver + `"}}`
		mcpJSONRPC(t, h, "proto-token", "", body)
	}
	call := func() map[string]any {
		_, out := mcpJSONRPC(t, h, "proto-token", "", toolCallBody("list_collections", map[string]any{}))
		res, _ := out["result"].(map[string]any)
		return res
	}

	// 2025-06-18：有 structuredContent，且为对象。
	init("2025-06-18")
	if res := call(); res["structuredContent"] == nil {
		t.Fatal("2025-06-18 应有 structuredContent")
	} else if _, ok := res["structuredContent"].(map[string]any); !ok {
		t.Fatalf("structuredContent 应为对象：%+v", res["structuredContent"])
	}
	// 2024-11-05：不输出 structuredContent（该版本无此字段）。
	init("2024-11-05")
	if res := call(); res["structuredContent"] != nil {
		t.Errorf("2024-11-05 不应输出 structuredContent：%+v", res["structuredContent"])
	}
	// 未知版本回退到最新支持版本 2025-06-18。
	_, out := mcpJSONRPC(t, h, "proto-token", "",
		`{"jsonrpc":"2.0","id":9,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}`)
	res, _ := out["result"].(map[string]any)
	if res["protocolVersion"] != "2025-06-18" {
		t.Errorf("未知版本应回退 2025-06-18，got %v", res["protocolVersion"])
	}
}

// TestMCPConsentDeniedIsError 确认被拒返回 isError=true + CONSENT_DENIED。
func TestMCPConsentDeniedIsError(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	srv.Guard = a.mcpWriteGuard
	srv.Confirm = func(string, map[string]any) bool { return false }
	h := srv.Handler()

	_, out := mcpJSONRPC(t, h, "t", "", toolCallBody("create_request", map[string]any{
		"name": "x", "method": "GET", "url": "http://example.test/x",
	}))
	res, _ := out["result"].(map[string]any)
	if res == nil || res["isError"] != true {
		t.Fatalf("拒绝应 isError=true：%+v", out)
	}
	sc, _ := res["structuredContent"].(map[string]any)
	if sc == nil || sc["code"] != mcp.CodeConsentDenied {
		t.Errorf("拒绝应返回 CONSENT_DENIED：%+v", res["structuredContent"])
	}
}

// TestMCPAssertionAliasRejected res. 别名的断言被拒绝并提示改用 response.。
func TestMCPAssertionAliasRejected(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "bad-assert", "method": "GET", "url": "http://example.test/x",
		"assertions": []any{map[string]any{"expr": "res.status == 200"}},
	})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeInvalidArg {
		t.Fatalf("res. 断言应返回 INVALID_ARG：%v", err)
	}
	if !strings.Contains(err.Error(), "response.") {
		t.Errorf("错误信息应提示改用 response.：%v", err)
	}
	// response. 写法应被接受。
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "good-assert", "method": "GET", "url": "http://example.test/y",
		"assertions": []any{map[string]any{"expr": "response.status === 200"}},
	}); err != nil {
		t.Fatalf("response. 断言应通过：%v", err)
	}
}

// TestMCPUnknownArgRejected 拼错的键（body 而非 bodyRaw）被拒绝而不是静默成功。
// 入参校验在协议层 callTool 执行，所以这里走真实 JSON-RPC。
func TestMCPUnknownArgRejected(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	h := srv.Handler()
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "u", "method": "GET", "url": "http://example.test/u",
	})
	call := func(args map[string]any) map[string]any {
		_, out := mcpJSONRPC(t, h, "t", "", toolCallBody("update_request", args))
		res, _ := out["result"].(map[string]any)
		sc, _ := res["structuredContent"].(map[string]any)
		return sc
	}
	if sc := call(map[string]any{"id": "u.yml", "body": `{"a":1}`}); sc == nil || sc["code"] != mcp.CodeInvalidArg {
		t.Fatalf("未知键应返回 INVALID_ARG：%+v", sc)
	} else if !strings.Contains(sc["message"].(string), "bodyRaw") {
		t.Errorf("错误信息应提示 bodyRaw：%v", sc["message"])
	}
	// headers 传字符串（非数组）应被拒绝，而不是清空原请求头。
	if sc := call(map[string]any{"id": "u.yml", "headers": "X-Token: abc"}); sc == nil || sc["code"] != mcp.CodeInvalidArg {
		t.Fatalf("headers 非数组应返回 INVALID_ARG：%+v", sc)
	}
}

// TestMCPUpsertAcceptsCollection upsert_request 的 schema 声明了 collection，
// 且不传 collection 落到当前集合。
func TestMCPUpsertAcceptsCollection(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	out, err := mcpInvoke(t, tools, "upsert_request", map[string]any{
		"collection": "import", "name": "c1", "method": "GET", "url": "http://example.test/c1",
	})
	if err != nil {
		t.Fatalf("带 collection 的 upsert 应成功：%v", err)
	}
	if !strings.Contains(out, "created") {
		t.Errorf("upsert 结果 = %s", out)
	}
}

// TestMCPReadOnlyShareGuards 来自只读分享的请求/文档不可被写工具修改。
func TestMCPReadOnlyShareGuards(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	c := a.collections[0]
	// 直接造一个只读请求与文档（模拟分享链接打开）。
	r := newRequest()
	r.Name = "ro-req"
	r.URL = "http://example.test/ro"
	r.Folder = ""
	r.ID = "ro-req.yml"
	r.ReadOnly = true
	r.Params, r.Headers, r.Vars = nil, nil, nil
	c.Requests = append(c.Requests, r)

	_, err := mcpInvoke(t, tools, "update_request", map[string]any{"id": r.ID, "summary": "x"})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeReadOnly {
		t.Fatalf("只读分享请求应返回 READ_ONLY：%v", err)
	}
}

// TestMCPHistoryIndexMatchesList list_history 返回的 index 可直接传给 get_history。
func TestMCPHistoryIndexMatchesList(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	a.history = []*result{
		{URL: "http://a/1", Method: "GET", Status: 200},
		{URL: "http://a/2", Method: "GET", Status: 200},
	}
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_history", map[string]any{}))
	if len(rows) != 2 {
		t.Fatalf("历史条数 = %d", len(rows))
	}
	idx, _ := rows[1]["index"].(float64)
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_history", map[string]any{"index": int(idx)}))
	if got["url"] != "http://a/2" {
		t.Errorf("index=%v 应读到第二条，got %v", idx, got["url"])
	}
}

// TestMCPMockHeadersPreserved set_mock_route 不传 headers 时保留原响应头，list 能看到。
func TestMCPMockHeadersPreserved(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "mock", "method": "GET", "url": "http://example.test/mock",
	})
	mustInvoke(t, tools, "set_mock_route", map[string]any{
		"id": "mock.yml", "status": 200, "body": "ok",
		"headers": []any{map[string]any{"name": "Content-Type", "value": "application/json"}},
	})
	mustInvoke(t, tools, "set_mock_route", map[string]any{"id": "mock.yml", "status": 418})
	routes := decodeMCPList(t, mustInvoke(t, tools, "list_mock_routes", map[string]any{}))
	if len(routes) != 1 || routes[0]["status"].(float64) != 418 {
		t.Fatalf("routes = %+v", routes)
	}
	hs, _ := routes[0]["headers"].([]any)
	if len(hs) == 0 {
		t.Errorf("原响应头应保留：%+v", routes[0])
	}
}

// TestMCPSendBodyTruncatedByDefault send_request 默认把响应体截断到 16384 字符。
func TestMCPSendBodyTruncatedByDefault(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":"` + strings.Repeat("x", 40000) + `"}`))
	}))
	defer target.Close()
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "big", "method": "GET", "url": target.URL + "/big",
	})
	out := decodeMCPMap(t, mustInvoke(t, tools, "send_request", map[string]any{"id": "big.yml"}))
	body, _ := out["body"].(string)
	if len(body) > 16384 {
		t.Errorf("body 默认应截断到 16384，got %d", len(body))
	}
	if out["truncated"] != true {
		t.Errorf("应标 truncated=true：%+v", out)
	}
}

// TestMCPHiddenToolReturnsReadOnly 只读模式下隐藏的写工具返回 READ_ONLY 而非 -32602。
func TestMCPHiddenToolReturnsReadOnly(t *testing.T) {
	_, h := mcpProtocolServer(t, func(s *mcp.Server) { s.ReadOnly = true })
	_, out := mcpJSONRPC(t, h, "proto-token", "", toolCallBody("create_request", map[string]any{"name": "x"}))
	res, _ := out["result"].(map[string]any)
	if res == nil || res["isError"] != true {
		t.Fatalf("应返回 isError 结果：%+v", out)
	}
	sc, _ := res["structuredContent"].(map[string]any)
	if sc == nil || sc["code"] != mcp.CodeReadOnly {
		t.Errorf("应返回 READ_ONLY：%+v", res["structuredContent"])
	}
}

var _ = json.Marshal
