package app

import "testing"

func TestMultiSelectDeleteToTrash(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "一"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "二"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	if len(c.Requests) != 2 {
		t.Fatalf("requests = %d", len(c.Requests))
	}
	a.openRequest(c.Requests[0])
	a.openRequest(c.Requests[1])
	a.selectedIDs = map[string]bool{
		selectionKey(c, "req", c.Requests[0].ID): true,
		selectionKey(c, "req", c.Requests[1].ID): true,
	}
	a.confirmDeleteSelected()
	if !a.confirmOpen.Get() || a.confirmOK != "删除所选" {
		t.Fatalf("confirm not prepared: %+v", a)
	}
	if a.confirmRun != nil {
		a.confirmRun()
	}
	if len(a.tabs) != 0 {
		t.Errorf("tabs after batch delete = %d", len(a.tabs))
	}
	if len(a.selectedIDs) != 0 {
		t.Errorf("selection not cleared: %v", a.selectedIDs)
	}
	if len(trashEntries(a.currentCollection())) != 2 {
		t.Errorf("trash entries = %v", trashEntries(a.currentCollection()))
	}
	if len(a.currentCollection().Requests) != 0 {
		t.Errorf("requests remain: %d", len(a.currentCollection().Requests))
	}
}
