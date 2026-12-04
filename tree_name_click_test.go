package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCollectionNameTogglesBranch(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	key := collectionKey(col)
	a.setBranchOpen(key, false)
	tt := ui.NewTester(a.view, 1120, 760)
	if a.branchOpen(key) {
		t.Fatal("collection should start collapsed")
	}
	if err := tt.Click("集合名称 " + col.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.branchOpen(key) {
		t.Fatal("clicking the collection name did not expand it")
	}
	if err := tt.Click("集合名称 " + col.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.branchOpen(key) {
		t.Fatal("clicking the collection name did not collapse it")
	}
}

func TestFolderNameTogglesBranch(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	if len(col.Folders) == 0 {
		t.Fatal("demo collection has no folder")
	}
	f := col.Folders[0]
	a.setBranchOpen(collectionKey(col), true)
	a.setBranchOpen(folderKey(col, f), false)
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("分组名称 " + f.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.branchOpen(folderKey(col, f)) {
		t.Fatal("clicking the folder name did not expand it")
	}
	if err := tt.Click("分组名称 " + f.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.branchOpen(folderKey(col, f)) {
		t.Fatal("clicking the folder name did not collapse it")
	}
}

func TestRequestNameStillOpensContent(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	a.setBranchOpen(collectionKey(col), true)
	r := col.Requests[0]
	tt := ui.NewTester(a.view, 1120, 760)
	before := len(a.tabs)
	if err := tt.Click("请求行 " + r.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.tabs) != before+1 {
		t.Fatalf("request click opened %d tabs, want %d", len(a.tabs), before+1)
	}
}
