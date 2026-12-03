package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameAndTrashFolder(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "旧组"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f := findFolder(c, "旧组")
	if f == nil {
		t.Fatal("folder missing")
	}
	newRel, err := renameFolder(c, f, "新组")
	if err != nil {
		t.Fatal(err)
	}
	if newRel != "新组" {
		t.Fatalf("renamed to %q", newRel)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "旧组")); err == nil {
		t.Error("old folder still exists")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "新组", "folder.yml")); err != nil {
		t.Errorf("new folder.yml missing: %v", err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f = findFolder(c, "新组")
	if f == nil {
		t.Fatal("renamed folder not loaded")
	}
	if _, err := deleteFolder(c, f); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "新组")); err == nil {
		t.Error("folder was not moved to trash")
	}
	if len(trashEntries(c)) != 1 {
		t.Errorf("trash entries = %v", trashEntries(c))
	}
}
