package app

// MCP 工具契约测试：全部工具的「形状」（名字/分组/写标记/schema）、错误路径、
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
	"slices"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/model"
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

// 工具描述与 schema 的接入契约：给 AI agent 读的描述要能看出副作用、边界与
// 返回值，schema 要能静态校验。这些断言防止以后改描述时又退回「创建请求」四个字。
func TestMCPToolDescriptionsActionable(t *testing.T) {
	_, tools := mcpToolsFor(t)
	for _, tool := range tools {
		if n := len([]rune(tool.Description)); n < 12 {
			t.Errorf("%s：描述只有 %d 字，AI 无法判断何时调用与副作用", tool.Name, n)
		}
		if tool.Group != "read" && tool.Title == "" {
			t.Errorf("%s：写/发送工具缺 title（tools/list 的 title 字段）", tool.Name)
		}
	}
	must := map[string][]string{
		"delete_request":     {"待删清单", "服务器"},
		"delete_doc":         {"待删清单", "服务器"},
		"update_doc":         {"整篇替换"},
		"set_mock_route":     {"保留原有响应头"},
		"import_requests":    {"200"},
		"save_doc_image":     {"4 MB", "PNG", "append"},
		"send_request":       {"1 MB", "50", "10 秒"},
		"list_history":       {"旧→新"},
		"get_history":        {"index", "旧→新"},
		"collection_summary": {"不含最近请求"},
		"list_collections":   {"global-write-off", "collection-read-only"},
		"get_audit":          {"CONFLICT", "新→旧"},
		"update_environment": {"secret"},
		"delete_environment": {"至少保留一个环境"},
	}
	for name, words := range must {
		var desc string
		for _, tool := range tools {
			if tool.Name == name {
				desc = tool.Description
			}
		}
		for _, w := range words {
			if !strings.Contains(desc, w) {
				t.Errorf("%s：描述缺 %q：%s", name, w, desc)
			}
		}
	}
}

// schema 声明要与实现一致：没有死参数、枚举有 enum、import 子项是标准对象。
func TestMCPToolSchemasDeclareEnumsAndShapes(t *testing.T) {
	_, tools := mcpToolsFor(t)
	propsOf := func(name string) map[string]any {
		for _, tool := range tools {
			if tool.Name == name {
				p, _ := tool.InputSchema["properties"].(map[string]any)
				return p
			}
		}
		t.Fatalf("%s 未注册", name)
		return nil
	}
	if _, ok := propsOf("create_request")["id"]; ok {
		t.Error("create_request 的 id 从未被读取，不应出现在 schema")
	}
	if _, ok := propsOf("upsert_request")["id"]; ok {
		t.Error("upsert_request 的 id 从未被读取，不应出现在 schema")
	}
	if _, ok := propsOf("update_request")["id"]; !ok {
		t.Error("update_request 缺 id")
	}
	for _, name := range []string{"create_request", "update_request", "upsert_request"} {
		for _, key := range []string{"method", "bodyType", "authType"} {
			v, _ := propsOf(name)[key].(map[string]any)
			if _, ok := v["enum"].([]string); !ok {
				t.Errorf("%s.%s 缺 enum：%v", name, key, v)
			}
		}
	}
	reqs, _ := propsOf("import_requests")["requests"].(map[string]any)
	items, _ := reqs["items"].(map[string]any)
	if items["type"] != "object" {
		t.Errorf("import_requests.items.type = %v，应为 object", items["type"])
	}
	if _, ok := items["properties"].(map[string]any); !ok {
		t.Error("import_requests.items 缺 properties")
	}
	req, _ := items["required"].([]string)
	if len(req) != 1 || req[0] != "url" {
		t.Errorf("import_requests.items.required = %v，应为 [url]", req)
	}
	for _, tool := range tools {
		if tool.Name != "search_requests" {
			continue
		}
		if _, ok := tool.InputSchema["required"]; ok {
			t.Error("search_requests 的 query 传空串是合法语义，不应列为 required")
		}
	}
}

// MCP 标准注解：只读组 readOnlyHint，删除类 destructiveHint，幂等写 idempotentHint。
func TestMCPToolAnnotations(t *testing.T) {
	_, tools := mcpToolsFor(t)
	seen := map[string]mcp.Tool{}
	for _, tool := range tools {
		seen[tool.Name] = tool
	}
	for _, tool := range tools {
		if tool.Group == "read" && !tool.ReadOnly {
			t.Errorf("%s：只读组应标 ReadOnly", tool.Name)
		}
	}
	for _, name := range []string{"delete_request", "delete_doc", "delete_folder", "delete_environment", "delete_mock_route", "empty_trash"} {
		if !seen[name].Destructive {
			t.Errorf("%s：应标 Destructive", name)
		}
	}
	for _, name := range []string{"upsert_request", "import_requests", "update_request", "set_request_vars", "update_doc", "update_environment", "set_mock_route", "rename_folder"} {
		if !seen[name].Idempotent {
			t.Errorf("%s：应标 Idempotent", name)
		}
	}
	if seen["send_request"].Destructive || seen["send_request"].Idempotent {
		t.Error("send_request 既非幂等也非破坏性")
	}
}

// tools/list 要把 title 与 annotations 真正输出，initialize 要带 instructions。
func TestMCPToolsListCarriesAnnotations(t *testing.T) {
	srv := mcp.NewServer()
	srv.Token = "t" // 与 mcpPost 里的 Bearer 一致
	a, _ := mcpContractApp(t, true)
	srv.SetTools(a.mcpTools(srv))
	h := srv.Handler()

	_, out := mcpPost(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	result, _ := out["result"].(map[string]any)
	if result["instructions"] == nil || result["instructions"] == "" {
		t.Error("initialize 未返回 instructions")
	}

	_, out = mcpPost(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	result, _ = out["result"].(map[string]any)
	list, _ := result["tools"].([]any)
	if len(list) != mcpToolCount {
		t.Fatalf("tools/list 返回 %d 个，应为 %d", len(list), mcpToolCount)
	}
	withAnnotations := 0
	for _, raw := range list {
		m := raw.(map[string]any)
		name, _ := m["name"].(string)
		if ann, ok := m["annotations"].(map[string]any); ok {
			withAnnotations++
			if name == "delete_request" && ann["destructiveHint"] != true {
				t.Errorf("delete_request annotations = %v", ann)
			}
			if name == "list_requests" && ann["readOnlyHint"] != true {
				t.Errorf("list_requests annotations = %v", ann)
			}
		}
		if name == "create_request" {
			props := m["inputSchema"].(map[string]any)["properties"].(map[string]any)
			method := props["method"].(map[string]any)
			if _, ok := method["enum"].([]any); !ok {
				t.Errorf("tools/list 的 create_request.method 无 enum：%v", method)
			}
			if title, _ := m["title"].(string); title == "" {
				t.Error("create_request 在 tools/list 里没有 title")
			}
		}
	}
	if withAnnotations < 30 {
		t.Errorf("只有 %d 个工具带 annotations", withAnnotations)
	}
}

// MCP schema 的枚举从 internal/model 的清单展开：清单原本在写盘校验、界面下拉、
// MCP 三处各写一份，漏改一处既不报错也不影响编译。这里钉住「逐项相等」，
// authType 是有意收窄的子集（basic/apikey 要在界面里填凭据），跟着 model 里
// 那份子集走，不能悄悄放大成整个 AuthTypes。
func TestMCPEnumsComeFromModel(t *testing.T) {
	_, tools := mcpToolsFor(t)
	enumOf := func(tool, key string) []string {
		for _, want := range tools {
			if want.Name != tool {
				continue
			}
			props, _ := want.InputSchema["properties"].(map[string]any)
			prop, _ := props[key].(map[string]any)
			enum, _ := prop["enum"].([]string)
			if len(enum) == 0 {
				t.Fatalf("%s.%s 没有 enum：%v", tool, key, prop)
			}
			return enum
		}
		t.Fatalf("%s 未注册", tool)
		return nil
	}
	lists := map[string][]string{
		"method":   model.Methods,
		"bodyType": model.BodyTypes,
		"authType": model.MCPAuthTypes,
	}
	for _, tool := range []string{"create_request", "update_request", "upsert_request"} {
		for key, want := range lists {
			if got := enumOf(tool, key); !slices.Equal(got, want) {
				t.Errorf("%s.%s 的 enum = %v，应为 model 清单 %v", tool, key, got, want)
			}
		}
	}
}
