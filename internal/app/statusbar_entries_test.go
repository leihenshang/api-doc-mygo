package app

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStatusBarEntriesAndPlaceholders(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	for _, label := range []string{"请求历史", "Mock", "MCP", "Cookie", "回收站"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("status bar entry %q missing", label)
		}
	}
	if err := tt.Click("Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.cookieOpen.Get() {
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
		{"请求历史", func() bool { return a.historyOpen.Get() }, "请求历史"},
		{"回收站", func() bool { return a.trashOpen.Get() }, "回收站"},
		{"MCP", func() bool { return a.panelOpen.Get() && a.panel == "mcp" }, "MCP 服务"},
	}
	for _, tc := range cases {
		a.historyOpen.Set(false)
		a.envOpen.Set(false)
		a.trashOpen.Set(false)
		a.panelOpen.Set(false)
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

// The status bar Cookie button opens the Cookie Jar dialog even when the
// active tab already shows a response. It used to switch the response pane to
// its Cookie section instead, so clicking the button with a response on screen
// produced no dialog and the cookie manager looked missing.
func TestStatusBarCookieOpensDialogWithResponse(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	tb := a.activeTab()
	tb.Res = &result{Status: 200, Body: `{"ok":true}`, ContentType: "application/json"}
	jar := newCookieJar(false, "")
	u, err := url.Parse("http://127.0.0.1/")
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(u, []*http.Cookie{{Name: "sid", Value: "abc", Path: "/"}})
	a.cookies = jar
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	var btn ui.AccessInfo
	found := false
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && ai.Name == "Cookie" {
			btn, found = ai, true
		}
	}
	if !found {
		t.Fatal("status bar Cookie button missing")
	}
	tt.ClickAt(ui.Point{X: btn.Bounds.X + btn.Bounds.W/2, Y: btn.Bounds.Y + btn.Bounds.H/2})
	tt.Frame()
	if !a.cookieOpen.Get() {
		t.Fatalf("Cookie dialog did not open with a response on screen (RespSection=%d)", tb.RespSection)
	}
	if !tt.HasText("Cookie Jar") || !tt.HasText("sid") {
		t.Errorf("Cookie Jar dialog content missing: %q", tt.Texts())
	}
}
