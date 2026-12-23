package app

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func testApp() *app {
	return newApp([]*collection{demoCollection()})
}

// The view runs without a window: a tester clicks and types as a user would.
func TestViewOpenRequestAndSend(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Trace", "test")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok", "id": 7})
	}))
	defer srv.Close()

	a := testApp()
	r := a.collections[0].Folders[0].Requests[0] // 用户列表，带一条断言
	r.URL = srv.URL + "/api/users?page=1"
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("用户列表") {
		t.Fatalf("tree/tab should show the request, texts %q", tt.Texts())
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	tab := a.activeTab()
	if tab == nil || tab.Res == nil {
		t.Fatalf("no result after send: %+v", tab)
	}
	if tab.Res.Err != nil {
		t.Fatalf("send failed: %v", tab.Res.Err)
	}
	if tab.Res.Status != 200 || tab.Res.Passed != 1 {
		t.Errorf("status %d, passed %d, want 200/1", tab.Res.Status, tab.Res.Passed)
	}
	if !tt.HasText("200 OK") {
		t.Errorf("response status not shown: %q", tt.Texts())
	}
	if len(a.history) != 1 {
		t.Errorf("history %d, want 1", len(a.history))
	}
	// The guide's diagnostics stay clean after the main view's first frames
	// and an interaction (see assertTesterClean in skill_audit_test.go).
	assertTesterClean(t, tt)
}

func TestSendRejectsEmptyAndMissingVars(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)

	tab := a.activeTab()
	tab.Req.URL = ""
	a.send()
	if tab.Res == nil || tab.Res.Err == nil || !strings.Contains(tab.Res.Err.Error(), "地址不能为空") {
		t.Fatalf("empty URL should be rejected, got %+v", tab.Res)
	}
	a.setStatus("旧状态", false)
	a.send()
	if a.statusErr || a.status != "旧状态" {
		t.Errorf("request failure leaked into the status bar: status=%q err=%v", a.status, a.statusErr)
	}

	tab.Req.URL = "http://127.0.0.1:2027/{{missingVar}}"
	a.send()
	if tab.Res == nil || tab.Res.Err == nil || !strings.Contains(tab.Res.Err.Error(), "missingVar") {
		t.Fatalf("missing variable should name itself, got %+v", tab.Res)
	}
}

func TestResolveEnvAndRequestVars(t *testing.T) {
	env := &environment{Name: "dev", Vars: []KV{{Name: "host", Value: "http://example.com", Enabled: true}, {Name: "token", Value: "abc", Enabled: true}}}
	got, missing := resolve("{{host}}/x?t={{ token }}", env, nil)
	if got != "http://example.com/x?t=abc" || len(missing) != 0 {
		t.Errorf("resolve = %q, missing %v", got, missing)
	}
	// Request-level vars win over the environment.
	got, _ = resolve("{{token}}", env, []KV{{Name: "token", Value: "req", Enabled: true}})
	if got != "req" {
		t.Errorf("request var should win, got %q", got)
	}
	got, missing = resolve("{{nope}}", env, nil)
	if got != "{{nope}}" || len(missing) != 1 || missing[0] != "nope" {
		t.Errorf("missing var = %q, %v", got, missing)
	}
}

func TestAuthAndJSONBody(t *testing.T) {
	var seen authSeen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.method = r.Method
		seen.auth = r.Header.Get("Authorization")
		seen.xKey = r.Header.Get("X-API-Key")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		seen.body = body
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	env := &environment{Name: "dev", Vars: []KV{{Name: "token", Value: "s3cret", Enabled: true}}}
	r := &Request{
		Method: "POST", URL: srv.URL + "/echo", BodyType: "json",
		BodyRaw: `{"name":"{{who}}"}`, AuthType: "apikey", AuthKey: "X-API-Key", AuthValue: "{{token}}",
		Vars: []KV{{Name: "who", Value: "小明", Enabled: true}}, TimeoutSec: 5,
	}
	res := send(t.Context(), r, env, nil)
	if res.Err != nil || res.Status != 200 {
		t.Fatalf("status %d err %v", res.Status, res.Err)
	}
	if seen.auth != "" || seen.xKey != "s3cret" {
		t.Errorf("auth header %q, apikey %q", seen.auth, seen.xKey)
	}
	if seen.body["name"] != "小明" {
		t.Errorf("body %v", seen.body)
	}

	r.BodyRaw = `{bad json`
	res = send(t.Context(), r, env, nil)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "JSON") {
		t.Errorf("invalid JSON should be rejected, got %+v", res)
	}
}

type authSeen struct {
	method string
	auth   string
	xKey   string
	body   map[string]any
}

func TestTimeoutError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	r := &Request{Method: "GET", URL: srv.URL + "/slow", TimeoutSec: 1, BodyType: "none", AuthType: "none"}
	// A server that never answers: use a client with a custom transport that
	// waits beyond the request's one-second deadline.
	cli := &http.Client{Transport: slowTransport{}}
	res := send(t.Context(), r, nil, cli)
	if res.Err == nil {
		t.Fatal("expected timeout error")
	}
	if res.Duration <= 0 {
		t.Error("duration should be recorded")
	}
}

type slowTransport struct{}

func (slowTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestAssertions(t *testing.T) {
	res := &result{Status: 200, Body: `{"code":0,"token":"abc"}`}
	evaluateAssertions(res, []Assertion{
		{Name: "status", Expr: "response.status === 200"},
		{Name: "token", Expr: `response.json.token != ""`},
		{Name: "body", Expr: `response.body contains "abc"`},
		{Name: "fail", Expr: "response.status === 404"},
	})
	if res.Passed != 3 || res.Failed != 1 {
		t.Errorf("passed %d failed %d, want 3/1; failures %v", res.Passed, res.Failed, res.Failures)
	}
}

func TestCollectionLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "info:\n  name: 测试集合\nopencollection: 1.0.0\n")
	write("folder.yml", "info:\n  name: 根目录\n")
	write("用户/folder.yml", "info:\n  name: 用户\n  type: folder\n  seq: 1\n")
	write("用户/列表.yml", `info:
  name: 用户列表
  type: http
  seq: 1
http:
  method: GET
  url: '{{host}}/api/users'
  params:
    - name: page
      value: "1"
      enabled: true
  headers:
    - name: Accept
      value: application/json
      enabled: true
  body:
    type: none
assert:
  - name: 200
    expr: response.status === 200
`)
	write("environments/dev.yml", `info:
  name: dev
vars:
  - name: host
    value: http://127.0.0.1:2027
    enabled: true
`)
	write("environments/dev.secrets.yml", "secrets:\n  token: secret-value\n")

	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "测试集合" || len(c.EnvOrder) != 1 {
		t.Fatalf("name %q envs %v", c.Name, c.EnvOrder)
	}
	if len(c.Folders) != 1 || len(c.Folders[0].Requests) != 1 {
		t.Fatalf("folders %+v", c.Folders)
	}
	r := c.Folders[0].Requests[0]
	if r.Name != "用户列表" || r.URL != "{{host}}/api/users" || len(r.Assertions) != 1 {
		t.Errorf("request %+v", r)
	}
	if v, ok := c.Envs["dev"].Value("token"); !ok || v != "secret-value" {
		t.Errorf("secret value %q %v", v, ok)
	}

	r.Name = "改名"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c2, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Folders[0].Requests[0].Name != "改名" {
		t.Errorf("save did not round-trip: %+v", c2.Folders[0].Requests[0])
	}
}

func TestMockServerRoutes(t *testing.T) {
	m := newMockServer("127.0.0.1:0")
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	// A second server on an ephemeral port exercises the handlers directly,
	// without binding the checklist's fixed 2027 port in tests.
	srv := httptest.NewServer(m.server.Handler)
	defer srv.Close()

	get := func(path string) (int, string) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if status, body := get("/__mock/routes"); status != 200 || !strings.Contains(body, "/echo") {
		t.Errorf("routes: %d %s", status, body)
	}
	if status, body := get("/api/users"); status != 200 || !strings.Contains(body, "Alice") {
		t.Errorf("users: %d %s", status, body)
	}
	if status, _ := get("/missing"); status != 404 {
		t.Errorf("missing: %d", status)
	}
}

// Empty states must keep a way out. These three dialogs used to return before
// drawing their footer when the demo collection has no directory or no request
// is open, so the accessibility tree had no button at all and the only exit was
// Escape or clicking the backdrop.
func TestEmptyDialogsKeepCloseButton(t *testing.T) {
	cases := []struct {
		name string
		open func(a *app)
	}{
		{"同步", func(a *app) { a.syncOpen.Set(true) }},
		{"回收站", func(a *app) { a.trashOpen.Set(true) }},
		{"接口文档", func(a *app) { a.docGenOpen.Set(true) }},
	}
	for _, c := range cases {
		a := testApp()
		c.open(a)
		tt := ui.NewTester(a.view, 1180, 800)
		tt.Frame()
		found := false
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleButton && strings.Contains(ai.Name, "关闭") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s 的空态没有关闭按钮：%q", c.name, tt.Texts())
		}
	}
}

func TestViewOpensDialogsAndTabs(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	closeDialogs := func() {
		a.envOpen.Set(false)
		a.historyOpen.Set(false)
		a.shortcutsOpen.Set(false)
		tt.Frame()
	}
	// The three-dot menu is gone; the command palette is the one list of
	// commands now, so the same dialogs open through it: type the command's
	// name and press Enter, as a user does.
	openMore := func(item string) {
		t.Helper()
		a.paletteOpen.Set(true)
		a.paletteQuery = item
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
	}

	// The environment chip opens its dropdown; the dialog is one item down.
	closeDialogs()
	if err := tt.Click("环境设置"); err != nil {
		t.Fatalf("click env chip: %v", err)
	}
	if err := chooseMenuItem(tt, "管理环境…"); err != nil {
		t.Fatalf("choose env dialog: %v", err)
	}
	if !tt.HasText("环境变量") {
		t.Errorf("env dialog missing: %q", tt.Texts())
	}

	closeDialogs()
	openMore("请求历史")
	if !tt.HasText("请求历史") {
		t.Errorf("history dialog missing: %q", tt.Texts())
	}

	// The folder button goes straight to the system picker: no dialog in
	// between, and cancelling leaves the collections untouched.
	closeDialogs()
	orig := pickDirectory
	pickDirectory = func(*mygo.Window, string) ([]string, error) { return nil, nil }
	if err := tt.Click("打开集合目录"); err != nil {
		t.Fatalf("click folder button: %v", err)
	}
	tt.Frame()
	pickDirectory = orig
	if len(a.collections) != 1 {
		t.Errorf("cancelled picker added a collection: %d", len(a.collections))
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "集合目录"); ok {
		t.Errorf("a directory dialog still opens: %q", tt.Texts())
	}

	closeDialogs()
	openMore("快捷键")
	if !tt.HasText("快捷键") {
		t.Errorf("shortcuts dialog missing: %q", tt.Texts())
	}

	if len(a.tabs) != 1 {
		t.Errorf("tabs %d", len(a.tabs))
	}
	a.shortcutsOpen.Set(false)
	tt.Frame()
	if err := tt.Click("关闭 临时请求"); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 0 {
		t.Errorf("tabs after close %d", len(a.tabs))
	}
}

// TestMockEndToEnd sends through the in-process mock server with the same
// environment variables the demo collection uses, covering the whole path:
// tree -> draft -> {{var}} substitution -> real HTTP -> response + assertions.
func TestMockEndToEnd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := newMockServer(ln.Addr().String())
	go func() { _ = m.server.Serve(ln) }()
	defer m.Close()

	a := testApp()
	a.collections[0].Envs["dev"].Set("host", "http://"+ln.Addr().String())
	a.openRequest(a.collections[0].Folders[0].Requests[0]) // 用户列表
	// page=1: the mock now honours size, and with two users page 2 would be
	// empty — the point of this test is the end-to-end wiring, not paging.
	a.activeTab().Req.URL = "{{host}}/api/users?page=1&size=5"
	a.send()

	tab := a.activeTab()
	if tab.Res == nil || tab.Res.Err != nil {
		t.Fatalf("mock send failed: %+v", tab.Res)
	}
	if tab.Res.Status != 200 || tab.Res.Passed != 1 {
		t.Errorf("status %d passed %d", tab.Res.Status, tab.Res.Passed)
	}
	if !strings.Contains(tab.Res.Body, "Alice") || !strings.Contains(tab.Res.URL, "page=1") {
		t.Errorf("body %q url %q", tab.Res.Body, tab.Res.URL)
	}
	if len(tab.Res.Headers) == 0 {
		t.Error("response headers should be captured")
	}

	// The create request exercises JSON body + apikey-free bearer auth.
	create := a.collections[0].Folders[0].Requests[1]
	a.openRequest(create)
	a.activeTab().Req.URL = "{{host}}/api/users"
	a.send()
	created := a.activeTab().Res
	if created == nil || created.Err != nil || created.Status != 201 {
		t.Fatalf("create failed: %+v", created)
	}
	if created.Passed != 2 {
		t.Errorf("create assertions passed %d, want 2", created.Passed)
	}
	if len(a.history) != 2 {
		t.Errorf("history %d, want 2", len(a.history))
	}
}

func TestViewSectionsAndEnvEdit(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[1]) // 创建用户，body + auth + asserts
	tt := ui.NewTester(a.view, 1120, 760)

	for _, section := range []string{"请求体", "请求头部", "认证", "断言", "文档"} {
		if err := tt.Click(section); err != nil {
			t.Fatalf("click section %s: %v", section, err)
		}
	}
	if a.activeTab().Section != 8 {
		t.Errorf("section %d, want 8 (文档)", a.activeTab().Section)
	}

	if err := tt.Click("环境设置"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, "管理环境…"); err != nil {
		t.Fatal(err)
	}
	// The table edits in place: "添加变量" appends a blank row, and its name and
	// value cells take the typing. There is no separate name/value pair of
	// fields any more.
	if err := tt.Click("添加变量"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("环境变量名 3"); err != nil {
		t.Fatal(err)
	}
	tt.Type("baseUrl")
	if err := tt.Click("环境变量值 3"); err != nil {
		t.Fatal(err)
	}
	tt.Type("http://localhost")
	if v, ok := a.currentEnv().Value("baseUrl"); !ok || v != "http://localhost" {
		t.Errorf("env var after edit = %q %v", v, ok)
	}
}

// A network failure belongs to the response pane; the bottom status line must
// not repeat the same error.
func TestRequestErrorStaysOutOfStatusBar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.URL = url
	a.setStatus("就绪", false)
	a.send()
	if tab.Res == nil || tab.Res.Err == nil {
		t.Fatalf("closed server should fail: %+v", tab.Res)
	}
	if a.statusErr || a.status != "就绪" {
		t.Errorf("network error leaked into status: status=%q err=%v", a.status, a.statusErr)
	}
}
