package app

// rootUIState is everything the shell keeps per collection root: the tree
// filter/selection and the open tabs, including which tab was active. Sort
// mode lives on collection; collapsed branches are keyed by root in treeOpen.
type rootUIState struct {
	Filter   string
	Selected string
	Tabs     []*tab
	Active   int
	Overview bool
}

func (a *app) saveRootUI() {
	if a.activeCol < 0 || a.activeCol >= len(a.collections) {
		return
	}
	col := a.collections[a.activeCol]
	if a.rootUI == nil {
		a.rootUI = map[string]rootUIState{}
	}
	a.rootUI[collectionKey(col)] = rootUIState{
		Filter: a.filter, Selected: a.selected,
		Tabs: a.tabs, Active: a.active, Overview: a.overview,
	}
}

func (a *app) restoreRootUI() {
	if a.activeCol < 0 || a.activeCol >= len(a.collections) {
		a.filter, a.selected = "", ""
		a.tabs, a.active, a.overview = nil, -1, false
		return
	}
	st := a.rootUI[collectionKey(a.collections[a.activeCol])]
	a.filter, a.selected = st.Filter, st.Selected
	a.tabs, a.active, a.overview = st.Tabs, st.Active, st.Overview
	if len(a.tabs) == 0 {
		// The overview is a normal tab now: a root with no saved tabs opens
		// with one, so the aggregate view still has a place in the strip.
		a.active = -1
		a.overview = false
		a.openOverview()
	} else if a.active < 0 || a.active >= len(a.tabs) {
		a.active = 0
		a.overview = a.tabs[0].isOverview()
	} else {
		a.overview = a.tabs[a.active].isOverview()
	}
	a.tabScrollSeq = 0
}
