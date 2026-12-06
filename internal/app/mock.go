package app

import (
	"api-doc-mygo/internal/channel"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// demoCollection is a built-in collection so the verification app has
// something to open on first run. It points at the built-in mock server on
// 127.0.0.1:2027, the same default the checklist records.
func demoCollection() *collection {
	c := &collection{Name: T("示例集合"), Dir: "", Envs: map[string]*environment{}}
	dev := &environment{Name: "dev", Vars: []KV{
		{Name: "host", Value: "http://" + channel.DefaultMockAddr(), Enabled: true},
		{Name: "token", Value: "demo-token", Enabled: true},
	}}
	c.Envs["dev"] = dev
	c.EnvOrder = []string{"dev"}

	c.Requests = []*Request{{
		ID: "临时请求.yml", Name: "临时请求", Method: "GET", URL: "{{host}}/echo",
		Params:   []KV{{Name: "source", Value: "mygo", Enabled: true}, {Enabled: true}},
		Headers:  []KV{{Name: "X-Client", Value: channel.Brand(), Enabled: true}, {Enabled: true}},
		BodyType: "none", AuthType: "none", Vars: []KV{{Enabled: true}}, TimeoutSec: 20,
	}}

	users := &folder{Name: T("用户中心"), Path: T("用户中心"), Open: true}
	users.Requests = []*Request{
		{
			ID: "用户中心/用户列表.yml", Name: "用户列表", Folder: users.Name,
			Method: "GET", URL: "{{host}}/api/users", Summary: "分页查询用户",
			Params:   []KV{{Name: "page", Value: "1", Enabled: true, Description: "页码"}, {Name: "size", Value: "10", Enabled: true}, {Enabled: true}},
			Headers:  []KV{{Name: "Authorization", Value: "Bearer {{token}}", Enabled: true}, {Enabled: true}},
			BodyType: "none", AuthType: "none", Vars: []KV{{Enabled: true}},
			Assertions: []Assertion{{Name: T("状态码 200"), Expr: "response.status === 200"}},
			Docs:       "## 查询参数\n\n| 参数 | 说明 |\n| --- | --- |\n| page | 从 1 开始 |\n| size | 最大 100 |",
			TimeoutSec: 20,
		},
		{
			ID: "用户中心/创建用户.yml", Name: "创建用户", Folder: users.Name,
			Method: "POST", URL: "{{host}}/api/users", Summary: "新增一个用户",
			Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}, {Enabled: true}},
			BodyType: "json",
			BodyRaw:  "{\n  \"name\": \"小明\",\n  \"email\": \"xiaoming@example.com\"\n}",
			Fields:   []Field{{Name: "name", Type: "string", Required: true}, {Name: "email", Type: "string", Required: true}},
			AuthType: "bearer", AuthToken: "{{token}}",
			Vars:       []KV{{Enabled: true}},
			Assertions: []Assertion{{Name: T("状态码 201"), Expr: "response.status === 201"}, {Name: T("有 id"), Expr: "response.json.data.id != \"\""}},
			Docs:       "发送 JSON 请求体创建用户；`{{token}}` 来自 dev 环境。",
			TimeoutSec: 20,
		},
		{
			ID: "用户中心/用户详情.yml", Name: "用户详情", Folder: users.Name,
			Method: "GET", URL: "{{host}}/api/users/1",
			Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
			BodyType: "none", AuthType: "none", Vars: []KV{{Enabled: true}},
			Assertions: []Assertion{{Name: T("状态码 200"), Expr: "response.status === 200"}},
			TimeoutSec: 20,
		},
	}
	tools := &folder{Name: T("工具"), Path: T("工具"), Open: true}
	tools.Requests = []*Request{
		{
			ID: "工具/回显.yml", Name: "回显请求", Folder: tools.Name,
			Method: "POST", URL: "{{host}}/echo", Summary: "查看服务端收到的请求",
			Params:   []KV{{Name: "source", Value: "mygo", Enabled: true}, {Enabled: true}},
			Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}, {Enabled: true}},
			BodyType: "json", BodyRaw: "{\n  \"hello\": \"{{token}}\"\n}",
			AuthType: "none", Vars: []KV{{Enabled: true}}, TimeoutSec: 20,
		},
		{
			ID: "工具/慢请求.yml", Name: "慢请求（超时验证）", Folder: tools.Name,
			Method: "GET", URL: "{{host}}/slow?ms=2500",
			Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
			BodyType: "none", AuthType: "none", Vars: []KV{{Enabled: true}}, TimeoutSec: 1,
			Docs: "服务端延迟 2.5 秒返回，请求超时 1 秒：用于验证超时错误提示。",
		},
		{
			ID: "工具/组件错误.yml", Name: "404 错误", Folder: tools.Name,
			Method: "GET", URL: "{{host}}/missing",
			Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
			BodyType: "none", AuthType: "none", Vars: []KV{{Enabled: true}}, TimeoutSec: 20,
		},
	}
	c.Folders = []*folder{users, tools}
	return c
}

type demoUser struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// mockServer is a small in-process HTTP service so the verification app is
// fully runnable without an external backend. Its routes are listed by
// GET /__mock/routes, as in the checklist's mock service.
type mockRoute struct {
	Method  string
	Path    string
	Name    string
	Fields  []Field
	Example *responseExample
	Rule    *mockRule
}

type mockServer struct {
	server        *http.Server
	mux           *http.ServeMux
	addr          string
	mu            sync.RWMutex
	next          int64
	store         []demoUser
	dynamicRoutes []mockRoute
}

func newMockServer(addr string) *mockServer {
	m := &mockServer{addr: addr, next: 1, store: []demoUser{
		{ID: 1, Name: "Alice", Email: "alice@example.com"},
		{ID: 2, Name: "Bob", Email: "bob@example.com"},
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("/__mock/routes", m.routes)
	mux.HandleFunc("/echo", m.echo)
	mux.HandleFunc("/api/users", m.users)
	mux.HandleFunc("/api/users/", m.userDetail)
	mux.HandleFunc("/slow", m.slow)
	mux.HandleFunc("/__mock/sse", m.sse)
	mux.Handle("/__mock/ws", websocket.Handler(m.wsEcho))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeMockJSON(w, http.StatusNotFound, map[string]any{"code": 1, "msg": "not found", "path": r.URL.Path})
	})
	m.mux = mux
	m.server = &http.Server{Addr: addr, Handler: http.HandlerFunc(m.serve), ReadHeaderTimeout: 5 * time.Second}
	return m
}

func (m *mockServer) setRoutes(routes []mockRoute) {
	m.mu.Lock()
	m.dynamicRoutes = append([]mockRoute(nil), routes...)
	m.mu.Unlock()
}

func (m *mockServer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/__mock/routes" && !isBuiltinMockPath(r.URL.Path) {
		m.mu.RLock()
		for _, route := range m.dynamicRoutes {
			if route.Method == r.Method && route.Path == r.URL.Path {
				m.mu.RUnlock()
				m.writeRoute(w, route)
				return
			}
		}
		m.mu.RUnlock()
	}
	m.mux.ServeHTTP(w, r)
}

func isBuiltinMockPath(path string) bool {
	return path == "/echo" || path == "/api/users" || strings.HasPrefix(path, "/api/users/") ||
		path == "/slow" || path == "/__mock/routes" || path == "/__mock/sse" || path == "/__mock/ws"
}

func (m *mockServer) writeRoute(w http.ResponseWriter, route mockRoute) {
	w.Header().Set("X-Mock", "mygo")
	if route.Rule != nil {
		if route.Rule.DelayMs > 0 {
			time.Sleep(time.Duration(route.Rule.DelayMs) * time.Millisecond)
		}
		for _, h := range route.Rule.Headers {
			if h.Name != "" && !strings.EqualFold(h.Name, "Set-Cookie") {
				w.Header().Set(h.Name, h.Value)
			}
		}
		status := route.Rule.Status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(route.Rule.Body))
		return
	}
	if route.Example != nil {
		if route.Example.ContentType != "" {
			w.Header().Set("Content-Type", route.Example.ContentType)
		}
		for _, h := range route.Example.Headers {
			if !strings.EqualFold(h.Name, "Set-Cookie") && h.Name != "" {
				w.Header().Set(h.Name, h.Value)
			}
		}
		status := route.Example.Status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(route.Example.Body))
		return
	}
	body := map[string]any{"mock": true}
	if len(route.Fields) > 0 {
		body["data"] = fieldsSample(route.Fields)
	}
	body["request"] = route.Name
	writeMockJSON(w, http.StatusOK, body)
}

func fieldsSample(fields []Field) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		if f.Name == "" {
			continue
		}
		switch f.Type {
		case "number", "integer":
			var n float64
			fmt.Sscan(f.Example, &n)
			out[f.Name] = n
		case "boolean", "bool":
			out[f.Name] = f.Example == "true"
		case "object":
			out[f.Name] = map[string]any{}
		case "array":
			out[f.Name] = []any{}
		default:
			out[f.Name] = f.Example
		}
	}
	return out
}

func mockRoutesFromCollections(cols []*collection) []mockRoute {
	var out []mockRoute
	for _, c := range cols {
		for _, r := range allRequests(c) {
			path := mockPath(r.URL)
			if path == "" || strings.Contains(path, "{{") {
				continue
			}
			method := strings.ToUpper(r.Method)
			if method == "" {
				method = "GET"
			}
			route := mockRoute{Method: method, Path: path, Name: r.Name, Fields: r.Fields, Rule: r.Mock}
			if examples := loadResponseExamples(c, r); len(examples) > 0 {
				route.Example = pickMockExample(c, r, examples)
			}
			out = append(out, route)
		}
	}
	return out
}

// pickMockExample uses the example the user marked as default; without one it
// falls back to a successful response (2xx, newest first), then to the newest
// example of any status.
func pickMockExample(c *collection, r *Request, examples []responseExample) *responseExample {
	if len(examples) == 0 {
		return nil
	}
	if uid := responseExampleDefault(c, r); uid != "" {
		for i := range examples {
			if examples[i].UID == uid {
				return &examples[i]
			}
		}
	}
	for i := range examples {
		if examples[i].Status >= 200 && examples[i].Status < 300 {
			return &examples[i]
		}
	}
	return &examples[0]
}

func mockPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.LastIndex(raw, "}}"); i >= 0 {
		raw = raw[i+2:]
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		if u, err := http.NewRequest("GET", raw, nil); err == nil {
			return u.URL.Path
		}
		return ""
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return raw
}

func (m *mockServer) Start() error {
	ln, err := net.Listen("tcp", m.addr)
	if err != nil {
		return err
	}
	go func() { _ = m.server.Serve(ln) }()
	return nil
}

func (m *mockServer) Close() error { return m.server.Close() }

func (m *mockServer) snapshot() []demoUser {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]demoUser(nil), m.store...)
}

func readBody(r *http.Request) []byte {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return b
}

func writeMockJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Mock", "mygo")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (m *mockServer) routes(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	dynamic := make([]string, 0, len(m.dynamicRoutes))
	for _, route := range m.dynamicRoutes {
		dynamic = append(dynamic, route.Method+" "+route.Path)
	}
	m.mu.RUnlock()
	routes := append([]string{"GET /__mock/routes", "POST /echo", "GET /api/users", "POST /api/users", "GET /api/users/{id}", "GET /slow?ms="}, dynamic...)
	writeMockJSON(w, http.StatusOK, map[string]any{"mock": true, "addr": m.addr, "routes": routes})
}

func (m *mockServer) echo(w http.ResponseWriter, r *http.Request) {
	b := readBody(r)
	headers := map[string]string{}
	for k := range r.Header {
		headers[k] = r.Header.Get(k)
	}
	writeMockJSON(w, http.StatusOK, map[string]any{
		"method": r.Method, "path": r.URL.Path, "query": r.URL.RawQuery,
		"headers": headers, "body": string(b), "mock": true,
	})
}

func (m *mockServer) users(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page <= 0 {
			page = 1
		}
		users := m.snapshot()
		writeMockJSON(w, http.StatusOK, map[string]any{
			"code": 0, "msg": "ok", "data": map[string]any{"total": len(users), "page": page, "items": users},
		})
	case http.MethodPost:
		var in struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		}
		if err := json.Unmarshal(readBody(r), &in); err != nil || strings.TrimSpace(in.Name) == "" {
			writeMockJSON(w, http.StatusBadRequest, map[string]any{"code": 1, "msg": "name 不能为空"})
			return
		}
		m.mu.Lock()
		m.next++
		u := demoUser{ID: int64(m.next), Name: in.Name, Email: in.Email}
		m.store = append(m.store, u)
		m.mu.Unlock()
		writeMockJSON(w, http.StatusCreated, map[string]any{"code": 0, "msg": "ok", "data": u})
	default:
		writeMockJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": 1, "msg": "仅支持 GET / POST"})
	}
}

func (m *mockServer) userDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/users/")
	for _, u := range m.snapshot() {
		if fmt.Sprint(u.ID) == id {
			writeMockJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok", "data": u})
			return
		}
	}
	writeMockJSON(w, http.StatusNotFound, map[string]any{"code": 1, "msg": "用户不存在"})
}

func (m *mockServer) slow(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms < 0 || ms > 10000 {
		ms = 500
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	writeMockJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok", "ms": ms})
}

func (m *mockServer) sse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Mock", "mygo")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	interval := 500 * time.Millisecond
	if ms, err := strconv.Atoi(r.URL.Query().Get("ms")); err == nil && ms > 0 {
		interval = time.Duration(ms) * time.Millisecond
	}
	for i := 1; ; i++ {
		select {
		case <-r.Context().Done():
			return
		default:
		}
		fmt.Fprintf(w, "event: tick\ndata: {\"seq\":%d,\"mock\":true}\n\n", i)
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(interval):
		}
	}
}

func (m *mockServer) wsEcho(ws *websocket.Conn) {
	ws.PayloadType = websocket.TextFrame
	for {
		var msg string
		if err := websocket.Message.Receive(ws, &msg); err != nil {
			return
		}
		if err := websocket.Message.Send(ws, "echo: "+msg); err != nil {
			return
		}
	}
}
