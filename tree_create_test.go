package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateRequestInFolder(t *testing.T) {
	c := testDiskCollection(t)
	folder, err := createFolder(c, "", "用户")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := createRequest(c, folder, "新建请求")
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "用户/新建请求.yml" || r.Folder != folder {
		t.Fatalf("created request = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(r.ID))); err != nil {
		t.Fatalf("request file missing: %v", err)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	found := findRequest(c2, r.ID)
	if found == nil || found.Name != "新建请求" || found.Folder != folder {
		t.Fatalf("reloaded request = %+v", found)
	}
	// A second same-name request gets a numeric suffix instead of overwriting.
	r2, err := createRequest(c2, folder, "新建请求")
	if err != nil {
		t.Fatal(err)
	}
	if r2.ID == r.ID {
		t.Fatalf("duplicate request overwrote %s", r.ID)
	}
}
