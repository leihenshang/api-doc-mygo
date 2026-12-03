package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenContainingDir(t *testing.T) {
	c := testDiskCollection(t)
	sub := filepath.Join(c.Dir, "用户")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "用户/列表.yml"
	if err := os.WriteFile(filepath.Join(c.Dir, filepath.FromSlash(id)), []byte("info:\n  name: 列表\n  type: http\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	orig := openPath
	var opened string
	openPath = func(path string) error { opened = path; return nil }
	t.Cleanup(func() { openPath = orig })

	a.openContainingDir(id)
	if opened != sub {
		t.Fatalf("opened %q, want %q", opened, sub)
	}
}
