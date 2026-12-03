package main

import (
	"os"
	"testing"
	"time"
)

func TestDraftSaveRestoreAndCleanup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/opencollection.yml", []byte("opencollection: 1.0.0\ninfo:\n  name: d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &collection{Name: "d", Dir: dir}
	r := &Request{ID: "r.yml", Name: "r", Method: "GET", URL: "http://old"}
	a := testApp()
	a.collections = []*collection{c}
	a.prefs.NoAutoSave = true
	a.openRequest(r)
	tb := a.activeTab()
	tb.Req.URL = "http://draft"
	tb.Dirty = true
	tb.lastEdit = time.Now().Add(-2 * time.Second)
	a.autoSaveTick()
	if tb.lastDraft.IsZero() {
		t.Fatal("draft was not written")
	}
	a.tabs = nil
	a.openRequest(r)
	if a.activeTab().Req.URL != "http://draft" {
		t.Fatalf("draft not restored: %q", a.activeTab().Req.URL)
	}
	deleteDraft(c, "r.yml")
	if loadDraft(c, "r.yml") != nil {
		t.Fatal("draft not cleaned up")
	}
}
