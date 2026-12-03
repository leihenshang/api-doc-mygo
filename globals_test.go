package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalsMirrorReadOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: g\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "globals.yml"), []byte("info:\n  name: globals\nvars:\n  - name: region\n    value: cn\n    enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Globals) != 1 || c.Globals[0].Name != "region" || c.Globals[0].Value != "cn" {
		t.Fatalf("globals = %+v", c.Globals)
	}
}
