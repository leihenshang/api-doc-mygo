package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The bottom bar shows the collection's size, the last save time, and the
// global entries the reference puts there.
func TestStatusBarCountsActionsAndSavedTime(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	a.lastSaved = time.Date(2026, 12, 3, 9, 5, 0, 0, time.Local)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// demo: 1 root request + 3 in 用户中心 + 3 in 工具 = 7, one environment.
	if !tt.HasText("7 个请求 · 1 个环境") {
		t.Errorf("counts missing: %q", tt.Texts())
	}
	if !tt.HasText("已保存 09:05") {
		t.Errorf("saved time missing: %q", tt.Texts())
	}

	if err := tt.Click("请求历史"); err != nil {
		t.Fatalf("history action: %v", err)
	}
	if !a.historyOpen || !tt.HasText("请求历史") {
		t.Errorf("history dialog not opened")
	}
	a.historyOpen = false
	tt.Frame()

	if err := tt.Click("环境变量"); err != nil {
		t.Fatalf("env action: %v", err)
	}
	if !a.envOpen {
		t.Error("env dialog not opened")
	}
	a.envOpen = false
	tt.Frame()

	if err := tt.Click("全局设置"); err != nil {
		t.Fatalf("settings action: %v", err)
	}
	if !a.settingsOpen {
		t.Error("settings dialog not opened")
	}
}
