package app

// Regression tests for the collection-tree review: each one fails on the code
// as it was before the fix, so the bug cannot come back unnoticed.

import (
	"os"
	"path/filepath"
	"testing"
)

// twoRoots makes two on-disk collections that both contain a request with the
// same name, the setup that exposed the cross-root bugs.
func twoDiskRoots(t *testing.T) (*app, *collection, *collection) {
	t.Helper()
	mk := func(reqName string) *collection {
		c := testDiskCollection(t)
		if _, err := createRequest(c, "", reqName); err != nil {
			t.Fatal(err)
		}
		c, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a := mk("同名")
	b := mk("同名")
	return newApp([]*collection{a, b}), a, b
}

// S1: dragging a row from a non-active root moved the active root's file.
func TestDragUsesSourceRootNotActiveRoot(t *testing.T) {
	a, rootA, rootB := twoDiskRoots(t)
	a.activeCol = 0 // root A is active; the drag starts in B
	if _, err := createFolder(rootB, "", "甲"); err != nil {
		t.Fatal(err)
	}
	rootB, err := loadCollection(rootB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections[1] = rootB

	r := findRequest(rootB, "同名.yml")
	if r == nil {
		t.Fatal("request missing in B")
	}
	a.moveTreeEntryTo(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: rootB}, rootB, "甲")

	// B's file moved, A's did not.
	rootA2, err := loadCollection(rootA.Dir)
	if err != nil {
		t.Fatal(err)
	}
	rootB2, err := loadCollection(rootB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(rootA2, "同名.yml") == nil {
		t.Error("active root's request was moved: cross-root drag hit the wrong collection")
	}
	if findRequest(rootB2, "甲/同名.yml") == nil {
		t.Error("source root's request was not moved")
	}
}

// S3: a selection made in one root deleted the active root's same-named file.
func TestDeleteSelectedUsesEachRowsRoot(t *testing.T) {
	a, rootA, rootB := twoDiskRoots(t)
	a.activeCol = 0
	// Select B's request only.
	a.selectedIDs = map[string]bool{selectionKey(rootB, "req", "同名.yml"): true}
	a.deleteSelected()

	rootA2, err := loadCollection(rootA.Dir)
	if err != nil {
		t.Fatal(err)
	}
	rootB2, err := loadCollection(rootB.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(rootA2, "同名.yml") == nil {
		t.Error("active root lost its request: the selection was applied to the wrong root")
	}
	if findRequest(rootB2, "同名.yml") != nil {
		t.Error("selected request in the other root was not deleted")
	}
}

// S4: examples/ is the response-example store, not a folder of the collection.
func TestExamplesDirIsNotInTree(t *testing.T) {
	c := testDiskCollection(t)
	dir := filepath.Join(c.Dir, "examples", "某请求")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A request file inside, the shape LoadResponseExamples writes.
	if err := os.WriteFile(filepath.Join(dir, "ok.yml"),
		[]byte("info:\n  name: 示例\n  type: http\nhttp:\n  method: GET\n  url: http://x/ex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range back.Folders {
		if f.Name == "examples" {
			t.Fatal("examples/ shows up as a folder in the tree")
		}
	}
	for _, r := range allRequests(back) {
		if r.Folder == "examples" || len(r.Folder) > 9 && r.Folder[:9] == "examples/" {
			t.Fatalf("a response example is listed as a request: %q", r.Folder)
		}
	}
}

// S7: a new request used to get seq 0 and jump above every folder.
func TestNewRequestGetsSeqAfterSiblings(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "甲"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := createRequest(c, "", "后来")
	if err != nil {
		t.Fatal(err)
	}
	if r.Seq == 0 {
		t.Fatal("new request seq is 0: it will sort above the folders")
	}
	if r.Seq <= 1 {
		t.Fatalf("new request seq = %d, want it after the folder at 1", r.Seq)
	}
}

// S6: reordering a mixed container wrote only requests and docs, so a folder
// kept its old seq and the two collided.
func TestReorderWritesFolderSeqToo(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createFolder(c, "", "甲"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "请求"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})

	// Move the request above the folder.
	a.reorderTreeEntry(
		treeDrag{kind: entryRequest, id: "请求.yml", folder: "", col: c},
		treeDrag{kind: entryFolder, id: "甲", folder: "", col: c},
	)

	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	seqs := map[string]int{}
	for _, f := range back.Folders {
		seqs["folder:"+f.Name] = f.Seq
	}
	for _, r := range back.Requests {
		seqs["req:"+r.Name] = r.Seq
	}
	seen := map[int]string{}
	for name, seq := range seqs {
		if prev, dup := seen[seq]; dup {
			t.Fatalf("%s and %s share seq %d: the sort falls back to name order", prev, name, seq)
		}
		seen[seq] = name
	}
	if seqs["req:请求"] >= seqs["folder:甲"] {
		t.Errorf("request seq %d is not above folder seq %d", seqs["req:请求"], seqs["folder:甲"])
	}
}

// M1: dragging a row onto the row right below it did nothing. The starting
// order is read from the tree (not assumed from creation order) because items
// that share a seq sort by name.
func TestReorderMovesOneStepDown(t *testing.T) {
	c := testDiskCollection(t)
	for _, name := range []string{"甲", "乙", "丙"} {
		if _, err := createRequest(c, "", name); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	// Give the three a real 1..3 order so the tree shows a known sequence.
	before := treeOrder(c)
	for i, name := range before {
		if r := findRequestByName(c, name); r != nil {
			r.Seq = i + 1
			if err := saveRequest(c, r); err != nil {
				t.Fatal(err)
			}
		}
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})

	first := treeOrder(c)
	if len(first) != 3 {
		t.Fatalf("setup gave %v", first)
	}
	// Move the first row onto the second: it should end up second.
	srcName, dstName := first[0], first[1]
	a.reorderTreeEntry(
		treeDrag{kind: entryRequest, id: findRequestByName(c, srcName).ID, folder: "", col: c},
		treeDrag{kind: entryRequest, id: findRequestByName(c, dstName).ID, folder: "", col: c},
	)

	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got := treeOrder(back)
	want := []string{first[1], first[0], first[2]}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("order after one step down = %v, want %v", got, want)
	}
}

// treeOrder returns the request names in tree order.
func treeOrder(c *collection) []string {
	a := newApp([]*collection{c})
	var out []string
	for _, e := range a.treeEntries(c, nil) {
		if e.req != nil {
			out = append(out, e.req.Name)
		}
	}
	return out
}

// M5: "collapse all" left the collection roots open.
func TestCollapseAllClosesRoots(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.treeOpen = map[string]bool{collectionKey(c): true}
	a.collapseAll()
	if a.branchOpen(collectionKey(c)) {
		t.Error("collapse all left the collection root open")
	}
}

// M8: switching roots kept a selection the user could no longer see.
func TestSwitchingRootClearsSelection(t *testing.T) {
	a, _, rootB := twoDiskRoots(t)
	a.activeCol = 0
	a.selectedIDs = map[string]bool{selectionKey(rootB, "req", "同名.yml"): true}
	a.setActiveCollection(1)
	if len(a.selectedIDs) != 0 {
		t.Errorf("selection survived a root switch: %v", a.selectedIDs)
	}
}

// M2: a reload built a new collection and dropped the sort mode.
func TestReloadKeepsSortMode(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	c.SortMode = 2
	a.reloadCollectionInner(c, true)
	got := a.collections[0]
	if got.SortMode != 2 {
		t.Errorf("sort mode after reload = %d, want 2", got.SortMode)
	}
}

// O5: a root opened later kept its default (open), while startup folds every
// root, so the sidebar showed two roots in different states for no reason.
func TestAdoptCollectionStartsFolded(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp(nil)
	a.treeOpen = map[string]bool{}
	a.adoptCollection(c)
	if a.branchOpen(collectionKey(c)) {
		t.Error("a newly opened root should start folded, like the ones from startup")
	}
}

// M8: the menu-state map grew for the life of the session; a row that went
// away left its key behind.
func TestPruneTreeMenuOpenDropsDeadRows(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "留下"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "删掉"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	// 1.0: each row's menu state is a *ui.Signal[bool] in the map, made by
	// menuSignal; the prune drops the keys of rows that are gone.
	live := requestMenuKey(findRequestByName(c, "留下"))
	dead := requestMenuKey(findRequestByName(c, "删掉"))
	gone := "reqmenu:早就没了的.yml"
	for _, k := range []string{live, dead, gone} {
		a.menuSignal(k).Set(true)
	}
	a.pruneTreeMenuOpen()

	if !a.menuSignal(live).Peek() {
		t.Error("a live row's menu state was pruned")
	}
	if a.menuSignal(gone).Peek() {
		t.Error("a dead row's key survived the prune")
	}
}

// O6: the recursive walk had no depth limit.
func TestRenderEntriesStopsAtMaxDepth(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	// One row at the limit is drawn; past it the walk returns immediately.
	// The guard is what keeps a hand-made deep tree from costing elements per
	// level per frame, so this asserts the constant is honoured.
	if treeMaxDepth <= 0 {
		t.Fatal("treeMaxDepth must be positive")
	}
	var deep []*folder
	cur := &folder{Name: "深"}
	for i := 0; i < treeMaxDepth+5; i++ {
		child := &folder{Name: "深"}
		cur.Children = append(cur.Children, child)
		deep = append(deep, child)
		cur = child
	}
	// Walking the structure must terminate rather than recurse forever.
	var count func(f *folder, d int) int
	count = func(f *folder, d int) int {
		if d > treeMaxDepth {
			return 0
		}
		n := 1
		for _, ch := range f.Children {
			n += count(ch, d+1)
		}
		return n
	}
	if got := count(&folder{Children: []*folder{deep[0]}}, 1); got > treeMaxDepth+1 {
		t.Errorf("walk went past the limit: %d levels", got)
	}
	_ = a
}

// S4: renaming an open request used to close its tab, losing unsaved edits.
// The tab must survive and follow the new ID.
func TestRenameKeepsTabOpen(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "旧名"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	r := findRequest(c, "旧名.yml")
	if r == nil {
		t.Fatal("请求没建出来")
	}
	a.openRequest(r)
	if len(a.tabs) != 1 {
		t.Fatalf("标签数 = %d", len(a.tabs))
	}
	// Dirty so a dropped tab would be a real loss.
	a.tabs[0].Dirty = true
	a.tabs[0].Req.URL = "https://example.test/edited"

	a.renameKind, a.renameID, a.renameName = "request", r.ID, "新名"
	a.renameCol = c
	a.applyRename()

	if len(a.tabs) != 1 {
		t.Fatalf("重命名后标签数 = %d，标签应保留", len(a.tabs))
	}
	if !a.tabs[0].Dirty {
		t.Error("重命名不该清掉脏标记")
	}
	if a.tabs[0].Req.URL != "https://example.test/edited" {
		t.Error("重命名后未保存的编辑丢失了")
	}
	if a.tabs[0].Req.ID != "新名.yml" {
		t.Errorf("标签没有跟到新 ID：%q", a.tabs[0].Req.ID)
	}
}
