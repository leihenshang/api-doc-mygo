package app

import (
	"api-doc-mygo/internal/mcp"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPanelArgumentMatrix(t *testing.T) {
	for _, name := range []string{"", "mcp"} {
		if !validPanel(name) {
			t.Errorf("validPanel(%q) = false", name)
		}
	}
	for _, name := range []string{"settings", "MCP", "unknown"} {
		if validPanel(name) {
			t.Errorf("validPanel(%q) = true", name)
		}
	}
}

func TestMCPPanelRendersAndCloses(t *testing.T) {
	a := testApp()
	a.panel = "mcp"
	a.panelOpen.Set(true)
	a.prefs.MCPAddr = "127.0.0.1:3010"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("MCP 服务") || !tt.HasText("启用内嵌 MCP 服务") {
		t.Fatalf("MCP panel not rendered: %q", tt.Texts())
	}
	if _, ok := tt.Find("MCP 标签：设置"); !ok {
		t.Fatalf("missing 设置 tab: %q", tt.Texts())
	}
	if _, ok := tt.Find("MCP 标签：历史"); !ok {
		t.Fatalf("missing 历史 tab: %q", tt.Texts())
	}
	if err := tt.Click("MCP 标签：历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("调用审计") || !tt.HasText("时间") || !tt.HasText("工具") {
		t.Fatalf("history tab not rendered: %q", tt.Texts())
	}
	if tt.HasText("启用内嵌 MCP 服务") {
		t.Error("history tab still shows the settings cards")
	}
	if err := tt.Click("MCP 标签：设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("启用内嵌 MCP 服务") || tt.HasText("调用审计") {
		t.Errorf("settings tab did not come back: %q", tt.Texts())
	}
	// No footer any more: the header's cross is the way out, and the edits are
	// already on disk by the time it is pressed.
	if err := tt.Click("关闭 MCP 设置"); err != nil {
		t.Fatal(err)
	}
	if a.panelOpen.Get() {
		t.Error("MCP panel did not close")
	}
}

func TestMCPServerStartsWithRegisteredTools(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPConsentDisabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	// 与常量对齐，而不是写死一个数字：加工具时只改 mcpToolCount 一处。
	if got := len(a.mcpToolNames()); got != mcpToolCount {
		t.Fatalf("tools = %d, want %d", got, mcpToolCount)
	}
	if !a.mcpOn || a.mcpAddr() == "" {
		t.Fatalf("server not running: %+v", a.mcpStatus())
	}
}

// The panel is one page of group cards now, not five sub-tabs: every group's
// controls are there at once, and the audit still lists what the server ran.
func TestMCPPanelGroupsAndAudit(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPConsentDisabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "list_requests", OK: true})
	a.panelOpen.Set(true)
	a.panel = "mcp"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, want := range []string{
		"只读模式",  // 服务
		"允许写集合", // 可访问的集合
		"访问令牌",  // 鉴权
	} {
		if !tt.HasText(want) {
			t.Errorf("panel missing %q", want)
		}
	}
	// Audit lives on the 历史 tab now.
	if err := tt.Click("MCP 标签：历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("list_requests") {
		t.Errorf("history tab missing %q", "list_requests")
	}
}

// MCP 历史页的排序图标切换审计顺序，切换排序与页签时面板高度保持不变。
func TestMCPAuditOrderAndStableHeight(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPConsentDisabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	base := time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local)
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "first_call", OK: true, Time: base})
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "second_call", OK: true, Time: base.Add(time.Second)})
	a.panel = "mcp"
	a.panelOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	panelHeight := func() float32 {
		var best ui.Rect
		var area float32
		for _, ai := range tt.AccessAll() {
			if ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
				continue
			}
			if a := ai.Bounds.W * ai.Bounds.H; a > area {
				area, best = a, ai.Bounds
			}
		}
		return best.H
	}
	rowY := func(name string) float32 {
		for _, ai := range tt.AccessAll() {
			if ai.Name == name && !ai.Offscreen && ai.Bounds.H > 0 {
				return ai.Bounds.Y
			}
		}
		t.Fatalf("audit row %q not visible", name)
		return 0
	}

	settingsH := panelHeight()
	if err := tt.Click("MCP 标签：历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	historyH := panelHeight()
	if absF32(historyH-settingsH) > 1 {
		t.Errorf("panel height changed on tab switch: %.1f -> %.1f", settingsH, historyH)
	}
	// 默认倒序：最新一条在上。
	if rowY("second_call") >= rowY("first_call") {
		t.Error("default audit order is not newest-first")
	}
	// 排序图标与条数下拉框对齐。
	icon := mustAccess(t, tt, "切换历史排序")
	limit := mustAccess(t, tt, "审计条数")
	if absF32(icon.Bounds.Y-limit.Bounds.Y) > 1 || absF32(icon.Bounds.H-limit.Bounds.H) > 1 {
		t.Errorf("order icon (%+v) not aligned with audit limit (%+v)", icon.Bounds, limit.Bounds)
	}
	if err := tt.Click("切换历史排序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if rowY("first_call") >= rowY("second_call") {
		t.Error("ascending audit order is not oldest-first")
	}
	if got := panelHeight(); absF32(got-historyH) > 1 {
		t.Errorf("panel height changed on sort: %.1f -> %.1f", historyH, got)
	}
	if err := tt.Click("MCP 标签：设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := panelHeight(); absF32(got-settingsH) > 1 {
		t.Errorf("panel height changed on switching back: %.1f -> %.1f", settingsH, got)
	}
}

func TestMCPTokenAndConfirmation(t *testing.T) {
	a := testApp()
	token := a.newMCPToken()
	if !strings.HasPrefix(token, "mcp_") || !strings.Contains(a.mcpClientConfig(), token) {
		t.Fatalf("token = %q config=%s", token, a.mcpClientConfig())
	}
	ch := make(chan bool, 1)
	a.mcpConfirmOpen.Set(true)
	a.mcpConfirmCh = ch
	a.answerMCPConfirm(true)
	if !<-ch || a.mcpConfirmOpen.Get() {
		t.Fatal("confirmation did not resolve")
	}
}

func TestMCPTokenIsRandom(t *testing.T) {
	a := testApp()
	first := a.newMCPToken()
	second := a.newMCPToken()
	if first == second {
		t.Fatal("两次生成的令牌相同")
	}
	for _, token := range []string{first, second} {
		if !strings.HasPrefix(token, "mcp_") || len(token) != len("mcp_")+64 {
			t.Fatalf("令牌形状不对：%q", token)
		}
		if _, err := hex.DecodeString(strings.TrimPrefix(token, "mcp_")); err != nil {
			t.Fatalf("令牌不是十六进制：%q", token)
		}
	}
	if a.prefs.MCPToken != second {
		t.Fatal("令牌未写入设置")
	}
}

func TestMCPServerAcceptsRealJSONRPCClient(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPToken = "mcp_live"
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	req, _ := http.NewRequest(http.MethodPost, "http://"+a.mcpAddr()+"/mcp", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer mcp_live")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status = %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if _, ok := out["result"].(map[string]any); !ok {
		t.Fatalf("initialize response = %+v", out)
	}
}
