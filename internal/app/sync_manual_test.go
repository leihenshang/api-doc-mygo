package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// Manual sync (the only mode): the timer only polls state and flags updates;
// nothing is pulled or pushed until the user clicks a sync action.
func TestManualPollOnlyReportsUpdateAndPullClearsIt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: "api", UID: "api-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Name: "远端接口", Method: "GET", URL: "https://example.test/api",
		})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	a.pollManualUpdates()
	if !a.syncHasRemoteUpdate(c) {
		t.Fatal("poll should report newer server state")
	}
	if len(allRequests(c)) != 0 {
		t.Error("poll must not pull or create local requests")
	}
	if len(srv.pushes) != 0 {
		t.Error("poll must not push")
	}
	if c.Binding.Cursor != 0 {
		t.Errorf("poll changed cursor to %d", c.Binding.Cursor)
	}

	a.startSync(c, true, false)
	live := a.currentCollection()
	if live == nil {
		t.Fatal("no current collection after pull")
	}
	if a.syncHasRemoteUpdate(live) {
		t.Error("a successful manual pull should clear the update indicator")
	}
	if live.Binding.Cursor != 2 {
		t.Errorf("cursor = %d, want 2", live.Binding.Cursor)
	}
	if findRequestByUID(live, "api-1") == nil {
		t.Error("manual pull did not apply the remote item")
	}

	a.pollManualUpdates()
	if a.syncHasRemoteUpdate(a.currentCollection()) {
		t.Error("poll after pull should stay clean")
	}
}

// "Push only" checks the server cursor first: with newer server changes it
// opens a confirmation instead of pushing silently; confirming still pushes.
func TestPushOnlyWarnsWhenServerHasUpdates(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 5}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.newRequestInFolder("")
	c = a.currentCollection()

	a.pushOnly(c)
	if !a.confirmOpen.Get() {
		t.Fatal("push-only with server updates should ask for confirmation")
	}
	if !a.syncHasRemoteUpdate(c) {
		t.Error("update indicator should be raised")
	}
	if len(srv.pushes) != 0 {
		t.Fatal("push started before confirmation")
	}
	if a.confirmRun == nil {
		t.Fatal("confirmation has no action")
	}
	a.confirmRun()
	if len(srv.pushes) == 0 {
		t.Error("confirmed push did not run")
	}
}

// With no newer server changes, push-only pushes immediately without a dialog.
func TestPushOnlyWithoutUpdatesPushesDirectly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.newRequestInFolder("")
	c = a.currentCollection()
	a.pushOnly(c)
	if a.confirmOpen.Get() {
		t.Error("push-only should not ask when the server has no newer state")
	}
	if len(srv.pushes) == 0 {
		t.Error("push-only did not push")
	}
}

// The update indicator appears in the tree badge, overview line and panel.
func TestSyncUpdateIndicatorVisible(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	sealed, err := syncing.SealPAT("tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSyncBinding(c, syncBinding{
		Linked: true, ServerURL: "https://sync.example.com", ProjectID: 7,
		Mode: syncModeManual, TokenEnc: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	a.setSyncRemoteUpdate(c, true)

	if label, _ := a.syncBadgeFor(c); !strings.Contains(label, T("有更新")) {
		t.Errorf("tree badge = %q, want update marker", label)
	}
	if line := a.overviewSyncLine(c); !strings.Contains(line, T("服务器有更新")) {
		t.Errorf("overview line = %q, want server-update text", line)
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText(T("服务器有更新，点「立即同步」或「仅拉取」获取。")) {
		t.Errorf("sync panel missing update notice: %q", tt.Texts())
	}
	a.setSyncRemoteUpdate(c, false)
	if label, _ := a.syncBadgeFor(c); strings.Contains(label, T("有更新")) {
		t.Errorf("badge still shows update after clear: %q", label)
	}
}
