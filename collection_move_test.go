package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveRequestFileRoundTrip(t *testing.T) {
	c := testDiskCollection(t)
	raw := `info:
  name: 用户列表
  type: http
  seq: 1
meta:
  uid: req-1
http:
  method: GET
  url: 'http://example.com'
custom_top: keep-me
`
	if err := os.WriteFile(filepath.Join(c.Dir, "users.yml"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	dest, err := createFolder(c, "", "用户")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Requests[0]
	newID, err := moveRequestFile(c, r, dest)
	if err != nil {
		t.Fatal(err)
	}
	if newID != "用户/users.yml" || r.ID != newID || r.Folder != dest {
		t.Fatalf("moved request = id %q folder %q", r.ID, r.Folder)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "users.yml")); err == nil {
		t.Error("old request file still exists")
	}
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Folders) != 1 || len(c2.Folders[0].Requests) != 1 {
		t.Fatalf("reloaded tree = %+v", c2.Folders)
	}
	moved := c2.Folders[0].Requests[0]
	if moved.Name != "用户列表" || moved.Folder != dest {
		t.Errorf("reloaded request = %+v", moved)
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, filepath.FromSlash(newID)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "custom_top: keep-me") {
		t.Errorf("move rewrote/lost unknown field:\n%s", b)
	}
	if _, err := moveRequestFile(c2, moved, ""); err != nil {
		t.Fatal(err)
	}
	c3, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c3.Requests) != 1 || len(c3.Folders[0].Requests) != 0 {
		t.Fatalf("move back tree = %+v", c3)
	}
}
