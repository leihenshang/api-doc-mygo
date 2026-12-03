package main

import (
	"api-doc-mygo/internal/mcp"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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
	a.panelOpen = true
	a.prefs.MCPAddr = "127.0.0.1:3010"
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("MCP 服务") || !tt.HasText("MCP 分区：审计") || !tt.HasText("启动 MCP 服务") {
		t.Fatalf("MCP panel not rendered: %q", tt.Texts())
	}
	if err := tt.Click("关闭 MCP 面板"); err != nil {
		t.Fatal(err)
	}
	if a.panelOpen {
		t.Error("MCP panel did not close")
	}
}

func TestMCPServerStartsWith39Tools(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPConsentDisabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	if got := len(a.mcpToolNames()); got < 39 {
		t.Fatalf("tools = %d, want at least 39", got)
	}
	if !a.mcpOn || a.mcpAddr() == "" {
		t.Fatalf("server not running: %+v", a.mcpStatus())
	}
}

func TestMCPPanelFiveSectionsAndAudit(t *testing.T) {
	a := testApp()
	a.prefs.MCPAddr = "127.0.0.1:0"
	a.prefs.MCPConsentDisabled = true
	if err := a.startMCP(); err != nil {
		t.Fatal(err)
	}
	defer a.stopMCP()
	a.mcpSrv.Audit.Record(mcp.AuditEntry{Tool: "list_requests", OK: true})
	a.panel, a.panelOpen = "mcp", true
	tt := ui.NewTester(a.view, 1120, 760)
	for _, section := range []struct {
		label string
		want  string
	}{
		{"MCP 分区：权限", "只读模式"},
		{"MCP 分区：集合", "MCP 集合白名单"},
		{"MCP 分区：客户端", "MCP Token"},
		{"MCP 分区：审计", "list_requests"},
	} {
		if err := tt.Click(section.label); err != nil {
			t.Fatalf("click %s: %v", section.label, err)
		}
		tt.Frame()
		if !tt.HasText(section.want) {
			t.Errorf("%s missing %q", section.label, section.want)
		}
	}
}

func TestMCPTokenAndConfirmation(t *testing.T) {
	a := testApp()
	token := a.newMCPToken()
	if !strings.HasPrefix(token, "mcp_") || !strings.Contains(a.mcpClientConfig(), token) {
		t.Fatalf("token = %q config=%s", token, a.mcpClientConfig())
	}
	ch := make(chan bool, 1)
	a.mcpConfirmOpen = true
	a.mcpConfirmCh = ch
	a.answerMCPConfirm(true)
	if !<-ch || a.mcpConfirmOpen {
		t.Fatal("confirmation did not resolve")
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
