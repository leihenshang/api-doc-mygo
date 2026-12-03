package main

import (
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
	if !tt.HasText("MCP 服务") || !tt.HasText("MCP 工具服务将在 O 系列接入") {
		t.Fatalf("MCP panel not rendered: %q", tt.Texts())
	}
	if err := tt.Click("关闭 MCP 面板"); err != nil {
		t.Fatal(err)
	}
	if a.panelOpen {
		t.Error("MCP panel did not close")
	}
}
