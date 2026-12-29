package app

// Regression tests for the settings review, app side:
// doc/api-doc-mygo优化记录/代码审核/20261214/全局设置代码审查.md.

import (
	"testing"

	"api-doc-mygo/internal/settings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// quietSettings is an app that will not touch the window: the theme setter is
// swapped out, because mygo.Theme.SetSource needs the real main loop and blocks
// in a headless test.
func quietSettings(t *testing.T) *app {
	t.Helper()
	prev := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() { setThemeSource = prev })

	a := newApp(nil)
	a.prefs = settings.Default()
	a.persist = false
	return a
}

// S1: edits that were never saved must not survive closing the dialog.
func TestClosingSettingsWithoutSaveRollsBack(t *testing.T) {
	a := quietSettings(t)
	before := a.prefs.TimeoutSec

	a.openSettings()
	// The dialog writes a.prefs directly; this is that edit.
	a.prefs.TimeoutSec = before + 100
	a.prefs.InsecureSSL = !a.prefs.InsecureSSL
	a.closeSettings()

	if a.prefs.TimeoutSec != before {
		t.Errorf("未保存的 timeoutSec 留下了：%d，期望 %d", a.prefs.TimeoutSec, before)
	}
	if a.settingsSnapshot != nil {
		t.Error("关闭后快照应清空")
	}
}

// S1: 保存 keeps the edit, so closing afterwards must not undo it.
func TestSavingKeepsEditsOnClose(t *testing.T) {
	a := newApp(nil)
	a.prefs = settings.Default()
	a.persist = false
	a.persist = false // no disk in this test

	a.openSettings()
	a.prefs.TimeoutSec = 42
	a.saveSettings()
	a.confirmSettingsSave()
	a.closeSettings()

	if a.prefs.TimeoutSec != 42 {
		t.Errorf("保存后的值被回滚了：%d", a.prefs.TimeoutSec)
	}
}

// 保存并关闭 applies the edits and closes the dialog in one click.
func TestSaveAndCloseSettingsKeepsEdits(t *testing.T) {
	a := quietSettings(t)
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	a.prefs.TimeoutSec = 42
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatalf("click 保存并关闭: %v", err)
	}
	if a.settingsOpen.Get() {
		t.Error("保存并关闭 should close the settings dialog")
	}
	if a.prefs.TimeoutSec != 42 {
		t.Errorf("保存并关闭 rolled back the edit: %d", a.prefs.TimeoutSec)
	}
	if a.settingsSnapshot != nil {
		t.Error("保存并关闭 should clear the snapshot")
	}
}

// Opening twice must not overwrite the first snapshot with the edited values.
func TestReopeningKeepsOriginalSnapshot(t *testing.T) {
	a := quietSettings(t)
	original := a.prefs.TimeoutSec

	a.openSettings()
	a.prefs.TimeoutSec = original + 7
	a.openSettings() // already open: must be a no-op
	a.prefs.TimeoutSec = original + 9
	a.closeSettings()

	if a.prefs.TimeoutSec != original {
		t.Errorf("快照被中途的编辑污染了：%d，期望 %d", a.prefs.TimeoutSec, original)
	}
}

// S3: toggling cookie persistence takes effect without a restart.
func TestCookiePersistSwitchesAtRuntime(t *testing.T) {
	a := newApp(nil)
	a.prefs.NoCookiePersist = false
	a.cookies.SetPersist(true, "")
	if !a.cookies.Persists() {
		t.Fatal("初始应为持久化")
	}
	a.prefs.NoCookiePersist = true
	a.cookies.SetPersist(!a.prefs.NoCookiePersist, "")
	if a.cookies.Persists() {
		t.Error("关掉持久化后 cookie jar 仍在持久化——只有重启才生效")
	}
}
