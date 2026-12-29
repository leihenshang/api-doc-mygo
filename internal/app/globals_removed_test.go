package app

// Regression checks for removing application-level global variables: legacy
// globals.yml is ignored on load, resolution and in the UI, and the MCP tools
// for it are no longer registered. Environment, collection, folder and request
// scopes stay covered by scope_vars_test.go and the environment tests.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeLegacyGlobalsCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "opencollection: 1.0.0\ninfo:\n  name: legacy\n")
	write("globals.yml", "info:\n  name: globals\nvars:\n  - name: region\n    value: global-cn\n    enabled: true\n  - name: apiKey\n    value: real-secret\n    enabled: true\n    secret: true\n")
	write("environments/dev.yml", "info:\n  name: dev\nvars:\n  - name: host\n    value: http://env.test\n    enabled: true\n")
	write("r.yml", "info:\n  name: r\n  type: http\nhttp:\n  method: GET\n  url: '{{region}}/{{host}}'\n")
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLegacyGlobalsYmlIgnoredOnLoadAndResolve(t *testing.T) {
	c := writeLegacyGlobalsCollection(t)
	if len(c.Envs) != 1 || c.Envs["dev"] == nil || len(c.Requests) != 1 {
		t.Fatalf("legacy globals.yml must not block normal loading: envs=%v requests=%d", c.Envs, len(c.Requests))
	}
	r := c.Requests[0]
	if r.URL != "{{region}}/{{host}}" {
		t.Fatalf("request URL = %q", r.URL)
	}
	// Environment still resolves; the removed global name reports missing.
	got, missing := resolveWithScopes(r.URL, c.Envs["dev"], r.Vars, r.FolderVars, r.CollectionVars)
	if got != "{{region}}/http://env.test" || len(missing) != 1 || missing[0] != "region" {
		t.Fatalf("resolve = %q missing=%v", got, missing)
	}
	a := newApp([]*collection{c})
	a.setEnvSelected(c, "dev")
	a.openRequest(r)
	tb := a.activeTab()
	if v, ok, src := a.varValueWithSource(tb, "region"); ok || src != T("未定义") {
		t.Fatalf("legacy global should not resolve: value=%q ok=%v src=%q", v, ok, src)
	}
	if v, ok, src := a.varValueWithSource(tb, "host"); !ok || v != "http://env.test" || src == "" {
		t.Fatalf("environment var lost: value=%q ok=%v src=%q", v, ok, src)
	}
}

func TestEnvDialogAndStatusBarHideLegacyGlobals(t *testing.T) {
	c := writeLegacyGlobalsCollection(t)
	a := newApp([]*collection{c})
	a.setEnvSelected(c, "dev")
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("全局变量"); ok {
		t.Errorf("status bar shows removed globals entry: %q", tt.Texts())
	}
	a.envOpen.Set(true)
	tt.Frame()
	for _, leak := range []string{"全局变量", "刷新全局变量", "可同步删除", "real-secret", "global-cn"} {
		if tt.HasText(leak) {
			t.Errorf("environment dialog leaks removed globals UI/value %q: %q", leak, tt.Texts())
		}
	}
	if !tt.HasText("环境名") || !tt.HasText("host") {
		t.Errorf("environment dialog lost its own content: %q", tt.Texts())
	}
}

func TestMCPToolsHaveNoLegacyGlobals(t *testing.T) {
	_, tools := mcpToolsFor(t)
	for _, tool := range tools {
		if tool.Name == "get_globals" || tool.Name == "set_globals" {
			t.Errorf("removed tool %q is still registered", tool.Name)
		}
	}
	if len(tools) != mcpToolCount {
		t.Errorf("registered tools = %d, want %d", len(tools), mcpToolCount)
	}
}

func TestNestedRequestNamedGlobalsStillLoads(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", "opencollection: 1.0.0\ninfo:\n  name: nested\n")
	write("sub/folder.yml", "info:\n  name: sub\n  type: folder\n")
	write("sub/globals.yml", "info:\n  name: real request\n  type: http\nhttp:\n  method: GET\n  url: http://example.test/nested\n")
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Folders) != 1 || len(c.Folders[0].Requests) != 1 {
		t.Fatalf("nested request named globals.yml was skipped: %+v", c.Folders)
	}
	if got := c.Folders[0].Requests[0].URL; got != "http://example.test/nested" {
		t.Errorf("nested request URL = %q", got)
	}
}
