package main

import "testing"

func TestMockDisabledRootExcluded(t *testing.T) {
	a := testApp()
	col := a.collections[0]
	a.mockRoots[mockRootKey(col)] = false
	if got := len(a.mockEnabledCollections()); got != len(a.collections)-1 {
		t.Fatalf("enabled collections = %d", got)
	}
	a.mockRoots[mockRootKey(col)] = true
	if len(a.mockEnabledCollections()) != len(a.collections) {
		t.Fatal("root was not re-enabled")
	}
}
