package app

// MCP 实测问题回归（20261224 清单）：P0/P1 部分。每一项都对应清单里的编号，
// 删除修复就会失败。

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo/ui"
)

// MCP-02：update_environment 回写不带 secret 时，沿用旧行的 secret 标记，
// 密文不能降级成明文。
func TestMCPUpdateEnvironmentKeepsSecretFlag(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	env, err := createEnvironment(c, "dev")
	if err != nil {
		t.Fatal(err)
	}
	env.Vars = []KV{{Name: "apitoken", Value: "top-secret-value", Enabled: true, Secret: true}}
	if err := saveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c

	if _, err := mcpInvoke(t, tools, "update_environment", map[string]any{
		"name": "dev",
		"vars": []any{map[string]any{"name": "apitoken", "value": "top-secret-value"}},
	}); err != nil {
		t.Fatalf("update_environment: %v", err)
	}

	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Envs["dev"]
	if got == nil || len(got.Vars) != 1 {
		t.Fatalf("环境变量丢了：%+v", got)
	}
	if !got.Vars[0].Secret {
		t.Error("回写后 secret 变成了 false —— 密文被降级为明文")
	}
	// 明文不应出现在 dev.yml 里。
	mainPath, _ := envPaths(c, "dev")
	if b, err := os.ReadFile(mainPath); err == nil && strings.Contains(string(b), "top-secret-value") {
		t.Errorf("明文写进了 %s：\n%s", filepath.Base(mainPath), b)
	}
}

// MCP-05：只读模式下「允许写集合」被禁用，且点击也改不动模型。
func TestMCPWritableSwitchRefusesUnderReadOnly(t *testing.T) {
	a, _ := mcpTestApp()
	a.prefs.MCPReadOnly = true
	a.mcpWritable = false
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	if err := tt.Click("允许写集合"); err == nil {
		if a.mcpWritable {
			t.Error("只读模式下点「允许写集合」把 mcpWritable 改成了 true")
		}
	}
}

// MCP-06/07：面板状态与令牌跟随模型刷新，不用关掉重开。
func TestMCPPanelFollowsModelChanges(t *testing.T) {
	a, tt := mcpTestApp()
	if !tt.HasText("未启动") {
		t.Skip("面板未显示未启动状态，跳过")
	}

	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPEnabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	a.bumpMCPPanel()
	tt.Frame()
	if !tt.HasText("运行中") {
		resp := a.mcpStatus()
		t.Errorf("服务已启动，面板仍显示未运行：%s", resp)
	}

	old := a.prefs.MCPToken
	a.newMCPToken()
	a.ensureForms().strs.sync("mcp-token", a.prefs.MCPToken)
	a.bumpMCPPanel()
	tt.Frame()
	if a.prefs.MCPToken == old {
		t.Fatal("令牌没变")
	}
	if tt.HasText(old) {
		t.Error("重新生成令牌后面板仍显示旧 token")
	}
}

// MCP-08：不允许删掉最后一个环境。
func TestMCPDeleteLastEnvironmentRefused(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := createEnvironment(c, "only"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c
	for len(c.EnvOrder) > 1 {
		c.EnvOrder = c.EnvOrder[:len(c.EnvOrder)-1]
	}

	_, err = mcpInvoke(t, tools, "delete_environment", map[string]any{"name": c.EnvOrder[0]})
	if err == nil {
		t.Fatal("删掉最后一个环境应当被拒绝")
	}
	if !strings.Contains(err.Error(), "至少保留一个环境") {
		t.Errorf("错误信息应说明原因：%v", err)
	}
}

// MCP-09：历史与 Cookie 受集合白名单约束。
func TestMCPHistoryAndCookiesFollowWhitelist(t *testing.T) {
	a, tools, aCol, bCol := mcpMultiApp(t)
	if _, err := createRequest(aCol, "", "a-req"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(bCol, "", "b-req"); err != nil {
		t.Fatal(err)
	}
	aCol, _ = loadCollection(aCol.Dir)
	bCol, _ = loadCollection(bCol.Dir)
	a.collections[0], a.collections[1] = aCol, bCol
	for _, r := range allRequests(aCol) {
		r.URL = "http://a.example/one"
	}
	for _, r := range allRequests(bCol) {
		r.URL = "http://b.example/two"
	}
	// 历史与主机都按集合目录记，白名单按集合名匹配。
	a.history = []*result{
		{URL: "http://a.example/one", Method: "GET", Root: redact.Path(aCol.Dir), RootName: aCol.Name, RootKey: scopeKey(aCol.Dir)},
		{URL: "http://b.example/two", Method: "GET", Root: redact.Path(bCol.Dir), RootName: bCol.Name, RootKey: scopeKey(bCol.Dir)},
	}
	a.mcpRoots = []string{aCol.Name}

	hist, err := mcpInvoke(t, tools, "list_history", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hist, "b.example") {
		t.Errorf("未授权集合的历史泄漏了：%s", hist)
	}
	if !strings.Contains(hist, "a.example") {
		t.Errorf("已授权集合的历史消失了：%s", hist)
	}

	if a.cookies != nil {
		hosts := a.mcpAllowedHosts()
		if !hostAllowed("a.example", hosts) {
			t.Error("已授权集合的域名应被允许")
		}
		if hostAllowed("b.example", hosts) {
			t.Error("未授权集合的域名不该被允许")
		}
	}
}

// MCP-21：脱敏不能把 URL 当路径。
func TestRedactKeepsURLs(t *testing.T) {
	cases := map[string]string{
		"http://example.test/api/users?page=1":                   "http://example.test/api/users?page=1",
		"https://example.test":                                   "https://example.test",
		"见 https://example.test/docs/a.md 说明":                    "见 https://example.test/docs/a.md 说明",
		"open /home/alice/work/api/users.yml: permission denied": "open users.yml: permission denied",
	}
	for in, want := range cases {
		if got := redact.Message(in); got != want {
			t.Errorf("Message(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// MCP-22：写关闭/只读集合的错误码用 READ_ONLY。
func TestMCPReadOnlyErrorsCarryCode(t *testing.T) {
	_, tools := mcpContractApp(t, false)
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{"name": "x"})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeReadOnly {
		t.Errorf("写入关闭的 code = %v，应为 READ_ONLY", err)
	}
}

// MCP-23：写开关关掉时不弹确认，直接返回真实错误。
func TestMCPWriteRefusedBeforeConfirm(t *testing.T) {
	a, _ := mcpContractApp(t, false)
	called := false
	srv := mcp.NewServer()
	srv.SetTools(a.mcpTools(srv))
	srv.Confirm = func(string, map[string]any) bool { called = true; return true }
	srv.Guard = a.mcpWriteGuard

	resp := callMCPJSONRPC(t, srv, "create_request", map[string]any{"name": "x"})
	if called {
		t.Error("写开关关着却先弹了确认")
	}
	if !strings.Contains(resp, "写入未启用") {
		t.Errorf("应返回真实原因，实际：%s", resp)
	}
}

// MCP-24：restore_trash 拒绝 .trash 之外的路径。
func TestMCPRestoreTrashRejectsEscapingEntry(t *testing.T) {
	_, tools := mcpToolsFor(t)
	for _, entry := range []string{"../../victim.txt", "/etc/passwd", "C:/x", ".trash/../x", "plain.txt"} {
		if _, err := mcpInvoke(t, tools, "restore_trash", map[string]any{"entry": entry}); err == nil {
			t.Errorf("entry=%q 应当被拒绝", entry)
		}
	}
}

// MCP-25：run_collection 的分组不存在时报错，而不是返回空数组。
func TestMCPRunCollectionUnknownFolder(t *testing.T) {
	_, tools := mcpToolsFor(t)
	if _, err := mcpInvoke(t, tools, "run_collection", map[string]any{"folder": "根本不存在的分组"}); err == nil {
		t.Fatal("不存在的分组应当报错")
	}
}

// MCP-29：create_request 空 name 报 MISSING_ARG。
func TestMCPCreateRequestRequiresName(t *testing.T) {
	_, tools := mcpToolsFor(t)
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{"url": "http://example.test"})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeMissingArg {
		t.Errorf("空 name 的 code = %v，应为 MISSING_ARG", err)
	}
}

// MCP-31：timeoutSec 类型不符报 INVALID_ARG，不再静默忽略。
func TestMCPTimeoutSecRejectsString(t *testing.T) {
	_, tools := mcpToolsFor(t)
	_, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "t", "url": "http://example.test", "timeoutSec": "abc",
	})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeInvalidArg {
		t.Errorf("timeoutSec 字符串的 code = %v，应为 INVALID_ARG", err)
	}
}

// MCP-32：delayMs 越界被拒。
func TestMCPMockDelayRange(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := createRequest(c, "", "m"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c
	if _, err := mcpInvoke(t, tools, "set_mock_route", map[string]any{"id": "m.yml", "delayMs": -1}); err == nil {
		t.Error("负延迟应当被拒")
	}
	if _, err := mcpInvoke(t, tools, "set_mock_route", map[string]any{"id": "m.yml", "delayMs": mockMaxDelayMs + 1}); err == nil {
		t.Error("超长延迟应当被拒")
	}
}

// MCP-42：搜索空 query 返回全部（语义已写进 description）。
func TestMCPSearchEmptyQueryReturnsAll(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := createRequest(c, "", "searched"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[0] = c
	out, err := mcpInvoke(t, tools, "search_requests", map[string]any{"query": ""})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) == "[]" {
		t.Error("空 query 应返回全部请求")
	}
}

// callMCPJSONRPC sends one tools/call through the HTTP handler and returns the
// response JSON as text, so a test can see the tool error text the client gets.
func callMCPJSONRPC(t *testing.T, srv *mcp.Server, name string, args map[string]any) string {
	t.Helper()
	srv.Token = "t" // 与 mcpPost 里的 Bearer 一致
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	code, out := mcpPost(t, srv.Handler(), string(payload))
	if code != http.StatusOK {
		t.Fatalf("HTTP %d", code)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// MCP-11/14/15/16/17/20：面板上的开关、计数、列表与审计都随模型刷新，
// 不用关掉再打开。
func TestMCPPanelRefreshesAfterEdits(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	// 确认打开（MCPConsentDisabled=false）时才有永久信任卡片。
	a.prefs.MCPConsentDisabled = false
	a.prefs.MCPAlwaysGroups = []string{"write", "send"}
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "list_requests", OK: true})
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "create_doc", OK: true})
	a.panel = "mcp"
	a.panelOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	// 11：关掉确认后「永久信任」整块消失。面板是长页，卡片可能不在首屏，
	// 用会滚动的 mcpHasText 查。
	if !mcpHasText(tt, "永久信任的工具组") {
		t.Fatal("确认打开时应显示永久信任卡片")
	}
	mcpScrollToTop(tt)
	if err := tt.Click("写操作或发送请求前弹窗确认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if mcpHasText(tt, "永久信任的工具组") {
		t.Error("关闭确认后永久信任卡片还在")
	}

	// 17/20：移除一条信任组，列表与计数跟着变。
	a.prefs.MCPConsentDisabled = false
	a.bumpMCPPanel()
	tt.Frame()
	if !mcpReveal(tt, "移除信任 write") {
		t.Log("移除按钮不在可视区，跳过点击")
	} else if err := tt.Click("移除信任 write"); err != nil {
		t.Logf("点击移除失败：%v", err)
	}
	tt.Frame()
	if sliceHas(a.prefs.MCPAlwaysGroups, "write") {
		t.Error("移除信任组没有生效")
	}

	// 15：清空审计后列表刷新并显示空态。
	if err := tt.Click("MCP 标签：历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("list_requests") {
		t.Error("审计列表没显示条目")
	}
	if err := tt.Click("清空 MCP 审计"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("list_requests") {
		t.Error("清空后审计列表仍显示旧条目")
	}
	if !tt.HasText("暂无记录") {
		t.Error("清空后没有显示「暂无记录」")
	}
}
