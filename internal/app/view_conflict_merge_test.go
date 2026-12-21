package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Per-change choices on a document conflict: local restores the old line,
// server keeps the server line, both keeps local followed by server.
func TestConflictHunkChoices(t *testing.T) {
	newTab := func() *conflictTab {
		old := editor.NewBuffer("a\nb\nc\n")
		nw := editor.NewBuffer("a\nX\nc\n")
		return &conflictTab{
			rec:   conflictRecord{Kind: "doc", UID: "d1", Name: "d"},
			old:   old,
			new:   nw,
			state: &editor.DiffState{Old: old, New: nw, Layout: editor.DiffSplit, Editable: true},
		}
	}
	if hunks := newTab().state.Hunks(); len(hunks) != 1 {
		t.Fatalf("want one hunk, got %+v", hunks)
	}

	ct := newTab()
	ct.mergeConflictHunk(0, "local")
	if got := ct.new.String(); got != "a\nb\nc\n" {
		t.Errorf("local choice = %q", got)
	}

	ct = newTab()
	ct.mergeConflictHunk(0, "both")
	if got := ct.new.String(); got != "a\nb\nX\nc\n" {
		t.Errorf("both choice = %q", got)
	}

	ct = newTab()
	ct.mergeConflictHunk(0, "server")
	if got := ct.new.String(); got != "a\nX\nc\n" {
		t.Errorf("server choice = %q", got)
	}
	if got := ct.old.String(); got != "a\nX\nc\n" {
		t.Errorf("server choice old side = %q", got)
	}
}

// Field-level merge of an API conflict: default keeps local, selecting the URL
// field takes the server URL, and saving records the push baseline and hides
// the persisted conflict.
func TestAPIConflictFieldMerge(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	r := findRequestByUID(c, "api-1")
	if r == nil {
		t.Fatal("api-1 missing")
	}
	fields := apiConflictFields(r, recs[0].Payload)
	var hasURL bool
	for _, f := range fields {
		if f.Key == "url" {
			hasURL = true
			if !strings.Contains(f.Local, "local") || !strings.Contains(f.Server, "server") {
				t.Errorf("url field = %+v", f)
			}
		}
	}
	if !hasURL {
		t.Fatalf("url field missing from %+v", fields)
	}

	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	if ct == nil || ct.editable() {
		t.Fatalf("API conflict tab should be read-only: %+v", ct)
	}
	for _, f := range fields {
		if f.Key == "url" {
			ct.toggleAPIField("url")
		}
	}
	a.saveConflictAPIMerge(c, ct)

	// Reload from disk to prove the write survived.
	c = reloadRoot(t, a, c)
	r = findRequestByUID(c, "api-1")
	if r == nil || r.URL != "https://api.example.com/server" {
		t.Errorf("server URL not merged: %+v", r)
	}
	if c.Binding.Pushed["api-1"] == "" {
		t.Error("push baseline not updated after API merge")
	}
	left, err := loadConflictRecords(c)
	if err != nil || len(left) != 0 {
		t.Fatalf("API conflict still listed after merge: %+v / %v", left, err)
	}
	if a.hasConflictTab(c.Dir, "api-1") {
		t.Error("API conflict tab should close after merge")
	}
}

// A merge that keeps every local field still resolves the conflict without
// replacing local values.
func TestAPIConflictMergeKeepsLocalByDefault(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	a.saveConflictAPIMerge(c, ct)

	c = reloadRoot(t, a, c)
	r := findRequestByUID(c, "api-1")
	if r == nil || r.URL != "https://api.example.com/local" {
		t.Errorf("local URL was overwritten: %+v", r)
	}
	left, err := loadConflictRecords(c)
	if err != nil || len(left) != 0 {
		t.Fatalf("conflict still listed: %+v / %v", left, err)
	}
}

// The conflict tab renders the per-field choices for an API conflict and the
// merge button; it must be findable by label and produce a render without
// panicking.
func TestAPIConflictTabRendersFieldPicker(t *testing.T) {
	a, c, _ := keptConflictFixture(t)
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("setup: %+v / %v", recs, err)
	}
	a.openConflictRecord(c, recs[0])
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	for _, want := range []string{"接口冲突：按字段选择用本机或服务端", "保存合并结果", "地址", "本机", "服务端"} {
		if !tt.HasText(want) {
			t.Errorf("API conflict tab missing %q: %v", want, tt.Texts())
		}
	}
}
