package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The active underline covers the close button, the dirty dot sits after the
// name, and selecting the overview clears the tab underline.
func TestTabUnderlineAndDirtyMarkerGeometry(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Dirty = true
	title := a.tabDisplayTitle(tb, a.active)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	body, ok := tt.Find("标签：" + title)
	if !ok {
		t.Fatalf("tab body missing: %q", tt.Texts())
	}
	closeRect, ok := tt.Find("关闭 " + title)
	if !ok {
		t.Fatal("close button missing")
	}
	underline, ok := tt.Find("选中标签下划线")
	if !ok {
		t.Fatal("active underline missing")
	}
	if underline.X > body.X+1 {
		t.Errorf("underline starts %.1f, tab starts %.1f", underline.X, body.X)
	}
	if right := underline.X + underline.W; right < closeRect.X+closeRect.W-1 {
		t.Errorf("underline ends at %.1f, close ends at %.1f", right, closeRect.X+closeRect.W)
	}

	dot, ok := tt.Find("未保存")
	if !ok {
		t.Fatal("dirty dot missing")
	}
	if dot.X < body.X+body.W*0.55 {
		t.Errorf("dirty dot at %.1f inside tab [%.1f, %.1f]; want it after the name",
			dot.X, body.X, body.X+body.W)
	}
	if dot.X > closeRect.X {
		t.Errorf("dirty dot at %.1f is not before the close button at %.1f", dot.X, closeRect.X)
	}

	if err := tt.Click("标签：概览"); err != nil {
		t.Fatalf("select overview: %v", err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("overview click did not select the overview")
	}
	if _, ok := tt.Find("选中标签下划线"); ok {
		t.Error("tab underline survived when the overview is selected")
	}
}
