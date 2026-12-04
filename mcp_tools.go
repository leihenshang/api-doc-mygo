package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/mcp"
)

// mcpToolCount is the number of registered tools. It is asserted by tests so a
// tool added without updating this constant (and the panel text) fails loudly.
const mcpToolCount = 40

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

func (a *app) mcpCollection(name string) (*collection, error) {
	if name == "" {
		c := a.currentCollection()
		if c == nil {
			return nil, errors.New(T("没有打开的集合"))
		}
		if !a.mcpRootAllowed(c) {
			return nil, fmt.Errorf(T("集合未授权：%s"), c.Name)
		}
		return c, nil
	}
	for _, c := range a.collections {
		if c.Name == name || c.Dir == name || filepath.Base(c.Dir) == name {
			if !a.mcpRootAllowed(c) {
				return nil, fmt.Errorf(T("集合未授权：%s"), name)
			}
			return c, nil
		}
	}
	return nil, fmt.Errorf(T("集合不存在：%s"), name)
}

func (a *app) mcpRequest(c *collection, id string) (*Request, error) {
	if id == "" {
		return nil, errors.New(T("缺少请求 id"))
	}
	for _, r := range allRequests(c) {
		if r.ID == id || r.Name == id {
			return r, nil
		}
	}
	return nil, fmt.Errorf(T("请求不存在：%s"), id)
}

func (a *app) mcpDoc(c *collection, id string) (*mdDoc, error) {
	if id == "" {
		return nil, errors.New(T("缺少文档 id"))
	}
	for _, d := range allDocs(c) {
		if d.ID == id || d.Path == id || d.Name == id {
			return d, nil
		}
	}
	return nil, fmt.Errorf(T("文档不存在：%s"), id)
}

func (a *app) requireWritable() error {
	if !a.mcpWritable {
		return errors.New(T("MCP 集合写入未启用"))
	}
	return nil
}

func (a *app) mcpTools(srv *mcp.Server) []mcp.Tool {
	collection := mcpProp("string", T("集合名称或目录；留空为当前集合"))
	id := mcpProp("string", T("请求/文档 id、路径或名称"))
	read := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, InputSchema: schema, Handler: fn}
	}
	write := func(name, desc, group string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Group: group, Write: true, InputSchema: schema, Handler: fn}
	}
	reqSchema := mcpSchema(map[string]any{
		"collection": collection, "id": id, "name": mcpProp("string", "名称"),
		"method": mcpProp("string", "HTTP 方法"), "url": mcpProp("string", "URL"),
		"summary": mcpProp("string", "概述"), "folder": mcpProp("string", "分组"),
		"bodyType": mcpProp("string", "none/json/text/form/raw/multipart"),
		"bodyRaw":  mcpProp("string", "原始请求体"), "docs": mcpProp("string", "请求文档"),
		"headers":    map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"params":     map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"bodyForm":   map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"vars":       map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"fields":     map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"timeoutSec": mcpProp("number", "超时秒数"),
	}, "name")

	tools := []mcp.Tool{
		read("list_collections", "列出当前工作区中已授权的集合", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
			cols := a.mcpCollections()
			out := make([]map[string]any, 0, len(cols))
			for _, c := range cols {
				out = append(out, map[string]any{"name": c.Name, "dir": c.Dir, "requests": len(allRequests(c)), "docs": len(allDocs(c))})
			}
			return mcpJSON(out)
		}),
		read("get_collection", "读取集合概况", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(map[string]any{"name": c.Name, "dir": c.Dir, "requests": len(allRequests(c)), "docs": len(allDocs(c)), "environments": c.EnvOrder})
		}),
		read("list_requests", "列出请求", "read", mcpSchema(map[string]any{"collection": collection, "folder": mcpProp("string", "按分组过滤")}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			folder := strings.Trim(mcpArgString(args, "folder"), "/")
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if folder != "" && strings.Trim(r.Folder, "/") != folder {
					continue
				}
				out = append(out, map[string]any{"id": r.ID, "name": r.Name, "method": r.Method, "url": r.URL, "folder": r.Folder, "kind": r.Kind})
			}
			return mcpJSON(out)
		}),
		read("get_request", "读取完整请求", "read", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			return mcpJSON(requestMap(r))
		}),
		read("search_requests", "按名称/URL 搜索请求", "read", mcpSchema(map[string]any{"collection": collection, "query": mcpProp("string", "搜索词")}, "query"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			q := strings.ToLower(mcpArgString(args, "query"))
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if strings.Contains(strings.ToLower(r.Name+" "+r.URL+" "+r.Method), q) {
					out = append(out, map[string]any{"id": r.ID, "name": r.Name, "method": r.Method, "url": r.URL})
				}
			}
			return mcpJSON(out)
		}),
		read("list_docs", "列出 Markdown 文档", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, d := range allDocs(c) {
				out = append(out, map[string]any{"id": d.ID, "name": d.Name, "folder": d.Folder, "path": d.Path})
			}
			return mcpJSON(out)
		}),
		read("get_doc", "读取文档内容（支持分段与标题大纲）", "read", mcpSchema(map[string]any{
			"collection": collection, "id": id,
			"startLine": mcpProp("number", "起始行，从 1 开始；留空从头读"),
			"maxLines":  mcpProp("number", "最多读取行数；留空读全文"),
			"outline":   mcpProp("boolean", "只返回标题大纲"),
		}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			return mcpJSON(docSlice(d, mcpArgInt(args, "startLine"), mcpArgInt(args, "maxLines"), mcpArgBool(args, "outline")))
		}),
		read("list_environments", "列出环境", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.EnvOrder)
		}),
		read("get_environment", "读取环境变量", "read", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env := c.Envs[mcpArgString(args, "name")]
			if env == nil {
				return "", errors.New(T("环境不存在"))
			}
			return mcpJSON(map[string]any{"name": env.Name, "vars": env.Vars})
		}),
		read("get_globals", "读取集合全局变量", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return mcpJSON(c.Globals)
		}),
		read("list_history", "列出最近请求历史", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数")}), func(args map[string]any) (string, error) {
			n := mcpArgInt(args, "limit")
			if n <= 0 || n > len(a.history) {
				n = len(a.history)
			}
			out := make([]map[string]any, 0, n)
			for _, h := range a.history[len(a.history)-n:] {
				out = append(out, map[string]any{"method": h.Method, "url": h.URL, "status": h.Status, "at": h.At})
			}
			return mcpJSON(out)
		}),
		read("get_history", "读取一条历史详情", "read", mcpSchema(map[string]any{"index": mcpProp("number", "从 0 开始")}, "index"), func(args map[string]any) (string, error) {
			i := mcpArgInt(args, "index")
			if i < 0 || i >= len(a.history) {
				return "", errors.New(T("历史条目不存在"))
			}
			h := a.history[i]
			return mcpJSON(map[string]any{"method": h.Method, "url": h.URL, "status": h.Status, "body": h.Body, "at": h.At})
		}),
		read("list_cookies", "列出 Cookie Jar", "read", mcpSchema(map[string]any{}), func(map[string]any) (string, error) {
			if a.cookies == nil {
				return "[]", nil
			}
			return mcpJSON(a.cookies.all())
		}),
		read("list_mock_routes", "列出请求上的 Mock 规则", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if r.Mock != nil {
					out = append(out, map[string]any{"id": r.ID, "name": r.Name, "status": r.Mock.Status, "delayMs": r.Mock.DelayMs, "body": r.Mock.Body})
				}
			}
			return mcpJSON(out)
		}),
		read("collection_summary", "集合统计与最近请求", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			reqs := allRequests(c)
			methods := map[string]int{}
			for _, r := range reqs {
				methods[strings.ToUpper(r.Method)]++
			}
			return mcpJSON(map[string]any{"name": c.Name, "requests": len(reqs), "docs": len(allDocs(c)), "methods": methods})
		}),
		write("create_request", "创建请求", "write", reqSchema, func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r := newRequest()
			r.Name = "MCP Request"
			applyRequestArgs(r, args)
			if err := writeImportedRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "name": r.Name})
		}),
		write("update_request", "修改请求字段", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			applyRequestArgs(r, args)
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "updated": true})
		}),
		write("delete_request", "把请求移入回收站", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := deleteRequestFile(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": r.ID})
		}),
		write("move_request", "移动请求到分组", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "folder": mcpProp("string", "目标分组")}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			id, err := moveRequestFile(c, r, mcpArgString(args, "folder"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": id})
		}),
		write("create_folder", "创建分组", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "分组名"), "parent": mcpProp("string", "父分组")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			rel, err := createFolder(c, mcpArgString(args, "parent"), mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"folder": rel})
		}),
		write("rename_folder", "重命名分组", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组路径"), "name": mcpProp("string", "新名称")}, "path", "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f := findFolder(c, mcpArgString(args, "path"))
			if f == nil {
				return "", errors.New(T("分组不存在"))
			}
			rel, err := renameFolder(c, f, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"folder": rel})
		}),
		write("delete_folder", "把分组移入回收站", "write", mcpSchema(map[string]any{"collection": collection, "path": mcpProp("string", "分组路径")}, "path"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f := findFolder(c, mcpArgString(args, "path"))
			if f == nil {
				return "", errors.New(T("分组不存在"))
			}
			rel, err := deleteFolder(c, f)
			if err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": rel})
		}),
		write("create_doc", "创建 Markdown 文档", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "文档名"), "folder": mcpProp("string", "docs 或分组"), "content": mcpProp("string", "正文")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := createDoc(c, mcpArgString(args, "folder"), mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			d.Content = mcpArgString(args, "content")
			if err := saveDoc(c, d); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "path": d.Path})
		}),
		write("update_doc", "更新文档正文", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "content": mcpProp("string", "正文")}, "id", "content"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			d.Content = mcpArgString(args, "content")
			if err := saveDoc(c, d); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "updated": true})
		}),
		write("save_doc_image", "把 base64 图片写入 assets/ 并插入 Markdown 引用", "write", mcpSchema(map[string]any{
			"collection": collection, "id": id,
			"data":   mcpProp("string", "图片 base64（可带 data:image/png;base64, 前缀）"),
			"alt":    mcpProp("string", "替代文字"),
			"append": mcpProp("boolean", "追加到文末；false 只保存文件"),
		}, "id", "data"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			data, err := decodeImageArg(mcpArgString(args, "data"))
			if err != nil {
				return "", err
			}
			link, err := saveDocImage(c, d, data, mcpArgString(args, "alt"))
			if err != nil {
				return "", err
			}
			if mcpArgBool(args, "append") {
				if !strings.HasSuffix(d.Content, "\n") {
					d.Content += "\n"
				}
				d.Content += "\n" + link + "\n"
				if err := saveDoc(c, d); err != nil {
					return "", err
				}
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": d.ID, "link": link, "appended": mcpArgBool(args, "append")})
		}),
		write("delete_doc", "把文档移入回收站", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			d, err := a.mcpDoc(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			if err := deleteDocFile(c, d); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"trashed": d.Path})
		}),
		write("set_request_vars", "替换请求变量", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "vars": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}}, "id", "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			r.Vars = mcpKVs(args["vars"])
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"count": len(r.Vars)})
		}),
		write("create_environment", "创建环境", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env, err := createEnvironment(c, mcpArgString(args, "name"))
			if err != nil {
				return "", err
			}
			env.Vars = mcpKVs(args["vars"])
			if err := saveEnvironment(c, env); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name})
		}),
		write("update_environment", "更新环境变量", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名"), "vars": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}}, "name", "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			env := c.Envs[mcpArgString(args, "name")]
			if env == nil {
				return "", errors.New(T("环境不存在"))
			}
			env.Vars = mcpKVs(args["vars"])
			if err := saveEnvironment(c, env); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"name": env.Name, "count": len(env.Vars)})
		}),
		write("delete_environment", "删除环境", "write", mcpSchema(map[string]any{"collection": collection, "name": mcpProp("string", "环境名")}, "name"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := deleteEnvironment(c, mcpArgString(args, "name")); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"deleted": true})
		}),
		write("set_globals", "写入集合全局变量", "write", mcpSchema(map[string]any{"collection": collection, "vars": map[string]any{"type": "array", "items": map[string]any{"type": "object"}}}, "vars"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			f := &explorer.EnvFile{}
			f.Info.Name = "globals"
			for _, kv := range mcpKVs(args["vars"]) {
				f.Vars = append(f.Vars, explorer.EnvVar{Name: kv.Name, Value: kv.Value, Enabled: kv.Enabled})
			}
			if err := explorer.WriteEnv(filepath.Join(c.Dir, "globals.yml"), f); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"count": len(f.Vars)})
		}),
		write("set_mock_route", "设置请求的 Mock 响应", "write", mcpSchema(map[string]any{"collection": collection, "id": id, "status": mcpProp("number", "状态码"), "body": mcpProp("string", "响应体"), "delayMs": mcpProp("number", "延迟毫秒")}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			status := mcpArgInt(args, "status")
			if status == 0 {
				status = 200
			}
			r.Mock = &mockRule{Status: status, Body: mcpArgString(args, "body"), DelayMs: mcpArgInt(args, "delayMs")}
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "status": status})
		}),
		write("delete_mock_route", "移除请求的 Mock 响应", "write", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			r.Mock = nil
			if err := saveRequest(c, r); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"id": r.ID, "deleted": true})
		}),
		read("list_trash", "列出回收站", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			out := make([]map[string]any, 0)
			for _, rel := range trashEntries(c) {
				out = append(out, map[string]any{"entry": rel, "origin": trashOrigin(c, rel)})
			}
			return mcpJSON(out)
		}),
		write("restore_trash", "恢复回收站条目", "write", mcpSchema(map[string]any{"collection": collection, "entry": mcpProp("string", "回收站条目")}, "entry"), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := restoreTrashEntry(c, mcpArgString(args, "entry")); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"restored": true})
		}),
		write("empty_trash", "清空回收站", "write", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			if err := a.requireWritable(); err != nil {
				return "", err
			}
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			if err := emptyTrash(c); err != nil {
				return "", err
			}
			a.mcpReload(c)
			return mcpJSON(map[string]any{"emptied": true})
		}),
		write("send_request", "发送单个请求并返回响应摘要", "send", mcpSchema(map[string]any{"collection": collection, "id": id}, "id"), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			r, err := a.mcpRequest(c, mcpArgString(args, "id"))
			if err != nil {
				return "", err
			}
			return mcpJSON(a.mcpSend(c, r))
		}),
		write("run_collection", "顺序执行集合请求", "send", mcpSchema(map[string]any{"collection": collection, "folder": mcpProp("string", "只跑分组")}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			folder := strings.Trim(mcpArgString(args, "folder"), "/")
			out := make([]map[string]any, 0)
			for _, r := range allRequests(c) {
				if folder != "" && strings.Trim(r.Folder, "/") != folder {
					continue
				}
				out = append(out, a.mcpSend(c, r))
			}
			return mcpJSON(out)
		}),
		read("export_markdown", "导出集合 Markdown", "read", mcpSchema(map[string]any{"collection": collection}), func(args map[string]any) (string, error) {
			c, err := a.mcpCollection(mcpArgString(args, "collection"))
			if err != nil {
				return "", err
			}
			return exportMarkdownCollection(c), nil
		}),
		read("get_audit", "读取 MCP 审计记录", "read", mcpSchema(map[string]any{"limit": mcpProp("number", "条数")}), func(args map[string]any) (string, error) {
			return mcpJSON(srv.Audit.Recent(mcpArgInt(args, "limit")))
		}),
	}
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools
}

func (a *app) mcpSend(c *collection, r *Request) map[string]any {
	if r.Kind == "sse" || r.Kind == "websocket" {
		return a.mcpStream(c, r)
	}
	if r.Kind == "grpc" {
		res := a.sendGRPC(context.Background(), r.clone(), c.Envs[a.envNames[c.Name]])
		target := ""
		if r.GRPC != nil {
			target = r.GRPC.Target
		}
		out := map[string]any{
			"id": r.ID, "name": r.Name, "kind": "grpc", "url": target,
			"code": res.Code, "status": res.StatusText, "durationMs": res.Duration.Milliseconds(),
			"body": res.Body, "messages": res.Messages,
		}
		if res.Err != nil {
			out["error"] = res.Err.Error()
		}
		return out
	}
	env := c.Envs[a.envNames[c.Name]]
	clone := r.clone()
	if clone.TimeoutSec <= 0 {
		clone.TimeoutSec = a.prefs.TimeoutSec
	}
	res := send(context.Background(), clone, env, a.client)
	out := map[string]any{
		"id": r.ID, "name": r.Name, "method": r.Method, "url": res.URL,
		"status": res.Status, "durationMs": res.Duration.Milliseconds(),
		"passed": res.Passed, "failed": res.Failed, "failures": res.Failures,
	}
	if res.Err != nil {
		out["error"] = res.Err.Error()
	}
	if len(res.Body) > 1<<20 {
		out["body"] = res.Body[:1<<20]
		out["truncated"] = true
	} else {
		out["body"] = res.Body
	}
	return out
}

// mcpStream mirrors the UI stream path but caps MCP output at 50 events or
// 10 seconds so a long-lived SSE/WS connection cannot block the tool call.
func (a *app) mcpStream(c *collection, r *Request) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env := c.Envs[a.envNames[c.Name]]
	var events []StreamEvent
	truncated := false
	onEvent := func(ev StreamEvent) {
		if len(events) >= 50 {
			truncated = true
			cancel()
			return
		}
		events = append(events, ev)
	}
	var res *result
	if r.Kind == "sse" {
		res = sendSSE(ctx, r.clone(), env, a.client, onEvent)
	} else {
		res = sendWebSocket(ctx, r.clone(), env, onEvent)
	}
	if len(events) >= 50 {
		truncated = true
	}
	out := map[string]any{
		"id": r.ID, "name": r.Name, "kind": r.Kind, "url": r.URL,
		"status": res.Status, "code": res.Code, "durationMs": res.Duration.Milliseconds(),
		"events": events, "truncated": truncated,
	}
	if res.Err != nil && ctx.Err() == nil {
		out["error"] = res.Err.Error()
	}
	return out
}

// decodeImageArg accepts a bare base64 payload or a data: URL, and rejects an
// empty or malformed one before anything is written to the collection.
func decodeImageArg(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New(T("缺少图片数据"))
	}
	if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i > 0 {
		raw = raw[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf(T("图片 base64 解析失败：%w"), err)
	}
	if len(data) == 0 {
		return nil, errors.New(T("图片数据为空"))
	}
	return data, nil
}
