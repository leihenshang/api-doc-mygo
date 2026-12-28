package app

// 页签的关闭：单关确认、批量关闭的未保存提示、拖拽重排、复制新建与
// 关闭其他/左侧/右侧/全部。页签的打开与激活在 app_tabs.go。

import (
	"fmt"
)

func (a *app) tabDirty(tb *tab) bool {
	return tb != nil && (tb.Dirty || (tb.Md != nil && tb.Md.dirty))
}

func (a *app) requestCloseTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	tb := a.tabs[i]
	if !a.tabDirty(tb) {
		a.closeTab(i)
		return
	}
	seq := tb.Seq
	a.confirmTitle = T("关闭未保存标签")
	a.confirmText = "「" + tb.title() + T("」有未保存修改，关闭后会丢弃。")
	a.confirmOK = T("关闭标签")
	a.confirmRun = func() {
		for j, t := range a.tabs {
			if t.Seq == seq {
				a.closeTab(j)
				return
			}
		}
	}
	a.confirmSaveCloseRun = func() { a.saveAndCloseTab(seq) }
	a.confirmOpen.Set(true)
}

// confirmBatchClose asks before dropping unsaved edits, counting only the tabs
// the action will actually close.
//
// It used to count every dirty tab in the window, which got it wrong in both
// directions: closing the tabs to the left of a dirty one still prompted, and
// "close others" prompted when the tab being kept was the dirty one. A warning
// that fires when nothing is at risk teaches people to click through it, and
// then the one time it matters is ignored too.
func (a *app) confirmBatchClose(label string, willClose func(int) bool, run func()) {
	dirty := 0
	for i, tb := range a.tabs {
		if willClose(i) && a.tabDirty(tb) {
			dirty++
		}
	}
	if dirty == 0 {
		run()
		return
	}
	a.confirmTitle = label
	a.confirmText = fmt.Sprintf(T("有 %d 个标签未保存，继续会丢弃这些修改。"), dirty)
	a.confirmOK = label
	a.confirmRun = run
	a.confirmOpen.Set(true)
}

func (a *app) tabDisplayTitle(tb *tab, index int) string {
	title := tb.title()
	if title == "" {
		return title
	}
	n, total := 0, 0
	for i, other := range a.tabs {
		if other.title() != title {
			continue
		}
		total++
		if i <= index {
			n++
		}
	}
	if total > 1 {
		return fmt.Sprintf("%s ·%d", title, n)
	}
	return title
}

// moveTab moves the tab with fromSeq before the one with toSeq, keeping the
// active tab active.
func (a *app) moveTab(fromSeq, toSeq int) {
	// Reordering changes the strip alone: the active tab stays the same, so
	// the tree's highlight and the work area do not change.
	defer a.bumpTabBar()
	if fromSeq == toSeq || len(a.tabs) < 2 {
		return
	}
	from, to := -1, -1
	for i, tb := range a.tabs {
		if tb.Seq == fromSeq {
			from = i
		}
		if tb.Seq == toSeq {
			to = i
		}
	}
	if from < 0 || to < 0 || from == to {
		return
	}
	active := a.activeTab()
	moved := a.tabs[from]
	a.tabs = append(a.tabs[:from], a.tabs[from+1:]...)
	// Splice at the target's original index: dragging right lands after it,
	// dragging left lands before it, as the desktop client's HTML5 DnD does.
	a.tabs = append(a.tabs, nil)
	copy(a.tabs[to+1:], a.tabs[to:])
	a.tabs[to] = moved
	for i, tb := range a.tabs {
		if tb == active {
			a.active = i
			break
		}
	}
	a.tabScrollSeq = moved.Seq
}

func (a *app) duplicateTab(i int) {
	// A duplicate adds and activates a tab: the strip and the work area
	// change; the tree's selection does not.
	defer func() {
		a.bumpTabBar()
		a.bumpWorkspace()
	}()
	if i < 0 || i >= len(a.tabs) || a.tabs[i].Req == nil {
		return
	}
	a.seq++
	src := a.tabs[i]
	r := src.Req.Clone()
	r.ID = ""
	r.Name = src.Req.Name + " 副本"
	// The copy has no ID, so it is an unsaved draft like a new scratch request.
	// Without Dirty, closing the window or "close all" discarded it without the
	// unsaved-changes prompt.
	nb := &tab{Req: r, Dirty: true, Section: src.Section, Seq: a.seq, splitSet: true, splitVertical: src.splitVertical}
	if p := src.panePercentValue(); p > 0 {
		nb.setPanePercent(p)
	}
	if v := src.paneVerticalValue(); v > 0 {
		nb.setPaneVertical(v)
	}
	a.tabs = append(a.tabs, nb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.setStatus(T("已复制新建 ")+r.Name, false)
}

// closeTabsExcept keeps the tabs the predicate accepts and fixes the active
// index so the tab the user was looking at stays current whenever it survives.
//
// The three close-others/before/after cases were three copies of the same
// slice surgery, and closeTabsBefore was the copy that got the active index
// wrong: it always activated index 0, so cleaning up the tabs to the left moved
// the user off the request they were editing even though it was not closed.
func (a *app) closeTabsExcept(keep func(i int) bool) {
	defer a.uiBump()
	if len(a.tabs) == 0 {
		return
	}
	var activeTab *tab
	if a.active >= 0 && a.active < len(a.tabs) {
		activeTab = a.tabs[a.active]
	}
	out := make([]*tab, 0, len(a.tabs))
	for i, tb := range a.tabs {
		if keep(i) {
			out = append(out, tb)
			continue
		}
		tb.cancelSend()
	}
	if len(out) == 0 {
		return
	}
	a.tabs = out
	// Keep the current tab selected when it survived; otherwise fall back to
	// the nearest one that did, clamped into range.
	a.active = -1
	if activeTab != nil {
		for i, tb := range a.tabs {
			if tb == activeTab {
				a.active = i
				break
			}
		}
	}
	if a.active < 0 {
		a.active = 0
	}
	a.activateTab(a.active)
}

func (a *app) closeOtherTabs(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.closeTabsExcept(func(x int) bool { return x == i })
}

func (a *app) closeTabsBefore(i int) {
	if i <= 0 || i >= len(a.tabs) {
		return
	}
	a.closeTabsExcept(func(x int) bool { return x >= i })
}

func (a *app) closeTabsAfter(i int) {
	if i < 0 || i >= len(a.tabs)-1 {
		return
	}
	a.closeTabsExcept(func(x int) bool { return x <= i })
}

func (a *app) closeAllTabs() {
	defer a.uiBump()
	for _, tb := range a.tabs {
		tb.cancelSend()
	}
	a.tabs = nil
	a.active = -1
	a.overview = false
	a.selected = ""
	a.selectedIDs = nil
	a.tabScrollSeq = 0
}
