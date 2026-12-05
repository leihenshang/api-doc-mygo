package app

// MCP 工具契约测试：40 个工具的「形状」（名字/分组/写标记/schema）、错误路径、
// 授权与写开关，以及经 JSON-RPC 派发时的行为。
//
// 这些断言不关心某个工具的业务细节（那是 mcp_tools_test.go 的 CRUD 测试的事），
// 只保证「随便加一个工具」不会打破这些共同约定：没有名字、没有描述、
// schema 里 required 写了不存在的属性、标了 write 却不校验写开关、空参数就 panic。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

var mcpToolNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// mcpPlainTextTools return human text by design, so the JSON check skips them.
var mcpPlainTextTools = map[string]bool{
	"export_markdown": true, // 导出的是 Markdown 文档本身
}

// mcpContractApp returns an app with one writable temp collection, so write
// tools can actually reach their handler instead of failing early on a nil dir.
func mcpContractApp(t *testing.T, writable bool) (*app, []mcp.Tool) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = writable
	return a, a.mcpTools(mcp.NewServer())
}

func TestMCPToolContractShape(t *testing.T) {
	_, tools := mcpContractApp(t, true)
	if len(tools) != mcpToolCount {
		t.Fatalf("注册了 %d 个工具，mcpToolCount 写的是 %d", len(tools), mcpToolCount)
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if tool.Name == "" {
			t.Fatalf("有工具没有名字：%+v", tool)
		}
		if seen[tool.Name] {
			t.Errorf("工具名重复：%s", tool.Name)
		}
		seen[tool.Name] = true
		if !mcpToolNamePattern.MatchString(tool.Name) {
			t.Errorf("%s：名字只允许小写字母/数字/下划线，且字母开头", tool.Name)
		}
		if len(tool.Name) > 48 {
			t.Errorf("%s：名字过长（%d）", tool.Name, len(tool.Name))
		}
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("%s：没有描述，模型无法判断何时调用", tool.Name)
		}
		// 分组决定面板上的归属，写标记决定是否有副作用；两者不能互相矛盾。
		switch tool.Group {
		case "read":
			if tool.Write {
				t.Errorf("%s：分组是 read 却标了 Write", tool.Name)
			}
		case "write", "send":
			if !tool.Write {
				t.Errorf("%s：分组是 %s 却没标 Write —— 面板与确认弹窗都会漏掉它", tool.Name, tool.Group)
			}
		default:
			t.Errorf("%s：分组 %q 不在 read/write/send 之内", tool.Name, tool.Group)
		}
		if tool.Handler == nil {
			t.Errorf("%s：没有 Handler", tool.Name)
		}
		if err := checkMCPToolSchema(tool); err != nil {
			t.Errorf("%s：%v", tool.Name, err)
		}
	}
	// 读与写都要有，否则上面的分组检查等于空转。
	if len(seen) < 10 {
		t.Fatalf("工具只有 %d 个，样本太少", len(seen))
	}
}

// checkMCPToolSchema validates the parts of the JSON Schema the server actually
// relies on: an object root, a properties map, and required keys that exist.
func checkMCPToolSchema(tool mcp.Tool) error {
	if tool.InputSchema == nil {
		return fmt.Errorf("inputSchema 为空")
	}
	typ, _ := tool.InputSchema["type"].(string)
	if typ != "object" {
		return fmt.Errorf("inputSchema.type = %q，应为 object", typ)
	}
	props, ok := tool.InputSchema["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("inputSchema.properties 缺失或不是对象")
	}
	req, _ := tool.InputSchema["required"].([]string)
	if req == nil {
		// 也接受 []any（map 字面量里声明的写法不同）
		if raw, ok := tool.InputSchema["required"].([]any); ok {
			for _, v := range raw {
				if s, ok := v.(string); ok {
					req = append(req, s)
				}
			}
		}
	}
	for _, name := range req {
		if _, ok := props[name]; !ok {
			return fmt.Errorf("required 里的 %q 不在 properties 中", name)
		}
	}
	return nil
}

// TestMCPToolsEmptyArgsNoPanic calls every tool with no arguments. A tool that
// cannot run still has to answer with an error; what it must never do is panic
// on a nil map or a missing collection.
func TestMCPToolsEmptyArgsNoPanic(t *testing.T) {
	a, tools := mcpContractApp(t, true)
	for _, tool := range tools {
		tool := tool
		t.Run(tool.Name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("空参数调用 panic：%v", r)
				}
			}()
			out, err := tool.Handler(map[string]any{})
			if err != nil {
				if out != "" {
					t.Errorf("返回了错误又给了内容：%q", out)
				}
				return
			}
			if mcpPlainTextTools[tool.Name] {
				if strings.TrimSpace(out) == "" {
					t.Errorf("成功但返回空内容")
				}
				return
			}
			// 其余工具统一返回 mcpJSON 结构。
			var v any
			if jsonErr := json.Unmarshal([]byte(out), &v); jsonErr != nil {
				t.Errorf("成功返回的不是 JSON：%v\n%s", jsonErr, out)
			}
		})
	}
	_ = a
}

// TestMCPWriteToolsBlockedWithoutConsent 是所有「有副作用」的工具的共同契约：
// 写开关关掉时必须报错退出，而不是偷偷执行。
func TestMCPWriteToolsBlockedWithoutConsent(t *testing.T) {
	_, tools := mcpContractApp(t, false)
	checked := 0
	for _, tool := range tools {
		if !tool.Write {
			continue
		}
		checked++
		_, err := tool.Handler(map[string]any{"id": "whatever.yml", "name": "x"})
		if err == nil {
			t.Errorf("%s：写入关闭时仍然执行成功", tool.Name)
			continue
		}
		if !strings.Contains(err.Error(), "写入未启用") {
			t.Errorf("%s：写入关闭时的错误是 %q，应提示「MCP 集合写入未启用」", tool.Name, err)
		}
	}
	if checked < 5 {
		t.Fatalf("只检查到 %d 个写工具，样本太少", checked)
	}
}

// TestMCPCollectionAuthorization 覆盖集合名的三种输入：未知名字、未授权根、
// 以及空名字（落到当前集合）。
func TestMCPCollectionAuthorization(t *testing.T) {
	a, tools := mcpContractApp(t, true)

	if out, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": "不存在的集合"}); err == nil {
		t.Errorf("未知集合应当报错，实际返回 %s", out)
	}
	if _, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "nope.yml"}); err == nil {
		t.Error("未知请求应当报错")
	} else if !strings.Contains(err.Error(), "不存在") {
		t.Errorf("未知请求的错误信息是 %q，应说明「不存在」", err)
	}

	// 授权列表只放一个不相干的根 → 当前集合同样要被拒。
	a.mcpRoots = []string{"/some/other/root"}
	_, err := mcpInvoke(t, tools, "get_collection", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "未授权") {
		t.Fatalf("未授权集合的错误是 %v，应提示「集合未授权」", err)
	}
}

// TestMCPThroughServer 从 JSON-RPC 这一层过一遍：每个工具都能被派发，
// 结果是 text 内容或 isError，而不是 HTTP 500。未知工具要返回错误而不是 panic。
func TestMCPThroughServer(t *testing.T) {
	a, tools := mcpContractApp(t, true)
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	h := srv.Handler()

	call := func(name string, args map[string]any) (int, map[string]any) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		return mcpPost(t, h, string(payload))
	}
	for _, tool := range tools {
		code, out := call(tool.Name, map[string]any{})
		if code != 200 {
			t.Errorf("%s：HTTP %d", tool.Name, code)
			continue
		}
		if e, ok := out["error"]; ok {
			t.Errorf("%s：返回了 RPC 错误 %v", tool.Name, e)
			continue
		}
		res, ok := out["result"].(map[string]any)
		if !ok {
			t.Errorf("%s：result 不是对象：%+v", tool.Name, out)
			continue
		}
		if _, ok := res["content"].([]any); !ok {
			t.Errorf("%s：result.content 缺失：%+v", tool.Name, res)
		}
	}
	if code, out := call("no_such_tool", map[string]any{}); code != 200 {
		t.Errorf("未知工具的 HTTP 码 = %d，应仍是 200 + JSON-RPC 错误", code)
	} else if out["error"] == nil {
		t.Errorf("未知工具应当返回 JSON-RPC 错误，实际 %+v", out)
	}
	_ = a
}

// mcpPost sends one JSON-RPC body to the handler with the test token.
func mcpPost(t *testing.T, h http.Handler, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer t")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}
