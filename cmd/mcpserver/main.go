// Command mcpserver serves a collection over MCP on stdio, for clients that
// spawn a process instead of connecting to the desktop app's HTTP endpoint.
//
// It is deliberately read-only: writes are the desktop app's job, where the
// user can see the confirmation dialog and the audit panel. A spawned process
// that can silently rewrite a collection is a foot-gun, not a feature.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/redact"
)

func main() {
	var roots multiFlag
	flag.Var(&roots, "collection", "集合目录，可重复；也可用逗号分隔")
	flag.Parse()
	if len(roots) == 0 {
		fmt.Fprintln(os.Stderr, "mcpserver: 至少需要一个 -collection 目录")
		os.Exit(2)
	}

	cols, err := loadRoots(roots)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcpserver:", redact.Error(err))
		os.Exit(1)
	}
	srv := mcp.NewServer()
	srv.Audit = mcp.NewAuditLog("")
	srv.SetTools(tools(cols))
	if err := srv.ServeStdio(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mcpserver:", redact.Error(err))
		os.Exit(1)
	}
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			*m = append(*m, p)
		}
	}
	return nil
}

// root is one loaded collection directory.
type root struct {
	name string
	dir  string
}

func loadRoots(paths []string) ([]root, error) {
	var out []root
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(abs, "opencollection.yml")); err != nil {
			return nil, fmt.Errorf("%s 不是集合目录（缺少 opencollection.yml）", abs)
		}
		name := filepath.Base(abs)
		if mf, err := explorer.ReadManifest(filepath.Join(abs, "opencollection.yml")); err == nil && mf.Info.Name != "" {
			name = mf.Info.Name
		}
		out = append(out, root{name: name, dir: abs})
	}
	return out, nil
}

// entry is one request found on disk.
type entry struct {
	Root   string
	Name   string
	Method string
	URL    string
	Path   string // relative to the collection root
	Kind   string
}

func (e entry) id() string { return e.Root + "/" + e.Path }

func scanRequests(r root) []entry {
	var out []entry
	_ = filepath.WalkDir(r.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(r.dir, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			base := d.Name()
			if path != r.dir && (strings.HasPrefix(base, ".") || base == "assets" || base == "environments") {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		lowerBase := strings.ToLower(base)
		if !strings.HasSuffix(base, ".yml") && !strings.HasSuffix(base, ".yaml") {
			return nil
		}
		if lowerBase == "opencollection.yml" || lowerBase == "folder.yml" || lowerBase == "globals.yml" || lowerBase == "globals.yaml" || strings.Contains(lowerBase, ".secrets.") {
			return nil
		}
		f, err := explorer.ReadRequest(path)
		if err != nil {
			return nil
		}
		kind := f.Info.Type
		if kind == "" {
			kind = "http"
		}
		name := f.Info.Name
		if name == "" {
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		out = append(out, entry{Root: r.name, Name: name, Method: strings.ToUpper(f.HTTP.Method), URL: f.HTTP.URL, Path: rel, Kind: kind})
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// docEntry is one markdown document found on disk.
type docEntry struct {
	Root    string
	Name    string
	Path    string
	Content string
}

func scanDocs(r root) []docEntry {
	var out []docEntry
	_ = filepath.WalkDir(r.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if path != r.dir && (strings.HasPrefix(base, ".") || base == "assets") {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		if !strings.HasSuffix(base, ".md") && !strings.HasSuffix(base, ".markdown") {
			return nil
		}
		rel, _ := filepath.Rel(r.dir, path)
		rel = filepath.ToSlash(rel)
		// A README inside a folder is repository documentation, not a spec doc.
		if strings.EqualFold(base, "README.md") && rel != base {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		head, body, _ := splitFrontmatter(string(b))
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if head != "" {
			for _, line := range strings.Split(head, "\n") {
				if v, ok := strings.CutPrefix(strings.TrimSpace(line), "name:"); ok {
					if t := strings.TrimSpace(v); t != "" {
						name = t
					}
				}
			}
		}
		out = append(out, docEntry{Root: r.name, Name: name, Path: rel, Content: body})
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// splitFrontmatter mirrors the app's parser: a leading --- block is metadata,
// and a file without a closing fence is all body.
func splitFrontmatter(src string) (head, body string, ok bool) {
	if !strings.HasPrefix(src, "---") {
		return "", src, false
	}
	rest := src[3:]
	rest = strings.TrimPrefix(rest, "\r")
	if !strings.HasPrefix(rest, "\n") {
		return "", src, false
	}
	rest = rest[1:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return "", src, false
	}
	head = rest[:idx]
	body = rest[idx+4:]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	return head, body, true
}

func tools(roots []root) []mcp.Tool {
	// Rescan on every call: the standalone server runs for a long time, and a
	// collection edited by the desktop app, git or another tool must be seen
	// immediately (the old code scanned once at startup and served stale data).
	scan := func() ([]entry, []docEntry) {
		reqs := make([]entry, 0, 64)
		docs := make([]docEntry, 0, 32)
		for _, r := range roots {
			reqs = append(reqs, scanRequests(r)...)
			docs = append(docs, scanDocs(r)...)
		}
		return reqs, docs
	}
	reqs, docs := scan()
	_ = reqs
	_ = docs

	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	tool := func(name, desc string, schema map[string]any, fn func(map[string]any) (string, error)) mcp.Tool {
		// ReadOnly drives tools/list's readOnlyHint: a host that only
		// auto-approves annotated read tools otherwise asks the user to
		// approve every read.
		return mcp.Tool{Name: name, Description: desc, Group: "read", InputSchema: schema, Handler: fn, ReadOnly: true}
	}
	arg := func(args map[string]any, key string) string {
		if v, ok := args[key].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	argInt := func(args map[string]any, key string) int {
		if v, ok := args[key].(float64); ok {
			return int(v)
		}
		return 0
	}

	return []mcp.Tool{
		tool("list_collections", "列出本进程已加载的集合（只读）", map[string]any{"type": "object", "properties": map[string]any{}}, func(map[string]any) (string, error) {
			reqs, _ := scan()
			out := make([]map[string]any, 0, len(roots))
			for _, r := range roots {
				n := 0
				for _, e := range reqs {
					if e.Root == r.name {
						n++
					}
				}
				out = append(out, map[string]any{"name": r.name, "dir": "", "requests": n})
			}
			return jsonText(out)
		}),
		tool("list_requests", "列出请求（可按集合过滤）", map[string]any{"type": "object", "properties": map[string]any{
			"collection": str("集合名；留空为全部"),
		}}, func(args map[string]any) (string, error) {
			reqs, _ := scan()
			want := arg(args, "collection")
			out := make([]map[string]any, 0, len(reqs))
			for _, e := range reqs {
				if want != "" && e.Root != want {
					continue
				}
				out = append(out, map[string]any{"id": e.id(), "name": e.Name, "method": e.Method, "url": e.URL, "root": e.Root, "path": e.Path, "kind": e.Kind})
			}
			return jsonText(out)
		}),
		tool("search_requests", "按名称/URL/方法搜索请求", map[string]any{"type": "object", "properties": map[string]any{
			"query": str("搜索词"),
		}, "required": []string{"query"}}, func(args map[string]any) (string, error) {
			q := strings.ToLower(arg(args, "query"))
			if q == "" {
				return "", fmt.Errorf("缺少 query")
			}
			reqs, _ := scan()
			out := make([]map[string]any, 0, 16)
			for _, e := range reqs {
				if strings.Contains(strings.ToLower(e.Name), q) ||
					strings.Contains(strings.ToLower(e.URL), q) ||
					strings.Contains(strings.ToLower(e.Method), q) {
					out = append(out, map[string]any{"id": e.id(), "name": e.Name, "method": e.Method, "url": e.URL, "root": e.Root, "path": e.Path})
					if len(out) >= 50 {
						break
					}
				}
			}
			return jsonText(out)
		}),
		tool("get_request", "读取一个请求的完整定义", map[string]any{"type": "object", "properties": map[string]any{
			"id": str("集合名/相对路径，或唯一名称"),
		}, "required": []string{"id"}}, func(args map[string]any) (string, error) {
			reqs, _ := scan()
			id := arg(args, "id")
			var hit *entry
			var named []int
			for i := range reqs {
				if reqs[i].id() == id || reqs[i].Path == id {
					hit = &reqs[i]
					break
				}
				if reqs[i].Name == id {
					named = append(named, i)
				}
			}
			if hit == nil && len(named) == 1 {
				hit = &reqs[named[0]]
			}
			if hit == nil && len(named) > 1 {
				// 同名多请求：报 AMBIGUOUS 并列出候选，而不是静默取第一个。
				return "", &mcp.ToolError{Code: mcp.CodeAmbiguous, Message: "请求名不唯一：" + id + "，请用 集合名/相对路径 指定"}
			}
			if hit == nil {
				return "", &mcp.ToolError{Code: mcp.CodeNotFound, Message: "请求不存在：" + id}
			}
			f, err := explorer.ReadRequest(filepath.Join(rootDir(roots, hit.Root), filepath.FromSlash(hit.Path)))
			if err != nil {
				return "", err
			}
			return jsonText(map[string]any{
				"id": hit.id(), "name": hit.Name, "method": hit.Method, "url": hit.URL,
				"path": hit.Path, "root": hit.Root, "summary": f.Summary,
				"headers": f.HTTP.Headers, "params": f.HTTP.Params,
				"bodyType": f.HTTP.Body.Type, "body": f.HTTP.Body.Raw,
				"bodyFields": f.HTTP.Body.Fields, "docs": f.Docs,
			})
		}),
		tool("list_docs", "列出 Markdown 文档", map[string]any{"type": "object", "properties": map[string]any{
			"collection": str("集合名；留空为全部"),
		}}, func(args map[string]any) (string, error) {
			_, docs := scan()
			want := arg(args, "collection")
			out := make([]map[string]any, 0, len(docs))
			for _, d := range docs {
				if want != "" && d.Root != want {
					continue
				}
				out = append(out, map[string]any{"id": d.Root + "/" + d.Path, "name": d.Name, "root": d.Root, "path": d.Path})
			}
			return jsonText(out)
		}),
		tool("get_doc", "读取文档（支持 startLine/maxLines 与 outline）", map[string]any{"type": "object", "properties": map[string]any{
			"id":        str("集合名/相对路径，或唯一名称"),
			"startLine": map[string]any{"type": "number", "description": "起始行，从 1 开始"},
			"maxLines":  map[string]any{"type": "number", "description": "最多读取行数"},
			"outline":   map[string]any{"type": "boolean", "description": "只返回标题大纲"},
		}, "required": []string{"id"}}, func(args map[string]any) (string, error) {
			_, docs := scan()
			id := arg(args, "id")
			var hit *docEntry
			var named []int
			for i := range docs {
				if docs[i].Root+"/"+docs[i].Path == id || docs[i].Path == id {
					hit = &docs[i]
					break
				}
				if docs[i].Name == id {
					named = append(named, i)
				}
			}
			if hit == nil && len(named) == 1 {
				hit = &docs[named[0]]
			}
			if hit == nil && len(named) > 1 {
				return "", &mcp.ToolError{Code: mcp.CodeAmbiguous, Message: "文档名不唯一：" + id + "，请用 集合名/相对路径 指定"}
			}
			if hit == nil {
				return "", &mcp.ToolError{Code: mcp.CodeNotFound, Message: "文档不存在：" + id}
			}
			return jsonText(docSlice(*hit, argInt(args, "startLine"), argInt(args, "maxLines"), truthy(args["outline"])))
		}),
	}
}

func rootDir(roots []root, name string) string {
	for _, r := range roots {
		if r.name == name {
			return r.dir
		}
	}
	return ""
}

func truthy(v any) bool {
	b, _ := v.(bool)
	return b
}

func jsonText(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return string(b), err
}

// docSlice mirrors the app's get_doc behaviour so both transports answer the
// same shape for the same request.
func docSlice(d docEntry, startLine, maxLines int, outlineOnly bool) map[string]any {
	lines := strings.Split(d.Content, "\n")
	total := len(lines)
	out := map[string]any{"id": d.Root + "/" + d.Path, "name": d.Name, "root": d.Root, "path": d.Path, "totalLines": total}
	if outlineOnly {
		var heads []map[string]any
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
			heads = append(heads, map[string]any{"line": i + 1, "level": level, "title": strings.TrimSpace(trimmed[level:])})
		}
		out["outline"] = heads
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
	out["startLine"] = startLine
	out["endLine"] = end
	out["content"] = strings.Join(lines[startLine-1:end], "\n")
	out["truncated"] = end < total
	return out
}
