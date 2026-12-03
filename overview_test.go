package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOverviewIsFixedTabAndActionsWork(t *testing.T) {
	a := testApp()
	if !a.overview {
		t.Fatal("new app should start on overview")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("概览") || !tt.HasText("7 个请求") {
		t.Fatalf("overview missing counts: %q", tt.Texts())
	}
	if err := tt.Click("概览新建请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.overview || len(a.tabs) != 1 {
		t.Fatalf("new request: overview=%v tabs=%d", a.overview, len(a.tabs))
	}
	if err := tt.Click("标签：概览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("overview tab did not activate overview")
	}
	if !tt.HasText("快捷动作") {
		t.Errorf("overview actions missing: %q", tt.Texts())
	}
}
