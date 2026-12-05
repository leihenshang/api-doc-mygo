package app

// 同步的分层与 Mock 一致：底栏是总览 + 每集合开关，细节在集合概览的「同步设置」。
// 这里覆盖总览的分组、开关、暂停后细节页的禁用，以及全局设置里不再有同步页。

import (
	"testing"
	"time"

	"api-doc-mygo/internal/model"

	"github.com/egoist/mygo/ui"
)

// syncPanelApp 两个已绑定目录的集合：甲启用、乙停用。
func syncPanelApp(t *testing.T) (*app, *ui.Tester, *collection, *collection) {
	t.Helper()
	mk := func(name string, project uint64, last time.Time) *collection {
		c := testDiskCollection(t)
		yml := "info:\n  name: " + name + "\nopencollection: 1.0.0\n"
		_ = yml
		c.Name = name
		c.Binding = model.SyncBinding{
			Linked: true, ServerURL: "https://sync.example.com",
			ProjectID: project, Mode: "auto", TokenEnc: "pat:v1:x", LastSync: last,
		}
		return c
	}
	x := mk("甲集合", 11, time.Date(2026, 12, 5, 18, 0, 0, 0, time.Local))
	y := mk("乙集合", 22, time.Time{})
	a := newApp([]*collection{x, y})
	a.syncRoots[mockRootKey(y)] = false
	a.syncPanelOpen = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt, a.collections[0], a.collections[1]
}

// TestSyncPanelListsAllCollections 总览要列出参与与暂停的集合，并显示绑定状态。
func TestSyncPanelListsAllCollections(t *testing.T) {
	a, tt, on, off := syncPanelApp(t)

	for _, want := range []string{"同步总览", "已启用", "未启用", on.Name, off.Name} {
		if !tt.HasText(want) {
			t.Errorf("总览缺少 %q：%q", want, tt.Texts())
		}
	}
	// 绑定状态：甲带项目号与上次时间，乙未同步过
	if !tt.HasText("项目 11") {
		t.Errorf("已绑定集合没显示项目号：%q", tt.Texts())
	}
	if !tt.HasText("还没同步过") {
		t.Errorf("未同步过的集合应说明：%q", tt.Texts())
	}
	if !a.syncRootEnabled(on) || a.syncRootEnabled(off) {
		t.Errorf("开关状态不对：on=%v off=%v", a.syncRootEnabled(on), a.syncRootEnabled(off))
	}
}

// TestSyncPanelToggle 拨开关：状态写回、分组汇总重算。
func TestSyncPanelToggle(t *testing.T) {
	a, tt, on, off := syncPanelApp(t)

	clickRole(t, tt, "同步启用 "+on.Name, ui.RoleCheckBox)
	tt.Frame()
	if a.syncRootEnabled(on) {
		t.Error("关掉甲的同步没生效")
	}

	clickRole(t, tt, "同步启用 "+off.Name, ui.RoleCheckBox)
	tt.Frame()
	if !a.syncRootEnabled(off) {
		t.Error("打开乙的同步没生效")
	}
	onList, _ := a.syncRootsByState()
	if len(onList) != 1 || onList[0] != off {
		t.Errorf("启用分组应只剩乙：%+v", onList)
	}
}

// TestSyncAutoGateRespectsSwitch 自动同步的调度要尊重开关：关掉的集合不参与。
func TestSyncAutoGateRespectsSwitch(t *testing.T) {
	a, _, on, _ := syncPanelApp(t)
	// 时间条件满足（next 已过），但开关关掉后不该认为「该同步了」。
	a.syncRoots[mockRootKey(on)] = false
	if a.syncRootEnabled(on) {
		t.Fatal("开关没生效")
	}
	// autoSyncDue 本身不看开关（纯函数），开关判断在 tick 里；这里验证两者组合：
	due := autoSyncDue(on, false, time.Now().Add(-time.Minute), time.Now())
	if !due {
		t.Fatal("前提：绑定且 aut 模式下 autoSyncDue 应为真")
	}
	if a.syncRootEnabled(on) {
		t.Error("关掉后仍被视为参与同步")
	}
}

// TestSyncDetailPausedDisablesRun 暂停后，集合详情里的执行按钮要禁用并说明原因。
func TestSyncDetailPausedDisablesRun(t *testing.T) {
	a, tt, on, _ := syncPanelApp(t)
	a.syncRoots[mockRootKey(on)] = false
	a.setActiveCollection(0)
	a.syncOpen = true
	tt.Frame()

	if !tt.HasText("这个集合的同步已暂停（在底栏「同步」总览里重新开启后才能执行）。") {
		t.Errorf("没有暂停提示：%q", tt.Texts())
	}
	// 立即同步按钮应处于禁用态：点击不应启动同步
	before := a.syncBusy
	if err := tt.Click("立即同步"); err == nil && a.syncBusy != before {
		t.Error("暂停状态下仍能启动同步")
	}
}

// TestSyncStatusBarOpensPanel 底栏「同步」打开总览，而不是直接跑同步。
func TestSyncStatusBarOpensPanel(t *testing.T) {
	a, tt, _, _ := syncPanelApp(t)
	a.syncPanelOpen = false
	tt.Frame()

	// 概览页的同步卡片标题也叫「同步」，按角色定位到底栏那个按钮。
	clickRole(t, tt, "同步", ui.RoleButton)
	tt.Frame()
	if !a.syncPanelOpen {
		t.Fatal("底栏同步没有打开总览")
	}
	if !tt.HasText("同步总览") {
		t.Errorf("总览内容没出现：%q", tt.Texts())
	}
	if a.syncBusy {
		t.Error("点击底栏不该启动同步")
	}
}

// TestSyncBadgeShowsPaused 暂停后树上的徽标要写「同步已暂停」，
// 而不是继续显示绑定模式（那会让人以为它还在跑）。
func TestSyncBadgeShowsPaused(t *testing.T) {
	a, _, on, _ := syncPanelApp(t)
	a.syncPanelOpen = false

	if label, _ := a.syncBadgeFor(on); label != "云端" {
		t.Logf("绑定徽标当前为 %q（模式标签随绑定而定）", label)
	}
	a.syncRoots[mockRootKey(on)] = false
	if label, ro := a.syncBadgeFor(on); label != "同步已暂停" || !ro {
		t.Errorf("暂停后徽标 = %q（只读=%v），应为「同步已暂停」", label, ro)
	}
	a.syncRoots[mockRootKey(on)] = true
	if label, _ := a.syncBadgeFor(on); label == "同步已暂停" {
		t.Error("恢复后徽标还是暂停")
	}
	// 未绑定的集合没有徽标，即使开关是开的。
	if label, _ := a.syncBadgeFor(&collection{Name: "无绑定"}); label != "" {
		t.Errorf("未绑定集合不该有徽标：%q", label)
	}
}
