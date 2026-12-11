package app

import (
	"encoding/json"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"
)

// A copied prompt names a resource by uid, so the MCP side has to resolve one.
// These cases close that loop: the uid the menu copies is the uid a tool takes.
func TestMCPResolvesResourcesByUID(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())

	// get_request by uid.
	out, err := mcpInvoke(t, tools, "get_request", map[string]any{
		"collection": "collection-111", "id": "request-222",
	})
	if err != nil {
		t.Fatalf("get_request by uid: %v", err)
	}
	if !strings.Contains(out, "登录") {
		t.Errorf("get_request by uid returned %q, want the request", out)
	}

	// get_doc by uid.
	out, err = mcpInvoke(t, tools, "get_doc", map[string]any{
		"collection": "collection-111", "id": "doc-444",
	})
	if err != nil {
		t.Fatalf("get_doc by uid: %v", err)
	}
	if !strings.Contains(out, "说明") {
		t.Errorf("get_doc by uid returned %q, want the document", out)
	}

	// get_folder by uid, and by path: both are ids a user can copy.
	out, err = mcpInvoke(t, tools, "get_folder", map[string]any{
		"collection": "collection-111", "id": "folder-333",
	})
	if err != nil {
		t.Fatalf("get_folder by uid: %v", err)
	}
	if !strings.Contains(out, "认证") {
		t.Errorf("get_folder by uid returned %q", out)
	}
	if _, err := mcpInvoke(t, tools, "get_folder", map[string]any{
		"collection": "collection-111", "id": "认证",
	}); err != nil {
		t.Errorf("get_folder by path: %v", err)
	}
}

// The uid has to appear in the listings, otherwise an agent cannot discover it
// and the copied prompt is the only way to learn one.
func TestMCPListingsCarryUID(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	tools := a.mcpTools(mcp.NewServer())

	for _, tc := range []struct{ tool, arg, want string }{
		{"list_requests", "", "request-222"},
		{"list_docs", "", "doc-444"},
	} {
		out, err := mcpInvoke(t, tools, tc.tool, map[string]any{"collection": "collection-111"})
		if err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		if !strings.Contains(out, tc.want) {
			t.Errorf("%s output has no %s: %s", tc.tool, tc.want, out)
		}
	}

	out, err := mcpInvoke(t, tools, "get_collection", map[string]any{"collection": "collection-111"})
	if err != nil {
		t.Fatalf("get_collection: %v", err)
	}
	if !strings.Contains(out, "collection-111") {
		t.Errorf("get_collection output has no uid: %s", out)
	}
}

// The round trip an agent actually performs: list, take the uid, fetch by it.
func TestMCPUidRoundTripFromListing(t *testing.T) {
	c := metaUIDCollection(t)
	a := newApp([]*collection{c})
	a.prefs.MCPConsentDisabled = true
	tools := a.mcpTools(mcp.NewServer())

	raw, err := mcpInvoke(t, tools, "list_requests", map[string]any{"collection": "collection-111"})
	if err != nil {
		t.Fatalf("list_requests: %v", err)
	}
	var listed []map[string]any
	if err := json.Unmarshal([]byte(raw), &listed); err != nil {
		t.Fatalf("list_requests is not JSON: %v", err)
	}
	if len(listed) == 0 {
		t.Fatal("list_requests returned nothing")
	}
	uid, _ := listed[0]["uid"].(string)
	if uid == "" {
		t.Fatalf("listing has no uid: %v", listed[0])
	}
	if _, err := mcpInvoke(t, tools, "get_request", map[string]any{
		"collection": "collection-111", "id": uid,
	}); err != nil {
		t.Errorf("get_request with the uid from listing failed: %v", err)
	}
}
