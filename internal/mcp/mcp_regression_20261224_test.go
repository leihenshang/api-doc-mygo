package mcp

// MCP 实测问题回归（20261224 清单）的服务端部分：Origin 语义与审计脱敏。

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// MCP-01：空白名单时带 Origin 的请求要被拒；没有 Origin 的非浏览器客户端放行。
func TestEmptyOriginsRefuseBrowserRequests(t *testing.T) {
	s := testServer()
	h := s.Handler()
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	if rec, _ := post(t, h, "secret", "http://evil.example", body); rec.Code != http.StatusForbidden {
		t.Errorf("空白名单 + Origin → HTTP %d，应为 403", rec.Code)
	}
	if rec, _ := post(t, h, "secret", "", body); rec.Code != http.StatusOK {
		t.Errorf("无 Origin（非浏览器）→ HTTP %d，应为 200", rec.Code)
	}

	s.Origins = []string{"http://allowed"}
	if rec, _ := post(t, h, "secret", "http://allowed", body); rec.Code != http.StatusOK {
		t.Errorf("白名单内的 Origin → HTTP %d，应为 200", rec.Code)
	}
}

// MCP-03：审计脱敏要覆盖自定义 header、vars 行、bodyRaw 内嵌 JSON、嵌套 value。
func TestAuditRedactsCredentialRows(t *testing.T) {
	srv := NewServer()
	t.Cleanup(func() { _ = srv.Audit.Close() })
	srv.SetTools([]Tool{{
		Name:    "update_request",
		Handler: func(map[string]any) (string, error) { return "ok", nil },
	}})
	srv.callTool("update_request", map[string]any{
		"headers": []any{
			map[string]any{"name": "X-Custom-Auth", "value": "leaked-2"},
		},
		"vars": []any{
			map[string]any{"name": "password", "value": "leaked-3"},
			map[string]any{"name": "dbPassword", "value": "leaked-4"},
			map[string]any{"name": "plain", "value": "keep-me"},
		},
		"bodyRaw": `{"user":"a","password":"leaked-6"}`,
		"nested":  map[string]any{"name": "apikey", "value": "leaked-9"},
	})

	entries := srv.Audit.Recent(1)
	if len(entries) != 1 {
		t.Fatalf("审计条数 = %d", len(entries))
	}
	raw, _ := json.Marshal(entries[0].Args)
	for _, leak := range []string{"leaked-2", "leaked-3", "leaked-4", "leaked-6", "leaked-9"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("审计里还有明文 %q：%s", leak, raw)
		}
	}
	if !strings.Contains(string(raw), "keep-me") {
		t.Errorf("普通变量被误伤：%s", raw)
	}
}
