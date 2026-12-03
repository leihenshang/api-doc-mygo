package main

import (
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
	if len(tools) != 39 {
		t.Fatalf("tools = %d, want 39", len(tools))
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
