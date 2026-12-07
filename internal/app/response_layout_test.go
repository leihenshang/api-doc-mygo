package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The example switcher/actions sit above the section tabs; copy/search move to
// the right end of the 正文/响应头 row, after the last tab.
func TestResponseChromePlacement(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, StatusText: "OK", Body: `{"ok":true}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	menu, ok := tt.Find("响应示例菜单")
	if !ok {
		t.Fatal("example menu missing")
	}
	first, ok := tt.Find("响应分段：正文")
	if !ok {
		t.Fatal("first response section missing")
	}
	last, ok := tt.Find("响应分段：断言")
	if !ok {
		t.Fatal("last response section missing")
	}
	copyBtn, ok := tt.Find("复制响应正文")
	if !ok {
		t.Fatal("copy action missing")
	}
	searchBtn, ok := tt.Find("查找响应")
	if !ok {
		t.Fatal("search action missing")
	}
	if menu.Y >= first.Y {
		t.Errorf("example menu y=%.1f, want above section tabs y=%.1f", menu.Y, first.Y)
	}
	if copyBtn.X < last.X+last.W {
		t.Errorf("copy x=%.1f, want after last tab right edge %.1f", copyBtn.X, last.X+last.W)
	}
	if searchBtn.X < copyBtn.X+copyBtn.W {
		t.Errorf("search x=%.1f, want after copy", searchBtn.X)
	}
	if d := (copyBtn.Y + copyBtn.H/2) - (first.Y + first.H/2); d > 1 || d < -1 {
		t.Errorf("copy centre y=%.1f, want on the tab row centre y=%.1f", copyBtn.Y+copyBtn.H/2, first.Y+first.H/2)
	}
}
