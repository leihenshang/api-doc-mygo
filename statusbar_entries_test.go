package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStatusBarEntriesAndPlaceholders(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	for _, label := range []string{"请求历史", "环境变量", "Mock", "MCP", "Cookie", "回收站", "同步状态", "行号", "全局设置"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("status bar entry %q missing", label)
		}
	}
	if err := tt.Click("Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.cookieOpen {
		t.Fatalf("cookie panel did not open: %+v", a)
	}
	if !tt.HasText("Cookie Jar") {
		t.Errorf("cookie panel missing: %q", tt.Texts())
	}
}

func TestStatusBarEntriesOpenTheirPanels(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	cases := []struct {
		label string
		check func() bool
		text  string
	}{
		{"请求历史", func() bool { return a.historyOpen }, "请求历史"},
		{"环境变量", func() bool { return a.envOpen }, "环境与变量"},
		{"回收站", func() bool { return a.trashOpen }, "回收站"},
		{"MCP", func() bool { return a.panelOpen && a.panel == "mcp" }, "MCP 服务"},
		{"同步状态", func() bool { return a.syncOpen }, "同步状态"},
		{"全局设置", func() bool { return a.settingsOpen }, "设置"},
	}
	for _, tc := range cases {
		a.historyOpen, a.envOpen, a.trashOpen, a.panelOpen, a.syncOpen, a.settingsOpen = false, false, false, false, false, false
		tt.Frame()
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("click %s: %v", tc.label, err)
		}
		tt.Frame()
		if !tc.check() {
			t.Errorf("%s did not open", tc.label)
		}
		if !tt.HasText(tc.text) {
			t.Errorf("%s panel missing %q", tc.label, tc.text)
		}
	}
}

func TestStatusBarLineNumbersToggle(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	before := a.lineNumbers
	if err := tt.Click("行号"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.lineNumbers == before {
		t.Fatal("line number entry did not toggle")
	}
	if a.activeTab().URLHL == nil {
		t.Fatal("URL editor missing")
	}
}
