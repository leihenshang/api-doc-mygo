package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// R6: a directory lock blocks a second process from syncing the same
// collection, leaves the foreign lock alone, and a stale lock from a crashed
// run is taken over and released afterwards.
func TestSyncDirLockBlocksAndReleases(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	lockPath := filepath.Join(c.Dir, ".sync.lock")
	live, _ := json.Marshal(syncDirLock{Token: "other", PID: 999999, At: time.Now()})
	if err := os.WriteFile(lockPath, live, 0o600); err != nil {
		t.Fatal(err)
	}
	rep := a.runSync(c, true, false)
	if !strings.Contains(strings.Join(rep.Errors, "\n"), "另一个进程正在同步这个集合") {
		t.Fatalf("live lock should block the run: %+v", rep)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("foreign lock must not be removed: %v", err)
	}
	if !rep.pullFailed {
		t.Error("blocked run should keep the pending pull marker")
	}

	stale, _ := json.Marshal(syncDirLock{Token: "stale", PID: 999999, At: time.Now().Add(-syncLockStale - time.Minute)})
	if err := os.WriteFile(lockPath, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("stale lock should be taken over: %v", rep.Errors)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Errorf("lock not released after the run: %v", err)
	}
}

// R7: cleanup removes only files belonging to conflicts marked handled; an
// unresolved conflict, its copies and the live collection file stay untouched.
// The sidebar offers the action even when no unresolved conflict is left.
func TestConflictCleanupRemovesOnlyHandledCopies(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	rec := recs[0]
	req := findRequestByUID(c, "api-1")
	if req == nil {
		t.Fatal("live request missing")
	}
	liveFile := filepath.Join(c.Dir, filepath.FromSlash(req.ID))
	serverCopy := filepath.Join(c.Dir, filepath.FromSlash(rec.ServerFile))
	recordFile := filepath.Join(conflictSourceDir(c, rec.SourceID), rec.ID+conflictRecordSuffix)

	if n, err := a.cleanupResolvedConflictCopies(c); err != nil || n != 0 {
		t.Fatalf("cleanup before resolving changed %d files (err=%v)", n, err)
	}
	if _, err := os.Stat(recordFile); err != nil {
		t.Fatalf("unresolved record must stay: %v", err)
	}
	if _, err := os.Stat(serverCopy); err != nil {
		t.Fatalf("unresolved server copy must stay: %v", err)
	}

	a.markConflictCopyHandled(c, rec)
	if a.cleanableConflictCount(c) == 0 {
		t.Fatal("handled record should make cleanup available")
	}

	tt := ui.NewTester(a.view, 1240, 860)
	if err := tt.Click("同步管理"); err != nil {
		t.Fatalf("open sync sidebar: %v", err)
	}
	tt.Frame()
	if err := tt.Click("清理已处理副本 " + c.Name); err != nil {
		t.Fatalf("cleanup button: %v", err)
	}
	tt.Frame()

	if _, err := os.Stat(recordFile); !os.IsNotExist(err) {
		t.Errorf("handled record file still there: %v", err)
	}
	if _, err := os.Stat(serverCopy); !os.IsNotExist(err) {
		t.Errorf("handled server copy still there: %v", err)
	}
	if _, err := os.Stat(liveFile); err != nil {
		t.Errorf("cleanup must never delete the live request file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(conflictSourceDir(c, rec.SourceID), resolvedFileName)); !os.IsNotExist(err) {
		t.Errorf(".resolved.json should be pruned once empty: %v", err)
	}
	if a.cleanableConflictCount(c) != 0 {
		t.Error("nothing should remain to clean")
	}
	if !strings.Contains(a.status, "已清理") {
		t.Errorf("status = %q", a.status)
	}
}

// Kept-local conflicts must stand apart from ordinary conflicts in both the
// sidebar and the sync panel, with a warning banner and explicit wording.
func TestKeptLocalConflictIsProminentInSidebarAndPanel(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	tt := ui.NewTester(a.view, 1240, 860)
	if err := tt.Click("同步管理"); err != nil {
		t.Fatalf("open sync sidebar: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1 条保留本地，等待选边") {
		t.Errorf("sidebar missing kept-local warning: %v", tt.Texts())
	}
	if !tt.HasText("保留本地 · 等待选边") {
		t.Errorf("sidebar conflict row missing kept-local label: %v", tt.Texts())
	}

	a.syncTargetDir = c.Dir
	a.syncOpen = true
	tt.Frame()
	if !tt.HasText("1 条冲突由拉取保留了本地，需要你选边（采用本机版本或服务端版本）") {
		t.Errorf("sync panel missing kept-local warning: %v", tt.Texts())
	}
}

// R9: a large category is split into bounded batches; when one batch fails,
// the successful earlier batches are remembered and only the unfinished items
// are resent on the next run.
func TestPushSplitsLargeBatchesAndRetriesOnlyRemaining(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	for i := 0; i < 5; i++ {
		if _, err := createRequest(c, "", fmt.Sprintf("批量请求 %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, loaded)
	bindTestRoot(t, a, loaded, ts.URL)

	old := syncPushBatchLimit
	syncPushBatchLimit = 2
	t.Cleanup(func() { syncPushBatchLimit = old })

	rep := a.runSync(loaded, false, true)
	if rep.hasErrors() {
		t.Fatalf("batched push failed: %v", rep.Errors)
	}
	if rep.Pushed != 5 {
		t.Fatalf("Pushed = %d, want 5 (%+v)", rep.Pushed, rep)
	}
	if len(srv.pushes) != 3 {
		t.Fatalf("5 ops at batch size 2 should be 3 pushes, got %d", len(srv.pushes))
	}
	for i, p := range srv.pushes {
		if len(p.Ops) == 0 || len(p.Ops) > 2 {
			t.Errorf("push %d has %d ops, want 1..2", i, len(p.Ops))
		}
	}

	// Partial failure: first batch succeeds, second batch fails all retries.
	srv2 := &syncServer{t: t}
	ts2 := httptest.NewServer(srv2.handler())
	t.Cleanup(ts2.Close)
	c2 := syncTestCollection(t)
	for i := 0; i < 5; i++ {
		if _, err := createRequest(c2, "", fmt.Sprintf("失败重试 %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	loaded2, err := loadCollection(c2.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a2 := newAppForTest(t, loaded2)
	bindTestRoot(t, a2, loaded2, ts2.URL)
	srv2.failPushAfter = 1
	srv2.failPushes = 3 // initial call + 2 retries for the second batch

	rep = a2.runSync(loaded2, false, true)
	if !rep.hasErrors() {
		t.Fatalf("second batch should have failed: %+v", rep)
	}
	if len(srv2.pushes) != 1 || len(srv2.pushes[0].Ops) != 2 {
		t.Fatalf("only the first batch should have landed: %+v", srv2.pushes)
	}

	rep = a2.runSync(loaded2, false, true)
	if rep.hasErrors() {
		t.Fatalf("retry run failed: %v", rep.Errors)
	}
	total := 0
	seen := map[string]bool{}
	for _, p := range srv2.pushes {
		total += len(p.Ops)
		for _, op := range p.Ops {
			if seen[op.UID] {
				t.Errorf("item %s was pushed twice", op.UID)
			}
			seen[op.UID] = true
		}
	}
	if total != 5 || len(seen) != 5 {
		t.Errorf("retry should resend only the 3 unfinished items: total=%d unique=%d", total, len(seen))
	}
	if len(srv2.pushes) != 3 { // 1 from the failed run + 2 for the remaining 3
		t.Errorf("pushes = %d, want 3", len(srv2.pushes))
	}
}

// The probe interval is editable in the sync overview, persisted in settings,
// and rearms the timer for the next poll.
func TestSyncPollIntervalFromPanelAndSettings(t *testing.T) {
	a, tt, _, _ := syncPanelApp(t)
	if got := a.syncPollPeriod(); got != 5*time.Minute {
		t.Fatalf("default poll period = %v, want 5m", got)
	}
	if !tt.HasText("定时探测间隔") {
		t.Fatalf("sync panel missing poll interval field: %v", tt.Texts())
	}
	if err := tt.Click("增加"); err != nil {
		t.Fatalf("increment poll interval: %v", err)
	}
	tt.Frame()
	if a.prefs.SyncPollMinutes != 6 {
		t.Errorf("SyncPollMinutes = %d, want 6 after increment", a.prefs.SyncPollMinutes)
	}
	if a.nextAutoSync.IsZero() {
		t.Error("changing the interval should rearm nextAutoSync")
	}
	if d := time.Until(a.nextAutoSync); d < 5*time.Minute || d > 7*time.Minute {
		t.Errorf("nextAutoSync in %v, want about 6m", d)
	}
	a.syncInterval = 0
	a.prefs.SyncPollMinutes = 12
	if got := a.syncPollPeriod(); got != 12*time.Minute {
		t.Errorf("saved poll period = %v, want 12m", got)
	}
}

// The shared probe interval must also be reachable from the collection's sync
// settings dialog, not only from the bottom-bar sync overview.
func TestSyncSettingsShowsPollInterval(t *testing.T) {
	a, tt, on, _ := syncPanelApp(t)
	a.syncPanelOpen = false
	a.setActiveCollection(0)
	a.syncTargetDir = on.Dir
	a.syncOpen = true
	tt.Frame()
	if !tt.HasText("定时探测间隔") {
		t.Fatalf("sync settings dialog missing poll interval field: %v", tt.Texts())
	}
	if err := tt.Click("增加"); err != nil {
		t.Fatalf("increment poll interval in sync settings: %v", err)
	}
	tt.Frame()
	if a.prefs.SyncPollMinutes != 6 {
		t.Errorf("SyncPollMinutes = %d, want 6 after increment in sync settings", a.prefs.SyncPollMinutes)
	}
}
