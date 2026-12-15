package app

import (
	"encoding/json"
	"reflect"
	"testing"
)

func syncExtraMap(t *testing.T, r *Request) map[string]any {
	t.Helper()
	b, err := json.Marshal(syncExtraValues(r))
	if err != nil {
		t.Fatalf("marshal sync extra: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal sync extra: %v\n%s", err, b)
	}
	return m
}

func decodeExtraRows(t *testing.T, m map[string]any, key string, out any) {
	t.Helper()
	s, ok := m[key].(string)
	if !ok {
		t.Fatalf("%s 应为字符串，got %T", key, m[key])
	}
	if err := json.Unmarshal([]byte(s), out); err != nil {
		t.Fatalf("%s 解析失败: %v\n%s", key, err, s)
	}
}

func boolPtr(b bool) *bool { return &b }

// 同步 extra 的键名与行结构必须与共享契约一致：params 用 fieldName/example，
// settings 用三态整数，空列表/缺省块用空串，bodyDescs/bodyFields/auth/script 形状一致。
func TestSyncExtraFieldContract(t *testing.T) {
	follow, insecure, encode := false, true, true
	r := &Request{
		Kind: "http", Summary: "概述", Docs: "说明",
		Params: []KV{
			{Name: "page", Value: "1", Description: "页码", Enabled: true},
			{Name: "debug", Value: "1", Enabled: false},
		},
		Headers: []KV{
			{Name: "X-Token", Value: "abc", Description: "令牌", Enabled: true},
			{Name: "X-Off", Value: "off", Enabled: false},
		},
		BodyType:  "json",
		BodyRaw:   `{"name":"alice","age":20,"addr":{"city":"SH"},"tags":["x"]}`,
		BodyDescs: map[string]string{"name": "姓名", "addr.city": "城市"},
		Fields: []Field{
			{Name: "name", Type: "string", Required: true, Example: "alice", Description: "姓名"},
			{Name: "age", Type: "integer"},
		},
		AuthType: "bearer", AuthToken: "tok",
		TimeoutSec: 30, FollowRedirects: &follow, MaxRedirects: 5, InsecureSSL: &insecure, EncodeURL: &encode,
		ScriptPre: "var a=1", ScriptPost: "assert(1)",
		Vars:       []KV{{Name: "v1", Value: "x", Enabled: true}},
		Assertions: []Assertion{{Name: "状态 200", Expr: "res.status==200"}},
		RespDoc: &respDoc{
			Type: "object", ContentType: "json", Sample: `{"code":0}`,
			Params: []respParam{{FieldName: "code", Type: "integer", Required: true, Example: "0"}},
		},
	}
	m := syncExtraMap(t, r)

	// 行结构：headers 无多余 type；params 是 fieldName/type/required/example。
	var headers []map[string]any
	decodeExtraRows(t, m, "headers", &headers)
	if len(headers) != 2 {
		t.Fatalf("headers = %v", headers)
	}
	if _, has := headers[0]["type"]; has {
		t.Errorf("headers 不应带 type: %v", headers[0])
	}
	if headers[0]["name"] != "X-Token" || headers[0]["value"] != "abc" || headers[0]["description"] != "令牌" {
		t.Errorf("header row = %v", headers[0])
	}
	if headers[1]["enabled"] != false {
		t.Errorf("disabled header 缺 enabled:false: %v", headers[1])
	}
	if _, has := headers[0]["enabled"]; has {
		t.Errorf("启用的 header 不应写 enabled: %v", headers[0])
	}

	var params []map[string]any
	decodeExtraRows(t, m, "params", &params)
	// query 两行在前，随后 JSON 体按服务端口径展平（键序 addr/age/name/tags）。
	wantFields := []string{"page", "debug", "addr", "addr.city", "age", "name", "tags"}
	if len(params) != len(wantFields) {
		t.Fatalf("params 行数 = %d, want %d: %v", len(params), len(wantFields), params)
	}
	for i, want := range wantFields {
		if params[i]["fieldName"] != want {
			t.Errorf("params[%d].fieldName = %v, want %q", i, params[i]["fieldName"], want)
		}
		if _, has := params[i]["name"]; has {
			t.Errorf("params[%d] 不应有 name 键: %v", i, params[i])
		}
	}
	if params[0]["type"] != "string" || params[0]["example"] != "1" || params[0]["description"] != "页码" {
		t.Errorf("query param row = %v", params[0])
	}
	if params[1]["enabled"] != false {
		t.Errorf("disabled query param 缺 enabled:false: %v", params[1])
	}
	if params[3]["type"] != "string" || params[3]["example"] != "SH" {
		t.Errorf("flattened body row = %v", params[3])
	}
	if params[4]["type"] != "integer" || params[4]["example"] != "20" {
		t.Errorf("flattened integer row = %v", params[4])
	}

	// settings 三态整数：false=0, true=1；不出现布尔/null。
	settingsStr, _ := m["settings"].(string)
	var settings map[string]any
	if err := json.Unmarshal([]byte(settingsStr), &settings); err != nil {
		t.Fatalf("settings: %v\n%s", err, settingsStr)
	}
	if settings["timeout"] != float64(30) || settings["maxRedirects"] != float64(5) ||
		settings["followRedirects"] != float64(0) || settings["insecureSsl"] != float64(1) ||
		settings["encodeUrl"] != true {
		t.Errorf("settings = %v (%s)", settings, settingsStr)
	}

	// 请求体块：body 原文字符串；bodyDescs/bodyFields 形状对齐。
	if m["body"] != r.BodyRaw || m["bodyType"] != "json" {
		t.Errorf("body/bodyType = %v/%v", m["body"], m["bodyType"])
	}
	var descs map[string]string
	decodeExtraRows(t, m, "bodyDescs", &descs)
	if !reflect.DeepEqual(descs, r.BodyDescs) {
		t.Errorf("bodyDescs = %v, want %v", descs, r.BodyDescs)
	}
	var fields []map[string]any
	decodeExtraRows(t, m, "bodyFields", &fields)
	if len(fields) != 2 || fields[0]["required"] != true || fields[1]["required"] != false {
		t.Errorf("bodyFields = %v", fields)
	}

	var auth map[string]any
	decodeExtraRows(t, m, "auth", &auth)
	if auth["type"] != "bearer" || auth["token"] != "tok" {
		t.Errorf("auth = %v", auth)
	}
	var script map[string]any
	decodeExtraRows(t, m, "script", &script)
	if script["preRequest"] != "var a=1" || script["postResponse"] != "assert(1)" {
		t.Errorf("script = %v", script)
	}
	var vars []map[string]any
	decodeExtraRows(t, m, "vars", &vars)
	if len(vars) != 1 || vars[0]["name"] != "v1" || vars[0]["enabled"] != true {
		t.Errorf("vars = %v", vars)
	}
	var asserts []map[string]any
	decodeExtraRows(t, m, "asserts", &asserts)
	if len(asserts) != 1 || asserts[0]["expr"] != "res.status==200" {
		t.Errorf("asserts = %v", asserts)
	}
	var retParams []map[string]any
	decodeExtraRows(t, m, "retParams", &retParams)
	if len(retParams) != 1 || retParams[0]["fieldName"] != "code" || retParams[0]["type"] != "integer" {
		t.Errorf("retParams = %v", retParams)
	}

	// 空请求 / 空块：所有列表与块输出空串，不是 "[]" 或全空对象。
	empty := syncExtraMap(t, &Request{Kind: "http"})
	for _, key := range []string{
		"headers", "params", "bodyForm", "bodyDescs", "bodyFields", "auth", "settings",
		"script", "vars", "asserts", "retType", "retParams", "retSample", "retContentType",
	} {
		if v, ok := empty[key]; !ok || v != "" {
			t.Errorf("空请求 %s 应为空串，got %v (存在=%v)", key, v, ok)
		}
	}

	// gRPC 只带说明/概述与空 HTTP 键，不出现扩展键。
	grpc := syncExtraMap(t, &Request{Kind: "grpc", Docs: "rpc", Summary: "概述", Params: []KV{{Name: "q", Value: "1"}}})
	if grpc["desc"] != "rpc" || grpc["summary"] != "概述" || grpc["params"] != "" || grpc["headers"] != "" {
		t.Errorf("gRPC extra = %v", grpc)
	}
	for _, key := range []string{"bodyType", "body", "bodyForm", "bodyDescs", "bodyFields", "auth", "settings", "script", "vars", "asserts", "retContentType"} {
		if _, ok := grpc[key]; ok {
			t.Errorf("gRPC 不应输出扩展键 %s: %v", key, grpc)
		}
	}
}

// 推送 extra 再应用回来，各字段必须完整还原（含 JSON 体 query 拆分、settings 指针与响应文档）。
func TestSyncExtraFieldRoundTrip(t *testing.T) {
	follow, insecure, encode := false, true, false
	src := &Request{
		Kind: "http",
		Params: []KV{
			{Name: "page", Value: "1", Description: "页码", Enabled: true},
			{Name: "off", Value: "0", Enabled: false},
		},
		Headers: []KV{
			{Name: "X-Token", Value: "abc", Description: "令牌", Enabled: true},
			{Name: "X-Off", Value: "off", Enabled: false},
		},
		BodyType: "json",
		BodyRaw:  `{"addr":{"city":"SH"},"age":20,"name":"alice"}`,
		BodyDescs: map[string]string{
			"addr.city": "城市", "name": "姓名",
		},
		Fields: []Field{
			{Name: "age", Type: "integer", Example: "20"},
			{Name: "name", Type: "string", Required: true, Description: "姓名"},
		},
		AuthType: "bearer", AuthToken: "tok",
		TimeoutSec: 30, FollowRedirects: &follow, MaxRedirects: 5, InsecureSSL: &insecure, EncodeURL: &encode,
		ScriptPre: "var a=1", ScriptPost: "post()",
		Vars:       []KV{{Name: "v1", Value: "x", Enabled: true}},
		Assertions: []Assertion{{Name: "ok", Expr: "res.status==200"}},
		Summary:    "概述", Docs: "说明",
		RespDoc: &respDoc{
			Type: "object", ContentType: "json", Sample: `{"code":0}`,
			Params: []respParam{{FieldName: "code", Type: "integer", Required: true, Example: "0"}},
		},
	}
	extra := marshalSyncJSON(syncExtraValues(src))
	got := &Request{Kind: "http"}
	applyRequestExtra(got, extra)

	if got.Summary != src.Summary || got.Docs != src.Docs {
		t.Errorf("summary/docs = %q/%q", got.Summary, got.Docs)
	}
	if !reflect.DeepEqual(got.Headers, src.Headers) {
		t.Errorf("headers 往返不一致:\n got=%v\nwant=%v", got.Headers, src.Headers)
	}
	if !reflect.DeepEqual(got.Params, src.Params) {
		t.Errorf("params 往返不一致:\n got=%v\nwant=%v", got.Params, src.Params)
	}
	var gotBody, wantBody any
	_ = json.Unmarshal([]byte(got.BodyRaw), &gotBody)
	_ = json.Unmarshal([]byte(src.BodyRaw), &wantBody)
	if got.BodyType != "json" || !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("body 往返不一致: type=%q raw=%s", got.BodyType, got.BodyRaw)
	}
	if !reflect.DeepEqual(got.BodyDescs, src.BodyDescs) {
		t.Errorf("bodyDescs 往返不一致: %v vs %v", got.BodyDescs, src.BodyDescs)
	}
	if !reflect.DeepEqual(got.Fields, src.Fields) {
		t.Errorf("bodyFields 往返不一致: %v vs %v", got.Fields, src.Fields)
	}
	if got.AuthType != "bearer" || got.AuthToken != "tok" {
		t.Errorf("auth = %s/%s", got.AuthType, got.AuthToken)
	}
	if got.TimeoutSec != 30 || got.MaxRedirects != 5 ||
		got.FollowRedirects == nil || *got.FollowRedirects != false ||
		got.InsecureSSL == nil || *got.InsecureSSL != true ||
		got.EncodeURL == nil || *got.EncodeURL != false {
		t.Errorf("settings 往返不一致: %+v follow=%v insecure=%v encode=%v", got,
			got.FollowRedirects, got.InsecureSSL, got.EncodeURL)
	}
	if got.ScriptPre != "var a=1" || got.ScriptPost != "post()" {
		t.Errorf("script = %q/%q", got.ScriptPre, got.ScriptPost)
	}
	if !reflect.DeepEqual(got.Vars, src.Vars) || !reflect.DeepEqual(got.Assertions, src.Assertions) {
		t.Errorf("vars/asserts = %v / %v", got.Vars, got.Assertions)
	}
	if got.RespDoc == nil || got.RespDoc.Type != "object" || got.RespDoc.ContentType != "json" ||
		got.RespDoc.Sample != `{"code":0}` || len(got.RespDoc.Params) != 1 {
		t.Errorf("respdoc 往返不一致: %+v", got.RespDoc)
	}
}

// 服务端清空的字段（空串）必须真正清掉本地旧值，缺键则保持不动。
func TestApplyRequestExtraClearAndMissingKeys(t *testing.T) {
	r := &Request{
		Kind: "http", Summary: "旧概述", Docs: "旧说明",
		Headers:  []KV{{Name: "H", Value: "v", Enabled: true}},
		Params:   []KV{{Name: "p", Value: "1", Enabled: true}},
		BodyType: "json", BodyRaw: `{"a":1}`, BodyData: `{"a":1}`,
		BodyForm:  []KV{{Name: "f", Value: "x", Enabled: true}},
		BodyDescs: map[string]string{"a": "旧"},
		Fields:    []Field{{Name: "a", Type: "integer"}},
		AuthType:  "bearer", AuthToken: "t",
		TimeoutSec: 10, FollowRedirects: boolPtr(true), MaxRedirects: 2, InsecureSSL: boolPtr(true), EncodeURL: boolPtr(true),
		ScriptPre: "pre", ScriptPost: "post",
		Vars:       []KV{{Name: "v", Value: "1", Enabled: true}},
		Assertions: []Assertion{{Name: "ok", Expr: "true"}},
		RespDoc: &respDoc{
			Type: "object", ContentType: "json", Sample: "{}",
			Params: []respParam{{FieldName: "code", Type: "integer"}},
		},
	}
	allEmpty := map[string]any{
		"desc": "", "summary": "", "headers": "", "params": "",
		"retType": "", "retParams": "", "retSample": "", "retContentType": "",
		"bodyType": "", "body": "", "bodyForm": "", "bodyDescs": "", "bodyFields": "",
		"auth": "", "settings": "", "script": "", "vars": "", "asserts": "",
	}
	b, _ := json.Marshal(allEmpty)
	applyRequestExtra(r, string(b))

	if r.Docs != "" || r.Summary != "" {
		t.Errorf("docs/summary 未清空: %q/%q", r.Docs, r.Summary)
	}
	if len(r.Headers) != 0 || len(r.Params) != 0 || len(r.BodyForm) != 0 || len(r.BodyDescs) != 0 || len(r.Fields) != 0 {
		t.Errorf("列表字段未清空: headers=%v params=%v form=%v descs=%v fields=%v",
			r.Headers, r.Params, r.BodyForm, r.BodyDescs, r.Fields)
	}
	if r.BodyType != "" || r.BodyRaw != "" || r.BodyData != "" {
		t.Errorf("body 未清空: %q %q %q", r.BodyType, r.BodyRaw, r.BodyData)
	}
	if r.AuthType != "none" || r.AuthToken != "" {
		t.Errorf("auth 未清空: %q %q", r.AuthType, r.AuthToken)
	}
	if r.TimeoutSec != 0 || r.FollowRedirects != nil || r.MaxRedirects != 0 || r.InsecureSSL != nil || r.EncodeURL != nil {
		t.Errorf("settings 未清空: %+v", r)
	}
	if r.ScriptPre != "" || r.ScriptPost != "" || len(r.Vars) != 0 || len(r.Assertions) != 0 {
		t.Errorf("script/vars/asserts 未清空: %q/%q %v %v", r.ScriptPre, r.ScriptPost, r.Vars, r.Assertions)
	}
	if r.RespDoc != nil {
		t.Errorf("respdoc 应被移除: %+v", r.RespDoc)
	}

	// 缺键不应动本地对应字段（兼容旧服务端只下发部分键）。
	keep := &Request{Kind: "http", Params: []KV{{Name: "p", Value: "1", Enabled: true}}, Docs: "保留"}
	applyRequestExtra(keep, `{"summary":"新概述"}`)
	if keep.Summary != "新概述" || len(keep.Params) != 1 || keep.Docs != "保留" {
		t.Errorf("缺键动了字段: %+v", keep)
	}
}

// settings 同时兼容新三态整数与旧布尔/null 负载，且 followRedirects/encodeUrl 能落地。
func TestApplySyncSettingsTolerant(t *testing.T) {
	r := &Request{Kind: "http"}
	applyRequestExtra(r, `{"settings":"{\"timeout\":10,\"followRedirects\":false,\"insecureSsl\":true,\"encodeUrl\":false}"}`)
	if r.TimeoutSec != 10 || r.FollowRedirects == nil || *r.FollowRedirects != false ||
		r.InsecureSSL == nil || *r.InsecureSSL != true || r.EncodeURL == nil || *r.EncodeURL != false {
		t.Fatalf("旧布尔 settings 未应用: %+v", r)
	}
	applyRequestExtra(r, `{"settings":"{\"timeout\":20,\"followRedirects\":0,\"maxRedirects\":2,\"insecureSsl\":-1,\"encodeUrl\":true}"}`)
	if r.TimeoutSec != 20 || r.MaxRedirects != 2 || r.FollowRedirects == nil || *r.FollowRedirects != false ||
		r.InsecureSSL != nil || r.EncodeURL == nil || *r.EncodeURL != true {
		t.Fatalf("三态 settings 未应用: %+v", r)
	}
	// 非法 JSON 保留旧值。
	applyRequestExtra(r, `{"settings":"{not-json"}`)
	if r.TimeoutSec != 20 || r.MaxRedirects != 2 {
		t.Errorf("非法 settings 覆盖了旧值: %+v", r)
	}
}

// JSON 体展平后能以 query 行在前的方式还原，query 参数与 body 互不吞并。
func TestSyncParamsFlattenUnflattenRoundTrip(t *testing.T) {
	src := &Request{
		Kind:     "http",
		Params:   []KV{{Name: "q", Value: "hi", Enabled: true}},
		BodyType: "json",
		BodyRaw:  `{"ok":true,"user":{"id":9}}`,
	}
	m := syncExtraMap(t, src)
	var rows []syncParamRow
	decodeExtraRows(t, m, "params", &rows)
	if len(rows) != 4 || rows[0].FieldName != "q" {
		t.Fatalf("params rows = %+v", rows)
	}
	got := &Request{Kind: "http"}
	applyRequestExtra(got, `{"params":`+mustJSONString(t, m["params"])+`}`)
	if len(got.Params) != 1 || got.Params[0].Name != "q" || got.Params[0].Value != "hi" {
		t.Errorf("query params = %+v", got.Params)
	}
	var gotBody, wantBody any
	if err := json.Unmarshal([]byte(got.BodyRaw), &gotBody); err != nil {
		t.Fatalf("rebuilt body invalid: %v (%s)", err, got.BodyRaw)
	}
	_ = json.Unmarshal([]byte(src.BodyRaw), &wantBody)
	if got.BodyType != "json" || !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("rebuilt body = %s, want %s", got.BodyRaw, src.BodyRaw)
	}
}

func mustJSONString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("want string, got %T", v)
	}
	r, _ := json.Marshal(s)
	return string(r)
}

// 空 params 清空 JSON 体，但不清 form/multipart 体（服务端不建模它们）。
func TestApplySyncParamsClearOnlyJSONBody(t *testing.T) {
	form := &Request{
		Kind: "http", BodyType: "multipart",
		BodyForm: []KV{{Name: "f", Value: "x", Enabled: true}},
		Params:   []KV{{Name: "q", Value: "1", Enabled: true}},
	}
	applyRequestExtra(form, `{"params":""}`)
	if len(form.Params) != 0 {
		t.Errorf("params 未清空: %v", form.Params)
	}
	if form.BodyType != "multipart" || len(form.BodyForm) != 1 {
		t.Errorf("form 体不应被清空: %+v", form)
	}

	jsonReq := &Request{
		Kind: "http", BodyType: "json", BodyRaw: `{"a":1}`,
		Fields: []Field{{Name: "a", Type: "integer"}},
		Params: []KV{{Name: "q", Value: "1", Enabled: true}},
	}
	applyRequestExtra(jsonReq, `{"params":""}`)
	if jsonReq.BodyType != "" || jsonReq.BodyRaw != "" || len(jsonReq.Fields) != 0 {
		t.Errorf("JSON 体应被清空: %+v", jsonReq)
	}
}

// HTTP extra 的键集必须与共享契约完全一致：不缺字段，也不多出本机私有字段。
func TestSyncExtraKeySetExact(t *testing.T) {
	m := syncExtraMap(t, &Request{Kind: "http"})
	want := []string{
		"desc", "summary", "headers", "params",
		"retType", "retParams", "retSample", "retContentType",
		"bodyType", "body", "bodyForm", "bodyDescs", "bodyFields",
		"auth", "settings", "script", "vars", "asserts",
	}
	if len(m) != len(want) {
		t.Errorf("extra 键数 = %d, want %d: %v", len(m), len(want), m)
	}
	for _, key := range want {
		if _, ok := m[key]; !ok {
			t.Errorf("extra 缺少键 %s", key)
		}
	}
	if _, ok := m["protocol"]; ok {
		t.Error("protocol 由服务端/Web 维护，mygo 不应覆盖")
	}
}

// 请求体原文：优先使用旧 data 字段；只有 json/text 才走 body；写入时同样遵守。
func TestSyncBodyTextPrefersDataAndRestrictsTypes(t *testing.T) {
	jsonReq := &Request{Kind: "http", BodyType: "json", BodyRaw: `{"raw":1}`, BodyData: `{"data":1}`}
	if got := syncExtraMap(t, jsonReq)["body"]; got != `{"data":1}` {
		t.Errorf("body = %v, want legacy data", got)
	}
	// 服务端下发 body 文本时，已有 data 的请求写 data，否则写 raw。
	applyRequestExtra(jsonReq, `{"bodyType":"json","body":"{\"server\":1}"}`)
	if jsonReq.BodyData != `{"server":1}` || jsonReq.BodyRaw != `{"raw":1}` {
		t.Errorf("apply body with legacy data = %q/%q", jsonReq.BodyData, jsonReq.BodyRaw)
	}
	rawOnly := &Request{Kind: "http", BodyType: "text"}
	applyRequestExtra(rawOnly, `{"bodyType":"text","body":"server","bodyData":"ignored"}`)
	if rawOnly.BodyRaw != "server" {
		t.Errorf("apply body without data = %q", rawOnly.BodyRaw)
	}
	form := &Request{Kind: "http", BodyType: "form", BodyRaw: "legacy-raw", BodyForm: []KV{{Name: "f", Value: "1", Enabled: true}}}
	if got := syncExtraMap(t, form)["body"]; got != "" {
		t.Errorf("form request 不应发送 body 原文: %v", got)
	}
	applyRequestExtra(form, `{"body":"should-not-land"}`)
	if form.BodyRaw != "legacy-raw" {
		t.Errorf("form request 被 body 覆盖: %q", form.BodyRaw)
	}
}
