package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The request/response divider is draggable and keeps the chosen ratio
// after the window is resized and after further frames.
func TestRequestResponseSplitDrag(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	pane := func() float32 {
		if tb := a.activeTab(); tb != nil {
			return tb.panePercentValue()
		}
		return a.panePercent()
	}
	before := pane()

	// There are two dividers now (collection sidebar + request/response), so
	// target the request one by its known position instead of "the first".
	x, y := requestDividerX(a, 1120, before), float32(400)
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 120, Y: y})
	tt.Release(ui.Point{X: x + 120, Y: y})
	tt.Frame()

	after := pane()
	if after <= before+2 {
		t.Errorf("drag did not widen request pane: before=%v after=%v", before, after)
	}
	if after < 20 || after > 80 {
		t.Errorf("dragged percent out of range: %v", after)
	}

	tt.Resize(960, 700)
	tt.Frame()
	tt.Frame()
	if pane() != after {
		t.Errorf("ratio changed after resize: got %v, want %v", pane(), after)
	}

	// Dragging far past the divider's limit must leave both panes usable.
	x2, y2 := requestDividerX(a, 960, pane()), float32(380)
	tt.Press(ui.Point{X: x2, Y: y2}, 0)
	tt.MoveTo(ui.Point{X: x2 + 1000, Y: y2})
	tt.Release(ui.Point{X: x2 + 1000, Y: y2})
	tt.Frame()
	if pane() > 80 || pane() < 20 {
		t.Errorf("ratio not clamped to usable range: %v", pane())
	}
}

// The toolbar switch moves the same splitter to a vertical request/response
// stack and keeps a separate height ratio on the tab.
func TestRequestResponseVerticalSplit(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("分栏"); err != nil {
		t.Fatalf("toggle split: %v", err)
	}
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || !tb.splitVertical {
		t.Fatalf("tab did not switch to vertical split: %+v", tb)
	}
	before := tb.paneVerticalValue()
	var split ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleSplitter && n.Bounds.W > 200 {
			split = n.Bounds
			break
		}
	}
	if split.W == 0 {
		t.Fatal("horizontal request/response splitter not found")
	}
	x, y := split.X+split.W/2, split.Y+split.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x, Y: y + 80})
	tt.Release(ui.Point{X: x, Y: y + 80})
	tt.Frame()
	if tb.paneVerticalValue() <= before {
		t.Errorf("vertical drag did not grow request pane: before=%v after=%v", before, tb.paneVerticalValue())
	}
}

// requestDividerX is the request/response divider's x in the tester's DIPs:
// content width is laid out at 1/zoom, the sidebar takes a.sidebarWidth() and
// one DIP, and *pct is the request pane's share of the rest.
func requestDividerX(a *app, winW int, pct float32) float32 {
	content := float32(winW) / a.zoom
	rest := content - appActivityWidth - a.sidebarWidth() - 1
	return (appActivityWidth + a.sidebarWidth() + 1 + rest*pct/100) * a.zoom
}

// The collection tree divider widens/narrows the sidebar and stops at its
// limits; the request/response split keeps its own ratio independently.
func TestSidebarResizeDrag(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	before := a.sidebarWidth()
	if _, ok := tt.Find("调整集合侧栏宽度"); !ok {
		t.Fatalf("sidebar divider not found: %q", tt.Texts())
	}
	// The label sits on the split container, so target the divider by its
	// position: the first pane is a.sidebarWidth() wide, zoomed by the tester.
	x, y := (appActivityWidth+a.sidebarWidth())*a.zoom, float32(400)
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 90, Y: y})
	tt.Release(ui.Point{X: x + 90, Y: y})
	tt.Frame()
	wide := a.sidebarWidth()
	if wide <= before+40 {
		t.Errorf("sidebar did not widen: before=%v after=%v", before, wide)
	}
	if wide > appSidebarMax {
		t.Errorf("sidebar exceeded max: %v", wide)
	}

	// Dragging far past the left limit must stop at the minimum, not hide the
	// tree or push the content off screen.
	x2, y2 := (appActivityWidth+a.sidebarWidth())*a.zoom, float32(400)
	tt.Press(ui.Point{X: x2, Y: y2}, 0)
	tt.MoveTo(ui.Point{X: x2 - 1000, Y: y2})
	tt.Release(ui.Point{X: x2 - 1000, Y: y2})
	tt.Frame()
	if a.sidebarWidth() < appSidebarMin {
		t.Errorf("sidebar below min: %v", a.sidebarWidth())
	}
}

// The width comes back from settings and is clamped to the usable range.
func TestSidebarWidthFromSettings(t *testing.T) {
	a := testApp()
	a.prefs.SidebarWidth = 380
	a.applySplitSettings()
	if a.sidebarWidth() != 380 {
		t.Errorf("sidebar = %v, want 380", a.sidebarWidth())
	}
	a.prefs.SidebarWidth = 40
	a.applySplitSettings()
	if a.sidebarWidth() != appSidebarWidth {
		t.Errorf("out-of-range width = %v, want default %v", a.sidebarWidth(), appSidebarWidth)
	}
}

// The HTTP URL row and section tabs are full width; the response starts below
// them in the side-by-side layout instead of taking a full-height right column.
func TestHTTPHeaderFullWidthAndResponseBelowTabs(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	url, ok := tt.Find("请求地址行")
	if !ok {
		t.Fatal("URL row missing")
	}
	tab, ok := tt.Find("参数")
	if !ok {
		t.Fatal("section tab missing")
	}
	resp, ok := tt.Find("响应")
	if !ok {
		t.Fatal("response pane missing")
	}
	// The workspace is about 866 DIP wide at this window; a half-width request
	// pane used to leave the URL field around 330 DIP.
	if url.W < 450 {
		t.Errorf("URL field is %.1f wide, want a full-width header", url.W)
	}
	if resp.Y < tab.Y+tab.H+10 {
		t.Errorf("response y=%.1f, section tab ends at %.1f; response must start below the tabs",
			resp.Y, tab.Y+tab.H)
	}
}
