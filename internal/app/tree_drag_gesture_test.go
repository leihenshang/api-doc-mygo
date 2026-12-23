package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTreeDragGestureMovesRequest drives the drag with the pointer, not by
// calling moveTreeEntry directly: the earlier tests prove the move logic, this
// one proves the row is actually draggable and the folder actually accepts the
// drop. A regression in either wiring leaves the logic tests green.
func TestTreeDragGestureMovesRequest(t *testing.T) {
	// A real directory: moveTreeEntry refuses in-memory collections because
	// there is no file to move, and this test is about the gesture, not the
	// in-memory path the other move tests already cover.
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "甲"); err != nil {
		t.Fatal(err)
	}
	if _, err := createFolder(c, "", "乙"); err != nil {
		t.Fatal(err)
	}
	// createFolder writes folder.yml but does not attach it to the in-memory
	// tree, so reload before adding a request to it.
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "甲", "被拖的请求"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, label := range []string{"集合行 文档测试", "分组行 甲", "分组行 乙"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tt.Frame()
	}

	src, ok := tt.Find("被拖的请求")
	if !ok {
		t.Fatalf("source row not found: %q", tt.Texts())
	}
	dst, ok := tt.Find("分组行 乙")
	if !ok {
		t.Fatalf("target folder not found: %q", tt.Texts())
	}
	sx, sy := src.X+src.W/2, src.Y+src.H/2
	dx, dy := dst.X+dst.W/2, dst.Y+dst.H/2

	// Press, then walk the pointer to the folder: the first move crosses the
	// drag threshold, the later ones let the target see a drag-over.
	tt.Press(ui.Point{X: sx, Y: sy}, 0)
	tt.MoveTo(ui.Point{X: sx, Y: sy - 8})
	tt.MoveTo(ui.Point{X: sx, Y: sy - 20})
	tt.MoveTo(ui.Point{X: (sx + dx) / 2, Y: (sy + dy) / 2})
	tt.MoveTo(ui.Point{X: dx, Y: dy})
	tt.Frame()
	if a.dragHoverKey == "" {
		t.Fatal("the pointer never entered a drop target")
	}
	tt.Release(ui.Point{X: dx, Y: dy})
	tt.Frame()

	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByName(reloaded, "被拖的请求")
	if r == nil {
		t.Fatal("request disappeared after the drag")
	}
	if r.Folder != "乙" {
		t.Fatalf("request is in folder %q on disk after dropping on 乙", r.Folder)
	}
}

// TestTreeDragOntoSameFolderIsNoop guards the other half: dropping a row on the
// folder it already lives in must not create a duplicate or lose it.
func TestTreeDragOntoSameFolderIsNoop(t *testing.T) {
	col := demoCollection()
	a := newApp([]*collection{col})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, label := range []string{"集合行 示例集合", "分组行 用户中心", "分组行 工具"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tt.Frame()
	}

	src, ok := tt.Find("用户列表")
	if !ok {
		t.Fatalf("source row not found: %q", tt.Texts())
	}
	dst, ok := tt.Find("用户中心")
	if !ok {
		t.Fatalf("folder not found: %q", tt.Texts())
	}
	before := len(allRequests(col))
	tt.Press(ui.Point{X: src.X + src.W/2, Y: src.Y + src.H/2}, 0)
	tt.MoveTo(ui.Point{X: src.X + src.W/2, Y: src.Y - 12})
	tt.MoveTo(ui.Point{X: dst.X + dst.W/2, Y: dst.Y + dst.H/2})
	tt.Frame()
	tt.Release(ui.Point{X: dst.X + dst.W/2, Y: dst.Y + dst.H/2})
	tt.Frame()

	if got := len(allRequests(a.currentCollection())); got != before {
		t.Fatalf("request count changed from %d to %d", before, got)
	}
	r := findRequestByName(a.currentCollection(), "用户列表")
	if r == nil || r.Folder != "用户中心" {
		t.Fatalf("request moved unexpectedly: %+v", r)
	}
}

// findRequestByName looks a request up by name in a loaded collection.
func findRequestByName(c *collection, name string) *Request {
	for _, r := range allRequests(c) {
		if r.Name == name {
			return r
		}
	}
	return nil
}
