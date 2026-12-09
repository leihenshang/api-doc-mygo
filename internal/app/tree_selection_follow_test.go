package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// treeSelectionApp opens every branch and returns the collection plus two
// requests that are visible in the tree at once.
func treeSelectionApp(t *testing.T) (*app, *collection, []*Request) {
	t.Helper()
	a := testApp()
	col := a.collections[0]
	a.setBranchOpen(collectionKey(col), true)
	reqs := append([]*Request{}, col.Requests...)
	for _, f := range col.Folders {
		a.setBranchOpen(folderKey(col, f), true)
		reqs = append(reqs, f.Requests...)
	}
	if len(reqs) < 2 {
		t.Fatalf("demo collection needs two requests, has %d", len(reqs))
	}
	return a, col, reqs
}

// Clicking a request already open in a tab used to leave the highlight on the
// previous row: openRequest returned on the "tab exists" path without touching
// a.selected, so the tree showed the row picked before last. Switching between
// requests must always move the highlight to the one just clicked.
func TestTreeSelectionFollowsRequestSwitch(t *testing.T) {
	a, _, reqs := treeSelectionApp(t)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	for i, r := range reqs[:3] {
		if err := tt.Click("请求行 " + r.Name); err != nil {
			t.Fatalf("click %q: %v", r.Name, err)
		}
		tt.Frame()
		if a.selected != r.ID {
			t.Fatalf("click %d (%s): selected = %q, want %q", i, r.Name, a.selected, r.ID)
		}
		if tb := a.activeTab(); tb == nil || tb.Req == nil || tb.Req.ID != r.ID {
			t.Fatalf("click %d (%s): active tab is not that request", i, r.Name)
		}
	}

	// Going back to the first is the exact case that broke: its tab was already
	// open, so it took the reuse path.
	first := reqs[0]
	if err := tt.Click("请求行 " + first.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selected != first.ID {
		t.Fatalf("re-clicking an open request left selected = %q, want %q", a.selected, first.ID)
	}
	if tb := a.activeTab(); tb == nil || tb.Req == nil || tb.Req.ID != first.ID {
		t.Fatal("re-clicking an open request did not activate its tab")
	}
	if a.overview {
		t.Error("overview flag stayed on after opening a request")
	}
}

// Only one row is highlighted: the previously selected one loses its tint.
func TestTreeSelectionHasSingleHighlight(t *testing.T) {
	a, _, reqs := treeSelectionApp(t)
	tt := ui.NewTester(a.view, 1120, 760)

	if err := tt.Click("请求行 " + reqs[0].Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	firstSelected := a.selected

	if err := tt.Click("请求行 " + reqs[1].Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selected == firstSelected {
		t.Fatalf("selection did not move: still %q", firstSelected)
	}
	// The selection lives in one string, so a stale highlight cannot linger;
	// assert it anyway so a future multi-select refactor keeps the invariant.
	if len(a.selectedIDs) != 0 {
		t.Errorf("clicking without modifiers left a multi-selection: %v", a.selectedIDs)
	}
}

// The same stale-highlight bug existed for documents: openDoc returned early
// when the document already had a tab.
func TestTreeSelectionFollowsDocSwitch(t *testing.T) {
	a, col, _ := treeSelectionApp(t)
	doc := &mdDoc{ID: "选择态测试.md", Name: "选择态测试", Path: "选择态测试.md", Content: "# 选择态"}
	col.Docs = append(col.Docs, doc)

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if err := tt.Click("文档行 " + doc.Name); err != nil {
		t.Fatalf("click doc: %v", err)
	}
	tt.Frame()
	if a.selected != doc.ID {
		t.Fatalf("doc click: selected = %q, want %q", a.selected, doc.ID)
	}

	// Switch to a request, then back to the same document: it must reclaim the
	// highlight through the reuse path.
	a.openRequest(col.Requests[0])
	tt.Frame()
	a.openDoc(doc)
	tt.Frame()
	if a.selected != doc.ID {
		t.Fatalf("reopening an open doc left selected = %q, want %q", a.selected, doc.ID)
	}
	if a.overview {
		t.Error("overview flag stayed on after opening a document")
	}
}
