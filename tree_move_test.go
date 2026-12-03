package main

import "testing"

func TestMoveDocFileAndTabRemap(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "资料"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d, err := createDoc(c, "docs", "说明")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d = findDoc(c, "docs/说明.md")
	if d == nil {
		d = allDocs(c)[0]
	}
	a := newApp([]*collection{c})
	a.openDoc(d)
	oldPath := d.Path
	a.moveTreeEntry(treeDrag{kind: entryDoc, id: d.ID, folder: d.Folder}, "资料")
	tb := a.activeTab()
	if tb == nil || tb.Doc == nil {
		t.Fatal("doc tab missing")
	}
	if tb.Doc.Path == oldPath || tb.Doc.Folder != "资料" {
		t.Fatalf("tab not remapped: path=%q folder=%q", tb.Doc.Path, tb.Doc.Folder)
	}
	if findFolder(a.currentCollection(), "资料") == nil {
		t.Fatal("target folder missing after reload")
	}
	if allDocs(a.currentCollection())[0].Folder != "资料" {
		t.Errorf("doc not reloaded in target: %+v", allDocs(a.currentCollection()))
	}
}
