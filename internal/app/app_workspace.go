package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) workspace() {
	c := ui.Current()
	_ = c
	if len(a.collections) == 0 {
		a.welcomePane()
		return
	}
	if a.share != nil && (a.share.Sel != nil || a.share.SelD != nil) {
		a.sharePane()
		return
	}
	tb := a.activeTab()
	// The overview is a normal tab now; dispatch on the active tab itself so a
	// stale a.overview flag cannot route a nil-Req tab into requestPane.
	if tb != nil && tb.isOverview() {
		a.overviewPane()
		return
	}
	if tb == nil {
		if a.overview {
			a.overviewPane()
			return
		}
		emptyState(T("还没有打开的内容"), T("从左侧集合树点一条请求或文档，或点「新建请求 / 新建文档」。"))
		return
	}
	if tb.Scope != nil {
		a.scopeSettingsPane(tb.Scope)
		return
	}
	if tb.Conflict != nil {
		a.conflictView(tb.Conflict)
		return
	}
	// Tabs off screen give up their derived response views: tokens, spans and
	// the JSON tree rebuild from the body on the next visit, and holding a
	// parsed copy of every large response is what costs hundreds of megabytes.
	a.trimInactiveResponseCaches(tb)
	if tb.isDoc() {
		// Document tabs use the embedded MD editor across the whole workspace.
		// docEditor wires the callbacks, so a tab rebuilt here (its editor was
		// never built because the collection had not loaded) behaves the same as
		// one opened normally.
		if tb.Md == nil {
			tb.Md = a.docEditor(tb.Doc.Content)
			if col := a.currentCollection(); col != nil {
				tb.Md.setImageLoader(docImageLoader(col, tb.Doc.Path))
			}
		}
		a.docTabBody(tb)
		return
	}
	// Each request tab remembers its own direction and ratio. The toolbar
	// toggles both the current tab and the default for newly opened tabs.
	sz := c.Size().Peek()
	width, _ := sz.Width, sz.Height
	narrow := width > 0 && width < appNarrowWidth
	// A narrow window stacks the panes; padding and gaps shrink so the segment
	// row, which takes two lines there, does not clip a short pane.
	pad, gap := float32(12), float32(10)
	if narrow {
		pad, gap = 8, 6
	}
	if isHTTPRequest(tb) {
		a.httpWorkspace(tb, pad, gap, narrow)
		return
	}
	pct := tb.panePercent
	if !tb.splitSet || pct <= 0 {
		pct = a.panePercent
	}
	verticalPct := tb.paneVertical
	if verticalPct <= 0 {
		verticalPct = a.paneVertical
	}
	request := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0), style.Padding(pad, 14), style.Gap(gap)).Children(func() {
			a.requestPane(tb)
		})
	}
	response := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0), style.Padding(12, 14)).Children(func() {
			a.responsePane(tb)
		})
	}
	if tb.splitVertical || narrow {
		v := tb.paneVertical
		if v <= 0 {
			v = verticalPct
		}
		// Stacked panes start at 45/55 rather than an even split: at 520 DIP tall
		// the response body was left about one table row. A value the user moved
		// away from the 50 default is left alone.
		if narrow && v == 50 {
			v = 45
		}
		tb.paneVertical = v
		ui.SplitVerticalPercent(splitSignal(&tb.paneVertical), request, response).
			Limits(ui.SplitLimits{FirstMin: 120, SecondMin: 160}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
		return
	}
	tb.panePercent = pct
	ui.SplitPercent(splitSignal(&tb.panePercent), request, response).
		Limits(ui.SplitLimits{FirstMin: 260, SecondMin: 240}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
}

// httpWorkspace keeps the HTTP request's title, URL, variables and section
// tabs full width, then splits only the section content against the response.
// In the side-by-side layout the response therefore starts below the tabs
// instead of occupying a full-height right column beside the URL row.
func (a *app) httpWorkspace(tb *tab, pad, gap float32, narrow bool) {
	pct := tb.panePercent
	if !tb.splitSet || pct <= 0 {
		pct = a.panePercent
	}
	if pct <= 0 {
		pct = 54
	}
	v := tb.paneVertical
	if v <= 0 {
		v = a.paneVertical
	}
	request := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0), style.Padding(8, 14)).Children(func() {
			a.httpRequestSection(tb)
		})
	}
	response := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0), style.Padding(12, 14)).Children(func() {
			a.responsePane(tb)
		})
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Padding(pad, 14, 8, 14), style.Gap(gap)).Children(func() {
			a.httpRequestHead(tb)
		})
		if tb.splitVertical || narrow {
			if narrow && v == 50 {
				v = 45
			}
			tb.paneVertical = v
			ui.SplitVerticalPercent(splitSignal(&tb.paneVertical), request, response).
				Limits(ui.SplitLimits{FirstMin: 100, SecondMin: 120}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
			return
		}
		tb.panePercent = pct
		ui.SplitPercent(splitSignal(&tb.panePercent), request, response).
			Limits(ui.SplitLimits{FirstMin: 260, SecondMin: 240}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
	})
}

// applySplitSettings applies the persisted left/right preference to the
// global default and every open request tab.
func (a *app) applySplitSettings() {
	w := a.prefs.SidebarWidth
	if w < appSidebarMin || w > appSidebarMax {
		w = appSidebarWidth
	}
	a.sidebarWidth = w
	a.prefs.SidebarWidth = w
	a.splitVertical = !a.prefs.SplitSideBySide
	for _, tb := range a.tabs {
		if tb != nil {
			tb.splitSet = true
			tb.splitVertical = a.splitVertical
		}
	}
}

func (a *app) toggleSplit() {
	a.splitVertical = !a.splitVertical
	if tb := a.activeTab(); tb != nil {
		tb.splitSet = true
		tb.splitVertical = a.splitVertical
		if tb.splitVertical && tb.paneVertical <= 0 {
			tb.paneVertical = a.paneVertical
		}
	}
	a.prefs.SplitSideBySide = !a.splitVertical
	a.saveSettings()
	// The workspace is built once: the new direction of the two panes is what
	// it draws next, so it is told to build again.
	a.uiBump()
}

func (a *app) syncMockRoutes() {
	if a.mock != nil {
		a.mock.setRoutes(mockRoutesFromCollections(a.mockEnabledCollections()))
	}
}

func mockRootKey(c *collection) string {
	if c == nil {
		return ""
	}
	if c.Dir != "" {
		return c.Dir
	}
	return "builtin:" + c.Name
}

func (a *app) mockRootEnabled(c *collection) bool {
	if c == nil {
		return false
	}
	if v, ok := a.mockRoots[mockRootKey(c)]; ok {
		return v
	}
	return true
}

// syncRootEnabled reports whether this collection takes part in sync. Default
// is enabled: a bound directory syncs unless the user turned it off in the
// bottom-bar overview.
func (a *app) syncRootEnabled(c *collection) bool {
	if c == nil {
		return false
	}
	if v, ok := a.syncRoots[mockRootKey(c)]; ok {
		return v
	}
	return c.Dir != "" // 内置示例没有目录，没什么可同步
}

// setPanel opens one of the window's panels by name: "mcp" is the only one, and
// naming it is what the modal shows. A name this build has no panel for leaves
// the dialog closed, which is what the -panel flag always did.
func (a *app) setPanel(name string) {
	a.panel = name
	switch name {
	case "":
		a.panelOpen.Set(false)
	case "mcp":
		a.panelOpen.Set(true)
	}
}

// setSyncRootEnabled turns one collection's part in sync on or off, in the map
// the rest of the app reads and in the sidebar's rebuild: the sidebar, the
// activity bar's count and the overview row all follow this.
func (a *app) setSyncRootEnabled(col *collection, on bool) {
	if col == nil {
		return
	}
	if a.syncRoots == nil {
		a.syncRoots = map[string]bool{}
	}
	a.syncRoots[mockRootKey(col)] = on
	a.syncUIBump()
}

// syncRootsByState splits open collections the same way the mock overview does.
func (a *app) syncRootsByState() (on, off []*collection) {
	for _, col := range a.collections {
		if a.syncRootEnabled(col) {
			on = append(on, col)
		} else {
			off = append(off, col)
		}
	}
	return on, off
}

func (a *app) mockEnabledCollections() []*collection {
	out := make([]*collection, 0, len(a.collections))
	for _, c := range a.collections {
		if a.mockRootEnabled(c) {
			out = append(out, c)
		}
	}
	return out
}
