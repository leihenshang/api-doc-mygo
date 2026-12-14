package app

// Regression tests for the mock review:
// doc/api-doc-mygo优化记录/代码审核/20261214/Mock服务代码审查.md.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
