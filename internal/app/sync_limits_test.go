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

	staleAt := time.Now().Add(-syncLockStale - time.Minute)
	stale, _ := json.Marshal(syncDirLock{Token: "stale", PID: 999999, At: staleAt})
	if err := os.WriteFile(lockPath, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lockPath, staleAt, staleAt); err != nil {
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
	// Orphan copy files from old flows and a baseline snapshot: cleanup removes
	// the orphan but keeps baseline.json and unresolved references.
	srcDir := conflictSourceDir(c, rec.SourceID)
	orphan := filepath.Join(srcDir, "legacy-backup.yml")
	baseline := filepath.Join(srcDir, "baseline.json")
	if err := os.WriteFile(orphan, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(baseline, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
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
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Errorf("cleanup should remove unreferenced orphan copies: %v", err)
	}
	if _, err := os.Stat(baseline); err != nil {
		t.Errorf("cleanup must keep baseline.json: %v", err)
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
	a.syncOpen.Set(true)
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

// A batch also splits when its payload bytes would exceed the cap, so a few
// large items cannot form an oversized request.
func TestPushBatchSplitsByPayloadBytes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	for i := 0; i < 4; i++ {
		if _, err := createRequest(c, "", fmt.Sprintf("大载荷 %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, loaded)
	bindTestRoot(t, a, loaded, ts.URL)
	oldOps, oldBytes := syncPushBatchLimit, syncPushBatchBytes
	syncPushBatchLimit, syncPushBatchBytes = 100, 1
	t.Cleanup(func() { syncPushBatchLimit, syncPushBatchBytes = oldOps, oldBytes })

	rep := a.runSync(loaded, false, true)
	if rep.hasErrors() || rep.Pushed != 4 {
		t.Fatalf("byte-capped push failed: %+v", rep)
	}
	if len(srv.pushes) != 4 {
		t.Fatalf("byte cap 1 should send one op per batch, got %d batches", len(srv.pushes))
	}
	for i, p := range srv.pushes {
		if len(p.Ops) != 1 {
			t.Errorf("batch %d has %d ops, want 1", i, len(p.Ops))
		}
	}
}

// The probe interval lives in each collection's sync settings (stored in that
// collection's .sync.json), defaults to five minutes, and the bottom-bar sync
// overview no longer shows the control.
func TestSyncPollIntervalPerCollectionFromSyncSettings(t *testing.T) {
	a, tt, on, off := syncPanelApp(t)
	if tt.HasText("定时探测间隔") {
		t.Fatalf("sync overview must not show the poll interval: %v", tt.Texts())
	}
	if got := a.syncPollPeriodFor(on); got != 5*time.Minute {
		t.Fatalf("default poll period = %v, want 5m", got)
	}
	if got := a.syncPollPeriodFor(off); got != 5*time.Minute {
		t.Fatalf("off collection default poll period = %v, want 5m", got)
	}

	a.syncPanelOpen.Set(false)
	a.setActiveCollection(0)
	a.syncTargetDir = on.Dir
	a.syncOpen.Set(true)
	tt.Frame()
	if !tt.HasText("定时探测间隔") {
		t.Fatalf("sync settings dialog missing poll interval field: %v", tt.Texts())
	}
	if err := tt.Click("增加"); err != nil {
		t.Fatalf("increment poll interval: %v", err)
	}
	tt.Frame()
	if on.Binding.PollMinutes != 6 {
		t.Errorf("on.Binding.PollMinutes = %d, want 6", on.Binding.PollMinutes)
	}
	if off.Binding.PollMinutes != 0 {
		t.Errorf("changing one collection must not change another: off=%d", off.Binding.PollMinutes)
	}
	if got := a.syncPollPeriodFor(on); got != 6*time.Minute {
		t.Errorf("poll period for on = %v, want 6m", got)
	}
	if got := a.syncPollPeriodFor(off); got != 5*time.Minute {
		t.Errorf("poll period for off = %v, want 5m", got)
	}
	next, ok := a.syncNextPoll[mockRootKey(on)]
	if !ok || next.IsZero() {
		t.Fatal("changing the interval should rearm that collection's next probe")
	}
	if d := time.Until(next); d < 5*time.Minute || d > 7*time.Minute {
		t.Errorf("next probe in %v, want about 6m", d)
	}
	reloaded, err := loadCollection(on.Dir)
	if err != nil {
		t.Fatalf("reload collection: %v", err)
	}
	if reloaded.Binding.PollMinutes != 6 {
		t.Errorf("persisted PollMinutes = %d, want 6", reloaded.Binding.PollMinutes)
	}
	if !tt.HasText("定时探测间隔已设为 6 分钟") {
		t.Logf("status after change = %q", a.status)
	}
}

// Each collection has its own next-probe time: a short interval on one root
// does not make another root poll early.
func TestSyncPollDueUsesPerCollectionInterval(t *testing.T) {
	a, _, on, off := syncPanelApp(t)
	on.Binding.PollMinutes = 10
	off.Binding.PollMinutes = 20
	now := time.Now()
	a.syncNextPoll = map[string]time.Time{
		mockRootKey(on):  now.Add(5 * time.Minute),
		mockRootKey(off): now.Add(-time.Second),
	}
	due := a.syncPollDue([]*collection{on, off}, now)
	if len(due) != 1 || due[0] != off {
		t.Fatalf("due = %+v, want only off collection", due)
	}
	if next := a.syncNextPoll[mockRootKey(off)]; next.Before(now.Add(19 * time.Minute)) {
		t.Errorf("off next poll = %v, want about now+20m", next)
	}
	if next := a.syncNextPoll[mockRootKey(on)]; next.Before(now.Add(4 * time.Minute)) {
		t.Errorf("on next poll was moved early: %v", next)
	}
	due = a.syncPollDue([]*collection{on, off}, now.Add(6*time.Minute))
	if len(due) != 1 || due[0] != on {
		t.Fatalf("due after 6m = %+v, want only on collection", due)
	}
}

// Resolved conflict copies are pruned automatically only after the configured
// retention (default 30 days), while newer resolved entries stay.
func TestConflictAutoCleanupRetention(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) == 0 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.markConflictCopyHandled(c, recs[0])
	dir := conflictSourceDir(c, recs[0].SourceID)
	resolved, err := loadResolvedConflicts(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := resolved[recs[0].ID]
	old.At = time.Now().AddDate(0, 0, -31)
	resolved[recs[0].ID] = old
	resolved["fresh-entry"] = resolvedConflict{Action: "handled", At: time.Now(), UID: "fresh"}
	if err := saveResolvedConflicts(dir, resolved); err != nil {
		t.Fatal(err)
	}

	removed, err := a.cleanupResolvedConflictCopiesBefore(c, time.Now().AddDate(0, 0, -30))
	if err != nil || removed == 0 {
		t.Fatalf("cleanup = %d / %v, want old entry removed", removed, err)
	}
	left, err := loadResolvedConflicts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := left[recs[0].ID]; ok {
		t.Error("31-day-old resolved record was not auto-cleaned")
	}
	if _, ok := left["fresh-entry"]; !ok {
		t.Error("fresh resolved entry should survive auto-clean")
	}
	if got := conflictRetentionDays(syncBinding{}); got != 30 {
		t.Errorf("default retention = %d, want 30", got)
	}
	if !conflictAutoCleanEnabled(syncBinding{}) {
		t.Error("auto-clean should be enabled by default")
	}
	if conflictAutoCleanEnabled(syncBinding{DisableConflictAutoClean: true}) {
		t.Error("disable flag should turn auto-clean off")
	}
}

// The sync settings dialog exposes the auto-clean switch and retention days,
// and persists both in the collection binding.
func TestConflictCleanupSettingsInSyncDialog(t *testing.T) {
	a, tt, on, _ := syncPanelApp(t)
	a.syncPanelOpen.Set(false)
	a.syncTargetDir = on.Dir
	a.syncOpen.Set(true)
	tt.Frame()
	if !tt.HasText("自动清理已处理冲突副本") || !tt.HasText("冲突副本保留天数") {
		t.Fatalf("conflict cleanup settings missing: %v", tt.Texts())
	}
	clickRole(t, tt, "自动清理已处理冲突副本", ui.RoleCheckBox)
	tt.Frame()
	if !on.Binding.DisableConflictAutoClean {
		t.Error("unchecking auto-clean did not persist")
	}
	if err := tt.Click("增加保留天数"); err != nil {
		t.Fatalf("increment retention days: %v", err)
	}
	tt.Frame()
	if on.Binding.ConflictRetentionDays != 31 {
		t.Errorf("ConflictRetentionDays = %d, want 31", on.Binding.ConflictRetentionDays)
	}
	reloaded, err := loadCollection(on.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Binding.DisableConflictAutoClean || reloaded.Binding.ConflictRetentionDays != 31 {
		t.Errorf("settings not persisted: %+v", reloaded.Binding)
	}
}
