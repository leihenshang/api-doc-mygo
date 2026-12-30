package Send

// 环境变量的「展示 × 实际使用」端到端组合矩阵（发送层）。
//
// 维度：
//   - 变量形态：普通值 / 敏感值（仅 Secrets 承载）/ 停用 / 空值 / 嵌套引用 / 循环 /
//     默认值 {{name:fallback}} / 内置变量 $uuid,$timestamp,$isoTimestamp,$randomInt /
//     重复同名（后行优先）/ 名字含 . 与 -
//   - 使用位置：URL / Query / Header / Body(json,text,raw,form,multipart) / Auth(basic,bearer,
//     apikey header/query) / 继承层（请求 > 分组 > 集合 > 环境）/ 前置脚本 / 断言
//   - 通道：HTTP、SSE、WebSocket、BuildStreamRequest、Resolve/ResolveKVs 系列
// 每条断言服务器实际收到的值，不做打桩。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// envMatrixEnv 返回四层齐全的测试环境与作用域变量：
// env 层给 host/token/secret/pathVar/emptyVar/offVar/nested/dup/name.with.dot，
// 分组、集合、请求各给 token 以验证优先级，另加只在各自层出现的变量。
func envMatrixEnv() (*environment, []KV, []KV, []KV) {
	env := &environment{Name: "dev", Secrets: map[string]string{"secret": "s3cret-env"}, Vars: []KV{
		{Name: "host", Value: "env-host", Enabled: true},
		{Name: "token", Value: "env-token", Enabled: true},
		{Name: "secret", Value: "", Enabled: true, Secret: true},
		{Name: "pathVar", Value: "users", Enabled: true},
		{Name: "emptyVar", Value: "", Enabled: true},
		{Name: "offVar", Value: "off", Enabled: false},
		{Name: "nested", Value: "{{host}}/v1", Enabled: true},
		{Name: "dup", Value: "first", Enabled: true},
		{Name: "dup", Value: "last", Enabled: true},
		{Name: "name.with.dot", Value: "dotted", Enabled: true},
		{Name: "dash-name", Value: "dashed", Enabled: true},
		{Name: "space name", Value: "unused", Enabled: true},
	}}
	folderVars := []KV{
		{Name: "folderOnly", Value: "fv", Enabled: true},
		{Name: "token", Value: "folder-token", Enabled: true},
	}
	colVars := []KV{
		{Name: "colOnly", Value: "cv", Enabled: true},
		{Name: "token", Value: "col-token", Enabled: true},
	}
	reqVars := []KV{
		{Name: "reqOnly", Value: "rv", Enabled: true},
		{Name: "token", Value: "req-token", Enabled: true},
	}
	return env, reqVars, folderVars, colVars
}

// envScopeVars returns layers with token defined at each level and a variable
// only that level defines.
func envScopeVars() (*environment, []KV, []KV, []KV) {
	env := &environment{Name: "dev", Secrets: map[string]string{}, Vars: []KV{
		{Name: "token", Value: "env-token", Enabled: true},
		{Name: "onlyEnv", Value: "env-only", Enabled: true},
	}}
	req := []KV{{Name: "token", Value: "req-token", Enabled: true}, {Name: "onlyReq", Value: "req-only", Enabled: true}}
	folder := []KV{{Name: "token", Value: "folder-token", Enabled: true}, {Name: "onlyFolder", Value: "folder-only", Enabled: true}}
	col := []KV{{Name: "token", Value: "col-token", Enabled: true}, {Name: "onlyCol", Value: "col-only", Enabled: true}}
	return env, req, folder, col
}

// TestEnvMatrix_ScopeAndSyntax 四层优先级 × 语法（嵌套/默认值/内置/空值/停用/敏感/重名/名字字符）。
func TestEnvMatrix_ScopeAndSyntax(t *testing.T) {
	env, req, folder, col := envMatrixEnv()

	cases := []struct {
		name       string
		text       string
		e          *environment
		rv, fv, cv []KV
		want       string
		wantMiss   []string
	}{
		{"request wins", "{{token}}", env, req, folder, col, "req-token", nil},
		{"folder beats collection and env", "{{token}}", env, nil, folder, col, "folder-token", nil},
		{"collection beats env", "{{token}}", env, nil, nil, col, "col-token", nil},
		{"env is last scope", "{{token}}", env, nil, nil, nil, "env-token", nil},
		{"folder-only visible", "{{folderOnly}}", env, nil, folder, col, "fv", nil},
		{"collection-only visible", "{{colOnly}}", env, nil, nil, col, "cv", nil},
		{"request-only visible", "{{reqOnly}}", env, req, folder, col, "rv", nil},
		{"env-only visible", "{{pathVar}}", env, nil, nil, nil, "users", nil},
		{"undefined is reported and kept", "{{nope}}", env, nil, nil, nil, "{{nope}}", []string{"nope"}},
		{"undefined with fallback", "{{nope:http://fallback}}", env, nil, nil, nil, "http://fallback", nil},
		{"empty fallback", "{{nope:}}", env, nil, nil, nil, "", nil},
		{"defined empty value beats fallback", "{{emptyVar:fallback}}", env, nil, nil, nil, "", nil},
		{"whitespace around name and fallback", "{{ token : x }}", env, nil, nil, nil, "env-token", nil},
		{"disabled env var is undefined", "{{offVar}}", env, nil, nil, nil, "{{offVar}}", []string{"offVar"}},
		{"disabled env var falls back", "{{offVar:fb}}", env, nil, nil, nil, "fb", nil},
		{"disabled lower layer does not shadow upper", "{{token}}", env,
			nil, []KV{{Name: "token", Value: "off", Enabled: false}}, col, "col-token", nil},
		{"duplicate env uses last enabled row", "{{dup}}", env, nil, nil, nil, "last", nil},
		{"secret value from Secrets map", "{{secret}}", env, nil, nil, nil, "s3cret-env", nil},
		{"secret inline value wins when set", "{{secret}}",
			&environment{Name: "dev", Secrets: map[string]string{"secret": "from-map"}, Vars: []KV{
				{Name: "secret", Value: "from-row", Enabled: true, Secret: true},
			}}, nil, nil, nil, "from-row", nil},
		{"nested env value expands", "{{nested}}", env, nil, nil, nil, "env-host/v1", nil},
		{"name with dots", "{{name.with.dot}}", env, nil, nil, nil, "dotted", nil},
		{"name with dash", "{{dash-name}}", env, nil, nil, nil, "dashed", nil},
		{"missing env pointer", "{{token}}", nil, req, nil, nil, "req-token", nil},
		{"no layers at all", "{{token}}", nil, nil, nil, nil, "{{token}}", []string{"token"}},
		{"cycle keeps placeholder", "{{a}}", &environment{Name: "dev", Vars: []KV{
			{Name: "a", Value: "{{b}}", Enabled: true},
			{Name: "b", Value: "{{a}}", Enabled: true},
		}}, nil, nil, nil, "{{a}}", []string{"a"}},
		{"empty template", "", env, nil, nil, nil, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, missing := ResolveWithScopes(tc.text, tc.e, tc.rv, tc.fv, tc.cv)
			if got != tc.want {
				t.Errorf("ResolveWithScopes(%q) = %q, want %q", tc.text, got, tc.want)
			}
			if len(missing) != len(tc.wantMiss) {
				t.Fatalf("missing = %v, want %v", missing, tc.wantMiss)
			}
			for i := range tc.wantMiss {
				if missing[i] != tc.wantMiss[i] {
					t.Errorf("missing[%d] = %q, want %q", i, missing[i], tc.wantMiss[i])
				}
			}
		})
	}

	// 内置变量逐个走通，并通过 Resolve/ResolveKVs 通道保持一致。
	for _, name := range []string{"$uuid", "$timestamp", "$isoTimestamp", "$randomInt"} {
		got, missing := Resolve("{{"+name+"}}", env, nil)
		if len(missing) > 0 || got == "" || strings.Contains(got, "{{") {
			t.Errorf("builtin %s = %q missing=%v", name, got, missing)
		}
	}
	// 未知内置变量保留原文但不计缺失。
	if got, miss := Resolve("{{$nope}}", env, nil); got != "{{$nope}}" || len(miss) != 0 {
		t.Errorf("unknown builtin = %q missing=%v", got, miss)
	}
	// 非 $ 别名（uuid/timestamp/isoTimestamp/randomInt）在未定义时仍然生效。
	if got, _ := Resolve("{{uuid}}", env, nil); !strings.Contains(got, "-") {
		t.Errorf("uuid alias = %q", got)
	}
	// 同名普通变量存在时不走内置别名。
	if got, _ := Resolve("{{uuid}}", &environment{Name: "dev", Vars: []KV{{Name: "uuid", Value: "custom", Enabled: true}}}, nil); got != "custom" {
		t.Errorf("uuid alias must yield to env var, got %q", got)
	}
	// ResolveKVs 系列：启用的才留下，空行跳过。
	rows := ResolveKVsWithScopes([]KV{
		{Name: "a", Value: "{{token}}", Enabled: true},
		{Name: "b", Value: "x", Enabled: false},
	}, env, req, folder, col)
	if len(rows) != 1 || rows[0].Value != "req-token" {
		t.Errorf("ResolveKVsWithScopes = %+v", rows)
	}
}

// envMatrixRequest 构造一条把多种变量放在各位置上的请求。
func envMatrixRequest(srvURL string) *Request {
	_, req, folder, col := envMatrixEnv()
	return &Request{
		Method: "POST", URL: srvURL + "/{{pathVar}}/{{name.with.dot}}",
		Params: []KV{
			{Name: "q", Value: "{{token}}", Enabled: true},
			{Name: "s", Value: "{{secret}}", Enabled: true},
			{Name: "off", Value: "nope", Enabled: false},
			{Name: "empty", Value: "[{{emptyVar}}]", Enabled: true},
		},
		Headers: []KV{
			{Name: "X-Token", Value: "Bearer {{token}}", Enabled: true},
			{Name: "X-Secret", Value: "{{secret}}", Enabled: true},
			{Name: "X-Nested", Value: "{{nested}}", Enabled: true},
			{Name: "X-Off", Value: "no", Enabled: false},
		},
		BodyType: "json",
		BodyRaw:  `{"t":"{{token}}","s":"{{secret}}","d":"{{dup}}","v":"{{nope:fb}}"}`,
		Vars:     req, FolderVars: folder, CollectionVars: col,
	}
}

// TestEnvMatrix_UsePositionsEverywhere 变量到达 URL/Query/Header/Body 的每一处。
func TestEnvMatrix_UsePositionsEverywhere(t *testing.T) {
	var gotURL, gotQuery, gotTok, gotSecret, gotNested, gotOff, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotTok = r.Header.Get("X-Token")
		gotSecret = r.Header.Get("X-Secret")
		gotNested = r.Header.Get("X-Nested")
		gotOff = r.Header.Get("X-Off")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	env, _, _, _ := envMatrixEnv()
	r := envMatrixRequest(srv.URL)
	res := Send(context.Background(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if gotURL != "/users/dotted" {
		t.Errorf("path = %q", gotURL)
	}
	q, _ := url.ParseQuery(gotQuery)
	if q.Get("q") != "req-token" || q.Get("s") != "s3cret-env" || q.Get("empty") != "[]" {
		t.Errorf("query = %q", gotQuery)
	}
	if strings.Contains(gotQuery, "off=") {
		t.Errorf("disabled param sent: %q", gotQuery)
	}
	if gotTok != "Bearer req-token" || gotSecret != "s3cret-env" || gotNested != "env-host/v1" {
		t.Errorf("headers = token:%q secret:%q nested:%q", gotTok, gotSecret, gotNested)
	}
	if gotOff != "" {
		t.Errorf("disabled header sent: %q", gotOff)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatalf("body = %q: %v", gotBody, err)
	}
	if body["t"] != "req-token" || body["s"] != "s3cret-env" || body["d"] != "last" || body["v"] != "fb" {
		t.Errorf("body = %+v", body)
	}
}

// TestEnvMatrix_MissingVariableFailsBeforeSend 缺变量在发送前报错，且点名缺失项；空变量值不算缺失。
func TestEnvMatrix_MissingVariableFailsBeforeSend(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()
	env := &environment{Name: "dev", Vars: []KV{{Name: "empty", Value: "", Enabled: true}}}

	// 缺变量：请求不应到达服务器。
	r := &Request{Method: "GET", URL: srv.URL + "/{{missing}}", Headers: []KV{{Name: "X", Value: "{{alsoMissing}}", Enabled: true}}}
	res := Send(context.Background(), r, env, srv.Client())
	if res.Err == nil || !strings.Contains(res.Err.Error(), "missing") {
		t.Fatalf("err = %v", res.Err)
	}
	if called {
		t.Error("server was called despite missing variables")
	}
	// 空值变量已定义：不应报缺失。
	r2 := &Request{Method: "GET", URL: srv.URL + "/ok", Headers: []KV{{Name: "X-E", Value: "{{empty}}", Enabled: true}}}
	if res := Send(context.Background(), r2, env, srv.Client()); res.Err != nil {
		t.Fatalf("empty defined variable rejected: %v", res.Err)
	}
	// 默认值提供后不报缺失。
	r3 := &Request{Method: "GET", URL: srv.URL + "/ok", Headers: []KV{{Name: "X-D", Value: "{{missing:fallback}}", Enabled: true}}}
	if res := Send(context.Background(), r3, env, srv.Client()); res.Err != nil {
		t.Fatalf("fallback rejected: %v", res.Err)
	}
	// 停用变量当作未定义。
	r4 := &Request{Method: "GET", URL: srv.URL + "/{{empty}}"}
	_ = r4
	offEnv := &environment{Name: "dev", Vars: []KV{{Name: "off", Value: "x", Enabled: false}}}
	if res := Send(context.Background(), &Request{Method: "GET", URL: srv.URL + "/{{off}}"}, offEnv, srv.Client()); res.Err == nil {
		t.Error("disabled variable should be reported missing")
	}
}

// TestEnvMatrix_BodyChannels form / multipart / text / raw 都替换同一套变量。
func TestEnvMatrix_BodyChannels(t *testing.T) {
	env := &environment{Name: "dev", Secrets: map[string]string{"tok": "s3cret"}, Vars: []KV{
		{Name: "host", Value: "h.test", Enabled: true},
		{Name: "tok", Value: "", Enabled: true, Secret: true},
	}}
	var gotType, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotType, gotCT = r.Header.Get("Content-Type"), r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer srv.Close()

	cases := []struct {
		name     string
		bodyType string
		bodyRaw  string
		form     []KV
		check    func(t *testing.T, body, ct string)
	}{
		{"text", "text", "t={{tok}}", nil, func(t *testing.T, body, _ string) {
			if body != "t=s3cret" {
				t.Errorf("text body = %q", body)
			}
		}},
		{"raw", "raw", "raw-{{host}}", nil, func(t *testing.T, body, _ string) {
			if body != "raw-h.test" {
				t.Errorf("raw body = %q", body)
			}
		}},
		{"form", "form", "", []KV{{Name: "a", Value: "{{tok}}", Enabled: true}, {Name: "b", Value: "{{host}}", Enabled: true}},
			func(t *testing.T, body, ct string) {
				v, err := url.ParseQuery(body)
				if err != nil || v.Get("a") != "s3cret" || v.Get("b") != "h.test" {
					t.Errorf("form body = %q (%v)", body, err)
				}
			}},
		{"multipart", "multipart", "", []KV{{Name: "f", Value: "{{tok}}", Enabled: true}},
			func(t *testing.T, body, ct string) {
				if !strings.Contains(body, "s3cret") || !strings.Contains(ct, "multipart/form-data") {
					t.Errorf("multipart body=%q ct=%q", body, ct)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &Request{Method: "POST", URL: srv.URL + "/{{host}}", BodyType: tc.bodyType, BodyRaw: tc.bodyRaw, BodyForm: tc.form}
			if res := Send(context.Background(), r, env, srv.Client()); res.Err != nil {
				t.Fatalf("send: %v", res.Err)
			}
			tc.check(t, gotBody, gotCT)
			_ = gotType
		})
	}
	// 非法 JSON（变量展开后不再合法）在发送前报错。
	r := &Request{Method: "POST", URL: srv.URL, BodyType: "json", BodyRaw: `{"x":"{{tok}}`}
	if res := Send(context.Background(), r, env, srv.Client()); res.Err == nil || !strings.Contains(res.Err.Error(), "JSON") {
		t.Errorf("invalid JSON body err = %v", res.Err)
	}
}

// TestEnvMatrix_AuthUsesVariables 认证字段与继承认证都能替换变量。
func TestEnvMatrix_AuthUsesVariables(t *testing.T) {
	env := &environment{Name: "dev", Secrets: map[string]string{"tok": "s3cret", "key": "k-val"}, Vars: []KV{
		{Name: "user", Value: "u", Enabled: true}, {Name: "pass", Value: "p", Enabled: true},
		{Name: "tok", Value: "", Enabled: true, Secret: true}, {Name: "key", Value: "", Enabled: true, Secret: true},
		{Name: "keyName", Value: "X-API-Key", Enabled: true},
	}}
	var auth, keyHeader, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, keyHeader, query = r.Header.Get("Authorization"), r.Header.Get("X-API-Key"), r.URL.RawQuery
	}))
	defer srv.Close()

	cases := []struct {
		name                              string
		auth                              string
		user, pass, token, key, value, in string
		def                               *authDefaults
		want                              func(t *testing.T)
	}{
		{"basic", "basic", "{{user}}", "{{pass}}", "", "", "", "", nil, func(t *testing.T) {
			if auth != "Basic "+base64.StdEncoding.EncodeToString([]byte("u:p")) {
				t.Errorf("basic auth = %q", auth)
			}
		}},
		{"bearer", "bearer", "", "", "{{tok}}", "", "", "", nil, func(t *testing.T) {
			if auth != "Bearer s3cret" {
				t.Errorf("bearer = %q", auth)
			}
		}},
		{"apikey header", "apikey", "", "", "", "{{keyName}}", "{{key}}", "header", nil, func(t *testing.T) {
			if keyHeader != "k-val" {
				t.Errorf("apikey header = %q", keyHeader)
			}
		}},
		{"apikey query", "apikey", "", "", "", "api_key", "{{key}}", "query", nil, func(t *testing.T) {
			if !strings.Contains(query, "api_key=k-val") {
				t.Errorf("apikey query = %q", query)
			}
		}},
		{"inherit collection auth", "inherit", "", "", "", "", "", "", &authDefaults{Type: "bearer", Token: "{{tok}}"}, func(t *testing.T) {
			if auth != "Bearer s3cret" {
				t.Errorf("inherited auth = %q", auth)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auth, keyHeader, query = "", "", ""
			r := &Request{Method: "GET", URL: srv.URL + "/x", AuthType: tc.auth, AuthUser: tc.user, AuthPass: tc.pass,
				AuthToken: tc.token, AuthKey: tc.key, AuthValue: tc.value, AuthIn: tc.in, DefaultAuth: tc.def}
			if res := Send(context.Background(), r, env, srv.Client()); res.Err != nil {
				t.Fatalf("send: %v", res.Err)
			}
			tc.want(t)
		})
	}
}

// TestEnvMatrix_PreScriptVariables 前置脚本读环境变量并写入请求变量，后续替换使用脚本结果。
func TestEnvMatrix_PreScriptVariables(t *testing.T) {
	var gotHeader, gotTok string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader, gotTok = r.Header.Get("X-Pre"), r.Header.Get("X-Tok")
	}))
	defer srv.Close()
	env := &environment{Name: "dev", Secrets: map[string]string{}, Vars: []KV{
		{Name: "seed", Value: "from-env", Enabled: true},
		{Name: "reqSeed", Value: "from-env-req", Enabled: true},
	}}
	r := &Request{Method: "GET", URL: srv.URL + "/x",
		Vars:      []KV{{Name: "reqSeed", Value: "from-req", Enabled: true}},
		Headers:   []KV{{Name: "X-Pre", Value: "{{derived}}", Enabled: true}, {Name: "X-Tok", Value: "{{tok}}", Enabled: true}},
		ScriptPre: "bru.setVar('derived', bru.getVar('seed') + '-' + bru.getVar('reqSeed')); bru.setVar('tok', 'script-' + bru.getVar('seed'))",
	}
	if res := Send(context.Background(), r, env, srv.Client()); res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if gotHeader != "from-env-from-req" || gotTok != "script-from-env" {
		t.Errorf("script variables: pre=%q tok=%q", gotHeader, gotTok)
	}
}

// TestEnvMatrix_StreamChannels SSE / WebSocket / BuildStreamRequest 走同一套作用域链。
func TestEnvMatrix_StreamChannels(t *testing.T) {
	env, req, folder, col := envMatrixEnv()
	env.Secrets["s"] = "sse-secret"
	env.Vars = append(env.Vars, KV{Name: "s", Value: "", Enabled: true, Secret: true})

	var gotPath, gotHeader string
	sse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotHeader = r.URL.Path, r.Header.Get("X-Tok")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: ok\n\n"))
	}))
	defer sse.Close()

	r := &Request{Method: "GET", URL: sse.URL + "/{{pathVar}}?a={{s}}",
		Headers: []KV{{Name: "X-Tok", Value: "{{token}}", Enabled: true}},
		Vars:    req, FolderVars: folder, CollectionVars: col}
	res := SendSSE(context.Background(), r, env, sse.Client(), nil)
	if res.Err != nil {
		t.Fatalf("SSE: %v", res.Err)
	}
	if gotPath != "/users" || gotHeader != "req-token" {
		t.Errorf("SSE path=%q header=%q", gotPath, gotHeader)
	}
	// BuildStreamRequest 解析参数与继承头。
	buildEnv := &environment{Name: "dev", Vars: []KV{{Name: "host", Value: "http://127.0.0.1:1", Enabled: true}, {Name: "q", Value: "v", Enabled: true}}}
	req2, err := BuildStreamRequest(context.Background(), &Request{Method: "get", URL: "{{host}}/p", Params: []KV{{Name: "q", Value: "{{q}}", Enabled: true}},
		Headers: []KV{{Name: "X-H", Value: "{{q}}", Enabled: true}}}, buildEnv)
	if err != nil {
		t.Fatalf("BuildStreamRequest: %v", err)
	}
	if req2.Method != "GET" || !strings.Contains(req2.URL.String(), "q=v") || req2.Header.Get("X-H") != "v" {
		t.Errorf("stream request method=%q url=%q header=%q", req2.Method, req2.URL.String(), req2.Header.Get("X-H"))
	}
	// 缺变量在 BuildStreamRequest 阶段报错。
	if _, err := BuildStreamRequest(context.Background(), &Request{Method: "GET", URL: "{{missing}}"}, buildEnv); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing stream var err = %v", err)
	}
	// WebSocket 变量替换：连接失败也应证明 URL 已替换（不含 {{）。
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ws.Close()
	wsURL := "ws" + strings.TrimPrefix(ws.URL, "http") + "/ws"
	wsEnv := &environment{Name: "dev", Vars: []KV{{Name: "wsHost", Value: wsURL, Enabled: true}, {Name: "seg", Value: "echo", Enabled: true}}}
	wsR := &Request{URL: "{{wsHost}}/{{seg}}", Method: "GET"}
	res = SendWebSocket(context.Background(), wsR, wsEnv, nil)
	if res.Err == nil || strings.Contains(strings.ToLower(res.Err.Error()), "{{") {
		t.Errorf("websocket URL kept placeholder: err=%v", res.Err)
	}
}

// TestEnvMatrix_StreamMissingAndDefaults 流式（SSE/WS/BuildStreamRequest）的
// 变量校验、query 参数、默认头继承与认证替换要和 HTTP 发送一致。
func TestEnvMatrix_StreamMissingAndDefaults(t *testing.T) {
	env := &environment{Name: "dev", Secrets: map[string]string{}, Vars: []KV{
		{Name: "host", Value: "http://example.test", Enabled: true},
		{Name: "tok", Value: "abc", Enabled: true},
	}}
	// BuildStreamRequest：头/体里的缺变量要报错；默认头要继承；体要替换。
	r := &Request{Method: "POST", URL: "{{host}}/s",
		Headers:        []KV{{Name: "X-H", Value: "{{missingHeader}}", Enabled: true}},
		DefaultHeaders: []KV{{Name: "X-Def", Value: "{{tok}}", Enabled: true}},
		BodyType:       "raw", BodyRaw: `{"t":"{{tok}}"}`,
	}
	if _, err := BuildStreamRequest(context.Background(), r, env); err == nil || !strings.Contains(err.Error(), "missingHeader") {
		t.Errorf("流式请求头缺变量应报错：%v", err)
	}
	r.Headers = nil
	req, err := BuildStreamRequest(context.Background(), r, env)
	if err != nil {
		t.Fatalf("BuildStreamRequest: %v", err)
	}
	if req.Header.Get("X-Def") != "abc" {
		t.Errorf("流式未继承公共请求头：%q", req.Header.Get("X-Def"))
	}
	body, _ := io.ReadAll(req.Body)
	if string(body) != `{"t":"abc"}` {
		t.Errorf("流式请求体未替换：%q", body)
	}
	// 请求体里的缺变量也要在发送前被点名。
	r2 := &Request{Method: "POST", URL: "{{host}}/s", BodyType: "raw", BodyRaw: "{{missingBody}}"}
	if _, err := BuildStreamRequest(context.Background(), r2, env); err == nil || !strings.Contains(err.Error(), "missingBody") {
		t.Errorf("流式请求体缺变量应报错：%v", err)
	}
	// WebSocket：URL/消息里的变量、query 参数、默认头与认证。
	var gotHeader, gotAuth, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		gotHeader = req.Header.Get("X-Def")
		gotAuth = req.Header.Get("Authorization")
		gotQuery = req.URL.RawQuery
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ws := &Request{Kind: "websocket", URL: wsURL + "/{{host}}",
		BodyRaw:        "hi {{tok}}",
		Params:         []KV{{Name: "p", Value: "{{tok}}", Enabled: true}},
		DefaultHeaders: []KV{{Name: "X-Def", Value: "{{tok}}", Enabled: true}},
		AuthType:       "bearer", AuthToken: "{{tok}}",
	}
	res := SendWebSocket(context.Background(), ws, env, nil)
	// 测试服务器不是 websocket 端点：握手失败即可，但服务端应已收到解析后的头/查询串。
	_ = res
	if gotHeader != "abc" || gotAuth != "Bearer abc" || !strings.Contains(gotQuery, "p=abc") {
		t.Errorf("WS 握手头/查询 = %q / %q / %q", gotHeader, gotAuth, gotQuery)
	}
}
