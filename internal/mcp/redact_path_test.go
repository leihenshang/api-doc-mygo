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
