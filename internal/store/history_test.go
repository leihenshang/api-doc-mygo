package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func historyTestCollection(t *testing.T) *collection {
	t.Helper()
	c := newEnvCollection(t)
	r, err := CreateRequest(c, "", "登录")
	if err != nil {
		t.Fatal(err)
	}
	r.Method, r.URL = "POST", "http://example.test/login"
	if err := SaveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, err = LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testUID(t *testing.T, c *collection) string {
	t.Helper()
	r := FindRequest(c, "登录.yml")
	if r == nil || r.UID == "" {
		t.Fatal("request UID missing")
	}
	return r.UID
}

func writeHistoryRequest(t *testing.T, c *collection, rel, uid, url string) string {
	t.Helper()
	nc, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	*c = *nc
	r := FindRequest(c, rel)
	if r == nil {
		t.Fatalf("request %q not found", rel)
	}
	r.UID, r.URL = uid, url
	if err := SaveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func TestEditHistoryRecordsBeforeContent(t *testing.T) {
	c := historyTestCollection(t)
	before, err := os.ReadFile(filepath.Join(c.Dir, "登录.yml"))
	if err != nil {
		t.Fatal(err)
	}
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")

	items := ListEditHistory(c)
	if len(items) != 1 || len(items[0].Versions) != 2 {
		t.Fatalf("history = %+v, want two versions", items)
	}
	it := items[0]
	if it.Rel != "登录.yml" || it.UID != testUID(t, c) || it.Kind != "request" {
		t.Errorf("index meta = %+v", it)
	}
	got, err := ReadEditHistorySnapshot(c, it.Key, it.Versions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(before) {
		t.Errorf("snapshot = %q, want %q", got, before)
	}
	if it.Versions[0].Source != "保存" {
		t.Errorf("source = %q", it.Versions[0].Source)
	}
}

func TestEditHistoryDedupeAndAutoMerge(t *testing.T) {
	c := historyTestCollection(t)
	// First save created one version with the initial content; re-saving the
	// same URL produces identical bytes and must not add a version.
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	base := len(ListEditHistory(c)[0].Versions)
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	if got := len(ListEditHistory(c)[0].Versions); got != base {
		t.Fatalf("duplicate save added versions: %d (base %d)", got, base)
	}
	SetEditHistorySource("自动保存")
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v3")
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v4")
	SetEditHistorySource("")
	items := ListEditHistory(c)
	if len(items[0].Versions) != base+1 {
		t.Fatalf("auto saves should merge into one: %+v", items[0].Versions)
	}
	// A manual save always adds a new version.
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v5")
	if got := len(ListEditHistory(c)[0].Versions); got != base+2 {
		t.Errorf("manual save did not add a version: %d", got)
	}
}

func TestEditHistoryRestoreAndUIDCheck(t *testing.T) {
	c := historyTestCollection(t)
	first := ListEditHistory(c)[0].Versions[0].ID
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	v2, err := os.ReadFile(filepath.Join(c.Dir, "登录.yml"))
	if err != nil {
		t.Fatal(err)
	}
	it := ListEditHistory(c)[0]
	if err := RestoreEditRevision(c, it.Key, first); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(c.Dir, "登录.yml"))
	if err != nil {
		t.Fatal(err)
	}
	items := ListEditHistory(c)
	if len(items[0].Versions) != 3 || items[0].Versions[0].Source != "恢复" {
		t.Fatalf("restore should append a 恢复 version: %+v", items[0].Versions)
	}
	// The 恢复 version holds the content that was current before restoring.
	snap, err := ReadEditHistorySnapshot(c, it.Key, items[0].Versions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(snap) != string(v2) {
		t.Errorf("restore snapshot = %q, want %q", snap, v2)
	}
	if strings.Contains(string(after), "/v2") {
		t.Errorf("file was not restored: %s", after)
	}

	// Change the file's UID so it no longer matches the history record.
	changed := strings.Replace(string(after), testUID(t, c), "api-other-9", 1)
	if err := os.WriteFile(filepath.Join(c.Dir, "登录.yml"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreEditRevision(c, it.Key, first); err == nil {
		t.Error("restore with mismatched UID should be refused")
	}
}

func TestEditHistoryRenameAndMove(t *testing.T) {
	c := historyTestCollection(t)
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	r := FindRequest(c, "登录.yml")
	if err := RenameRequestFile(c, r, "认证"); err != nil {
		t.Fatal(err)
	}
	items := ListEditHistory(c)
	if len(items) != 1 || items[0].Rel != "认证.yml" {
		t.Fatalf("history did not follow rename: %+v", items)
	}
	first := items[0].Versions[len(items[0].Versions)-1].ID
	if err := RestoreEditRevision(c, items[0].Key, first); err != nil {
		t.Fatalf("restore after rename: %v", err)
	}
}

func TestEditHistoryCleanupAndSettings(t *testing.T) {
	defer SetEditHistoryPolicy(true, 30)
	c := historyTestCollection(t)
	it := ListEditHistory(c)[0]
	// Backdate the only version so retention removes it, but the newest must stay.
	dir := filepath.Join(historyRoot(c), it.Key)
	idx, ok := loadEditHistoryIndex(dir)
	if !ok {
		t.Fatal("index missing")
	}
	idx.Versions[0].At = time.Now().AddDate(0, 0, -60)
	if err := saveEditHistoryIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
	p := EditHistoryPolicy()
	if p.Days != 30 || !p.Enabled || p.MaxVersions != 50 {
		t.Fatalf("defaults = %+v", p)
	}
	removed, err := CleanupEditHistory(c)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 0 || len(ListEditHistory(c)[0].Versions) != 1 {
		t.Errorf("newest version must be kept: removed=%d", removed)
	}

	// 全局策略改成 7 天：旧于 7 天的版本在保存新版本时自动清理。
	SetEditHistoryPolicy(true, 7)
	if got := EditHistoryPolicy(); got.Days != 7 || !got.Enabled {
		t.Fatalf("policy not updated: %+v", got)
	}
	idx, _ = loadEditHistoryIndex(dir)
	idx.Versions[0].At = time.Now().AddDate(0, 0, -10)
	if err := saveEditHistoryIndex(dir, idx); err != nil {
		t.Fatal(err)
	}
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v-after")
	if got := len(ListEditHistory(c)[0].Versions); got != 1 {
		t.Errorf("retention not applied: %d", got)
	}
	// 关闭自动清理后，CleanupEditHistory 不再删除任何版本。
	SetEditHistoryPolicy(false, 7)
	if removed, err := CleanupEditHistory(c); err != nil || removed != 0 {
		t.Errorf("disabled policy cleaned %d (err=%v)", removed, err)
	}
	SetEditHistoryPolicy(true, 30)

	// 生成两条以上版本后删一条：保留剩余版本。
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v-d1")
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v-d2")
	items := ListEditHistory(c)
	if len(items) != 1 || len(items[0].Versions) < 2 {
		t.Fatalf("precondition for delete: %+v", items)
	}
	key := items[0].Key
	ids := []string{}
	for _, v := range items[0].Versions {
		ids = append(ids, v.ID)
	}
	if err := DeleteEditRevisions(c, key, ids[:1]); err != nil {
		t.Fatal(err)
	}
	if got := len(ListEditHistory(c)[0].Versions); got != len(ids)-1 {
		t.Errorf("delete one version failed: %d, want %d", got, len(ids)-1)
	}
	if err := ClearEditHistory(c); err != nil {
		t.Fatal(err)
	}
	if len(ListEditHistory(c)) != 0 {
		t.Error("clear did not remove all history")
	}
	if _, err := os.Stat(historyRoot(c)); !os.IsNotExist(err) {
		t.Error("history dir still exists after clear")
	}
}

func TestEditHistoryPathSafetyAndExclusion(t *testing.T) {
	c := historyTestCollection(t)
	root := historyRoot(c)
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "../x"} {
		if _, ok := historySnapPath(root, bad, "id"); ok {
			t.Errorf("unsafe key %q accepted", bad)
		}
	}
	if _, ok := historySnapPath(root, "ok", "../escape"); ok {
		t.Error("unsafe snapshot id accepted")
	}
	if !rawExportSkipped(".history", true) || !rawExportSkipped(".history/settings.json", false) {
		t.Error(".history should be excluded from export")
	}
	before := takeDirSnapshot(c.Dir)
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	after := takeDirSnapshot(c.Dir)
	if !before.equal(after) {
		t.Error("writing history changed the collection directory snapshot")
	}
}

func TestEditHistoryDocRecordAndRestore(t *testing.T) {
	c := newEnvCollection(t)
	if _, err := CreateDoc(c, "", "说明"); err != nil {
		t.Fatal(err)
	}
	var err error
	c, err = LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d := AllDocs(c)[0]
	want, err := os.ReadFile(filepath.Join(c.Dir, "说明.md"))
	if err != nil {
		t.Fatal(err)
	}
	d.Content = "# 第一版\n"
	if err := SaveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, err = LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d = AllDocs(c)[0]
	d.Content = "# 第二版\n"
	if err := SaveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	items := ListEditHistory(c)
	if len(items) != 1 || items[0].Kind != "doc" || len(items[0].Versions) != 2 {
		t.Fatalf("doc history = %+v", items)
	}
	first := items[0].Versions[len(items[0].Versions)-1].ID
	snap, err := ReadEditHistorySnapshot(c, items[0].Key, first)
	if err != nil {
		t.Fatal(err)
	}
	if string(snap) != string(want) {
		t.Errorf("doc snapshot = %q, want %q", snap, want)
	}
	if err := RestoreEditRevision(c, items[0].Key, first); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(c.Dir, "说明.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(want) {
		t.Errorf("doc restore = %q, want %q", after, want)
	}
}

func TestEditHistoryLargeFileReducesFrequency(t *testing.T) {
	c := historyTestCollection(t)
	big := strings.Repeat("x", historyLargeFileBytes+1024)
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/v2")
	base := len(ListEditHistory(c)[0].Versions)
	// 两份超过 512 KiB 的旧内容在 10 分钟内只留一条。
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/"+big[:600])
	writeHistoryRequest(t, c, "登录.yml", testUID(t, c), "http://example.test/"+big[100:700])
	if got := len(ListEditHistory(c)[0].Versions); got != base+1 {
		t.Errorf("large files should be throttled: got %d, base %d", got, base)
	}
}
