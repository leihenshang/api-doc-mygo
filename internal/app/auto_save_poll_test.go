package app

// 自动保存定时循环的用例：视图只跑一次，自动保存必须由窗口定时器（c.After）
// 周期触发；全部用 Tester 虚拟时钟（tt.Advance/tt.Frame），不用固定 sleep。
// 开关默认关（其它测试推进时钟不会被自动保存干扰），用例自行打开并设时钟。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// autoSaveTestApp builds a disk collection with one request r.yml opened in a
// tab, ready for edits.
func autoSaveTestApp(t *testing.T) (*app, *tab, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: 自动保存\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r.yml"),
		[]byte("info:\n  name: 自动保存我\n  type: http\nhttp:\n  method: GET\n  url: http://example.test/one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	a.openRequest(c.Requests[0])
	tb := a.activeTab()
	if tb == nil || tb.Req == nil || tb.Req.ID != "r.yml" {
		t.Fatalf("fixture tab = %+v", tb)
	}
	return a, tb, dir
}

func readRequestFile(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "r.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The auto-save check is a timer loop on the window, not a startup-only call:
// an idle gate holds a fresh edit back, a shortened AutoSaveSec is read on the
// next wakeup, and a later edit is saved by a later wakeup (the loop repeats).
func TestAutoSaveTimerRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, tb, dir := autoSaveTestApp(t)
	a.prefs.AutoSaveSec = 5

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	// The loop follows the tester's clock; ordinary tests leave it off.
	a.autoSavePoll = true
	a.autoSaveNowFn = tt.Now
	a.rearmAutoSave()

	// A fresh edit is not idle long enough (5s): the first wakeup at 1s writes
	// nothing and leaves the tab dirty.
	tb.Req.URL = "http://example.test/idle-gate"
	tb.Dirty = true
	tb.lastEdit = tt.Now()
	tt.Advance(1200 * time.Millisecond)
	if got := readRequestFile(t, dir); strings.Contains(got, "idle-gate") {
		t.Fatalf("a fresh edit was auto-saved before its idle period: %s", got)
	}
	if !tb.Dirty {
		t.Fatal("the tab stopped being dirty without a save")
	}

	// AutoSaveSec is read on every wakeup: shortening it to 1s makes the next
	// check (at 2s idle) save the file and clear the dirty marker.
	a.prefs.AutoSaveSec = 1
	tt.Advance(1000 * time.Millisecond)
	if got := readRequestFile(t, dir); !strings.Contains(got, "idle-gate") {
		t.Fatalf("the timer loop did not auto-save the idle tab: %s", got)
	}
	if tb.Dirty {
		t.Error("autosave left the tab dirty")
	}
	if !strings.Contains(a.status, "已自动保存：") {
		t.Errorf("status = %q, want 已自动保存：…", a.status)
	}

	// Edit again: the next wakeup saves it too — the loop repeats.
	tb.Req.URL = "http://example.test/second-save"
	tb.Dirty = true
	tb.lastEdit = tt.Now().Add(-2 * time.Second)
	tt.Advance(1000 * time.Millisecond)
	if got := readRequestFile(t, dir); !strings.Contains(got, "second-save") {
		t.Fatalf("the loop saved only once: %s", got)
	}
	if tb.Dirty {
		t.Error("second autosave left the tab dirty")
	}
	if !strings.Contains(a.status, "已自动保存：") {
		t.Errorf("status after second autosave = %q", a.status)
	}

	// A clean tab is not written again: with the tab clean the file stays put.
	before := readRequestFile(t, dir)
	tb.Dirty = false
	tt.Advance(3 * time.Second)
	if got := readRequestFile(t, dir); got != before {
		t.Errorf("a clean tab was written by the loop:\n%s", got)
	}
}

// With NoAutoSave on, the loop writes a draft after one second idle with the
// tab still dirty, and writes it again after a further edit and idle second.
func TestAutoSaveDraftTimer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, tb, _ := autoSaveTestApp(t)
	c := a.currentCollection()
	a.prefs.NoAutoSave = true
	tb.Req.URL = "http://example.test/draft-one"
	tb.Dirty = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.autoSavePoll = true
	a.autoSaveNowFn = tt.Now
	a.rearmAutoSave()

	// The draft is not written until a wakeup sees the tab idle for a second.
	tt.Advance(1200 * time.Millisecond)
	if tb.lastDraft.IsZero() {
		t.Fatal("the draft loop did not write a draft")
	}
	saved := loadDraft(c, "r.yml")
	if saved == nil || saved.URL != "http://example.test/draft-one" {
		t.Fatalf("draft = %+v, want the edited URL", saved)
	}
	if !strings.Contains(a.status, "已保存草稿") {
		t.Errorf("status = %q, want 已保存草稿", a.status)
	}

	// A check inside the one-second quiet period writes nothing: the draft just
	// saved stands.
	tb.Req.URL = "http://example.test/draft-too-soon"
	a.autoSaveTickAt(tt.Now())
	if saved := loadDraft(c, "r.yml"); saved == nil || saved.URL != "http://example.test/draft-one" {
		t.Fatalf("draft rewritten inside the one-second gate: %+v", saved)
	}
	// The timer wakes one second after the draft, when the quiet period is
	// over: the newer edit is written then.
	tb.Req.URL = "http://example.test/draft-two"
	tb.Dirty = true
	tt.Advance(1000 * time.Millisecond)
	saved = loadDraft(c, "r.yml")
	if saved == nil || saved.URL != "http://example.test/draft-two" {
		t.Fatalf("second draft = %+v, want the newer URL", saved)
	}

	// Reopening the request restores the newer draft.
	a.tabs = nil
	a.openRequest(c.Requests[0])
	if got := a.activeTab().Req.URL; got != "http://example.test/draft-two" {
		t.Errorf("restored URL = %q, want the newer draft", got)
	}
}

// The loop is off unless the window turned it on: advancing the clock in an
// ordinary test writes nothing, so other timer tests are not disturbed.
func TestAutoSaveLoopOffByDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, tb, dir := autoSaveTestApp(t)
	a.prefs.AutoSaveSec = 1
	tb.Req.URL = "http://example.test/loop-off"
	tb.Dirty = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb.lastEdit = tt.Now().Add(-2 * time.Second)
	tt.Advance(5 * time.Second)
	if got := readRequestFile(t, dir); strings.Contains(got, "loop-off") {
		t.Fatalf("a loop that is off saved the file: %s", got)
	}
	if !tb.Dirty {
		t.Fatal("the tab was saved with the loop off")
	}
}
