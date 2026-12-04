package main

// MCP 工具的参数解析与模型转换。

import (
	"encoding/json"
	"fmt"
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

func mcpKVs(v any) []KV {
	list, _ := v.([]any)
	out := make([]KV, 0, len(list))
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		enabled := true
		if b, ok := m["enabled"].(bool); ok {
			enabled = b
		}
		out = append(out, KV{
			Name: mcpArgString(m, "name"), Value: mcpArgString(m, "value"),
			Description: mcpArgString(m, "description"), Type: mcpArgString(m, "type"),
			Enabled: enabled,
		})
	}
	return out
}

func mcpFields(v any) []Field {
	list, _ := v.([]any)
	out := make([]Field, 0, len(list))
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		required, _ := m["required"].(bool)
		out = append(out, Field{
			Name: mcpArgString(m, "name"), Type: mcpArgString(m, "type"),
			Example: mcpArgString(m, "example"), Description: mcpArgString(m, "description"),
			Required: required,
		})
	}
	return out
}

func applyRequestArgs(r *Request, args map[string]any) {
	set := func(name string, dst *string) {
		if v, ok := args[name]; ok {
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
	if v, ok := args["timeoutSec"]; ok {
		r.TimeoutSec = mcpArgInt(map[string]any{"v": v}, "v")
	}
	if v, ok := args["headers"]; ok {
		r.Headers = mcpKVs(v)
	}
	if v, ok := args["params"]; ok {
		r.Params = mcpKVs(v)
	}
	if v, ok := args["bodyForm"]; ok {
		r.BodyForm = mcpKVs(v)
	}
	if v, ok := args["vars"]; ok {
		r.Vars = mcpKVs(v)
	}
	if v, ok := args["fields"]; ok {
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
		"url": r.URL, "summary": r.Summary, "headers": r.Headers, "params": r.Params,
		"bodyType": r.BodyType, "bodyRaw": r.BodyRaw, "bodyForm": r.BodyForm,
		"vars": r.Vars, "docs": r.Docs, "assertions": r.Assertions,
		"timeoutSec": r.TimeoutSec, "kind": r.Kind,
	}
	if r.GRPC != nil {
		out["grpc"] = r.GRPC
	}
	return out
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
