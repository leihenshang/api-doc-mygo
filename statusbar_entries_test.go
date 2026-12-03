package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStatusBarEntriesAndPlaceholders(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	for _, label := range []string{"请求历史", "环境", "Mock", "MCP", "Cookie", "回收站", "同步", "全局设置"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("status bar entry %q missing", label)
		}
	}
	if err := tt.Click("Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.placeholderOpen || a.placeholderTitle != "Cookie" {
		t.Fatalf("placeholder did not open: %+v", a)
	}
	if !tt.HasText("J 系列接入") {
		t.Errorf("placeholder should explain the dependency: %q", tt.Texts())
	}
}
