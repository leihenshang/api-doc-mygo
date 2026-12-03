package main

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
	before := a.panePercent

	div, ok := tt.Find("Divider")
	if !ok {
		t.Fatalf("splitter not found: %q", tt.Texts())
	}
	x, y := div.X+div.W/2, div.Y+div.H/2
	tt.Press(x, y)
	tt.Move(x+120, y)
	tt.Release(x+120, y)
	tt.Frame()

	after := a.panePercent
	if after <= before+2 {
		t.Errorf("drag did not widen request pane: before=%v after=%v", before, after)
	}
	if after < 20 || after > 80 {
		t.Errorf("dragged percent out of range: %v", after)
	}

	tt.SetSize(960, 700)
	tt.Frame()
	tt.Frame()
	if a.panePercent != after {
		t.Errorf("ratio changed after resize: got %v, want %v", a.panePercent, after)
	}

	// Dragging far past the divider's limit must leave both panes usable.
	div2, ok := tt.Find("Divider")
	if !ok {
		t.Fatal("splitter missing after resize")
	}
	x2, y2 := div2.X+div2.W/2, div2.Y+div2.H/2
	tt.Press(x2, y2)
	tt.Move(x2+1000, y2)
	tt.Release(x2+1000, y2)
	tt.Frame()
	if a.panePercent > 80 || a.panePercent < 20 {
		t.Errorf("ratio not clamped to usable range: %v", a.panePercent)
	}
}
