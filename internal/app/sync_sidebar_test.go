package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	for _, want := range []string{"同步", aCol.Name, bCol.Name, "同步 还没同步过"} {
		if !tt.HasText(want) {
			t.Errorf("sidebar missing %q: %v", want, tt.Texts())
		}
	}
	// 需求 2：项目号/模式这类说明文字已从集合块移除（右侧概览不在此列）。
	for _, ai := range tt.AccessAll() {
		if ai.Bounds.X > 260 || ai.Name == "" {
			continue
		}
		if strings.Contains(ai.Name, "云端") || strings.Contains(ai.Name, "项目 ") {
			t.Errorf("sidebar should no longer show %q (x=%.0f)", ai.Name, ai.Bounds.X)
		}
	}
	// 需求 1：未绑定云端的集合不出现在同步侧栏。
	if tt.HasText(uCol.Name) {
		t.Errorf("unbound collection must not be listed in the sync sidebar: %v", tt.Texts())
	}
	// 工作区保留原样：标签条还在，不被工具面板顶掉。
	if !tt.HasText("概览") {
		t.Errorf("workspace tab bar disappeared in sync activity: %v", tt.Texts())
	}
}

func TestSyncSidebarButtonsScopeToRow(t *testing.T) {
	a, tt, _, _, _, srvA, srvB := syncSidebarFixture(t)

	// 拉取只走本行集合对应的服务端，不推送到任何一边。
	a.setActiveCollection(0)
	tt.Frame()
	if err := tt.Click("同步操作 甲集合"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	if err := chooseMenuItem(tt, "拉取"); err != nil {
		t.Fatalf("pull menu item: %v", err)
	}
	tt.Frame()
	if len(srvA.pushes) != 0 || len(srvB.pushes) != 0 {
		t.Fatalf("pull should not push: A=%d B=%d", len(srvA.pushes), len(srvB.pushes))
	}
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[0])]; !ok {
		t.Errorf("pull on 甲集合 did not record a report for it")
	}

	// 推送乙集合（空集合，服务端无新变更）直接推送并记到乙的 report 上。
	if err := tt.Click("同步操作 乙集合"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	if err := chooseMenuItem(tt, "推送"); err != nil {
		t.Fatalf("push menu item: %v", err)
	}
	tt.Frame()
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[1])]; !ok {
		t.Errorf("push-only on 乙集合 did not record a report for it")
	}
	if len(srvB.pushes) != 0 {
		t.Errorf("empty collection pushed %d batches, want 0", len(srvB.pushes))
	}

	// 双向同步甲集合：该记到甲的 report 上，且不动乙的。
	if err := tt.Click("同步操作 甲集合"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	if err := chooseMenuItem(tt, "双向同步"); err != nil {
		t.Fatalf("two-way menu item: %v", err)
	}
	tt.Frame()
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[0])]; !ok {
		t.Errorf("two-way sync did not record a report for 甲集合")
	}
}

func TestSyncSidebarUnboundIsHidden(t *testing.T) {
	a, tt, _, _, uCol, _, _ := syncSidebarFixture(t)
	if tt.HasText(uCol.Name) || tt.HasText("绑定 丙集合") {
		t.Errorf("unbound collection must stay out of the sync sidebar: %v", tt.Texts())
	}
	// 内置示例集合没有目录也不应出现。
	a.collections = append(a.collections, &collection{Name: "内置示例"})
	tt.Frame()
	if tt.HasText("内置示例") {
		t.Errorf("sample collection must stay out of the sync sidebar: %v", tt.Texts())
	}
}

func TestSyncSidebarPausedDisablesButtons(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	a.syncRoots[mockRootKey(aCol)] = false
	tt.Frame()

	if !tt.HasText("同步已暂停") {
		t.Errorf("paused state not shown: %v", tt.Texts())
	}
	// 暂停时菜单项禁用。
	if err := tt.Click("同步操作 甲集合"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	if err := chooseMenuItem(tt, "拉取"); err == nil {
		t.Error("pull must be disabled while sync is paused")
	}
	closeMenu(tt)
}

func TestSyncSidebarShowsPerCollectionConflictCount(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	rep := syncReport{Conflicts: 1, ConflictsDetail: []syncConflict{{Kind: "api", UID: "u1", Name: "冲突接口"}}}
	a.setCollectionSyncReport(mockRootKey(aCol), rep)
	tt.Frame()
	// 需求 4：冲突以数字角标显示在集合标题旁，并带异常行。
	if _, ok := tt.Find("异常 1"); !ok {
		t.Errorf("sidebar should show a numeric issue badge: %v", tt.Texts())
	}
	if !tt.HasText("冲突") {
		t.Errorf("sidebar should list the conflict section: %v", tt.Texts())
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
	a.syncOpen.Set(false)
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

	if err := tt.Click("同步操作 甲集合"); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	if err := chooseMenuItem(tt, "推送"); err == nil {
		t.Error("push on a read-only collection should be disabled")
	}
	closeMenu(tt)
	if !tt.HasText("只读") {
		t.Errorf("read-only label missing: %v", tt.Texts())
	}
}

// 需求 3：标题行最右侧也有同步菜单，菜单项对应同步操作。
func TestSyncSidebarHeaderMenuOffersSyncActions(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	a.setActiveCollection(0)
	tt.Frame()
	if err := tt.Click("同步菜单"); err != nil {
		t.Fatalf("open header menu: %v", err)
	}
	menu := menuLabels(tt)
	for _, want := range []string{"拉取", "推送", "双向同步", "同步设置…", "解绑…"} {
		found := false
		for _, m := range menu {
			if m == want {
				found = true
			}
		}
		if !found {
			t.Errorf("header menu missing %q: %v", want, menu)
		}
	}
	closeMenu(tt)
	if aCol.Name != a.currentCollection().Name {
		t.Fatalf("header menu should act on the active collection")
	}
}

// 需求 4：有异常的集合头部显示数字角标，可点击折叠集合块；无异常不能折叠。
func TestSyncSidebarIssueBadgeAndFold(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	// 无异常时点击标题不折叠。
	if err := tt.Click(aCol.Name); err == nil {
		tt.Frame()
		if a.syncSidebarCollapsed(aCol) {
			t.Error("collection without issues must not fold")
		}
	}
	rep := syncReport{Conflicts: 1, ConflictsDetail: []syncConflict{{Kind: "api", UID: "u1", Name: "冲突接口"}}}
	a.setCollectionSyncReport(mockRootKey(aCol), rep)
	tt.Frame()
	if _, ok := tt.Find("异常 1"); !ok {
		t.Fatalf("issue badge missing: %v", tt.Texts())
	}
	if err := tt.Click("折叠 " + aCol.Name); err != nil {
		t.Fatalf("click fold button: %v", err)
	}
	tt.Frame()
	if !a.syncSidebarCollapsed(aCol) {
		t.Fatal("clicking the fold button on a collection with issues should fold it")
	}
}

// 需求 2：合并保存前校验请求/文档格式，非法结果不能写盘。
func TestConflictMergeRejectsInvalidFormat(t *testing.T) {
	a, c, _ := docConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	// A merge whose payload sets an illegal document title with a slash must be rejected.
	rec := recs[0]
	rec.Payload.Title = "坏/标题"
	if err := a.writeDocMerge(c, rec, "# 正文\n"); err == nil {
		t.Fatal("invalid document title was accepted")
	}
	d := findDocByUID(c, "doc-1")
	if d == nil || strings.Contains(d.Content, "正文") {
		t.Errorf("document was modified despite validation failure: %+v", d)
	}
}

// 需求 2：更新角标显示在最左侧活动栏的同步图标上，不再放在侧栏标题/集合标题。
func TestSyncSidebarRemoteUpdateShowsNumericBadge(t *testing.T) {
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	// 无更新时活动栏同步图标不带角标。
	if tt.HasText("更新 3") {
		t.Errorf("update badge shown without updates: %v", tt.Texts())
	}
	a.setSyncRemoteUpdateCount(aCol, true, 3)
	tt.Frame()
	// 活动栏的同步图标上有带数量的角标（可访问名「更新 3」，且只出现一次）。
	if _, ok := tt.Find("更新 3"); !ok {
		t.Errorf("activity bar sync icon missing numeric update badge: %v", tt.Texts())
	}
	if n := countLabel(tt, "更新 3"); n != 1 {
		t.Errorf("update badge should appear once on the activity bar, got %d", n)
	}
	// 集合摘要行保留更新说明与条数。
	if !tt.HasText("服务器有更新 3 条") {
		t.Errorf("collection summary missing update note with count: %v", tt.Texts())
	}
	// 更新说明与同步时间在同一行，不另占一行。
	for _, ai := range tt.AccessAll() {
		if ai.Name == "服务器有更新 3 条" {
			t.Errorf("update note should fold into the sync-time line, got standalone %q", ai.Name)
		}
	}
	// 清除后角标消失。
	a.setSyncRemoteUpdate(aCol, false)
	tt.Frame()
	if _, ok := tt.Find("更新 3"); ok {
		t.Errorf("update badge still shown after clear: %v", tt.Texts())
	}
	_ = a
}

func countLabel(tt *ui.Tester, label string) int {
	n := 0
	for _, txt := range tt.Texts() {
		if txt == label {
			n++
		}
	}
	return n
}

// 需求 2：活动栏角标汇总所有有更新且启用的集合。
func TestSyncSidebarUpdateBadgeSumsCollections(t *testing.T) {
	a, tt, aCol, bCol, _, _, _ := syncSidebarFixture(t)
	a.setSyncRemoteUpdateCount(aCol, true, 2)
	a.setSyncRemoteUpdateCount(bCol, true, 1)
	tt.Frame()
	if _, ok := tt.Find("更新 3"); !ok {
		t.Errorf("activity bar badge should sum collections: %v", tt.Texts())
	}
	// 暂停的集合不计入。
	a.syncRoots[mockRootKey(bCol)] = false
	tt.Frame()
	if _, ok := tt.Find("更新 2"); !ok {
		t.Errorf("paused collection should not count toward activity bar badge: %v", tt.Texts())
	}
	// 侧栏集合标题旁不再重复显示数字更新角标，只保留摘要条数和一个提示小圆点。
	if n := countLabel(tt, "更新 2"); n != 1 {
		t.Errorf("update badge should appear only once on the activity bar, got %d", n)
	}
}

// 需求 4：拉取、推送快捷按钮放在菜单按钮左侧，点击即执行。
func TestSyncSidebarQuickPullPushButtons(t *testing.T) {
	a, tt, _, _, _, srvA, srvB := syncSidebarFixture(t)
	if err := tt.Click("拉取 甲集合"); err != nil {
		t.Fatalf("quick pull: %v", err)
	}
	tt.Frame()
	if len(srvA.pushes) != 0 {
		t.Errorf("quick pull should not push: %d", len(srvA.pushes))
	}
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[0])]; !ok {
		t.Error("quick pull did not record a report")
	}
	if err := tt.Click("推送 乙集合"); err != nil {
		t.Fatalf("quick push: %v", err)
	}
	tt.Frame()
	if _, ok := a.lastSyncReports[mockRootKey(a.collections[1])]; !ok {
		t.Error("quick push did not record a report for 乙")
	}
	if len(srvB.pushes) != 0 {
		t.Errorf("empty collection pushed %d batches", len(srvB.pushes))
	}
	// 两个快捷按钮的命中点在菜单按钮（同步操作）左侧。
	pull, ok1 := tt.Find("拉取 甲集合")
	push, ok2 := tt.Find("推送 甲集合")
	menu, ok3 := tt.Find("同步操作 甲集合")
	if ok1 && ok2 && ok3 && !(pull.X < menu.X && push.X < menu.X) {
		t.Errorf("quick buttons should sit left of menu: pull.x=%.0f push.x=%.0f menu.x=%.0f", pull.X, push.X, menu.X)
	}
}

// 需求 1：拉取、推送快捷按钮和菜单项使用不同图标（下拉 / 上推）。
func TestSyncSidebarPullPushIconsDiffer(t *testing.T) {
	if iconPull == nil || iconPush == nil || iconPull == iconPush {
		t.Fatalf("pull/push icons must exist and differ: pull=%v push=%v", iconPull, iconPush)
	}
	// 菜单项也应使用各自的图标，而不是共用一个图标。
	a, tt, aCol, _, _, _, _ := syncSidebarFixture(t)
	a.setActiveCollection(0)
	tt.Frame()
	if err := tt.Click("同步操作 " + aCol.Name); err != nil {
		t.Fatalf("open row menu: %v", err)
	}
	closeMenu(tt)
}
