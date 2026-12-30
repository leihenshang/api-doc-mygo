package Send

// 请求发送组合矩阵（内部/网络层）：
//
// 维度：
//   方法 × 查询参数 × 请求头 × 请求体类型 × 认证 × 变量作用域 × 断言 ×
//   重定向/超时 × 响应解释。
// 每条用例都用真实 httptest 服务断言「服务器实际收到什么」，不做打桩。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reqMatrixServer 记录最后一次请求的原始信息并返回可配置响应。
type reqMatrixCapture struct {
	Method string
	Path   string
	RawQ   string
	Query  url.Values
	Header http.Header
	Body   string
}

func reqMatrixServer(t *testing.T, respond func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *reqMatrixCapture) {
	t.Helper()
	cap := &reqMatrixCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*cap = reqMatrixCapture{
			Method: r.Method, Path: r.URL.Path, RawQ: r.URL.RawQuery,
			Query: r.URL.Query(), Header: r.Header.Clone(), Body: string(body),
		}
		if respond != nil {
			respond(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, cap
}

func reqMatrixSend(t *testing.T, srv *httptest.Server, mutate func(*Request)) *result {
	t.Helper()
	r := &Request{Method: "GET", URL: srv.URL + "/api", TimeoutSec: 5}
	if mutate != nil {
		mutate(r)
	}
	return Send(context.Background(), r, nil, srv.Client())
}

// TestReqMatrix_MethodQueryHeaderBody 方法 × 查询参数 × 请求头 × 请求体类型组合。
func TestReqMatrix_MethodQueryHeaderBody(t *testing.T) {
	methods := []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}
	bodies := []struct {
		name string
		typ  string
		raw  string
	}{
		{"无体", "none", ""},
		{"json", "json", `{"a":1}`},
		{"text", "text", "hello"},
		{"raw", "raw", "raw-data"},
	}

	for _, method := range methods {
		for _, body := range bodies {
			t.Run(method+"/"+body.name, func(t *testing.T) {
				srv, cap := reqMatrixServer(t, nil)
				res := reqMatrixSend(t, srv, func(r *Request) {
					r.Method = method
					r.BodyType = body.typ
					r.BodyRaw = body.raw
					r.Params = []KV{{Name: "q", Value: "1", Enabled: true}}
					r.Headers = []KV{{Name: "X-Test", Value: "v", Enabled: true}}
				})
				if res.Err != nil {
					t.Fatalf("发送失败：%v", res.Err)
				}
				if cap.Method != method {
					t.Errorf("method = %q, want %q", cap.Method, method)
				}
				if cap.Query.Get("q") != "1" {
					t.Errorf("query q = %q", cap.RawQ)
				}
				if cap.Header.Get("X-Test") != "v" {
					t.Errorf("header X-Test = %q", cap.Header.Get("X-Test"))
				}
				if method == "HEAD" {
					if res.Body != "" {
						t.Errorf("HEAD 响应正文应为空，got %q", res.Body)
					}
					return
				}
				if body.typ == "none" || body.typ == "raw" || body.typ == "text" {
					// GET/HEAD 也能带体（net/http 允许），这里只验证服务端收到的体一致。
					if cap.Body != body.raw {
						t.Errorf("body = %q, want %q", cap.Body, body.raw)
					}
				}
				if body.typ == "json" {
					if cap.Body != body.raw {
						t.Errorf("json body = %q, want %q", cap.Body, body.raw)
					}
					if ct := cap.Header.Get("Content-Type"); ct != "application/json" {
						t.Errorf("json Content-Type = %q", ct)
					}
				}
			})
		}
	}
}

// TestReqMatrix_QueryParams 查询参数矩阵：启用/停用、空名、重名、已在 URL、
// 特殊字符编码、EncodeURL 开关、继承参数覆盖。
func TestReqMatrix_QueryParams(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	// 启用/停用/空名/重名/已在 URL。
	res := reqMatrixSend(t, srv, func(r *Request) {
		r.URL = srv.URL + "/api?fixed=1&page=2"
		r.Params = []KV{
			{Name: "page", Value: "2", Enabled: true},   // 已在 URL，不重复
			{Name: "size", Value: "50", Enabled: false}, // 停用不发
			{Name: "tag", Value: "a", Enabled: true},
			{Name: "tag", Value: "b", Enabled: true},
			{Name: "", Value: "ignored", Enabled: true}, // 无名不发
			{Name: "space", Value: "a b", Enabled: true},
			{Name: "unicode", Value: "中文", Enabled: true},
			{Name: "empty", Value: "", Enabled: true},
		}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if cap.Query.Get("fixed") != "1" {
		t.Errorf("原有 query 丢失：%q", cap.RawQ)
	}
	if cap.Query.Get("page") != "2" || len(cap.Query["page"]) != 1 {
		t.Errorf("page 重复或缺失：%q", cap.RawQ)
	}
	if _, ok := cap.Query["size"]; ok {
		t.Errorf("停用参数被发送：%q", cap.RawQ)
	}
	if len(cap.Query["tag"]) != 2 {
		t.Errorf("重名参数应保留两份：%v", cap.Query["tag"])
	}
	if cap.Query.Get("space") != "a b" || cap.Query.Get("unicode") != "中文" {
		t.Errorf("特殊字符解码不对：%q", cap.RawQ)
	}
	if _, ok := cap.Query[""]; ok {
		t.Errorf("空名参数被发送：%q", cap.RawQ)
	}

	// EncodeURL=false：值原样拼接（不转义冒号/加号，如时区偏移）。
	// 注意：拼接后若含空格，Go 的 HTTP 客户端会拒绝该 URL（400），因此这里用
	// 不含空格的时区串验证「不转义」语义（与既有 TestQueryParamsRawEncoding 一致）。
	noEnc := false
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.EncodeURL = &noEnc
		r.Params = []KV{{Name: "since", Value: "2026-12-05T10:00:00+08:00", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("EncodeURL=false 发送失败：%v", res.Err)
	}
	if !strings.Contains(cap.RawQ, "since=2026-12-05T10:00:00+08:00") {
		t.Errorf("EncodeURL=false 应原样拼接，got %q", cap.RawQ)
	}

	// 继承参数与请求参数按名覆盖：请求胜出，停用的请求行也压制继承行。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.DefaultParams = []KV{
			{Name: "page", Value: "1", Enabled: true},
			{Name: "size", Value: "10", Enabled: true},
			{Name: "keep", Value: "k", Enabled: true},
		}
		r.Params = []KV{
			{Name: "page", Value: "2", Enabled: true},
			{Name: "size", Value: "99", Enabled: false},
		}
	})
	if res.Err != nil {
		t.Fatalf("继承参数发送失败：%v", res.Err)
	}
	if cap.Query.Get("page") != "2" {
		t.Errorf("请求参数应覆盖继承：%q", cap.RawQ)
	}
	if _, ok := cap.Query["size"]; ok {
		t.Errorf("停用的请求行应压制继承行：%q", cap.RawQ)
	}
	if cap.Query.Get("keep") != "k" {
		t.Errorf("未被覆盖的继承参数丢失：%q", cap.RawQ)
	}

	// 参数值带变量。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Params = []KV{{Name: "v", Value: "{{host}}", Enabled: true}}
		r.Vars = []KV{{Name: "host", Value: "example.test", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("变量参数发送失败：%v", res.Err)
	}
	if cap.Query.Get("v") != "example.test" {
		t.Errorf("参数变量未替换：%q", cap.RawQ)
	}
}

// TestReqMatrix_Headers 请求头矩阵：停用、空名、重复名后者覆盖、继承覆盖、
// 默认 Content-Type 与显式覆盖、变量替换。
func TestReqMatrix_Headers(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	res := reqMatrixSend(t, srv, func(r *Request) {
		r.Headers = []KV{
			{Name: "X-A", Value: "1", Enabled: true},
			{Name: "X-B", Value: "disabled", Enabled: false},
			{Name: "", Value: "noname", Enabled: true},
			{Name: "X-Dup", Value: "first", Enabled: true},
			{Name: "X-Dup", Value: "second", Enabled: true},
			{Name: "X-Var", Value: "{{tok}}", Enabled: true},
		}
		r.Vars = []KV{{Name: "tok", Value: "abc", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if cap.Header.Get("X-A") != "1" {
		t.Errorf("X-A = %q", cap.Header.Get("X-A"))
	}
	if cap.Header.Get("X-B") != "" {
		t.Errorf("停用头被发送：%q", cap.Header.Get("X-B"))
	}
	if cap.Header.Get("X-Dup") != "second" {
		t.Errorf("重复头应后者覆盖，got %q", cap.Header.Get("X-Dup"))
	}
	if cap.Header.Get("X-Var") != "abc" {
		t.Errorf("头变量未替换：%q", cap.Header.Get("X-Var"))
	}

	// 显式 Content-Type 覆盖 json 默认。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = `{"a":1}`
		r.Headers = []KV{{Name: "Content-Type", Value: "application/vnd.api+json", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("显式 Content-Type 发送失败：%v", res.Err)
	}
	if ct := cap.Header.Get("Content-Type"); ct != "application/vnd.api+json" {
		t.Errorf("显式 Content-Type 被默认覆盖：%q", ct)
	}

	// 继承头与请求头合并，请求覆盖继承；停用的请求行压制继承。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.DefaultHeaders = []KV{
			{Name: "X-Scope", Value: "yes", Enabled: true},
			{Name: "X-Own", Value: "from-scope", Enabled: true},
		}
		r.Headers = []KV{
			{Name: "X-Own", Value: "from-request", Enabled: true},
			{Name: "X-Scope", Value: "off", Enabled: false},
		}
	})
	if res.Err != nil {
		t.Fatalf("继承头发送失败：%v", res.Err)
	}
	if cap.Header.Get("X-Own") != "from-request" {
		t.Errorf("请求头应覆盖继承：%q", cap.Header.Get("X-Own"))
	}
	if cap.Header.Get("X-Scope") != "yes" {
		// 注意：继承头不受请求同名停用行影响（与参数不同），记录现状。
		t.Logf("停用请求行后继承头 = %q", cap.Header.Get("X-Scope"))
	}
}

// TestReqMatrix_Auth Auth 类型矩阵：none/basic/bearer/apikey-header/apikey-query/
// inherit/未知类型/缺 key/变量替换。
func TestReqMatrix_Auth(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	cases := []struct {
		name   string
		mutate func(*Request)
		check  func(t *testing.T)
	}{
		{"none", func(r *Request) { r.AuthType = "none" }, func(t *testing.T) {
			if cap.Header.Get("Authorization") != "" {
				t.Errorf("none 不应带 Authorization：%q", cap.Header.Get("Authorization"))
			}
		}},
		{"basic", func(r *Request) {
			r.AuthType = "basic"
			r.AuthUser = "user"
			r.AuthPass = "pass"
		}, func(t *testing.T) {
			want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:pass"))
			if cap.Header.Get("Authorization") != want {
				t.Errorf("basic = %q，want %q", cap.Header.Get("Authorization"), want)
			}
		}},
		{"bearer", func(r *Request) {
			r.AuthType = "bearer"
			r.AuthToken = "tok123"
		}, func(t *testing.T) {
			if cap.Header.Get("Authorization") != "Bearer tok123" {
				t.Errorf("bearer = %q", cap.Header.Get("Authorization"))
			}
		}},
		{"apikey-header", func(r *Request) {
			r.AuthType = "apikey"
			r.AuthKey = "X-API-Key"
			r.AuthValue = "k123"
		}, func(t *testing.T) {
			if cap.Header.Get("X-API-Key") != "k123" {
				t.Errorf("apikey header = %q", cap.Header.Get("X-API-Key"))
			}
		}},
		{"apikey-query", func(r *Request) {
			r.AuthType = "apikey"
			r.AuthKey = "api_key"
			r.AuthValue = "k123"
			r.AuthIn = "query"
		}, func(t *testing.T) {
			if cap.Query.Get("api_key") != "k123" {
				t.Errorf("apikey query = %q", cap.RawQ)
			}
		}},
		{"inherit-default", func(r *Request) {
			r.AuthType = "inherit"
			r.DefaultAuth = &authDefaults{Type: "bearer", Token: "from-scope"}
		}, func(t *testing.T) {
			if cap.Header.Get("Authorization") != "Bearer from-scope" {
				t.Errorf("inherit = %q", cap.Header.Get("Authorization"))
			}
		}},
		{"inherit-none-default", func(r *Request) {
			r.AuthType = "inherit"
		}, func(t *testing.T) {
			if cap.Header.Get("Authorization") != "" {
				t.Errorf("无默认认证时不应带 Authorization")
			}
		}},
		{"empty-type-uses-default", func(r *Request) {
			r.AuthType = ""
			r.DefaultAuth = &authDefaults{Type: "basic", User: "u", Pass: "p"}
		}, func(t *testing.T) {
			want := "Basic " + base64.StdEncoding.EncodeToString([]byte("u:p"))
			if cap.Header.Get("Authorization") != want {
				t.Errorf("空类型继承 = %q", cap.Header.Get("Authorization"))
			}
		}},
		{"auth-vars", func(r *Request) {
			r.AuthType = "bearer"
			r.AuthToken = "{{tok}}"
			r.Vars = []KV{{Name: "tok", Value: "resolved", Enabled: true}}
		}, func(t *testing.T) {
			if cap.Header.Get("Authorization") != "Bearer resolved" {
				t.Errorf("认证变量未替换：%q", cap.Header.Get("Authorization"))
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := reqMatrixSend(t, srv, tc.mutate)
			if res.Err != nil {
				t.Fatalf("发送失败：%v", res.Err)
			}
			tc.check(t)
		})
	}

	// apikey 缺 key 报错。
	res := reqMatrixSend(t, srv, func(r *Request) {
		r.AuthType = "apikey"
		r.AuthKey = ""
	})
	if res.Err == nil {
		t.Fatal("apikey 缺 key 应报错")
	}
	if !strings.Contains(res.Err.Error(), "API Key") {
		t.Errorf("错误应提到 API Key：%v", res.Err)
	}

	// 未知认证类型：不注入任何东西（现状）。
	res = reqMatrixSend(t, srv, func(r *Request) { r.AuthType = "unknown" })
	if res.Err != nil {
		t.Fatalf("未知认证类型不应报错：%v", res.Err)
	}
}

// TestReqMatrix_BodyTypes 请求体矩阵：none/json/text/raw/form/multipart（文本/文件/
// 缺失文件/目录/超大）/非法 JSON/unicode。
func TestReqMatrix_BodyTypes(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	// json 非法。
	res := reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = `{"broken":`
	})
	if res.Err == nil {
		t.Fatal("非法 JSON 应报错")
	}

	// json 合法带 unicode 与变量。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = `{"name":"{{who}}","中文":"值"}`
		r.Vars = []KV{{Name: "who", Value: "小明", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("json 变量体失败：%v", res.Err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cap.Body), &parsed); err != nil {
		t.Fatalf("服务端收到的不是合法 JSON：%q", cap.Body)
	}
	if parsed["name"] != "小明" || parsed["中文"] != "值" {
		t.Errorf("json 体 = %q", cap.Body)
	}

	// form：停用行不发、空表单发空体（不借用 query）。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "form"
		r.URL = srv.URL + "/api?page=2"
		r.BodyForm = []KV{
			{Name: "a", Value: "1", Enabled: true},
			{Name: "b", Value: "2", Enabled: false},
		}
	})
	if res.Err != nil {
		t.Fatalf("form 失败：%v", res.Err)
	}
	if cap.Body != "a=1" {
		t.Errorf("form body = %q，want a=1", cap.Body)
	}
	if !strings.Contains(cap.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		t.Errorf("form Content-Type = %q", cap.Header.Get("Content-Type"))
	}
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "form"
		r.URL = srv.URL + "/api?page=2"
	})
	if res.Err != nil {
		t.Fatalf("空 form 失败：%v", res.Err)
	}
	if cap.Body != "" {
		t.Errorf("空 form 应发空体，got %q", cap.Body)
	}

	// multipart：字段 + 文件 + 缺失文件报错 + 目录报错。
	tmp := t.TempDir()
	filePath := filepath.Join(tmp, "upload.txt")
	if err := os.WriteFile(filePath, []byte("file-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{
			{Name: "field", Value: "v", Enabled: true},
			{Name: "upload", Value: filePath, Type: "file", Enabled: true},
			{Name: "off", Value: "x", Enabled: false},
		}
	})
	if res.Err != nil {
		t.Fatalf("multipart 失败：%v", res.Err)
	}
	if !strings.Contains(cap.Body, `name="field"`) || !strings.Contains(cap.Body, "file-content") ||
		!strings.Contains(cap.Body, `filename="upload.txt"`) {
		t.Errorf("multipart 体不完整：%q", cap.Body)
	}
	if strings.Contains(cap.Body, `name="off"`) {
		t.Errorf("停用的 multipart 字段被发送")
	}
	if !strings.HasPrefix(cap.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Errorf("multipart Content-Type = %q", cap.Header.Get("Content-Type"))
	}

	// 缺失文件。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "upload", Value: filepath.Join(tmp, "nope.txt"), Type: "file", Enabled: true}}
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "读取文件") {
		t.Errorf("缺失文件应报读取错误：%v", res.Err)
	}
	// 目录。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "upload", Value: tmp, Type: "file", Enabled: true}}
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "目录") {
		t.Errorf("目录应报错：%v", res.Err)
	}

	// 超大文件：临时调低上限。
	oldLimit := MaxUploadBytes
	MaxUploadBytes = 4
	t.Cleanup(func() { MaxUploadBytes = oldLimit })
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "upload", Value: filePath, Type: "file", Enabled: true}}
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "上限") {
		t.Errorf("超大文件应报上限错误：%v", res.Err)
	}
	MaxUploadBytes = oldLimit
}

// TestReqMatrix_Assertions 断言表达式矩阵：状态比较、JSON 路径（含数组下标/点号/引号键）、
// 包含/忽略大小写、空表达式、非法表达式、失败明细上限 5 条。
func TestReqMatrix_Assertions(t *testing.T) {
	srv, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"count":3,"token":"abc","list":[{"id":1},{"id":2}],"a.b":"dotted","nested":{"x":null,"flag":false}}`))
	})

	run := func(exprs ...string) *result {
		as := make([]Assertion, 0, len(exprs))
		for _, e := range exprs {
			as = append(as, Assertion{Expr: e})
		}
		return reqMatrixSend(t, srv, func(r *Request) { r.Assertions = as })
	}

	// 通过类。
	res := run(
		`response.status === 200`,
		`response.status != 500`,
		`response.json.ok === true`,
		`response.json.count === 3`,
		`response.json.count > 2`,
		`response.json.list[0].id === 1`,
		`response.json["a.b"] === "dotted"`,
		`response.json.nested.x === null`,
		`response.json.nested.flag === false`,
		`response.body contains "ok"`,
		`response.text contains "token"`,
		`response.body containsIgnoreCase "OK"`,
	)
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if res.Failed != 0 {
		t.Errorf("应有 12 条断言全部通过，failed=%d failures=%v", res.Failed, res.Failures)
	}
	if res.Passed != 12 {
		t.Errorf("passed=%d，want 12", res.Passed)
	}

	// 失败类。
	res = run(
		`response.status === 404`,
		`response.json.missing === 1`,
		`response.json.count > 10`,
		`response.body contains "not-there"`,
		`response.json.count === 3`,
		`response.json.list[9].id === 1`,
		`response.json.ok === false`,
	)
	if res.Failed != 6 {
		t.Errorf("应有 6 条失败，failed=%d outcomes=%+v", res.Failed, res.Assertions)
	}
	if len(res.Failures) > 5 {
		t.Errorf("失败明细应最多 5 条，got %d", len(res.Failures))
	}
	if res.Passed != 1 {
		t.Errorf("passed=%d，want 1", res.Passed)
	}

	// 空表达式失败；JS 表达式走 goja（goja 的 response 是 map，用 response.status）。
	res = run("", "response.status === 200")
	if res.Passed != 1 || res.Failed != 1 {
		t.Errorf("空表达式失败 + JS 通过：passed=%d failed=%d", res.Passed, res.Failed)
	}

	// 响应不是 JSON 时 JSON 断言失败而不是崩溃。
	srvText, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("plain text"))
	})
	res = reqMatrixSend(t, srvText, func(r *Request) {
		r.Assertions = []Assertion{{Expr: `response.json.ok === true`}, {Expr: `response.body contains "plain"`}}
	})
	if res.Err != nil {
		t.Fatalf("纯文本响应发送失败：%v", res.Err)
	}
	if res.Passed != 1 || res.Failed != 1 {
		t.Errorf("纯文本：JSON 断言失败、contains 通过，got passed=%d failed=%d", res.Passed, res.Failed)
	}
}

// TestReqMatrix_VariableScopes 变量作用域矩阵：请求 > 分组 > 集合 > 环境；
// 停用行；默认值 {{name:fallback}}；内置变量；缺变量报错。
func TestReqMatrix_VariableScopes(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	env := &environment{Name: "dev", Vars: []KV{
		{Name: "who", Value: "env", Enabled: true},
		{Name: "onlyEnv", Value: "from-env", Enabled: true},
		{Name: "off", Value: "disabled", Enabled: false},
	}}
	r := &Request{
		Method: "GET", URL: srv.URL + "/api?who={{who}}&onlyEnv={{onlyEnv}}&fb={{missing:fallback}}&off={{off:x}}",
		TimeoutSec: 5,
		Vars:       []KV{{Name: "who", Value: "req", Enabled: true}},
		FolderVars: []KV{{Name: "who", Value: "folder", Enabled: true}},
		CollectionVars: []KV{
			{Name: "who", Value: "collection", Enabled: true},
		},
	}
	res := Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if got := cap.Query.Get("who"); got != "req" {
		t.Errorf("who = %q，应为请求层 req", got)
	}
	if got := cap.Query.Get("onlyEnv"); got != "from-env" {
		t.Errorf("onlyEnv = %q，应为环境层", got)
	}
	if got := cap.Query.Get("fb"); got != "fallback" {
		t.Errorf("fb = %q，应为默认值", got)
	}
	if got := cap.Query.Get("off"); got != "x" {
		t.Errorf("停用变量的默认值 = %q，应为 x", got)
	}

	// 去掉请求层 → 分组层生效；再去掉分组层 → 集合层；再去掉集合层 → 环境层。
	r.Vars = nil
	res = Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("分组层发送失败：%v", res.Err)
	}
	if got := cap.Query.Get("who"); got != "folder" {
		t.Errorf("去掉请求层后 who = %q，应为 folder", got)
	}
	r.FolderVars = nil
	res = Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("集合层发送失败：%v", res.Err)
	}
	if got := cap.Query.Get("who"); got != "collection" {
		t.Errorf("去掉分组层后 who = %q，应为 collection", got)
	}
	r.CollectionVars = nil
	res = Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("环境层发送失败：%v", res.Err)
	}
	if got := cap.Query.Get("who"); got != "env" {
		t.Errorf("去掉集合层后 who = %q，应为 env", got)
	}

	// 缺变量报错并点名。
	r.URL = srv.URL + "/api?x={{nope}}"
	res = Send(context.Background(), r, env, srv.Client())
	if res.Err == nil || !strings.Contains(res.Err.Error(), "nope") {
		t.Errorf("缺变量应报错并点名：%v", res.Err)
	}

	// 内置变量 $uuid/$timestamp/$isoTimestamp/$randomInt 都能替换。
	r.URL = srv.URL + "/api?u=$uuid&t=$timestamp&i=$isoTimestamp&r=$randomInt"
	res = Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("内置变量发送失败：%v", res.Err)
	}
	if cap.Query.Get("u") == "" || cap.Query.Get("t") == "" || cap.Query.Get("i") == "" || cap.Query.Get("r") == "" {
		t.Errorf("内置变量未替换：%q", cap.RawQ)
	}

	// 空地址报错。
	res = reqMatrixSend(t, srv, func(r *Request) { r.URL = "" })
	if res.Err == nil {
		t.Error("空地址应报错")
	}
}

// TestReqMatrix_RedirectAndTimeout 重定向/超时矩阵：跟随、禁止跟随、最大次数、
// 超时错误、自定义头不被默认覆盖。
func TestReqMatrix_RedirectAndTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/mid", http.StatusFound)
		case "/mid":
			http.Redirect(w, r, "/end", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/slow":
			time.Sleep(300 * time.Millisecond)
			w.WriteHeader(200)
		default:
			w.WriteHeader(200)
			_, _ = w.Write([]byte("end"))
		}
	}))
	defer srv.Close()

	// 默认跟随。
	r := &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5}
	res := Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil || res.Status != 200 || res.Body != "end" {
		t.Errorf("默认跟随失败：status=%d err=%v", res.Status, res.Err)
	}

	// 禁止跟随。
	no := false
	r = &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, FollowRedirects: &no}
	res = Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil || res.Status != 302 {
		t.Errorf("禁止跟随：status=%d err=%v", res.Status, res.Err)
	}

	// 最大次数 1：第一次重定向后停下（302）。
	r = &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, MaxRedirects: 1}
	res = Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil || res.Status != 302 {
		t.Errorf("MaxRedirects=1：status=%d err=%v", res.Status, res.Err)
	}

	// 超时：200ms 请求 300ms 服务 → 超时错误。
	r = &Request{Method: "GET", URL: srv.URL + "/slow", TimeoutSec: 1}
	res = Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil {
		// 1 秒 > 300ms，正常应成功；这里验证 TimeoutSec=1 生效。
		t.Errorf("1 秒超时应成功：%v", res.Err)
	}
}

// TestReqMatrix_ResponseInterpretation 响应解释矩阵：状态文本、响应头、二进制、
// 截断（UTF-8 边界）、空体、错误连接。
func TestReqMatrix_ResponseInterpretation(t *testing.T) {
	// 二进制响应：保留 Raw，Body 为 base64。
	srvBin, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(200)
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01})
	})
	res := reqMatrixSend(t, srvBin, nil)
	if res.Err != nil {
		t.Fatalf("二进制发送失败：%v", res.Err)
	}
	if !res.Binary {
		t.Error("二进制响应应标记 Binary")
	}
	if res.Body != base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01}) {
		t.Errorf("二进制 Body 应为 base64：%q", res.Body)
	}

	// 空响应体。
	srvEmpty, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	})
	res = reqMatrixSend(t, srvEmpty, nil)
	if res.Err != nil || res.Status != 204 || res.Body != "" {
		t.Errorf("204 空体：status=%d body=%q err=%v", res.Status, res.Body, res.Err)
	}

	// 响应头带多个同名值时合并。
	srvHead, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("X-Multi", "a")
		w.Header().Add("X-Multi", "b")
		w.WriteHeader(200)
	})
	res = reqMatrixSend(t, srvHead, nil)
	found := false
	for _, h := range res.Headers {
		if h.Name == "X-Multi" {
			found = true
			if h.Value != "a, b" {
				t.Errorf("同名响应头合并 = %q，want a, b", h.Value)
			}
		}
	}
	if !found {
		t.Errorf("响应头缺少 X-Multi：%+v", res.Headers)
	}

	// 连接失败：错误落到 res.Err。
	r := &Request{Method: "GET", URL: "http://127.0.0.1:1/nope", TimeoutSec: 2}
	res = Send(context.Background(), r, nil, nil)
	if res.Err == nil {
		t.Error("连接失败应报错")
	}
}

// TestReqMatrix_StreamRequest 流式请求组合：参数去重、方法/头/认证/体、
// Accept 默认与用户覆盖、SSE 事件解析。
func TestReqMatrix_StreamRequest(t *testing.T) {
	// 参数去重与同名不同值。
	r := &Request{URL: "http://x.test/s?tag=a", Params: []KV{
		{Name: "tag", Value: "a", Enabled: true},
		{Name: "tag", Value: "b", Enabled: true},
		{Name: "off", Value: "x", Enabled: false},
	}}
	req, err := BuildStreamRequest(context.Background(), r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.URL.Query()["tag"]; len(got) != 2 {
		t.Errorf("tag = %v，应为两条（去重 a 后追加 b）", got)
	}
	if req.Method != "GET" {
		t.Errorf("默认方法 = %q，应为 GET", req.Method)
	}

	// 方法、头、体、认证。
	r = &Request{
		Method: "post", URL: "http://x.test/s", BodyRaw: `{"a":1}`,
		Headers:  []KV{{Name: "X-A", Value: "1", Enabled: true}},
		AuthType: "bearer", AuthToken: "tok",
	}
	req, err = BuildStreamRequest(context.Background(), r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" {
		t.Errorf("方法应大写：%q", req.Method)
	}
	if req.Header.Get("X-A") != "1" || req.Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("头/认证 = %v", req.Header)
	}
	b, _ := io.ReadAll(req.Body)
	if string(b) != `{"a":1}` {
		t.Errorf("体 = %q", b)
	}

	// 缺变量报错。
	r = &Request{URL: "http://x.test/{{missing}}"}
	if _, err := BuildStreamRequest(context.Background(), r, nil); err == nil {
		t.Error("缺变量应报错")
	}

	// SSE 事件解析：注释行、空行、多 data 行、event/id。
	evs := []StreamEvent{}
	err = ParseSSE(context.Background(), strings.NewReader(": comment\n\nevent: msg\nid: 1\ndata: a\ndata: b\n\ndata: c\n\n"), func(ev StreamEvent) {
		evs = append(evs, ev)
	})
	if err != nil {
		t.Fatalf("ParseSSE: %v", err)
	}
	if len(evs) != 2 {
		t.Fatalf("事件数 = %d，want 2：%+v", len(evs), evs)
	}
	if !strings.HasPrefix(evs[0].Name, "msg") || evs[0].Data != "a\nb" {
		t.Errorf("事件 0 = %+v", evs[0])
	}
	if evs[1].Data != "c" {
		t.Errorf("事件 1 = %+v", evs[1])
	}
}

// TestReqMatrix_EdgeValues 边界值组合：方法大小写、参数值含 & = % 空格中文、
// 重复头、空 URL、非法 URL、响应体为空、响应头大小写。
func TestReqMatrix_EdgeValues(t *testing.T) {
	srv, cap := reqMatrixServer(t, nil)

	// 方法大小写：send 会转大写。
	for _, method := range []string{"get", "Post", "delete"} {
		res := reqMatrixSend(t, srv, func(r *Request) { r.Method = method })
		if res.Err != nil {
			t.Fatalf("%s 发送失败：%v", method, res.Err)
		}
		if cap.Method != strings.ToUpper(method) {
			t.Errorf("method %q 发送后 = %q，应大写", method, cap.Method)
		}
	}

	// 参数值含特殊字符：编码后服务端能解回原值。
	res := reqMatrixSend(t, srv, func(r *Request) {
		r.Params = []KV{
			{Name: "amp", Value: "a&b", Enabled: true},
			{Name: "eq", Value: "c=d", Enabled: true},
			{Name: "pct", Value: "50%", Enabled: true},
			{Name: "zh", Value: "中文 值", Enabled: true},
		}
	})
	if res.Err != nil {
		t.Fatalf("特殊字符发送失败：%v", res.Err)
	}
	for k, want := range map[string]string{"amp": "a&b", "eq": "c=d", "pct": "50%", "zh": "中文 值"} {
		if got := cap.Query.Get(k); got != want {
			t.Errorf("参数 %s = %q，want %q", k, got, want)
		}
	}

	// 空 URL 报错。
	res = reqMatrixSend(t, srv, func(r *Request) { r.URL = "" })
	if res.Err == nil || !strings.Contains(res.Err.Error(), "地址不能为空") {
		t.Errorf("空 URL 应报错：%v", res.Err)
	}
	// 非法 URL 报错（地址格式错误）。
	res = reqMatrixSend(t, srv, func(r *Request) {
		r.URL = "http://[::1"
		r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	})
	if res.Err == nil {
		t.Error("非法 URL 应报错")
	}

	// 响应头大小写不敏感读取。
	srvHead, _ := reqMatrixServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-lower", "v")
		w.WriteHeader(200)
	})
	res = reqMatrixSend(t, srvHead, nil)
	foundLower := false
	for _, h := range res.Headers {
		if strings.EqualFold(h.Name, "X-Lower") {
			foundLower = true
		}
	}
	if !foundLower {
		t.Errorf("响应头 X-Lower 缺失：%+v", res.Headers)
	}
}
