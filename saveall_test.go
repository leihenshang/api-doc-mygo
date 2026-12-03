package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAllDirtyTabs(t *testing.T) {
	c := demoCollection()
	c.Dir = t.TempDir()
	one := c.Requests[0]
	one.ID = "one.yml"
	one.Name = "第一个"
	two := c.Folders[0].Requests[0]
	two.ID = "two.yml"
	two.Name = "第二个"

	a := newApp([]*collection{c})
	a.openRequest(one)
	a.openRequest(two)
	for _, tb := range a.tabs {
		tb.Dirty = true
	}

	a.saveAll()

	if len(a.tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(a.tabs))
	}
	for _, tb := range a.tabs {
		if tb.Dirty {
			t.Errorf("%q should be clean after save all", tb.title())
		}
	}
	for _, name := range []string{"one.yml", "two.yml"} {
		if _, err := os.Stat(filepath.Join(c.Dir, name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
	if a.statusErr {
		t.Errorf("save all reported an error: %q", a.status)
	}
}

func TestSaveAllSkipsScratchRequest(t *testing.T) {
	a := testApp()
	a.newScratch()
	a.activeTab().Dirty = true

	a.saveAll()

	if !a.statusErr {
		t.Errorf("scratch-only save all should report why it was skipped")
	}
	if !a.activeTab().Dirty {
		t.Errorf("scratch request must stay dirty")
	}
}
