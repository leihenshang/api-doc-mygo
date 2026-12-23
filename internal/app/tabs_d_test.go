package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDirtyTabCloseNeedsConfirmation(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	a.tabs[0].Dirty = true
	a.requestCloseTab(0)
	if !a.confirmOpen.Get() || a.confirmOK != "关闭标签" {
		t.Fatalf("dirty close did not confirm: %+v", a)
	}
	if a.confirmRun != nil {
		a.confirmRun()
	}
	if len(a.tabs) != 0 {
		t.Fatalf("confirmed close left %d tabs", len(a.tabs))
	}
}

func TestDuplicateTabTitlesAndOverflowList(t *testing.T) {
	a := testApp()
	for i := 0; i < 10; i++ {
		r := newRequest()
		r.Name = "同名"
		r.ID = ""
		a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq + i + 1})
	}
	a.seq += 10
	a.active = 0
	a.overview = false
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("同名 ·1") || !tt.HasText("同名 ·10") {
		t.Fatalf("duplicate titles missing: %q", tt.Texts())
	}
	if err := tt.Click("标签列表"); err != nil {
		t.Fatal(err)
	}
	menu := strings.Join(menuLabels(tt), ",")
	if !strings.Contains(menu, "同名 ·1") || !strings.Contains(menu, "全部关闭") {
		t.Fatalf("overflow menu = %q", menu)
	}
}
