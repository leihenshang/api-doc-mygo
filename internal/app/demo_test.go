package app

import (
	"os"
	"path/filepath"
	"testing"
)

// The built-in demo materializes into a real directory: it loads back with a
// Dir, and a request can be edited and saved there (方案 1).
func TestDemoCollectionMaterializesAndSaves(t *testing.T) {
	dir := t.TempDir()
	if err := materializeDemoCollection(dir); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("load materialized demo: %v", err)
	}
	if c.Dir == "" {
		t.Fatal("materialized demo has no Dir")
	}
	// Find a request and edit + save it.
	var r *Request
	for _, f := range c.Folders {
		if len(f.Requests) > 0 {
			r = f.Requests[0]
			break
		}
	}
	if r == nil {
		t.Fatal("no request loaded from materialized demo")
	}
	r.Name = "改过的名字"
	if err := saveRequest(c, r); err != nil {
		t.Fatalf("save demo request: %v", err)
	}
	// Reload and confirm the edit stuck on disk.
	c2, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range c2.Folders {
		for _, rr := range f.Requests {
			if rr.Name == "改过的名字" {
				found = true
			}
		}
	}
	if !found {
		t.Error("edited demo request did not persist to disk")
	}
	// The manifest and folder.yml exist.
	if _, err := os.Stat(filepath.Join(dir, "opencollection.yml")); err != nil {
		t.Errorf("manifest missing: %v", err)
	}
}
