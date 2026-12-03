package main

import "testing"

func TestPerRootFilterAndSelection(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	a := newApp([]*collection{first, second})
	a.filter = "first-filter"
	a.selected = "first-id"

	a.setActiveCollection(1)
	if a.filter != "" || a.selected != "" {
		t.Fatalf("second root should start empty: filter=%q selected=%q", a.filter, a.selected)
	}
	a.filter = "second-filter"
	a.selected = "second-id"

	a.setActiveCollection(0)
	if a.filter != "first-filter" || a.selected != "first-id" {
		t.Fatalf("first root state lost: filter=%q selected=%q", a.filter, a.selected)
	}
}

func TestCloseCollectionNeedsConfirmation(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	a := newApp([]*collection{first, second})

	a.askCloseCollection(first)
	if !a.confirmOpen || a.confirmOK != "关闭集合" {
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
