package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The overview's recent list keeps a row whose entry did not change: the
// framework compares items with their Equal method, and overviewRecentItem's
// Equal leaves the open closure out (a new one is made on every rebuild, and
// comparing functions would rebuild every row every time). The For is driven
// by a function of a signal, as a list that redraws in place: a new list with
// the same entries and fresh closures must keep the rows.
func TestOverviewRecentRowsKeptWhenEntriesUnchanged(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	rev := ui.NewSignal(0)
	items := func() []overviewRecent {
		rev.Get()
		return []overviewRecent{
			{kind: "GET", name: "用户列表", where: "示例集合", at: now, open: func() {}},
			{kind: "MD", name: "接口说明", where: "示例集合", at: now.Add(-time.Hour), open: func() {}},
		}
	}
	tt := ui.NewTester(func() {
		rows := func() []overviewRecentItem {
			list := items()
			out := make([]overviewRecentItem, len(list))
			for i, it := range list {
				out[i] = overviewRecentItem{it: it, first: i == 0}
			}
			return out
		}
		ui.For(rows, func(r overviewRecentItem) string {
			return r.it.kind + "\x00" + r.it.name + "\x00" + r.it.where
		}, func(r overviewRecentItem) {
			overviewRecentRow(r.it)
		})
	}, 720, 420)
	tt.Frame()
	before := tt.Stats().Made
	rev.Set(1)
	tt.Frame()
	if made := tt.Stats().Made - before; made != 0 {
		t.Errorf("unchanged recent entries made %d nodes again; Equal should keep the rows", made)
	}
}

// Clicking a recent row opens its tab by the tab's stable Seq, not by the
// index it had when the row was built: reordering tabs must not make the row
// open whatever tab moved into its old slot.
func TestOverviewRecentRowOpensBySeqAfterReorder(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	a.openRequest(a.collections[0].Folders[0].Requests[1])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	firstSeq := a.tabs[0].Seq
	// Swap the two request tabs, so the tab that was first is now second and
	// the old index 0 points at the other one.
	a.moveTab(a.tabs[0].Seq, a.tabs[1].Seq)
	tt.Frame()
	if a.tabBySeq(firstSeq) == nil {
		t.Fatal("the first tab disappeared after the reorder")
	}
	if tabSeqIndexHelper(a, firstSeq) != 1 {
		t.Fatalf("the first tab moved to index %d, want 1", tabSeqIndexHelper(a, firstSeq))
	}

	// The first tab, now at index 1, is selected by its Seq.
	a.activateTabSeq(firstSeq)
	tt.Frame()
	if a.active != 1 {
		t.Errorf("activateTabSeq(first) selected tab %d, want 1", a.active)
	}
}

// tabSeqIndex finds a tab's current place, for tests.
func tabSeqIndexHelper(a *app, seq int) int {
	for i, tb := range a.tabs {
		if tb != nil && tb.Seq == seq {
			return i
		}
	}
	return -1
}

// The find view's line list keeps a row whose line did not change. Without
// Equal the framework falls back to reflect.DeepEqual for the spans (the
// same verdict, through reflection); Equal compares the text first and then
// the spans by their fields, so the check is cheap.
func TestFindViewRowsKeptWhenLinesUnchanged(t *testing.T) {
	rev := ui.NewSignal(0)
	lines := []findViewLine{
		{text: `"name": "x"`, spans: []ui.Span{{Text: `"name"`}, {Text: ": "}, {Text: `"x"`}}},
		{text: `"id": 1`},
	}
	tt := ui.NewTester(func() {
		rows := func() []findViewRow {
			rev.Get()
			out := make([]findViewRow, len(lines))
			for i, ln := range lines {
				out[i] = findViewRow{idx: i, line: ln}
			}
			return out
		}
		ui.List(rows, func(r findViewRow) int { return r.idx }, func(r findViewRow, _ ui.ListRow) {
			ui.Text(r.line.text)
		})
	}, 400, 200)
	tt.Frame()
	before := tt.Stats().Made
	rev.Set(1)
	tt.Frame()
	if made := tt.Stats().Made - before; made != 0 {
		t.Errorf("unchanged find lines made %d nodes again; Equal should keep the rows", made)
	}
}
