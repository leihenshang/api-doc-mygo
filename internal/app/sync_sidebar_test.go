package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// syncSidebarFixture builds three real collections: 甲与乙已绑定各自的服务端，
// 丙未绑定，并把界面切到同步侧栏。
func syncSidebarFixture(t *testing.T) (*app, *ui.Tester, *collection, *collection, *collection, *syncServer, *syncServer) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srvA := &syncServer{t: t}
	srvB := &syncServer{t: t}
	tsA := httptest.NewServer(srvA.handler())
	t.Cleanup(tsA.Close)
	tsB := httptest.NewServer(srvB.handler())
	t.Cleanup(tsB.Close)

	mk := func(name string) *collection {
		dir := t.TempDir()
		body := "opencollection: 1.0.0\ninfo:\n  name: " + name + "\n"
		if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := loadCollection(dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	aCol := mk("甲集合")
	bCol := mk("乙集合")
	uCol := mk("丙集合")
	a := newApp([]*collection{aCol, bCol, uCol})
	t.Cleanup(func() { a.closeSyncIndexes() })
	bindTestRoot(t, a, aCol, tsA.URL)
	b := bCol.Binding
	b.Linked, b.ServerURL, b.ProjectID = true, tsB.URL, 8
	b.Mode, b.TokenEnc = syncModeManual, aCol.Binding.TokenEnc
	if err := a.setSyncBinding(bCol, b); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(a.view, 1240, 860)
	if err := tt.Click("同步管理"); err != nil {
		t.Fatalf("同步管理 entry: %v", err)
	}
	tt.Frame()
	return a, tt, aCol, bCol, uCol, srvA, srvB
}

func TestSyncSidebarShowsEveryCollection(t *testing.T) {
	_, tt, aCol, bCol, uCol, _, _ := syncSidebarFixture(t)

	if a := tt; !a.HasText("同步") {
		t.Fatalf("sync sidebar heading missing: %v", tt.Texts())
	}
	for _, want := range []string{"同步", aCol.Name, bCol.Name, uCol.Name, "项目 7 · 云端 · 手动", "项目 8 · 云端 · 手动", "未绑定"} {
		if !tt.HasText(want) {
			t.Errorf("sidebar missing %q: %v", want, tt.Texts())
		}
	}
	// 工作区保留原样：标签条还在，不被工具面板顶掉。
	if !tt.HasText("概览") {
		t.Errorf("workspace tab bar disappeared in sync activity: %v", tt.Texts())
	}
}

func TestSyncSidebarButtonsScopeToRow(t *testing.T) {
	a, tt, _, _, _, srvA, srvB := syncSidebarFixture(t)

	// 拉取只走本行集合对应的服务端，不推送到任何一边。
	if err := tt.Click("拉取 甲集合"); err != nil {
		t.Fatalf("pull button: %v", err)
	}
	tt.Frame()
	if len(srvA.pushes) != 0 || len(srvB.pushes) != 0 {
		t.Fatalf("pull should not push: A=%d B=%d", len(srvA.pushes), len(srvB.pushes))
	}
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[0])]; !ok {
		t.Errorf("pull on 甲集合 did not record a report for it")
	}

	// 推送乙集合（空集合，服务端无新变更）直接推送并记到乙的 report 上。
	if err := tt.Click("推送 乙集合"); err != nil {
		t.Fatalf("push button: %v", err)
	}
	tt.Frame()
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[1])]; !ok {
		t.Errorf("push-only on 乙集合 did not record a report for it")
	}
	if len(srvB.pushes) != 0 {
		t.Errorf("empty collection pushed %d batches, want 0", len(srvB.pushes))
	}

	// 双向同步甲集合：该记到甲的 report 上，且不动乙的。
	if err := tt.Click("双向同步 甲集合"); err != nil {
		t.Fatalf("two-way button: %v", err)
	}
	tt.Frame()
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[0])]; !ok {
		t.Errorf("two-way sync did not record a report for 甲集合")
	}
}

func TestSyncSidebarUnboundOpensBoundDialogForThatRow(t *testing.T) {
	a, tt, _, _, uCol, _, _ := syncSidebarFixture(t)
	// 让另一个集合处于活动态：丙集合行的绑定按钮仍要打开丙集合的弹窗。
	a.setActiveCollection(0)
	tt.Frame()
	if err := tt.Click("绑定 丙集合"); err != nil {
		t.Fatalf("bind button: %v", err)
	}
	tt.Frame()
	if !a.syncOpen {
		t.Fatal("binding an unbound row did not open the sync dialog")
	}
	if a.syncDialogCollection() != uCol {
		t.Errorf("dialog targets %q, want 丙集合", a.syncDialogCollection().Name)
	}
	if !tt.HasText("绑定项目") {
		t.Errorf("dialog is not showing the bind form: %v", tt.Texts())
	}
}

func TestSyncSidebarPausedDisablesButtons(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	a.syncRoots[mockRootKey(aCol)] = false
	tt.Frame()

	info, ok := tt.Access("拉取 甲集合")
	if !ok {
		t.Fatal("pull button for paused collection missing")
	}
	if !info.Disabled {
		t.Error("pull button should be disabled while sync is paused")
	}
	if !tt.HasText("同步已暂停") {
		t.Errorf("paused state not shown: %v", tt.Texts())
	}
}

func TestSyncSidebarShowsPerCollectionConflictCount(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	rep := syncReport{Conflicts: 1, ConflictsDetail: []syncConflict{{Kind: "api", UID: "u1", Name: "冲突接口"}}}
	a.setCollectionSyncReport(mockRootKey(aCol), rep)
	tt.Frame()
	if !tt.HasText("冲突 1") {
		t.Errorf("sidebar should show the conflict count: %v", tt.Texts())
	}
}

// 一个集合的报告不能串到另一个集合的弹窗里。
func TestSyncReportScopedPerCollection(t *testing.T) {
	a, _, aCol, bCol, _, _, _ := syncSidebarFixture(t)
	a.setCollectionSyncReport(mockRootKey(aCol), syncReport{Conflicts: 1, ConflictsDetail: []syncConflict{{Kind: "api", UID: "u1", Name: "甲冲突"}}})

	got, ok := a.collectionSyncReport(aCol)
	if !ok || len(got.ConflictsDetail) != 1 {
		t.Fatalf("A report = %+v, ok=%v", got, ok)
	}
	if _, ok := a.collectionSyncReport(bCol); ok {
		t.Error("B should have no report")
	}

	// 活动集合是乙，打开甲的弹窗：冲突行要按甲显示。
	a.setActiveCollection(1)
	a.openSyncDialog(aCol.Dir)
	tt := ui.NewTester(a.view, 1240, 860)
	tt.Frame()
	if !tt.HasText("待处理冲突") || !tt.HasText("甲冲突") {
		t.Errorf("dialog for A missing its conflict: %v", tt.Texts())
	}
	a.syncOpen = false
	a.openSyncDialog(bCol.Dir)
	tt.Frame()
	if tt.HasText("待处理冲突") {
		t.Errorf("dialog for B should not show A's conflict: %v", tt.Texts())
	}
	if got := a.syncDialogCollection().Name; got != bCol.Name {
		t.Errorf("dialog target = %q, want 乙集合", got)
	}
}

// 只读集合在侧栏里的推送按钮要禁用。
func TestSyncSidebarMirrorDisablesPush(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	b := aCol.Binding
	b.ReadOnly = true
	if err := a.setSyncBinding(aCol, b); err != nil {
		t.Fatal(err)
	}
	aCol = a.collections[0]
	tt.Frame()

	if info, ok := tt.Access("推送 甲集合"); !ok || !info.Disabled {
		t.Errorf("push on a read-only collection should be disabled (found=%v disabled=%v)", ok, info.Disabled)
	}
	if !tt.HasText("项目 7 · 云端 · 手动 · 只读") {
		t.Errorf("read-only label missing: %v", tt.Texts())
	}
}
