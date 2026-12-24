package app

// Regression tests for the mock review:
// doc/api-doc-mygo优化记录/代码审核/20261214/Mock服务代码审查.md.

import (
	"bytes"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func mockServe(t *testing.T, m *mockServer, method, path string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	m.serve(rec, req)
	return rec
}

// S1: a rule on a built-in path must win — that is what the panel promises.
func TestMockRuleOverridesBuiltinPath(t *testing.T) {
	m := newMockServer(":0")
	m.setRoutes([]mockRoute{{
		Path: "/api/users", Method: "GET", Name: "覆盖",
		Rule: &mockRule{Status: 418, Body: "tea"},
	}})
	rec := mockServe(t, m, http.MethodGet, "/api/users", nil)
	if rec.Code != 418 {
		t.Errorf("状态码 = %d，规则应生效为 418", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "tea") {
		t.Errorf("响应体 = %q，应是规则里的内容", rec.Body.String())
	}
}

// The server's own endpoints stay reserved.
func TestMockIntrospectionPathsAreNotOverridable(t *testing.T) {
	m := newMockServer(":0")
	m.setRoutes([]mockRoute{{
		Path: "/__mock/routes", Method: "GET", Name: "x",
		Rule: &mockRule{Status: 418, Body: "hijacked"},
	}})
	rec := mockServe(t, m, http.MethodGet, "/__mock/routes", nil)
	if rec.Code == 418 {
		t.Error("内置路由列表不该被规则覆盖")
	}
}

// M6: a path parameter route matches any single segment.
func TestMockRoutePathParameter(t *testing.T) {
	m := newMockServer(":0")
	m.setRoutes([]mockRoute{{
		Path: "/api/things/{id}", Method: "GET", Name: "详情",
		Rule: &mockRule{Status: 200, Body: "one"},
	}})
	for _, p := range []string{"/api/things/1", "/api/things/abc"} {
		if rec := mockServe(t, m, http.MethodGet, p, nil); !strings.Contains(rec.Body.String(), "one") {
			t.Errorf("%s 没命中路径参数规则：%d %q", p, rec.Code, rec.Body.String())
		}
	}
	// Segment count must still match.
	if rec := mockServe(t, m, http.MethodGet, "/api/things/1/extra", nil); strings.Contains(rec.Body.String(), "one") {
		t.Error("段数不同不该命中")
	}
}

// S3: a URL with no path is not a route.
func TestMockPathRejectsEmpty(t *testing.T) {
	for _, in := range []string{"", "   ", "{{host}}{{path}}"} {
		if got := mockPath(in); got != "" {
			t.Errorf("mockPath(%q) = %q，应为空（不注册路由）", in, got)
		}
	}
	// A real path after a variable host is still a path.
	for in, want := range map[string]string{
		"{{host}}/api/users":       "/api/users",
		"https://a.test/api/users": "/api/users",
	} {
		if got := mockPath(in); got != want {
			t.Errorf("mockPath(%q) = %q，应为 %q", in, got, want)
		}
	}
}

// M1: Set-Cookie reaches the response; mocking a login needs it.
func TestMockRuleCanSetCookie(t *testing.T) {
	m := newMockServer(":0")
	m.setRoutes([]mockRoute{{
		Path: "/login", Method: "POST", Name: "登录",
		Rule: &mockRule{Status: 200, Body: `{"ok":true}`, Headers: []KV{
			{Name: "Set-Cookie", Value: "sid=1; Path=/", Enabled: true},
		}},
	}})
	rec := mockServe(t, m, http.MethodPost, "/login", nil)
	if got := rec.Header().Get("Set-Cookie"); !strings.Contains(got, "sid=1") {
		t.Errorf("Set-Cookie 没有下发：%q", rec.Header())
	}
}

// M2: a rule that only changes the status keeps the body from the next source.
func TestMockStatusOnlyRuleKeepsBody(t *testing.T) {
	m := newMockServer(":0")
	m.setRoutes([]mockRoute{{
		Path: "/x", Method: "GET", Name: "只改状态",
		Rule:    &mockRule{Status: 500},
		Example: &responseExample{Status: 200, Body: `{"kept":true}`, ContentType: "application/json"},
	}})
	rec := mockServe(t, m, http.MethodGet, "/x", nil)
	if rec.Code != 500 {
		t.Errorf("状态码 = %d，应为 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "kept") {
		t.Errorf("响应体 = %q，应沿用示例而不是空", rec.Body.String())
	}
}

// M5: the server clamps a hand-edited delay. The clamp value is asserted
// directly; sleeping 60s to observe it would make the suite unusable.
func TestMockDelayIsClamped(t *testing.T) {
	if mockMaxDelayMs != 60000 {
		t.Fatalf("上限常量 = %d，应与界面一致（60000）", mockMaxDelayMs)
	}
	// The route's own value is untouched; the server derives a capped one.
	route := mockRoute{Path: "/x", Method: "GET", Rule: &mockRule{DelayMs: mockMaxDelayMs * 1000}}
	if got := mockDelay(route.Rule); got != mockMaxDelayMs {
		t.Errorf("夹取后 = %d，应为 %d", got, mockMaxDelayMs)
	}
	if got := mockDelay(&mockRule{DelayMs: 250}); got != 250 {
		t.Errorf("范围内的值被改动：%d", got)
	}
	if got := mockDelay(nil); got != 0 {
		t.Errorf("无规则时 = %d，应为 0", got)
	}
}

// M4: echo masks credentials.
func TestMockEchoMasksCredentials(t *testing.T) {
	m := newMockServer(":0")
	h := http.Header{}
	h.Set("Authorization", "Bearer super-secret-token")
	h.Set("X-Trace", "abc")
	rec := mockServe(t, m, http.MethodPost, "/echo", h)

	var body struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if strings.Contains(rec.Body.String(), "super-secret-token") {
		t.Error("Authorization 令牌被原样回显")
	}
	if body.Headers["X-Trace"] != "abc" {
		t.Errorf("普通头被误伤：%q", body.Headers["X-Trace"])
	}
}

// M3: the users endpoint honours page and size.
func TestMockUsersPaging(t *testing.T) {
	m := newMockServer(":0")
	rec := mockServe(t, m, http.MethodGet, "/api/users?page=1&size=1", nil)
	var body struct {
		Data struct {
			Total int              `json:"total"`
			Page  int              `json:"page"`
			Size  int              `json:"size"`
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if body.Data.Size != 1 {
		t.Errorf("size = %d，参数应被采纳", body.Data.Size)
	}
	if len(body.Data.Items) != 1 {
		t.Errorf("items = %d 条，size=1 时只应返回 1 条", len(body.Data.Items))
	}
	if body.Data.Total < 2 {
		t.Errorf("total = %d，应是全部用户数而不是本页条数", body.Data.Total)
	}
}

// P2: a non-numeric example is not silently turned into 0.
func TestFieldsSampleKeepsBadNumbers(t *testing.T) {
	out := fieldsSample([]Field{
		{Name: "n", Type: "number", Example: "abc"},
		{Name: "ok", Type: "number", Example: "42"},
		{Name: "b", Type: "boolean", Example: "yes"},
	})
	if out["n"] != "abc" {
		t.Errorf("无法解析的示例 = %v，应保留原文而不是 0", out["n"])
	}
	if out["ok"] != float64(42) {
		t.Errorf("合法数字 = %v", out["ok"])
	}
	if out["b"] != true {
		t.Errorf("yes 应解析为 true，实际 %v", out["b"])
	}
}

// O1: the selection key cannot collide between path and method.
func TestMockSelKeyHasSeparator(t *testing.T) {
	if mockSelKey("/xGET", "") == mockSelKey("/x", "GET") {
		t.Error("路径 /xGET 与 /x+GET 的键相同")
	}
}

// 面板在服务启动、停止、启动失败后都要重建：否则按钮和徽标停在旧状态，
// 再点一次会悄悄做相反的事。
func TestMockPanelRefreshesOnToggle(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	busy := ln.Addr().String()
	defer ln.Close()

	a, tt, _ := mockSettingsApp(t)
	a.prefs.MockAddr = busy
	a.prefs.MockEnabled = false
	a.mockPanelOpen.Set(true)
	tt.Frame()
	if err := tt.Click("启动 Mock 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("启动错误：") {
		t.Errorf("启动失败后面板没有显示错误：%q", tt.Texts())
	}
	if !tt.HasText("启动 Mock 服务") {
		t.Error("启动失败后按钮不应变成停止")
	}
	_ = ln.Close()
	if err := tt.Click("启动 Mock 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	defer func() {
		if a.mockOn {
			a.toggleMock()
		}
	}()
	if !a.mockOn || !tt.HasText("停止 Mock 服务") || !tt.HasText("运行中") {
		t.Errorf("启动后面板没有刷新：on=%v texts=%q", a.mockOn, tt.Texts())
	}
	if err := tt.Click("停止 Mock 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mockOn || !tt.HasText("启动 Mock 服务") || !tt.HasText("已停止") {
		t.Errorf("停止后面板没有刷新：on=%v texts=%q", a.mockOn, tt.Texts())
	}
}

// 编辑规则时保留 YAML 里手写的响应头（如 Set-Cookie）。
func TestMockRuleEditKeepsHeaders(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "登录"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	req := findRequest(c, "登录.yml")
	req.Method, req.URL = "POST", "http://example.test/login"
	req.Mock = &mockRule{Status: 200, Headers: []KV{{Name: "Set-Cookie", Value: "sid=1; Path=/", Enabled: true}}}
	if err := saveRequest(c, req); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.openMockSettings(c)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("Mock 路由 POST /login"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInput(t, tt, "Mock 状态码")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("202")
	tt.Frame()
	if err := tt.Click("保存规则"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got := findRequest(reloaded, "登录.yml")
	if got == nil || got.Mock == nil || got.Mock.Status != 202 {
		t.Fatalf("规则没有保存：%+v", got)
	}
	if len(got.Mock.Headers) != 1 || got.Mock.Headers[0].Name != "Set-Cookie" {
		t.Errorf("编辑规则丢了响应头：%+v", got.Mock.Headers)
	}
}

// 规则的响应体和字段表都要给出 JSON 内容类型，且不能重复写状态。
func TestMockRuleJSONContentType(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	m.setRoutes([]mockRoute{
		{Method: "GET", Path: "/body", Name: "body", Rule: &mockRule{Status: 201, Body: `{"ok":true}`}},
		{Method: "GET", Path: "/fields", Name: "fields", Rule: &mockRule{Status: 202},
			Fields: []Field{{Name: "id", Type: "string", Example: "x"}}},
	})
	var logs bytes.Buffer
	srv := httptest.NewUnstartedServer(m.server.Handler)
	srv.Config.ErrorLog = log.New(&logs, "", 0)
	srv.Start()
	defer srv.Close()
	for _, p := range []string{"/body", "/fields"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s 内容类型 = %q，应为 application/json", p, ct)
		}
	}
	if strings.Contains(logs.String(), "superfluous response.WriteHeader") {
		t.Errorf("重复写状态：%s", strings.TrimSpace(logs.String()))
	}
}

// 保存规则后路由预览立即反映新来源与状态码。
func TestMockSaveRefreshesPreview(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "单个请求"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(c, "单个请求.yml")
	r.Method, r.URL = "GET", "http://example.test/one"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.setActiveCollection(0)
	a.openOverview()
	a.openMockSettings(c)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("Mock 路由 GET /one"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInput(t, tt, "Mock 状态码")
	tt.Type("418")
	tt.Frame()
	if err := tt.Click("保存规则"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("请求规则") || !tt.HasText("418") {
		t.Errorf("保存后路由预览未刷新：%q", tt.Texts())
	}
}

// 设置页的 Mock 开关在保存时立即启停服务。
func TestSettingsMockSwitchAppliesOnSave(t *testing.T) {
	quietThemeSource(t)
	a := testApp()
	a.prefs.MockAddr = "127.0.0.1:0"
	a.prefs.MockEnabled = false
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	defer func() {
		if a.mockOn {
			a.toggleMock()
		}
	}()
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.prefs.MockEnabled || !a.mockOn {
		t.Errorf("打开开关并保存后服务未启动：prefs=%v mockOn=%v", a.prefs.MockEnabled, a.mockOn)
	}
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.MockEnabled || a.mockOn {
		t.Errorf("关闭开关并保存后服务仍在运行：prefs=%v mockOn=%v", a.prefs.MockEnabled, a.mockOn)
	}
}

// 固定路径优先于路径参数，与声明顺序无关。
func TestMockExactRouteBeatsPathParameter(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	m.setRoutes([]mockRoute{
		{Method: "GET", Path: "/api/items/{id}", Name: "param", Rule: &mockRule{Status: 200, Body: `{"by":"param"}`}},
		{Method: "GET", Path: "/api/items/42", Name: "exact", Rule: &mockRule{Status: 200, Body: `{"by":"exact"}`}},
	})
	if got := mockServe(t, m, "GET", "/api/items/42", nil).Body.String(); !strings.Contains(got, `"exact"`) {
		t.Errorf("精确路由被路径参数遮住：%s", got)
	}
	if got := mockServe(t, m, "GET", "/api/items/99", nil).Body.String(); !strings.Contains(got, `"param"`) {
		t.Errorf("其它 id 应命中路径参数：%s", got)
	}
}

// 响应头遵守 enabled 开关。
func TestMockHeadersRespectEnabled(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	m.setRoutes([]mockRoute{
		{Method: "GET", Path: "/rule", Name: "rule", Rule: &mockRule{Status: 200, Body: `{}`, Headers: []KV{
			{Name: "X-Off", Value: "1", Enabled: false},
			{Name: "X-On", Value: "1", Enabled: true},
		}}},
		{Method: "GET", Path: "/example", Name: "example", Example: &responseExample{Status: 200, Body: `{}`, Headers: []KV{
			{Name: "X-ExOff", Value: "1", Enabled: false},
			{Name: "X-ExOn", Value: "1", Enabled: true},
		}}},
	})
	rec := mockServe(t, m, "GET", "/rule", nil)
	if rec.Header().Get("X-Off") != "" || rec.Header().Get("X-On") != "1" {
		t.Errorf("规则响应头没按 enabled 过滤：%v", rec.Header())
	}
	rec = mockServe(t, m, "GET", "/example", nil)
	if rec.Header().Get("X-ExOff") != "" || rec.Header().Get("X-ExOn") != "1" {
		t.Errorf("示例响应头没按 enabled 过滤：%v", rec.Header())
	}
}
