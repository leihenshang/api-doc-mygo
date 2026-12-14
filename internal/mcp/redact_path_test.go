package mcp

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// A tool that fails on an absolute path must not hand that path to the client
// or record it in the audit log: both leave the process.
func TestToolErrorHidesAbsolutePath(t *testing.T) {
	srv := NewServer()
	srv.SetTools([]Tool{{
		Name: "boom",
		Handler: func(map[string]any) (string, error) {
			return "", errors.New("open /home/alice/work/api/users.yml: permission denied")
		},
	}})

	res, rerr := srv.callTool("boom", map[string]any{})
	if rerr != nil {
		t.Fatalf("unexpected rpc error: %+v", rerr)
	}
	text := toolResultText(t, res)
	if strings.Contains(text, "/home/alice") || strings.Contains(text, "work/api") {
		t.Fatalf("tool result leaks a path: %s", text)
	}
	if !strings.Contains(text, "users.yml") {
		t.Fatalf("tool result lost the file name: %s", text)
	}

	entries := srv.Audit.Recent(10)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d", len(entries))
	}
	if strings.Contains(entries[0].Error, "/home/alice") {
		t.Fatalf("audit log leaks a path: %s", entries[0].Error)
	}
}

// An argument that is an absolute path is reduced before the audit record is
// written, so the exported JSONL names the directory without its parents.
func TestAuditArgsHideAbsolutePath(t *testing.T) {
	srv := NewServer()
	srv.SetTools([]Tool{{
		Name:    "echo",
		Handler: func(map[string]any) (string, error) { return "ok", nil },
	}})
	if _, rerr := srv.callTool("echo", map[string]any{"collection": "/home/alice/work/客服接口"}); rerr != nil {
		t.Fatalf("rpc error: %+v", rerr)
	}
	entries := srv.Audit.Recent(10)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d", len(entries))
	}
	got, _ := entries[0].Args["collection"].(string)
	if strings.Contains(got, "/home/alice") {
		t.Fatalf("audit arg leaks a path: %s", got)
	}
	if got != "客服接口" {
		t.Errorf("audit arg = %q, want the directory name", got)
	}
}

func toolResultText(t *testing.T, res any) string {
	t.Helper()
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return string(b)
	}
	content, _ := m["content"].([]any)
	if len(content) == 0 {
		return string(b)
	}
	first, _ := content[0].(map[string]any)
	s, _ := first["text"].(string)
	return s
}

// A header row carries its credential in `value`; the key-based check only saw
// the row's `name`, so a bearer token reached the audit file verbatim.
func TestAuditRedactsHeaderRowValues(t *testing.T) {
	srv := NewServer()
	t.Cleanup(func() { _ = srv.Audit.Close() })
	srv.SetTools([]Tool{{
		Name:    "update_request",
		Handler: func(map[string]any) (string, error) { return "ok", nil },
	}})
	srv.callTool("update_request", map[string]any{
		"headers": []any{
			map[string]any{"name": "Authorization", "value": "Bearer sk-live-123"},
			map[string]any{"name": "X-Api-Key", "value": "sk-secret"},
			map[string]any{"name": "Content-Type", "value": "application/json"},
		},
	})

	entries := srv.Audit.Recent(1)
	if len(entries) != 1 {
		t.Fatalf("审计条数 = %d", len(entries))
	}
	raw := entries[0].Args
	rows, _ := raw["headers"].([]any)
	if len(rows) != 3 {
		t.Fatalf("headers 行数 = %d", len(rows))
	}
	for _, r := range rows {
		row, _ := r.(map[string]any)
		name, _ := row["name"].(string)
		value, _ := row["value"].(string)
		switch name {
		case "Authorization", "X-Api-Key":
			if value != "[REDACTED]" {
				t.Errorf("%s 的值没被打码：%q", name, value)
			}
		case "Content-Type":
			// An ordinary header keeps its value.
			if value != "application/json" {
				t.Errorf("普通头被误伤：%q", value)
			}
		}
	}
}

// A refused write used to leave no audit row at all.
func TestRefusedWriteIsAudited(t *testing.T) {
	srv := NewServer()
	t.Cleanup(func() { _ = srv.Audit.Close() })
	srv.Confirm = func(string, map[string]any) bool { return false }
	srv.SetTools([]Tool{{
		Name:    "delete_everything",
		Write:   true,
		Handler: func(map[string]any) (string, error) { return "ok", nil },
	}})
	srv.callTool("delete_everything", map[string]any{})

	entries := srv.Audit.Recent(1)
	if len(entries) != 1 {
		t.Fatalf("被拒的写操作没有留下审计，条数 = %d", len(entries))
	}
	if entries[0].OK {
		t.Error("被拒的记录不该标成成功")
	}
}

// get_audit must serialize an empty log as [] rather than null.
func TestRecentNeverReturnsNil(t *testing.T) {
	srv := NewServer()
	t.Cleanup(func() { _ = srv.Audit.Close() })
	if got := srv.Audit.Recent(0); got == nil {
		t.Fatal("Recent(0) 返回 nil，会被序列化成 null")
	}
}
