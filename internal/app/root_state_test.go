package app

import "testing"

func TestPerRootFilterAndSelection(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	a := newApp([]*collection{first, second})
	a.setFilter("first-filter")
	a.selected = "first-id"

	a.setActiveCollection(1)
	// A root with no saved tabs opens on its overview, and the overview is the
	// selected item of that root: selected names the root's own overview token,
	// not a leftover row from the root left behind.
	if a.filter != "" || a.selected != overviewSelection(second) {
		t.Fatalf("second root should start on its overview: filter=%q selected=%q", a.filter, a.selected)
	}
	a.setFilter("second-filter")
	a.selected = "second-id"

	a.setActiveCollection(0)
	// The filter is per-root state and comes back as saved. The selection is
	// derived from the root's active tab, so it lands on the overview token of
	// whichever root is showing; a selection with no tab behind it is dropped
	// rather than left pointing at a row that is no longer open.
	if a.filter != "first-filter" {
		t.Fatalf("first root filter lost: %q", a.filter)
	}
	if a.selected != overviewSelection(first) {
		t.Fatalf("first root selection = %q, want its overview token", a.selected)
	}
}

func TestCloseCollectionNeedsConfirmation(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	a := newApp([]*collection{first, second})

	a.askCloseCollection(first)
	if !a.confirmOpen.Get() || a.confirmOK != "关闭集合" {
		t.Fatalf("close confirmation not prepared: %+v", a)
	}
	if len(a.collections) != 2 {
		t.Fatal("collection closed before confirmation")
	}
	if a.confirmRun != nil {
		a.confirmRun()
	}
	if len(a.collections) != 1 || a.collections[0] != second {
		t.Fatalf("confirmed close left %+v", a.collections)
	}
}
