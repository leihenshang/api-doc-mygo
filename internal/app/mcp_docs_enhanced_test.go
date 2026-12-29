package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/mcp"
)

func decodeMCPMap(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("不是 JSON 对象：%v\n%s", err, out)
	}
	return m
}

func decodeMCPList(t *testing.T, out string) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("不是 JSON 数组：%v\n%s", err, out)
	}
	return rows
}

func findListedDoc(rows []map[string]any, name string) map[string]any {
	for _, row := range rows {
		if row["name"] == name {
			return row
		}
	}
	return nil
}

func TestMCPListDocsSummaryAndVersion(t *testing.T) {
	a, tools := mcpToolsFor(t)
	created, err := mcpInvoke(t, tools, "create_doc", map[string]any{
		"name": "指南", "content": "# 标题\n\nhello world",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := decodeMCPMap(t, created)["id"].(string)

	rows := decodeMCPList(t, mustInvoke(t, tools, "list_docs", nil))
	guide := findListedDoc(rows, "指南")
	if guide == nil {
		t.Fatalf("list_docs = %+v", rows)
	}
	if got := guide["words"].(float64); got != 13 {
		t.Errorf("words = %v, want 13", got)
	}
	version, _ := guide["version"].(string)
	if len(version) != 16 || strings.Trim(version, "0123456789abcdef") != "" {
		t.Errorf("version = %q, want 16 lowercase hex chars", version)
	}
	updatedAt, _ := guide["updatedAt"].(string)
	if _, err := time.Parse(time.RFC3339, updatedAt); err != nil {
		t.Errorf("updatedAt = %q: %v", updatedAt, err)
	}

	detail := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))
	if detail["version"] != version {
		t.Errorf("get_doc version = %v, list_docs = %v", detail["version"], version)
	}
	if detail["updatedAt"] != updatedAt || detail["words"] != guide["words"] {
		t.Errorf("get_doc summary = %v/%v, list_docs = %v/%v", detail["updatedAt"], detail["words"], updatedAt, guide["words"])
	}

	if _, err := mcpInvoke(t, tools, "move_doc", map[string]any{"id": id, "folder": "docs/sub"}); err != nil {
		t.Fatalf("move_doc: %v", err)
	}
	rows = decodeMCPList(t, mustInvoke(t, tools, "list_docs", nil))
	moved := findListedDoc(rows, "指南")
	if moved == nil || moved["path"] != "docs/sub/指南.md" {
		t.Fatalf("moved doc = %+v", moved)
	}
	if moved["version"] != version {
		t.Errorf("moving changed the content version: %v -> %v", version, moved["version"])
	}
	_ = a
}

func mustInvoke(t *testing.T, tools []mcp.Tool, name string, args map[string]any) string {
	t.Helper()
	out, err := mcpInvoke(t, tools, name, args)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func TestMCPUpdateDocVersionCheck(t *testing.T) {
	_, tools := mcpToolsFor(t)
	created := decodeMCPMap(t, mustInvoke(t, tools, "create_doc", map[string]any{"name": "版本", "content": "v1"}))
	id := created["id"].(string)
	version := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))["version"].(string)

	_, err := mcpInvoke(t, tools, "update_doc", map[string]any{
		"id": id, "content": "stale write", "expectedVersion": "0000000000000000",
	})
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeConflict {
		t.Fatalf("stale expectedVersion error = %v, want CONFLICT", err)
	}
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))
	if got["content"] != "v1\n" {
		t.Errorf("stale write changed content: %v", got["content"])
	}

	if _, err := mcpInvoke(t, tools, "update_doc", map[string]any{
		"id": id, "content": "v2", "expectedVersion": version,
	}); err != nil {
		t.Fatalf("matching expectedVersion: %v", err)
	}
	got = decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))
	if got["content"] != "v2\n" || got["version"] == version {
		t.Errorf("after update = %v (version %v)", got["content"], got["version"])
	}
	if _, err := mcpInvoke(t, tools, "update_doc", map[string]any{"id": id, "content": "v3"}); err != nil {
		t.Fatalf("update without expectedVersion: %v", err)
	}
}

func TestMCPUpsertDoc(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := current(t, a)

	res := decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{"name": "Guide", "content": "one"}))
	if res["action"] != "created" || res["id"] == "" {
		t.Fatalf("create upsert = %+v", res)
	}
	id := res["id"].(string)
	if _, err := os.Stat(filepath.Join(c.Dir, "Guide.md")); err != nil {
		t.Fatalf("created file missing: %v", err)
	}

	res = decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{"name": "Guide", "content": "one"}))
	if res["action"] != "unchanged" || res["id"] != id {
		t.Fatalf("same-content upsert = %+v, want unchanged %s", res, id)
	}

	res = decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{"name": "Guide.md", "content": "one\ntwo"}))
	if res["action"] != "updated" || res["id"] != id {
		t.Fatalf("update upsert = %+v", res)
	}
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))
	if !strings.Contains(got["content"].(string), "one\ntwo") {
		t.Errorf("content after upsert = %q", got["content"])
	}

	// dryRun reports created without touching disk.
	res = decodeMCPMap(t, mustInvoke(t, tools, "upsert_doc", map[string]any{
		"name": "Later", "content": "x", "dryRun": true,
	}))
	if res["action"] != "created" || res["dryRun"] != true {
		t.Errorf("dryRun upsert = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "Later.md")); err == nil {
		t.Error("dryRun wrote a document")
	}

	// expectedVersion rejects a write against a stale read.
	ver := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": id}))["version"].(string)
	_, err := mcpInvoke(t, tools, "upsert_doc", map[string]any{
		"name": "Guide", "content": "stale", "expectedVersion": "0000000000000000",
	})
	var vte *mcp.ToolError
	if !errors.As(err, &vte) || vte.Code != mcp.CodeConflict {
		t.Fatalf("upsert stale expectedVersion error = %v, want CONFLICT", err)
	}
	if _, err := mcpInvoke(t, tools, "upsert_doc", map[string]any{
		"name": "Guide", "content": "one\ntwo\nthree", "expectedVersion": ver,
	}); err != nil {
		t.Fatalf("upsert matching expectedVersion: %v", err)
	}

	// Two documents with the same display name in one folder are ambiguous.
	write := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(c.Dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("dup-a.md", "---\nuid: dup-a\nname: 重名\nseq: 1\n---\nA\n")
	write("dup-b.md", "---\nuid: dup-b\nname: 重名\nseq: 2\n---\nB\n")
	a.mcpReload(c)
	_, err = mcpInvoke(t, tools, "upsert_doc", map[string]any{"name": "重名", "content": "z"})
	if err == nil {
		t.Fatal("duplicate display names should fail")
	}
	var te *mcp.ToolError
	if !errors.As(err, &te) || te.Code != mcp.CodeConflict {
		t.Errorf("duplicate display names error = %v, want CONFLICT", err)
	}
}

func TestMCPCreateFolderByPath(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := current(t, a)

	res := decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"path": "a/b/c"}))
	if res["path"] != "a/b/c" || res["uid"] == "" {
		t.Fatalf("create_folder path = %+v", res)
	}
	uid := res["uid"].(string)
	for _, dir := range []string{"a", "a/b", "a/b/c"} {
		b, err := os.ReadFile(filepath.Join(c.Dir, filepath.FromSlash(dir), "folder.yml"))
		if err != nil {
			t.Fatalf("folder.yml missing in %s: %v", dir, err)
		}
		if !strings.Contains(string(b), "uid:") {
			t.Errorf("%s/folder.yml has no uid: %q", dir, b)
		}
	}

	// Existing paths are returned as they are.
	res = decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"path": "a/b"}))
	if res["path"] != "a/b" || res["uid"] == "" {
		t.Errorf("existing create_folder path = %+v", res)
	}
	res = decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"path": "a/b/c"}))
	if res["uid"] != uid {
		t.Errorf("repeated create_folder path changed uid: %v -> %v", uid, res["uid"])
	}

	// parent accepts a full path that does not exist yet.
	res = decodeMCPMap(t, mustInvoke(t, tools, "create_folder", map[string]any{"name": "leaf", "parent": "x/y"}))
	if res["path"] != "x/y/leaf" {
		t.Errorf("create_folder under new parent path = %+v", res)
	}
	if _, err := mcpInvoke(t, tools, "create_folder", map[string]any{"path": "../evil"}); err == nil {
		t.Error("create_folder accepted an escaping path")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(c.Dir), "evil")); err == nil {
		t.Error("create_folder wrote outside the collection")
	}
}

func TestMCPMoveDocFixesLinks(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := current(t, a)
	if err := os.MkdirAll(filepath.Join(c.Dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "assets", "pic.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	create := func(name, content string) string {
		res := decodeMCPMap(t, mustInvoke(t, tools, "create_doc", map[string]any{"name": name, "content": content}))
		return res["id"].(string)
	}
	create("target", "# target")
	guideID := create("guide", "# guide\n\n[target](target.md)\n\n![pic](assets/pic.png)")
	create("index", "# index\n\n[guide](guide.md#part)")
	create("code", "```\n[x](missing.md)\n```\n\n`[y](missing2.md)`")

	// Code blocks and inline code are not links, so the only broken link is
	// index's after guide moves.
	res := decodeMCPMap(t, mustInvoke(t, tools, "move_doc", map[string]any{"id": guideID, "folder": "docs/sub"}))
	if res["moved"] != true || res["folder"] != "docs/sub" || res["path"] != "docs/sub/guide.md" {
		t.Fatalf("move_doc = %+v", res)
	}
	if fixed := res["linksFixed"].(float64); fixed != 0 {
		t.Errorf("linksFixed = %v, want 0 without fixLinks", fixed)
	}
	guide, err := os.ReadFile(filepath.Join(c.Dir, "docs", "sub", "guide.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(guide), "[target](../../target.md)") || !strings.Contains(string(guide), "![pic](../../assets/pic.png)") {
		t.Errorf("moved doc links not rewritten: %s", guide)
	}
	index, err := os.ReadFile(filepath.Join(c.Dir, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "[guide](guide.md#part)") {
		t.Errorf("index changed without fixLinks: %s", index)
	}
	issues := decodeMCPMap(t, mustInvoke(t, tools, "check_doc_links", nil))
	if broken := issues["broken"].(float64); broken != 1 {
		t.Fatalf("broken links = %v, want 1 (index only): %+v", broken, issues)
	}
	first := issues["issues"].([]any)[0].(map[string]any)
	if first["source"] != "index.md" || first["reason"] != "目标不存在" {
		t.Errorf("issue = %+v", first)
	}

	// fixLinks rewrites relative links in other documents that pointed at the
	// moved document, keeping anchors.
	create("mover", "# mover")
	create("linker", "# linker\n\n[m](mover.md#sec)")
	res = decodeMCPMap(t, mustInvoke(t, tools, "move_doc", map[string]any{"id": "mover.md", "folder": "other", "fixLinks": true}))
	if res["linksFixed"].(float64) != 1 || res["path"] != "other/mover.md" {
		t.Errorf("move with fixLinks = %+v", res)
	}
	linker, err := os.ReadFile(filepath.Join(c.Dir, "linker.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(linker), "[m](other/mover.md#sec)") {
		t.Errorf("incoming link not rewritten: %s", linker)
	}
	issues = decodeMCPMap(t, mustInvoke(t, tools, "check_doc_links", nil))
	if broken := issues["broken"].(float64); broken != 1 {
		t.Errorf("broken links = %v, want only index's leftover: %+v", broken, issues)
	}
	rows := decodeMCPList(t, mustInvoke(t, tools, "list_docs", nil))
	if row := findListedDoc(rows, "guide"); row == nil || row["id"] != guideID {
		t.Errorf("doc id changed after moves: %+v", row)
	}
}

func TestMCPPreviewImportApplyAndRestoreBatch(t *testing.T) {
	a, tools := mcpToolsFor(t)
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "existing", "content": "old"})
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "keep", "folder": "notes", "content": "same"})
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "drop", "folder": "notes", "content": "drop me"})

	docs := []any{
		map[string]any{"name": "newdoc", "content": "fresh"},
		map[string]any{"name": "existing", "content": "updated"},
		map[string]any{"name": "keep", "folder": "notes", "content": "same"},
	}
	args := map[string]any{"docs": docs, "deleteMissing": true, "pruneFolder": "notes"}
	preview := decodeMCPMap(t, mustInvoke(t, tools, "preview_doc_import", args))
	if preview["dryRun"] != true || preview["created"].(float64) != 1 || preview["updated"].(float64) != 1 ||
		preview["unchanged"].(float64) != 1 || preview["deleted"].(float64) != 1 || preview["failed"].(float64) != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	deletedItems, _ := preview["deletedItems"].([]any)
	if len(deletedItems) != 1 || deletedItems[0].(map[string]any)["path"] != "notes/drop.md" {
		t.Errorf("preview deletedItems = %+v", deletedItems)
	}
	c := current(t, a)
	if _, err := os.Stat(filepath.Join(c.Dir, "newdoc.md")); err == nil {
		t.Fatal("preview created a file")
	}
	if b, _ := os.ReadFile(filepath.Join(c.Dir, "existing.md")); !strings.Contains(string(b), "old") {
		t.Fatalf("preview changed existing.md: %s", b)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "notes", "drop.md")); err != nil {
		t.Fatalf("preview deleted drop.md: %v", err)
	}

	res := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", args))
	if res["created"].(float64) != 1 || res["updated"].(float64) != 1 || res["unchanged"].(float64) != 1 ||
		res["deleted"].(float64) != 1 || res["failed"].(float64) != 0 {
		t.Fatalf("import = %+v", res)
	}
	batchID, _ := res["batch"].(string)
	if batchID == "" {
		t.Fatal("import did not return a batch id")
	}
	c = current(t, a)
	if b, err := os.ReadFile(filepath.Join(c.Dir, "newdoc.md")); err != nil || !strings.Contains(string(b), "fresh") {
		t.Fatalf("newdoc.md = %q, %v", b, err)
	}
	if b, _ := os.ReadFile(filepath.Join(c.Dir, "existing.md")); !strings.Contains(string(b), "updated") {
		t.Fatalf("existing.md = %q", b)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "notes", "drop.md")); err == nil {
		t.Fatal("drop.md still exists after deleteMissing")
	}
	if len(trashEntries(c)) == 0 {
		t.Fatal("deleted doc did not go to trash")
	}

	// Repeating the same import changes nothing.
	repeat := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", args))
	if repeat["unchanged"].(float64) != 3 || repeat["created"].(float64) != 0 ||
		repeat["updated"].(float64) != 0 || repeat["deleted"].(float64) != 0 {
		t.Fatalf("repeat import = %+v", repeat)
	}

	batches := decodeMCPList(t, mustInvoke(t, tools, "list_doc_batches", nil))
	found := false
	for _, b := range batches {
		if b["id"] == batchID {
			found = true
			if b["created"].(float64) != 1 || b["updated"].(float64) != 1 || b["deleted"].(float64) != 1 {
				t.Errorf("batch summary = %+v", b)
			}
		}
	}
	if !found {
		t.Fatalf("batch %s not listed: %+v", batchID, batches)
	}

	// Dry-run restore reports the plan and writes nothing.
	plan := decodeMCPMap(t, mustInvoke(t, tools, "restore_doc_batch", map[string]any{"batch": batchID, "dryRun": true}))
	if plan["dryRun"] != true || plan["restored"].(float64) != 3 || plan["skipped"].(float64) != 0 {
		t.Fatalf("restore dryRun = %+v", plan)
	}
	if b, _ := os.ReadFile(filepath.Join(c.Dir, "existing.md")); !strings.Contains(string(b), "updated") {
		t.Fatalf("restore dryRun changed existing.md: %q", b)
	}

	restored := decodeMCPMap(t, mustInvoke(t, tools, "restore_doc_batch", map[string]any{"batch": batchID}))
	if restored["restored"].(float64) != 3 || restored["failed"].(float64) != 0 {
		t.Fatalf("restore = %+v", restored)
	}
	c = current(t, a)
	if _, err := os.Stat(filepath.Join(c.Dir, "newdoc.md")); err == nil {
		t.Fatal("restore did not remove the batch-created doc")
	}
	if b, _ := os.ReadFile(filepath.Join(c.Dir, "existing.md")); !strings.Contains(string(b), "old") {
		t.Fatalf("restore did not bring back old content: %q", b)
	}
	if b, err := os.ReadFile(filepath.Join(c.Dir, "notes", "drop.md")); err != nil || !strings.Contains(string(b), "drop me") {
		t.Fatalf("restore did not bring back deleted doc: %q, %v", b, err)
	}
}

func TestMCPRestoreBatchSkipsChangedDoc(t *testing.T) {
	_, tools := mcpToolsFor(t)
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "doc", "content": "v1"})
	res := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", map[string]any{
		"docs": []any{map[string]any{"name": "doc", "content": "v2"}},
	}))
	batchID := res["batch"].(string)
	mustInvoke(t, tools, "update_doc", map[string]any{"id": "doc.md", "content": "v3"})

	out := decodeMCPMap(t, mustInvoke(t, tools, "restore_doc_batch", map[string]any{"batch": batchID}))
	if out["restored"].(float64) != 0 || out["skipped"].(float64) != 1 {
		t.Fatalf("restore over a changed doc = %+v", out)
	}
	item := out["items"].([]any)[0].(map[string]any)
	if item["result"] != "skipped" || item["reason"] != "内容已变化" {
		t.Errorf("restore item = %+v", item)
	}
	got := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": "doc.md"}))
	if got["content"] != "v3\n" {
		t.Errorf("changed doc was overwritten: %v", got["content"])
	}
}

func TestMCPImportDocsMovesByUIDAndFixesLinks(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := current(t, a)
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "a", "content": "# a\n\n[b](from/sub/b.md)"})
	created := decodeMCPMap(t, mustInvoke(t, tools, "create_doc", map[string]any{
		"name": "b", "folder": "from/sub", "content": "# b\n\n[a](../../a.md)",
	}))
	uid := created["id"].(string)

	previewArgs := map[string]any{
		"docs":     []any{map[string]any{"uid": uid, "name": "b", "folder": "to", "content": "# b\n\n[a](../../a.md)"}},
		"fixLinks": true,
	}
	preview := decodeMCPMap(t, mustInvoke(t, tools, "preview_doc_import", previewArgs))
	if preview["moved"].(float64) != 1 || preview["failed"].(float64) != 0 {
		t.Fatalf("preview move = %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "from", "sub", "b.md")); err != nil {
		t.Fatalf("preview moved the file: %v", err)
	}

	res := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", previewArgs))
	if res["moved"].(float64) != 1 || res["batch"] == "" {
		t.Fatalf("import move = %+v", res)
	}
	c = current(t, a)
	if _, err := os.Stat(filepath.Join(c.Dir, "from", "sub", "b.md")); err == nil {
		t.Fatal("source file still exists after move")
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, "to", "b.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "[a](../a.md)") || !strings.Contains(string(b), "uid: "+uid) {
		t.Errorf("moved doc content = %q", b)
	}
	aContent, err := os.ReadFile(filepath.Join(c.Dir, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(aContent), "[b](to/b.md)") {
		t.Errorf("incoming link not updated: %q", aContent)
	}
	issues := decodeMCPMap(t, mustInvoke(t, tools, "check_doc_links", nil))
	if broken := issues["broken"].(float64); broken != 0 {
		t.Errorf("broken links after import move = %v: %+v", broken, issues)
	}
}

func TestMCPImportDocsPartialFailureAndDryRun(t *testing.T) {
	a, tools := mcpToolsFor(t)
	docs := []any{
		map[string]any{"name": "bad", "folder": "../escape", "content": "x"},
		map[string]any{"name": "ok", "content": "fine"},
	}
	preview := decodeMCPMap(t, mustInvoke(t, tools, "preview_doc_import", map[string]any{"docs": docs}))
	if preview["failed"].(float64) != 1 || preview["created"].(float64) != 1 {
		t.Fatalf("preview with bad item = %+v", preview)
	}
	c := current(t, a)
	if _, err := os.Stat(filepath.Join(c.Dir, "ok.md")); err == nil {
		t.Fatal("preview wrote ok.md")
	}

	dry := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", map[string]any{"docs": docs, "dryRun": true}))
	if dry["dryRun"] != true || dry["failed"].(float64) != 1 || dry["created"].(float64) != 1 {
		t.Fatalf("dryRun import = %+v", dry)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "ok.md")); err == nil {
		t.Fatal("dryRun import wrote ok.md")
	}

	res := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", map[string]any{"docs": docs}))
	if res["failed"].(float64) != 1 || res["created"].(float64) != 1 {
		t.Fatalf("import with bad item = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "ok.md")); err != nil {
		t.Fatalf("ok.md missing after import: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(c.Dir), "escape")); err == nil {
		t.Fatal("import created an escaping folder")
	}

	// A malformed entry still protects the document it names from deleteMissing.
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "guard", "folder": "notes", "content": "keep"})
	guard := decodeMCPMap(t, mustInvoke(t, tools, "preview_doc_import", map[string]any{
		"docs":          []any{map[string]any{"name": "guard", "folder": "notes"}},
		"deleteMissing": true,
		"pruneFolder":   "notes",
	}))
	if guard["failed"].(float64) != 1 || guard["deleted"].(float64) != 0 {
		t.Fatalf("malformed entry caused deletion: %+v", guard)
	}

	// A stale expectedVersion fails only that entry.
	mustInvoke(t, tools, "create_doc", map[string]any{"name": "ver", "content": "1"})
	stale := decodeMCPMap(t, mustInvoke(t, tools, "import_docs", map[string]any{
		"docs": []any{map[string]any{"name": "ver", "content": "2", "expectedVersion": "0000000000000000"}},
	}))
	if stale["failed"].(float64) != 1 || stale["updated"].(float64) != 0 {
		t.Fatalf("stale import entry = %+v", stale)
	}
	if got := decodeMCPMap(t, mustInvoke(t, tools, "get_doc", map[string]any{"id": "ver.md"})); got["content"] != "1\n" {
		t.Errorf("stale import changed content: %v", got["content"])
	}
}
