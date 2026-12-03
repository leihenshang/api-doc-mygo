package main

import "testing"

func TestMoveFolderAcrossCollections(t *testing.T) {
	src := testDiskCollection(t)
	dst := testDiskCollection(t)
	if _, err := createFolder(src, "", "用户"); err != nil {
		t.Fatal(err)
	}
	src, err := loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(src, "用户", "列表"); err != nil {
		t.Fatal(err)
	}
	src, err = loadCollection(src.Dir)
	if err != nil {
		t.Fatal(err)
	}
	dst, err = loadCollection(dst.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{src, dst})
	r := findRequest(src, "用户/列表.yml")
	if r == nil {
		t.Fatal("source request missing")
	}
	a.openRequest(r)
	a.moveTreeEntryTo(treeDrag{kind: entryFolder, id: "用户"}, dst, "")

	src2 := a.collections[0]
	dst2 := a.collections[1]
	if findFolder(src2, "用户") != nil {
		t.Error("source folder still exists")
	}
	if findFolder(dst2, "用户") == nil {
		t.Fatal("destination folder missing")
	}
	if findRequest(dst2, "用户/列表.yml") == nil {
		t.Fatal("moved request missing in destination")
	}
	tb := a.tabs[0]
	if tb.Req == nil || tb.Req.ID != "用户/列表.yml" {
		t.Fatalf("tab path not remapped: %+v", tb.Req)
	}
}
