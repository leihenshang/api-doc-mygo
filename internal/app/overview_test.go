package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOverviewIsClosableTabAndActionsWork(t *testing.T) {
	a := testApp()
	a.openOverview()
	if !a.overview || len(a.tabs) != 1 || !a.tabs[0].isOverview() {
		t.Fatalf("overview should open as a tab: overview=%v tabs=%d", a.overview, len(a.tabs))
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("概览") || !tt.HasText("当前集合") {
		t.Fatalf("overview missing its cards: %q", tt.Texts())
	}
	if err := tt.Click("概览新建请求"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.overview || len(a.tabs) != 2 {
		t.Fatalf("new request: overview=%v tabs=%d", a.overview, len(a.tabs))
	}
	if err := tt.Click("标签：概览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("overview tab did not activate overview")
	}
	// The overview is now a normal closeable tab: closing it leaves the
	// request tab and switches away from the aggregate view.
	if err := tt.Click("关闭 概览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.overview || len(a.tabs) != 1 {
		t.Fatalf("closed overview: overview=%v tabs=%d", a.overview, len(a.tabs))
	}
	// The section was renamed by the overview redesign (spec §0 #5): 快捷动作
	// is now 常用操作, and the old title must not come back.
	a.openOverview()
	tt.Frame()
	if !tt.HasText("常用操作") {
		t.Errorf("overview actions missing: %q", tt.Texts())
	}
	if tt.HasText("快捷动作") {
		t.Errorf("old section title still drawn: %q", tt.Texts())
	}
}
