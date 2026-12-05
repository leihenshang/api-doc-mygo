package app

// MCP 端到端实测：真正的临时集合目录 + 真正的 HTTP 目标 + 真正的 JSON-RPC 调用。
//
// 覆盖用户实际会走的一条链：MCP 新建请求 → MCP 新建 Markdown 文档 → 发送请求 →
// 保存响应（字节与文件名），再回到 UI 层验证「参数表单 → URL」的同步表现。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"api-doc-mygo/internal/mcp"
)

// mcpE2E is one app whose collection lives in a temp directory and whose
// tools are exposed over a real JSON-RPC handler.
type mcpE2E struct {
	app  *app
	dir  string
	h    http.Handler
	name string
}

func newMCPE2E(t *testing.T) *mcpE2E {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	srv := mcp.NewServer()
	srv.Token = "t" // 与 mcpPost 里的 Bearer 一致
	srv.SetTools(a.mcpTools(srv))
	return &mcpE2E{app: a, dir: c.Dir, h: srv.Handler(), name: c.Name}
}

// call invokes a tool over JSON-RPC and returns its text plus whether the
// tool reported isError.
func (e *mcpE2E) call(t *testing.T, name string, args map[string]any) (string, bool) {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	code, out := mcpPost(t, e.h, string(payload))
	if code != http.StatusOK {
		t.Fatalf("%s：HTTP %d", name, code)
	}
	if rpcErr, ok := out["error"]; ok {
		t.Fatalf("%s：JSON-RPC 错误 %v", name, rpcErr)
	}
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("%s：result 不是对象：%+v", name, out)
	}
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("%s：没有 content：%+v", name, res)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	return text, isErr
}

// ok calls a tool and fails the test when it reports an error.
func (e *mcpE2E) ok(t *testing.T, name string, args map[string]any) string {
	t.Helper()
	text, isErr := e.call(t, name, args)
	if isErr {
		t.Fatalf("%s 失败：%s", name, text)
	}
	return text
}

func TestMCPEndToEndCreateSendSave(t *testing.T) {
	// 目标服务：回一个带 Content-Disposition 的 JSON，顺带验证「保存响应」用的文件名。
	const body = `{"code":0,"msg":"ok","data":[{"id":1},{"id":2}]}`
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("page"); got != "2" {
			t.Errorf("目标收到的 page = %q，应为 2（参数应随地址发出）", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="users.json"`)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(body))
	}))
	defer target.Close()

	e := newMCPE2E(t)

	// ① MCP 在集合里新建请求
	created := e.ok(t, "create_request", map[string]any{
		"collection": e.name, "name": "mcpe2e", "method": "GET",
		"url": target.URL + "/api/users?page=2",
	})
	var createdObj struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(created), &createdObj); err != nil || createdObj.ID == "" {
		t.Fatalf("create_request 返回不可用：%s（%v）", created, err)
	}
	reqPath := filepath.Join(e.dir, createdObj.ID)
	if _, err := os.Stat(reqPath); err != nil {
		t.Fatalf("请求文件没落盘：%v", err)
	}
	raw, _ := os.ReadFile(reqPath)
	if !strings.Contains(string(raw), "mcpe2e") || !strings.Contains(string(raw), "page=2") {
		t.Errorf("请求文件内容不对：\n%s", raw)
	}

	// ② MCP 新建 Markdown 文档
	docText := "# 接口说明\n\n由 MCP 创建。\n"
	docRet := e.ok(t, "create_doc", map[string]any{
		"collection": e.name, "name": "接口说明", "content": docText,
	})
	var docObj struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(docRet), &docObj)
	var docPath string
	if docObj.Path != "" {
		docPath = filepath.Join(e.dir, docObj.Path)
	} else if docObj.ID != "" {
		docPath = filepath.Join(e.dir, "docs", docObj.ID)
	} else {
		dir, _ := os.ReadDir(filepath.Join(e.dir, "docs"))
		for _, d := range dir {
			if strings.HasSuffix(d.Name(), ".md") {
				docPath = filepath.Join(e.dir, "docs", d.Name())
			}
		}
	}
	if docPath == "" {
		t.Fatalf("create_doc 没有给出路径：%s", docRet)
	}
	if md, err := os.ReadFile(docPath); err != nil {
		t.Fatalf("文档没落盘：%v", err)
	} else if !strings.Contains(string(md), "由 MCP 创建") {
		t.Errorf("文档内容不对：\n%s", md)
	}

	// ③ MCP 发送请求
	sent := e.ok(t, "send_request", map[string]any{"collection": e.name, "id": createdObj.ID})
	var sentObj map[string]any
	if err := json.Unmarshal([]byte(sent), &sentObj); err != nil {
		t.Fatalf("send_request 返回不可用：%s", sent)
	}
	if status, _ := sentObj["status"].(float64); status != 200 {
		t.Errorf("发送返回 status=%v，应为 200：%s", sentObj["status"], sent)
	}
	if got, _ := sentObj["body"].(string); !strings.Contains(got, `"msg":"ok"`) {
		t.Errorf("响应体没带回来：%q", got)
	}

	// 单发要进历史，并且记清「谁 / 方式 / 操作 / 汇总」。
	if len(e.app.history) != 1 {
		t.Fatalf("单发后历史 %d 条，应为 1", len(e.app.history))
	}
	h := e.app.history[0]
	if h.Actor != "MCP 客户端" || h.Channel != "MCP" || h.Action != "发送请求" {
		t.Errorf("来源没记全：谁=%q 方式=%q 操作=%q", h.Actor, h.Channel, h.Action)
	}
	if h.Digest == "" || !strings.Contains(h.Digest, "200") {
		t.Errorf("汇总不对：%q", h.Digest)
	}
	if h.ReqID != createdObj.ID || h.ReqName != "mcpe2e" {
		t.Errorf("历史没有挂到请求上：reqID=%q name=%q", h.ReqID, h.ReqName)
	}
	audit := e.ok(t, "get_audit", map[string]any{})
	if !strings.Contains(audit, "send_request") {
		t.Errorf("审计里没有 send_request 记录：%s", audit)
	}

	// ④ UI 层再发一次并保存响应：验证字节与文件名
	a := e.app
	var req *Request
	for _, r := range allRequests(a.collections[0]) {
		if r.ID == createdObj.ID {
			req = r
			break
		}
	}
	if req == nil {
		t.Fatalf("集合里找不到刚创建的请求 %s", createdObj.ID)
	}
	a.openRequest(req)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点发送：%v", err)
	}
	tab := a.activeTab()
	if tab == nil || tab.Res == nil || tab.Res.Err != nil {
		t.Fatalf("发送后没有结果：%+v", tab)
	}
	if tab.Res.Status != 200 {
		t.Errorf("UI 发送状态 %d，应为 200", tab.Res.Status)
	}

	if got := responseFilename(tab.Res); got != "users.json" {
		t.Errorf("保存文件名 = %q，应取 Content-Disposition 的 users.json", got)
	}
	out := filepath.Join(t.TempDir(), "saved.json")
	if err := saveResponseTo(tab.Res, out); err != nil {
		t.Fatalf("保存响应：%v", err)
	}
	saved, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读回保存的文件：%v", err)
	}
	if string(saved) != body {
		t.Errorf("保存的字节与响应体不一致：\n got %q\nwant %q", saved, body)
	}
}

// TestMCPCreateRequestWithParams 覆盖「请求参数」这条：参数经 MCP 写入后
// 必须落到文件里，并在发送时附加到 URL 上（目标端会校验 page=2）。
func TestMCPCreateRequestWithParams(t *testing.T) {
	var gotQuery string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer target.Close()

	e := newMCPE2E(t)
	ret := e.ok(t, "create_request", map[string]any{
		"collection": e.name, "name": "withparams", "method": "GET",
		"url":    target.URL + "/api/users",
		"params": []map[string]any{{"name": "page", "value": "2", "enabled": true}},
	})
	var obj struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(ret), &obj)
	if obj.ID == "" {
		t.Fatalf("create_request 返回不可用：%s", ret)
	}
	if raw, err := os.ReadFile(filepath.Join(e.dir, obj.ID)); err == nil {
		if !strings.Contains(string(raw), "page") {
			t.Errorf("参数没写入请求文件：\n%s", raw)
		}
	} else {
		t.Fatalf("请求文件没落盘：%v", err)
	}
	e.ok(t, "send_request", map[string]any{"collection": e.name, "id": obj.ID})
	if !strings.Contains(gotQuery, "page=2") {
		t.Errorf("发送时 URL 没带上参数：query = %q", gotQuery)
	}
	// 历史里要能列出「实际发出的 URL」与参数表（变量已解析）。
	if len(e.app.history) != 1 {
		t.Fatalf("历史 %d 条，应为 1", len(e.app.history))
	}
	h := e.app.history[0]
	if !strings.Contains(h.URL, "page=2") {
		t.Errorf("历史里的 URL 没有参数：%q", h.URL)
	}
	if len(h.Params) != 1 || h.Params[0].Name != "page" || h.Params[0].Value != "2" {
		t.Errorf("历史里的参数不对：%+v", h.Params)
	}
	if h.ParamsTotal != 1 || h.ParamsTrunc {
		t.Errorf("参数计数/截断标记不对：total=%d trunc=%v", h.ParamsTotal, h.ParamsTrunc)
	}
}

// TestMCPBatchRecordsOneSummary 验证批量只写一条汇总记录，明细进 Body。
func TestMCPBatchRecordsOneSummary(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer target.Close()

	e := newMCPE2E(t)
	for _, name := range []string{"batch-a", "batch-b"} {
		e.ok(t, "create_request", map[string]any{
			"collection": e.name, "name": name, "method": "GET", "url": target.URL + "/" + name,
		})
	}
	run := e.ok(t, "run_collection", map[string]any{"collection": e.name})
	if !strings.Contains(run, "batch-a") {
		t.Errorf("run_collection 的逐项结果不完整：%s", run)
	}

	if len(e.app.history) != 1 {
		t.Fatalf("批量后历史 %d 条，应只写 1 条汇总：%+v", len(e.app.history), e.app.history)
	}
	h := e.app.history[0]
	if !h.Batch() {
		t.Errorf("批量记录没有被识别（Method=%q）", h.Method)
	}
	if h.Channel != "MCP" || h.Actor != "MCP 客户端" {
		t.Errorf("来源不对：%q / %q", h.Actor, h.Channel)
	}
	if h.Passed != 2 || h.Failed != 0 {
		t.Errorf("通过/失败 = %d/%d，应为 2/0", h.Passed, h.Failed)
	}
	if !strings.Contains(h.Digest, "2 个请求") || !strings.Contains(h.Digest, "通过 2") {
		t.Errorf("汇总文案不对：%q", h.Digest)
	}
	if !strings.Contains(h.Body, "batch-a") || !strings.Contains(h.Body, "batch-b") {
		t.Errorf("明细没进 Body：%q", h.Body)
	}
	if len(h.Body) > 32<<10+200 {
		t.Errorf("明细没有被截断保护，长度 %d", len(h.Body))
	}
	// 批量记录也要有地址：各请求最终发出的 URL 一条一行。
	if lines := strings.Split(h.URL, "\n"); len(lines) != 2 {
		t.Errorf("批量地址应有两行，实际 %d：%q", len(lines), h.URL)
	}
	for _, want := range []string{"/batch-a", "/batch-b"} {
		if !strings.Contains(h.URL, want) {
			t.Errorf("批量地址缺 %s：%q", want, h.URL)
		}
	}
	// 批量没有单一参数集，参数表留空（参数已在各条 URL 里）。
	if len(h.Params) != 0 {
		t.Errorf("批量记录不该有参数表：%+v", h.Params)
	}
}
