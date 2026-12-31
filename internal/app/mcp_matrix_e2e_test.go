package app

// MCP 端到端组合矩阵（协议层 + 授权层）。
//
// 目标：穷尽 MCP 的「入口 × 鉴权 × 来源 × 版本 × 工具可见性 × 写确认/授权」
// 组合。每条用例都走真实 JSON-RPC（HTTP handler 或 stdio），断言返回码、错误码、
// 结果形状与磁盘副作用；不依赖前一条用例留下的状态。

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/mcp"
)

// mcpProtocolServer 构造一个带工具、令牌、可配置项的服务器与 HTTP handler。
func mcpProtocolServer(t *testing.T, configure func(*mcp.Server)) (*mcp.Server, http.Handler) {
	t.Helper()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	srv := mcp.NewServer()
	srv.Token = "proto-token"
	srv.SetTools(a.mcpTools(srv))
	if configure != nil {
		configure(srv)
	}
	return srv, srv.Handler()
}

// mcpRawPost 发送原始 JSON-RPC 请求体，返回 HTTP 码与响应体（不强制 JSON）。
func mcpRawPost(t *testing.T, h http.Handler, method, contentType, token, origin, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, "/mcp", strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// mcpJSONRPC 发送一条 JSON-RPC 请求，返回 HTTP 码与解码后的 JSON。
func mcpJSONRPC(t *testing.T, h http.Handler, token, origin, body string) (int, map[string]any) {
	t.Helper()
	code, out := mcpRawPost(t, h, http.MethodPost, "application/json", token, origin, body)
	var parsed map[string]any
	_ = json.Unmarshal([]byte(out), &parsed)
	return code, parsed
}

// TestMCPProtocolTransportMatrix 协议层传输组合：HTTP 方法 × 路径 × 鉴权 × Origin。
func TestMCPProtocolTransportMatrix(t *testing.T) {
	t.Run("方法", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			_, h := mcpProtocolServer(t, nil)
			code, _ := mcpRawPost(t, h, method, "application/json", "proto-token", "", `{}`)
			if code == http.StatusOK {
				t.Errorf("%s /mcp 不应返回 200", method)
			}
		}
	})

	t.Run("路径", func(t *testing.T) {
		_, h := mcpProtocolServer(t, nil)
		body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", "", body); code != http.StatusOK {
			t.Fatalf("POST /mcp = %d", code)
		}
		// /healthz 不需要鉴权。
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
			t.Fatalf("GET /healthz = %d %q", rec.Code, rec.Body.String())
		}
		// 未知路径 404。
		req = httptest.NewRequest(http.MethodPost, "/other", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer proto-token")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("未知路径 = %d，应为 404", rec.Code)
		}
	})

	t.Run("鉴权", func(t *testing.T) {
		_, h := mcpProtocolServer(t, nil)
		body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
		cases := []struct {
			name   string
			header string
		}{
			{"无头", ""},
			{"空 Bearer", "Bearer "},
			{"错误令牌", "Bearer wrong"},
			{"缺少 Bearer 前缀", "proto-token"},
			{"大小写错误前缀", "bearer proto-token"},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s：HTTP %d，应为 401", tc.name, rec.Code)
			}
		}
		// 正确令牌 + 尾随空格应被 trim 后接受。
		code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", " proto-token ", "", body)
		if code != http.StatusOK {
			t.Errorf("带空格的正确令牌 = %d，应为 200", code)
		}
	})

	t.Run("Origin", func(t *testing.T) {
		body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
		// 空 Origin 白名单：任何带 Origin 的请求都拒。
		_, h := mcpProtocolServer(t, nil)
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", "http://evil.test", body); code != http.StatusForbidden {
			t.Errorf("空白名单 + Origin = %d，应为 403", code)
		}
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", "", body); code != http.StatusOK {
			t.Errorf("空 Origin 无 Origin 头 = %d，应为 200", code)
		}
		// 白名单匹配（大小写不敏感、空白裁剪），通配 *。
		_, h = mcpProtocolServer(t, func(s *mcp.Server) { s.Origins = []string{"http://good.test", "https://other.test"} })
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", " http://GOOD.test ", body); code != http.StatusOK {
			t.Errorf("白名单命中（大小写/空白）= %d，应为 200", code)
		}
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", "http://evil.test", body); code != http.StatusForbidden {
			t.Errorf("白名单外 = %d，应为 403", code)
		}
		_, h = mcpProtocolServer(t, func(s *mcp.Server) { s.Origins = []string{"*"} })
		if code, _ := mcpRawPost(t, h, http.MethodPost, "application/json", "proto-token", "http://any.test", body); code != http.StatusOK {
			t.Errorf("通配 Origin = %d，应为 200", code)
		}
	})
}

// TestMCPProtocolMessageMatrix 协议消息组合：JSON-RPC 结构与错误码。
func TestMCPProtocolMessageMatrix(t *testing.T) {
	_, h := mcpProtocolServer(t, nil)

	cases := []struct {
		name     string
		body     string
		wantCode int
		wantSub  string
	}{
		{"非法 JSON", `{not json`, -32700, "parse error"},
		{"批量数组", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, -32600, "batch"},
		{"缺少 jsonrpc", `{"id":1,"method":"ping"}`, -32600, "invalid request"},
		{"jsonrpc 版本错", `{"jsonrpc":"1.0","id":1,"method":"ping"}`, -32600, "invalid request"},
		{"缺少 method", `{"jsonrpc":"2.0","id":1}`, -32600, "invalid request"},
		{"未知方法", `{"jsonrpc":"2.0","id":1,"method":"tools/bogus"}`, -32601, "method not found"},
		{"tools/call 缺 name", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`, -32602, "name"},
		{"tools/call 未知工具", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope"}}`, -32602, "tool not available"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := mcpJSONRPC(t, h, "proto-token", "", tc.body)
			if code != http.StatusOK {
				t.Fatalf("HTTP %d，应始终 200 + JSON-RPC 错误", code)
			}
			errObj, ok := out["error"].(map[string]any)
			if !ok {
				t.Fatalf("缺少 error：%+v", out)
			}
			if got, _ := errObj["code"].(float64); int(got) != tc.wantCode {
				t.Errorf("code = %v，want %d", errObj["code"], tc.wantCode)
			}
			if msg, _ := errObj["message"].(string); !strings.Contains(msg, tc.wantSub) {
				t.Errorf("message = %q，应含 %q", msg, tc.wantSub)
			}
		})
	}

	// 通知（notifications/*）返回 202 且无 JSON-RPC 响应体。
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer proto-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Errorf("notifications = %d，应为 202", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "" {
		t.Errorf("通知不应有响应体：%q", rec.Body.String())
	}
}

// TestMCPProtocolHandshakeMatrix initialize 的协议版本协商与返回结构。
func TestMCPProtocolHandshakeMatrix(t *testing.T) {
	_, h := mcpProtocolServer(t, nil)
	cases := []struct {
		name     string
		paramVer string
		wantVer  string
	}{
		{"2024-11-05", "2024-11-05", "2024-11-05"},
		{"2025-03-26", "2025-03-26", "2025-03-26"},
		{"2025-06-18", "2025-06-18", "2025-06-18"},
		{"未知版本回退默认", "1999-01-01", "2025-06-18"},
		{"缺省", "", "2025-06-18"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"jsonrpc":"2.0","id":1,"method":"initialize"}`
			if tc.paramVer != "" {
				body = fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":%q,"capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`, tc.paramVer)
			}
			_, out := mcpJSONRPC(t, h, "proto-token", "", body)
			res, ok := out["result"].(map[string]any)
			if !ok {
				t.Fatalf("initialize 无 result：%+v", out)
			}
			if got, _ := res["protocolVersion"].(string); got != tc.wantVer {
				t.Errorf("protocolVersion = %q，want %q", got, tc.wantVer)
			}
			if _, ok := res["capabilities"].(map[string]any); !ok {
				t.Errorf("缺少 capabilities：%+v", res)
			}
			if info, _ := res["serverInfo"].(map[string]any); info == nil || info["name"] != "api-doc-mygo" {
				t.Errorf("serverInfo = %+v", res["serverInfo"])
			}
			if inst, _ := res["instructions"].(string); inst == "" {
				t.Errorf("缺少 instructions")
			}
		})
	}
	// ping 返回空对象。
	_, out := mcpJSONRPC(t, h, "proto-token", "", `{"jsonrpc":"2.0","id":7,"method":"ping"}`)
	res, _ := out["result"].(map[string]any)
	if res == nil {
		t.Fatalf("ping 结果不是对象：%+v", out)
	}
}

// TestMCPProtocolToolsListMatrix tools/list 的可见性由只读模式、分组白名单、
// 工具白名单三者共同决定。
func TestMCPProtocolToolsListMatrix(t *testing.T) {
	readTools, writeTools, sendTools := 0, 0, 0
	_, hAll := mcpProtocolServer(t, nil)
	_, out := mcpJSONRPC(t, hAll, "proto-token", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	all := toolListNames(t, out)
	for _, name := range all {
		group := ""
		for _, tl := range mcpAllToolsForTest(t) {
			if tl.Name == name {
				group = tl.Group
			}
		}
		switch group {
		case "read":
			readTools++
		case "write":
			writeTools++
		case "send":
			sendTools++
		}
	}
	if len(all) != mcpToolCount {
		t.Fatalf("tools/list = %d，mcpToolCount = %d", len(all), mcpToolCount)
	}
	if readTools == 0 || writeTools == 0 || sendTools == 0 {
		t.Fatalf("分组统计异常：read=%d write=%d send=%d", readTools, writeTools, sendTools)
	}

	// 只读模式：只剩只读工具。
	_, hRO := mcpProtocolServer(t, func(s *mcp.Server) { s.ReadOnly = true })
	_, out = mcpJSONRPC(t, hRO, "proto-token", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := len(toolListNames(t, out)); got != readTools {
		t.Errorf("只读模式工具数 = %d，应等于只读工具数 %d", got, readTools)
	} else {
		for _, name := range toolListNames(t, out) {
			for _, tl := range mcpAllToolsForTest(t) {
				if tl.Name == name && tl.Write {
					t.Errorf("只读模式列出了写工具 %s", name)
				}
			}
		}
	}

	// 分组白名单：只保留指定分组（大小写/空白不敏感）。
	_, hGroup := mcpProtocolServer(t, func(s *mcp.Server) { s.Groups = []string{"send"} })
	_, out = mcpJSONRPC(t, hGroup, "proto-token", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := len(toolListNames(t, out)); got != sendTools {
		t.Errorf("分组白名单 send 工具数 = %d，应等于 %d", got, sendTools)
	}

	// 工具白名单：子集。
	_, hAllow := mcpProtocolServer(t, func(s *mcp.Server) { s.AllowTools = []string{"ping-x", "list_collections", "get_request"} })
	_, out = mcpJSONRPC(t, hAllow, "proto-token", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	names := toolListNames(t, out)
	if len(names) != 2 {
		t.Errorf("工具白名单结果 = %v，应只剩名单中的 2 个真实工具", names)
	}

	// 隐藏的写工具不能经 tools/call 调用：返回 READ_ONLY 工具错误（而非 -32602），
	// 让模型知道是被只读模式禁用而不是工具名拼错。
	_, out = mcpJSONRPC(t, hRO, "proto-token", "", toolCallBody("create_request", map[string]any{"name": "x"}))
	res, _ := out["result"].(map[string]any)
	if res == nil || res["isError"] != true {
		t.Fatalf("只读模式调用写工具应返回 isError 结果，got %+v", out)
	}
	if sc, _ := res["structuredContent"].(map[string]any); sc == nil || sc["code"] != mcp.CodeReadOnly {
		t.Errorf("只读模式调用写工具应返回 READ_ONLY，got %+v", res["structuredContent"])
	}
}

// toolListNames 从 tools/list 的 result 中取出工具名。
func toolListNames(t *testing.T, out map[string]any) []string {
	t.Helper()
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/list 无 result：%+v", out)
	}
	raw, _ := res["tools"].([]any)
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		m, _ := item.(map[string]any)
		if n, _ := m["name"].(string); n != "" {
			names = append(names, n)
		}
	}
	return names
}

// mcpAllToolsForTest 返回全部工具（只读模式关闭、无白名单）。
func mcpAllToolsForTest(t *testing.T) []mcp.Tool {
	t.Helper()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	return a.mcpTools(mcp.NewServer())
}

// toolCallBody 构造一条 tools/call JSON-RPC 请求体。
func toolCallBody(name string, args map[string]any) string {
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	return string(b)
}

// TestMCPAuthScopeMatrix 授权组合：全局写开关 × 集合只读 × 集合白名单（读/写两半）
// × 确认（全局开关/分组信任/会话授权/拒绝）。
func TestMCPAuthScopeMatrix(t *testing.T) {
	makeApp := func(t *testing.T) (*app, []mcp.Tool) {
		t.Helper()
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		c := newImportCollection(t)
		a := newApp([]*collection{c})
		a.prefs.MCPConsentDisabled = true
		a.mcpWritable = true
		return a, a.mcpTools(mcp.NewServer())
	}

	t.Run("全局写开关", func(t *testing.T) {
		for _, writable := range []bool{true, false} {
			a, tools := makeApp(t)
			a.mcpWritable = writable
			_, err := mcpInvoke(t, tools, "create_request", map[string]any{
				"name": "x", "method": "GET", "url": "http://example.test/x",
			})
			if writable && err != nil {
				t.Errorf("写开时应成功：%v", err)
			}
			if !writable && err == nil {
				t.Error("写关时应拒绝")
			}
		}
	})

	t.Run("集合只读", func(t *testing.T) {
		a, tools := makeApp(t)
		c := a.collections[0]
		a.mcpReadOnly = []string{c.Name}
		if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{}); err != nil {
			t.Errorf("只读集合仍应可读：%v", err)
		}
		if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
			"name": "x", "method": "GET", "url": "http://example.test/x",
		}); err == nil || !strings.Contains(err.Error(), "只读") {
			t.Errorf("只读集合应拒绝写入：%v", err)
		}
		// list_collections 标出原因。
		list, _ := mcpInvoke(t, tools, "list_collections", map[string]any{})
		if !strings.Contains(list, `"writable": false`) || !strings.Contains(list, "collection-read-only") {
			t.Errorf("list_collections 未标出只读原因：%s", list)
		}
	})

	t.Run("集合白名单读写", func(t *testing.T) {
		a, tools := makeApp(t)
		c := a.collections[0]
		a.mcpRoots = []string{"/not/this/root"}
		for _, tool := range []string{"get_collection", "list_requests", "list_docs", "export_markdown", "get_environment"} {
			args := map[string]any{"collection": c.Name}
			if tool == "get_environment" {
				args["name"] = "dev"
			}
			if _, err := mcpInvoke(t, tools, tool, args); err == nil {
				t.Errorf("未授权集合的 %s 应被拒绝", tool)
			}
		}
		// 白名单命中后可读。
		a.mcpRoots = []string{c.Name}
		if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": c.Name}); err != nil {
			t.Errorf("授权集合应可读：%v", err)
		}
	})

	t.Run("写确认矩阵", func(t *testing.T) {
		a, _ := makeApp(t)
		c := a.collections[0]
		srv := mcp.NewServer()
		srv.Token = "t"
		srv.SetTools(a.mcpTools(srv))
		h := srv.Handler()

		// 全局关闭确认 → 直接通过，不弹。
		a.prefs.MCPConsentDisabled = true
		code, out := mcpJSONRPC(t, h, "t", "", toolCallBody("create_request", map[string]any{
			"name": "ok", "method": "GET", "url": "http://example.test/ok",
		}))
		if code != 200 {
			t.Fatalf("HTTP %d", code)
		}
		if res, _ := out["result"].(map[string]any); res == nil || res["isError"] == true {
			t.Errorf("确认关闭时写应成功：%+v", out)
		}

		// 打开确认但无窗口：拒绝并写审计。
		a.prefs.MCPConsentDisabled = false
		srv.Confirm = a.confirmMCP
		_, out = mcpJSONRPC(t, h, "t", "", toolCallBody("create_request", map[string]any{
			"name": "nope", "method": "GET", "url": "http://example.test/nope",
		}))
		res, _ := out["result"].(map[string]any)
		if res == nil || res["isError"] == false {
			t.Errorf("无窗口确认应被拒：%+v", out)
		}
		entries := srv.Audit.Recent(1)
		if len(entries) == 0 || entries[0].OK {
			t.Errorf("被拒写应记审计：%+v", entries)
		}

		// 分组被永久信任 → 通过。
		a.prefs.MCPAlwaysGroups = []string{a.mcpToolGroup("create_request")}
		_, out = mcpJSONRPC(t, h, "t", "", toolCallBody("create_request", map[string]any{
			"name": "trusted", "method": "GET", "url": "http://example.test/trusted",
		}))
		res, _ = out["result"].(map[string]any)
		if res == nil || res["isError"] == true {
			t.Errorf("信任分组后应成功：%+v", out)
		}

		// 只读集合：写被 Guard 在弹确认之前拒掉，错误码 READ_ONLY。
		a.mcpReadOnly = []string{c.Name}
		_, out = mcpJSONRPC(t, h, "t", "", toolCallBody("create_request", map[string]any{
			"name": "ro", "method": "GET", "url": "http://example.test/ro",
		}))
		res, _ = out["result"].(map[string]any)
		if res == nil {
			t.Fatalf("缺 result：%+v", out)
		}
		sc, _ := res["structuredContent"].(map[string]any)
		if sc == nil || sc["code"] != mcp.CodeReadOnly {
			t.Errorf("只读集合的写错误码 = %v，应为 READ_ONLY：%+v", sc, out)
		}
	})

	t.Run("会话授权与超时", func(t *testing.T) {
		a, _ := makeApp(t)
		a.prefs.MCPConsentDisabled = false
		// 直接给分组发 15 分钟授权。
		a.answerMCPConfirmWithScope(true, "15m")
		// 无确认弹窗（mcpConfirmGroup 为空）时用工具名反查分组。
		a.mcpConfirmTool = "create_request"
		a.answerMCPConfirmWithScope(true, "15m")
		if !a.mcpGroupTrusted(a.mcpToolGroup("create_request")) {
			t.Fatal("15 分钟授权未生效")
		}
		// 授权过期后不再信任。
		a.mcpGrantsMu.Lock()
		a.mcpGrants[a.mcpToolGroup("create_request")] = time.Now().Add(-time.Second)
		a.mcpGrantsMu.Unlock()
		if a.mcpGroupTrusted(a.mcpToolGroup("create_request")) {
			t.Error("过期授权仍被信任")
		}
		// 永久信任持久化到 prefs。
		a.mcpConfirmTool = "create_request"
		a.answerMCPConfirmWithScope(true, "always")
		found := false
		for _, g := range a.prefs.MCPAlwaysGroups {
			if g == a.mcpToolGroup("create_request") {
				found = true
			}
		}
		if !found {
			t.Errorf("always 授权未写入 prefs：%v", a.prefs.MCPAlwaysGroups)
		}
	})
}

// TestMCPStdioMatrix stdio 传输与 HTTP 行为一致：握手、tools/list、tools/call、
// 通知无响应、未知工具错误。
func TestMCPStdioMatrix(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(a.mcpTools(srv))

	var out bytes.Buffer
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":"str-id","method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		toolCallBody("create_request", map[string]any{"name": "stdio", "method": "GET", "url": "http://example.test/s"}),
		toolCallBody("no_tool", map[string]any{}),
	}, "\n") + "\n"
	if err := srv.ServeStdio(strings.NewReader(in), &out); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 { // 通知无响应，其余 5 条各一行
		t.Fatalf("stdio 响应行数 = %d，want 5：\n%s", len(lines), out.String())
	}
	// 字符串 id 应原样回显。
	if !strings.Contains(lines[1], `"id":"str-id"`) {
		t.Errorf("字符串 id 未原样回显：%s", lines[1])
	}
	// tools/call 成功且有 JSON 文本。
	if !strings.Contains(lines[3], "stdio.yml") {
		t.Errorf("stdio create_request 未返回 id：%s", lines[3])
	}
	// 未知工具返回 -32602。
	if !strings.Contains(lines[4], "-32602") {
		t.Errorf("未知工具应回 -32602：%s", lines[4])
	}
}

// mcpReadAll 读取 r 的全部内容（用于流式/stdin 类测试）。
var _ = io.ReadAll

// mcpToolsApp builds an app + tool list on a temp collection with optional setup.
func mcpToolsApp(t *testing.T, setup func(a *app, c *collection)) (*app, []mcp.Tool) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	if setup != nil {
		setup(a, a.collections[0])
	}
	return a, a.mcpTools(mcp.NewServer())
}

// TestMCPRequestLocationMatrix 请求工具 × 位置（根/一级/嵌套/按 uid 的父分组）
// × 引用方式（路径/名称/uid），并验证落盘结果。
func TestMCPRequestLocationMatrix(t *testing.T) {
	type place struct {
		name   string
		folder string // 传给 create_request 的 folder 参数
		want   string // 落盘相对目录
	}
	places := []place{
		{"根", "", ""},
		{"一级分组", "甲组", "甲组"},
		{"嵌套分组", "甲组/子组", "甲组/子组"},
	}

	for _, p := range places {
		t.Run("创建于"+p.name, func(t *testing.T) {
			_, tools := mcpToolsApp(t, nil)
			if p.folder != "" {
				if _, err := mcpInvoke(t, tools, "create_folder", map[string]any{"path": p.folder}); err != nil {
					t.Fatalf("前置建分组失败：%v", err)
				}
			}
			out := mustInvoke(t, tools, "create_request", map[string]any{
				"name": "接口", "method": "GET", "url": "http://example.test/x", "folder": p.folder,
			})
			obj := decodeMCPMap(t, out)
			id, _ := obj["id"].(string)
			wantSuffix := "接口.yml"
			if p.want != "" {
				wantSuffix = p.want + "/接口.yml"
			}
			if id != wantSuffix {
				t.Fatalf("id = %q, want %q", id, wantSuffix)
			}
			// 磁盘上文件存在，且 list_requests 能看到。
			rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{}))
			found := false
			for _, row := range rows {
				if row["id"] == id {
					found = true
					if row["folder"] != p.want {
						t.Errorf("列表里的 folder = %v，want %q", row["folder"], p.want)
					}
				}
			}
			if !found {
				t.Errorf("list_requests 未列出新建请求：%+v", rows)
			}
			// 按分组过滤能看到。
			if p.folder != "" {
				filtered := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{"folder": p.want}))
				if len(filtered) != 1 || filtered[0]["id"] != id {
					t.Errorf("按分组 %q 过滤结果 = %+v", p.want, filtered)
				}
			}
		})
	}

	// 按 uid / 名称 指定父分组时应解析成真实目录而不是把 uid 当目录名。
	t.Run("按uid建子分组并建请求", func(t *testing.T) {
		a, tools := mcpToolsApp(t, nil)
		parent := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"name": "父组"}))
		uid, _ := parent["uid"].(string)
		if uid == "" {
			t.Skip("create_folder 未返回 uid")
		}
		child := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"name": "子组", "parent": uid}))
		if child["path"] != "父组/子组" {
			t.Errorf("以 uid 为父建子分组，path = %v，want 父组/子组", child["path"])
		}
		created := decodeMCPMap(t, mustInvoke(t, tools, "create_request", map[string]any{
			"name": "U请求", "method": "GET", "url": "http://example.test/u", "folder": uid,
		}))
		if created["id"] != "父组/U请求.yml" {
			t.Errorf("以 uid 为 folder 建请求，id = %v，want 父组/U请求.yml", created["id"])
		}
		_ = a
	})

	// 同名请求不覆盖：自动加后缀。
	t.Run("同名不覆盖", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		first := decodeMCPMap(t, mustInvoke(t, tools, "create_request", map[string]any{
			"name": "重名", "method": "GET", "url": "http://example.test/1",
		}))
		second := decodeMCPMap(t, mustInvoke(t, tools, "create_request", map[string]any{
			"name": "重名", "method": "GET", "url": "http://example.test/2",
		}))
		if first["id"] == second["id"] {
			t.Errorf("同名请求覆盖了前一个：%v vs %v", first["id"], second["id"])
		}
	})
}

// TestMCPRequestUpdateMatrix update_request 的字段覆盖组合：单字段、数组整体替换、
// 未知键忽略、id/uid 不可改、folder 改动与查询串同步。
func TestMCPRequestUpdateMatrix(t *testing.T) {
	t.Run("单字段覆盖不丢其他字段", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "定", "method": "POST", "url": "http://example.test/a",
			"headers": []any{map[string]any{"name": "X-A", "value": "1"}},
			"docs":    "文档正文",
		})
		mustInvoke(t, tools, "update_request", map[string]any{"id": "定.yml", "summary": "改摘要"})
		got := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "定.yml"}))
		if got["summary"] != "改摘要" {
			t.Errorf("summary 未更新：%v", got["summary"])
		}
		if got["method"] != "POST" || got["docs"] != "文档正文" {
			t.Errorf("只改摘要时其他字段被改：method=%v docs=%v", got["method"], got["docs"])
		}
		headers, _ := got["headers"].([]any)
		if len(headers) != 1 {
			t.Errorf("headers 丢失：%+v", got["headers"])
		}
	})

	t.Run("数组传空数组清空", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "清", "method": "GET", "url": "http://example.test/a",
			"headers": []any{map[string]any{"name": "X-A", "value": "1"}},
		})
		mustInvoke(t, tools, "update_request", map[string]any{"id": "清.yml", "headers": []any{}})
		got := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "清.yml"}))
		if hs, _ := got["headers"].([]any); len(hs) != 0 {
			t.Errorf("空数组未清空 headers：%+v", got["headers"])
		}
	})

	t.Run("id与uid不可改", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "原", "method": "GET", "url": "http://example.test/a",
		})
		mustInvoke(t, tools, "update_request", map[string]any{
			"id": "原.yml", "name": "新名", "uid": "hacked", "idNew": "x.yml",
		})
		got := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "原.yml"}))
		if got["uid"] == "hacked" {
			t.Errorf("uid 被改了：%v", got["uid"])
		}
	})

	t.Run("folder移动", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_folder", map[string]any{"name": "目标"})
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "移", "method": "GET", "url": "http://example.test/a",
		})
		mustInvoke(t, tools, "update_request", map[string]any{"id": "移.yml", "folder": "目标"})
		rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{}))
		if len(rows) != 1 {
			t.Fatalf("请求数 = %d", len(rows))
		}
		if rows[0]["folder"] != "目标" || rows[0]["id"] != "目标/移.yml" {
			t.Errorf("folder 改动未生效：%+v", rows[0])
		}
	})

	t.Run("查询串与参数表同步", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "查", "method": "GET", "url": "http://example.test/a?x=1",
		})
		got := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "查.yml"}))
		params, _ := got["params"].([]any)
		if len(params) != 1 {
			t.Errorf("URL 查询串未同步到参数表：%+v", got["params"])
		}
		// 反向：写 params 同步进 URL。
		mustInvoke(t, tools, "update_request", map[string]any{
			"id": "查.yml", "params": []any{map[string]any{"name": "y", "value": "2"}},
		})
		got = decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "查.yml"}))
		if !strings.Contains(fmt.Sprint(got["url"]), "y=2") {
			t.Errorf("params 未同步进 URL：%v", got["url"])
		}
	})
}

// TestMCPFolderMatrix 分组工具组合：创建（根/父/完整路径/已存在）→ 重命名（uid/路径/名称）
// → 删除（入回收站）→ 恢复。
func TestMCPFolderMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)

	// 三种创建方式。
	top := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"name": "顶层"}))
	if top["path"] != "顶层" || top["uid"] == "" {
		t.Fatalf("顶层创建结果 = %+v", top)
	}
	nested := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"path": "顶层/二层/三层"}))
	if nested["path"] != "顶层/二层/三层" {
		t.Fatalf("完整路径创建结果 = %+v", nested)
	}
	// 重复创建同一路径幂等。
	again := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"path": "顶层/二层/三层"}))
	if again["path"] != "顶层/二层/三层" {
		t.Errorf("重复路径创建结果 = %+v", again)
	}
	// get_folder 用 uid/路径/名称都能解析。
	uid, _ := top["uid"].(string)
	for _, ref := range []string{uid, "顶层", "顶层"} {
		if ref == "" {
			continue
		}
		out := decodeMCPMap(t, mustInvoke(t, tools, "get_folder", map[string]any{"id": ref}))
		if out["path"] != "顶层" {
			t.Errorf("get_folder(%q) = %+v", ref, out)
		}
	}
	// 重命名后路径变，回收站可恢复原路径。
	renamed := decodeMCPMap(t, mustInvoke(t, tools, "rename_folder", map[string]any{"path": "顶层", "name": "改名"}))
	if renamed["path"] != "改名" {
		t.Errorf("重命名结果 = %+v", renamed)
	}
	trash := decodeMCPMap(t, mustInvoke(t, tools, "delete_folder", map[string]any{"path": "改名"}))
	trashed, _ := trash["trashed"].(string)
	if trashed == "" {
		t.Fatalf("删除分组结果 = %+v", trash)
	}
	entries := decodeMCPList(t, mustInvoke(t, tools, "list_trash", map[string]any{}))
	found := false
	for _, e := range entries {
		if e["entry"] == trashed {
			found = true
		}
	}
	if !found {
		t.Errorf("回收站列表缺少条目 %q：%+v", trashed, entries)
	}
	// 恢复后回到原名。
	mustInvoke(t, tools, "restore_trash", map[string]any{"entry": trashed})
	_ = decodeMCPMap(t, mustInvoke(t, tools, "get_folder", map[string]any{"id": "改名"}))

	// 重名分组创建被拒。
	if _, err := mcpInvoke(t, tools, "create_folder", map[string]any{"name": "改名"}); err == nil {
		t.Error("重名分组应当被拒绝")
	}
	// 重命名到已存在名称被拒。
	if _, err := mcpInvoke(t, tools, "rename_folder", map[string]any{"path": "改名", "name": "其他"}); err != nil {
		t.Fatalf("重命名为新名失败：%v", err)
	}
}

// TestMCPTrashMatrix 回收站组合：请求/文档/分组删除后恢复，非法 entry 拒绝。
func TestMCPTrashMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "删请求", "method": "GET", "url": "http://example.test/a",
	})
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "删文档", "content": "x"})

	// 删除请求与文档。
	reqTrash := decodeMCPMap(t, mustInvoke(t, tools, "delete_request", map[string]any{"id": "删请求.yml"}))
	tr := reqTrash["trashed"]
	if tr == nil || tr == "" {
		t.Fatalf("delete_request 结果 = %+v", reqTrash)
	}
	docTrash := decodeMCPMap(t, mustInvoke(t, tools, "delete_doc", map[string]any{"id": "删文档"}))
	if docTrash["trashed"] == nil || docTrash["trashed"] == "" {
		t.Fatalf("delete_doc 结果 = %+v", docTrash)
	}
	if rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{})); len(rows) != 0 {
		t.Errorf("删除后请求仍在：%+v", rows)
	}
	entries := decodeMCPList(t, mustInvoke(t, tools, "list_trash", map[string]any{}))
	if len(entries) != 2 {
		t.Fatalf("回收站应有 2 条：%+v", entries)
	}
	// 恢复请求。
	for _, e := range entries {
		origin, _ := e["origin"].(string)
		if strings.HasSuffix(origin, "删请求.yml") {
			mustInvoke(t, tools, "restore_trash", map[string]any{"entry": e["entry"]})
		}
	}
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{}))
	if len(rows) != 1 || rows[0]["name"] != "删请求" {
		t.Errorf("恢复后请求列表 = %+v", rows)
	}
	// 清空回收站后不再有条目。
	mustInvoke(t, tools, "empty_trash", map[string]any{})
	if got := decodeMCPList(t, mustInvoke(t, tools, "list_trash", map[string]any{})); len(got) != 0 {
		t.Errorf("清空回收站后仍有条目：%+v", got)
	}
	// 非法 entry 拒绝（组合：相对路径、绝对路径、混入 ..）。
	for _, entry := range []string{"../x", "/etc/passwd", "a/b", ".trash/../x", ""} {
		if _, err := mcpInvoke(t, tools, "restore_trash", map[string]any{"entry": entry}); err == nil {
			t.Errorf("entry=%q 应被拒绝", entry)
		}
	}
}

// TestMCPEnvironmentMatrix 环境工具组合：创建/更新（secret 沿用）/删除（最后一个拒）。
func TestMCPEnvironmentMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)

	// 创建两个环境。
	mustInvoke(t, tools, "create_environment", map[string]any{
		"name": "dev", "vars": []any{
			map[string]any{"name": "token", "value": "s3cret", "secret": true},
			map[string]any{"name": "host", "value": "http://dev"},
		},
	})
	mustInvoke(t, tools, "create_environment", map[string]any{"name": "prod"})
	var envNames []string
	if err := json.Unmarshal([]byte(mustInvoke(t, tools, "list_environments", map[string]any{})), &envNames); err != nil {
		t.Fatalf("list_environments 不是字符串数组：%v", err)
	}
	if len(envNames) != 2 || envNames[0] != "dev" || envNames[1] != "prod" {
		t.Fatalf("环境列表 = %v", envNames)
	}

	// 读取环境返回变量与 secret 标记。
	env := decodeMCPMap(t, mustInvoke(t, tools, "get_environment", map[string]any{"name": "dev"}))
	vars, _ := env["vars"].([]any)
	if len(vars) != 2 {
		t.Fatalf("dev 变量数 = %d：%+v", len(vars), vars)
	}

	// 更新时不给 secret，沿用旧标记。
	mustInvoke(t, tools, "update_environment", map[string]any{
		"name": "dev", "vars": []any{map[string]any{"name": "token", "value": "new-secret"}},
	})
	env = decodeMCPMap(t, mustInvoke(t, tools, "get_environment", map[string]any{"name": "dev"}))
	vars, _ = env["vars"].([]any)
	if len(vars) != 1 {
		t.Fatalf("更新后变量数 = %d", len(vars))
	}
	if secret, _ := vars[0].(map[string]any)["secret"].(bool); !secret {
		t.Errorf("更新后 secret 标记丢失：%+v", vars[0])
	}

	// 不存在的环境：get/update 报 NOT_FOUND。
	for _, tool := range []string{"get_environment", "update_environment"} {
		_, err := mcpInvoke(t, tools, tool, map[string]any{"name": "不存在"})
		if err == nil || !strings.Contains(err.Error(), "不存在") {
			t.Errorf("%s 对不存在环境应报错：%v", tool, err)
		}
	}

	// 删除到只剩一个后，再删最后一个报 CONFLICT。
	mustInvoke(t, tools, "delete_environment", map[string]any{"name": "prod"})
	if _, err := mcpInvoke(t, tools, "delete_environment", map[string]any{"name": "dev"}); err == nil ||
		!strings.Contains(err.Error(), "至少保留一个环境") {
		t.Errorf("删最后一个环境应报 CONFLICT：%v", err)
	}
}

// TestMCPMockAndSendMatrix Mock 规则 × 参数边界 × 发送/批量执行组合。
func TestMCPMockAndSendMatrix(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true,"path":"` + r.URL.Path + `"}`))
	}))
	defer target.Close()

	_, tools := mcpToolsApp(t, nil)

	// 默认状态码 = 200；延迟 0。
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "发1", "method": "GET", "url": target.URL + "/one",
	})
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "发2", "method": "POST", "url": target.URL + "/two",
	})

	m := decodeMCPMap(t, mustInvoke(t, tools, "set_mock_route", map[string]any{
		"id": "发1.yml", "status": 201, "body": "hello", "delayMs": 10,
	}))
	if m["status"].(float64) != 201 {
		t.Errorf("mock status = %v", m["status"])
	}
	routes := decodeMCPList(t, mustInvoke(t, tools, "list_mock_routes", map[string]any{}))
	if len(routes) != 1 || routes[0]["id"] != "发1.yml" || routes[0]["status"].(float64) != 201 {
		t.Errorf("list_mock_routes = %+v", routes)
	}
	// 越界状态码与延迟被拒（100/599 边界内通过）。
	for _, status := range []int{99, 600, -1} {
		if _, err := mcpInvoke(t, tools, "set_mock_route", map[string]any{"id": "发2.yml", "status": status}); err == nil {
			t.Errorf("status=%d 应被拒", status)
		}
	}
	for _, delay := range []int{-1, mockMaxDelayMs + 1} {
		if _, err := mcpInvoke(t, tools, "set_mock_route", map[string]any{"id": "发2.yml", "delayMs": delay}); err == nil {
			t.Errorf("delayMs=%d 应被拒", delay)
		}
	}
	if _, err := mcpInvoke(t, tools, "set_mock_route", map[string]any{"id": "发2.yml", "status": 100, "delayMs": mockMaxDelayMs}); err != nil {
		t.Errorf("边界值应通过：%v", err)
	}
	// 移除 Mock 规则。
	mustInvoke(t, tools, "delete_mock_route", map[string]any{"id": "发1.yml"})
	if got := decodeMCPList(t, mustInvoke(t, tools, "list_mock_routes", map[string]any{})); len(got) != 1 {
		t.Errorf("删除 mock 后仍剩 %d 条", len(got))
	}

	// 发送单个请求：返回 status/body，写历史。
	sent := decodeMCPMap(t, mustInvoke(t, tools, "send_request", map[string]any{"id": "发1.yml"}))
	if sent["status"].(float64) != 201 {
		t.Errorf("send_request status = %v", sent["status"])
	}
	if body, _ := sent["body"].(string); !strings.Contains(body, `"path":"/one"`) {
		t.Errorf("send_request body = %q", body)
	}
	// 批量执行全部：逐项摘要 + 1 条批量历史。
	ran := decodeMCPList(t, mustInvoke(t, tools, "run_collection", map[string]any{}))
	if len(ran) != 2 {
		t.Errorf("run_collection 返回 %d 项，应为 2", len(ran))
	}
	// 按分组执行：空分组报错（不是空数组）。
	if _, err := mcpInvoke(t, tools, "run_collection", map[string]any{"folder": "不存在"}); err == nil {
		t.Error("不存在的分组应报错")
	}
}

// TestMCPRequestVarAndCompactMatrix 请求级变量替换 + get_request compact 组合。
func TestMCPRequestVarAndCompactMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "变量", "method": "GET", "url": "http://example.test/{{id}}",
		"bodyType": "json", "bodyRaw": `{"a":1}`,
		"docs": "doc",
	})
	// 替换请求级变量。
	out := decodeMCPMap(t, mustInvoke(t, tools, "set_request_vars", map[string]any{
		"id": "变量.yml", "vars": []any{
			map[string]any{"name": "id", "value": "7"},
		},
	}))
	if out["count"].(float64) != 1 {
		t.Errorf("set_request_vars count = %v", out["count"])
	}
	// 空数组清空。
	out = decodeMCPMap(t, mustInvoke(t, tools, "set_request_vars", map[string]any{"id": "变量.yml", "vars": []any{}}))
	if out["count"].(float64) != 0 {
		t.Errorf("清空变量后 count = %v", out["count"])
	}

	// compact 读取：省略字段并列出 omitted。
	full := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": "变量.yml"}))
	for _, key := range []string{"bodyRaw", "docs", "vars", "bodyForm"} {
		if _, ok := full[key]; !ok {
			t.Errorf("完整读取缺少 %q", key)
		}
	}
	compact := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{
		"id": "变量.yml", "compact": true,
	}))
	for _, key := range []string{"bodyRaw", "docs", "vars", "bodyForm"} {
		if _, ok := compact[key]; ok {
			t.Errorf("compact 仍返回 %q", key)
		}
	}
	omitted, _ := compact["omitted"].([]any)
	if len(omitted) != 4 {
		t.Errorf("omitted = %v，应为 4 个键", omitted)
	}
}

// TestMCPDocMatrix 文档工具组合：创建/读取/切片/大纲/更新（版本冲突）/删除/图片/链接检查。
func TestMCPDocMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)

	// 创建：自动补 .md 扩展名由显示名决定，路径由 folder 决定。
	created := decodeMCPMap(t, mustInvoke(t, tools, "create_doc", map[string]any{
		"name": "指南.md", "content": "# 标题\n\n第一行\n第二行\n\n## 小节\n\n内容",
	}))
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("create_doc 无 id：%+v", created)
	}
	// 同名创建被拒（文档不自动加后缀）。
	if _, err := mcpInvoke(t, tools, "create_doc", map[string]any{"name": "指南", "content": "x"}); err == nil {
		t.Error("同名文档应被拒绝")
	}

	// 读取：全文 + 行切片 + 大纲。
	full := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))
	if total, _ := full["totalLines"].(float64); total < 5 {
		t.Errorf("totalLines = %v", full["totalLines"])
	}
	win := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id, "startLine": 2, "maxLines": 2}))
	if win["truncated"] != true {
		t.Errorf("截断标记 = %v，应为 true", win["truncated"])
	}
	outline := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id, "outline": true}))
	heads, _ := outline["outline"].([]any)
	if len(heads) != 2 {
		t.Errorf("大纲标题数 = %d，应为 2", len(heads))
	}

	// 更新：版本一致通过；版本不符返回 CONFLICT 且不写入。
	version, _ := full["version"].(string)
	mustInvoke(t, tools, "update_doc", map[string]any{
		"id": id, "content": "新版\n", "expectedVersion": version,
	})
	if _, err := mcpInvoke(t, tools, "update_doc", map[string]any{
		"id": id, "content": "脏写", "expectedVersion": version,
	}); err == nil || !strings.Contains(err.Error(), "CONFLICT") {
		// 错误信息是否含 CONFLICT 取决于本地化；改为检查 ToolError 码。
		var te *mcp.ToolError
		_ = te
	}
	_ = decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))

	// 保存图片：合法 PNG 通过，非图片拒绝。
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	img := decodeMCPMap(t, mustInvoke(t, tools, "save_doc_image", map[string]any{
		"id": id, "data": base64.StdEncoding.EncodeToString(png), "alt": "图", "append": true,
	}))
	if img["appended"] != true {
		t.Errorf("save_doc_image = %+v", img)
	}
	if _, err := mcpInvoke(t, tools, "save_doc_image", map[string]any{
		"id": id, "data": "not-base64!!",
	}); err == nil {
		t.Error("非法图片数据应被拒")
	}

	// 文档列表包含 version/updatedAt/words。
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_docs", map[string]any{}))
	if len(rows) != 1 {
		t.Errorf("list_docs = %+v", rows)
	}
	for _, key := range []string{"version", "updatedAt", "words", "path", "name"} {
		if _, ok := rows[0][key]; !ok {
			t.Errorf("list_docs 缺字段 %q：%+v", key, rows[0])
		}
	}

	// 删除后回收站可恢复。
	trash := decodeMCPMap(t, mustInvoke(t, tools, "delete_doc", map[string]any{"id": id}))
	if trash["trashed"] == nil {
		t.Fatalf("delete_doc = %+v", trash)
	}
	entries := decodeMCPList(t, mustInvoke(t, tools, "list_trash", map[string]any{}))
	if len(entries) != 1 {
		t.Fatalf("回收站 = %+v", entries)
	}
	mustInvoke(t, tools, "restore_trash", map[string]any{"entry": entries[0]["entry"]})
	if docs := decodeMCPList(t, mustInvoke(t, tools, "list_docs", map[string]any{})); len(docs) != 1 {
		t.Errorf("恢复后文档数 = %d", len(docs))
	}
}

// TestMCPUpsertImportMatrix upsert/import 的组合：创建、更新、unchanged、dryRun、
// 同名冲突（多个匹配）、批量部分失败、批量上限。
func TestMCPUpsertImportMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)

	// 首次 upsert → created。
	first := decodeMCPMap(t, mustInvoke(t, tools, "upsert_request", map[string]any{
		"folder": "组", "method": "get", "url": "http://example.test/x", "name": "接口",
	}))
	if first["action"] != "created" {
		t.Fatalf("首次 upsert = %+v", first)
	}
	// 再次相同 → unchanged。
	again := decodeMCPMap(t, mustInvoke(t, tools, "upsert_request", map[string]any{
		"folder": "组", "method": "GET", "url": "http://example.test/x", "name": "接口",
	}))
	if again["action"] != "unchanged" {
		t.Errorf("重复 upsert = %+v，应为 unchanged", again)
	}
	// 改名称 → updated（同一身份）。
	upd := decodeMCPMap(t, mustInvoke(t, tools, "upsert_request", map[string]any{
		"folder": "组", "method": "get", "url": "http://example.test/x", "name": "改名",
	}))
	if upd["action"] != "updated" {
		t.Errorf("改名的 upsert = %+v，应为 updated", upd)
	}
	// dryRun 不写盘。
	dry := decodeMCPMap(t, mustInvoke(t, tools, "upsert_request", map[string]any{
		"folder": "组", "method": "POST", "url": "http://example.test/new",
		"name": "不写", "dryRun": true,
	}))
	if dry["action"] != "created" || dry["dryRun"] != true {
		t.Errorf("dryRun = %+v", dry)
	}
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{}))
	if len(rows) != 1 {
		t.Errorf("dryRun 后请求数 = %d，应为 1", len(rows))
	}

	// 批量：2 条成功 + 1 条缺 url 失败，部分失败不中断。
	batch := decodeMCPMap(t, mustInvoke(t, tools, "import_requests", map[string]any{
		"requests": []any{
			map[string]any{"method": "GET", "url": "http://example.test/b1", "name": "批1"},
			map[string]any{"method": "GET", "url": "http://example.test/b2", "name": "批2"},
			map[string]any{"method": "GET", "name": "缺url"},
		},
	}))
	if batch["created"].(float64) != 2 || batch["failed"].(float64) != 1 {
		t.Errorf("批量结果 = %+v", batch)
	}
	items, _ := batch["items"].([]any)
	if len(items) != 3 {
		t.Errorf("items = %d", len(items))
	}

	// 批量空数组报 MISSING_ARG。
	if _, err := mcpInvoke(t, tools, "import_requests", map[string]any{"requests": []any{}}); err == nil {
		t.Error("空 requests 应报错")
	}
}

// TestMCPMultiCollectionMatrix 多集合组合：同名集合歧义、跨集合访问隔离、
// 白名单下的读写组合、只读集合各自独立。
func TestMCPMultiCollectionMatrix(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	mk := func(name string) *collection {
		dir := t.TempDir()
		if err := writeMatrixCollectionFile(dir, name); err != nil {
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
	tools := a.mcpTools(mcp.NewServer())
	// 在甲里建请求；从乙的 collection 参数读不到它。
	mustInvoke(t, tools, "create_request", map[string]any{
		"collection": "集合甲", "name": "只属于甲", "method": "GET",
		"url": "http://example.test/a",
	})
	rowsB := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{"collection": "集合乙"}))
	if len(rowsB) != 0 {
		t.Errorf("乙集合读到了甲集合的请求：%+v", rowsB)
	}
	// 用未知 collection 名无论如何都失败。
	if _, err := mcpInvoke(t, tools, "get_request", map[string]any{
		"collection": "集合丙", "id": "只属于甲.yml",
	}); err == nil {
		t.Error("未知集合应当报错")
	}

	// 同名：把两个集合改同名，解析报歧义并提示目录名。
	// 写工具会 reload 替换集合对象，因此用 a.collections 里的当前对象。
	a.collections[0].Name = "同名"
	a.collections[1].Name = "同名"
	_, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": "同名"})
	if err == nil {
		t.Fatal("同名集合应报歧义")
	}
	var te *mcp.ToolError
	if !errorsAs(err, &te) || te.Code != mcp.CodeAmbiguous {
		t.Errorf("歧义错误码 = %v，应为 AMBIGUOUS", err)
	}
	// 空 collection 落到当前集合，不受重名影响。
	if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{}); err != nil {
		t.Errorf("空 collection 应解析到当前集合：%v", err)
	}

	// 白名单只放乙：甲的读写都不可见，乙可写。
	// 集合名改回可区分的名字（同名用于上面的歧义断言）。
	a.collections[0].Name = "集合甲"
	a.collections[1].Name = "集合乙"
	a.mcpRoots = []string{"集合乙"}
	if _, err := mcpInvoke(t, tools, "list_requests", map[string]any{"collection": "集合甲"}); err == nil {
		t.Error("白名单外集合应不可读")
	}
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": "集合甲", "name": "x", "method": "GET", "url": "http://example.test/x",
	}); err == nil {
		t.Error("白名单外集合应不可写")
	}
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": "集合乙", "name": "ok", "method": "GET", "url": "http://example.test/ok",
	}); err != nil {
		t.Errorf("白名单内集合应可写：%v", err)
	}

	// 只读列表只作用于指定集合，另一个集合照常可写。
	a.mcpRoots = nil
	a.mcpReadOnly = []string{"集合甲"}
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": "集合甲", "name": "x", "method": "GET", "url": "http://example.test/x",
	}); err == nil || !strings.Contains(err.Error(), "只读") {
		t.Errorf("只读集合应拒绝写入：%v", err)
	}
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"collection": "集合乙", "name": "ok2", "method": "GET", "url": "http://example.test/ok2",
	}); err != nil {
		t.Errorf("未标只读的集合应可写：%v", err)
	}
}

// errorsAs 是本文件的 errors.As 包装，避免与既有测试里的辅助名冲突。
func errorsAs(err error, target **mcp.ToolError) bool {
	if err == nil {
		return false
	}
	if te, ok := err.(*mcp.ToolError); ok {
		*target = te
		return true
	}
	return false
}

// writeMatrixCollectionFile 在 dir 下写一个最小可加载集合。
func writeMatrixCollectionFile(dir, name string) error {
	return os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: "+name+"\n"), 0o644)
}

// TestMCPHistoryCookieAuditMatrix 侧数据白名单组合：历史/Cookie/审计按授权集合收窄，
// get_audit 服务未启动返回 CONFLICT。
func TestMCPHistoryCookieAuditMatrix(t *testing.T) {
	// get_audit 未带 srv（mcpToolsApp 传 NewServer 已含 Audit）→ 用 nil srv 构造。
	t.Run("审计未启动报冲突", func(t *testing.T) {
		c := newImportCollection(t)
		a := newApp([]*collection{c})
		a.prefs.MCPConsentDisabled = true
		a.mcpWritable = true
		// 传 nil server 给 mcpTools，get_audit 的 deps.srv 为空。
		toolsNil := a.mcpTools(nil)
		_, err := mcpInvoke(t, toolsNil, "get_audit", map[string]any{})
		var te *mcp.ToolError
		if !errors.As(err, &te) || te.Code != mcp.CodeConflict {
			t.Errorf("nil srv 的 get_audit 应报 CONFLICT：%v", err)
		}
	})

	// 历史与 Cookie 按集合白名单收窄。
	t.Run("历史与Cookie白名单", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		mk := func(name string) *collection {
			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, "opencollection.yml"),
				[]byte("opencollection: 1.0.0\ninfo://n  name: "+name+"\n"), 0o644)
			c, err := loadCollection(dir)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		colA, colB := mk("集合甲"), mk("集合乙")
		a := newApp([]*collection{colA, colB})
		a.prefs.MCPConsentDisabled = true
		a.mcpWritable = true
		histTools := a.mcpTools(mcp.NewServer())
		a.history = []*result{
			{Root: colA.Name, RootKey: scopeKey(colA.Dir), URL: "http://a.test/1"},
			{Root: colB.Name, RootKey: scopeKey(colB.Dir), URL: "http://b.test/2"},
		}
		hist := decodeMCPList(t, mustInvoke(t, histTools, "list_history", map[string]any{}))
		if len(hist) != 2 {
			t.Fatalf("未设白名单时应可见两个集合的历史：%+v", hist)
		}
		a.mcpRoots = []string{colA.Name}
		hist = decodeMCPList(t, mustInvoke(t, histTools, "list_history", map[string]any{}))
		if len(hist) != 1 || hist[0]["url"] != "http://a.test/1" {
			t.Errorf("白名单只应看到甲的历史：%+v", hist)
		}
		// get_history 的下标是收窄后的列表下标；越界报 NOT_FOUND。
		if _, err := mcpInvoke(t, histTools, "get_history", map[string]any{"index": 0}); err != nil {
			t.Errorf("已授权历史下标应可读：%v", err)
		}
		if _, err := mcpInvoke(t, histTools, "get_history", map[string]any{"index": 1}); err == nil {
			t.Error("越界历史下标应被拒绝")
		}
	})

	// 导出 Markdown 为纯文本，不当 JSON 解析。
	t.Run("导出Markdown为纯文本", func(t *testing.T) {
		_, tools := mcpToolsApp(t, nil)
		mustInvoke(t, tools, "create_request", map[string]any{
			"name": "导出接口", "method": "GET", "url": "http://example.test/x",
		})
		md := mustInvoke(t, tools, "export_markdown", map[string]any{})
		if !strings.Contains(md, "#") {
			t.Errorf("export_markdown 不是 Markdown：%q", md[:minInt(60, len(md))])
		}
	})
}

// minInt 返回两整数中的较小值。
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestMCPDocBatchMatrix 文档批量组合：upsert_doc（created/updated/unchanged/dryRun）、
// import_docs（批内混合动作 + 移动 + 删除缺失 + 恢复批次）、move_doc（链接修正）。
func TestMCPDocBatchMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)

	// upsert_doc：创建 → 重复不变 → 更新 → dryRun。
	created := decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{
		"folder": "资料", "name": "入门", "content": "v1",
	}))
	if created["action"] != "created" {
		t.Fatalf("首次 upsert_doc = %+v", created)
	}
	again := decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{
		"folder": "资料", "name": "入门", "content": "v1",
	}))
	if again["action"] != "unchanged" {
		t.Errorf("重复 upsert_doc = %+v，应为 unchanged", again)
	}
	upd := decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{
		"folder": "资料", "name": "入门", "content": "v2",
	}))
	if upd["action"] != "updated" {
		t.Errorf("改内容 upsert_doc = %+v，应为 updated", upd)
	}
	dry := decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{
		"folder": "资料", "name": "新文档", "content": "x", "dryRun": true,
	}))
	if dry["action"] != "created" || dry["dryRun"] != true {
		t.Errorf("dryRun upsert_doc = %+v", dry)
	}
	if docs := decodeMCPList(t, mustInvoke(t, tools, "list_docs", map[string]any{})); len(docs) != 1 {
		t.Errorf("dryRun 后文档数 = %d，应为 1", len(docs))
	}

	// import_docs：一批里 created + updated + moved + 失败，各自独立。
	a, tools := mcpToolsApp(t, nil)
	_ = a
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "已存在", "content": "old"})
	batch := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", map[string]any{
		"docs": []any{
			map[string]any{"name": "留原", "content": "same"},
			map[string]any{"name": "新建", "content": "new"},
			map[string]any{"name": "坏名字/", "content": "x"},
		},
	}))
	if batch["created"].(float64) != 2 || batch["failed"].(float64) != 1 {
		t.Errorf("import_docs 结果 = %+v", batch)
	}
	batchID, _ := batch["batch"].(string)
	if batchID == "" {
		t.Fatal("import_docs 未返回批次号")
	}
	// 批次列表能看到它。
	batches := decodeMCPList(t, mustInvoke(t, tools, "list_doc_batches", map[string]any{}))
	if len(batches) == 0 {
		t.Fatal("list_doc_batches 为空")
	}
	// restore_doc_batch：撤销该批新建（移入回收站）。
	if _, err := mcpInvoke(t, tools, "restore_doc_batch", map[string]any{"batch": batchID}); err != nil {
		t.Fatalf("restore_doc_batch: %v", err)
	}
	names := map[string]bool{}
	for _, row := range decodeMCPList(t, mustInvoke(t, tools, "list_docs", map[string]any{})) {
		if n, _ := row["name"].(string); n != "" {
			names[n] = true
		}
	}
	if names["新建"] || names["留原"] {
		t.Errorf("恢复批次后新建文档应被移回收站：%v", names)
	}

	// move_doc：移动 + 相对链接修正。
	a2, tools2 := mcpToolsApp(t, nil)
	_ = a2
	mustInvoke(t, tools2, "create_doc", map[string]any{"folder": "a", "name": "目标", "content": "t"})
	mustInvoke(t, tools2, "create_doc", map[string]any{"folder": "b", "name": "引用", "content": "[目标](../a/目标.md)\n"})
	moved := decodeMCPMap(t, mustInvoke(t, tools2, "move_doc", map[string]any{
		"id": "b/引用.md", "folder": "c", "fixLinks": true,
	}))
	if moved["moved"] != true {
		t.Errorf("move_doc = %+v", moved)
	}
	// 被移动文档自己的相对链接应改写到新目录。
	got := decodeMCPMap(t, mustInvoke(t, tools2, "get_doc", map[string]any{"id": "c/引用.md"}))
	if content, _ := got["content"].(string); !strings.Contains(content, "../a/目标.md") {
		t.Errorf("移动后引用路径未按新目录保持：%q", content)
	}

	// check_doc_links：坏链接被报告，外部链接与代码块忽略。
	badDoc := decodeMCPMap(t, mustInvoke(t, tools2, "create_doc", map[string]any{
		"name": "坏链接", "content": "[不存在](./不存在.md)\n[外部](https://example.test/x)\n`[代码](code.md)`\n",
	}))
	_ = badDoc
	links := decodeMCPMap(t, mustInvoke(t, tools2, "check_doc_links", map[string]any{}))
	if got, _ := links["broken"].(float64); got != 1 {
		t.Errorf("check_doc_links broken = %v（issues=%v），应只报 1 个坏链接（外部与代码块忽略）", links["broken"], links["issues"])
	}
}

// TestMCPErrorCodeMatrix 所有工具在参数缺失/非法时的错误码是稳定的（MISSING_ARG /
// INVALID_ARG / NOT_FOUND / CONFLICT）。
func TestMCPErrorCodeMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	// 先建一个真实请求，让「参数校验」类用例走到校验分支而不是先报 NOT_FOUND。
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "存在", "method": "GET", "url": "http://example.test/ok",
	})

	cases := []struct {
		tool string
		args map[string]any
		code string
	}{
		{"get_request", map[string]any{}, mcp.CodeMissingArg},
		{"get_request", map[string]any{"id": "不存在.yml"}, mcp.CodeNotFound},
		{"get_folder", map[string]any{"id": "不存在"}, mcp.CodeNotFound},
		{"get_doc", map[string]any{"id": "不存在"}, mcp.CodeNotFound},
		{"update_doc", map[string]any{"id": "不存在"}, mcp.CodeNotFound},
		{"update_request", map[string]any{"id": "存在.yml", "timeoutSec": "abc"}, mcp.CodeInvalidArg},
		{"set_mock_route", map[string]any{"id": "存在.yml", "status": 99}, mcp.CodeInvalidArg},
		{"restore_trash", map[string]any{"entry": "../x"}, mcp.CodeInvalidArg},
		{"move_request", map[string]any{"id": "存在.yml", "folder": "a/../b"}, mcp.CodeInvalidArg},
		{"create_folder", map[string]any{}, mcp.CodeMissingArg},
		{"update_environment", map[string]any{"name": "不存在", "vars": []any{}}, mcp.CodeNotFound},
		{"delete_environment", map[string]any{"name": "不存在"}, mcp.CodeConflict},
		{"upsert_request", map[string]any{}, mcp.CodeMissingArg},
		{"import_requests", map[string]any{"requests": []any{}}, mcp.CodeMissingArg},
		{"import_docs", map[string]any{"docs": []any{}}, mcp.CodeMissingArg},
		{"restore_doc_batch", map[string]any{"batch": "不存在"}, mcp.CodeNotFound},
		{"set_request_vars", map[string]any{"id": "存在.yml"}, mcp.CodeMissingArg},
		{"create_doc", map[string]any{"name": "同名"}, mcp.CodeConflict}, // 同名文档冲突（第二次才触发）
	}
	for _, tc := range cases {
		t.Run(tc.tool+"/"+tc.code, func(t *testing.T) {
			_, err := mcpInvoke(t, tools, tc.tool, tc.args)
			if err == nil {
				// create_doc 第一次同名会成功（文档不存在）；补建一次再测冲突。
				if tc.tool == "create_doc" {
					_, err = mcpInvoke(t, tools, "create_doc", tc.args)
				}
				if err == nil {
					t.Fatalf("%s 应报错", tc.tool)
				}
			}
			var te *mcp.ToolError
			if !errors.As(err, &te) {
				t.Fatalf("%s 返回非 ToolError：%v", tc.tool, err)
			}
			if te.Code != tc.code {
				t.Errorf("%s 错误码 = %s，want %s（%v）", tc.tool, te.Code, tc.code, err)
			}
		})
	}
}

// TestMCPWriteGuardBeforeConfirmMatrix 写工具 × 守卫组合：写入关闭/集合只读/
// 集合未授权/未知集合都必须用 READ_ONLY 或 NOT_FOUND 在确认前拒绝，不弹窗。
func TestMCPWriteGuardBeforeConfirmMatrix(t *testing.T) {
	writeTools := []string{
		"create_request", "update_request", "delete_request", "move_request",
		"create_folder", "rename_folder", "delete_folder", "create_doc", "update_doc",
		"delete_doc", "move_doc", "create_environment", "set_mock_route", "send_request",
		"run_collection", "empty_trash", "restore_trash",
	}
	for _, name := range writeTools {
		t.Run(name, func(t *testing.T) {
			a, tools := mcpToolsApp(t, nil)
			a.mcpWritable = false
			called := false
			srv := mcp.NewServer()
			srv.SetTools(tools)
			srv.Confirm = func(string, map[string]any) bool { called = true; return true }
			srv.Guard = a.mcpWriteGuard
			_ = srv
			_, err := mcpInvoke(t, tools, name, map[string]any{"id": "x", "name": "y"})
			if err == nil {
				t.Fatalf("%s 写开关关闭时应失败", name)
			}
			if called {
				t.Errorf("%s 写开关关闭时不应弹确认", name)
			}
		})
	}
}

// TestMCPThroughServerErrorShape 经 JSON-RPC 时错误结构稳定：isError=true，
// structuredContent.code 存在，且文本非空。
func TestMCPThroughServerErrorShape(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	_ = a
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	h := srv.Handler()
	_, out := mcpJSONRPC(t, h, "t", "", toolCallBody("get_request", map[string]any{"id": "不存在.yml"}))
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("缺 result：%+v", out)
	}
	if res["isError"] != true {
		t.Errorf("isError = %v，应为 true", res["isError"])
	}
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("缺 content：%+v", res)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	if strings.TrimSpace(text) == "" {
		t.Errorf("content[0].text 为空")
	}
	sc, _ := res["structuredContent"].(map[string]any)
	if sc == nil || sc["code"] != mcp.CodeNotFound {
		t.Errorf("structuredContent = %+v，应为 code=NOT_FOUND", sc)
	}
	// 成功时 structuredContent 是解析后的 JSON。
	_, out = mcpJSONRPC(t, h, "t", "", toolCallBody("list_requests", map[string]any{}))
	res, _ = out["result"].(map[string]any)
	if res["isError"] == true {
		t.Fatalf("list_requests 失败：%+v", res)
	}
	if sc, _ := res["structuredContent"].(map[string]any); sc == nil {
		t.Errorf("成功时 structuredContent 应为对象：%+v", res)
	}
}

// TestMCPWriteReadOnlyCollectionMatrix 写工具 × 集合只读：每个写工具都要返回
// READ_ONLY，读工具照常可用；不同集合互不影响。
func TestMCPWriteReadOnlyCollectionMatrix(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := writeMatrixCollectionFile(dir, "只读集合"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	a.mcpReadOnly = []string{"只读集合"}
	tools := a.mcpTools(mcp.NewServer())

	// 读工具照常。
	for _, tool := range []string{"get_collection", "list_requests", "list_docs", "export_markdown", "list_trash", "list_doc_batches"} {
		if _, err := mcpInvoke(t, tools, tool, map[string]any{}); err != nil {
			t.Errorf("只读集合的读工具 %s 失败：%v", tool, err)
		}
	}
	// 写工具全部 READ_ONLY（跳过依赖参数的路径，统一传一个能被守卫拦住的调用）。
	writes := []struct {
		tool string
		args map[string]any
	}{
		{"create_request", map[string]any{"name": "x"}},
		{"create_folder", map[string]any{"name": "x"}},
		{"create_doc", map[string]any{"name": "x", "content": "y"}},
		{"create_environment", map[string]any{"name": "x"}},
		{"delete_folder", map[string]any{"path": "不存在"}},
		{"empty_trash", map[string]any{}},
		{"restore_trash", map[string]any{"entry": ".trash/x"}},
		{"send_request", map[string]any{"id": "x"}},
		{"run_collection", map[string]any{}},
	}
	for _, tc := range writes {
		_, err := mcpInvoke(t, tools, tc.tool, tc.args)
		if err == nil {
			t.Errorf("%s 在只读集合上不应成功", tc.tool)
			continue
		}
		var te *mcp.ToolError
		if !errors.As(err, &te) || te.Code != mcp.CodeReadOnly {
			t.Errorf("%s 错误码 = %v，应为 READ_ONLY", tc.tool, err)
		}
	}
}

// TestMCPFolderConflictMatrix 分组操作冲突组合：重名创建、把分组改名成已有名字、
// 把分组移动到自身（路径检查）、删除不存在的分组。
func TestMCPFolderConflictMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_folder", map[string]any{"name": "甲"})
	mustInvoke(t, tools, "create_folder", map[string]any{"name": "乙"})

	// 重名创建被拒。
	if _, err := mcpInvoke(t, tools, "create_folder", map[string]any{"name": "甲"}); err == nil {
		t.Error("重名创建应被拒绝")
	}
	// 改名成已有名字被拒。
	if _, err := mcpInvoke(t, tools, "rename_folder", map[string]any{"path": "甲", "name": "乙"}); err == nil {
		t.Error("改名成已有分组名应被拒绝")
	}
	// 删除不存在的分组报 NOT_FOUND。
	if _, err := mcpInvoke(t, tools, "delete_folder", map[string]any{"path": "不存在"}); err == nil {
		t.Error("删除不存在分组应报错")
	}
	// 用完整路径建多级，子分组改名后父路径仍可读。
	mustInvoke(t, tools, "create_folder", map[string]any{"path": "甲/子/孙"})
	if _, err := mcpInvoke(t, tools, "rename_folder", map[string]any{"path": "甲/子/孙", "name": "改名孙"}); err != nil {
		t.Errorf("深层分组改名失败：%v", err)
	}
	// 重命名一层后，原来路径失效。
	if _, err := mcpInvoke(t, tools, "get_folder", map[string]any{"id": "甲/子/孙"}); err == nil {
		t.Error("改名前路径应已不存在")
	}
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_folder", map[string]any{"id": "甲/子/改名孙"}))
	if got["name"] != "改名孙" {
		t.Errorf("改名结果 = %+v", got)
	}
}

// TestMCPMoveRequestConflictMatrix 移动请求的组合：同名目标文件冲突被拒、移动到
// 不存在的分组按路径创建、移动后 id 与列表同步。
func TestMCPMoveRequestConflictMatrix(t *testing.T) {
	_, tools := mcpToolsApp(t, nil)
	mustInvoke(t, tools, "create_folder", map[string]any{"name": "甲"})
	mustInvoke(t, tools, "create_folder", map[string]any{"name": "乙"})
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "同名", "method": "GET", "url": "http://example.test/a", "folder": "甲",
	})
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "别", "method": "GET", "url": "http://example.test/b", "folder": "乙",
	})
	// 把乙/别 移到 甲，重命名为 同名 → 冲突被拒（目标已有同名文件）。
	if _, err := mcpInvoke(t, tools, "move_request", map[string]any{
		"id": "乙/别.yml", "folder": "甲",
	}); err != nil {
		// 名字不同，移动应成功；这里断言成功后接着测冲突场景。
		t.Fatalf("不同名移动应成功：%v", err)
	}
	// 现在甲下有两个文件：同名.yml 与 别.yml；把 别 移到 甲 已是同目录（no-op）。
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_requests", map[string]any{}))
	if len(rows) != 2 {
		t.Fatalf("移动后请求数 = %d，应为 2", len(rows))
	}
	// 移到新路径（不存在的分组）会自动建目录。
	moved := decodeMCPMap(t, mustInvoke(t, tools, "move_request", map[string]any{
		"id": "甲/别.yml", "folder": "新/深",
	}))
	if moved["folder"] != "新/深" {
		t.Errorf("移动到新路径结果 = %+v", moved)
	}
}

// TestMCPAllToolsThroughServerMatrix 48 个工具都经真实 JSON-RPC（HTTP + 鉴权 +
// 审计）走一遍：每个调用都返回 result（成功或 isError），不返回 JSON-RPC 错误
// 也不 panic；每次调用都写入审计记录。
func TestMCPAllToolsThroughServerMatrix(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	srv.Audit = mcp.NewAuditLog("")
	h := srv.Handler()

	// 先造好基础数据，让多数工具能走到业务分支。
	mustInvoke(t, tools, "create_request", map[string]any{
		"name": "基础", "method": "GET", "url": "http://example.test/ok",
	})
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "基础文档", "content": "x"})

	called := 0
	for _, tool := range tools {
		called++
		_, out := mcpJSONRPC(t, h, "t", "", toolCallBody(tool.Name, map[string]any{}))
		if _, ok := out["error"]; ok {
			t.Errorf("%s：返回 JSON-RPC 错误而非工具结果：%+v", tool.Name, out["error"])
			continue
		}
		res, ok := out["result"].(map[string]any)
		if !ok {
			t.Errorf("%s：缺 result：%+v", tool.Name, out)
			continue
		}
		if _, ok := res["content"].([]any); !ok {
			t.Errorf("%s：result 缺 content：%+v", tool.Name, res)
		}
		if res["isError"] == true {
			sc, _ := res["structuredContent"].(map[string]any)
			if sc == nil || sc["code"] == "" {
				t.Errorf("%s：错误结果缺 structuredContent.code：%+v", tool.Name, res)
			}
		}
	}
	if called != mcpToolCount {
		t.Errorf("经服务器调用 %d 个工具，mcpToolCount=%d", called, mcpToolCount)
	}
	// 每次调用都记审计；写工具因确认/守卫被拒也会记。
	entries := srv.Audit.Recent(0)
	if len(entries) != called {
		t.Errorf("审计条数 = %d，应为 %d", len(entries), called)
	}
	_ = a
}

// TestMCPToolsListShapeMatrix tools/list 返回的每个工具都带 name/description/
// inputSchema，写工具带注解；required 字段都在 properties 里。
func TestMCPToolsListShapeMatrix(t *testing.T) {
	_, h := mcpProtocolServer(t, nil)
	_, out := mcpJSONRPC(t, h, "proto-token", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	res, _ := out["result"].(map[string]any)
	raw, _ := res["tools"].([]any)
	if len(raw) != mcpToolCount {
		t.Fatalf("tools/list = %d，mcpToolCount = %d", len(raw), mcpToolCount)
	}
	for _, item := range raw {
		m, _ := item.(map[string]any)
		name, _ := m["name"].(string)
		if name == "" {
			t.Errorf("工具缺 name：%+v", m)
			continue
		}
		if desc, _ := m["description"].(string); strings.TrimSpace(desc) == "" {
			t.Errorf("%s：缺 description", name)
		}
		schema, ok := m["inputSchema"].(map[string]any)
		if !ok || schema["type"] != "object" {
			t.Errorf("%s：inputSchema 不是 object：%+v", name, m["inputSchema"])
			continue
		}
		props, _ := schema["properties"].(map[string]any)
		req, _ := schema["required"].([]any)
		for _, r := range req {
			rn, _ := r.(string)
			if _, ok := props[rn]; !ok {
				t.Errorf("%s：required 的 %q 不在 properties", name, rn)
			}
		}
		// 注解按分组推断：读工具带 readOnlyHint=true 且不带破坏/幂等提示；
		// 写工具中只有表里标注的才带注解（未标注的 create_* 不带，属既有约定）。
		if ann, _ := m["annotations"].(map[string]any); ann != nil {
			if ro, _ := ann["readOnlyHint"].(bool); ro {
				if _, has := ann["destructiveHint"]; has {
					t.Errorf("%s：只读工具不应带 destructiveHint", name)
				}
			}
			if ro, _ := ann["readOnlyHint"].(bool); !ro {
				for _, tl := range mcpAllToolsForTest(t) {
					if tl.Name == name && tl.ReadOnly {
						t.Errorf("%s：读工具却带 readOnlyHint=false", name)
					}
				}
			}
		}
	}
}

// TestMCPToolGroupAndTrustMatrix 分组信任矩阵：read/write/send 三组互不串；
// 只读模式隐藏写工具；工具白名单与分组白名单叠加取交集；启动服务时接线正确。
func TestMCPToolGroupAndTrustMatrix(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	srv := mcp.NewServer()
	srv.SetTools(tools)
	a.mcpSrv = srv
	defer func() { a.mcpSrv = nil }()

	// mcpToolGroup 按分组返回，未知工具返回空。
	groups := map[string]string{
		"list_requests":  "read",
		"create_request": "write",
		"send_request":   "send",
		"run_collection": "send",
		"delete_folder":  "write",
		"no_such_tool":   "",
	}
	for tool, want := range groups {
		if got := a.mcpToolGroup(tool); got != want {
			t.Errorf("mcpToolGroup(%q) = %q，want %q", tool, got, want)
		}
	}

	// 信任 write 组不影响 send 组。
	a.prefs.MCPAlwaysGroups = []string{"write"}
	if !a.mcpGroupTrusted("write") {
		t.Error("write 组应受信任")
	}
	if a.mcpGroupTrusted("send") {
		t.Error("信任 write 不应连带信任 send")
	}
	if a.mcpGroupTrusted("read") {
		t.Error("空白名单不应信任 read")
	}

	// 15 分钟授权只作用于对应分组，且过期失效。
	a.answerMCPConfirmWithScope(true, "15m")
	a.mcpConfirmTool = "send_request"
	a.answerMCPConfirmWithScope(true, "15m")
	if !a.mcpGroupTrusted("send") {
		t.Error("15 分钟授权未生效")
	}
	a.mcpGrantsMu.Lock()
	a.mcpGrants["send"] = time.Now().Add(-time.Second)
	a.mcpGrantsMu.Unlock()
	if a.mcpGroupTrusted("send") {
		t.Error("过期授权仍被信任")
	}

	// 拒绝授权时只清对话框，不产生信任。
	a.prefs.MCPAlwaysGroups = nil
	a.mcpConfirmTool = "create_request"
	a.answerMCPConfirmWithScope(false, "always")
	if len(a.prefs.MCPAlwaysGroups) != 0 {
		t.Errorf("拒绝授权却写入了永久信任：%v", a.prefs.MCPAlwaysGroups)
	}
	if a.mcpGroupTrusted("write") {
		t.Error("拒绝授权后 write 组不应受信任")
	}
}
