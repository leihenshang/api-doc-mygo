package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

// writeCollection lays out a minimal collection with one request and one doc.
func writeCollection(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "opencollection: 1.0.0\ninfo:\n  name: 独立集合\n")
	write("用户/列表.yml", "info:\n  name: 列表\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: https://api.example.com/users\n")
	write("docs/指南.md", "---\nuid: doc-1\nname: 指南\nseq: 1\n---\n# 指南\n\n正文\n\n## 小节\n")
	write("用户/README.md", "# 开发说明\n")
	return dir
}

func TestLoadRootsAndScan(t *testing.T) {
	dir := writeCollection(t)
	roots, err := loadRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || roots[0].name != "独立集合" {
		t.Fatalf("roots = %+v", roots)
	}
	reqs := scanRequests(roots[0])
	if len(reqs) != 1 || reqs[0].Name != "列表" || reqs[0].Method != "GET" {
		t.Fatalf("requests = %+v", reqs)
	}
	if !strings.Contains(reqs[0].URL, "/users") {
		t.Errorf("url = %q", reqs[0].URL)
	}
	docs := scanDocs(roots[0])
	if len(docs) != 1 || docs[0].Name != "指南" {
		t.Fatalf("docs = %+v", docs)
	}
	if strings.Contains(docs[0].Content, "uid:") {
		t.Errorf("frontmatter not stripped: %q", docs[0].Content)
	}
}

func TestToolsReadOnlyAndSliceDocs(t *testing.T) {
	dir := writeCollection(t)
	roots, err := loadRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	list := tools(roots)
	for _, tl := range list {
		if tl.Write {
			t.Errorf("standalone server exposed a write tool: %s", tl.Name)
		}
	}
	invoke := func(name string, args map[string]any) string {
		for _, tl := range list {
			if tl.Name == name {
				out, err := tl.Handler(args)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				return out
			}
		}
		t.Fatalf("tool %s missing", name)
		return ""
	}

	var reqs []map[string]any
	if err := json.Unmarshal([]byte(invoke("search_requests", map[string]any{"query": "users"})), &reqs); err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || reqs[0]["name"] != "列表" {
		t.Errorf("search = %+v", reqs)
	}

	var doc map[string]any
	if err := json.Unmarshal([]byte(invoke("get_doc", map[string]any{"id": "指南", "outline": true})), &doc); err != nil {
		t.Fatal(err)
	}
	heads, _ := doc["outline"].([]any)
	if len(heads) != 2 {
		t.Errorf("outline = %+v", doc["outline"])
	}
}

// The stdio loop answers initialize, lists tools, and calls one — the three
// things an MCP client does before it can use the server.
func TestServeStdioRoundTrip(t *testing.T) {
	dir := writeCollection(t)
	roots, err := loadRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	srv := mcp.NewServer()
	srv.Audit = mcp.NewAuditLog("")
	srv.SetTools(tools(roots))

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_requests","arguments":{}}}`,
		`not json`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("responses = %d: %q", len(lines), out.String())
	}
	var init map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &init); err != nil {
		t.Fatal(err)
	}
	if init["result"] == nil {
		t.Errorf("initialize result missing: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"tools"`) {
		t.Errorf("tools/list: %s", lines[1])
	}
	if !strings.Contains(lines[2], "列表") {
		t.Errorf("tools/call: %s", lines[2])
	}
	if !strings.Contains(lines[3], "parse error") {
		t.Errorf("bad json should answer with parse error: %s", lines[3])
	}
}
