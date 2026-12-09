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
// that root, and switching away to a request of another root unlights it.
func TestCollectionHighlightFollowsOverviewTab(t *testing.T) {
	a, _ := openRows(t)
	col := a.collections[0]

	// A request row is selected: the root is lit through its row.
	r := findRequest(col, "分组/第一条.yml")
	a.openRequest(r)
	if !a.collectionSelected(col) {
		t.Fatal("root should be lit while one of its requests is selected")
	}

	// Switch to the overview tab: still this root, so still lit.
	var overviewIdx = -1
	for i, tb := range a.tabs {
		if tb.isOverview() {
			overviewIdx = i
			break
		}
	}
	if overviewIdx < 0 {
		a.openOverview()
		for i, tb := range a.tabs {
			if tb.isOverview() {
				overviewIdx = i
			}
		}
	}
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

	// A second root's overview must not light the first one.
	other := &collection{Name: "别的集合"}
	if a.collectionSelected(other) {
		t.Error("an unrelated collection was lit by another root's overview")
	}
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
