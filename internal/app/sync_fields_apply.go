package app

// 把服务端 extra 反向写回 Request：逐个键容错解析，空串清空、缺键不动、
// 非法内容保留旧值。与 sync_fields.go 的输出形状一一对应。

import (
	"encoding/json"
	"strconv"
	"strings"
)

func applyRequestExtra(r *Request, extraJSON string) {
	raw := strings.TrimSpace(extraJSON)
	if raw == "" || r == nil {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	if v, ok := m["desc"].(string); ok {
		r.Docs = v
	}
	if v, ok := m["summary"].(string); ok {
		r.Summary = v
	}
	if r.Kind == "grpc" {
		return
	}
	if v, ok := m["headers"].(string); ok {
		applySyncHeaders(r, v)
	}
	if v, ok := m["params"].(string); ok {
		applySyncParams(r, v)
	}
	applySyncResponseDoc(r, m)
	applySyncExtended(r, m)
}

func applySyncHeaders(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.Headers = nil
		return
	}
	var rows []syncHeaderRow
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		out = append(out, KV{Name: row.Name, Value: row.Value, Description: row.Description, Enabled: enabledOf(row.Enabled)})
	}
	r.Headers = out
}

func applySyncParams(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.Params = nil
		if strings.EqualFold(r.BodyType, "json") {
			clearSyncBody(r)
		}
		return
	}
	var rows []syncParamRow
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	bodyStart := -1
	for i, row := range rows {
		if strings.ContainsAny(row.FieldName, ".[") || !syncIsStringish(row.Type) {
			bodyStart = i
			break
		}
	}
	params := make([]KV, 0, len(rows))
	var bodyRows []syncParamRow
	for i, row := range rows {
		if bodyStart >= 0 && i >= bodyStart {
			bodyRows = append(bodyRows, row)
			continue
		}
		params = append(params, KV{
			Name: row.FieldName, Value: row.Example, Description: row.Description,
			Enabled: enabledOf(row.Enabled),
		})
	}
	r.Params = params
	switch {
	case len(bodyRows) > 0:
		if b, err := json.Marshal(unflattenSyncRows(bodyRows)); err == nil {
			clearSyncBody(r)
			r.BodyType = "json"
			r.BodyRaw = string(b)
		}
	case strings.EqualFold(r.BodyType, "json"):
		clearSyncBody(r)
	}
}

func clearSyncBody(r *Request) {
	r.BodyType = ""
	r.BodyRaw = ""
	r.BodyData = ""
	r.BodyForm = nil
	r.Fields = nil
	r.BodyDescs = nil
}

func syncIsStringish(typ string) bool {
	return typ == "" || strings.EqualFold(typ, "string")
}

func unflattenSyncRows(rows []syncParamRow) any {
	root := map[string]any{}
	for _, row := range rows {
		tokens := strings.Split(row.FieldName, ".")
		cur := root
		for i, token := range tokens {
			isArr := strings.HasSuffix(token, "[]")
			key := strings.TrimSuffix(token, "[]")
			last := i == len(tokens)-1
			if isArr {
				arr := syncEnsureArray(cur, key)
				if last {
					if len(arr) == 0 {
						cur[key] = []any{syncTypedLeaf(row)}
					}
					break
				}
				cur = syncEnsureArrayElemMap(arr, cur, key)
				continue
			}
			if last {
				if _, exists := cur[key]; !exists {
					cur[key] = syncTypedLeaf(row)
				}
				break
			}
			cur = syncEnsureObject(cur, key)
		}
	}
	return root
}

func syncEnsureArray(m map[string]any, key string) []any {
	if arr, ok := m[key].([]any); ok {
		return arr
	}
	arr := []any{}
	m[key] = arr
	return arr
}

func syncEnsureArrayElemMap(arr []any, parent map[string]any, key string) map[string]any {
	if len(arr) == 0 {
		elem := map[string]any{}
		parent[key] = []any{elem}
		return elem
	}
	if elem, ok := arr[0].(map[string]any); ok {
		return elem
	}
	elem := map[string]any{}
	parent[key] = []any{elem}
	return elem
}

func syncEnsureObject(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	next := map[string]any{}
	m[key] = next
	return next
}

func syncTypedLeaf(row syncParamRow) any {
	switch row.Type {
	case "object":
		return map[string]any{}
	case "array":
		return []any{}
	case "null":
		return nil
	case "boolean":
		b, _ := strconv.ParseBool(row.Example)
		return b
	case "integer":
		n, err := strconv.ParseInt(row.Example, 10, 64)
		if err != nil {
			return 0
		}
		return n
	case "number":
		f, err := strconv.ParseFloat(row.Example, 64)
		if err != nil {
			return 0
		}
		return f
	default:
		return row.Example
	}
}

func applySyncResponseDoc(r *Request, m map[string]any) {
	_, hasType := m["retType"]
	_, hasParams := m["retParams"]
	_, hasSample := m["retSample"]
	_, hasContentType := m["retContentType"]
	if !hasType && !hasParams && !hasSample && !hasContentType {
		return
	}
	doc := r.RespDoc
	if doc == nil {
		doc = &respDoc{}
	}
	if v, ok := m["retType"].(string); ok {
		doc.Type = v
	}
	if v, ok := m["retContentType"].(string); ok {
		doc.ContentType = v
	}
	if v, ok := m["retParams"].(string); ok {
		if strings.TrimSpace(v) == "" {
			doc.Params = nil
		} else {
			var params []respParam
			if json.Unmarshal([]byte(v), &params) == nil {
				doc.Params = params
			}
		}
	}
	if v, ok := m["retSample"].(string); ok {
		if doc.Sample != v {
			doc.Status, doc.Headers = 0, nil
		}
		doc.Sample = v
	}
	if doc.Type == "" && len(doc.Params) == 0 && doc.Sample == "" && doc.ContentType == "" {
		r.RespDoc = nil
		return
	}
	r.RespDoc = doc
}

func applySyncExtended(r *Request, m map[string]any) {
	if v, ok := m["bodyType"].(string); ok {
		r.BodyType = v
	}
	if v, ok := m["body"].(string); ok {
		applySyncBodyText(r, v)
	}
	if v, ok := m["bodyForm"].(string); ok {
		applySyncBodyForm(r, v)
	}
	if v, ok := m["bodyDescs"].(string); ok {
		applySyncBodyDescs(r, v)
	}
	if v, ok := m["bodyFields"].(string); ok {
		applySyncBodyFields(r, v)
	}
	if v, ok := m["auth"].(string); ok {
		applySyncAuth(r, v)
	}
	if v, ok := m["settings"].(string); ok {
		applySyncSettings(r, v)
	}
	if v, ok := m["script"].(string); ok {
		applySyncScript(r, v)
	}
	if v, ok := m["vars"].(string); ok {
		applySyncVars(r, v)
	}
	if v, ok := m["asserts"].(string); ok {
		applySyncAsserts(r, v)
	}
}

func applySyncBodyText(r *Request, s string) {
	if !strings.EqualFold(r.BodyType, "json") && !strings.EqualFold(r.BodyType, "text") {
		return
	}
	if strings.TrimSpace(r.BodyData) != "" {
		r.BodyData = s
		return
	}
	r.BodyRaw = s
}

func applySyncBodyForm(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.BodyForm = nil
		return
	}
	var rows []struct {
		Name        string `json:"name"`
		Value       string `json:"value"`
		Enabled     *bool  `json:"enabled"`
		Description string `json:"description"`
		Type        string `json:"type"`
	}
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		out = append(out, KV{Name: row.Name, Value: row.Value, Enabled: enabledOf(row.Enabled), Description: row.Description, Type: row.Type})
	}
	r.BodyForm = out
}

func applySyncBodyDescs(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.BodyDescs = nil
		return
	}
	var descs map[string]string
	if json.Unmarshal([]byte(s), &descs) != nil {
		return
	}
	r.BodyDescs = descs
}

func applySyncBodyFields(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.Fields = nil
		return
	}
	var rows []syncBodyFieldRow
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	fields := make([]Field, 0, len(rows))
	for _, row := range rows {
		fields = append(fields, Field{Name: row.Name, Type: row.Type, Required: row.Required, Description: row.Description, Example: row.Example})
	}
	r.Fields = fields
}

func applySyncAuth(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.AuthType = "none"
		r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn = "", "", "", "", "", ""
		return
	}
	var row syncAuthRow
	if json.Unmarshal([]byte(s), &row) != nil {
		return
	}
	if row.Type == "" {
		row.Type = "none"
	}
	r.AuthType = row.Type
	r.AuthUser, r.AuthPass = row.Username, row.Password
	r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn = row.Token, row.Key, row.Value, row.In
}

func applySyncSettings(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.TimeoutSec = 0
		r.FollowRedirects = nil
		r.MaxRedirects = 0
		r.InsecureSSL = nil
		r.EncodeURL = nil
		return
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &raw) != nil {
		return
	}
	// Replace the whole settings block, matching the "settings is one object"
	// contract. Missing timeout/maxRedirects mean zero; tri-state booleans
	// default to unset when the key is absent.
	r.TimeoutSec, r.MaxRedirects = 0, 0
	r.FollowRedirects, r.InsecureSSL, r.EncodeURL = nil, nil, nil
	if v, ok := raw["timeout"]; ok {
		var n int
		if json.Unmarshal(v, &n) == nil {
			r.TimeoutSec = n
		}
	}
	if v, ok := raw["maxRedirects"]; ok {
		var n int
		if json.Unmarshal(v, &n) == nil {
			r.MaxRedirects = n
		}
	}
	if v, ok := raw["followRedirects"]; ok {
		if p, ok := parseSyncTriBool(v); ok {
			r.FollowRedirects = p
		}
	}
	if v, ok := raw["insecureSsl"]; ok {
		if p, ok := parseSyncTriBool(v); ok {
			r.InsecureSSL = p
		}
	}
	if v, ok := raw["encodeUrl"]; ok {
		if string(v) == "null" {
			r.EncodeURL = nil
		} else {
			var b bool
			if json.Unmarshal(v, &b) == nil {
				r.EncodeURL = &b
			}
		}
	}
}

// parseSyncTriBool accepts the current tri-state integers and the older
// boolean/null values mygo used to push, so reading old server rows still works.
func parseSyncTriBool(raw json.RawMessage) (*bool, bool) {
	trimmed := strings.TrimSpace(string(raw))
	switch trimmed {
	case "null":
		return nil, true
	case "true":
		t := true
		return &t, true
	case "false":
		f := false
		return &f, true
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		switch n {
		case 1:
			t := true
			return &t, true
		case 0:
			f := false
			return &f, true
		case -1:
			return nil, true
		}
	}
	return nil, false
}

func applySyncScript(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.ScriptPre, r.ScriptPost = "", ""
		return
	}
	var row syncScriptRow
	if json.Unmarshal([]byte(s), &row) != nil {
		return
	}
	r.ScriptPre, r.ScriptPost = row.PreRequest, row.PostResponse
}

func applySyncVars(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.Vars = nil
		return
	}
	var rows []struct {
		Name    string `json:"name"`
		Value   string `json:"value"`
		Enabled *bool  `json:"enabled"`
	}
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		out = append(out, KV{Name: row.Name, Value: row.Value, Enabled: enabledOf(row.Enabled)})
	}
	r.Vars = out
}

func applySyncAsserts(r *Request, s string) {
	if strings.TrimSpace(s) == "" {
		r.Assertions = nil
		return
	}
	var rows []syncAssertRow
	if json.Unmarshal([]byte(s), &rows) != nil {
		return
	}
	out := make([]Assertion, 0, len(rows))
	for _, row := range rows {
		out = append(out, Assertion{Name: row.Name, Expr: row.Expr})
	}
	r.Assertions = out
}
