package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// MCP 改写只传 params 时，URL 栏的参数也要跟着新增或减少：
// 以前 update_request 只替换参数表，存盘 URL 仍是旧 query，重新打开后看不到变化。
func TestMCPUpdateParamsSyncsURL(t *testing.T) {
	e := newMCPE2E(t)
	created := e.ok(t, "create_request", map[string]any{
		"collection": e.name, "name": "A", "method": "GET",
		"url":    "http://127.0.0.1:2027/api/users?param1=1",
		"params": []map[string]any{{"name": "param1", "value": "1", "enabled": true}},
	})
	var obj struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(created), &obj)

	e.ok(t, "update_request", map[string]any{
		"collection": e.name, "id": obj.ID,
		"params": []map[string]any{
			{"name": "param1", "value": "1", "enabled": true},
			{"name": "param2", "value": "2", "enabled": true},
		},
	})
	a := e.app
	var req *Request
	for _, r := range allRequests(a.collections[0]) {
		if r.ID == obj.ID {
			req = r
		}
	}
	if req == nil {
		t.Fatal("request not found")
	}
	if want := "http://127.0.0.1:2027/api/users?param1=1&param2=2"; req.URL != want {
		t.Errorf("MCP 加参数后 URL = %q, want %q", req.URL, want)
	}

	// 新打开标签也能直接看到更新后的 URL。
	a.openRequest(req)
	tb := a.activeTab()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if want := "http://127.0.0.1:2027/api/users?param1=1&param2=2"; tb.Req.URL != want {
		t.Errorf("打开标签后 URL = %q, want %q", tb.Req.URL, want)
	}

	// MCP 减少参数，URL 里也对应删掉。
	e.ok(t, "update_request", map[string]any{
		"collection": e.name, "id": obj.ID,
		"params": []map[string]any{{"name": "param1", "value": "1", "enabled": true}},
	})
	tb = a.activeTab()
	tt.Frame()
	if want := "http://127.0.0.1:2027/api/users?param1=1"; tb.Req.URL != want {
		t.Errorf("MCP 删参数后 URL = %q, want %q", tb.Req.URL, want)
	}
}

// 勾选/取消参数时 URL 不编码，且明文值（中文、时区 +08:00）能正确识别。
func TestToggleParamKeepsRawURL(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	r.URL = "http://127.0.0.1:2027/api/users?param1=1&name=张三&ts=2026-12-05T10:00:00+08:00"
	r.Params = []KV{
		{Name: "param1", Value: "1", Enabled: true},
		{Name: "name", Value: "张三", Enabled: true},
		{Name: "ts", Value: "2026-12-05T10:00:00+08:00", Enabled: true},
	}
	a.openRequest(r)
	tb := a.activeTab()
	tb.setSection(0)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	tb.Req.Params[0].Enabled = false
	// 1.0: touch the rows so the frame runs the AfterFrame bridge that syncs
	// the form back into the URL.
	tb.touchRows()
	tt.Frame()
	tt.Frame()
	if want := "http://127.0.0.1:2027/api/users?name=张三&ts=2026-12-05T10:00:00+08:00"; tb.Req.URL != want {
		t.Errorf("取消勾选后 URL 被改写 = %q, want %q", tb.Req.URL, want)
	}
	tb.Req.Params[0].Enabled = true
	tb.touchRows()
	tt.Frame()
	tt.Frame()
	if want := "http://127.0.0.1:2027/api/users?param1=1&name=张三&ts=2026-12-05T10:00:00+08:00"; tb.Req.URL != want {
		t.Errorf("重新勾选后 URL = %q, want %q", tb.Req.URL, want)
	}

	// 从地址栏读参数（参数表为空时）也要按字面解析，+ 不被当成空格。
	r2 := &Request{URL: "http://127.0.0.1:2027/api/users?name=张三&ts=2026-12-05T10:00:00+08:00&enc=%E5%BC%A0%E4%B8%89"}
	if err := syncURLToParams(r2); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range r2.Params {
		got[p.Name] = p.Value
	}
	if got["name"] != "张三" || got["enc"] != "张三" || got["ts"] != "2026-12-05T10:00:00+08:00" {
		t.Errorf("URL 参数识别不对：%+v", got)
	}
}

// 发送时 URL 里已有原样参数，参数表不重复追加。
func TestSendKeepsRawQueryWithoutDuplicate(t *testing.T) {
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	r := &Request{Method: "GET", URL: srv.URL + "/api/users?name=张三&ts=2026-12-05T10:00:00+08:00",
		Params: []KV{
			{Name: "name", Value: "张三", Enabled: true},
			{Name: "ts", Value: "2026-12-05T10:00:00+08:00", Enabled: true},
		}}
	if res := send(t.Context(), r, nil, srv.Client()); res.Err != nil {
		t.Fatal(res.Err)
	}
	if rawQuery != "name=张三&ts=2026-12-05T10:00:00+08:00" {
		t.Errorf("发送时 query = %q", rawQuery)
	}

	// 新增参数应追加在原有 query 后面，且不重复已存在的参数。
	rawQuery = ""
	r2 := &Request{Method: "GET", URL: srv.URL + "/api/users?ts=2026-12-05T10:00:00+08:00",
		Params: []KV{
			{Name: "ts", Value: "2026-12-05T10:00:00+08:00", Enabled: true},
			{Name: "page", Value: "2", Enabled: true},
		}}
	if res := send(t.Context(), r2, nil, srv.Client()); res.Err != nil {
		t.Fatal(res.Err)
	}
	if rawQuery != "page=2&ts=2026-12-05T10%3A00%3A00+08%3A00" {
		t.Errorf("追加参数后 query = %q", rawQuery)
	}
}

// URL 里带 {{var}}（尤其是 host 段）时：
//  1. 参数表为空时从 URL 导入参数不能被 url.Parse 的 host 校验挡住（以前表格是空的）；
//  2. 勾选/取消参数时 URL 里的 {{ 不能被编码成 %7B。
func TestURLVarHostImportsParamsAndStaysRaw(t *testing.T) {
	cases := []string{
		"https://{{host}}/api/users?page=2&tok={{token}}",
		"http://{{host}}/api/users?page=2",
		"{{host}}/api/users?page=2",
	}
	for _, u := range cases {
		a := testApp()
		r := a.collections[0].Folders[0].Requests[0]
		r.URL = u
		r.Params = nil
		a.openRequest(r)
		tb := a.activeTab()
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		tb.setSection(0)
		tt.Frame()
		if len(tb.Req.Params) == 0 {
			t.Errorf("%q：URL 的 query 没有导入参数表", u)
			continue
		}
		if strings.Contains(tb.Req.URL, "%7B") || strings.Contains(tb.Req.URL, "%7b") {
			t.Errorf("%q：打开后 URL 变量被编码 = %q", u, tb.Req.URL)
		}
		// 取消再勾选首个有名字的行：URL 必须保持原样文字，{{ 不被编码。
		for i := range tb.Req.Params {
			if tb.Req.Params[i].Name == "page" {
				tb.Req.Params[i].Enabled = false
				tb.touchRows()
				tt.Frame()
				tt.Frame()
				if strings.Contains(tb.Req.URL, "page=2") {
					t.Errorf("%q：取消勾选后 URL 仍有 page = %q", u, tb.Req.URL)
				}
				tb.Req.Params[i].Enabled = true
				tb.touchRows()
				tt.Frame()
				tt.Frame()
				break
			}
		}
		if strings.Contains(tb.Req.URL, "%7B") || strings.Contains(tb.Req.URL, "%7b") {
			t.Errorf("%q：勾选/取消后 URL 变量被编码 = %q", u, tb.Req.URL)
		}
		if !strings.Contains(tb.Req.URL, "{{") {
			t.Errorf("%q：URL 里的变量丢了 = %q", u, tb.Req.URL)
		}
	}
}

// MCP 只写 url（query 在 URL 里）时，参数表也要有这些参数。
func TestMCPUpdateURLQuerySyncsParams(t *testing.T) {
	e := newMCPE2E(t)
	created := e.ok(t, "create_request", map[string]any{
		"collection": e.name, "name": "A", "method": "GET",
		"url":    "https://{{host}}/api/users?page=1",
		"params": []map[string]any{{"name": "page", "value": "1", "enabled": true}},
	})
	var obj struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(created), &obj)

	e.ok(t, "update_request", map[string]any{
		"collection": e.name, "id": obj.ID,
		"url": "https://{{host}}/api/users?page=1&newp=2",
	})
	a := e.app
	var req *Request
	for _, r := range allRequests(a.collections[0]) {
		if r.ID == obj.ID {
			req = r
		}
	}
	if req == nil {
		t.Fatal("request not found")
	}
	byName := map[string]string{}
	for _, p := range req.Params {
		byName[p.Name] = p.Value
	}
	if byName["page"] != "1" || byName["newp"] != "2" {
		t.Errorf("MCP 写 URL 后参数表未同步：%+v", req.Params)
	}
	if strings.Contains(req.URL, "%7B") {
		t.Errorf("MCP 写 URL 后变量被编码：%q", req.URL)
	}
}
