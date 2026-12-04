package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Globals are the lowest-priority scope: a request variable wins, then the
// environment, and only then the collection's global mirror.
func TestGlobalVariableRanksBelowEnvironment(t *testing.T) {
	c := testDiskCollection(t)
	c.Globals = []KV{{Name: "region", Value: "global-cn", Enabled: true}}
	env := &environment{Name: "dev", Vars: []KV{{Name: "region", Value: "env-us", Enabled: true}}}
	c.Envs["dev"] = env
	c.EnvOrder = []string{"dev"}

	a := newApp([]*collection{c})
	a.envNames[c.Name] = "dev"
	r := &Request{ID: "r.yml", Name: "r", URL: "{{region}}", Method: "GET", Kind: "http"}
	a.openRequest(r)
	tb := a.activeTab()
	if tb == nil {
		t.Fatal("no tab")
	}
	if v, ok, src := a.varValueWithSource(tb, "region"); !ok || v != "env-us" || !strings.Contains(src, "环境") {
		t.Errorf("environment should win: value=%q ok=%v src=%q", v, ok, src)
	}

	// Removing the environment row falls through to the global value.
	env.Vars = nil
	if v, ok, src := a.varValueWithSource(tb, "region"); !ok || v != "global-cn" || src != "全局变量" {
		t.Errorf("global fallback: value=%q ok=%v src=%q", v, ok, src)
	}

	// A request variable still outranks both.
	tb.Req.Vars = []KV{{Name: "region", Value: "request-eu", Enabled: true}}
	if v, ok, src := a.varValueWithSource(tb, "region"); !ok || v != "request-eu" || src != "请求变量" {
		t.Errorf("request variable should win: value=%q ok=%v src=%q", v, ok, src)
	}
}

// Disabled globals do not resolve; an enabled one after a disabled one still
// wins because the scan skips disabled rows.
func TestDisabledGlobalIsIgnored(t *testing.T) {
	c := testDiskCollection(t)
	c.Globals = []KV{
		{Name: "region", Value: "off", Enabled: false},
		{Name: "region", Value: "on", Enabled: true},
	}
	a := newApp([]*collection{c})
	if v, ok := a.globalValue(c, "region"); !ok || v != "on" {
		t.Errorf("globalValue = %q, %v", v, ok)
	}
}

// The refresh action re-reads the file, so an external edit (another process,
// a teammate's commit) becomes visible without restarting the app.
func TestReloadGlobalsPicksUpExternalEdit(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})

	path := filepath.Join(c.Dir, "globals.yml")
	if err := os.WriteFile(path, []byte("info:\n  name: globals\nvars:\n  - name: region\n    value: first\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadGlobals(c); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.globalValue(c, "region"); v != "first" {
		t.Fatalf("after first reload = %q", v)
	}

	if err := os.WriteFile(path, []byte("info:\n  name: globals\nvars:\n  - name: region\n    value: second\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadGlobals(c); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.globalValue(c, "region"); v != "second" {
		t.Errorf("after second reload = %q", v)
	}
}

// A secret global never reaches the dialog, while the sender still resolves it.
// The mirror is one line now — a count and a refresh button, as the design has
// it — so there is no value to mask: nothing of it may show at all.
func TestSecretGlobalMaskedInUI(t *testing.T) {
	c := testDiskCollection(t)
	c.Globals = []KV{{Name: "apiKey", Value: "real-secret", Enabled: true, Secret: true}}
	a := newApp([]*collection{c})
	a.envOpen = true
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("来自集合根目录 globals.yml，共 1 条；优先级低于环境与请求变量，界面不会写回。") {
		t.Errorf("globals mirror missing: %q", tt.Texts())
	}
	if tt.HasText("real-secret") || tt.HasText("••••••") {
		t.Error("secret global leaked into the UI")
	}
	if v, _ := a.globalValue(c, "apiKey"); v != "real-secret" {
		t.Errorf("sender must still see the real value, got %q", v)
	}
}

// Field mappings round-trip through the shared file shape and stay sorted.
func TestFieldMappingRoundTrip(t *testing.T) {
	dir := t.TempDir()
	items := []fieldMapping{
		{UID: "f1", Field: "user.name", Type: "string", Description: "用户名"},
		{UID: "f2", Field: "data.list[].id", Type: "int64", Description: "主键"},
	}
	if err := saveFieldMappings(dir, items); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, fieldMappingsFile))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "mappings:") || !strings.Contains(s, "field: data.list[].id") {
		t.Errorf("file shape wrong:\n%s", s)
	}
	// Sorted by field path: data.list[].id before user.name.
	if strings.Index(s, "data.list[].id") > strings.Index(s, "user.name") {
		t.Errorf("rows not sorted:\n%s", s)
	}

	got, err := loadFieldMappings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Field != "data.list[].id" || got[1].Description != "用户名" {
		t.Errorf("round trip = %+v", got)
	}

	// An empty dictionary removes the file instead of leaving an empty list.
	if err := saveFieldMappings(dir, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, fieldMappingsFile)); !os.IsNotExist(err) {
		t.Errorf("empty dictionary should remove the file, stat err = %v", err)
	}
}

func TestFieldMappingValidation(t *testing.T) {
	if _, err := upsertFieldMapping(nil, fieldMapping{Field: "  "}); err == nil {
		t.Error("blank field path should be rejected")
	}
	long := strings.Repeat("a", fieldMapFieldMax+1)
	if _, err := upsertFieldMapping(nil, fieldMapping{Field: long}); err == nil {
		t.Error("over-long field path should be rejected")
	}
	items, err := upsertFieldMapping(nil, fieldMapping{Field: " a.b ", Type: " string "})
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Field != "a.b" || items[0].Type != "string" || items[0].UID == "" {
		t.Errorf("trim/uid = %+v", items[0])
	}
	// Upsert by path replaces instead of duplicating.
	items, err = upsertFieldMapping(items, fieldMapping{UID: items[0].UID, Field: "a.b", Type: "int"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Type != "int" {
		t.Errorf("upsert = %+v", items)
	}
	if left := deleteFieldMapping(items, items[0].UID); len(left) != 0 {
		t.Errorf("delete left %+v", left)
	}
}

// The dialog writes what the user typed and refuses duplicates, so a push
// cannot fail on a row the user cannot see.
func TestFieldMapDialogSavesAndRejectsDuplicate(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.fieldMapDraft = []fieldMapping{
		{UID: "f1", Field: "a.b", Type: "string", Description: "说明"},
		{UID: "f2", Field: "a.b", Type: "int"},
	}
	if err := a.saveFieldMapDraft(); err == nil {
		t.Fatal("duplicate field path should be rejected")
	}
	a.fieldMapDraft = a.fieldMapDraft[:1]
	if err := a.saveFieldMapDraft(); err != nil {
		t.Fatal(err)
	}
	items, err := loadFieldMappings(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Field != "a.b" {
		t.Errorf("saved = %+v", items)
	}

	// Blank rows left over from "+ 新增" are dropped rather than written.
	a.fieldMapDraft = append(a.fieldMapDraft, fieldMapping{UID: "empty"})
	if err := a.saveFieldMapDraft(); err != nil {
		t.Fatal(err)
	}
	if items, _ := loadFieldMappings(c.Dir); len(items) != 1 {
		t.Errorf("blank row was written: %+v", items)
	}
}

// The overview card counts the dictionary and its button opens the dialog.
func TestOverviewFieldMappingEntry(t *testing.T) {
	c := testDiskCollection(t)
	if err := saveFieldMappings(c.Dir, []fieldMapping{{UID: "f1", Field: "a.b", Type: "string"}}); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("字段映射") || !tt.HasText("共 1 条") {
		t.Errorf("overview card missing: %q", tt.Texts())
	}
	if err := tt.Click("打开字段映射"); err != nil {
		t.Fatalf("click: %v", err)
	}
	tt.Frame()
	if !a.fieldMapOpen {
		t.Error("dialog did not open")
	}
	if len(a.fieldMapDraft) != 1 {
		t.Errorf("draft not loaded: %+v", a.fieldMapDraft)
	}
}

// A subfolder README is repository documentation, not a spec document; the
// collection-root README is a document.
func TestSubfolderReadmeExcludedRootReadmeKept(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "用户"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("---\nuid: root-readme\nname: 概览\nseq: 1\n---\n根说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "用户", "README.md"), []byte("# 开发说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range allDocs(c) {
		names = append(names, d.Name)
	}
	if len(names) != 1 || names[0] != "概览" {
		t.Errorf("docs = %v, want only the root README", names)
	}
}

// Lifecycle metadata is read from the file, shown as a badge, and preserved on
// save: the server owns it and a local edit must not erase it.
func TestLifecycleBadgeAndPreserve(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: life\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := "info:\n  name: 老接口\n  type: http\n  seq: 1\nmeta:\n  uid: api-old\n  status: 3\n  version: v1.2.0\n  deprecated_at: '2026-01-01T00:00:00Z'\nhttp:\n  method: GET\n  url: https://example.com/old\n"
	if err := os.WriteFile(filepath.Join(dir, "老接口.yml"), []byte(req), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	if r.LifecycleStatus != lifecycleDeprecated || r.Version != "v1.2.0" {
		t.Fatalf("lifecycle not loaded: %+v", r)
	}
	label, kind := lifecycleLabel(r)
	if label != "已废弃" || kind != "deprecated" {
		t.Errorf("label = %q/%q", label, kind)
	}

	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("已废弃") {
		t.Errorf("tree badge missing: %q", tt.Texts())
	}

	// Saving must keep the meta block intact.
	r.Name = "老接口（改名）"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "老接口.yml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"status: 3", "version: v1.2.0", "deprecated_at:"} {
		if !strings.Contains(s, want) {
			t.Errorf("save dropped %q:\n%s", want, s)
		}
	}
}
