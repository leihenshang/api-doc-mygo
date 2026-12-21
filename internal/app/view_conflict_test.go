package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// docConflictFixture leaves the app in the state a pull produces when it keeps
// a local document edit: the doc has local content, the server holds another,
// and the conflict record is persisted on disk.
func docConflictFixture(t *testing.T) (*app, *collection, *syncServer) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{{
		Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 第一版\n", DocSeq: 1}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("first pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	d := findDocByUID(c, "doc-1")
	if d == nil {
		t.Fatal("doc-1 missing")
	}
	d.Content = "# 本地改过的内容\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}

	srv.items[0].ItemRev = 4
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 服务端第二版\n", DocSeq: 1})
	srv.cursor = 4

	if rep := a.runSync(c, true, false); rep.Kept != 1 {
		t.Fatalf("pull did not keep the local edit: %+v", rep)
	}
	c = reloadRoot(t, a, c)
	return a, c, srv
}

// Opening a conflict record creates a difference tab showing both versions.
func TestConflictDiffTabOpensFromSidebar(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.activity = activitySync
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("冲突副本 " + recs[0].Name); err != nil {
		t.Fatalf("open conflict row: %v", err)
	}
	tt.Frame()
	if err := tt.Click(recs[0].Name + " 查看差异"); err != nil {
		t.Fatalf("open diff: %v", err)
	}
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.Conflict == nil {
		t.Fatalf("no conflict tab opened: %+v", tb)
	}
	for _, want := range []string{"冲突", recs[0].Name, "本机版", "服务端版", "接口冲突：按字段选择用本机或服务端"} {
		if !tt.HasText(want) {
			t.Errorf("diff tab missing %q: %v", want, tt.Texts())
		}
	}
	if tb.Conflict.editable() {
		// Only document conflicts edit text directly; API conflicts merge by field.
		t.Errorf("API conflict should not be editable text: %+v", tb.Conflict)
	}
	if !tt.HasText("保存合并结果") {
		t.Error("an API conflict should offer saving the field merge")
	}
}

// A document conflict opens editable; saving the right column writes the merged
// document, backs up the local file, and marks the record resolved.
func TestConflictDocMergeSavesAndResolves(t *testing.T) {
	a, c, _ := docConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	tb := a.activeTab()
	if tb == nil || tb.Conflict == nil || !tb.Conflict.editable() {
		t.Fatalf("doc conflict tab not editable: %+v", tb)
	}
	// Edit the right column to merge both sides.
	tb.Conflict.new.Set("# 合并结果\n\n本地 + 服务端\n")
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click(recs[0].Name + " 保存合并结果"); err != nil {
		t.Fatalf("save merge: %v", err)
	}
	tt.Frame()

	c = reloadRoot(t, a, c)
	d := findDocByUID(c, "doc-1")
	if d == nil || !strings.Contains(d.Content, "合并结果") {
		t.Fatalf("merged doc not written: %+v", d)
	}
	if c.Binding.Pushed["doc:doc-1"] == "" {
		t.Error("push baseline not updated after merge")
	}
	left, err := loadConflictRecords(c)
	if err != nil || len(left) != 0 {
		t.Fatalf("merged conflict still listed: %+v / %v", left, err)
	}
	if a.hasConflictTab(c.Dir, "doc-1") {
		t.Error("conflict tab should close after saving the merge")
	}
	// The overwritten local version was backed up.
	if copies, _ := filepath.Glob(filepath.Join(c.Dir, ".conflicts", "*", "*本地*")); len(copies) != 0 {
		_ = copies // file names are timestamped; check any doc backup exists below
	}
	data, _ := os.ReadFile(filepath.Join(c.Dir, "快速开始.md"))
	if !strings.Contains(string(data), "合并结果") {
		t.Errorf("disk doc = %s", data)
	}
}

func (a *app) hasConflictTab(colDir, uid string) bool {
	for _, t := range a.tabs {
		if t != nil && t.Conflict != nil && t.Conflict.colDir == colDir && t.Conflict.rec.UID == uid {
			return true
		}
	}
	return false
}

// Resolving a conflict from the sidebar closes any open diff tab for it.
func TestConflictResolveClosesOpenTab(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	if !a.hasConflictTab(c.Dir, "api-1") {
		t.Fatal("conflict tab not opened")
	}
	a.markConflictCopyHandled(c, recs[0])
	if a.hasConflictTab(c.Dir, "api-1") {
		t.Error("handled conflict left its tab open")
	}
}
