package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/explorer"
)

func TestCloneFolderDeepCopiesAndRenewsUIDs(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "用户"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "用户", "列表"); err != nil {
		t.Fatal(err)
	}
	if _, err := createDoc(c, "用户", "说明"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	src := findFolder(c, "用户")
	if src == nil {
		t.Fatal("source folder missing")
	}
	oldReq, err := explorer.ReadRequest(filepath.Join(c.Dir, "用户", "列表.yml"))
	if err != nil {
		t.Fatal(err)
	}
	oldDoc := allDocs(c)[0]
	rel, err := cloneFolder(c, src)
	if err != nil {
		t.Fatal(err)
	}
	if rel == "用户" {
		t.Fatal("clone reused the source path")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(rel), "列表.yml")); err != nil {
		t.Fatalf("cloned request missing: %v", err)
	}
	newReq, err := explorer.ReadRequest(filepath.Join(c.Dir, filepath.FromSlash(rel), "列表.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if newReq.Meta.UID == "" || newReq.Meta.UID == oldReq.Meta.UID {
		t.Errorf("request uid not renewed: old=%q new=%q", oldReq.Meta.UID, newReq.Meta.UID)
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var newDocs []*mdDoc
	for _, d := range allDocs(c2) {
		if strings.HasPrefix(d.Path, rel+"/") {
			newDocs = append(newDocs, d)
		}
	}
	if len(newDocs) != 1 || newDocs[0].ID == oldDoc.ID {
		t.Errorf("doc uid not renewed: old=%q new=%+v", oldDoc.ID, newDocs)
	}
}

func TestDeleteMovesToTrashAndCanRestore(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "待删"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	if err := deleteRequestFile(c, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "待删.yml")); err == nil {
		t.Fatal("source file still exists after delete")
	}
	entries := trashEntries(c)
	if len(entries) != 1 {
		t.Fatalf("trash entries = %v", entries)
	}
	if err := restoreFromTrash(c, entries[0], "待删-恢复.yml"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "待删-恢复.yml")); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}
}
