package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The status bar used to be built once and read plain fields, so setStatus
// reached no screen. It follows statusViewSig now: a new status line shows up,
// and the idle fallback names the Mock service's state.
func TestStatusBarFollowsSetStatus(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("就绪 · Mock 服务未启动") {
		t.Fatalf("initial status missing: %q", tt.Texts())
	}

	a.setStatus("已保存", false)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Errorf("status bar did not show the new status: %q", tt.Texts())
	}

	// A failure goes to the corner toast stack; the bar points at it instead
	// of printing the error line itself.
	a.setStatus("写入失败：磁盘满", true)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("操作未完成，详见左下角提示") {
		t.Errorf("bar did not point at the error toast: %q", tt.Texts())
	}
	if !tt.HasText("写入失败：磁盘满") {
		t.Errorf("error toast missing: %q", tt.Texts())
	}
	if tt.HasText("写入失败：磁盘满") && tt.HasText("已保存") {
		t.Errorf("old status still shown after an error: %q", tt.Texts())
	}

	// Dismissing the toast empties the pointer, and clearStatus returns the
	// bar to the idle line.
	a.dismissErrorToast(0)
	tt.Frame()
	tt.Frame()
	if tt.HasText("操作未完成，详见左下角提示") {
		t.Errorf("bar still points at a dismissed toast: %q", tt.Texts())
	}
	a.clearStatus()
	a.setStatus("就绪 · Mock 服务未启动", false)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("就绪 · Mock 服务未启动") {
		t.Errorf("bar did not return to idle: %q", tt.Texts())
	}
}

// Toggling the Mock service moves its status-bar dot (the idle fallback text
// follows the same view: 运行中 / 未启动).
func TestStatusBarMockToggleUpdates(t *testing.T) {
	a := testApp()
	// An ephemeral port so the listener cannot collide with another test.
	a.prefs.MockAddr = "127.0.0.1:0"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("就绪 · Mock 服务未启动") {
		t.Fatalf("initial mock state missing: %q", tt.Texts())
	}
	if v := a.statusViewSignal().Peek(); v.MockOn {
		t.Fatal("view should start with Mock off")
	}

	a.toggleMock()
	t.Cleanup(func() {
		if a.mockOn {
			a.toggleMock()
		}
	})
	tt.Frame()
	tt.Frame()
	if v := a.statusViewSignal().Peek(); !v.MockOn {
		t.Errorf("status view MockOn = false after enabling: %+v", v)
	}
	a.clearStatus()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("就绪 · Mock 服务运行中") {
		t.Errorf("idle fallback did not follow Mock on: %q", tt.Texts())
	}

	a.toggleMock()
	tt.Frame()
	tt.Frame()
	if v := a.statusViewSignal().Peek(); v.MockOn {
		t.Errorf("status view MockOn = true after stopping: %+v", v)
	}
	a.clearStatus()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("就绪 · Mock 服务未启动") {
		t.Errorf("idle fallback did not follow Mock off: %q", tt.Texts())
	}
}

// The sync dot follows the binding state: enabling a bound collection with a
// synced root flips the view, and disabling it flips back.
func TestStatusBarSyncStateUpdates(t *testing.T) {
	a := testApp()
	c := a.collections[0]
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if a.statusViewSignal().Peek().SyncOn {
		t.Fatal("sync dot should start off")
	}
	c.Binding = syncBinding{Linked: true, ServerURL: "http://example.test", ProjectID: 7}
	a.setSyncRootEnabled(c, true)
	tt.Frame()
	if v := a.statusViewSignal().Peek(); !v.SyncOn {
		t.Errorf("sync dot did not follow the bound, enabled collection: %+v", v)
	}
	a.setSyncRootEnabled(c, false)
	tt.Frame()
	if v := a.statusViewSignal().Peek(); v.SyncOn {
		t.Errorf("sync dot did not clear when the root was disabled: %+v", v)
	}
}

// The removed global-variable entry never appears in the status bar or the
// environment dialog, even when a legacy globals.yml sits in the collection.
func TestStatusBarHasNoGlobalsEntry(t *testing.T) {
	c := testDiskCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "globals.yml"), []byte("info:\n  name: globals\nvars:\n  - name: g\n    value: old\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{reloaded})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.Find("全局变量"); ok {
		t.Errorf("status bar still shows the removed globals entry: %q", tt.Texts())
	}
	a.envOpen.Set(true)
	tt.Frame()
	if tt.HasText("全局变量") || tt.HasText("刷新全局变量") {
		t.Errorf("environment dialog still shows globals UI: %q", tt.Texts())
	}
}

// The environment variable row's reorder and delete controls become visible
// and pressable while the pointer is on the row.
func TestEnvVarRowHoverActionsDeleteAndReorder(t *testing.T) {
	a := testApp()
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	env := a.currentEnv()
	if env == nil {
		t.Fatal("no selected environment")
	}
	env.Vars = []KV{
		{Name: "one", Value: "1", Enabled: true},
		{Name: "two", Value: "2", Enabled: true},
		{Name: "three", Value: "3", Enabled: true},
	}
	a.envTouch()
	tt.Frame()

	// Without the pointer on a row the cross is not pressable.
	if err := tt.Click("删除环境变量 1"); err == nil {
		t.Error("delete control should not be pressable before the row is hovered")
	}

	// Hovering row 2 shows its controls; moving it up swaps the model order.
	hoverCell(t, tt, "环境变量名 2")
	if err := tt.Click("上移环境变量 2"); err != nil {
		t.Fatalf("click move-up after hover: %v", err)
	}
	tt.Frame()
	if len(env.Vars) != 3 || env.Vars[0].Name != "two" || env.Vars[1].Name != "one" {
		t.Fatalf("order after moving row 2 up = %+v", env.Vars)
	}
	if got, ok := formCellFieldValue(tt, "环境变量名 1"); !ok || got != "two" {
		t.Errorf("row 1 shows %q (found=%v), want two", got, ok)
	}

	// Hovering row 3 and moving it down is a no-op at the end (its down arrow
	// is not offered); hovering row 1 and deleting removes it and renumbers.
	hoverCell(t, tt, "环境变量名 1")
	if err := tt.Click("删除环境变量 1"); err != nil {
		t.Fatalf("click delete after hover: %v", err)
	}
	tt.Frame()
	if len(env.Vars) != 2 || env.Vars[0].Name != "one" || env.Vars[1].Name != "three" {
		t.Fatalf("vars after deleting row 1 = %+v", env.Vars)
	}
	if got, ok := formCellFieldValue(tt, "环境变量名 1"); !ok || got != "one" {
		t.Errorf("row 1 after delete shows %q (found=%v), want one", got, ok)
	}

	// Deleting at the end of the list works too.
	hoverCell(t, tt, "环境变量名 2")
	if err := tt.Click("删除环境变量 2"); err != nil {
		t.Fatalf("click delete last row after hover: %v", err)
	}
	tt.Frame()
	if len(env.Vars) != 1 || env.Vars[0].Name != "one" {
		t.Fatalf("vars after deleting last row = %+v", env.Vars)
	}
}

// reloadCollectionQuiet replaces the in-memory tree after an external change
// and the sidebar follows it (the watcher's apply path): a file added to a
// disk collection shows up in the tree in two frames, and the status line says
// the reload happened.
func TestQuietReloadRefreshesTreeAndStatus(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 外部改动\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := `info:
  name: FirstReq
  type: http
  seq: 1
http:
  method: GET
  url: http://example.test/first
`
	if err := os.WriteFile(filepath.Join(dir, "first.yml"), []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.setActiveCollection(0)
	// The tree starts folded; open the root so its rows are drawn.
	a.setBranchOpen(collectionKey(c), true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("FirstReq") {
		t.Fatalf("initial tree missing first request: %q", tt.Texts())
	}

	// Another editor writes a new request file into the collection directory.
	second := `info:
  name: SecondReq
  type: http
  seq: 2
http:
  method: POST
  url: http://example.test/second
`
	if err := os.WriteFile(filepath.Join(dir, "second.yml"), []byte(second), 0o644); err != nil {
		t.Fatal(err)
	}

	// The watcher's main-thread apply: quiet reload plus the status line.
	a.applyWatchedReload(dir)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("SecondReq") {
		t.Errorf("tree did not show the externally added request after the quiet reload: %q", tt.Texts())
	}
	if !tt.HasText("检测到外部改动，已重新加载集合") {
		t.Errorf("status bar did not show the reload message: %q", tt.Texts())
	}
}
