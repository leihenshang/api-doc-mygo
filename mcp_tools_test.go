package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

func mcpInvoke(t *testing.T, tools []mcp.Tool, name string, args map[string]any) (string, error) {
	t.Helper()
	for _, tool := range tools {
		if tool.Name == name {
			return tool.Handler(args)
		}
	}
	t.Fatalf("tool %s not registered", name)
	return "", nil
}

func TestMCPToolRegistryAndCRUD(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())
	if len(tools) != mcpToolCount {
		t.Fatalf("tools = %d, want %d", len(tools), mcpToolCount)
	}
	created, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "frommcp", "method": "GET", "url": "http://example.test/users",
	})
	if err != nil || !strings.Contains(created, `"id"`) {
		t.Fatalf("create = %s, %v", created, err)
	}
	if len(allRequests(a.collections[0])) != 1 {
		t.Fatal("create did not refresh collection")
	}
	updated, err := mcpInvoke(t, tools, "update_request", map[string]any{"id": "frommcp.yml", "summary": "changed"})
	if err != nil || !strings.Contains(updated, "updated") {
		t.Fatalf("update = %s, %v", updated, err)
	}
	got, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "frommcp.yml"})
	if err != nil || !strings.Contains(got, "changed") {
		t.Fatalf("get = %s, %v", got, err)
	}
	if _, err := mcpInvoke(t, tools, "delete_request", map[string]any{"id": "frommcp.yml"}); err != nil {
		t.Fatal(err)
	}
	if len(trashEntries(a.collections[0])) != 1 {
		t.Fatal("delete did not move request to trash")
	}
}

func TestMCPWhitelistHidesUnapprovedRoot(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.mcpRoots = []string{"/definitely/not/this/collection"}
	tools := a.mcpTools(mcp.NewServer())
	list, err := mcpInvoke(t, tools, "list_collections", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, c.Name) {
		t.Fatalf("unapproved root leaked: %s", list)
	}
	if _, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": c.Name}); err == nil {
		t.Fatal("unapproved root was readable")
	}
}

func TestMCPSendRequestAndMissingVariable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("mcp-ok"))
	}))
	defer srv.Close()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	a.prefs.TimeoutSec = 5
	tools := a.mcpTools(mcp.NewServer())
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "send", "method": "GET", "url": srv.URL,
	}); err != nil {
		t.Fatal(err)
	}
	out, err := mcpInvoke(t, tools, "send_request", map[string]any{"id": "send.yml"})
	if err != nil || !strings.Contains(out, `"status": 201`) || !strings.Contains(out, "mcp-ok") {
		t.Fatalf("send = %s, %v", out, err)
	}
	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "missing", "method": "GET", "url": srv.URL + "/{{absent}}",
	}); err != nil {
		t.Fatal(err)
	}
	missing, err := mcpInvoke(t, tools, "send_request", map[string]any{"id": "missing.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(missing, "缺少变量") || !strings.Contains(missing, "absent") {
		t.Fatalf("missing variable not named: %s", missing)
	}
}

func TestMCPExportAndConfigJSON(t *testing.T) {
	c := newImportCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "readme.md"), []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.prefs.UpdateRepo = "https://example.test/repo"
	a.prefs.MCPAddr = "127.0.0.1:3010"
	a.prefs.MCPToken = "mcp_test"
	tools := a.mcpTools(mcp.NewServer())
	md, err := mcpInvoke(t, tools, "export_markdown", nil)
	if err != nil || !strings.Contains(md, "# import") {
		t.Fatalf("export = %q, %v", md, err)
	}
	cfg := a.mcpClientConfig()
	if !strings.Contains(cfg, "/mcp") || !strings.Contains(cfg, "mcp_test") {
		t.Fatalf("client config = %s", cfg)
	}
}

func TestMCPRunCollectionSequential(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(200)
	}))
	defer srv.Close()
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())
	for _, name := range []string{"one", "two"} {
		if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
			"name": name, "method": "GET", "url": srv.URL + "/" + name,
		}); err != nil {
			t.Fatal(err)
		}
	}
	out, err := mcpInvoke(t, tools, "run_collection", nil)
	if err != nil || calls != 2 || strings.Count(out, `"status": 200`) != 2 {
		t.Fatalf("run = %s calls=%d err=%v", out, calls, err)
	}
}

// A long document is readable in slices and by outline, so an agent does not
// have to pull the whole file (and lose the tail to truncation).
func TestMCPDocSlicingAndOutline(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())

	d, err := createDoc(c, "", "长文")
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	body.WriteString("# 第一章\n\n")
	for i := 0; i < 40; i++ {
		body.WriteString("段落内容\n")
	}
	body.WriteString("## 小节\n\n```\n# 代码里的井号不是标题\n```\n\n## 第二节\n")
	d.Content = body.String()
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}

	got, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": d.ID, "startLine": float64(1), "maxLines": float64(5)})
	if err != nil {
		t.Fatal(err)
	}
	var slice map[string]any
	if err := json.Unmarshal([]byte(got), &slice); err != nil {
		t.Fatal(err)
	}
	if slice["startLine"] != float64(1) || slice["endLine"] != float64(5) || slice["truncated"] != true {
		t.Errorf("slice = %+v", slice)
	}
	if !strings.Contains(slice["content"].(string), "第一章") {
		t.Errorf("slice content = %q", slice["content"])
	}

	out, err := mcpInvoke(t, tools, "get_doc", map[string]any{"id": d.ID, "outline": true})
	if err != nil {
		t.Fatal(err)
	}
	var ol map[string]any
	if err := json.Unmarshal([]byte(out), &ol); err != nil {
		t.Fatal(err)
	}
	headings, _ := ol["outline"].([]any)
	if len(headings) != 3 {
		t.Fatalf("outline = %+v", ol["outline"])
	}
	first := headings[0].(map[string]any)
	if first["title"] != "第一章" || first["level"] != float64(1) {
		t.Errorf("first heading = %+v", first)
	}
}

// An image sent over MCP lands in assets/ with the same hash-based name and
// relative link the editor's paste path produces.
func TestMCPSaveDocImage(t *testing.T) {
	c := newImportCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())

	d, err := createDoc(c, "", "图文")
	if err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nfake")
	got, err := mcpInvoke(t, tools, "save_doc_image", map[string]any{
		"id": d.ID, "data": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		"alt": "示意图", "append": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(got), &res); err != nil {
		t.Fatal(err)
	}
	link, _ := res["link"].(string)
	// The link is relative to the document, so a docs/ document points one
	// level up: the editor's paste path produces the same shape.
	if !strings.HasPrefix(link, "![示意图](../assets/") {
		t.Errorf("link = %q", link)
	}
	entries, err := os.ReadDir(filepath.Join(c.Dir, "assets"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("assets = %v, err=%v", entries, err)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, doc := range allDocs(reloaded) {
		if doc.ID == d.ID && strings.Contains(doc.Content, link) {
			found = true
		}
	}
	if !found {
		t.Error("image link not appended to the document")
	}
}
