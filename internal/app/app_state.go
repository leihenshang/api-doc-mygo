package app

import (
	"time"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The view rebuilds in three regions, each with its own revision: the sidebar
// (tree, tools, sync), the tab strip and the work area. The migration moved
// the state that drives them (selection, open tabs, filters, fold state) out
// of a per-frame render loop and into plain fields, so a handler that changes
// them says which regions to redraw: bumpSidebar, bumpTabBar, bumpWorkspace,
// or uiBump when it changes all of them (the safe default).
//
// The long-term shape is per-field signals (the dialogs, the settings sections
// and the env manager already work that way); these revisions are the bridge
// that keeps navigation working until the tree, tab strip and panes are
// converted field by field.
func (a *app) sidebarRevSignal() *ui.Signal[int] {
	if a.sidebarRev == nil {
		a.sidebarRev = ui.NewSignal(0)
	}
	return a.sidebarRev
}

func (a *app) tabBarRevSignal() *ui.Signal[int] {
	if a.tabBarRev == nil {
		a.tabBarRev = ui.NewSignal(0)
	}
	return a.tabBarRev
}

func (a *app) workspaceRevSignal() *ui.Signal[int] {
	if a.workspaceRev == nil {
		a.workspaceRev = ui.NewSignal(0)
	}
	return a.workspaceRev
}

func (a *app) topbarRevSignal() *ui.Signal[int] {
	if a.topbarRev == nil {
		a.topbarRev = ui.NewSignal(0)
	}
	return a.topbarRev
}

// bumpTopbar rebuilds the top bar's chips: picking another collection or
// environment changes which name the chips show, and the bar otherwise only
// rebuilds on a language or appearance switch.
func (a *app) bumpTopbar() {
	a.onMain(func() {
		rev := a.topbarRevSignal()
		rev.Set(rev.Peek() + 1)
	})
}

// sidebarWidthSignal, panePercentSignal and paneVerticalSignal are the
// splitters' widths as signals: dragging writes the signal directly, and the
// methods below read it without keeping a separate field in step.
func (a *app) sidebarWidthSignal() *ui.Signal[float32] {
	if a.sidebarWidthS == nil {
		a.sidebarWidthS = ui.NewSignal(appSidebarWidth)
	}
	return a.sidebarWidthS
}

func (a *app) sidebarWidth() float32 { return a.sidebarWidthSignal().Peek() }

func (a *app) panePercentSignal() *ui.Signal[float32] {
	if a.panePercentS == nil {
		a.panePercentS = ui.NewSignal(float32(54))
	}
	return a.panePercentS
}

func (a *app) panePercent() float32 { return a.panePercentSignal().Peek() }

func (a *app) paneVerticalSignal() *ui.Signal[float32] {
	if a.paneVerticalS == nil {
		a.paneVerticalS = ui.NewSignal(float32(50))
	}
	return a.paneVerticalS
}

func (a *app) paneVertical() float32 { return a.paneVerticalSignal().Peek() }

// historyFilterSignal is the history filter as the input follows it: the
// filter text stays the source of truth, while the input updates it as a
// signal so the field is not rebuilt while the user types.
func (a *app) historyFilterSignal() *ui.Signal[string] {
	if a.historyFilterSig == nil {
		a.historyFilterSig = ui.NewSignal(a.historyFilter)
	}
	return a.historyFilterSig
}

func (a *app) setHistoryFilter(v string) {
	a.historyFilter = v
	if a.historyFilterSig != nil && a.historyFilterSig.Peek() != v {
		a.historyFilterSig.Set(v)
	}
	a.touchHistory()
}

// historyRevSignal rebuilds the history dialog's header, list and detail when
// the selection or filter changes; the filter row itself stays outside so its
// input keeps the caret while typing.
func (a *app) historyRevSignal() *ui.Signal[int] {
	if a.historyRev == nil {
		a.historyRev = ui.NewSignal(0)
	}
	return a.historyRev
}

func (a *app) touchHistory() {
	rev := a.historyRevSignal()
	rev.Set(rev.Peek() + 1)
}

// boolInt is 1 for true and 0 for false, so a bool can be part of a rebuild
// key: DynamicOn keys must be comparable and comparable keys read well.
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// urlParamsTick keeps the active request's URL and its parameter table in step
// after each frame: typing in the URL updates the rows, and a row enabled,
// disabled, edited, added or removed rewrites the URL. The editor owns the URL
// while it is being typed into, so what the editor changed is taken first;
// then the table's view is compared against the URL through syncURLAndParams.
func (a *app) urlParamsTick() {
	tab := a.activeRequestTab()
	if tab == nil || tab.Req == nil {
		return
	}
	h := tab.URLHL
	if h != nil {
		// An environment pick or a variable edit elsewhere changes what {{var}}
		// resolves to; the URL field is built once per workspace, so its color
		// and background ranges have to follow the scopes on their own.
		h.refreshScopes(a, tab)
	}
	if h != nil && h.sync(tab) {
		a.syncURLAndParams(tab)
		tab.touchRows()
		return
	}
	beforeURL := tab.Req.URL
	beforeRows := paramsSignature(tab.Req.Params)
	a.syncURLAndParams(tab)
	if tab.Req.URL != beforeURL && h != nil {
		h.sync(tab)
	}
	if paramsSignature(tab.Req.Params) != beforeRows {
		tab.touchRows()
	}
}

// paletteQuerySignal mirrors a.paletteQuery for the command palette's list: a
// keystroke in its search field draws the matching rows again.
func (a *app) paletteQuerySignal() *ui.Signal[string] {
	if a.paletteQuerySig == nil {
		a.paletteQuerySig = ui.NewSignal(a.paletteQuery)
	}
	return a.paletteQuerySig
}

// insecureSignal mirrors prefs.InsecureSSL for the hint that names the global
// certificate switch.
func (a *app) insecureSignal() *ui.Signal[bool] {
	if a.insecureSig == nil {
		a.insecureSig = ui.NewSignal(a.prefs.InsecureSSL)
	}
	return a.insecureSig
}

// setInsecureSSL turns the global certificate check on or off (the settings
// dialog's switch). The request pane's hint names this switch, so the signal
// the hint follows moves with it.
func (a *app) setInsecureSSL(v bool) {
	a.prefs.InsecureSSL = v
	a.insecureSignal().Set(v)
}

// appearanceKey is the language and appearance the view is drawn in.
func (a *app) appearanceKey() string {
	return i18n.Current() + "|" + string(a.themeSource)
}

// appearanceSignal is the signal the view is rebuilt on: it carries the
// language and the appearance (see appearanceKey).
func (a *app) appearanceSignal() *ui.Signal[string] {
	if a.appearanceSig == nil {
		a.appearanceSig = ui.NewSignal(a.appearanceKey())
	}
	return a.appearanceSig
}

// findOpenSignal mirrors a.findOpen for the view.
func (a *app) findOpenSignal() *ui.Signal[bool] {
	if a.findOpenSig == nil {
		a.findOpenSig = ui.NewSignal(a.findOpen)
	}
	return a.findOpenSig
}

// setFindOpen opens or closes the response search bar.
func (a *app) setFindOpen(v bool) {
	a.findOpen, a.findFocus = v, v
	a.findOpenSignal().Set(v)
}

// findTextSignal mirrors a.findText for the view.
func (a *app) findTextSignal() *ui.Signal[string] {
	if a.findTextSig == nil {
		a.findTextSig = ui.NewSignal(a.findText)
	}
	return a.findTextSig
}

// findIndexSignal mirrors a.findIndex: stepping through the hits scrolls the
// find list to each one, and that happens when the list is built again.
func (a *app) findIndexSignal() *ui.Signal[int] {
	if a.findIndexSig == nil {
		a.findIndexSig = ui.NewSignal(a.findIndex)
	}
	return a.findIndexSig
}

// setFindIndex moves the current hit to i and scrolls the find list to the line
// it sits on, so stepping through the hits moves the view as it goes.
func (a *app) setFindIndex(i int) {
	a.findIndex = i
	a.findIndexSignal().Set(i)
	a.scrollToCurrentFindHit()
}

// scrollToCurrentFindHit brings the current hit's line into the middle of the
// open find list. It is a no-op when the list is not up or the hit has no line
// (the response has not been laid out as lines yet).
func (a *app) scrollToCurrentFindHit() {
	tab := a.activeTab()
	if tab == nil || tab.findList == nil || tab.findView == nil {
		return
	}
	matches := a.findMatchesNow()
	i := a.findIndex
	if i < 0 || i >= len(matches) {
		return
	}
	line := lineForOffset(tab.findView.starts, matches[i][0])
	key := findScrollKey(a.findText, i)
	if tab.findScrollKey == key {
		return
	}
	tab.findScrollKey = key
	tab.findList.ScrollTo(line, style.Center)
}

// setFindText sets what the response search looks for.
func (a *app) setFindText(s string) {
	a.findText = s
	a.findTextSignal().Set(s)
}

// sidebarKey is what the left sidebar (the tree, or the sync surface) is
// rebuilt from: its own revision and the sync surfaces'. The tree rows carry
// each root's sync badge (paused, newer server state), so a sync change
// redraws them with everything else the sidebar shows.
func (a *app) sidebarKey() [2]int {
	return [2]int{a.sidebarRevSignal().Get(), a.syncRevSignal().Get()}
}

// tabBarKey is what the tab strip is rebuilt from: its own revision. A tab
// reorder or a save's dirty dot redraws the strip without touching the pane
// being edited, and a sync change does not touch it at all.
func (a *app) tabBarKey() int {
	return a.tabBarRevSignal().Get()
}

// workspaceKey is what the work area is rebuilt from: its own revision and
// the chosen activity (the tools activity shows the tool workspace there). A
// sync state change does not redraw it: the places that show sync state
// follow syncRev on their own (the overview's sync card and the sync dialogs).
func (a *app) workspaceKey() [2]int {
	return [2]int{a.workspaceRevSignal().Get(), a.activitySignal().Get()}
}

// filterSignal mirrors a.filter for the tree body. The filter field itself
// keeps its own input element alive, so a keystroke rebuilds only the rows
// under it rather than the field with the caret in it.
func (a *app) filterSignal() *ui.Signal[string] {
	if a.filterSig == nil {
		a.filterSig = ui.NewSignal(a.filter)
	}
	return a.filterSig
}

// setFilter changes the tree's filter in the field and in the signal the tree
// body follows.
func (a *app) setFilter(v string) {
	a.filter = v
	a.filterSignal().Set(v)
}

// runOnMain marshals fn to the window's thread and waits for it to return.
// A variable so tests can observe the marshalling without a live window.
var runOnMain = mygo.RunOnMain

// onMain runs fn on the window's thread and waits for it to return. With no
// window (headless tests) it runs fn inline. MyGo's signals and the UI tree
// belong to the main thread: a background sync goroutine that changes them
// directly races the event loop and panics later, anywhere in the framework.
func (a *app) onMain(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	runOnMain(fn)
}

// bumpSidebar redraws the sidebar (tree, tools, sync) alone: a tree fold, the
// tree's sort mode, a multi-select mark, a saved name or badge.
func (a *app) bumpSidebar() {
	a.onMain(func() {
		rev := a.sidebarRevSignal()
		rev.Set(rev.Peek() + 1)
		// The tree's collections and the active one feed the status bar's service
		// dots.
		a.refreshStatusView()
	})
}

// bumpTabBar redraws the tab strip alone: a tab moved, the dirty dot of a
// saved tab.
func (a *app) bumpTabBar() {
	a.onMain(func() {
		rev := a.tabBarRevSignal()
		rev.Set(rev.Peek() + 1)
	})
}

// bumpWorkspace redraws the work area alone: a pane split toggled, an inline
// overview card opened.
func (a *app) bumpWorkspace() {
	a.onMain(func() {
		rev := a.workspaceRevSignal()
		rev.Set(rev.Peek() + 1)
		a.refreshStatusView()
	})
}

// uiBump tells every region that what it shows has changed: the safe default
// for navigation (a tab opened or activated moves the tree's highlight, the
// strip and the work area) and for handlers not yet narrowed to a region.
// Safe from any goroutine: off the window's thread it is marshalled there.
func (a *app) uiBump() {
	a.onMain(func() {
		a.bumpSidebar()
		a.bumpTabBar()
		a.bumpWorkspace()
	})
}

func (a *app) currentCollection() *collection {
	if len(a.collections) == 0 {
		return nil
	}
	if a.activeCol < 0 || a.activeCol >= len(a.collections) {
		return a.collections[0]
	}
	return a.collections[a.activeCol]
}

// collectionIndex finds the slot holding col.
//
// It matches on Dir rather than pointer identity, because reloadCollection
// replaces the struct: a caller that captured a collection before a reload holds
// a stale pointer, and comparing pointers then finds nothing and the update is
// dropped without a word. Dir is the one field that survives a reload.
//
// Falls back to identity for a collection with no directory (the built-in
// sample), which cannot be reloaded and so cannot go stale.
func (a *app) collectionIndex(col *collection) int {
	if col == nil {
		return -1
	}
	if col.Dir != "" {
		for i, existing := range a.collections {
			if existing.Dir == col.Dir {
				return i
			}
		}
		return -1
	}
	for i, existing := range a.collections {
		if existing == col {
			return i
		}
	}
	return -1
}

func (a *app) activeTab() *tab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// tabBySeq finds a tab by its stable identity, so a background result never
// writes through an index that reordering or closing may have changed.
func (a *app) tabBySeq(seq int) *tab {
	for _, t := range a.tabs {
		if t != nil && t.Seq == seq {
			return t
		}
	}
	return nil
}

// activateTabSeq selects a tab by its stable identity rather than its index:
// the recent list keeps a row's open closure while the tab order may have
// changed since it was made (a reorder, a close), and an index would then
// point at whatever tab moved into that slot.
func (a *app) activateTabSeq(seq int) {
	for i, t := range a.tabs {
		if t != nil && t.Seq == seq {
			a.activateTab(i)
			return
		}
	}
}

// activeRequestTab returns the current tab only when it holds a request.
// Document tabs share a.tabs but have a nil Req, so every HTTP entry point
// must go through this guard instead of dereferencing activeTab().Req.
func (a *app) activeRequestTab() *tab {
	t := a.activeTab()
	if t == nil || t.isDoc() || t.Req == nil {
		return nil
	}
	return t
}

// setStatus records the bottom bar's message. A failure goes to the corner
// stack instead of the bar: the bar is a single line that the next status
// overwrites, so a message saying a file could not be opened or exported has to
// live somewhere the user can still read and dismiss. The bar only keeps the
// fact that something failed, so its text is cleared rather than duplicated.
func (a *app) setStatus(s string, err bool) {
	a.statusMu.Lock()
	before := len(a.errToasts)
	a.setStatusLocked(s, err)
	grew := len(a.errToasts) != before
	a.statusMu.Unlock()
	a.onMain(func() {
		a.refreshStatusView()
		if grew {
			a.toastBump()
		}
	})
}

// setStatusLocked is setStatus for callers already holding statusMu (the error
// path needs to add a toast without releasing the lock in between).
func (a *app) setStatusLocked(s string, err bool) {
	if err {
		a.status, a.statusErr = "", true
		if s != "" {
			a.pushErrorToastLocked(s)
		}
		return
	}
	a.status, a.statusErr = s, false
}

// clearStatus resets the status line to nothing, keeping error toasts intact.
func (a *app) clearStatus() {
	a.setStatus("", false)
}

// statusSnapshot reads the status line and toast count atomically for the
// renderer and tests.
func (a *app) statusSnapshot() (status string, statusErr bool, toastCount int) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	return a.status, a.statusErr, len(a.errToasts)
}

// errToastSnapshot copies the toast stack so the renderer can iterate it
// without racing a background status update.
func (a *app) errToastSnapshot() []errToast {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	if len(a.errToasts) == 0 {
		return nil
	}
	out := make([]errToast, len(a.errToasts))
	copy(out, a.errToasts)
	return out
}

// errToastLimit bounds the stack so a burst of failures cannot cover the
// window. The oldest goes first: the newest error is the one being acted on.
const errToastLimit = 3

// pushErrorToast adds a system-level error to the corner stack. Repeating the
// same message replaces the existing entry instead of stacking duplicates,
// which is what a retried action would otherwise produce.
func (a *app) pushErrorToast(msg string) {
	a.statusMu.Lock()
	a.pushErrorToastLocked(msg)
	a.statusMu.Unlock()
	// The bar points at the corner stack while any toast is waiting.
	a.refreshStatusView()
}

func (a *app) pushErrorToastLocked(msg string) {
	for i := range a.errToasts {
		if a.errToasts[i].Text == msg {
			a.errToasts[i].At = time.Now()
			return
		}
	}
	a.errToasts = append(a.errToasts, errToast{Text: msg, At: time.Now()})
	if len(a.errToasts) > errToastLimit {
		a.errToasts = a.errToasts[len(a.errToasts)-errToastLimit:]
	}
}

// toastSignal is the revision the error toast stack rebuilds from.
func (a *app) toastSignal() *ui.Signal[int] {
	if a.toastSig == nil {
		a.toastSig = ui.NewSignal(0)
	}
	return a.toastSig
}

// toastBump rebuilds the toast stack after a toast arrived or was dismissed.
func (a *app) toastBump() {
	a.onMain(func() {
		sig := a.toastSignal()
		sig.Set(sig.Peek() + 1)
	})
}

// dismissErrorToast closes one entry by index. The stack is rebuilt rather
// than sliced in place so the click handlers that captured an index cannot
// remove the wrong entry after an earlier one went away.
func (a *app) dismissErrorToast(i int) {
	a.statusMu.Lock()
	if i >= 0 && i < len(a.errToasts) {
		a.errToasts = append(a.errToasts[:i], a.errToasts[i+1:]...)
	}
	a.statusMu.Unlock()
	a.refreshStatusView()
	a.toastBump()
}

// toggleTheme flips between a forced light and dark appearance. mygo's
// Theme module repaints every window; widgets read c.Theme() each frame, so
// the URL editor's token colors and backgrounds follow automatically.
func (a *app) toggleTheme() {
	if a.themeSource == mygo.ThemeDark {
		a.themeSource = mygo.ThemeLight
	} else {
		a.themeSource = mygo.ThemeDark
	}
	setThemeSource(a.themeSource)
	// The settings dialog's appearance picker holds the form's signal: keep
	// it in step when the toolbar flips the theme.
	a.form.theme.Set(themeIndex(a.themeSource))
	a.remember()
}
