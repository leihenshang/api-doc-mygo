package app

// 关闭窗口时周期任务与在途异步路径的回归用例：定时器随窗口一起丢弃，窗口关闭
// 后放行被卡住的同步探测请求，结果不写回 app 状态、不 panic、不泄漏 goroutine。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A closed window runs no more periodic checks: its timers are dropped with
// it, and a probe already in flight when the window closes lands nowhere —
// the answer is posted to a window that is gone, so no app state follows it.
// Auto-save is stopped the same way: a tab that would have been saved on the
// next wakeup is left dirty.
func TestPeriodicLoopsStopOnWindowClose(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: 关窗\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r.yml"),
		[]byte("info:\n  name: 保存我\n  type: http\nhttp:\n  method: GET\n  url: http://example.test/one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}

	var stateCalls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	srv := &syncServer{t: t, cursor: 2}
	base := srv.handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/state" && stateCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.prefs.AutoSaveSec = 1
	a.openRequest(c.Requests[0])
	tb := a.activeTab()
	tb.Req.URL = "http://example.test/changed"
	tb.Dirty = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.syncInterval = time.Minute
	a.syncAutoPoll = true
	a.autoSavePoll = true
	a.syncNowFn = tt.Now
	a.autoSaveNowFn = tt.Now
	a.rearmSyncPoll()
	a.rearmAutoSave()
	tb.lastEdit = tt.Now().Add(-2 * time.Second)

	// The first wakeup starts the sync probe, which the server holds; the
	// auto-save check is due at the one-second heartbeat, still ahead.
	tt.Advance(0)
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the probe never reached the server")
	}

	// Closing the window drops its timers: neither loop has a wakeup left, and
	// the auto-save that was due in a second never runs.
	tt.Close()
	if n := tt.Timers(); n != 0 {
		t.Errorf("closed window kept %d timers armed", n)
	}

	// Let the held probe finish: its answer is posted to the closed window and
	// must not reach the app (no update mark, no revision bump, no panic).
	revBefore := a.syncRevSignal().Peek()
	close(release)
	a.jobs.Wait()
	if a.syncHasRemoteUpdate(c) {
		t.Error("a probe's answer landed after the window closed")
	}
	if got := a.syncRevSignal().Peek(); got != revBefore {
		t.Errorf("sync revision moved after the window closed: %d -> %d", revBefore, got)
	}

	// The dirty tab was not auto-saved by the closed window's timer: the file
	// still holds the old URL and the tab is still dirty.
	if got, err := os.ReadFile(filepath.Join(dir, "r.yml")); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(got), "changed") || !tb.Dirty {
		t.Errorf("the closed window's auto-save ran: dirty=%v file=%s", tb.Dirty, got)
	}
}

// Arming the same loop again does not stack timers: a rearm (an interval
// edited, a test turning the loop on) replaces the armed wakeup, so one due
// time brings one probe, not one per arm.
func TestPeriodicRearmDoesNotStackTimers(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stateCalls atomic.Int32
	srv := &syncServer{t: t, cursor: 2}
	base := srv.handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/state" {
			stateCalls.Add(1)
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.syncInterval = time.Minute
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.syncAutoPoll = true
	a.syncNowFn = tt.Now
	// Several arms before the first wakeup: still one timer.
	a.rearmSyncPoll()
	a.rearmSyncPoll()
	a.rearmSyncPoll()

	tt.Advance(0)
	pumpFrames(t, tt, "the first probe", func() bool { return stateCalls.Load() >= 1 })
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if got := stateCalls.Load(); got != 1 {
		t.Fatalf("stacked timers asked %d times for one due probe, want 1", got)
	}
	tt.Advance(time.Minute)
	pumpFrames(t, tt, "the second probe", func() bool { return stateCalls.Load() >= 2 })
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if got := stateCalls.Load(); got != 2 {
		t.Fatalf("a minute later there were %d probes, want 2 (not one per arm)", got)
	}
}
