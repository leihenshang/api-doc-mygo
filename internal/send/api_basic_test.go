package Send

// 基础 API 请求能力：方法、参数、请求头、四种请求体、认证、变量、超时、重定向、
// 以及响应侧的字段解析、二进制、截断、连接失败。
//
// 全部用真实 httptest 服务与真实 client —— 这里要验的是「发出去的东西对不对」和
// 「收回来的东西解释得对不对」，打桩会把这些都绕过去。

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// echo is one request as the server saw it.
type echo struct {
	Method  string
	Path    string
	RawQ    string
	Query   url.Values
	Header  http.Header
	Body    string
	HasFile bool
	FileErr string
}

func echoServer(t *testing.T) (*httptest.Server, *echo) {
	t.Helper()
	got := &echo{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*got = echo{
			Method: r.Method, Path: r.URL.Path, RawQ: r.URL.RawQuery,
			Query: r.URL.Query(), Header: r.Header.Clone(), Body: string(body),
		}
		// body 已经读进内存了，所以 multipart 要从缓冲区解，不能再 ParseMultipartForm
		// （那会读到 EOF）。顺带记下字段与文件，供断言用。
		if ct := r.Header.Get("Content-Type"); strings.HasPrefix(ct, "multipart/form-data") {
			_, params, err := mime.ParseMediaType(ct)
			if err == nil {
				mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
				for {
					part, err := mr.NextPart()
					if err != nil {
						break
					}
					if part.FileName() != "" {
						got.HasFile = true
					}
					_, _ = io.Copy(io.Discard, part)
					_ = part.Close()
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Trace", "abc")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func sendTo(t *testing.T, srv *httptest.Server, mutate func(*Request)) *result {
	t.Helper()
	r := &Request{Method: "GET", URL: srv.URL + "/x", TimeoutSec: 5}
	if mutate != nil {
		mutate(r)
	}
	return Send(context.Background(), r, nil, srv.Client())
}

// TestHTTPMethods 覆盖常见方法都被原样发出，响应解释一致。
func TestHTTPMethods(t *testing.T) {
	srv, got := echoServer(t)
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		method := method
		t.Run(method, func(t *testing.T) {
			res := sendTo(t, srv, func(r *Request) { r.Method = method })
			if res.Err != nil {
				t.Fatalf("发送失败：%v", res.Err)
			}
			if got.Method != method {
				t.Errorf("服务端收到 %s，应为 %s", got.Method, method)
			}
			if res.Status != 200 || res.StatusText != "OK" {
				t.Errorf("状态 = %d %s", res.Status, res.StatusText)
			}
		})
	}
	// 空方法按 GET 处理，这是历史行为，别悄悄改成 POST。
	res := sendTo(t, srv, func(r *Request) { r.Method = "" })
	if res.Err != nil || got.Method != "GET" {
		t.Errorf("空方法应为 GET，实际 %s（%v）", got.Method, res.Err)
	}
}

// TestHEADRequest HEAD 有状态无正文。
func TestHEADRequest(t *testing.T) {
	srv, _ := echoServer(t)
	res := sendTo(t, srv, func(r *Request) { r.Method = "HEAD" })
	if res.Err != nil {
		t.Fatalf("HEAD 失败：%v", res.Err)
	}
	if res.Status != 200 || res.Body != "" {
		t.Errorf("HEAD 应 200 且无正文，实际 %d %q", res.Status, res.Body)
	}
}

// TestQueryParams 参数只拼启用的行；已有 query 保留；重名保留两份。
func TestQueryParams(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.URL = srv.URL + "/x?fixed=1"
		r.Params = []KV{
			{Name: "page", Value: "2", Enabled: true},
			{Name: "size", Value: "50", Enabled: false}, // 停用不该出现
			{Name: "tag", Value: "a", Enabled: true},
			{Name: "tag", Value: "b", Enabled: true},
			{Name: "", Value: "ignored", Enabled: true}, // 无名不上 URL
		}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if got.Query.Get("fixed") != "1" {
		t.Errorf("原有 query 被丢掉：%q", got.RawQ)
	}
	if got.Query.Get("page") != "2" {
		t.Errorf("page 没带上：%q", got.RawQ)
	}
	if got.Query.Has("size") {
		t.Errorf("停用参数仍被发出：%q", got.RawQ)
	}
	if vals := got.Query["tag"]; len(vals) != 2 || vals[0] != "a" || vals[1] != "b" {
		t.Errorf("重名参数应保留两份且有序，实际 %v", vals)
	}
}

// TestQueryParamsRawEncoding 关掉编码时参数原样拼接（值里带冒号、斜杠的场景）。
func TestQueryParamsRawEncoding(t *testing.T) {
	srv, got := echoServer(t)
	off := false
	res := sendTo(t, srv, func(r *Request) {
		r.EncodeURL = &off
		r.Params = []KV{{Name: "since", Value: "2026-12-05T10:00:00+08:00", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if !strings.Contains(got.RawQ, "since=2026-12-05T10:00:00+08:00") {
		t.Errorf("关闭编码后应原样拼接，实际 %q", got.RawQ)
	}
}

// TestHeadersAndContentType 自定义头生效、停用的不发、显式 Content-Type 优先于默认。
func TestHeadersAndContentType(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = `{"a":1}`
		r.Headers = []KV{
			{Name: "X-Custom", Value: "v1", Enabled: true},
			{Name: "X-Off", Value: "no", Enabled: false},
			{Name: "Content-Type", Value: "application/vnd.api+json", Enabled: true},
		}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if got.Header.Get("X-Custom") != "v1" {
		t.Errorf("自定义头没发出：%v", got.Header)
	}
	if got.Header.Get("X-Off") != "" {
		t.Errorf("停用的头被发出了")
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/vnd.api+json" {
		t.Errorf("Content-Type = %q，显式值应优先", ct)
	}
}

// TestBodyTypes 四种请求体的形态与默认 Content-Type。
func TestBodyTypes(t *testing.T) {
	srv, got := echoServer(t)
	cases := []struct {
		name    string
		mutate  func(*Request)
		wantCT  string
		wantSub string
	}{
		{"json", func(r *Request) { r.BodyType = "json"; r.BodyRaw = `{"n":1}` },
			"application/json", `{"n":1}`},
		{"text", func(r *Request) { r.BodyType = "text"; r.BodyRaw = "hello" }, "", "hello"},
		{"raw", func(r *Request) { r.BodyType = "raw"; r.BodyRaw = "a=1&b=2" }, "", "a=1&b=2"},
		{"form", func(r *Request) {
			r.BodyType = "form"
			r.BodyForm = []KV{{Name: "user", Value: "小明", Enabled: true}, {Name: "off", Value: "x", Enabled: false}}
		}, "application/x-www-form-urlencoded", "user="},
		{"none", func(r *Request) { r.BodyType = "none" }, "", ""},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			res := sendTo(t, srv, func(r *Request) {
				r.Method = "POST"
				c.mutate(r)
			})
			if res.Err != nil {
				t.Fatalf("发送失败：%v", res.Err)
			}
			if c.wantCT != "" && got.Header.Get("Content-Type") != c.wantCT {
				t.Errorf("Content-Type = %q，应为 %q", got.Header.Get("Content-Type"), c.wantCT)
			}
			if c.wantSub != "" && !strings.Contains(got.Body, c.wantSub) {
				t.Errorf("请求体 = %q，应含 %q", got.Body, c.wantSub)
			}
			if c.name == "none" && got.Body != "" {
				t.Errorf("none 不该有请求体，实际 %q", got.Body)
			}
			if c.name == "form" && strings.Contains(got.Body, "off=") {
				t.Errorf("停用的表单字段被发出：%q", got.Body)
			}
		})
	}
}

// TestMultipartField multipart 至少把普通字段编码成表单块。
func TestMultipartField(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "note", Value: "hello", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if !strings.Contains(got.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Errorf("multipart 的 Content-Type 不对：%q", got.Header.Get("Content-Type"))
	}
	if got.FileErr != "" {
		t.Errorf("服务端解析 multipart 失败：%s", got.FileErr)
	}
	if !strings.Contains(got.Body, `name="note"`) {
		t.Errorf("字段没编码进 multipart：%q", got.Body)
	}
}

// TestInvalidJSONBody 非法 JSON 在发送前就被拒，不该打到网络。
func TestInvalidJSONBody(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = `{"a":}`
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "JSON") {
		t.Fatalf("非法 JSON 应报错，实际 %v", res.Err)
	}
	if got.Method != "" {
		t.Error("非法 JSON 不该发到网络")
	}
}

// TestAuthModes 四种认证各自落在正确的位置。
func TestAuthModes(t *testing.T) {
	srv, got := echoServer(t)

	// basic
	_ = sendTo(t, srv, func(r *Request) {
		r.AuthType, r.AuthUser, r.AuthPass = "basic", "u", "p"
	})
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("u:p"))
	if got.Header.Get("Authorization") != want {
		t.Errorf("basic 头 = %q，应为 %q", got.Header.Get("Authorization"), want)
	}

	// bearer
	_ = sendTo(t, srv, func(r *Request) { r.AuthType, r.AuthToken = "bearer", "tok-1" })
	if got.Header.Get("Authorization") != "Bearer tok-1" {
		t.Errorf("bearer 头 = %q", got.Header.Get("Authorization"))
	}

	// apikey in header
	_ = sendTo(t, srv, func(r *Request) {
		r.AuthType, r.AuthKey, r.AuthValue, r.AuthIn = "apikey", "X-API-Key", "k1", "header"
	})
	if got.Header.Get("X-API-Key") != "k1" {
		t.Errorf("apikey 头没发出：%v", got.Header)
	}

	// apikey in query
	_ = sendTo(t, srv, func(r *Request) {
		r.AuthType, r.AuthKey, r.AuthValue, r.AuthIn = "apikey", "api_key", "k2", "query"
	})
	if got.Query.Get("api_key") != "k2" {
		t.Errorf("apikey 没进 query：%q", got.RawQ)
	}

	// 名称为空要报错，而不是发一个空头
	res := sendTo(t, srv, func(r *Request) {
		r.AuthType, r.AuthKey, r.AuthValue, r.AuthIn = "apikey", "", "v", "header"
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "API Key") {
		t.Errorf("空 API Key 名应报错，实际 %v", res.Err)
	}

	// inherit：请求自身没设类型时用集合默认
	req := &Request{Method: "GET", URL: srv.URL + "/x", TimeoutSec: 5,
		DefaultAuth: &authDefaults{Type: "bearer", Token: "from-collection"}}
	res = Send(context.Background(), req, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("inherit 发送失败：%v", res.Err)
	}
	if got.Header.Get("Authorization") != "Bearer from-collection" {
		t.Errorf("继承的认证没生效：%q", got.Header.Get("Authorization"))
	}
}

// TestVariableResolution 变量替换与缺变量报错。
func TestVariableResolution(t *testing.T) {
	srv, got := echoServer(t)
	env := &environment{Name: "dev", Vars: []KV{{Name: "host", Value: srv.URL, Enabled: true}}}
	req := &Request{Method: "GET", URL: "{{host}}/v1/x", TimeoutSec: 5,
		Vars:   []KV{{Name: "who", Value: "me", Enabled: true}},
		Params: []KV{{Name: "u", Value: "{{who}}", Enabled: true}}}
	res := Send(context.Background(), req, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("变量替换后发送失败：%v", res.Err)
	}
	if got.Path != "/v1/x" || got.Query.Get("u") != "me" {
		t.Errorf("变量没生效：path=%q query=%q", got.Path, got.RawQ)
	}

	// 缺变量：应在发送前拦下并说清缺哪个
	bad := &Request{Method: "GET", URL: "{{nope}}/x", TimeoutSec: 5}
	res = Send(context.Background(), bad, env, srv.Client())
	if res.Err == nil || !strings.Contains(res.Err.Error(), "nope") {
		t.Fatalf("缺变量应报错并点名，实际 %v", res.Err)
	}
}

// TestTimeout 超时表现为错误，而不是挂着。
func TestTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("late"))
	}))
	defer slow.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	res := Send(ctx, &Request{Method: "GET", URL: slow.URL, TimeoutSec: 5}, nil, slow.Client())
	if res.Err == nil {
		t.Fatal("超时应有错误")
	}
	if res.Status != 0 {
		t.Errorf("超时不该有状态码，实际 %d", res.Status)
	}
}

// TestRedirects 默认跟随；关掉时把 302 原样报回来。
func TestRedirects(t *testing.T) {
	var hit int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/from" {
			hit++
			http.Redirect(w, r, "/to", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"at":"to"}`))
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL + "/from", TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil || res.Status != 200 || !strings.Contains(res.Body, `"at":"to"`) {
		t.Fatalf("默认应跟随重定向：%d %v %q", res.Status, res.Err, res.Body)
	}

	no := false
	res = Send(context.Background(), &Request{Method: "GET", URL: srv.URL + "/from", TimeoutSec: 5,
		FollowRedirects: &no}, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("不跟随发送失败：%v", res.Err)
	}
	if res.Status != 302 {
		t.Errorf("不跟随时状态应为 302，实际 %d", res.Status)
	}
	if hit < 2 {
		t.Errorf("重定向端点被访问 %d 次，应至少 2 次", hit)
	}
}

// TestResponseFields 响应侧各字段是否被正确解释。
func TestResponseFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Add("X-Multi", "a")
		w.Header().Add("X-Multi", "b")
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":7}`))
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "POST", URL: srv.URL + "/x", TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if res.Status != 201 || res.StatusText != "Created" {
		t.Errorf("状态 = %d %q", res.Status, res.StatusText)
	}
	if res.ContentType != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", res.ContentType)
	}
	if res.Body != `{"id":7}` {
		t.Errorf("正文 = %q", res.Body)
	}
	if res.Size != len(`{"id":7}`) {
		t.Errorf("Size = %d，应为 %d", res.Size, len(`{"id":7}`))
	}
	if res.Proto == "" || !strings.HasPrefix(res.Proto, "HTTP/") {
		t.Errorf("Proto = %q", res.Proto)
	}
	if res.Duration <= 0 {
		t.Errorf("Duration = %v", res.Duration)
	}
	if string(res.Raw) != `{"id":7}` {
		t.Errorf("Raw 与正文不一致：%q", res.Raw)
	}
	// 同名多值头合并成一行，顺序稳定。
	var multi string
	for _, h := range res.Headers {
		if h.Name == "X-Multi" {
			multi = h.Value
		}
	}
	if multi != "a, b" {
		t.Errorf("多值头 = %q，应为 %q", multi, "a, b")
	}
}

// TestBinaryResponse 二进制响应以 base64 进 Body，原始字节留在 Raw。
func TestBinaryResponse(t *testing.T) {
	payload := []byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if !res.Binary {
		t.Fatal("image/png 应标记为二进制")
	}
	if res.Body != base64.StdEncoding.EncodeToString(payload) {
		t.Errorf("Body 应是 base64：%q", res.Body)
	}
	if string(res.Raw) != string(payload) {
		t.Errorf("Raw 应保留原始字节：%v", res.Raw)
	}
}

// TestResponseTruncation 超过上限时截断并标记，而不是把内存吃光。
func TestResponseTruncation(t *testing.T) {
	old := MaxResponseBytes
	MaxResponseBytes = 16
	defer func() { MaxResponseBytes = old }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if !res.Truncated {
		t.Error("超上限应标记 Truncated")
	}
	if len(res.Raw) != 16 || len(res.Body) != 16 {
		t.Errorf("应只保留 16 字节，实际 raw=%d body=%d", len(res.Raw), len(res.Body))
	}
}

// TestConnectionError 连不上时是错误，不是空响应。
func TestConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close() // 关掉再发

	res := Send(context.Background(), &Request{Method: "GET", URL: url, TimeoutSec: 2}, nil,
		&http.Client{Timeout: 2 * time.Second})
	if res.Err == nil {
		t.Fatal("连接失败应有错误")
	}
	if res.Status != 0 || res.Body != "" {
		t.Errorf("失败时不该有状态码或正文：%d %q", res.Status, res.Body)
	}
}

// TestInsecureTLS 自签证书默认失败，开 InsecureSSL 后成功。
func TestInsecureTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tls":true}`))
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil,
		&http.Client{Timeout: 5 * time.Second})
	if res.Err == nil {
		t.Fatal("自签证书默认应失败")
	}

	insecure := &http.Client{Timeout: 5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec
	res = Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, insecure)
	if res.Err != nil || res.Status != 200 {
		t.Fatalf("跳过校验后应成功：%d %v", res.Status, res.Err)
	}
	if res.TLS == "" {
		t.Error("TLS 版本应被记录")
	}
}

// TestAssertionsRun 断言在发送后立即评估（这里只验最基础的两类）。
func TestAssertionsRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"id":7}}`))
	}))
	defer srv.Close()

	res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5,
		Assertions: []Assertion{
			{Name: "状态", Expr: "response.status === 200"},
			{Name: "路径", Expr: `response.json.data.id == 7`},
			{Name: "故意失败", Expr: "response.status === 500"},
		}}, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if res.Passed != 2 || res.Failed != 1 {
		t.Errorf("通过/失败 = %d/%d，应为 2/1", res.Passed, res.Failed)
	}
	if len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "故意失败") {
		t.Errorf("失败项应说明哪条规则：%v", res.Failures)
	}
	// 逐条结果也要留下，供响应区展示。
	if len(res.Assertions) != 3 {
		t.Errorf("Assertions = %d 条，应为 3", len(res.Assertions))
	}
}

// TestPostScriptError 后置脚本失败只记 ScriptErr，不影响响应本身。
func TestPostScriptError(t *testing.T) {
	srv, _ := echoServer(t)
	res := sendTo(t, srv, func(r *Request) { r.ScriptPost = "throw new Error('boom')" })
	if res.Err != nil {
		t.Fatalf("后置脚本失败不该算请求失败：%v", res.Err)
	}
	if res.ScriptErr == "" {
		t.Error("ScriptErr 应记录脚本错误")
	}
	if res.Status != 200 {
		t.Errorf("响应本身应完好，状态 %d", res.Status)
	}
}

// TestFormEmptyBodyDoesNotBorrowParams 表单体为空时发送空体，不再用 query 参数填充。
//
// 这是有意的行为变更：旧实现把 Params 当成表单字段发出去，用户选了「form」
// 却没填任何表单时，服务端收到的却是查询参数，与界面上看到的不一致。
// 参数仍照常出现在 URL 上，只是不再冒充表单体。
func TestFormEmptyBodyDoesNotBorrowParams(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "form"
		r.BodyForm = nil
		r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if strings.Contains(got.Body, "a=1") {
		t.Errorf("表单体不应借用查询参数，实际 %q", got.Body)
	}
	// 参数仍照常出现在 URL 上。
	if !strings.Contains(got.RawQ, "a=1") {
		t.Errorf("参数应在 URL 上，实际 %q", got.RawQ)
	}
}

// TestJSONBodyUnicode 中文与转义不被破坏。
func TestJSONBodyUnicode(t *testing.T) {
	srv, got := echoServer(t)
	const body = `{"name":"小明","emoji":"\u2713"}`
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "json"
		r.BodyRaw = body
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	var decoded map[string]string
	if err := json.Unmarshal([]byte(got.Body), &decoded); err != nil {
		t.Fatalf("服务端收到的不是合法 JSON：%q", got.Body)
	}
	if decoded["name"] != "小明" {
		t.Errorf("中文被破坏：%q", decoded["name"])
	}
}

// TestAssertionSyntax 把引擎实际认的表达式钉住：支持的写法、越界与不支持的写法。
// 写成表格是因为这里最容易记错 —— 直觉会写 `status == 200`，实际要 `response.status === 200`。
func TestAssertionSyntax(t *testing.T) {
	res := &result{Status: 200, StatusText: "OK", Body: `{"code":0,"data":{"id":7,"name":"小明"}}`,
		Headers: []KV{{Name: "Content-Type", Value: "application/json"}}}
	cases := []struct {
		expr string
		pass bool
	}{
		{"response.status === 200", true},
		{"response.status == 200", true},
		{"response.status >= 200", true},
		{"response.status != 500", true},
		{"response.status === 404", false},
		{`response.body contains "小明"`, true},
		{`response.text contains "not-there"`, false},
		{"response.json.code == 0", true},
		{"response.json.data.id == 7", true},
		{`response.json.data.name == "小明"`, true},
		{"response.json.data.missing == 1", false},
	}
	for _, c := range cases {
		c := c
		t.Run(c.expr, func(t *testing.T) {
			pass, detail := EvalAssertion(res, c.expr)
			if pass != c.pass {
				t.Fatalf("%s：结果 %v，应为 %v（detail=%q）", c.expr, pass, c.pass, detail)
			}
			if !pass && detail == "" {
				t.Errorf("%s：失败时应给出原因", c.expr)
			}
		})
	}

	// 空表达式与请求本身的错误都要说清楚，不能算「通过」。
	if pass, _ := EvalAssertion(res, "   "); pass {
		t.Error("空表达式不该通过")
	}
	failed := &result{Err: io.EOF}
	if pass, detail := EvalAssertion(failed, "response.status === 200"); pass || detail == "" {
		t.Error("请求失败时断言应失败并带原因")
	}
}

// TestMultipartFileUpload 文件字段走 multipart 文件部分，而不是普通文本字段。
func TestMultipartFileUpload(t *testing.T) {
	srv, got := echoServer(t)
	dir := t.TempDir()
	path := dir + "/note.txt"
	if err := os.WriteFile(path, []byte("hello-file"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{
			{Name: "meta", Value: "v", Enabled: true},
			{Name: "file", Value: path, Enabled: true, Type: "file"},
		}
	})
	if res.Err != nil {
		t.Fatalf("上传失败：%v", res.Err)
	}
	if !got.HasFile {
		t.Errorf("服务端没收到文件部分，body=%q", got.Body)
	}
	if !strings.Contains(got.Body, "hello-file") || !strings.Contains(got.Body, `filename="note.txt"`) {
		t.Errorf("文件内容或文件名没进 multipart：%q", got.Body)
	}

	// 文件不存在要在发送前报错并说明是哪个字段。
	bad := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "file", Value: dir + "/nope.bin", Enabled: true, Type: "file"}}
	})
	if bad.Err == nil || !strings.Contains(bad.Err.Error(), "nope.bin") {
		t.Errorf("文件不存在应报错并点名，实际 %v", bad.Err)
	}

	// 单文件超限也要拦下（把上限临时调小，避免真的写大文件）。
	old := MaxUploadBytes
	MaxUploadBytes = 4
	defer func() { MaxUploadBytes = old }()
	big := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "multipart"
		r.BodyForm = []KV{{Name: "file", Value: path, Enabled: true, Type: "file"}}
	})
	if big.Err == nil || !strings.Contains(big.Err.Error(), "上限") {
		t.Errorf("超过单文件上限应报错，实际 %v", big.Err)
	}
}

// TestParamsAlreadyInURLAreNotDuplicated 界面会把参数写进地址栏，所以发送时
// 不能盲目再拼一遍 —— 曾经因此发出 ?page=2&page=2。
func TestParamsAlreadyInURLAreNotDuplicated(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.URL = srv.URL + "/x?page=2"
		r.Params = []KV{{Name: "page", Value: "2", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if vals := got.Query["page"]; len(vals) != 1 || vals[0] != "2" {
		t.Errorf("page = %v，应只有一份（原始 %q）", vals, got.RawQ)
	}

	// 同名但不同值仍要各自保留：URL 里的 a 不该吞掉参数表里的 b。
	res = sendTo(t, srv, func(r *Request) {
		r.URL = srv.URL + "/x?tag=a"
		r.Params = []KV{
			{Name: "tag", Value: "a", Enabled: true},
			{Name: "tag", Value: "b", Enabled: true},
		}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if vals := got.Query["tag"]; len(vals) != 2 || vals[0] != "a" || vals[1] != "b" {
		t.Errorf("tag = %v，应为 [a b]（原始 %q）", vals, got.RawQ)
	}
}
