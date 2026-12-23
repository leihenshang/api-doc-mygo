package app

// 从界面操作实测基础 API 功能：参数、请求体、请求头、认证、响应字段。
// 每一步都走真实控件（点、选、打字），再对着真实服务端核对该收到什么。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

type seenRequest struct {
	Method  string
	Path    string
	Query   map[string][]string
	Header  http.Header
	Body    string
	BodyCT  string
	Content string
}

func apiUIServer(t *testing.T) (*httptest.Server, *seenRequest) {
	t.Helper()
	got := &seenRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 0)
		if r.ContentLength > 0 {
			buf := make([]byte, r.ContentLength)
			n, _ := r.Body.Read(buf)
			body = buf[:n]
		}
		*got = seenRequest{
			Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(),
			Header: r.Header.Clone(), Body: string(body), BodyCT: r.Header.Get("Content-Type"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Served-By", "ui-test")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"id":7}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

// apiUIApp opens one demo request pointed at the test server.
func apiUIApp(t *testing.T, srv *httptest.Server) (*app, *ui.Tester) {
	t.Helper()
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0]
	r.URL = srv.URL + "/api/echo"
	r.Params = nil
	r.Headers = nil
	r.BodyType = "none"
	r.BodyRaw = ""
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

// clickRole 按「名字 + 角色」定位控件再点它的中心。
//
// 按名字直接点会踩两个坑：下拉常和左侧标签同名（都叫「认证方式」），会点到
// 静态文字上、菜单不打开；同一个名字还可能是分段按钮与输入框（「响应数据」），
// 点到分段上，打字就落在空处。
func clickRole(t *testing.T, tt *ui.Tester, name string, role ui.AccessRole) {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name != name || ai.Offscreen || ai.Bounds.W <= 1 || ai.Role != role {
			continue
		}
		tt.ClickAt(ui.Point{X: ai.Bounds.X + ai.Bounds.W/2, Y: ai.Bounds.Y + ai.Bounds.H/2})
		return
	}
	t.Fatalf("找不到控件 %q（角色 %v）", name, role)
}

// clickSelect 点下拉控件。
func clickSelect(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	clickRole(t, tt, name, ui.RolePopUpButton)
}

// clickInput 点输入框。
func clickInput(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	clickRole(t, tt, name, ui.RoleTextField)
}

func section(t *testing.T, a *app, tt *ui.Tester, i int) *tab {
	t.Helper()
	tb := a.activeTab()
	if tb == nil {
		t.Fatal("没有打开的标签")
	}
	tb.setSection(i)
	tt.Frame()
	return tb
}

// ---- 参数 ----

func TestUIParamsSent(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	section(t, a, tt, 0)

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("添加一行：%v", err)
	}
	tt.Frame()
	if err := tt.Click("query 名称 1"); err != nil {
		t.Fatalf("点参数名：%v", err)
	}
	tt.Type("page")
	if err := tt.Click("query 值 1"); err != nil {
		t.Fatalf("点参数值：%v", err)
	}
	tt.Type("2")
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	if res := a.activeTab().Res; res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if vals := got.Query["page"]; len(vals) != 1 || vals[0] != "2" {
		t.Errorf("服务端收到的 query = %v，应为 page=2", got.Query)
	}
	if got.Path != "/api/echo" {
		t.Errorf("路径 = %q", got.Path)
	}
}

// ---- 请求体 ----

func TestUIBodyJSON(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	tb := section(t, a, tt, 1)

	// 方法也走界面切：demo 请求是 GET，带请求体先用下拉改成 POST。
	clickSelect(t, tt, "请求方法")
	tt.Frame()
	if err := tt.Click("POST"); err != nil {
		t.Fatalf("选 POST：%v", err)
	}
	tt.Frame()
	if tb.Req.Method != "POST" {
		t.Fatalf("方法 = %q，应为 POST", tb.Req.Method)
	}

	// 下拉选 json：点标签打开菜单，再点选项。
	clickSelect(t, tt, "请求体类型")
	tt.Frame()
	if err := tt.Click("json"); err != nil {
		t.Fatalf("选 json：%v", err)
	}
	tt.Frame()
	if tb.Req.BodyType != "json" {
		t.Fatalf("BodyType = %q，应为 json", tb.Req.BodyType)
	}

	if err := tt.Click("请求体内容"); err != nil {
		t.Fatalf("点请求体：%v", err)
	}
	tt.Type(`{"name":"小明","n":1}`)
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	res := a.activeTab().Res
	if res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if got.Method != "POST" {
		t.Errorf("服务端收到方法 = %q，应为 POST", got.Method)
	}
	if cn := got.BodyCT; !strings.Contains(cn, "application/json") {
		t.Errorf("Content-Type = %q", cn)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(got.Body), &decoded); err != nil {
		t.Fatalf("服务端收到的不是 JSON：%q", got.Body)
	}
	if decoded["name"] != "小明" {
		t.Errorf("正文里的中文被破坏：%v", decoded["name"])
	}
}

// ---- 请求头 ----

func TestUIHeadersSent(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	section(t, a, tt, 2)

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("添加一行：%v", err)
	}
	tt.Frame()
	if err := tt.Click("header 名称 1"); err != nil {
		t.Fatalf("点头名称：%v", err)
	}
	tt.Type("X-Trace")
	if err := tt.Click("header 值 1"); err != nil {
		t.Fatalf("点头值：%v", err)
	}
	tt.Type("ui-test")
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	if res := a.activeTab().Res; res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if v := got.Header.Get("X-Trace"); v != "ui-test" {
		t.Errorf("服务端收到的 X-Trace = %q，应为 ui-test（header=%v）", v, got.Header)
	}
}

// ---- 响应字段 ----

func TestUIResponseFields(t *testing.T) {
	srv, _ := apiUIServer(t)
	a, tt := apiUIApp(t, srv)

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	tt.Frame()
	res := a.activeTab().Res
	if res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if res.Status != 200 || res.StatusText != "OK" {
		t.Errorf("响应状态 = %d %s", res.Status, res.StatusText)
	}
	for _, want := range []string{"200", "OK"} {
		if !tt.HasText(want) {
			t.Errorf("响应区没有显示 %q", want)
		}
	}
	if !tt.HasText("X-Served-By") {
		t.Logf("提示：响应头默认不在正文分段显示（切到响应头分段才可见）")
	}
	// 切到响应头分段应能看到服务端下发的头。
	if err := tt.Click("响应头"); err != nil {
		t.Fatalf("切响应头分段：%v", err)
	}
	tt.Frame()
	if v := responseHeaderValue(res, "X-Served-By"); v != "ui-test" {
		t.Errorf("响应头没有记录下来：%q", v)
	}
	if !tt.HasText("X-Served-By") {
		t.Errorf("响应头分段没有列出 X-Served-By：%q", tt.Texts())
	}
	// 正文要能看到格式化后的 JSON 内容。
	if err := tt.Click("正文"); err != nil {
		t.Fatalf("切正文分段：%v", err)
	}
	tt.Frame()
	if !tt.HasText(`"msg"`) && !tt.HasText("msg") {
		t.Errorf("正文里没有响应体的字段：%q", tt.Texts())
	}
}

func responseHeaderValue(res *result, name string) string {
	for _, h := range res.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// ---- 表单请求体 ----

func TestUIBodyForm(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	tb := section(t, a, tt, 1)

	clickSelect(t, tt, "请求体类型")
	tt.Frame()
	if err := tt.Click("form"); err != nil {
		t.Fatalf("选 form：%v", err)
	}
	tt.Frame()
	if tb.Req.BodyType != "form" {
		t.Fatalf("BodyType = %q", tb.Req.BodyType)
	}

	if err := tt.Click("添加一行"); err != nil {
		t.Fatalf("添加表单字段：%v", err)
	}
	tt.Frame()
	if err := tt.Click("form 名称 1"); err != nil {
		t.Fatalf("点字段名：%v", err)
	}
	tt.Type("user")
	if err := tt.Click("form 值 1"); err != nil {
		t.Fatalf("点字段值：%v", err)
	}
	tt.Type("小明")
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	if res := a.activeTab().Res; res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if !strings.HasPrefix(got.BodyCT, "application/x-www-form-urlencoded") {
		t.Errorf("Content-Type = %q", got.BodyCT)
	}
	if !strings.Contains(got.Body, "user=") {
		t.Errorf("表单体 = %q", got.Body)
	}
	// 表单里的中文要按 URL 编码发出，服务端解码后能还原。
	dec, _ := url.ParseQuery(got.Body)
	if dec.Get("user") != "小明" {
		t.Errorf("表单值解码 = %q，应为 小明（原始 %q）", dec.Get("user"), got.Body)
	}
}

// ---- 停用的参数与请求头不该发 ----

func TestUIDisabledRowsNotSent(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	tb := section(t, a, tt, 0)

	tb.Req.Params = []KV{
		{Name: "keep", Value: "1", Enabled: true},
		{Name: "drop", Value: "2", Enabled: true},
	}
	// 1.0: the table body rebuilds when the tab's row revision changes, so a
	// slice written past the view's back tells it with touchRows.
	tb.touchRows()
	tt.Frame()
	// 界面上取消「drop」这行的启用勾选。
	if err := tt.Click("query 启用 2"); err != nil {
		t.Fatalf("点启用勾选：%v", err)
	}
	tt.Frame()
	if tb.Req.Params[1].Enabled {
		t.Fatal("取消勾选没有生效")
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	if vals := got.Query["keep"]; len(vals) != 1 || vals[0] != "1" {
		t.Errorf("保留的参数没发出：%v", got.Query)
	}
	if _, ok := got.Query["drop"]; ok {
		t.Errorf("停用的参数被发出：%v", got.Query)
	}
}

// ---- 认证：bearer ----

func TestUIAuthBearer(t *testing.T) {
	srv, got := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	tb := section(t, a, tt, 3)

	clickSelect(t, tt, "认证方式")
	tt.Frame()
	if err := tt.Click("bearer"); err != nil {
		t.Fatalf("选 bearer：%v", err)
	}
	tt.Frame()
	if tb.Req.AuthType != "bearer" {
		t.Fatalf("AuthType = %q", tb.Req.AuthType)
	}
	// bearer 会多出「Token」输入框，按标签定位再输入。
	// 行标签是 Token，输入框的可访问名是「令牌」。
	clickInput(t, tt, "令牌")
	tt.Type("tok-ui")
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	if v := got.Header.Get("Authorization"); v != "Bearer tok-ui" {
		t.Errorf("Authorization = %q，应为 Bearer tok-ui", v)
	}
}

// ---- 响应字段分段：从当前响应派生字段表 ----

func TestUIResponseFieldsPane(t *testing.T) {
	srv, _ := apiUIServer(t)
	a, tt := apiUIApp(t, srv)

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	tb := section(t, a, tt, 4)
	if !tt.HasText("200") {
		t.Errorf("响应字段分段看不到状态：%q", tt.Texts())
	}
	// 把响应体内容填进「响应数据」再派生字段表。
	clickInput(t, tt, "响应数据")
	tt.Type(`{"code":0,"msg":"ok","data":{"id":7}}`)
	tt.Frame()
	if err := tt.Click("生成数据表格"); err != nil {
		t.Fatalf("生成数据表格：%v", err)
	}
	tt.Frame()
	if tb.Req.RespDoc == nil {
		t.Fatal("生成数据表格没有写入 respdoc")
	}
	var names []string
	for _, p := range tb.Req.RespDoc.Params {
		names = append(names, p.FieldName)
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"code", "msg", "id"} {
		if !strings.Contains(joined, want) {
			t.Errorf("派生字段缺 %q：%v", want, names)
		}
	}
}

// ---- 非 200 状态：响应区要如实显示，不能当成功 ----

func TestUINon200Status(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}))
	defer srv.Close()
	a, tt := apiUIApp(t, srv)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	tt.Frame()
	res := a.activeTab().Res
	if res == nil || res.Status != 404 {
		t.Fatalf("状态应为 404，实际 %+v", res)
	}
	if !tt.HasText("404") {
		t.Errorf("响应区没有显示 404：%q", tt.Texts())
	}
	if !tt.HasText("not found") && !tt.HasText(`"error"`) {
		t.Errorf("响应区没有显示错误正文：%q", tt.Texts())
	}
}

// ---- 断言：界面加一条，发送后按结果判定 ----

func TestUIAssertionEvaluated(t *testing.T) {
	srv, _ := apiUIServer(t)
	a, tt := apiUIApp(t, srv)
	tb := section(t, a, tt, 7)

	// 断言页为空时会先给一条默认断言，直接用它的表达式即可。
	if len(tb.Req.Assertions) == 0 {
		if err := tt.Click("添加一行"); err != nil {
			t.Fatalf("加断言：%v", err)
		}
		tt.Frame()
	}
	tb.Req.Assertions[0].Expr = "response.status === 200"
	tt.Frame()

	if err := tt.Click("发送"); err != nil {
		t.Fatalf("发送：%v", err)
	}
	res := a.activeTab().Res
	if res == nil || res.Err != nil {
		t.Fatalf("发送失败：%+v", res)
	}
	if res.Passed != 1 || res.Failed != 0 {
		t.Errorf("断言通过/失败 = %d/%d，应为 1/0（断言=%+v）", res.Passed, res.Failed, tb.Req.Assertions)
	}
}
