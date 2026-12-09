package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// twoRoots builds two in-memory collections whose request names and IDs do not
// collide, with every branch open, so one tree shows rows of both roots at once.
func twoRoots(t *testing.T) (*app, *collection, *collection) {
	t.Helper()
	a, b := demoCollection(), demoCollection()
	b.Name = "集合B"
	for _, r := range append(append([]*Request{}, b.Requests...), folderRequests(b)...) {
		r.Name = "B·" + r.Name
		r.ID = "B/" + r.ID
	}
	app := newApp([]*collection{a, b})
	app.setBranchOpen(collectionKey(a), true)
	app.setBranchOpen(collectionKey(b), true)
	for _, f := range append(append([]*folder{}, a.Folders...), b.Folders...) {
		col := a
		if f.Requests[0].ID != "" && f.Requests[0].ID[:2] == "B/" {
			col = b
		}
		app.setBranchOpen(folderKey(col, f), true)
	}
	return app, a, b
}

func folderRequests(c *collection) []*Request {
	var out []*Request
	for _, f := range c.Folders {
		out = append(out, f.Requests...)
	}
	return out
}

// The sidebar draws every root at once, so a click can land on a request of a
// collection that is not the active one. Opening it used to add the tab to the
// current root's strip and leave the tree highlight under the old root, which
// read as "the click did nothing". The active root must move with the row.
func TestTreeClickMovesActiveRoot(t *testing.T) {
	app, a, b := twoRoots(t)
	tt := ui.NewTester(app.view, 1120, 760)
	tt.Frame()

	// Start under root A.
	app.setActiveCollection(0)
	tt.Frame()
	if app.activeCol != 0 {
		t.Fatalf("setup: activeCol = %d, want 0", app.activeCol)
	}

	target := b.Requests[0]
	if err := tt.Click("请求行 " + target.Name); err != nil {
		t.Fatalf("click %q: %v", target.Name, err)
	}
	tt.Frame()
	if app.activeCol != 1 {
		t.Fatalf("clicking a request of root B left the active root at %d", app.activeCol)
	}
	if app.currentCollection() != b {
		t.Fatal("current collection is not B")
	}
	if app.selected != target.ID {
		t.Errorf("selected = %q, want %q", app.selected, target.ID)
	}
	if tb := app.activeTab(); tb == nil || tb.Req == nil || tb.Req.ID != target.ID {
		t.Error("the opened tab does not hold the clicked request")
	}

	// And back: clicking root A's row while B is active returns to A.
	back := a.Requests[0]
	if err := tt.Click("请求行 " + back.Name); err != nil {
		t.Fatalf("click %q: %v", back.Name, err)
	}
	tt.Frame()
	if app.activeCol != 0 || app.currentCollection() != a {
		t.Fatalf("clicking root A's request left the active root at %d", app.activeCol)
	}
	if app.selected != back.ID {
		t.Errorf("selected = %q, want %q", app.selected, back.ID)
	}
}

// Opening a request of the active root must not save/restore the root UI: that
// would churn tabs and drop the tab just opened.
func TestTreeClickSameRootKeepsTabs(t *testing.T) {
	app, a, _ := twoRoots(t)
	app.setActiveCollection(0)
	tt := ui.NewTester(app.view, 1120, 760)
	tt.Frame()

	first := a.Requests[0]
	second := a.Folders[0].Requests[0]
	for _, r := range []*Request{first, second} {
		if err := tt.Click("请求行 " + r.Name); err != nil {
			t.Fatalf("click %q: %v", r.Name, err)
		}
		tt.Frame()
		if app.activeCol != 0 {
			t.Fatalf("same-root click moved the active root to %d", app.activeCol)
		}
		if app.selected != r.ID {
			t.Errorf("selected = %q, want %q", app.selected, r.ID)
		}
	}
	if app.activeTab() == nil || app.activeTab().Req == nil || app.activeTab().Req.ID != second.ID {
		t.Error("the second click did not leave its tab active")
	}
}

// A document of another root follows the same rule.
func TestTreeDocClickMovesActiveRoot(t *testing.T) {
	app, _, b := twoRoots(t)
	doc := &mdDoc{ID: "B/跨根文档.md", Name: "跨根文档", Path: "B/跨根文档.md", Content: "# 跨根"}
	b.Docs = append(b.Docs, doc)
	app.setActiveCollection(0)
	tt := ui.NewTester(app.view, 1120, 760)
	tt.Frame()

	if err := tt.Click("文档行 " + doc.Name); err != nil {
		t.Fatalf("click doc: %v", err)
	}
	tt.Frame()
	if app.activeCol != 1 {
		t.Fatalf("opening another root's document left the active root at %d", app.activeCol)
	}
	if app.selected != doc.ID {
		t.Errorf("selected = %q, want %q", app.selected, doc.ID)
	}
}
