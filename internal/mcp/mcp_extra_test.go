package mcp

// 传输与日志层的行为测试：initialize/ping、未知方法与坏参数的错误码、
// 通知不回包、工具报错记为 isError 且审计留下 error、审计容量与轮转、stdio 传输。

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInitializeAndPing(t *testing.T) {
	s := testServer()
	h := s.Handler()
	_, out := post(t, h, "secret", "", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	res := out["result"].(map[string]any)
	if res["protocolVersion"] == "" {
		t.Errorf("initialize 没返回 protocolVersion：%+v", res)
	}
	caps, ok := res["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities 不是对象：%+v", res)
	}
	if _, ok := caps["tools"]; !ok {
		t.Errorf("capabilities 里没有 tools：%+v", caps)
	}
	info, _ := res["serverInfo"].(map[string]any)
	if info == nil || info["name"] == "" {
		t.Errorf("serverInfo 缺 name：%+v", res)
	}

	if _, out := post(t, h, "secret", "", `{"jsonrpc":"2.0","id":2,"method":"ping"}`); out["result"] == nil {
		t.Errorf("ping 没有 result：%+v", out)
	}
}

func TestRPCErrorCodes(t *testing.T) {
	s := testServer()
	h := s.Handler()
	cases := []struct {
		name string
		body string
		code float64
	}{
		{"未知方法", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, -32601},
		{"tools/call 缺 name", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{}}`, -32602},
		{"未知工具", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nope","arguments":{}}}`, -32602},
	}
	for _, c := range cases {
		_, out := post(t, h, "secret", "", c.body)
		e, ok := out["error"].(map[string]any)
		if !ok {
			t.Errorf("%s：没有返回 error：%+v", c.name, out)
			continue
		}
		if code, _ := e["code"].(float64); code != c.code {
			t.Errorf("%s：错误码 %v，应为 %v", c.name, e["code"], c.code)
		}
		if msg, _ := e["message"].(string); msg == "" {
			t.Errorf("%s：错误没有 message", c.name)
		}
	}
}

func TestToolErrorIsMarkedAndAudited(t *testing.T) {
	s := NewServer()
	s.Token = "secret"
	s.SetTools([]Tool{{
		Name: "boom", Group: "read", Description: "always fails",
		InputSchema: map[string]any{"type": "object"},
		Handler:     func(map[string]any) (string, error) { return "", os.ErrPermission },
	}})
	_, out := post(t, s.Handler(), "secret", "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"boom","arguments":{"k":"v"}}}`)
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("工具报错应仍是 result（isError 形式），实际 %+v", out)
	}
	if isErr, _ := res["isError"].(bool); !isErr {
		t.Errorf("isError 应为 true：%+v", res)
	}
	entries := s.Audit.Recent(1)
	if len(entries) != 1 || entries[0].OK {
		t.Fatalf("审计应记录一次失败调用：%+v", entries)
	}
	if entries[0].Error == "" {
		t.Errorf("审计条目没有错误文本：%+v", entries[0])
	}
}

func TestAuditLogCapacityAndRedaction(t *testing.T) {
	l := NewAuditLog("")
	for i := 0; i < 620; i++ {
		l.Record(AuditEntry{Tool: "t", Args: map[string]any{"token": "secret", "id": i}})
	}
	all := l.Recent(0) // 0 = 全部
	if len(all) != 500 {
		t.Fatalf("内存里保留 %d 条，上限应为 500", len(all))
	}
	// Recent 由新到旧。
	if all[0].Tool != "t" {
		t.Fatalf("Recent 首条应是最近的一条：%+v", all[0])
	}
	if got := all[0].Args["token"]; got != "[REDACTED]" {
		t.Errorf("token 没有脱敏：%v", got)
	}
	if _, ok := all[0].Args["id"]; !ok {
		t.Errorf("非敏感参数被误删：%+v", all[0].Args)
	}
	if l.Export() == "" || !strings.Contains(l.Export(), `"tool":"t"`) {
		t.Errorf("Export 内容不对：%q", l.Export())
	}
	l.Clear()
	if len(l.Recent(0)) != 0 {
		t.Error("Clear 之后仍有条目")
	}
}

func TestAuditLogWritesJSONL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "audit.jsonl")
	l := NewAuditLog(path)
	// Close releases the handle: on Windows an open file cannot be removed by
	// t.TempDir's cleanup, and the handle is what made per-call open unnecessary.
	t.Cleanup(func() { _ = l.Close() })
	l.Record(AuditEntry{Tool: "one", OK: true})
	l.Record(AuditEntry{Tool: "two", OK: false, Error: "bad"})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("审计文件没写出来：%v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("写入 %d 行，应为 2：%q", len(lines), data)
	}
	var e AuditEntry
	if err := json.Unmarshal([]byte(lines[1]), &e); err != nil {
		t.Fatalf("第二行不是合法 JSON：%v", err)
	}
	if e.Tool != "two" || e.Error != "bad" {
		t.Errorf("第二行内容不对：%+v", e)
	}
	// 目录应当收紧到 0700（里面可能有请求参数）。Windows 没有 POSIX 模式位，
	// 权限靠 ACL，Go 的 Mode 只带只读位，这条限制在那边无法断言。
	if fi, err := os.Stat(filepath.Dir(path)); err == nil && runtime.GOOS != "windows" {
		if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("审计目录权限 %v，应为 0700", fi.Mode().Perm())
		}
	}
}

func TestStdioTransport(t *testing.T) {
	s := testServer()
	var out bytes.Buffer
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`, // 无 id → 不回包
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list","arguments":{}}}`,
	}, "\n"))
	if err := s.ServeStdio(in, &out); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("输出不是合法 JSON 行：%q", line)
		}
		replies = append(replies, m)
	}
	// initialize + tools/list + 坏 JSON 的 -32700 + tools/call = 4 条；通知不回包。
	if len(replies) != 4 {
		t.Fatalf("回了 %d 条，应为 4（通知不该回包）：%+v", len(replies), replies)
	}
	var parseErr bool
	for _, r := range replies {
		if e, ok := r["error"].(map[string]any); ok {
			if code, _ := e["code"].(float64); code == -32700 {
				parseErr = true
			}
		}
	}
	if !parseErr {
		t.Errorf("坏 JSON 没有返回 -32700：%+v", replies)
	}
}

// TestConfigRoundTrip 保证新加的 ReadOnly 列表能存能读，旧文件（没有该字段）也能读。
func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Config{Roots: []string{"集合甲"}, Writable: true, ReadOnly: []string{"集合乙"}}
	if err := SaveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Writable || len(got.Roots) != 1 || len(got.ReadOnly) != 1 || got.ReadOnly[0] != "集合乙" {
		t.Fatalf("读回来的配置不对：%+v", got)
	}

	// 旧版本写的配置没有 readOnly 字段：应读成空列表，而不是报错。
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"roots":["a"],"writable":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadConfig(old)
	if err != nil {
		t.Fatalf("旧配置读失败：%v", err)
	}
	if got.Writable || len(got.ReadOnly) != 0 {
		t.Errorf("旧配置解析不对：%+v", got)
	}
}
