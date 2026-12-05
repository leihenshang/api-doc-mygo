package app

// 参数表单与 URL 的联动：参数表是主输入口，改动要自动写回地址栏；
// 反向（改地址）不自动冲掉参数表，仍由「URL → 参数」显式触发。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func urlSyncApp(t *testing.T, rawURL string, params []KV) (*app, *ui.Tester) {
	t.Helper()
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	r.URL = rawURL
	r.Params = params
	a.openRequest(r)
	if tb := a.activeTab(); tb != nil {
		tb.Section = 0
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

func TestParamFormWritesURL(t *testing.T) {
	a, tt := urlSyncApp(t, "http://127.0.0.1:2027/api/users", nil)

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("添加一行：%v", err)
	}
	tt.Frame()
	if err := tt.Click("query 名称 1"); err != nil {
		t.Fatalf("点名称：%v", err)
	}
	tt.Type("page")
	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("点值：%v", err)
	}
	tt.Type("2")
	tt.Frame()

	tb := a.activeTab()
	if got := tb.Req.URL; got != "http://127.0.0.1:2027/api/users?page=2" {
		t.Fatalf("输入参数后 URL = %q，应自动带上 ?page=2", got)
	}

	// 停用该行后，URL 里不该再出现它。
	tb.Req.Params[0].Enabled = false
	tt.Frame()
	tt.Frame()
	if got := tb.Req.URL; strings.Contains(got, "page=2") {
		t.Errorf("停用参数后 URL 仍有它：%q", got)
	}

	// 再启用并改值，地址跟着变。
	tb.Req.Params[0].Enabled = true
	tb.Req.Params[0].Value = "3"
	tt.Frame()
	tt.Frame()
	if got := tb.Req.URL; !strings.Contains(got, "page=3") {
		t.Errorf("改值后 URL = %q，应变成 page=3", got)
	}
}

// TestURLImportDoesNotGetOverwritten 保证「URL → 参数」不会被自动同步立刻反写回去。
func TestURLImportDoesNotGetOverwritten(t *testing.T) {
	a, tt := urlSyncApp(t, "http://127.0.0.1:2027/api/users?page=7&size=20", nil)
	if err := tt.Click("从 URL 同步参数"); err != nil {
		t.Fatalf("URL → 参数：%v", err)
	}
	tt.Frame()
	tb := a.activeTab()
	if len(tb.Req.Params) != 2 {
		t.Fatalf("导入后参数 %d 行，应为 2：%+v", len(tb.Req.Params), tb.Req.Params)
	}
	if got := tb.Req.URL; got != "http://127.0.0.1:2027/api/users?page=7&size=20" {
		t.Errorf("导入参数把 URL 改成了 %q", got)
	}
}

// TestTypingURLKeepsParams 反向：只改地址不该清空参数表。
func TestTypingURLKeepsParams(t *testing.T) {
	a, tt := urlSyncApp(t, "http://127.0.0.1:2027/api/users?page=2", []KV{
		{Name: "page", Value: "2", Enabled: true, Description: "页码"},
	})
	// 真的往地址栏里打字：可访问名是「请求地址」。
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("点地址栏：%v", err)
	}
	tt.Type("http://127.0.0.1:2027/api/v2/users?page=2&size=50")
	tt.Frame()
	tt.Frame()
	tb := a.activeTab()
	if len(tb.Req.Params) != 1 || tb.Req.Params[0].Description != "页码" {
		t.Fatalf("改地址后参数表被冲掉：%+v", tb.Req.Params)
	}
	if got := tb.Req.URL; !strings.Contains(got, "/api/v2/users") || !strings.Contains(got, "size=50") {
		t.Errorf("地址栏输入被参数表改写：%q", got)
	}
}
