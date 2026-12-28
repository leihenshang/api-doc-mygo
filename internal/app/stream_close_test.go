package app

import (
	"context"
	"testing"
)

// Closing tabs cancels whatever is still sending in them: the stream pane
// tells the user that closing the tab ends the connection, and a stream left
// running holds its connection and its streamJobs slot for the session.
func TestClosingTabsCancelsTheirSends(t *testing.T) {
	cases := []struct {
		name string
		run  func(a *app)
		want [3]bool // canceled for tabs 1, 2, 3
	}{
		{"close tab", func(a *app) { a.closeTab(0) }, [3]bool{true, false, false}},
		{"close all tabs", func(a *app) { a.closeAllTabs() }, [3]bool{true, true, true}},
		{"close other tabs", func(a *app) { a.closeOtherTabs(2) }, [3]bool{true, true, false}},
		{"close tabs before", func(a *app) { a.closeTabsBefore(2) }, [3]bool{true, true, false}},
		{"close tabs after", func(a *app) { a.closeTabsAfter(0) }, [3]bool{false, true, true}},
		{"drop tabs", func(a *app) { a.dropTabs(func(tb *tab) bool { return tb.Seq == 2 }) }, [3]bool{true, false, true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			var ctxs [3]context.Context
			var cancels [3]context.CancelFunc
			for i := 0; i < 3; i++ {
				ctxs[i], cancels[i] = context.WithCancel(context.Background())
				a.tabs = append(a.tabs, &tab{Seq: i + 1, sendCancel: cancels[i]})
			}
			a.active = 1
			tc.run(a)
			for i := 0; i < 3; i++ {
				if got := ctxs[i].Err() != nil; got != tc.want[i] {
					t.Errorf("tab %d canceled = %v, want %v", i+1, got, tc.want[i])
				}
				cancels[i]()
			}
		})
	}
}
