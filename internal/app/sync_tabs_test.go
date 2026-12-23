package app

// 同步后刷新已打开页签（产品确认的四条规则）：
//   1. 脏页签保留本地并提示，确认覆盖会丢编辑；
//   2. 服务器删除的条目保留页签并提示，可另存为；
//   3. 只刷新本次同步的集合的页签；
//   4. 文档页签刷新时保留查看模式。

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// syncTabsFixture lands a request and a document from the server, opens both
// in tabs, and returns the app, collection and server so a test can change the
// server side and pull again.
func syncTabsFixture(t *testing.T) (*app, *collection, *syncServer, *tab, *tab) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{
		{Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{
			Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1",
		})},
		{Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Title: "快速开始", Content: "# 第一版\n", DocSeq: 1,
		})},
	}
	srv.cursor = 2
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	r := findRequestByUID(c, "api-1")
	d := findDocByUID(c, "doc-1")
	if r == nil || d == nil {
		t.Fatalf("fixture items missing: req=%v doc=%v", r, d)
	}
	a.openRequest(r)
	reqTab := a.activeTab()
	a.openDoc(d)
	docTab := a.activeTab()
	return a, c, srv, reqTab, docTab
}

// A clean tab follows the server: the header and URL pushed from another
// machine show up in the open request tab without closing it.
func TestSyncRefreshesCleanRequestTab(t *testing.T) {
	a, c, srv, reqTab, _ := syncTabsFixture(t)

	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表", Method: "POST", URL: "https://api.example.com/v2",
		Extra: `{"headers":"[{\"name\":\"X-Token\",\"value\":\"new\",\"enabled\":true}]"}`,
	})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	a.refreshAfterSync(c)

	if reqTab.Req.Method != "POST" || reqTab.Req.URL != "https://api.example.com/v2" {
		t.Errorf("clean request tab not refreshed: %s %s", reqTab.Req.Method, reqTab.Req.URL)
	}
	if len(reqTab.Req.Headers) != 1 || reqTab.Req.Headers[0].Name != "X-Token" || reqTab.Req.Headers[0].Value != "new" {
		t.Errorf("request headers not refreshed: %+v", reqTab.Req.Headers)
	}
}

// A clean document tab gets the server body but keeps its current view mode.
func TestSyncRefreshesCleanDocTabKeepsMode(t *testing.T) {
	a, c, srv, _, docTab := syncTabsFixture(t)
	docTab.Md.mode, docTab.Md.lastMode = modeSource, modeSource

	srv.cursor++
	srv.items[1].ItemRev = srv.cursor
	srv.items[1].Payload = payloadJSON(t, syncing.Payload{
		Title: "快速开始", Content: "# 第二版\n新增内容\n", DocSeq: 1,
	})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	a.refreshAfterSync(c)

	if docTab.Doc.Content != "# 第二版\n新增内容\n" {
		t.Errorf("doc content not refreshed: %q", docTab.Doc.Content)
	}
	if got := docTab.Md.currentSource(); got != "# 第二版\n新增内容\n" {
		t.Errorf("doc editor source not refreshed: %q", got)
	}
	if docTab.Md.mode != modeSource {
		t.Errorf("doc view mode changed to %d, want source (%d)", docTab.Md.mode, modeSource)
	}
}

// A dirty tab keeps its local edits and raises a prompt; confirming overwrites
// it with the server version and clears the dirty mark.
func TestSyncKeepsDirtyTabAndPromptsOverwrite(t *testing.T) {
	a, c, srv, reqTab, _ := syncTabsFixture(t)
	reqTab.Req.URL = "https://api.example.com/local-edit"
	reqTab.Dirty = true

	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表", Method: "GET", URL: "https://api.example.com/server-v2",
	})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	a.refreshAfterSync(c)

	if reqTab.Req.URL != "https://api.example.com/local-edit" {
		t.Errorf("dirty tab was overwritten without asking: %q", reqTab.Req.URL)
	}
	if !a.confirmOpen.Get() {
		t.Fatal("dirty tab should raise an overwrite prompt")
	}
	if !strings.Contains(a.confirmText, "丢失") {
		t.Errorf("prompt should warn about losing edits: %q", a.confirmText)
	}
	if a.confirmRun == nil {
		t.Fatal("prompt has no overwrite action")
	}
	a.confirmRun()

	if reqTab.Req.URL != "https://api.example.com/server-v2" {
		t.Errorf("confirmed overwrite did not apply server version: %q", reqTab.Req.URL)
	}
	if reqTab.Dirty {
		t.Error("tab should be clean after overwrite")
	}
}

// A dirty document tab keeps the editor's content and gets the same overwrite
// prompt; confirming replaces the editor source too.
func TestSyncKeepsDirtyDocTabAndOverwrites(t *testing.T) {
	a, c, srv, _, docTab := syncTabsFixture(t)
	docTab.Md.source = "# 本地草稿\n"
	docTab.Md.code.Buffer.Reset("# 本地草稿\n")
	docTab.Md.dirty = true
	docTab.Dirty = true

	srv.cursor++
	srv.items[1].ItemRev = srv.cursor
	srv.items[1].Payload = payloadJSON(t, syncing.Payload{
		Title: "快速开始", Content: "# 服务器新版\n", DocSeq: 1,
	})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	a.refreshAfterSync(c)

	if docTab.Md.currentSource() != "# 本地草稿\n" {
		t.Fatalf("dirty doc tab was overwritten: %q", docTab.Md.currentSource())
	}
	if !a.confirmOpen.Get() || a.confirmRun == nil {
		t.Fatal("dirty doc tab should raise an overwrite prompt")
	}
	a.confirmRun()
	if got := docTab.Md.currentSource(); got != "# 服务器新版\n" {
		t.Errorf("confirmed overwrite did not refresh the editor: %q", got)
	}
	if docTab.Dirty || docTab.Md.dirty {
		t.Error("doc tab should be clean after overwrite")
	}
}

// The real sync entry point runs the tab refresh on completion, not only the
// helper: a clean tab is current right after startSync returns (headless run).
func TestStartSyncRefreshesOpenTabsOnCompletion(t *testing.T) {
	a, c, srv, reqTab, _ := syncTabsFixture(t)

	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表", Method: "GET", URL: "https://api.example.com/after-sync",
	})
	a.startSync(c, true, false)

	if reqTab.Req.URL != "https://api.example.com/after-sync" {
		t.Errorf("startSync did not refresh the open tab: %q", reqTab.Req.URL)
	}
}

// A tab whose item the server deleted stays open with its content, is marked
// as deleted, and can be saved as a new local request.
func TestServerDeletedTabStaysAndCanSaveAs(t *testing.T) {
	a, c, srv, reqTab, _ := syncTabsFixture(t)

	srv.cursor++
	srv.items = append(srv.items, syncing.Item{Type: "api", UID: "api-1", Op: "delete", ItemRev: srv.cursor})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	a.refreshAfterSync(c)

	if reqTab.Req == nil || reqTab.Req.URL != "https://api.example.com/v1" {
		t.Errorf("server-deleted tab lost its content: %+v", reqTab.Req)
	}
	if !reqTab.serverDeleted {
		t.Error("tab should be marked as server-deleted")
	}
	if findRequestByUID(c, "api-1") != nil {
		t.Error("file should be gone from the collection tree")
	}

	a.openSaveAs(reqTab)
	if !a.saveAsOpen.Get() {
		t.Fatal("Save As dialog should open for a deleted tab")
	}
	a.saveAsName = "找回的请求"
	a.saveAsFolder = ""
	a.saveAs(a.saveAsName)
	if a.saveAsOpen.Get() {
		t.Errorf("Save As failed: %q", a.saveAsErr)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "找回的请求.yml")); err != nil {
		t.Errorf("saved copy missing: %v", err)
	}
	if reqTab.serverDeleted {
		t.Error("tab should stop being marked deleted after Save As")
	}
}

// A document the server deleted keeps its content and saves as a new document
// with a fresh uid, leaving the old document untouched in the file system.
func TestServerDeletedDocTabSavesAsNewDoc(t *testing.T) {
	a, c, srv, _, docTab := syncTabsFixture(t)

	srv.cursor++
	srv.items = append(srv.items, syncing.Item{Type: "doc", UID: "doc-1", Op: "delete", ItemRev: srv.cursor})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	a.refreshAfterSync(c)

	if docTab.Doc == nil || docTab.Doc.Content != "# 第一版\n" {
		t.Fatalf("deleted doc tab lost its content: %+v", docTab.Doc)
	}
	if !docTab.serverDeleted {
		t.Fatal("doc tab should be marked as server-deleted")
	}
	a.saveDeletedDocTab(docTab)
	if docTab.serverDeleted {
		t.Error("doc tab should stop being marked deleted after Save As")
	}
	name := docTab.Doc.Name
	if _, err := os.Stat(filepath.Join(c.Dir, name+".md")); err != nil {
		t.Errorf("saved document missing: %v", err)
	}
	c = reloadRoot(t, a, c)
	if findDocByUID(c, docTab.Doc.ID) == nil {
		t.Error("the saved document should be in the collection tree")
	}
}

// Refreshing one collection's tabs must not touch another collection's tabs.
func TestSyncTabsScopedToSyncedCollection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	cA := syncTestCollection(t)
	cB := syncTestCollection(t)
	// Give B its own request file and tab.
	rB, err := createRequest(cB, "", "乙请求")
	if err != nil {
		t.Fatal(err)
	}
	cB, err = loadCollection(cB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = rB

	cB, err = loadCollection(cB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, cA, cB)
	bindTestRoot(t, a, cA, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "甲请求", Method: "GET", URL: "https://api.example.com/v1"}),
	}}
	srv.cursor = 1
	if rep := a.runSync(cA, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	cA = reloadRoot(t, a, cA)
	rA := findRequestByUID(cA, "api-1")
	a.setActiveCollection(0)
	a.openRequest(rB)
	tabB := a.activeTab()
	a.openRequest(rA)
	tabA := a.activeTab()

	srv.cursor++
	srv.items[0].ItemRev = srv.cursor
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Name: "甲请求", Method: "POST", URL: "https://api.example.com/v2"})
	if rep := a.runSync(cA, true, false); rep.hasErrors() {
		t.Fatalf("pull 2: %v", rep.Errors)
	}
	a.refreshAfterSync(cA)

	if tabA.Req.URL != "https://api.example.com/v2" {
		t.Errorf("synced collection tab not refreshed: %q", tabA.Req.URL)
	}
	if tabB.Req.URL == "https://api.example.com/v2" {
		t.Error("another collection's tab was touched")
	}
}
