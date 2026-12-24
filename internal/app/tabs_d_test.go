package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDirtyTabCloseSaveAndCloseButton(t *testing.T) {
	c, r := exampleFixture(t)
	a := newApp([]*collection{c})
	a.openRequest(r)
	tab := a.activeTab()
	const newURL = "http://example.com/save-and-close"
	tab.Req.URL = newURL
	tab.setDirty(true)
	seq := tab.Seq

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("关闭 " + tab.title()); err != nil {
		t.Fatalf("click tab close cross: %v", err)
	}
	tt.Frame()
	for _, name := range []string{"取消关闭标签", "确认关闭标签", "保存并关闭"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("dirty close dialog missing %q", name)
		}
	}
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.confirmOpen.Get() {
		t.Fatal("confirm dialog stayed open after 保存并关闭")
	}
	for _, tb := range a.tabs {
		if tb.Seq == seq {
			t.Fatal("tab still open after 保存并关闭")
		}
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := findRequest(back, r.ID)
	if saved == nil || saved.URL != newURL {
		t.Fatalf("saved request URL = %+v, want %q", saved, newURL)
	}

	// Esc 关掉后，下一个确认弹窗不应残留「保存并关闭」。
	a.openRequest(r)
	tb := a.activeTab()
	tb.setDirty(true)
	a.requestCloseTab(0)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.confirmOpen.Get() {
		t.Fatal("Esc did not close dirty-close dialog")
	}
	a.confirmTitle = T("删除环境")
	a.confirmText = "x"
	a.confirmOK = ""
	a.confirmRun = func() {}
	a.confirmOpen.Set(true)
	tt.Frame()
	if _, ok := tt.Find("保存并关闭"); ok {
		t.Fatal("保存并关闭 leaked into an unrelated confirm dialog after Esc")
	}
	if _, ok := tt.Find("确认删除"); !ok {
		t.Fatal("unrelated confirm lost its own action button")
	}
}

func TestSaveAndCloseScratchGoesThroughSaveAs(t *testing.T) {
	c, _ := exampleFixture(t)
	a := newApp([]*collection{c})
	a.newScratch()
	tab := a.activeTab()
	if !a.needsSaveAs(tab) {
		t.Fatalf("expected scratch tab to need Save As: %+v", tab.Req)
	}
	const u = "http://example.com/scratch-saved"
	tab.Req.URL = u
	tab.setDirty(true)
	seq := tab.Seq

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.requestCloseTab(0)
	tt.Frame()
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.saveAsOpen.Get() {
		t.Fatal("scratch 保存并关闭 did not open Save As")
	}
	if len(a.tabs) != 1 || a.tabs[0].Seq != seq {
		t.Fatal("scratch tab closed before Save As completed")
	}
	a.saveAs("落盘请求")
	tt.Frame()
	for _, tb := range a.tabs {
		if tb.Seq == seq {
			t.Fatal("scratch tab still open after Save As succeeded")
		}
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, r := range allRequests(back) {
		if r.URL == u {
			found = true
		}
	}
	if !found {
		t.Fatal("Save As file with scratch edits missing on disk")
	}
}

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
