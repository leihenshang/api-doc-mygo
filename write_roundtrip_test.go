package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unknownKeys are the markers planted in a request file. They stand for fields
// this build does not model: a newer client's option, a hand-added note, a
// server-side annotation. R02's claim is that no write path drops them, because
// a dropped key is silent data loss for whoever added it.
var unknownKeys = []string{"x-custom-top", "x-http-extra", "x-meta-extra", "x-auth-extra"}

// plantRequest writes a request file with the markers already in it and returns
// its path relative to the collection root.
func plantRequest(t *testing.T, dir, rel string) string {
	t.Helper()
	content := `meta:
  name: 保留字段
  seq: 1
  x-meta-extra: keep-me
http:
  method: GET
  url: "{{host}}/keep"
  x-http-extra: keep-me
  auth:
    type: none
    x-auth-extra: keep-me
x-custom-top: keep-me
`
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return rel
}

// assertUnknownKept reads the file and fails when any marker is gone.
func assertUnknownKept(t *testing.T, dir, rel, after string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("%s: cannot read %s: %v", after, rel, err)
	}
	for _, key := range unknownKeys {
		if !strings.Contains(string(b), key) {
			t.Errorf("%s dropped %q from %s:\n%s", after, key, rel, b)
		}
	}
}

// TestWriteOpsPreserveUnknownFields walks every write path that rewrites a
// request file in place and checks the markers survive each one.
func TestWriteOpsPreserveUnknownFields(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "归档"); err != nil {
		t.Fatal(err)
	}
	rel := plantRequest(t, c.Dir, "归档/保留字段.yml")
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByName(c, "保留字段")
	if r == nil {
		t.Fatalf("planted request did not load: %v", allRequests(c))
	}

	// 1. Plain save: the most common rewrite, and the one that would drop a
	// top-level key if the encoder only knew the modelled fields.
	r.Summary = "改一下再存"
	if err := saveRequest(c, r); err != nil {
		t.Fatalf("saveRequest: %v", err)
	}
	assertUnknownKept(t, c.Dir, rel, "saveRequest")

	// 2. Rename: a new path, same content.
	if err := renameRequestFile(c, r, "改名后"); err != nil {
		t.Fatalf("renameRequestFile: %v", err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r = findRequestByName(c, "改名后")
	if r == nil {
		t.Fatal("request lost after rename")
	}
	assertUnknownKept(t, c.Dir, r.ID, "renameRequestFile")

	// 3. Move: another path again.
	if _, err := moveRequestFile(c, r, "归档"); err != nil {
		t.Fatalf("moveRequestFile: %v", err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r = findRequestByName(c, "改名后")
	if r == nil {
		t.Fatal("request lost after move")
	}
	assertUnknownKept(t, c.Dir, r.ID, "moveRequestFile")

	// 4. Trash: the file moves into .trash and back out again.
	trashRel, err := moveToTrash(c, r.ID)
	if err != nil {
		t.Fatalf("moveToTrash: %v", err)
	}
	assertUnknownKept(t, c.Dir, trashRel, "moveToTrash")
	if err := restoreFromTrash(c, trashRel, r.ID); err != nil {
		t.Fatalf("restoreFromTrash: %v", err)
	}
	assertUnknownKept(t, c.Dir, r.ID, "restoreFromTrash")
}

// TestImportKeepsExistingUnknownFields guards the neighbours: importing into a
// collection rewrites folder.yml and adds files, and must not touch the
// requests already there.
func TestImportKeepsExistingUnknownFields(t *testing.T) {
	c := testDiskCollection(t)
	rel := plantRequest(t, c.Dir, "保留字段.yml")
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	postman := []byte(`{
	  "info": {"name": "导入", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
	  "item": [{"name": "新接口", "request": {"method": "GET", "url": "http://example.com/x"}}]
	}`)
	if _, err := importPostman(c, "", postman); err != nil {
		t.Fatalf("importPostman: %v", err)
	}
	assertUnknownKept(t, c.Dir, rel, "importPostman")
}

// TestSaveKeepsUnknownCollectionFields does the same for the collection-level
// file, which is rewritten when a folder is added or a request is saved.
func TestSaveKeepsUnknownCollectionFields(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "opencollection.yml")
	content := `info:
  name: 集合
opencollection: 1.0.0
x-org-note: keep-me
client:
  x-client-extra: keep-me
`
	if err := os.WriteFile(root, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createFolder(c, "", "新分组"); err != nil {
		t.Fatalf("createFolder: %v", err)
	}
	b, err := os.ReadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"x-org-note", "x-client-extra"} {
		if !strings.Contains(string(b), key) {
			t.Errorf("createFolder dropped %q from opencollection.yml:\n%s", key, b)
		}
	}
}
