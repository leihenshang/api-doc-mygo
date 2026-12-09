package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// openRows returns a request and a document of a disk collection, both visible
// in the tree, so a tab switch can be checked against two different rows.
func openRows(t *testing.T) (*app, *Request) {
	t.Helper()
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "分组"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "分组", "第一条"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "分组", "第二条"); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.setActiveCollection(0)
	a.setBranchOpen(collectionKey(c), true)
	a.setBranchOpen(folderKey(c, findFolder(c, "分组")), true)
	return a, findRequest(c, "分组/第一条.yml")
}

// Switching tabs in the strip must move the tree highlight. The selected ID is
// the tree's only highlight source, so it has to follow the active tab.
func TestTreeSelectionFollowsTabSwitch(t *testing.T) {
	a, first := openRows(t)
	second := findRequest(a.collections[0], "分组/第二条.yml")
	if first == nil || second == nil {
		t.Fatal("requests missing")
	}

	a.openRequest(first)
	if a.selected != first.ID {
		t.Fatalf("after opening first: selected = %q, want %q", a.selected, first.ID)
	}
	a.openRequest(second)
	if a.selected != second.ID {
		t.Fatalf("after opening second: selected = %q, want %q", a.selected, second.ID)
	}

	// Switch back through the tab strip (not through the tree), by index.
	for i, tb := range a.tabs {
		if tb.Req != nil && tb.Req.ID == first.ID {
			a.activateTab(i)
			break
		}
	}
	if a.selected != first.ID {
		t.Fatalf("activating the first tab left selected = %q, want %q", a.selected, first.ID)
	}
	if tb := a.activeTab(); tb == nil || tb.Req == nil || tb.Req.ID != first.ID {
		t.Fatal("activateTab did not make the first request active")
	}
}

// The overview tab belongs to the collection it shows: switching to it lights
// that root, and switching away to a request or document hands the selection
// over to that row, so only one thing is ever lit.
func TestCollectionHighlightFollowsOverviewTab(t *testing.T) {
	a, _ := openRows(t)
	col := a.collections[0]
	overviewIdx := overviewTabIndex(a, true)

	// Step 1: click the collection -> its overview opens and the root is lit.
	a.activateTab(overviewIdx)
	if !a.overview {
		t.Fatal("activateTab did not set the overview flag")
	}
	if !a.collectionSelected(col) {
		t.Fatal("root should be lit while its own overview tab is active")
	}
	if a.selected != overviewSelection(col) {
		t.Errorf("selected = %q, want the overview token for this root", a.selected)
	}

	// Step 2: open a request -> the selection moves to the request row, and the
	// collection row goes dark. Both must never be lit at once.
	r := findRequest(col, "分组/第一条.yml")
	a.openRequest(r)
	if a.selected != r.ID {
		t.Fatalf("selected = %q, want the request %q", a.selected, r.ID)
	}
	if a.collectionSelected(col) {
		t.Error("the collection stayed selected while a request of it is selected")
	}

	// Step 3: back to the overview -> the root is lit again, the request is not.
	a.activateTab(overviewIdx)
	if !a.collectionSelected(col) {
		t.Fatal("returning to the overview did not reselect the collection")
	}
	if a.selected == r.ID {
		t.Error("the request stayed selected after switching to the overview")
	}

	// A second root must not be lit by the first root's overview.
	other := &collection{Name: "别的集合"}
	if a.collectionSelected(other) {
		t.Error("an unrelated collection was lit by another root's overview")
	}
}

// overviewTabIndex returns the index of the (single) overview tab, opening one
// first when asked and none exists.
func overviewTabIndex(a *app, openIfMissing bool) int {
	for i, tb := range a.tabs {
		if tb.isOverview() {
			return i
		}
	}
	if !openIfMissing {
		return -1
	}
	a.openOverview()
	for i, tb := range a.tabs {
		if tb.isOverview() {
			return i
		}
	}
	return -1
}

// Clicking the collection row opens its overview and selects the root — the
// same "click a row, its content opens and the row lights up" rule requests and
// documents already follow.
func TestCollectionRowClickOpensOverviewAndSelects(t *testing.T) {
	a, _ := openRows(t)
	col := a.collections[0]
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if err := tt.Click("集合行 " + col.Name); err != nil {
		t.Fatalf("click collection row: %v", err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("clicking the collection row did not open its overview")
	}
	if !a.collectionSelected(col) {
		t.Fatal("clicking the collection row did not select the collection")
	}
	if a.activeTab() == nil || !a.activeTab().isOverview() {
		t.Error("the active tab is not the overview")
	}
}

// Nothing in the tree carries a hover tooltip for its name any more: the row
// label is the name, and repeating it on hover was noise.
func TestTreeRowsHaveNoNameTooltip(t *testing.T) {
	a, _ := openRows(t)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	names := []string{a.collections[0].Name, "分组", "第一条"}
	for _, ai := range tt.AccessAll() {
		if ai.Description == "" {
			continue
		}
		for _, n := range names {
			if ai.Description == n {
				t.Errorf("tree node %q still shows a name tooltip: %q", ai.Name, ai.Description)
			}
		}
	}
}

// Exactly one row is lit at any time across the whole tree: a collection, a
// request, or a document — never a collection plus something inside it.
func TestTreeHasAtMostOneSelection(t *testing.T) {
	a, _ := openRows(t)
	col := a.collections[0]
	doc := &mdDoc{ID: "分组/说明.md", Name: "说明", Path: "分组/说明.md", Content: "# 说明"}
	col.Docs = append(col.Docs, doc)

	lit := func() int {
		n := 0
		for _, c := range a.collections {
			if a.collectionSelected(c) {
				n++
			}
		}
		// Every request and document row is lit purely by ID equality, so the
		// count of matches is the count of lit rows.
		for _, c := range a.collections {
			for _, r := range allRequests(c) {
				if r.ID != "" && r.ID == a.selected {
					n++
				}
			}
			for _, d := range allDocs(c) {
				if d.ID != "" && d.ID == a.selected {
					n++
				}
			}
		}
		return n
	}

	check := func(step string) {
		t.Helper()
		if got := lit(); got != 1 {
			t.Fatalf("%s: %d rows are selected, want exactly 1 (selected=%q overview=%v)", step, got, a.selected, a.overview)
		}
	}

	a.activateTab(overviewTabIndex(a, true))
	check("overview tab active")

	a.openRequest(findRequest(col, "分组/第一条.yml"))
	check("request opened")

	a.openDoc(doc)
	check("document opened")

	a.activateTab(overviewTabIndex(a, false))
	check("back to the overview")
}
