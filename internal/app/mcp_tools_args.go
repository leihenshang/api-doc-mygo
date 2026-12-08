package app

// MCP 工具的参数解析与模型转换。

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// mcpToolCount is the number of registered tools. It is asserted by tests so a
// tool added without updating this constant (and the panel text) fails loudly.
func mcpProp(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

func mcpSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func mcpArgString(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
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

func mcpKVs(v any) []KV {
	rows := mcpRows(v)
	out := make([]KV, 0, len(rows))
	for _, m := range rows {
		name := mcpLookupString(m, "name")
		if name == "" {
			// A row without a key is a draft line in the UI table, not a
			// header: writing it would put an empty header on the wire.
			continue
		}
		out = append(out, KV{
			Name: name, Value: mcpLookupString(m, "value"),
			Description: mcpLookupString(m, "description"), Type: mcpLookupString(m, "type"),
			Enabled: mcpLookupBool(m, "enabled", true),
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

func applyRequestArgs(r *Request, args map[string]any) {
	set := func(name string, dst *string) {
		if v, ok := mcpLookup(args, name); ok {
			*dst = fmt.Sprint(v)
		}
	}
	set("name", &r.Name)
	set("method", &r.Method)
	set("url", &r.URL)
	set("summary", &r.Summary)
	set("folder", &r.Folder)
	set("bodyType", &r.BodyType)
	set("bodyRaw", &r.BodyRaw)
	set("docs", &r.Docs)
	set("authType", &r.AuthType)
	set("authToken", &r.AuthToken)
	if v, ok := mcpLookup(args, "timeoutSec"); ok {
		r.TimeoutSec = mcpArgInt(map[string]any{"v": v}, "v")
	}
	if v, ok := mcpLookup(args, "headers"); ok {
		r.Headers = mcpKVs(v)
	}
	if v, ok := mcpLookup(args, "params"); ok {
		r.Params = mcpKVs(v)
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
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.BodyType == "" {
		r.BodyType = "none"
	}
	if r.AuthType == "" {
		r.AuthType = "none"
	}
}

func requestMap(r *Request) map[string]any {
	out := map[string]any{
		"id": r.ID, "name": r.Name, "folder": r.Folder, "method": r.Method,
		"url": r.URL, "summary": r.Summary,
		"headers": nonBlankKVs(r.Headers), "params": nonBlankKVs(r.Params),
		"bodyType": r.BodyType, "bodyRaw": r.BodyRaw, "bodyForm": nonBlankKVs(r.BodyForm),
		"vars": nonBlankKVs(r.Vars), "fields": r.Fields, "docs": r.Docs,
		"authType": r.AuthType, "assertions": r.Assertions,
		"timeoutSec": r.TimeoutSec, "kind": r.Kind,
	}
	if r.GRPC != nil {
		out["grpc"] = r.GRPC
	}
	return out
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
	return map[string]any{"id": d.ID, "name": d.Name, "folder": d.Folder, "path": d.Path, "content": d.Content}
}

// docSlice returns a document, optionally a line window or just its heading
// outline. Long documents exceed what an agent can usefully read at once, and
// a client that gets the whole file either truncates it or burns its context.
func docSlice(d *mdDoc, startLine, maxLines int, outlineOnly bool) map[string]any {
	lines := strings.Split(d.Content, "\n")
	total := len(lines)
	out := map[string]any{
		"id": d.ID, "name": d.Name, "folder": d.Folder, "path": d.Path, "totalLines": total,
	}
	if outlineOnly {
		out["outline"] = docOutline(lines)
		return out
	}
	if startLine <= 0 {
		startLine = 1
	}
	if startLine > total {
		startLine = total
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
