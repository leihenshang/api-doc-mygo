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
		tb.setSection(0)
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
	// 1.0: writing the row past the view's back changes no signal, and the
	// frame after the change only runs the AfterFrame bridge when it is dirty.
	tb.touchRows()
	tt.Frame()
	tt.Frame()
	if got := tb.Req.URL; strings.Contains(got, "page=2") {
		t.Errorf("停用参数后 URL 仍有它：%q", got)
	}

	// 再启用并改值，地址跟着变。
	tb.Req.Params[0].Enabled = true
	tb.Req.Params[0].Value = "3"
	tb.touchRows()
	tt.Frame()
	tt.Frame()
	if got := tb.Req.URL; !strings.Contains(got, "page=3") {
		t.Errorf("改值后 URL = %q，应变成 page=3", got)
	}
}

// TestTypingURLUpdatesParams 反向也自动：在地址栏里改 query，参数表跟着变，
// 且按名字保留原来的说明文字。
func TestTypingURLUpdatesParams(t *testing.T) {
	a, tt := urlSyncApp(t, "http://127.0.0.1:2027/api/users?page=2", []KV{
		{Name: "page", Value: "2", Enabled: true, Description: "页码"},
	})
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("点地址栏：%v", err)
	}
	// Type 是「插入到光标处」，所以先全选再输入，等价于把旧地址整段替换。
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("http://127.0.0.1:2027/api/users?page=3&size=50")
	tt.Frame()

	tb := a.activeTab()
	if got := tb.Req.URL; !strings.Contains(got, "page=3") || !strings.Contains(got, "size=50") {
		t.Fatalf("地址栏输入没生效：%q", got)
	}
	if len(tb.Req.Params) != 2 {
		t.Fatalf("参数表应变成 2 行，实际 %d：%+v", len(tb.Req.Params), tb.Req.Params)
	}
	byName := map[string]KV{}
	for _, p := range tb.Req.Params {
		byName[p.Name] = p
	}
	if p, ok := byName["page"]; !ok || p.Value != "3" {
		t.Errorf("page 行没跟着变成 3：%+v", byName)
	} else if p.Description != "页码" {
		t.Errorf("page 的说明被 URL 同步冲掉：%q", p.Description)
	}
	if p, ok := byName["size"]; !ok || p.Value != "50" {
		t.Errorf("新增的 size 行不对：%+v", byName)
	}
	// 关键：URL 不能被参数表再写回去（那样会把用户刚输入的格式改掉）。
	if got := tb.Req.URL; got != "http://127.0.0.1:2027/api/users?page=3&size=50" {
		t.Errorf("URL 被反写：%q", got)
	}
}

// TestTypingPathKeepsSeparateParams 文件里的参数表与 URL 是分开保存的：
// 地址栏本来没有 query 时，改路径不能清空参数表。
func TestTypingPathKeepsSeparateParams(t *testing.T) {
	a, tt := urlSyncApp(t, "http://127.0.0.1:2027/api/users", []KV{
		{Name: "page", Value: "2", Enabled: true, Description: "页码"},
	})
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("点地址栏：%v", err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("http://127.0.0.1:2027/api/v2/users")
	tt.Frame()

	tb := a.activeTab()
	if len(tb.Req.Params) != 1 || tb.Req.Params[0].Name != "page" {
		t.Fatalf("改路径把参数表动了：%+v", tb.Req.Params)
	}
	if got := tb.Req.URL; !strings.Contains(got, "/api/v2/users") {
		t.Errorf("路径没改成功：%q", got)
	}
}

// TestOpeningURLWithQueryFillsParams 打开一个 URL 带 query、参数表为空的请求时，
// 首帧把 query 导入参数表 —— 否则之后加参数会把原有 query 冲掉。
// 地址栏是纯文本：'+' 按字面保留（时区 +08:00、base64 之类的值），
// 只有 %XX 才做解码。
func TestOpeningURLWithQueryFillsParams(t *testing.T) {
	a, _ := urlSyncApp(t, "http://127.0.0.1:2027/api/users?page=7&q=a+b", nil)
	tb := a.activeTab()
	if len(tb.Req.Params) != 2 {
		t.Fatalf("应导入 2 个参数，实际 %+v", tb.Req.Params)
	}
	for _, p := range tb.Req.Params {
		if p.Name == "q" && p.Value != "a+b" {
			t.Errorf("query 解析不对：%q", p.Value)
		}
	}
}
