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

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// A held lock is refreshed by its heartbeat even if its embedded timestamp is
// old; only a file whose mtime has gone stale may be taken over.
func TestSyncLockHeartbeatKeepsLeaseFresh(t *testing.T) {
	dir := t.TempDir()
	lock, locked, err := acquireSyncDirLock(dir)
	if err != nil || locked || lock == nil {
		t.Fatalf("acquire: lock=%v locked=%v err=%v", lock, locked, err)
	}
	old := time.Now().Add(-syncLockStale - time.Minute)
	if err := os.Chtimes(lock.Path, old, old); err != nil {
		t.Fatal(err)
	}
	lock.touch()
	info, err := os.Stat(lock.Path)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(info.ModTime()); d > time.Minute {
		t.Fatalf("heartbeat did not refresh mtime: age=%v", d)
	}
	if second, locked, err := acquireSyncDirLock(dir); err != nil || !locked || second != nil {
		t.Fatalf("fresh lock should still block: second=%v locked=%v err=%v", second, locked, err)
	}
	lock.release()
	if _, err := os.Stat(lock.Path); !os.IsNotExist(err) {
		t.Fatalf("release did not remove lock: %v", err)
	}
}

// Direct write actions (not just runSync) honour the directory lock: a held
// lock keeps them from touching conflict state.
func TestDirectConflictActionHonoursDirLock(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) == 0 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	lockPath := filepath.Join(c.Dir, ".sync.lock")
	live, _ := json.Marshal(syncDirLock{Token: "other", PID: 999999, At: time.Now()})
	if err := os.WriteFile(lockPath, live, 0o600); err != nil {
		t.Fatal(err)
	}
	a.markConflictCopyHandled(c, recs[0])
	if !a.statusErr || len(a.errToasts) == 0 || !strings.Contains(a.errToasts[len(a.errToasts)-1].Text, "另一个进程正在同步这个集合") {
		t.Fatalf("lock error toast missing: statusErr=%v toasts=%+v", a.statusErr, a.errToasts)
	}
	if left, err := loadConflictRecords(c); err != nil || len(left) != len(recs) {
		t.Fatalf("locked action still changed conflict state: %+v err=%v", left, err)
	}
}

// A delete conflict is persisted, survives a reload, and disappears once the
// user force-deletes it.
func TestDeleteConflictPersistsAndResolves(t *testing.T) {
	a, c, srv := pendingFixture(t)
	srv.conflictDeletes = true
	c = deleteByUID(t, a, c, "api-1")
	rep := a.runSync(c, false, true)
	if rep.Conflicts != 1 {
		t.Fatalf("setup want conflict: %+v", rep)
	}
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 || !recs[0].Delete {
		t.Fatalf("delete conflict not persisted: %+v / %v", recs, err)
	}
	cf := recs[0].toSyncConflict()
	if !cf.Delete {
		t.Fatalf("toSyncConflict lost Delete: %+v", cf)
	}
	// Resolve by force delete (use local): record and pending intent go away.
	a.confirmPendingDelete(c, cf)
	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Error("force delete should drop pending intent")
	}
	if left, err := loadConflictRecords(c); err != nil || len(left) != 0 {
		t.Errorf("delete conflict record should be resolved: %+v err=%v", left, err)
	}
}

// Non-file conflicts (variables etc.) persist a row too, and the panel tells
// the user to reconcile them in their own panel instead of offering write
// actions that cannot work.
func TestPersistedVariableConflictIsListedWithoutWriteActions(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	// Clear the fixture conflict so only the variable row is relevant.
	a.markConflictCopyHandled(c, mustConflictRecord(t, c))
	cf := syncConflict{Kind: syncing.TypeVariable, UID: "var:env-1:host", Name: "host", Reason: "base_rev stale"}
	a.persistConflictRecord(c, &cf, bindingSourceID(&c.Binding))
	if cf.RecordID == "" {
		t.Fatal("variable conflict was not persisted")
	}
	a.syncOpen.Set(true)
	a.syncTargetDir = c.Dir
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("host") {
		t.Fatalf("persisted variable conflict missing: %v", tt.Texts())
	}
	if err := tt.Click("冲突副本 host"); err != nil {
		t.Fatalf("open conflict row: %v", err)
	}
	tt.Frame()
	if !tt.HasText("该类型冲突不能逐条写回") {
		t.Errorf("missing guidance for non-writeable conflict: %v", tt.Texts())
	}
	if tt.HasText("用我的") {
		t.Error("non-writeable conflict must not offer 用我的")
	}
}

func mustConflictRecord(t *testing.T, c *collection) conflictRecord {
	t.Helper()
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) == 0 {
		t.Fatalf("no conflict record: %+v / %v", recs, err)
	}
	return recs[0]
}

// The bind form's test connection button checks URL, protocol and auth without
// saving a binding or starting a sync.
func TestBindFormTestsConnection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, projects: []syncing.Project{{ID: 7, Title: "用户中心"}}}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	tt := ui.NewTester(a.view, 960, 700)
	a.syncOpen.Set(true)
	a.syncTargetDir = c.Dir
	tt.Frame()
	if !tt.HasText("测试连接") {
		t.Fatalf("bind form missing test connection button: %v", tt.Texts())
	}
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("tok")
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil {
		t.Fatalf("click test connection: %v", err)
	}
	tt.Frame()
	if a.syncTestMsg != fmt.Sprintf("连接成功：协议 2，可读取 1 个项目") {
		t.Errorf("test message = %q", a.syncTestMsg)
	}
	if c.Binding.IsBound() {
		t.Error("test connection must not bind the collection")
	}
	a.setSyncServerDraft("not a url")
	a.syncTestMsg = ""
	a.testSyncConnection()
	if !strings.Contains(a.syncTestMsg, "连接失败：") {
		t.Errorf("invalid URL message = %q", a.syncTestMsg)
	}
}
