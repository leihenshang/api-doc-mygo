package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A pending delete is listed under its collection in the sync sidebar, marked
// as pending, and can be cancelled without contacting the server: the intent
// leaves the list and the next push sends no delete for it.
func TestSidebarListsPendingDeletesAndCancels(t *testing.T) {
	a, c, srv := pendingFixture(t)
	c = deleteByUID(t, a, c, "api-1")

	tt := ui.NewTester(a.view, 1240, 860)
	if err := tt.Click("同步管理"); err != nil {
		t.Fatalf("open sync sidebar: %v", err)
	}
	tt.Frame()

	if !tt.HasText("待删除") {
		t.Fatalf("pending delete heading missing: %v", tt.Texts())
	}
	if _, ok := tt.AccessNamed("待删除条目 用户列表"); !ok {
		t.Fatalf("pending delete row missing: %v", tt.AccessAll())
	}
	if _, ok := tt.AccessNamed("取消待删 用户列表"); !ok {
		t.Fatalf("cancel button missing: %v", tt.AccessAll())
	}

	if err := tt.Click("取消待删 用户列表"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Fatal("cancel should drop the pending delete")
	}
	if list, err := loadSyncDeletes(c.Dir); err != nil || len(list.Pending) != 0 {
		t.Fatalf("pending list after cancel = %+v / %v", list, err)
	}
	if tt.HasText("取消待删 用户列表") {
		t.Errorf("cancelled row still shown: %v", tt.Texts())
	}

	// Next push must not delete the item from the server.
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push after cancel: %v", rep.Errors)
	}
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Op == "delete" && op.UID == "api-1" {
				t.Errorf("cancelled pending delete still sent: %+v", op)
			}
		}
	}
}

// Cancelling a pending delete that also shows as a delete conflict drops the
// conflict row with it: the intent is gone, so there is nothing left to choose.
func TestSidebarCancelPendingDeleteDropsDeleteConflict(t *testing.T) {
	a, c, srv := pendingFixture(t)
	srv.conflictDeletes = true
	c = deleteByUID(t, a, c, "api-1")
	if rep := a.runSync(c, false, true); rep.Conflicts != 1 {
		t.Fatalf("setup conflict failed: %+v", rep)
	}

	tt := ui.NewTester(a.view, 1240, 860)
	if err := tt.Click("同步管理"); err != nil {
		t.Fatalf("open sync sidebar: %v", err)
	}
	tt.Frame()
	if err := tt.Click("取消待删 用户列表"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()

	if _, pending := a.pendingDeleteOf(c, "api-1"); pending {
		t.Fatal("cancel should drop the pending delete")
	}
	rep, ok := a.collectionSyncReport(c)
	if !ok {
		t.Fatal("sync report missing")
	}
	if len(rep.ConflictsDetail) != 0 || rep.Conflicts != 0 {
		t.Errorf("delete conflict should be dropped with the intent: %+v", rep)
	}
	if s := a.status; !strings.Contains(s, "已取消待删") {
		t.Errorf("status = %q, want cancellation notice", s)
	}
}
