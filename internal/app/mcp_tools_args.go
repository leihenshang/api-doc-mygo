package app

// MCP 工具的参数解析与模型转换。

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
)

func mcpProp(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

// mcpEnumProp is a string property with a closed set of values. Clients validate
// it statically and models stop guessing "GET" for a method or "json" for a
// weird body type.
func mcpEnumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func mcpSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// strictSchema marks a top-level tool schema as additionalProperties:false so
// an unknown argument (a misspelled key like `body` for `bodyRaw`) is rejected
// instead of silently ignored and reported as a successful write. Nested row
// schemas stay permissive: a read-back KV row carries uid/secret.
func strictSchema(s map[string]any) map[string]any {
	if s == nil {
		return s
	}
	if _, ok := s["properties"]; ok {
		s["additionalProperties"] = false
	}
	return s
}

func mcpArgString(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// mcpRawString reads a string argument without trimming leading or trailing
// whitespace. Document bodies and Mock response bodies keep their exact bytes:
// trimming a Markdown body stripped trailing indentation and blank lines, and
// the same document written via create_doc vs upsert_doc differed.
func mcpRawString(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

// mcpContentArg reads a document content argument verbatim; a non-string value
// is an INVALID_ARG rather than a silent empty body.
func mcpContentArg(args map[string]any, key string) (string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", errInvalidArg("%s", T("content 必须是字符串"))
	}
	return s, nil
}

func mcpArgInt(args map[string]any, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return 0
}

func mcpArgBool(args map[string]any, key string) bool {
	v, _ := args[key].(bool)
	return v
}

func mcpJSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return string(b), err
}

// folderResult describes a folder the caller just created or renamed, by every
// id it can be addressed with: the uid it must quote in the next call, the path
// the store uses, and its parent. A write that returned only the path left the
// caller guessing whether it had touched the folder it meant.
func folderResult(c *collection, path string) map[string]any {
	out := map[string]any{"path": path, "uid": "", "name": filepath.Base(path), "parent": ""}
	if i := strings.LastIndex(path, "/"); i >= 0 {
		out["parent"] = path[:i]
	}
	if c == nil {
		return out
	}
	if f := findFolder(c, path); f != nil {
		out["uid"] = f.UID
		out["name"] = f.Name
		if i := strings.LastIndex(f.Path, "/"); i >= 0 {
			out["parent"] = f.Path[:i]
		} else {
			out["parent"] = ""
		}
	}
	return out
}

// mcpLookup reads one key from a tool argument map, exact match first and then
// case-insensitively. get_request returns KV rows with Go field names
// (Name/Value/Description/Enabled — model.KV has no json tags), so a client
// that feeds a read structure straight back into update_request would
// otherwise write empty rows without any error.
func mcpLookup(m map[string]any, key string) (any, bool) {
	if v, ok := m[key]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func mcpLookupString(m map[string]any, key string) string {
	v, ok := mcpLookup(m, key)
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func mcpLookupBool(m map[string]any, key string, def bool) bool {
	v, ok := mcpLookup(m, key)
	if !ok {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

// mcpLookupText reports the value as text and whether the key was there at all,
// so a caller can tell "clear it" (empty string sent) from "leave it alone".
func mcpLookupText(m map[string]any, key string) (string, bool) {
	v, ok := mcpLookup(m, key)
	if !ok {
		return "", false
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s), true
	}
	return fmt.Sprint(v), true
}

func mcpLookupInt(m map[string]any, key string) (int, bool) {
	v, ok := mcpLookup(m, key)
	if !ok {
		return 0, false
	}
	n, _ := mcpArgIntStrict(v)
	return n, true
}

// mcpArgIntStrict reads a number argument and reports whether it really was
// one. mcpArgInt returns 0 for a string, which made timeoutSec:"abc" silently
// fall back to the global default instead of telling the caller.
func mcpArgIntStrict(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case float32:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	}
	return 0, false
}

func mcpKVs(v any) []KV {
	return mcpKVsInherit(v, nil)
}

// mcpKVsInherit is mcpKVs for a replace-the-list write: when the caller does
// not say secret for a row, the previous row with the same name keeps its
// flag. A client echoing a read back would otherwise clear secret on every
// variable, and saveEnvironment writes a value with secret=false in plain
// text — deleting the ciphertext, not just the flag.
func mcpKVsInherit(v any, prev []KV) []KV {
	rows := mcpRows(v)
	out := make([]KV, 0, len(rows))
	for _, m := range rows {
		name := mcpLookupString(m, "name")
		if name == "" {
			// A row without a key is a draft line in the UI table, not a
			// header: writing it would put an empty header on the wire.
			continue
		}
		secret := mcpLookupBool(m, "secret", false)
		if _, given := mcpLookup(m, "secret"); !given {
			for _, old := range prev {
				if old.Name == name {
					secret = old.Secret
					break
				}
			}
		}
		out = append(out, KV{
			Name: name, Value: mcpLookupString(m, "value"),
			Description: mcpLookupString(m, "description"), Type: mcpLookupString(m, "type"),
			Enabled: mcpLookupBool(m, "enabled", true),
			Secret:  secret,
		})
	}
	return out
}

func mcpFields(v any) []Field {
	rows := mcpRows(v)
	out := make([]Field, 0, len(rows))
	for _, m := range rows {
		name := mcpLookupString(m, "name")
		if name == "" {
			continue
		}
		out = append(out, Field{
			Name: name, Type: mcpLookupString(m, "type"),
			Example: mcpLookupString(m, "example"), Description: mcpLookupString(m, "description"),
			Required: mcpLookupBool(m, "required", false),
		})
	}
	return out
}

// mcpAssertions reads the assertion table. A row needs an expression to be worth
// saving; the name is a label only, so a missing one falls back to the expression
// rather than dropping the check.
//
// The JS evaluator only binds `response` (status/body/json/headers). A model
// that copies the old schema example `res.status == 200` gets a ReferenceError
// on every send; reject the wrong alias here with the correct spelling so the
// write fails loudly instead of saving a check that can never pass.
func mcpAssertions(v any) ([]Assertion, error) {
	rows := mcpRows(v)
	out := make([]Assertion, 0, len(rows))
	for i, m := range rows {
		expr := mcpLookupString(m, "expr")
		if expr == "" {
			continue
		}
		if badAssertionAlias.MatchString(expr) {
			return nil, errInvalidArg(T("assertions[%d].expr 使用了未定义的变量 res：请把 res. 换成 response.（如 response.status === 200）"), i)
		}
		name := mcpLookupString(m, "name")
		if name == "" {
			name = expr
		}
		out = append(out, Assertion{Name: name, Expr: expr})
	}
	return out, nil
}

// badAssertionAlias matches a bare `res.` reference (the alias the old example
// taught). `response.` is the only bound object.
var badAssertionAlias = regexp.MustCompile(`\bres\.`)

// mcpRows normalizes an argument that should be an array of objects. A JSON-RPC
// client sends []any, but an in-process caller can hand over a typed slice
// ([]map[string]any). Type-asserting to []any alone dropped every row of the
// latter without an error — the same "silent empty headers" failure.
func mcpRows(v any) []map[string]any {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || rv.Kind() != reflect.Slice {
		return nil
	}
	out := make([]map[string]any, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		if m, ok := rv.Index(i).Interface().(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// resolveArgsFolder replaces a folder argument that names an existing folder
// (by uid, path or name) with that folder's real path, so applyRequestArgs
// writes a path rather than building a directory named after the uid. A
// argument that resolves to nothing is kept as-is: these write tools create the
// folder they are given, which is how "import into a new group" works.
func (a *app) resolveArgsFolder(c *collection, args map[string]any) (map[string]any, error) {
	raw, ok := mcpLookup(args, "folder")
	if !ok {
		return args, nil
	}
	arg := fmt.Sprint(raw)
	if strings.Trim(strings.TrimSpace(arg), "/") == "" {
		return args, nil
	}
	path, err := a.mcpFolderPath(c, arg, false)
	if err != nil || path == "" || path == arg {
		return args, nil
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = v
	}
	out["folder"] = path
	return out, nil
}

func applyRequestArgs(r *Request, args map[string]any) error {
	set := func(name string, dst *string) {
		if v, ok := mcpLookup(args, name); ok {
			*dst = fmt.Sprint(v)
		}
	}
	set("name", &r.Name)
	set("method", &r.Method)
	_, hasURL := mcpLookup(args, "url")
	set("url", &r.URL)
	set("summary", &r.Summary)
	set("folder", &r.Folder)
	set("bodyType", &r.BodyType)
	set("bodyRaw", &r.BodyRaw)
	set("docs", &r.Docs)
	set("authType", &r.AuthType)
	set("authToken", &r.AuthToken)
	set("scriptPre", &r.ScriptPre)
	set("scriptPost", &r.ScriptPost)
	if v, ok := mcpLookup(args, "extract"); ok {
		extract, err := mcpExtractRules(v)
		if err != nil {
			return err
		}
		r.Extract = extract
	}
	if v, ok := mcpLookup(args, "timeoutSec"); ok {
		n, ok := mcpArgIntStrict(v)
		if !ok {
			return errInvalidArg(T("timeoutSec 必须是数字：%v"), v)
		}
		r.TimeoutSec = n
	}
	if v, ok := mcpLookup(args, "headers"); ok {
		r.Headers = mcpKVs(v)
	}
	if v, ok := mcpLookup(args, "params"); ok {
		r.Params = mcpKVs(v)
		// The parameter table is the primary input in the editor: the address
		// bar mirrors it. A write that only replaces params used to leave the
		// saved URL with the old query, and opening the request then showed a
		// URL without the added or removed rows.
		_ = syncParamsToURL(r)
	} else if hasURL {
		// A caller that writes the query into `url` only (the other way to
		// express query parameters) must also land its rows in the table;
		// otherwise the table stayed empty or stale while the URL carried the
		// added parameters.
		_ = syncURLToParams(r)
	}
	if v, ok := mcpLookup(args, "bodyForm"); ok {
		r.BodyForm = mcpKVs(v)
	}
	if v, ok := mcpLookup(args, "vars"); ok {
		r.Vars = mcpKVs(v)
	}
	if v, ok := mcpLookup(args, "fields"); ok {
		r.Fields = mcpFields(v)
	}
	// assertions is returned by get_request, so a client that reads a request and
	// writes it back had to be able to set it: without this the rows were
	// silently dropped and the request came back with no checks.
	if v, ok := mcpLookup(args, "assertions"); ok {
		assertions, err := mcpAssertions(v)
		if err != nil {
			return err
		}
		r.Assertions = assertions
	}
	applyResponseArg(r, args)
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.BodyType == "" {
		r.BodyType = "none"
	}
	if r.AuthType == "" {
		r.AuthType = "none"
	}
	return nil
}

// applyResponseArg writes the response documentation (`response`), which is the
// block the UI shows under 响应字段: status, content type, JSON root type, the
// sample body, response headers and the field table. It is a different thing
// from `fields`, which is the request body's field table — writing the response
// doc into `fields` is what made agents report "响应字段 written but the UI is
// empty".
func applyResponseArg(r *Request, args map[string]any) {
	v, ok := mcpLookup(args, "response")
	if !ok {
		return
	}
	m, _ := v.(map[string]any)
	if len(m) == 0 {
		// An empty object is "nothing to say", not "clear the block": keeping it
		// a no-op makes repeated upserts stay idempotent.
		return
	}
	doc := r.EnsureRespDoc()
	if s, ok := mcpLookupText(m, "contentType"); ok {
		doc.ContentType = s
	}
	if s, ok := mcpLookupText(m, "type"); ok {
		doc.Type = s
	}
	if s, ok := mcpLookupText(m, "sample"); ok {
		doc.Sample = s
	}
	if n, ok := mcpLookupInt(m, "status"); ok {
		doc.Status = n
	}
	if hs, ok := mcpLookup(m, "headers"); ok {
		doc.Headers = mcpKVs(hs)
	}
	if fs, ok := mcpLookup(m, "fields"); ok {
		doc.Params = respParamsFromRows(fs)
	}
}

// respParamsFromRows maps the tool's field rows onto response params. `name` is
// the key the other tables use; `fieldName` is what the file format calls it,
// and both are accepted so a client can echo a read structure back.
func respParamsFromRows(v any) []respParam {
	rows := mcpRows(v)
	out := make([]respParam, 0, len(rows))
	for _, m := range rows {
		name := mcpLookupString(m, "name")
		if name == "" {
			name = mcpLookupString(m, "fieldName")
		}
		if name == "" {
			continue
		}
		out = append(out, respParam{
			FieldName:   name,
			Type:        mcpLookupString(m, "type"),
			Required:    mcpLookupBool(m, "required", false),
			Description: mcpLookupString(m, "description"),
			Example:     mcpLookupString(m, "example"),
		})
	}
	return out
}

// respDocMap renders the response documentation for get_request.
func respDocMap(d *respDoc) map[string]any {
	out := map[string]any{}
	if d == nil {
		return out
	}
	if d.Status != 0 {
		out["status"] = d.Status
	}
	if d.ContentType != "" {
		out["contentType"] = d.ContentType
	}
	if d.Type != "" {
		out["type"] = d.Type
	}
	if d.Sample != "" {
		out["sample"] = d.Sample
	}
	if hs := nonBlankKVs(d.Headers); len(hs) > 0 {
		out["headers"] = hs
	}
	fields := make([]map[string]any, 0, len(d.Params))
	for _, p := range d.Params {
		fields = append(fields, map[string]any{
			"name": p.FieldName, "type": p.Type, "required": p.Required,
			"description": p.Description, "example": p.Example,
		})
	}
	if len(fields) > 0 {
		out["fields"] = fields
	}
	return out
}

func requestMap(r *Request) map[string]any {
	out := map[string]any{
		"id": r.ID, "uid": r.UID, "name": r.Name, "folder": r.Folder, "method": r.Method,
		"url": r.URL, "summary": r.Summary,
		"headers": nonBlankKVs(r.Headers), "params": nonBlankKVs(r.Params),
		"bodyType": r.BodyType, "bodyRaw": r.BodyRaw, "bodyForm": nonBlankKVs(r.BodyForm),
		"vars": nonBlankKVs(r.Vars), "fields": r.Fields, "docs": r.Docs,
		"authType": r.AuthType, "assertions": r.Assertions,
		"scriptPre": r.ScriptPre, "scriptPost": r.ScriptPost,
		"extract":     r.Extract,
		"authSummary": authSummary(r),
		"timeoutSec":  r.TimeoutSec, "kind": r.Kind,
		// 响应文档始终给出（可能为空对象）：Agent 需要知道这个键存在，
		// 否则会以为只能写请求体字段表。
		"response": respDocMap(r.RespDoc),
	}
	if r.GRPC != nil {
		out["grpc"] = r.GRPC
	}
	return out
}

// authSummary reports the auth configuration without exposing credentials:
// which type is set, whether its secret field is filled, and for inherit where
// it comes from. Without it a model saw authType "basic" and guessed the
// interface had no auth, then overwrote it with bearer.
func authSummary(r *Request) map[string]any {
	out := map[string]any{"type": r.AuthType}
	switch r.AuthType {
	case "bearer":
		out["configured"] = r.AuthToken != ""
	case "basic":
		out["configured"] = r.AuthUser != "" || r.AuthPass != ""
	case "apikey":
		out["configured"] = r.AuthKey != ""
		out["key"] = r.AuthKey
		out["in"] = r.AuthIn
	case "inherit":
		if r.DefaultAuth != nil {
			out["inheritedType"] = r.DefaultAuth.Type
			out["source"] = "collection"
		} else {
			out["source"] = "none"
		}
	default:
		out["configured"] = false
	}
	return out
}

// mcpExtractRules reads the response extraction table; a row needs a name.
func mcpExtractRules(v any) ([]ExtractRule, error) {
	rows := mcpRows(v)
	out := make([]ExtractRule, 0, len(rows))
	for i, m := range rows {
		name := mcpLookupString(m, "name")
		if name == "" {
			return nil, errInvalidArg(T("extract[%d].name 不能为空"), i)
		}
		rule := ExtractRule{
			Name:     name,
			JSONPath: mcpLookupString(m, "json"),
			Header:   mcpLookupString(m, "header"),
		}
		if b, ok := mcpLookup(m, "status"); ok {
			if bv, ok := b.(bool); ok {
				rule.Status = bv
			}
		}
		out = append(out, rule)
	}
	return out, nil
}

// nonBlankKVs drops the editor's draft rows (no name, no value). The UI keeps
// one such row in every table so the user has something to type into, and older
// files have it persisted; an agent reading them sees a header with no name.
func nonBlankKVs(in []KV) []KV {
	out := make([]KV, 0, len(in))
	for _, kv := range in {
		if kv.Name == "" && kv.Value == "" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// compactRequestMap drops the bulk fields an agent rarely needs before it has
// decided the request is worth reading. The omitted keys are listed so a
// client can tell "empty" from "not fetched".
func compactRequestMap(m map[string]any) map[string]any {
	omitted := make([]string, 0, 4)
	for _, key := range []string{"bodyRaw", "bodyForm", "vars", "docs"} {
		if _, ok := m[key]; ok {
			delete(m, key)
			omitted = append(omitted, key)
		}
	}
	m["omitted"] = omitted
	return m
}

func docMap(d *mdDoc) map[string]any {
	return map[string]any{"id": d.ID, "uid": d.UID, "name": d.Name, "folder": d.Folder, "path": d.Path, "content": d.Content}
}

// docSlice returns a document, optionally a line window or just its heading
// outline. Long documents exceed what an agent can usefully read at once, and
// a client that gets the whole file either truncates it or burns its context.
func docSlice(d *mdDoc, startLine, maxLines int, outlineOnly bool) map[string]any {
	lines := strings.Split(d.Content, "\n")
	total := len(lines)
	out := map[string]any{
		"id": d.ID, "uid": d.UID, "name": d.Name, "folder": d.Folder, "path": d.Path, "totalLines": total,
	}
	if outlineOnly {
		out["outline"] = docOutline(lines)
		return out
	}
	if startLine <= 0 {
		startLine = 1
	}
	if startLine > total {
		// Past the end is not "the last line": reporting the final line with
		// truncated=false made a caller think it had read the requested range.
		out["startLine"] = startLine
		out["endLine"] = startLine - 1
		out["content"] = ""
		out["truncated"] = false
		out["outOfRange"] = true
		return out
	}
	end := total
	if maxLines > 0 && startLine-1+maxLines < total {
		end = startLine - 1 + maxLines
	}
	window := lines[startLine-1 : end]
	out["startLine"] = startLine
	out["endLine"] = end
	out["content"] = strings.Join(window, "\n")
	out["truncated"] = end < total
	return out
}

// docOutline lists markdown headings with their line numbers, so an agent can
// ask for the exact section it needs instead of guessing.
func docOutline(lines []string) []map[string]any {
	var out []map[string]any
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(trimmed, "#") {
			continue
		}
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level > 6 || level >= len(trimmed) || trimmed[level] != ' ' {
			continue
		}
		out = append(out, map[string]any{"line": i + 1, "level": level, "title": strings.TrimSpace(trimmed[level:])})
	}
	return out
}
