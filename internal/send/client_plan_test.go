package Send

// 压测发送入口：与普通发送共用组装、计划可重复执行、Cookie 隔离、
// 不跑脚本断言、响应体上限与失败分类。

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// planFor 用普通发送同样的入参构建计划，测试里最常用的那一步。
func planFor(t *testing.T, r *Request, client *http.Client) *Plan {
	t.Helper()
	plan, err := BuildPlan(r, nil, r.Vars, client)
	if err != nil {
		t.Fatalf("构建发送计划失败：%v", err)
	}
	return plan
}

// TestPlanBuildsTheSameRequestAsSend 是这一层最重要的契约：计划发出的东西
// 与普通发送逐项相同（方法、地址、查询参数、请求头、请求体）。
func TestPlanBuildsTheSameRequestAsSend(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *Request)
	}{
		{"带参数与请求头", func(r *Request) {
			r.URL += "?fixed=1"
			r.Params = []KV{
				{Name: "page", Value: "2", Enabled: true},
				{Name: "tag", Value: "a", Enabled: true},
				{Name: "tag", Value: "b", Enabled: true},
				{Name: "off", Value: "x", Enabled: false},
				{Name: "", Value: "no-name", Enabled: true},
			}
			r.Headers = []KV{
				{Name: "X-Custom", Value: "v1", Enabled: true},
				{Name: "X-Off", Value: "no", Enabled: false},
			}
		}},
		{"查询里已有的参数不重复", func(r *Request) {
			r.URL += "?page=2"
			r.Params = []KV{{Name: "page", Value: "2", Enabled: true}}
		}},
		{"Bearer 认证", func(r *Request) {
			r.Method = "POST"
			r.BodyType = "json"
			r.BodyRaw = `{"a":1}`
			r.AuthType = "bearer"
			r.AuthToken = "tok-123"
			r.Headers = []KV{{Name: "X-Trace", Value: "t", Enabled: true}}
		}},
		{"Basic 认证", func(r *Request) {
			r.AuthType = "basic"
			r.AuthUser = "u"
			r.AuthPass = "p"
		}},
		{"API Key 走查询参数", func(r *Request) {
			r.AuthType = "apikey"
			r.AuthKey = "k"
			r.AuthValue = "v"
			r.AuthIn = "query"
		}},
		{"表单体", func(r *Request) {
			r.Method = "POST"
			r.BodyType = "form"
			r.BodyForm = []KV{{Name: "name", Value: "小明", Enabled: true}}
		}},
		{"文本体与变量", func(r *Request) {
			r.Method = "PUT"
			r.BodyType = "text"
			r.BodyRaw = "hello {{who}}"
			r.Vars = []KV{{Name: "who", Value: "世界", Enabled: true}}
		}},
		{"关掉参数编码", func(r *Request) {
			off := false
			r.EncodeURL = &off
			r.Params = []KV{{Name: "since", Value: "2026-12-05T10:00:00+08:00", Enabled: true}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, got := echoServer(t)
			mk := func() *Request {
				r := &Request{Method: "GET", URL: srv.URL + "/x", TimeoutSec: 5}
				c.mutate(r)
				return r
			}
			want := Send(context.Background(), mk(), nil, srv.Client())
			if want.Err != nil {
				t.Fatalf("普通发送失败：%v", want.Err)
			}
			normal := *got

			plan := planFor(t, mk(), srv.Client())
			res := SendPlan(context.Background(), plan)
			if res.Kind != FailNone || res.Status != 200 {
				t.Fatalf("计划执行失败：kind=%q status=%d err=%v", res.Kind, res.Status, res.Err)
			}
			if !reflect.DeepEqual(normal, *got) {
				t.Errorf("计划发出的请求与普通发送不一致\n普通：%+v\n计划：%+v", normal, *got)
			}
			if c.name != "API Key 走查询参数" && plan.URL != want.URL {
				t.Errorf("计划地址 = %q，普通发送 = %q", plan.URL, want.URL)
			}
		})
	}
}

// TestPlanResolvesVariablesOnce 变量只在构建计划时解析一次，之后每次执行
// 都用同一份：uuid 这类每次解析都会变的变量在多次执行中保持不变。
func TestPlanResolvesVariablesOnce(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(buf), r.URL.RawQuery)
		mu.Unlock()
		w.WriteHeader(200)
	}))
	t.Cleanup(srv.Close)

	r := &Request{
		Method: "POST", URL: srv.URL + "/x", TimeoutSec: 5, BodyType: "json",
		BodyRaw: `{"id":"{{uuid}}","n":"{{n}}"}`,
		Vars:    []KV{{Name: "n", Value: "42", Enabled: true}},
	}
	plan := planFor(t, r, srv.Client())
	for i := 0; i < 3; i++ {
		if res := SendPlan(context.Background(), plan); res.Kind != FailNone {
			t.Fatalf("第 %d 次执行失败：%v", i+1, res.Err)
		}
	}
	if len(bodies) != 6 {
		t.Fatalf("服务端收到 %d 条记录，应为 6", len(bodies))
	}
	for i := 2; i < len(bodies); i += 2 {
		if bodies[i] != bodies[0] {
			t.Errorf("第 %d 次请求体 = %s，应与第一次 %s 相同", i/2+1, bodies[i], bodies[0])
		}
	}
	if !strings.Contains(bodies[0], `"n":"42"`) {
		t.Errorf("变量没被解析：%s", bodies[0])
	}
	if strings.Contains(bodies[0], "{{") {
		t.Errorf("请求体里还留着占位符：%s", bodies[0])
	}
	// 重新构建计划会重新解析，所以 uuid 换了一个。
	other := planFor(t, &Request{
		Method: "POST", URL: srv.URL + "/x", TimeoutSec: 5, BodyType: "json",
		BodyRaw: `{"id":"{{uuid}}"}`,
	}, srv.Client())
	if string(other.Body) == string(plan.Body) {
		t.Fatal("重新构建计划应重新解析 uuid")
	}
}

// TestPlanSkipsScriptsAndAssertions 压测不跑前后脚本、不跑断言：
// 靠脚本补出来的变量在计划里就是缺变量，后置脚本与断言不会影响结果。
func TestPlanSkipsScriptsAndAssertions(t *testing.T) {
	srv, _ := echoServer(t)
	r := &Request{
		Method: "GET", URL: srv.URL + "/{{token}}", TimeoutSec: 5,
		ScriptPre: `bru.setVar("token", "abc")`,
	}
	if res := Send(context.Background(), r, nil, srv.Client()); res.Err != nil {
		t.Fatalf("普通发送应跑前置脚本成功：%v", res.Err)
	}
	if _, err := BuildPlan(r, nil, r.Vars, srv.Client()); err == nil {
		t.Fatal("计划构建不应运行前置脚本，缺变量必须报错")
	}

	r2 := &Request{
		Method: "GET", URL: srv.URL + "/x", TimeoutSec: 5,
		ScriptPost: `throw new Error("post must not run")`,
		Assertions: []Assertion{{Expr: "response.status === 500"}},
	}
	normal := Send(context.Background(), r2, nil, srv.Client())
	if normal.Err != nil || normal.ScriptErr == "" || normal.Failed != 1 {
		t.Fatalf("普通发送应记录后置脚本错误与断言失败：err=%v scriptErr=%q failed=%d",
			normal.Err, normal.ScriptErr, normal.Failed)
	}
	res := SendPlan(context.Background(), planFor(t, r2, srv.Client()))
	if res.Kind != FailNone || res.Status != 200 || res.Err != nil {
		t.Errorf("压测执行不应受脚本与断言影响：kind=%q status=%d err=%v", res.Kind, res.Status, res.Err)
	}
}

// TestPlanKeepsCookiesIsolated 压测用独立的 Cookie 容器：开始前只复制对目标
// 有效的 Cookie，压测中服务器下发的只进这份副本，原来的容器与磁盘都不动。
func TestPlanKeepsCookiesIsolated(t *testing.T) {
	var gotCookies []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotCookies = append(gotCookies, r.Header.Get("Cookie"))
		mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "from-server", Path: "/"})
		w.WriteHeader(200)
	}))
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL + "/orders")
	if err != nil {
		t.Fatal(err)
	}

	src := NewCookieJar(false, "")
	src.SetCookies(target, []*http.Cookie{
		{Name: "keep", Value: "1"},
		{Name: "other", Value: "x", Domain: "example.com"},
	})
	srcBefore := src.Count()

	client := srv.Client()
	client.Jar = IsolatedJar(src, target)
	if client.Jar == src {
		t.Fatal("压测必须用独立的 Cookie 容器")
	}
	if jar, ok := client.Jar.(*CookieJar); ok && jar.Persists() {
		t.Error("压测的 Cookie 容器不应写盘")
	}
	r := &Request{Method: "GET", URL: srv.URL + "/orders", TimeoutSec: 5}
	plan := planFor(t, r, client)
	for i := 0; i < 2; i++ {
		if res := SendPlan(context.Background(), plan); res.Kind != FailNone {
			t.Fatalf("第 %d 次执行失败：%v", i+1, res.Err)
		}
	}
	if len(gotCookies) != 2 {
		t.Fatalf("服务端收到 %d 次请求，应为 2", len(gotCookies))
	}
	if !strings.Contains(gotCookies[0], "keep=1") {
		t.Errorf("第一次请求没带上原有 Cookie：%q", gotCookies[0])
	}
	if strings.Contains(gotCookies[0], "other=") {
		t.Errorf("别的域名的 Cookie 不该被复制：%q", gotCookies[0])
	}
	if !strings.Contains(gotCookies[1], "session=from-server") {
		t.Errorf("第二次请求应带上压测中下发的 Cookie：%q", gotCookies[1])
	}
	if src.Count() != srcBefore {
		t.Errorf("原 Cookie 容器被改动：%d → %d", srcBefore, src.Count())
	}
	if cookies := src.Cookies(target); len(cookies) != 1 || cookies[0].Name != "keep" {
		t.Errorf("原容器的 Cookie 被替换：%v", cookies)
	}
}

// TestPlanDoesNotMutateClient 计划用副本改 TLS 与重定向规则，传入的客户端不变。
func TestPlanDoesNotMutateClient(t *testing.T) {
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	t.Cleanup(tlsSrv.Close)
	target := tlsSrv.URL + "/x"
	client, err := NewHTTPClient(ClientOptions{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	origCheck := client.CheckRedirect
	origTransport := client.Transport

	insecure := true
	noFollow := false
	r := &Request{
		Method: "GET", URL: target, TimeoutSec: 5,
		InsecureSSL: &insecure, FollowRedirects: &noFollow,
	}
	plan := planFor(t, r, client)
	if client.CheckRedirect == nil || client.Transport != origTransport {
		t.Fatal("构建计划时改动了传入的客户端")
	}
	if reflect.ValueOf(client.CheckRedirect).Pointer() != reflect.ValueOf(origCheck).Pointer() {
		t.Error("传入客户端的重定向规则被换掉了")
	}
	// 原客户端不认自签证书，所以计划能发通就说明用的是副本。
	if res := SendPlan(context.Background(), plan); res.Kind != FailNone || res.Status != 200 {
		t.Fatalf("计划执行失败：kind=%q status=%d err=%v", res.Kind, res.Status, res.Err)
	}
	if res := Send(context.Background(), &Request{Method: "GET", URL: target, TimeoutSec: 5}, nil, client); res.Err == nil {
		t.Error("原客户端应仍然拒绝自签证书")
	}
}

// TestPlanRedirectRules 不跟随重定向时 3xx 原样返回，跟随时按最终状态码。
func TestPlanRedirectRules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			w.WriteHeader(204)
			return
		}
		http.Redirect(w, r, "/final", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	client := srv.Client()

	noFollow := false
	plan := planFor(t, &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, FollowRedirects: &noFollow}, client)
	if res := SendPlan(context.Background(), plan); res.Status != 302 || res.Kind != FailNone {
		t.Errorf("不跟随重定向应返回 302，实际 status=%d kind=%q", res.Status, res.Kind)
	}
	follow := true
	plan = planFor(t, &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, FollowRedirects: &follow}, client)
	if res := SendPlan(context.Background(), plan); res.Status != 204 || res.Kind != FailNone {
		t.Errorf("跟随重定向应按最终状态码，实际 status=%d kind=%q", res.Status, res.Kind)
	}
	if client.CheckRedirect != nil {
		t.Error("传入的重定向规则被改动了")
	}
}

// TestPlanBodyStopsAtOneMiB 响应体读到丢弃，最多 1 MiB；短正文读多少算多少。
func TestPlanBodyStopsAtOneMiB(t *testing.T) {
	block := make([]byte, 1<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			for i := 0; i < 3; i++ {
				if _, err := w.Write(block); err != nil {
					return
				}
			}
		default:
			_, _ = w.Write([]byte("0123456789"))
		}
	}))
	t.Cleanup(srv.Close)
	plan := planFor(t, &Request{Method: "GET", URL: srv.URL + "/big", TimeoutSec: 5}, srv.Client())
	res := SendPlan(context.Background(), plan)
	if res.Kind != FailNone || res.Err != nil {
		t.Fatalf("超过 1 MiB 仍应算完成：kind=%q err=%v", res.Kind, res.Err)
	}
	if res.Status != 200 {
		t.Errorf("状态 = %d", res.Status)
	}
	if res.Bytes != MaxPlanBodyBytes {
		t.Errorf("读取字节 = %d，应为 %d", res.Bytes, MaxPlanBodyBytes)
	}
	if res.Elapsed <= 0 {
		t.Error("耗时应大于 0")
	}

	small := planFor(t, &Request{Method: "GET", URL: srv.URL + "/small", TimeoutSec: 5}, srv.Client())
	res = SendPlan(context.Background(), small)
	if res.Bytes != 10 || res.Status != 200 || res.Kind != FailNone {
		t.Errorf("短正文读取字节 = %d 状态 = %d kind = %q", res.Bytes, res.Status, res.Kind)
	}
}

// TestPlanTimeoutIsNotCancel 请求级超时算超时失败，手动取消算取消，两者可区分。
func TestPlanTimeoutIsNotCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })

	timeoutPlan := planFor(t, &Request{Method: "GET", URL: srv.URL + "/slow", TimeoutSec: 1}, srv.Client())
	timeoutRes := SendPlan(context.Background(), timeoutPlan)
	if timeoutRes.Kind != FailTimeout {
		t.Errorf("超时应记为 timeout，实际 %q（%v）", timeoutRes.Kind, timeoutRes.Err)
	}
	if timeoutRes.Status != 0 {
		t.Errorf("超时不应有状态码，实际 %d", timeoutRes.Status)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	cancelRes := SendPlan(ctx, planFor(t, &Request{Method: "GET", URL: srv.URL + "/slow", TimeoutSec: 30}, srv.Client()))
	if cancelRes.Kind != FailCancelled {
		t.Errorf("手动取消应记为 cancelled，实际 %q（%v）", cancelRes.Kind, cancelRes.Err)
	}
	if cancelRes.Elapsed > time.Second {
		t.Errorf("取消耗时 = %v，应立即返回", cancelRes.Elapsed)
	}
}

// TestPlanClassifiesFailures 连接不上与读取中断各有自己的分类。
func TestPlanClassifiesFailures(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := closed.URL
	closed.Close()

	res := SendPlan(context.Background(), planFor(t, &Request{Method: "GET", URL: deadURL + "/x", TimeoutSec: 5}, nil))
	if res.Kind != FailConnect {
		t.Errorf("连接被拒绝应记为 connect，实际 %q（%v）", res.Kind, res.Err)
	}

	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			return
		}
		_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nhello"))
		_ = conn.Close()
	}))
	t.Cleanup(cut.Close)
	res = SendPlan(context.Background(), planFor(t, &Request{Method: "GET", URL: cut.URL + "/x", TimeoutSec: 5}, cut.Client()))
	if res.Kind != FailInterrupted {
		t.Errorf("读到一半断开应记为 interrupted，实际 %q（%v）", res.Kind, res.Err)
	}
	if res.Status != 200 {
		t.Errorf("已收到响应头，状态应为 200，实际 %d", res.Status)
	}
}

// TestPlanRunsConcurrently 一份计划可以被多个协程同时执行。
func TestPlanRunsConcurrently(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	plan := planFor(t, &Request{Method: "POST", URL: srv.URL + "/x", TimeoutSec: 5, BodyType: "json", BodyRaw: `{"a":1}`}, srv.Client())

	const n = 20
	var wg sync.WaitGroup
	results := make([]PlanResult, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = SendPlan(context.Background(), plan)
		}(i)
	}
	wg.Wait()
	if hits.Load() != n {
		t.Errorf("服务端收到 %d 次请求，应为 %d", hits.Load(), n)
	}
	for i, res := range results {
		if res.Kind != FailNone || res.Status != 200 {
			t.Errorf("第 %d 个执行失败：kind=%q status=%d err=%v", i, res.Kind, res.Status, res.Err)
		}
	}
}

// TestPlanReportsBuildErrors 地址不合法、缺变量、请求体不合法在构建计划时就报错，
// 不发任何请求。
func TestPlanReportsBuildErrors(t *testing.T) {
	srv, _ := echoServer(t)
	cases := []struct {
		name string
		r    *Request
		want string
	}{
		{"缺变量", &Request{Method: "GET", URL: srv.URL + "/{{missing}}"}, "缺少变量：missing"},
		{"地址为空", &Request{Method: "GET", URL: "  "}, "地址不能为空"},
		{"JSON 请求体不合法", &Request{Method: "POST", URL: srv.URL, BodyType: "json", BodyRaw: `{`}, "请求体不是合法 JSON"},
		{"参数里的变量缺失", &Request{Method: "GET", URL: srv.URL, Params: []KV{{Name: "q", Value: "{{nope}}", Enabled: true}}}, "缺少变量：nope"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := BuildPlan(c.r, nil, c.r.Vars, srv.Client())
			if err == nil {
				t.Fatal("应报错")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误 = %q，应包含 %q", err.Error(), c.want)
			}
		})
	}
}

// TestNewLoadtestClientSizesConnections 压测专用客户端：连接复用按并发数准备，
// 客户端自身不设超时（否则会盖掉请求自己的超时），Cookie 容器用传进来的那份。
func TestNewLoadtestClientSizesConnections(t *testing.T) {
	dir := t.TempDir()
	jar := NewCookieJar(false, "")
	cli, err := NewLoadtestClient(ClientOptions{
		Timeout: 60 * time.Second, PersistCookies: true,
		CookiesPath: dir + "/cookies.json",
	}, 10, jar)
	if err != nil {
		t.Fatal(err)
	}
	if cli.Timeout != 0 {
		t.Errorf("客户端超时应关掉，实际 %v", cli.Timeout)
	}
	tr, ok := cli.Transport.(*http.Transport)
	if !ok {
		t.Fatal("传输层应是 *http.Transport")
	}
	if tr.MaxIdleConnsPerHost != 10 || tr.MaxIdleConns != 10 {
		t.Errorf("空闲连接上限 = %d/%d，应为 10/10", tr.MaxIdleConnsPerHost, tr.MaxIdleConns)
	}
	if cli.Jar != jar {
		t.Error("应使用传入的 Cookie 容器")
	}
	if _, err := NewLoadtestClient(ClientOptions{}, 2, nil); err != nil {
		t.Errorf("不给 Cookie 容器也应可用：%v", err)
	}
}

func TestIsolatedJarHandlesNilSource(t *testing.T) {
	target, err := url.Parse("http://127.0.0.1:8080/orders")
	if err != nil {
		t.Fatal(err)
	}
	jar := IsolatedJar(nil, target)
	if jar == nil || jar.Count() != 0 || jar.Persists() {
		t.Errorf("空来源应得到空的内存容器：%+v", jar)
	}
	if IsolatedJar(NewCookieJar(false, ""), nil) == nil {
		t.Error("没有目标地址时也应返回可用容器")
	}
}

// closeCountingTransport counts CloseIdleConnections calls from a plan's own
// client copy.
type closeCountingTransport struct{ closes atomic.Int32 }

func (t *closeCountingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, context.Canceled
}

func (t *closeCountingTransport) CloseIdleConnections() { t.closes.Add(1) }

// TestPlanCloseIdleConnections: the plan closes its own client's idle
// connections, which is what frees the cloned transport of a per-request
// insecure TLS option, and a nil plan or client is a no-op.
func TestPlanCloseIdleConnections(t *testing.T) {
	tr := &closeCountingTransport{}
	p := &Plan{client: &http.Client{Transport: tr}}
	p.CloseIdleConnections()
	if got := tr.closes.Load(); got != 1 {
		t.Errorf("CloseIdleConnections 调用 %d 次，应为 1", got)
	}
	var nilPlan *Plan
	nilPlan.CloseIdleConnections()
	(&Plan{}).CloseIdleConnections()
}
