package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	s := NewServer()
	s.Token = "secret"
	s.SetTools([]Tool{
		{Name: "list", Group: "read", Description: "list", InputSchema: map[string]any{"type": "object"},
			Handler: func(map[string]any) (string, error) { return "ok", nil }},
		{Name: "write", Group: "write", Write: true, Description: "write", InputSchema: map[string]any{"type": "object"},
			Handler: func(map[string]any) (string, error) { return "written", nil }},
	})
	return s
}

func post(t *testing.T, h http.Handler, token, origin, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestAuthOriginAndToolsList(t *testing.T) {
	s := testServer()
	h := s.Handler()
	if rec, _ := post(t, h, "", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", rec.Code)
	}
	s.Origins = []string{"http://allowed"}
	if rec, _ := post(t, h, "secret", "http://evil", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("origin status = %d", rec.Code)
	}
	rec, out := post(t, h, "secret", "http://allowed", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	result := out["result"].(map[string]any)
	tools := result["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools = %+v", tools)
	}
}

// An unset token refuses everything instead of leaving the server open.
func TestAuthorizedRejectsEmptyToken(t *testing.T) {
	s := NewServer()
	if s.authorized("") || s.authorized("Bearer secret") {
		t.Fatal("empty token must not authorize any request")
	}
	rec, _ := post(t, s.Handler(), "", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestReadOnlyGroupsAndAllowTools(t *testing.T) {
	s := testServer()
	s.ReadOnly = true
	if names := toolNames(s.Tools()); len(names) != 1 || names[0] != "list" {
		t.Fatalf("readonly tools = %v", names)
	}
	s.ReadOnly = false
	s.Groups = []string{"write"}
	if names := toolNames(s.Tools()); len(names) != 1 || names[0] != "write" {
		t.Fatalf("group tools = %v", names)
	}
	s.Groups = nil
	s.AllowTools = []string{"list"}
	if names := toolNames(s.Tools()); len(names) != 1 || names[0] != "list" {
		t.Fatalf("allow tools = %v", names)
	}
}

func TestWriteConfirmationAndAudit(t *testing.T) {
	s := testServer()
	h := s.Handler()
	called := false
	s.Confirm = func(string, map[string]any) bool { return false }
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"write","arguments":{"token":"abc"}}}`
	_, out := post(t, h, "secret", "", body)
	result := out["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "已拒绝") || called {
		t.Fatalf("denied result = %v", out)
	}
	s.Confirm = func(string, map[string]any) bool { called = true; return true }
	_, out = post(t, h, "secret", "", body)
	if !called {
		t.Fatal("confirm callback not called")
	}
	entries := s.Audit.Recent(1)
	if len(entries) != 1 || entries[0].Tool != "write" || entries[0].Args["token"] != "[REDACTED]" {
		t.Fatalf("audit = %+v", entries)
	}
}

func toolNames(tools []Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}
