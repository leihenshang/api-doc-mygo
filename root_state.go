package main

// rootUIState is the part of the tree UI that is not stored on collection:
// the filter and selected row. Sort mode lives on collection; collapsed
// branches are keyed by root in treeOpen.
type rootUIState struct {
	Filter   string
	Selected string
}

func (a *app) saveRootUI() {
	if a.activeCol < 0 || a.activeCol >= len(a.collections) {
		return
	}
	col := a.collections[a.activeCol]
	if a.rootUI == nil {
		a.rootUI = map[string]rootUIState{}
	}
	a.rootUI[collectionKey(col)] = rootUIState{Filter: a.filter, Selected: a.selected}
}

func (a *app) restoreRootUI() {
	if a.activeCol < 0 || a.activeCol >= len(a.collections) {
		a.filter, a.selected = "", ""
		return
	}
	st := a.rootUI[collectionKey(a.collections[a.activeCol])]
	a.filter, a.selected = st.Filter, st.Selected
}
