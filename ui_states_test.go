package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmptyWorkspaceState(t *testing.T) {
	a := testApp()
	a.overview = false
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("还没有打开的内容") {
		t.Fatalf("empty state missing: %q", tt.Texts())
	}
}
