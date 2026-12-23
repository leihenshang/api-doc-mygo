package app

// 工作区/标签栏重建范围用例：同步状态的版本（syncRev）只驱动侧栏与概览同步卡片，
// 不再把请求/文档工作区与标签栏整块重建。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A sync state change (the poll finding an update, a run starting) bumps only
// syncRev: the tab bar and the request workspace are left alone, so the field
// the user is typing in keeps its focus, while the overview's sync card still
// follows the change.
func TestSyncStateDoesNotRebuildWorkspace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "请求甲"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	a.openRequest(c.Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	// Put the keyboard focus in the URL field: a rebuilt workspace would
	// dispose that field and lose the focus.
	if err := tt.Click("请求地址"); err != nil {
		t.Fatalf("focus URL field: %v", err)
	}
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Fatal("the URL field did not take the focus")
	}
	a.syncUIBump()
	tt.Frame()
	if !tt.Focused("请求地址") {
		t.Error("a sync state change rebuilt the workspace and dropped the field's focus")
	}
	if _, ok := tt.Find("请求地址"); !ok {
		t.Error("the URL field disappeared after a sync state change")
	}
}

// The overview's sync card follows syncRev on its own: with the workspace no
// longer rebuilt by a sync change, the card still shows a newer server state.
func TestOverviewSyncCardFollowsSyncRev(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := testDiskCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "https://sync.example.com")
	a.openOverview()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if !tt.HasText("已绑定项目 7") {
		t.Fatalf("overview sync card missing the binding: %q", tt.Texts())
	}
	if tt.HasText("服务器有更新") {
		t.Fatalf("overview should start without a newer-server note: %q", tt.Texts())
	}

	// The poll's result reaches the card: syncRev moves and the card redraws
	// without the rest of the workspace.
	a.setSyncRemoteUpdateCount(c, true, 2)
	tt.Frame()
	if !tt.HasText("服务器有更新") {
		t.Errorf("overview sync card did not follow syncRev: %q", tt.Texts())
	}
}
