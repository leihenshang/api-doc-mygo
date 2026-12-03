package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrashRestoreOriginAndDelete(t *testing.T) {
	dir := t.TempDir()
	c := &collection{Name: "t", Dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "folder", "req.yml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := moveToTrash(c, "folder/req.yml")
	if err != nil {
		t.Fatal(err)
	}
	if got := trashOrigin(c, rel); got != "folder/req.yml" {
		t.Fatalf("origin = %q", got)
	}
	if len(trashEntries(c)) != 1 {
		t.Fatalf("entries = %v", trashEntries(c))
	}
	if err := restoreTrashEntry(c, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "folder", "req.yml")); err != nil {
		t.Fatal(err)
	}
	if len(trashEntries(c)) != 0 {
		t.Fatal("trash not empty after restore")
	}
	rel, _ = moveToTrash(c, "folder/req.yml")
	if err := emptyTrash(c); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "folder", "req.yml")); !os.IsNotExist(err) {
		t.Fatal("empty trash did not delete entry")
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		t.Fatal("trash file still exists")
	}
}
