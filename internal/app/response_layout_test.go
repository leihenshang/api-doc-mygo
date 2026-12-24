package app

import (
	"testing"
	"time"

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

// An unsent request with earlier history still exposes the switcher and can
// restore that response without sending again.
func TestUnsentResponseHistorySwitcher(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = nil
	tab.Req.Examples = nil
	a.history = []*result{{
		Status: 200, StatusText: "OK", Body: `{"old":true}`,
		ReqID: tab.Req.ID, Root: tab.Req.Root,
		At: time.Date(2026, 12, 7, 18, 30, 0, 0, time.Local),
	}}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if _, ok := tt.Find("响应示例菜单"); !ok {
		t.Fatal("unsent request with history has no response switcher")
	}
	if err := tt.Click("响应示例菜单"); err != nil {
		t.Fatal(err)
	}
	menu := menuLabels(tt)
	if len(menu) == 0 || menu[0] == "-" {
		t.Fatalf("history menu empty: %q", menu)
	}
	if err := chooseMenuItem(tt, menu[0]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.Res == nil || tab.Res.Status != 200 || tab.Res.Body != `{"old":true}` {
		t.Fatalf("history response not restored: %+v", tab.Res)
	}
	if c, ok := tt.Find("响应分段：正文"); !ok || c.Y <= 0 {
		t.Error("section row did not appear after switching to history")
	}
}

// Sending a request clears any selected example/history, so the response
// dropdown goes back to its empty, unselected state.
func TestSendClearsResponseSelection(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.URL = ""
	tab.exampleName = "旧示例"
	tab.exampleUID = "example-1"
	tab.Res = &result{Status: 200, Body: `{"old":true}`}
	a.send()
	if tab.exampleName != "" || tab.exampleUID != "" {
		t.Fatalf("send kept response selection: name=%q uid=%q", tab.exampleName, tab.exampleUID)
	}
}

func TestHistoryPickShowsBackButtonAndReturnsToUnsent(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = nil
	tab.Req.Examples = nil
	a.history = []*result{{
		Status: 200, StatusText: "OK", Body: `{"mock":true,"request":"临时请求"}`,
		ReqID: tab.Req.ID, Root: tab.Req.Root,
		At: time.Date(2026, 12, 24, 18, 31, 8, 0, time.Local),
	}}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("响应示例菜单"); err != nil {
		t.Fatal(err)
	}
	menu := menuLabels(tt)
	if len(menu) == 0 {
		t.Fatal("history menu empty")
	}
	if err := chooseMenuItem(tt, menu[0]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tab.viewingExample || tab.Res == nil {
		t.Fatal("picking a history response did not enter example view")
	}
	if _, ok := tt.Find("返回"); !ok {
		t.Fatal("back button missing after picking a history response")
	}
	if _, ok := tt.Find("响应示例菜单"); ok {
		t.Fatal("example dropdown should be hidden while viewing a history response")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.viewingExample || tab.Res != nil {
		t.Fatalf("return from history view did not land on unsent state: %+v", tab.Res)
	}
	if !tt.HasText("尚未发送") {
		t.Fatal("unsent state text missing after returning from history view")
	}
}

func TestResponseExampleBackButtonHidesDropdownAndReturns(t *testing.T) {
	c, r := exampleFixture(t)
	const liveBody = `{"live":true}`
	if _, err := saveResponseExample(c, r, "成功", "", &result{Status: 200, Body: `{"saved":true}`}); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.openRequest(r)
	tab := a.activeTab()
	tab.Res = &result{Status: 200, StatusText: "OK", Body: liveBody, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("返回"); ok {
		t.Fatal("back button shown before an example is selected")
	}

	pickExample := func(name string) {
		t.Helper()
		if err := tt.Click("响应示例菜单"); err != nil {
			t.Fatal(err)
		}
		if err := chooseMenuItem(tt, name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	pickExample("成功")
	if tab.exampleUID == "" || tab.Res.Body != `{"saved":true}` {
		t.Fatalf("example not shown: uid=%q res=%+v", tab.exampleUID, tab.Res)
	}
	if _, ok := tt.Find("返回"); !ok {
		t.Fatal("back button missing while viewing a saved example")
	}
	if _, ok := tt.Find("响应示例菜单"); ok {
		t.Fatal("example dropdown should be hidden while viewing a saved example")
	}

	// The back button returns straight to the unsent state and restores the dropdown.
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.exampleUID != "" || tab.exampleName != "" || tab.Res != nil {
		t.Fatalf("back button did not return to unsent state: uid=%q res=%+v", tab.exampleUID, tab.Res)
	}
	if _, ok := tt.Find("返回"); ok {
		t.Fatal("back button stayed after returning to unsent state")
	}
	if !tt.HasText("尚未发送") {
		t.Fatal("unsent empty state missing after returning")
	}

	// Even when a live response was shown before picking the example, returning lands on unsent.
	tab.Res = &result{Status: 200, StatusText: "OK", Body: liveBody, ContentType: "application/json"}
	tab.touchResp()
	tt.Frame()
	pickExample("成功")
	if _, ok := tt.Find("响应示例菜单"); ok {
		t.Fatal("example dropdown should be hidden while viewing a saved example")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.exampleUID != "" || tab.Res != nil {
		t.Fatalf("return did not land on unsent state: uid=%q res=%+v", tab.exampleUID, tab.Res)
	}
	if _, ok := tt.Find("响应示例菜单"); !ok {
		t.Fatal("example dropdown did not come back after returning to unsent state")
	}
}
