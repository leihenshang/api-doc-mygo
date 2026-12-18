package app

// 同步 extra 的字段行格式与解析：键名与 api-doc-go-share / 服务端 sync_payload /
// Web ApiParam 契约逐字一致。这里集中放编解码，落地逻辑不再各写一套形状。

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// syncHeaderRow 请求头行（对齐服务端 apiHeaderRow / Web ApiHeader）。
type syncHeaderRow struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// syncParamRow 请求参数行（对齐服务端 apiParamRow / Web ApiParam）。
//
// 只用一张表承载 URL 查询参数；JSON 请求体字段独立走 bodyFields（collection.Body.Fields），
// 两处互不混放，读取方不需要再按路径/类型猜测归属。
type syncParamRow struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Example     string `json:"example"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

func syncParamRowFromKV(p KV) syncParamRow {
	return syncParamRow{
		FieldName: p.Name, Type: "string", Description: p.Description, Example: p.Value,
		Enabled: disabledPtr(p.Enabled),
	}
}

// syncFormRow 请求体表单行（对齐服务端 http_request_body_form）。
type syncFormRow struct {
	Name        string `json:"name"`
	Value       string `json:"value,omitempty"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
}

// syncBodyFieldRow 请求体字段表格行（对齐共享 collection.BodyField）。
type syncBodyFieldRow struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Example     string `json:"example,omitempty"`
	Description string `json:"description,omitempty"`
}

// syncSettingsRow 请求设置行：布尔用 1/0/-1 表示 是/否/未设置。
type syncSettingsRow struct {
	Timeout         int   `json:"timeout,omitempty"`
	FollowRedirects int8  `json:"followRedirects"`
	MaxRedirects    int   `json:"maxRedirects,omitempty"`
	InsecureSSL     int8  `json:"insecureSsl"`
	EncodeURL       *bool `json:"encodeUrl,omitempty"`
}

// syncAuthRow 认证配置（对齐共享 collection.Auth 的 JSON 形态）。
// syncRespParamRow 响应字段行（对齐 Web ApiParam；五个键始终显式输出）。
type syncRespParamRow struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Example     string `json:"example"`
}

func syncResponseParamsJSON(params []respParam) string {
	if len(params) == 0 {
		return ""
	}
	rows := make([]syncRespParamRow, 0, len(params))
	for _, p := range params {
		rows = append(rows, syncRespParamRow{
			FieldName: p.FieldName, Type: p.Type, Required: p.Required,
			Description: p.Description, Example: p.Example,
		})
	}
	return marshalSyncJSON(rows)
}

type syncAuthRow struct {
	Type     string `json:"type,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Token    string `json:"token,omitempty"`
	Key      string `json:"key,omitempty"`
	Value    string `json:"value,omitempty"`
	In       string `json:"in,omitempty"`
}

type syncScriptRow struct {
	PreRequest   string `json:"preRequest,omitempty"`
	PostResponse string `json:"postResponse,omitempty"`
}

type syncScriptVar struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
}

type syncAssertRow struct {
	Name string `json:"name,omitempty"`
	Expr string `json:"expr"`
}

func disabledPtr(enabled bool) *bool {
	if enabled {
		return nil
	}
	off := false
	return &off
}

func enabledOf(p *bool) bool { return p == nil || *p }

func triFromBoolPtr(p *bool) int8 {
	if p == nil {
		return -1
	}
	if *p {
		return 1
	}
	return 0
}

func boolPtrFromTri(v int8) *bool {
	switch v {
	case 1:
		t := true
		return &t
	case 0:
		f := false
		return &f
	default:
		return nil
	}
}

func marshalSyncJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func syncHeadersJSON(headers []KV) string {
	if len(headers) == 0 {
		return ""
	}
	rows := make([]syncHeaderRow, 0, len(headers))
	for _, h := range headers {
		rows = append(rows, syncHeaderRow{Name: h.Name, Value: h.Value, Description: h.Description, Enabled: disabledPtr(h.Enabled)})
	}
	return marshalSyncJSON(rows)
}

func syncParamsJSON(r *Request) string {
	if len(r.Params) == 0 {
		return ""
	}
	rows := make([]syncParamRow, 0, len(r.Params))
	for _, p := range r.Params {
		rows = append(rows, syncParamRowFromKV(p))
	}
	return marshalSyncJSON(rows)
}

// syncBodyContent prefers Bruno's legacy data field over raw, matching the
// shared contract; text bodies only exist for json/text.
func syncBodyContent(r *Request) string {
	if strings.TrimSpace(r.BodyData) != "" {
		return r.BodyData
	}
	return r.BodyRaw
}

func bodyTextForSync(r *Request) string {
	if !strings.EqualFold(r.BodyType, "json") && !strings.EqualFold(r.BodyType, "text") {
		return ""
	}
	return syncBodyContent(r)
}

func syncBodyFormJSON(form []KV) string {
	if len(form) == 0 {
		return ""
	}
	rows := make([]syncFormRow, 0, len(form))
	for _, f := range form {
		rows = append(rows, syncFormRow{Name: f.Name, Value: f.Value, Enabled: f.Enabled, Description: f.Description, Type: f.Type})
	}
	return marshalSyncJSON(rows)
}

func syncBodyDescsJSON(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	return marshalSyncJSON(m)
}

func syncBodyFieldsJSON(r *Request) string {
	fields := r.Fields
	// JSON 请求体尚未生成字段表时按原文派生一次（离散字段表与请求体原文分离后，
	// 另一端靠字段表渲染「请求体参数」；没有字段表的旧请求不会凭空丢字段说明）。
	if len(fields) == 0 && strings.EqualFold(r.BodyType, "json") {
		if raw := strings.TrimSpace(syncBodyContent(r)); raw != "" {
			var v any
			if json.Unmarshal([]byte(raw), &v) == nil {
				fields = flattenSyncJSON("", v, nil)
			}
		}
	}
	if len(fields) == 0 {
		return ""
	}
	rows := make([]syncBodyFieldRow, 0, len(fields))
	for _, f := range fields {
		rows = append(rows, syncBodyFieldRow{Name: f.Name, Type: f.Type, Required: f.Required, Example: f.Example, Description: f.Description})
	}
	return marshalSyncJSON(rows)
}

func syncAuthJSON(r *Request) string {
	if r.AuthType == "" || strings.EqualFold(r.AuthType, "none") {
		return ""
	}
	return marshalSyncJSON(syncAuthRow{
		Type: r.AuthType, Username: r.AuthUser, Password: r.AuthPass,
		Token: r.AuthToken, Key: r.AuthKey, Value: r.AuthValue, In: r.AuthIn,
	})
}

func syncSettingsJSON(r *Request) string {
	if r.TimeoutSec == 0 && r.FollowRedirects == nil && r.MaxRedirects == 0 && r.InsecureSSL == nil && r.EncodeURL == nil {
		return ""
	}
	return marshalSyncJSON(syncSettingsRow{
		Timeout: r.TimeoutSec, FollowRedirects: triFromBoolPtr(r.FollowRedirects),
		MaxRedirects: r.MaxRedirects, InsecureSSL: triFromBoolPtr(r.InsecureSSL),
		EncodeURL: r.EncodeURL,
	})
}

func syncScriptJSON(r *Request) string {
	if strings.TrimSpace(r.ScriptPre) == "" && strings.TrimSpace(r.ScriptPost) == "" {
		return ""
	}
	return marshalSyncJSON(syncScriptRow{PreRequest: r.ScriptPre, PostResponse: r.ScriptPost})
}

func syncVarsJSON(vars []KV) string {
	if len(vars) == 0 {
		return ""
	}
	rows := make([]syncScriptVar, 0, len(vars))
	for _, v := range vars {
		rows = append(rows, syncScriptVar{Name: v.Name, Value: v.Value, Enabled: v.Enabled})
	}
	return marshalSyncJSON(rows)
}

func syncAssertsJSON(asserts []Assertion) string {
	if len(asserts) == 0 {
		return ""
	}
	rows := make([]syncAssertRow, 0, len(asserts))
	for _, a := range asserts {
		rows = append(rows, syncAssertRow{Name: a.Name, Expr: a.Expr})
	}
	return marshalSyncJSON(rows)
}

// ---- JSON 展平（请求体字段表，与 Web / 客户端同口径）----

func flattenSyncJSON(prefix string, v any, out []Field) []Field {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			typ := syncJSONTypeName(t[k])
			out = append(out, Field{Name: p, Type: typ, Example: syncJSONExample(t[k])})
			out = flattenSyncJSON(p, t[k], out)
		}
	case []any:
		if prefix == "" || len(t) == 0 {
			return out
		}
		if m, ok := t[0].(map[string]any); ok {
			out = flattenSyncJSON(prefix+"[]", m, out)
		}
	}
	return out
}

func syncJSONTypeName(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if t == float64(int64(t)) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "string"
}

func syncJSONExample(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}
