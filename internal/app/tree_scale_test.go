package app

// 集合树大树用例：数百个请求/分组时树只创建视口内的行（原生 ui.TreeBase 虚拟化），
// 展开/折叠与过滤重建都不会把整棵一次建完。

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// largeTreeApp builds an in-memory collection with 400 root requests and a
// folder holding another 400, more than a 760-high window can show at once.
func largeTreeApp(t *testing.T) *app {
	t.Helper()
	c := &collection{Name: "大树"}
	f := &folder{Name: "分组"}
	c.Folders = []*folder{f}
	for i := 0; i < 400; i++ {
		c.Requests = append(c.Requests, &Request{
			ID: fmt.Sprintf("r%03d.yml", i), Name: fmt.Sprintf("请求%03d", i),
			Method: "GET", URL: "https://example.test/root",
		})
		f.Requests = append(f.Requests, &Request{
			ID: fmt.Sprintf("f%03d.yml", i), Name: fmt.Sprintf("组内%03d", i),
			Method: "GET", URL: "https://example.test/folder",
		})
	}
	return newApp([]*collection{c})
}

// treeRequestRows counts the request rows the accessibility tree exposes.
func treeRequestRows(tt *ui.Tester) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if strings.HasPrefix(ai.Name, "请求行 ") {
			n++
		}
	}
	return n
}

// visibleRowBound is the most nodes a virtualized list should create for the
// rows it shows: a small constant per visible row plus slack, far below the
// one-node-per-row cost of building the whole tree (800 requests would be
// thousands of nodes).
func visibleRowBound(visible int) int { return 40*visible + 200 }

func TestTreeVirtualizesLargeCollection(t *testing.T) {
	a := largeTreeApp(t)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if got := treeRequestRows(tt); got != 0 {
		t.Fatalf("collapsed tree exposes %d request rows, want 0", got)
	}

	// Expanding the collection shows only the viewport's rows: far fewer than
	// the 400 it holds, and the nodes made stay bounded by what shows.
	before := tt.Stats().Made
	a.setBranchOpen(collectionKey(a.collections[0]), true)
	tt.Frame()
	rootRows := treeRequestRows(tt)
	if rootRows == 0 || rootRows > 60 {
		t.Fatalf("expanded tree exposes %d request rows, want the viewport's few (≤60)", rootRows)
	}
	if made := tt.Stats().Made - before; made > visibleRowBound(rootRows) {
		t.Errorf("expanding 400 requests made %d nodes for %d visible rows (bound %d)", made, rootRows, visibleRowBound(rootRows))
	}

	// Expanding the folder swaps which rows are in view; it too stays bounded.
	before = tt.Stats().Made
	a.setBranchOpen(folderKey(a.collections[0], a.collections[0].Folders[0]), true)
	tt.Frame()
	folderRows := treeRequestRows(tt)
	if folderRows == 0 || folderRows > 60 {
		t.Fatalf("tree with the folder open exposes %d request rows, want the viewport's few (≤60)", folderRows)
	}
	if made := tt.Stats().Made - before; made > visibleRowBound(folderRows) {
		t.Errorf("expanding the folder made %d nodes for %d visible rows (bound %d)", made, folderRows, visibleRowBound(folderRows))
	}

	// Collapsing back and opening again rebuilds only the rows that show, not
	// the whole collection: the same bound holds.
	a.setBranchOpen(collectionKey(a.collections[0]), false)
	tt.Frame()
	if got := treeRequestRows(tt); got != 0 {
		t.Fatalf("collapsed tree still exposes %d request rows", got)
	}
	before = tt.Stats().Made
	a.setBranchOpen(collectionKey(a.collections[0]), true)
	tt.Frame()
	again := treeRequestRows(tt)
	if again == 0 || again > 60 {
		t.Fatalf("re-expanded tree exposes %d request rows, want the viewport's few", again)
	}
	if made := tt.Stats().Made - before; made > visibleRowBound(again) {
		t.Errorf("re-expanding made %d nodes for %d visible rows (bound %d)", made, again, visibleRowBound(again))
	}

	// A filter rebuild (the tree body follows the filter's signal) draws the
	// matching rows only, and the nodes stay bounded too.
	before = tt.Stats().Made
	a.setFilter("组内")
	tt.Frame()
	filtered := treeRequestRows(tt)
	if filtered == 0 || filtered > 60 {
		t.Fatalf("filtered tree exposes %d request rows, want the viewport's few", filtered)
	}
	if made := tt.Stats().Made - before; made > visibleRowBound(filtered)+400 {
		t.Errorf("rebuilding for a filter made %d nodes for %d visible rows", made, filtered)
	}
}
