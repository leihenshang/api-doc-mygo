package main

import (
	"testing"
)

// Session JSON round-trips under the user's config directory.
func TestSessionSaveLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	want := sessionState{
		Version: sessionVersion,
		Collections: []rememberedCollection{
			{Dir: "/tmp/a", Env: "dev"},
			{Dir: "/tmp/b"},
		},
		Active: 1,
		Zoom:   1.25,
	}
	if err := saveSession(want); err != nil {
		t.Fatal(err)
	}
	got, ok := loadSession()
	if !ok {
		t.Fatal("session not loaded")
	}
	if got.Version != sessionVersion || len(got.Collections) != 2 || got.Active != 1 {
		t.Fatalf("session = %+v", got)
	}
	if got.Collections[0].Dir != "/tmp/a" || got.Collections[0].Env != "dev" {
		t.Errorf("first collection = %+v", got.Collections[0])
	}
	if got.Zoom != 1.25 {
		t.Errorf("zoom = %v, want 1.25", got.Zoom)
	}
}

// remember writes the disk collections and the active root; restoreSession
// loads them back (and skips the demo collection, which has no directory).
func TestRememberAndRestoreCollections(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	first := testDiskCollection(t)
	second := testDiskCollection(t)

	a := newApp([]*collection{first, second})
	a.persist = true
	a.setActiveCollection(1)

	st, ok := loadSession()
	if !ok || len(st.Collections) != 2 || st.Active != 1 {
		t.Fatalf("remembered session = %+v (ok=%v)", st, ok)
	}
	if st.Collections[0].Dir != first.Dir || st.Collections[1].Dir != second.Dir {
		t.Errorf("remembered dirs = %+v", st.Collections)
	}

	collections, _, active, zoom := restoreSession()
	if zoom != a.zoom {
		t.Errorf("restored zoom = %v, want %v", zoom, a.zoom)
	}
	if len(collections) != 2 || active != 1 {
		t.Fatalf("restored %d collections, active %d", len(collections), active)
	}
	if collections[0].Dir != first.Dir || collections[1].Dir != second.Dir {
		t.Errorf("restored dirs = %q, %q", collections[0].Dir, collections[1].Dir)
	}

	// Closing the last disk collection writes an empty list, so the next run
	// stays on the demo instead of reopening what was closed.
	demo := newApp([]*collection{demoCollection()})
	demo.persist = true
	demo.remember()
	st, ok = loadSession()
	if !ok || len(st.Collections) != 0 {
		t.Fatalf("empty session = %+v (ok=%v)", st, ok)
	}
}
