package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"api-doc-mygo/internal/syncing"
)

// osHostname is a variable so tests can pin the device name.
// osHostname is a variable so tests can pin the device name.
var osHostname = os.Hostname

// syncRequestHash is the dirty check for pushing: the same request serialized
// twice yields the same hash, so an unchanged collection sends no ops.
func syncRequestHash(r *Request) string {
	if r == nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%s\n", r.UID, r.Name, r.Method, r.URL, r.Folder)
	b, _ := json.Marshal(syncExtraValues(r))
	h.Write(b)
	for _, kv := range append(append([]KV{}, r.Params...), r.Headers...) {
		fmt.Fprintf(h, "%s=%s;%t;", kv.Name, kv.Value, kv.Enabled)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// syncPayloadFor builds one api payload in the server's shape. Extra is the
// same aggregate JSON the desktop client produces, so the server and Web end
// read mygo's pushes exactly like the client's.
func syncPayloadFor(c *collection, r *Request) (json.RawMessage, error) {
	if r == nil {
		return nil, errors.New(T("请求为空"))
	}
	p := syncing.Payload{
		Name:     r.Name,
		Method:   r.Method,
		URL:      r.URL,
		GroupUID: folderUIDForPath(c, r.Folder),
	}
	b, err := json.Marshal(syncExtraValues(r))
	if err != nil {
		return nil, err
	}
	p.Extra = string(b)
	return json.Marshal(p)
}

// folderUIDForPath walks the tree to the folder's uid, which is what the
// server stores as group_uid.
func folderUIDForPath(c *collection, path string) string {
	if c == nil || path == "" {
		return ""
	}
	if f := findFolder(c, path); f != nil {
		return f.UID
	}
	return ""
}

// syncRow is one syncable table row: header, query param, form field or body
// field. One struct keeps the JSON shape the server expects for all of them.
type syncRow struct {
	Name        string `json:"name,omitempty"`
	Value       string `json:"value,omitempty"`
	FieldName   string `json:"fieldName,omitempty"`
	Type        string `json:"type,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

func rowsFromKVs(kvs []KV) []syncRow {
	out := make([]syncRow, 0, len(kvs))
	for _, kv := range kvs {
		row := syncRow{Name: kv.Name, Value: kv.Value, Description: kv.Description, Type: kv.Type}
		if !kv.Enabled {
			off := false
			row.Enabled = &off
		}
		out = append(out, row)
	}
	return out
}

func kvsFromRows(rows []syncRow) []KV {
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		name := row.Name
		if name == "" {
			name = row.FieldName
		}
		enabled := row.Enabled == nil || *row.Enabled
		out = append(out, KV{Name: name, Value: row.Value, Description: row.Description, Type: row.Type, Enabled: enabled})
	}
	return out
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// syncExtraValues is the aggregate the server stores in api.extras and hands
// back on pull. Keys follow the desktop client exactly (desc/summary/headers/
// params/ret*/body*/auth/settings/script/vars/asserts).
func syncExtraValues(r *Request) map[string]any {
	extra := map[string]any{
		"desc":           r.Docs,
		"summary":        r.Summary,
		"headers":        jsonString(rowsFromKVs(r.Headers)),
		"params":         jsonString(rowsFromKVs(r.Params)),
		"retType":        "",
		"retParams":      "",
		"retSample":      "",
		"retContentType": "",
		"bodyType":       r.BodyType,
		"body":           r.BodyRaw,
		"bodyForm":       jsonString(rowsFromKVs(r.BodyForm)),
		"bodyFields":     jsonString(bodyFieldsToRows(r.Fields)),
		"auth":           jsonString(authToMap(r)),
		"settings":       jsonString(settingsToMap(r)),
		"script":         jsonString(map[string]string{"preRequest": r.ScriptPre, "postResponse": r.ScriptPost}),
		"vars":           jsonString(rowsFromKVs(r.Vars)),
		"asserts":        jsonString(assertsToRows(r.Assertions)),
	}
	if d := r.RespDoc; d != nil {
		extra["retType"] = d.Type
		extra["retSample"] = d.Sample
		extra["retContentType"] = d.ContentType
		if len(d.Params) > 0 {
			extra["retParams"] = jsonString(d.Params)
		}
	}
	return extra
}

func bodyFieldsToRows(fields []Field) []syncRow {
	out := make([]syncRow, 0, len(fields))
	for _, f := range fields {
		out = append(out, syncRow{Name: f.Name, Type: f.Type, Required: f.Required, Description: f.Description, Example: f.Example})
	}
	return out
}

func assertsToRows(asserts []Assertion) []map[string]string {
	out := make([]map[string]string, 0, len(asserts))
	for _, a := range asserts {
		out = append(out, map[string]string{"name": a.Name, "expr": a.Expr})
	}
	return out
}

func authToMap(r *Request) map[string]string {
	return map[string]string{
		"type": r.AuthType, "username": r.AuthUser, "password": r.AuthPass,
		"token": r.AuthToken, "key": r.AuthKey, "value": r.AuthValue, "in": r.AuthIn,
	}
}

func settingsToMap(r *Request) map[string]any {
	return map[string]any{
		"timeout": r.TimeoutSec, "followRedirects": r.FollowRedirects,
		"maxRedirects": r.MaxRedirects, "insecureSsl": r.InsecureSSL != nil && *r.InsecureSSL, "encodeUrl": r.EncodeURL,
	}
}
