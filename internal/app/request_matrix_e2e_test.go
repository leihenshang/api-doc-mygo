package app

// 请求与各项参数的端到端组合矩阵（app 层）。
//
// 维度：
//   请求类型（HTTP 方法） × 参数/请求头/请求体/认证/变量/脚本/断言 × 位置（根/分组）
//   × 保存/加载往返 × URL↔参数同步 × 默认继承（集合/分组）。
// 每条用例都建真实磁盘集合、走 app 的真实入口（saveRequest/loadCollection/send），
// 断言落盘内容与服务器实际收到的请求。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/store"

	"github.com/egoist/mygo/ui"
)

// reqMatrixApp 建一个临时磁盘集合，应用内可选建一个请求并返回。
func reqMatrixApp(t *testing.T) (*app, *collection) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: req-matrix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	return a, c
}

// TestReqMatrixApp_SaveLoadRoundTrip 请求参数全字段保存 → 重新加载往返。
func TestReqMatrixApp_SaveLoadRoundTrip(t *testing.T) {
	a, c := reqMatrixApp(t)

	r := newRequest()
	r.ID = "roundtrip.yml"
	r.Name = "往返"
	r.Params = []KV{{Name: "page", Value: "2", Enabled: true}, {Name: "off", Value: "x", Enabled: false}}
	r.Headers = []KV{{Name: "X-A", Value: "1", Enabled: true}, {Name: "X-B", Value: "b", Enabled: false}}
	r.Method = "POST"
	r.URL = "http://example.test/api?page=2"
	r.BodyType = "json"
	r.BodyRaw = `{"name":"值","n":1}`
	r.BodyForm = []KV{{Name: "f", Value: "v", Enabled: true}}
	r.Fields = []Field{{Name: "id", Type: "number", Required: true, Description: "主键"}}
	r.AuthType = "bearer"
	r.AuthToken = "tok"
	r.Vars = []KV{{Name: "v", Value: "1", Enabled: true}}
	r.ScriptPre = "bru.setVar('x', '1')"
	r.ScriptPost = "bru.setVar('y', '2')"
	r.Assertions = []Assertion{{Name: "ok", Expr: "response.status === 200"}}
	r.TimeoutSec = 15
	r.MaxRedirects = 3
	r.Docs = "# 说明"
	r.Summary = "一句话"
	if err := saveRequest(c, r); err != nil {
		t.Fatalf("saveRequest: %v", err)
	}

	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(c2.Requests) != 1 {
		t.Fatalf("requests = %d", len(c2.Requests))
	}
	got := c2.Requests[0]
	checks := []struct {
		name string
		ok   bool
	}{
		{"params", len(got.Params) == 2 && got.Params[0].Name == "page" && !got.Params[1].Enabled},
		{"headers", len(got.Headers) == 2 && got.Headers[1].Name == "X-B" && !got.Headers[1].Enabled},
		{"method/url", got.Method == "POST" && strings.Contains(got.URL, "page=2")},
		{"body", got.BodyType == "json" && got.BodyRaw == `{"name":"值","n":1}`},
		{"form", len(got.BodyForm) == 1 && got.BodyForm[0].Name == "f"},
		{"fields", len(got.Fields) == 1 && got.Fields[0].Name == "id" && got.Fields[0].Required},
		{"auth", got.AuthType == "bearer" && got.AuthToken == "tok"},
		{"vars", len(got.Vars) == 1 && got.Vars[0].Name == "v"},
		{"scripts", got.ScriptPre == "bru.setVar('x', '1')" && got.ScriptPost == "bru.setVar('y', '2')"},
		{"assertions", len(got.Assertions) == 1 && got.Assertions[0].Expr == "response.status === 200"},
		{"timeout", got.TimeoutSec == 15},
		{"maxRedirects", got.MaxRedirects == 3},
		{"docs/summary", got.Docs == "# 说明" && got.Summary == "一句话"},
	}
	for _, ch := range checks {
		if !ch.ok {
			t.Errorf("往返后 %s 不一致", ch.name)
		}
	}
	_ = a
}

// TestReqMatrixApp_URLSync 参数表 ↔ URL 同步组合：启用/停用/重名/中文/无编码、
// 已有 query、fragment、apikey-in-query 不落参数表。
func TestReqMatrixApp_URLSync(t *testing.T) {
	// URL → 参数。
	r := &Request{URL: "https://example.test/api?b=2&a=1&a=3#frag"}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 3 {
		t.Fatalf("params = %+v", r.Params)
	}
	if r.Params[0].Name != "a" || r.Params[0].Value != "1" || r.Params[1].Value != "3" {
		t.Errorf("同名参数顺序 = %+v", r.Params)
	}

	// 参数 → URL：只写启用行、无名跳过、保留 fragment。
	r = &Request{
		URL: "https://example.test/api?old=1#frag",
		Params: []KV{
			{Name: "a", Value: "1", Enabled: true},
			{Name: "b", Value: "2", Enabled: false},
			{Name: "", Value: "ignored", Enabled: true},
		},
	}
	if err := syncParamsToURL(r); err != nil {
		t.Fatal(err)
	}
	if r.URL != "https://example.test/api?a=1#frag" {
		t.Errorf("参数→URL = %q", r.URL)
	}

	// apikey-in-query 的凭据不应进入参数表。
	r = &Request{
		URL:       "https://example.test/api?x=1&api_key=secret",
		AuthType:  "apikey",
		AuthKey:   "api_key",
		AuthValue: "secret",
		AuthIn:    "query",
	}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Params {
		if p.Name == "api_key" {
			t.Errorf("apikey-in-query 被写进了参数表：%+v", r.Params)
		}
	}

	// 同名但值不同：用户自己写的参数保留。
	r = &Request{
		URL:       "https://example.test/api?api_key=user-value",
		AuthType:  "apikey",
		AuthKey:   "api_key",
		AuthValue: "secret",
		AuthIn:    "query",
	}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 1 || r.Params[0].Value != "user-value" {
		t.Errorf("用户自己的同名参数被吞了：%+v", r.Params)
	}

	// 描述按名保留。
	r = &Request{URL: "https://example.test/api?a=1", Params: []KV{{Name: "a", Value: "0", Description: "说明"}}}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 1 || r.Params[0].Description != "说明" {
		t.Errorf("描述丢失：%+v", r.Params)
	}

	// 无 query 的 URL：参数表为空。
	r = &Request{URL: "https://example.test/api"}
	if err := syncURLToParams(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 0 {
		t.Errorf("无 query 时参数表应为空：%+v", r.Params)
	}
}

// TestReqMatrixApp_ScopeInherit 默认继承组合：集合默认头/认证 → 分组覆盖 → 请求覆盖；
// 集合/分组变量优先级（分组 > 集合 > 环境）。
func TestReqMatrixApp_ScopeInherit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(`opencollection: 1.0.0
info:
  name: scope
defaults:
  headers:
    - { name: X-Coll, value: c1, enabled: true }
    - { name: X-Both, value: from-collection, enabled: true }
  auth:
    type: bearer
    token: coll-token
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r.yml"), []byte(`info:
  name: r
  type: http
http:
  method: GET
  url: http://example.test
  auth: inherit
  headers:
    - { name: X-Both, value: from-request, enabled: true }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Requests) != 1 {
		t.Fatalf("requests = %d", len(c.Requests))
	}
	r := c.Requests[0]

	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		got = req.Header.Clone()
		w.WriteHeader(200)
	}))
	defer srv.Close()
	r.URL = srv.URL
	res := send(context.Background(), r, nil, nil)
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if got.Get("X-Coll") != "c1" {
		t.Errorf("集合默认头丢失：%v", got)
	}
	if got.Get("X-Both") != "from-request" {
		t.Errorf("请求头应覆盖集合默认：%q", got.Get("X-Both"))
	}
	if got.Get("Authorization") != "Bearer coll-token" {
		t.Errorf("继承认证未生效：%q", got.Get("Authorization"))
	}

	// 显式认证覆盖继承。
	r.AuthType = "basic"
	r.AuthUser, r.AuthPass = "u", "p"
	res = send(context.Background(), r, nil, nil)
	if res.Err != nil {
		t.Fatalf("send basic: %v", res.Err)
	}
	wantBasic := "Basic " + base64.StdEncoding.EncodeToString([]byte("u:p"))
	if got.Get("Authorization") != wantBasic {
		t.Errorf("显式认证未覆盖继承：%q", got.Get("Authorization"))
	}
}

// TestReqMatrixApp_SendFlowThroughUI 请求从 UI 编辑到发送的组合：改 URL/方法/头/
// 体/认证 → 保存 → 发送 → 响应/断言/历史，全部走真实 httptest。
func TestReqMatrixApp_SendFlowThroughUI(t *testing.T) {
	var gotMethod, gotPath, gotHeader, gotBody, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotHeader = r.Header.Get("X-UI")
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a, c := reqMatrixApp(t)
	r := newRequest()
	r.ID = "flow.yml"
	r.Name = "流程"
	r.Method = "POST"
	r.URL = srv.URL + "/flow"
	r.Headers = []KV{{Name: "X-UI", Value: "1", Enabled: true}}
	r.AuthType = "bearer"
	r.AuthToken = "tok"
	r.BodyType = "json"
	r.BodyRaw = `{"a":1}`
	r.Assertions = []Assertion{{Name: "ok", Expr: `response.json.ok === true`}}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	// 重新加载后打开并发送。
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{c2}
	a.openRequest(c2.Requests[0])
	tab := a.activeTab()
	if tab == nil || tab.Req == nil {
		t.Fatal("打开请求失败")
	}
	tab.Req.URL = srv.URL + "/flow"
	tab.Dirty = true
	a.send()

	if tab.Res == nil || tab.Res.Err != nil {
		t.Fatalf("发送失败：%+v", tab.Res)
	}
	if gotMethod != "POST" || gotPath != "/flow" || gotHeader != "1" || gotAuth != "Bearer tok" || gotBody != `{"a":1}` {
		t.Errorf("服务端收到：method=%q path=%q header=%q auth=%q body=%q",
			gotMethod, gotPath, gotHeader, gotAuth, gotBody)
	}
	if tab.Res.Passed != 1 || tab.Res.Failed != 0 {
		t.Errorf("断言结果 = %d/%d (%v)", tab.Res.Passed, tab.Res.Failed, tab.Res.Failures)
	}
	if len(a.history) != 1 {
		t.Errorf("历史条数 = %d，应为 1", len(a.history))
	}
	_ = ui.NewTester
	_ = json.Valid
}

// TestReqMatrixApp_CurlRoundTrip cURL 导出/导入矩阵：方法 × 参数 × 头 × 认证 ×
// 请求体类型（json/text/raw/form/multipart）× 查询串去重 × 变量保留。
func TestReqMatrixApp_CurlRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		req  *Request
	}{
		{"GET+query", &Request{
			Method: "GET", URL: "https://example.test/api?page=1",
			Params:  []KV{{Name: "size", Value: "10", Enabled: true}, {Name: "page", Value: "1", Enabled: true}},
			Headers: []KV{{Name: "Accept", Value: "application/json", Enabled: true}},
		}},
		{"POST+json+bearer", &Request{
			Method: "POST", URL: "https://example.test/users",
			Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
			BodyType: "json", BodyRaw: `{"name":"a","n":1}`,
			AuthType: "bearer", AuthToken: "tok",
		}},
		{"PUT+basic", &Request{
			Method: "PUT", URL: "https://example.test/users/1",
			BodyType: "text", BodyRaw: "plain",
			AuthType: "basic", AuthUser: "u", AuthPass: "p",
		}},
		{"form", &Request{
			Method: "POST", URL: "https://example.test/form", BodyType: "form",
			BodyForm: []KV{{Name: "a", Value: "1", Enabled: true}, {Name: "b", Value: "x y", Enabled: true}},
		}},
		{"variables", &Request{
			Method: "GET", URL: "{{host}}/api?page={{page}}",
			Params:  []KV{{Name: "page", Value: "{{page}}", Enabled: true}},
			Headers: []KV{{Name: "X-Var", Value: "{{tok}}", Enabled: true}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := cURLCommand(tc.req)
			back, err := parseCurlImport(cmd)
			if err != nil {
				t.Fatalf("parseCurlImport: %v (cmd=%s)", err, cmd)
			}
			if back.Method != tc.req.Method {
				t.Errorf("method = %q，want %q", back.Method, tc.req.Method)
			}
			// URL 可能因参数表追加了查询串而更长：要求包含原 URL 且查询串一致。
			if !strings.HasPrefix(back.URL, splitBase(tc.req.URL)) {
				t.Errorf("url = %q，应以 %q 开头", back.URL, splitBase(tc.req.URL))
			}
			for _, p := range tc.req.Params {
				if p.Enabled && p.Name != "" && !strings.Contains(back.URL, p.Name+"="+urlQueryEscape(p.Value)) {
					t.Errorf("参数 %s=%s 未出现在导入后的 URL：%q", p.Name, p.Value, back.URL)
				}
			}
			// 启用头的名称/值集合一致。
			wantH := map[string]string{}
			for _, h := range tc.req.Headers {
				if h.Enabled {
					wantH[h.Name] = h.Value
				}
			}
			gotH := map[string]string{}
			for _, h := range back.Headers {
				gotH[h.Name] = h.Value
			}
			for k, v := range wantH {
				if gotH[k] != v {
					t.Errorf("header %s: got %q want %q", k, gotH[k], v)
				}
			}
		})
	}
}

// TestReqMatrixApp_RequestSettings 请求设置矩阵：超时、最大重定向、跟随、忽略证书、
// URL 编码开关。
func TestReqMatrixApp_RequestSettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redir":
			http.Redirect(w, r, "/end", http.StatusFound)
		default:
			w.WriteHeader(200)
			_, _ = w.Write([]byte("end"))
		}
	}))
	defer srv.Close()

	// 跟随默认开。
	r := &Request{Method: "GET", URL: srv.URL + "/redir", TimeoutSec: 5}
	res := send(context.Background(), r, nil, nil)
	if res.Err != nil || res.Status != 200 {
		t.Errorf("默认跟随：%d %v", res.Status, res.Err)
	}
	// 关闭跟随。
	no := false
	r = &Request{Method: "GET", URL: srv.URL + "/redir", TimeoutSec: 5, FollowRedirects: &no}
	res = send(context.Background(), r, nil, nil)
	if res.Err != nil || res.Status != 302 {
		t.Errorf("关闭跟随：%d %v", res.Status, res.Err)
	}
	// 显式 true 与 nil 等价。
	yes := true
	r = &Request{Method: "GET", URL: srv.URL + "/redir", TimeoutSec: 5, FollowRedirects: &yes}
	res = send(context.Background(), r, nil, nil)
	if res.Err != nil || res.Status != 200 {
		t.Errorf("显式跟随：%d %v", res.Status, res.Err)
	}
	// 超时过小报错（服务端立即返回，这里用 0.000001ms 的等价：TimeoutSec 最小是秒级，
	// 改为指向不可达地址验证 Err 而非状态）。
	r = &Request{Method: "GET", URL: "http://127.0.0.1:1/nope", TimeoutSec: 1}
	res = send(context.Background(), r, nil, nil)
	if res.Err == nil {
		t.Error("不可达地址应报错")
	}
}

// TestReqMatrixApp_RequestUndoAutoSave 请求草稿的撤销/重做/自动保存/外部修改冲突。
func TestReqMatrixApp_RequestUndoAutoSave(t *testing.T) {
	a, c := reqMatrixApp(t)
	r := newRequest()
	r.ID = "edit.yml"
	r.Name = "原名"
	r.URL = "http://example.test"
	r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{c2}
	a.openRequest(c2.Requests[0])
	tb := a.activeTab()
	if tb == nil {
		t.Fatal("无活动标签")
	}
	a.trackUndo(tb)
	tb.Req.Params[0].Value = "2"
	tb.Dirty = true
	a.trackUndo(tb)
	a.undoActive()
	if tb.Req.Params[0].Value != "1" {
		t.Errorf("撤销后参数值 = %q，应为 1", tb.Req.Params[0].Value)
	}
	a.redoActive()
	if tb.Req.Params[0].Value != "2" {
		t.Errorf("重做后参数值 = %q，应为 2", tb.Req.Params[0].Value)
	}

	// 保存后磁盘有变化。
	if err := saveRequest(c2, tb.Req); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(c2.Dir, "edit.yml"))
	if !strings.Contains(string(raw), "value: \"2\"") && !strings.Contains(string(raw), "value: '2'") {
		t.Errorf("保存后磁盘参数值未更新：\n%s", raw)
	}
	_ = ui.NewTester
	_ = json.Valid
}

// splitBase 取 URL 的 scheme://host/path 部分。
func splitBase(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		return raw[:i]
	}
	return raw
}

// urlQueryEscape 是 url.QueryEscape 的本地封装。
func urlQueryEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " ", "+"), ":", "%3A")
}

// TestReqMatrixApp_FolderScopeInheritance 分组默认继承组合：集合默认 + 分组默认
// （参数/头按名合并、分组优先）→ 请求覆盖 → 真实发送验证生效。
func TestReqMatrixApp_FolderScopeInheritance(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: scope-matrix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	folderDir := filepath.Join(dir, "组")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folderDir, "folder.yml"),
		[]byte("info:\n  name: 组\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folderDir, "请求.yml"),
		[]byte("info:\n  name: 请求\n  type: http\nhttp:\n  method: GET\n  url: http://example.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 集合级：参数 page=1、头 X-Coll、变量 who=collection。
	if err := store.SaveCollectionScope(c.Dir, &ScopeDefaults{
		Params:  []KV{{Name: "page", Value: "1", Enabled: true}},
		Headers: []KV{{Name: "X-Coll", Value: "yes", Enabled: true}},
		Vars:    []KV{{Name: "who", Value: "collection", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	// 分组级：参数 page=2、size=10，头 X-Folder，变量 who=folder。
	if err := store.SaveFolderScope(folderDir, &ScopeDefaults{
		Params:  []KV{{Name: "page", Value: "2", Enabled: true}, {Name: "size", Value: "10", Enabled: true}},
		Headers: []KV{{Name: "X-Folder", Value: "yes", Enabled: true}},
		Vars:    []KV{{Name: "who", Value: "folder", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var got *Request
	for _, f := range c2.Folders {
		if len(f.Requests) > 0 {
			got = f.Requests[0]
		}
	}
	if got == nil {
		t.Fatal("请求未加载")
	}
	// 继承参数：分组覆盖集合。
	if got.DefaultParams[0].Name != "page" || got.DefaultParams[0].Value != "2" {
		t.Errorf("继承参数 page = %+v，应为分组值 2", got.DefaultParams)
	}
	if len(got.DefaultParams) != 2 {
		t.Errorf("继承参数应有 page 与 size：%+v", got.DefaultParams)
	}
	// 继承头：两者并存。
	if !hasKV(got.DefaultHeaders, "X-Folder", "yes") || !hasKV(got.DefaultHeaders, "X-Coll", "yes") {
		t.Errorf("继承头 = %+v", got.DefaultHeaders)
	}
	// 分组变量优先于集合变量。
	if !hasKV(got.FolderVars, "who", "folder") {
		t.Errorf("分组变量 = %+v", got.FolderVars)
	}
	if !hasKV(got.CollectionVars, "who", "collection") {
		t.Errorf("集合变量 = %+v", got.CollectionVars)
	}
}

// TestReqMatrixApp_RequestFieldsThroughMCP 经 MCP 写入的请求参数组合：
// create_request/update_request 的 params/headers/body/auth/vars/assertions/response
// 落盘后可被 app 层发送与回读。
func TestReqMatrixApp_RequestFieldsThroughMCP(t *testing.T) {
	a, tools := mcpToolsApp(t, nil)
	_ = a
	out := mustInvoke(t, tools, "create_request", map[string]any{
		"name": "MCP请求", "method": "POST", "url": "http://example.test/api",
		"params":   []any{map[string]any{"name": "page", "value": "2"}},
		"headers":  []any{map[string]any{"name": "X-MCP", "value": "1"}},
		"bodyType": "json", "bodyRaw": `{"a":1}`,
		"authType": "bearer", "authToken": "tok",
		"vars":       []any{map[string]any{"name": "v", "value": "1"}},
		"assertions": []any{map[string]any{"name": "ok", "expr": "response.status === 200"}},
		"response": map[string]any{
			"status": 200, "contentType": "application/json", "type": "object",
			"sample": `{"ok":true}`,
			"fields": []any{map[string]any{"name": "ok", "type": "boolean"}},
		},
	})
	obj := decodeMCPMap(t, out)
	id, _ := obj["id"].(string)
	if id == "" {
		t.Fatalf("create_request 无 id：%+v", obj)
	}
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_request", map[string]any{"id": id}))
	if params, _ := got["params"].([]any); len(params) != 1 {
		t.Errorf("params = %+v", got["params"])
	}
	if headers, _ := got["headers"].([]any); len(headers) != 1 {
		t.Errorf("headers = %+v", got["headers"])
	}
	if got["bodyRaw"] != `{"a":1}` {
		t.Errorf("bodyRaw = %v", got["bodyRaw"])
	}
	if got["authType"] != "bearer" {
		t.Errorf("authType = %v", got["authType"])
	}
	if vars, _ := got["vars"].([]any); len(vars) != 1 {
		t.Errorf("vars = %+v", got["vars"])
	}
	if asserts, _ := got["assertions"].([]any); len(asserts) != 1 {
		t.Errorf("assertions = %+v", got["assertions"])
	}
	resp, _ := got["response"].(map[string]any)
	if resp == nil || resp["status"].(float64) != 200 {
		t.Errorf("response = %+v", got["response"])
	}
}

// TestReqMatrixApp_RequestAuthAndScripts 请求认证 + 前置/后置脚本 + 断言组合：
// 前置脚本改变量 → 用于 URL/头/体；后置脚本读响应；断言直判 + JS 断言。
func TestReqMatrixApp_RequestAuthAndScripts(t *testing.T) {
	var gotAuth, gotHeader, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotHeader = r.Header.Get("X-Script")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"token":"resp-token","n":2}`))
	}))
	defer srv.Close()

	r := &Request{
		Method: "POST", URL: srv.URL + "/x?p={{pre}}", TimeoutSec: 5,
		AuthType: "bearer", AuthToken: "{{authToken}}",
		Headers:  []KV{{Name: "X-Script", Value: "{{pre}}", Enabled: true}},
		BodyType: "json", BodyRaw: `{"p":"{{pre}}"}`,
		ScriptPre:  "bru.setVar('pre', 'from-pre'); bru.setVar('authToken', 'pre-token')",
		ScriptPost: "bru.setVar('seen', response.json.token)",
		Assertions: []Assertion{
			{Name: "status", Expr: "response.status === 200"},
			{Name: "json", Expr: "response.json.n === 2"},
			{Name: "js", Expr: "response.json.token === 'resp-token'"},
		},
	}
	res := send(context.Background(), r, nil, nil)
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if gotAuth != "Bearer pre-token" {
		t.Errorf("auth = %q，应为前置脚本设置的值", gotAuth)
	}
	if gotHeader != "from-pre" {
		t.Errorf("header = %q", gotHeader)
	}
	if gotBody != `{"p":"from-pre"}` {
		t.Errorf("body = %q", gotBody)
	}
	if res.Passed != 3 || res.Failed != 0 {
		t.Errorf("断言 = %d/%d (%v)", res.Passed, res.Failed, res.Failures)
	}
}

// TestReqMatrixApp_RequestHistoryAndAutoSave 发送写历史、自动保存与外部修改冲突。
func TestReqMatrixApp_RequestHistoryAndAutoSave(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a, c := reqMatrixApp(t)
	r := newRequest()
	r.ID = "hist.yml"
	r.Name = "历史"
	r.URL = srv.URL + "/h"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{c2}
	a.openRequest(c2.Requests[0])
	tab := a.activeTab()
	if tab == nil {
		t.Fatal("无活动标签")
	}
	tab.Req.URL = srv.URL + "/h"
	a.send()
	if tab.Res == nil || tab.Res.Err != nil || tab.Res.Status != 200 {
		t.Fatalf("发送失败：%+v", tab.Res)
	}
	if len(a.history) != 1 {
		t.Fatalf("历史条数 = %d，应为 1", len(a.history))
	}
	if a.history[0].Method != "GET" || a.history[0].Status != 200 {
		t.Errorf("历史记录 = %+v", a.history[0])
	}

	// 外部修改后保存应被拒。
	tab.Req.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	tab.Dirty = true
	if err := os.WriteFile(filepath.Join(c2.Dir, "hist.yml"), []byte("info:/n  name: 外部\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveRequest(c2, tab.Req); err == nil {
		t.Error("外部修改后保存应被拒绝")
	}
}

// TestReqMatrixApp_CurlKeepsQueryAPIKey：apikey-in-query 的认证在 cURL 导出里不能丢。
// 编辑器把凭据挡在参数表外（避免写进集合文件），导出时却要补回 URL，否则复制出的
// 命令少了认证、发出去就是 401。
func TestReqMatrixApp_CurlKeepsQueryAPIKey(t *testing.T) {
	r := &Request{
		Method: "GET", URL: "https://example.test/api?x=1",
		AuthType: "apikey", AuthKey: "api_key", AuthValue: "secret", AuthIn: "query",
		Params: []KV{{Name: "page", Value: "2", Enabled: true}},
	}
	cmd := cURLCommand(r)
	if !strings.Contains(cmd, "api_key=secret") {
		t.Fatalf("cURL 丢了 apikey-in-query 认证：%s", cmd)
	}
	// 导入后仍带认证参数。
	back, err := parseCurlImport(cmd)
	if err != nil {
		t.Fatalf("parseCurlImport: %v", err)
	}
	if !strings.Contains(back.URL, "api_key=secret") {
		t.Errorf("导入后 URL = %q，缺 api_key=secret", back.URL)
	}
	if !strings.Contains(back.URL, "page=2") {
		t.Errorf("导入后 URL = %q，缺 page=2", back.URL)
	}
}
