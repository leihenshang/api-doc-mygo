package main

import "testing"

func TestReorderRequestWritesSeq(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "第一"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "第二"); err != nil {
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
	first, second := c.Requests[0], c.Requests[1]
	a.reorderTreeEntry(
		treeDrag{kind: entryRequest, id: second.ID, folder: second.Folder},
		treeDrag{kind: entryRequest, id: first.ID, folder: first.Folder},
	)
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	entries := newApp([]*collection{c2}).treeEntries(c2, nil)
	if len(entries) != 2 || entries[0].name != second.Name {
		t.Fatalf("order after drop = %+v, want %s first", entries, second.Name)
	}
	if entries[0].seq != 1 || entries[1].seq != 2 {
		t.Errorf("seqs = %d/%d", entries[0].seq, entries[1].seq)
	}
}
