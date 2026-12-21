package app

import (
	"context"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/jobs"
	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/settings"
	"api-doc-mygo/internal/syncindex"
	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// setThemeSource is a variable so headless UI tests can observe appearance
// changes without driving mygo's real main loop.
var setThemeSource = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }

// errToast is one system-level error shown in the window's corner. At is when
// it arrived, so the stack can keep the newest on top without depending on
// slice order alone.
type errToast struct {
	Text string
	At   time.Time
}

// app holds all state the window draws. It is read and changed on the main
// thread; send results come back through Window.Update.
type app struct {
	win          *mygo.Window
	collections  []*collection
	activeCol    int // index into collections shown by the top bar
	tabs         []*tab
	active       int
	overview     bool           // overview tab selected instead of activeTab
	tabScrollSeq int            // tab to reveal in the strip on the next build
	tabScroll    ui.ScrollState // horizontal offset of the tab strip (wheel-mapped)
	tabAction    func()         // close/reorder requested while the strip is built
	seq          int
	selected     string                 // ID of the request selected in the tree
	selectedIDs  map[string]bool        // multi-select keys: req|id / doc|path
	envNames     map[string]string      // collection name -> selected env
	docModes     map[string]int         // document ID -> editor mode
	scopeStates  map[string]*ScopeState // collection/folder path -> scope settings tab state
	// scopeExpanded remembers whether the overview's inline collection settings
	// block is open, keyed by collection. nil-safe reads: a missing key falls
	// back to "expanded when configured".
	scopeExpanded map[string]bool
	numTexts      map[string]*string // 步进器输入框的跨帧文本（key -> 正在输入的字符串）
	numLast       map[string]float64 // 步进器上次提交的值（只在外部改值时重置文本，不打断输入）
	docSplits     map[string]float32 // document ID -> split position
	filter        string
	rootUI        map[string]rootUIState // per-root filter/selected snapshot
	status        string
	statusErr     bool
	// errToasts holds the system-level errors shown in the corner. Each entry
	// is one message with its own close state: a failure to open a collection
	// or export a file stays on screen until the user dismisses it, because the
	// bottom bar could show it only until the next status replaced it.
	errToasts     []errToast
	mock          *mockServer
	mockOn        bool
	mockErr       string
	mockPanelOpen bool
	mockRoots     map[string]bool

	history         []*result
	historyFilter   string
	historySelected int
	// historySelectedKey is the identity of the selected row, so filtering can
	// keep the highlight on the same record instead of the same index.
	historySelectedKey string
	historyRootFilter  string // "" shows every collection; otherwise a collection root
	envOpen            bool
	envNewOpen         bool // the left column's inline "new environment" field
	envNewName         string
	envShowSecret      bool
	historyOpen        bool
	trashOpen          bool
	transferOpen       bool
	transferMode       string
	exportOpen         map[string]bool // export tree groups the user collapsed
	transferPath       string
	transferFormat     string
	exportSelected     map[string]bool
	// exportSeeded is set once the selection has been filled from the tree, so
	// the per-frame call in the dialog does not re-walk the whole collection.
	exportSeeded     bool
	exportScope      string
	importFormat     string
	transferFolder   string
	transferMsg      string
	runnerOpen       bool
	runnerSelected   map[string]bool
	runnerRecords    []runnerRecord
	runnerRunning    bool
	runnerStopped    bool
	runnerTotal      int
	runnerDone       int
	runnerCancel     context.CancelFunc
	newColName       string
	saveAsOpen       bool
	saveAsName       string
	saveAsCol        string // 目标集合的目录；空表示按当前集合推断
	saveAsFolder     string // 目标分组；空是集合根
	saveAsErr        string
	saveAsTab        *tab // Save As target tab; nil means the active one
	exampleOpen      bool
	exampleUID       string // empty = save new, non-empty = rename
	exampleNameDraft string
	exampleNoteDraft string
	exampleErr       string
	newDocOpen       bool
	newDocName       string
	newDocFolder     string
	newDocLoc        string // dialog's selected location label (maps back to folder)
	aboutOpen        bool
	aboutStatus      string
	shortcutsOpen    bool

	newFolderOpen   bool
	newFolderName   string
	newFolderParent string // "" = collection root

	renameOpen bool
	renameKind string // request / doc / folder
	renameID   string
	renameName string
	// renameCol is the collection the item belongs to. The rename runs from a
	// dialog, possibly after the user switched roots, so it must not resolve
	// the target through currentCollection().
	renameCol *collection

	confirmOpen  bool
	confirmTitle string
	confirmText  string
	confirmRun   func()
	confirmOK    string

	findOpen      bool // the response pane's inline find bar is open
	findText      string
	findCase      bool
	findRegex     bool
	findIndex     int
	findLastQuery string
	findFocus     bool // focus the find field on this frame (magnifier, Ctrl+F)

	settingsOpen bool
	// settingsSnapshot is the prefs from when the dialog opened; nil after a
	// save. Closing without saving restores it.
	settingsSnapshot *settings.Settings
	lineNumbers      bool
	settingsSection  int // left nav: 0 appearance, 1 network, 2 local, 3 sync, 4 about
	panelOpen        bool
	panel            string // startup panel: "" or "mcp"
	mcpSrv           *mcp.Server
	mcpHTTP          *http.Server
	mcpListener      net.Listener
	mcpOn            bool
	mcpErr           string
	mcpRoots         []string
	mcpWritable      bool
	// mcpReadOnly 是「开了写入也不许写」的集合（名字或目录）。空 = 全部可写。
	mcpReadOnly []string
	// 集合级 Mock 设置弹窗：底栏只做开关，细节都在这里（概览「Mock 设置」进入）。
	// 同步的分层与 Mock 一样：底栏是总览 + 每集合开关，细节在集合概览的「同步设置」。
	syncRoots         map[string]bool
	syncRemoteUpdates map[string]bool // collection key -> server has newer changes (poll result)
	syncPanelOpen     bool
	mockColOpen       bool
	mockCol           *collection
	mockSelID         string // 正在编辑的请求
	mockEditCode      string
	mockEditDelay     string
	mockEditBody      string
	mcpConfirmOpen    bool
	mcpConfirmTool    string
	mcpConfirmArgs    string
	mcpConfirmCh      chan bool
	// mcpConfirmMu serializes consent dialogs. The server handles requests
	// concurrently, and the dialog state below holds one request at a time.
	mcpConfirmMu       sync.Mutex
	mcpConfirmDeadline time.Time
	placeholderOpen    bool
	// 只读分享：session 持有当前打开的链接，输入框与错误跨帧保留。
	share        *shareSession
	shareOpen    bool
	shareInput   string
	shareErr     string
	shareSection int
	syncOpen     bool
	// syncTargetDir names the collection the sync dialog edits; empty = active.
	syncTargetDir  string
	syncLastCheck  time.Time
	syncLog        []string            // newest run summaries, shown in the sync panel
	syncLogs       map[string][]string // per-collection run log (newest first)
	lastSyncReport *syncReport         // report card of the last run
	// lastSyncReportKey is the root key lastSyncReport belongs to, so a report
	// from collection A is never shown inside collection B's dialog.
	lastSyncReportKey string
	// lastSyncReports holds each collection's latest run, keyed by its root key.
	lastSyncReports map[string]syncReport
	// syncBusy keeps "anything running" for old callers; syncRunning is per root.
	syncBusy    bool
	syncRunning map[string]bool // root key -> a run is in flight for this collection
	// syncConflictOpen is the conflict row whose diff is shown, as
	// "<root>|kind:uid"; empty when none is expanded.
	syncConflictOpen string
	syncServerDraft  string // binding form values
	syncTokenDraft   string
	syncProjectDraft string
	syncBindMsg      string
	// syncProjects caches the server's project list for the binding dropdown.
	syncProjects     []syncing.Project
	syncProjectsKey  string
	syncProjectsErr  string
	syncProjectsBusy bool
	syncPassphrase   string // in-memory passphrase for secret variables
	syncIndexes      map[string]*syncindex.Index
	nextAutoSync     time.Time     // next update-poll run for bound roots
	syncInterval     time.Duration // poll period; tests shorten it
	watchCancel      context.CancelFunc
	mcpGrants        map[string]time.Time // group -> 15-minute grant expiry
	mcpConfirmGroup  string
	mcpAuditFilter   string
	mcpAuditLimit    int
	updateURL        string
	grpcMethods      []string
	grpcSchemaMsg    string
	docGenOpen       bool
	docGenReq        *Request
	docGenText       string
	placeholderTitle string
	placeholderBody  string
	codeOpen         bool
	codeLang         string
	codeText         string
	curlOpen         bool
	curlText         string
	bulkOpen         bool   // the key/value batch editor
	bulkKey          string // which table it writes back: query / header
	bulkTitle        string
	bulkText         string
	paletteOpen      bool
	paletteQuery     string
	paletteSelected  int
	// paletteTotal is how many rows matched before the display cap (shows "12 of N").
	paletteTotal int
	titlebarMode string    // -titlebar flag value, shown in settings
	lastSaved    time.Time // last successful write, shown in the status bar
	persist      bool      // remember the opened collections (real app only)
	zoom         float32   // content zoom, applied with Context.SetZoom

	urlHighlight  bool             // experimental: inline {{var}} highlighting in the URL field
	themeSource   mygo.ThemeSource // appearance override used by the toolbar toggle
	activity      int              // 0 = collection tree, 1 = tools, 2 = sync sidebar
	activeTool    string           // selected tool in the tools activity
	toolInput     string
	toolOutput    string
	toolMsg       string
	toolErr       bool
	randomTool    randomTool      // 随机工具的选项：类型与长度
	sidebarWidth  float32         // collection tree width, draggable via the splitter
	sidebarSaveAt time.Time       // debounce for persisting sidebarWidth
	panePercent   float32         // request pane width, draggable via the splitter
	paneVertical  float32         // request pane height in vertical split
	splitVertical bool            // request above response instead of side by side
	tray          *mygo.Tray      // native notification-area icon, toggled from the toolbar
	treeOpen      map[string]bool // tree branches the user collapsed (absent = open)
	// treeMenuOpen is which rows have their "···" popover menu showing, keyed
	// by collection/folder/request/document. The menu belongs to the button
	// node, so the row must stay lit and keep its buttons while it is up.
	treeMenuOpen map[string]bool
	// matchCache memoizes "does anything inside this folder match the filter"
	// for one tree build. It is cleared at the start of each build, so it never
	// holds a stale answer after the tree or the filter changes.
	matchCache map[*folder]bool
	// matchCacheQ is the filter text matchCache belongs to; a different query
	// starts a new cache.
	matchCacheQ  string
	dragHoverKey string
	dragHoverAt  time.Time
	prefs        settings.Settings // settings.json, loaded by main or defaults in tests
	client       *http.Client      // shared cookie jar, proxy and mTLS settings
	cookies      *cookieJar
	cookieOpen   bool
	// 历史响应对比：两条记录与算好的行级差异。差异在打开时算一次，
	// 不在每帧重算 —— 大响应体上的 LCS 不适合放进渲染循环。
	// 搜索范围：0 正文、1 响应头、2 全部。搜索文本随之拼接，正文高亮只在
	// 范围含正文时启用（否则偏移对不上渲染出来的字符串）。
	findScope int
	diffOpen  bool
	diffFrom  *result
	diffTo    *result
	diffRows  []diffLine
	jobs      *jobs.Queue // background send/import/runner work
}

func newApp(collections []*collection) *app {
	// A backstop, not a target: with a few large documents and responses alive,
	// Go's default goal of twice the live set lets the process reach gigabytes
	// before it collects hard. Two gibibytes is far above ordinary use and still
	// keeps a pathological body from taking the machine down.
	debug.SetMemoryLimit(2 << 30)
	registerUIFont()
	a := &app{
		collections:       collections,
		active:            -1,
		overview:          true,
		envNames:          map[string]string{},
		mockRoots:         map[string]bool{},
		syncRoots:         map[string]bool{},
		syncRemoteUpdates: map[string]bool{},
		syncLogs:          map[string][]string{},
		lastSyncReports:   map[string]syncReport{},
		syncRunning:       map[string]bool{},
		runnerSelected:    map[string]bool{},
		exportSelected:    map[string]bool{},
		docModes:          map[string]int{},
		docSplits:         map[string]float32{},
		scopeStates:       map[string]*ScopeState{},
		scopeExpanded:     map[string]bool{},
		urlHighlight:      true,
		themeSource:       mygo.Theme.Source(),
		sidebarWidth:      appSidebarWidth,
		panePercent:       54,
		paneVertical:      50,
		zoom:              1.1, // a little larger than 100% on a default 1120px window
		treeOpen:          map[string]bool{},
		treeMenuOpen:      map[string]bool{},
		rootUI:            map[string]rootUIState{},
		selectedIDs:       map[string]bool{},
		prefs:             settings.Default(),
		jobs:              jobs.New(2),
		randomTool:        randomDefaults(),
	}
	a.client, _ = newHTTPClient(clientOptions(a.prefs))
	setMaxResponseMiB(a.prefs.MaxResponseMB())
	mdDefaultMode = mdModeFromName(a.prefs.MdEditorMode)
	if a.client != nil {
		a.cookies, _ = a.client.Jar.(*cookieJar)
	}
	if a.cookies == nil {
		a.cookies = newCookieJar(!a.prefs.NoCookiePersist, cookiesPath())
	}
	for _, c := range collections {
		if len(c.EnvOrder) > 0 {
			a.envNames[envKey(c)] = c.EnvOrder[0]
		}
		// The settings page picks the sort a freshly opened collection starts
		// with. The tree's own toolbar button changes it from then on.
		c.SortMode = normSortMode(a.prefs.SortMode)
	}
	// Startup shows roots closed: the first screen stays readable with many
	// collections open, and the state is never persisted across launches.
	a.collapseAtStartup()
	return a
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
	if err {
		a.status, a.statusErr = "", true
		if s != "" {
			a.pushErrorToast(s)
		}
		return
	}
	a.status, a.statusErr = s, false
}

// errToastLimit bounds the stack so a burst of failures cannot cover the
// window. The oldest goes first: the newest error is the one being acted on.
const errToastLimit = 3

// pushErrorToast adds a system-level error to the corner stack. Repeating the
// same message replaces the existing entry instead of stacking duplicates,
// which is what a retried action would otherwise produce.
func (a *app) pushErrorToast(msg string) {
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

// dismissErrorToast closes one entry by index. The stack is rebuilt rather
// than sliced in place so the click handlers that captured an index cannot
// remove the wrong entry after an earlier one went away.
func (a *app) dismissErrorToast(i int) {
	if i < 0 || i >= len(a.errToasts) {
		return
	}
	a.errToasts = append(a.errToasts[:i], a.errToasts[i+1:]...)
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
	a.remember()
}

func (a *app) view(c *ui.Context) {
	// Content zoom: mygo lays the view out at 1/z the size and draws it z
	// times larger, so text and icons stay sharp instead of being upscaled.
	c.SetZoom(a.zoom)
	applyUIFont(c)
	a.trackUndo(a.activeRequestTab())
	// Send is Ctrl/Cmd+Enter, as in the desktop client.
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter) {
		a.send()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) {
		a.redoActive()
	} else if c.Shortcut(ui.Cmd, ui.KeyZ) {
		a.undoActive()
	}
	a.autoSaveTick()
	a.autoSyncTick()
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		a.saveActive()
	}
	if !a.paletteOpen && c.Shortcut(ui.Cmd, ui.KeyK) {
		a.openPalette()
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.newScratch()
	}
	if c.Shortcut(ui.Cmd, ui.KeyW) {
		a.requestCloseTab(a.active)
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.openSettings()
	}
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		if tb := a.activeRequestTab(); tb != nil && tb.Res != nil {
			a.findOpen, a.findFocus = true, true
		}
	}
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c)
		ui.Row(c).Fill().MinHeight(0).Children(func() {
			a.activityBar(c).Width(appActivityWidth).HeightPercent(100).Shrink(0)
			split := ui.Split(c, &a.sidebarWidth, func() {
				switch a.activity {
				case activityTools:
					a.toolsSidebar(c).Fill().MinWidth(0).HeightPercent(100)
				case activitySync:
					a.syncSidebar(c).Fill().MinWidth(0).HeightPercent(100)
				default:
					a.tree(c).Fill().MinWidth(0).HeightPercent(100)
				}
			}, func() {
				// Fill the pane's height: without this the column centers its
				// children vertically, leaving a blank band above the tab bar.
				ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Children(func() {
					if a.activity == activityTools {
						a.toolWorkspace(c)
						return
					}
					a.tabBar(c)
					a.workspace(c)
				})
			}).Fill().MinHeight(0).SplitLimits(ui.SplitLimits{
				FirstMin: appSidebarMin, FirstMax: appSidebarMax, SecondMin: 360,
			}).SplitReset(appSidebarWidth).Label(T("调整集合侧栏宽度"))
			if split.Changed() {
				a.prefs.SidebarWidth = a.sidebarWidth
				a.sidebarSaveAt = time.Now().Add(600 * time.Millisecond)
			}
			if !a.sidebarSaveAt.IsZero() && time.Now().After(a.sidebarSaveAt) {
				a.sidebarSaveAt = time.Time{}
				a.saveSettings()
			}
		})
		a.statusBar(c)
	})
	a.dialogs(c)
	// After the dialogs so a floating error stays visible over a modal that is
	// still open behind it.
	a.errToastStack(c)
}

// Top bar: the brand block is fixed to the sidebar's width, then the
// collection / environment / search chips the desktop client merged into its
// title bar, and finally the appearance and window actions.
var (
	appBrand   = channel.Brand()
	appVersion = "v0.1.2" // replaced by the packaged version in Main
)

const (

	// appNarrowWidth is where the layout stops trying to fit side by side.
	// Below it the request row (method, URL, four buttons) cannot share a line
	// with the response pane, so the panes stack and the request actions move
	// to their own row. 860 leaves the 252-wide tree plus two usable panes.
	appNarrowWidth = 860
)

func (a *app) workspace(c *ui.Context) {
	if len(a.collections) == 0 {
		a.welcomePane(c)
		return
	}
	if a.share != nil && (a.share.Sel != nil || a.share.SelD != nil) {
		a.sharePane(c)
		return
	}
	tb := a.activeTab()
	// The overview is a normal tab now; dispatch on the active tab itself so a
	// stale a.overview flag cannot route a nil-Req tab into requestPane.
	if tb != nil && tb.isOverview() {
		a.overviewPane(c)
		return
	}
	if tb == nil {
		if a.overview {
			a.overviewPane(c)
			return
		}
		emptyState(c, T("还没有打开的内容"), T("从左侧集合树点一条请求或文档，或点「新建请求 / 新建文档」。"))
		return
	}
	if tb.Scope != nil {
		a.scopeSettingsPane(c, tb.Scope)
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
		a.docTabBody(c, tb)
		return
	}
	// Each request tab remembers its own direction and ratio. The toolbar
	// toggles both the current tab and the default for newly opened tabs.
	width, _ := c.Size()
	narrow := width > 0 && width < appNarrowWidth
	// A narrow window stacks the panes; padding and gaps shrink so the segment
	// row, which takes two lines there, does not clip a short pane.
	pad, gap := float32(12), float32(10)
	if narrow {
		pad, gap = 8, 6
	}
	if isHTTPRequest(tb) {
		a.httpWorkspace(c, tb, pad, gap, narrow)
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
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(pad, 14).Gap(gap).Children(func() {
			a.requestPane(c, tb)
		})
	}
	response := func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Children(func() {
			a.responsePane(c, tb)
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
		ui.SplitVerticalPercent(c, &tb.paneVertical, request, response).
			Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 120, SecondMin: 160})
		return
	}
	tb.panePercent = pct
	ui.SplitPercent(c, &tb.panePercent, request, response).
		Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 260, SecondMin: 240})
}

// httpWorkspace keeps the HTTP request's title, URL, variables and section
// tabs full width, then splits only the section content against the response.
// In the side-by-side layout the response therefore starts below the tabs
// instead of occupying a full-height right column beside the URL row.
func (a *app) httpWorkspace(c *ui.Context, tb *tab, pad, gap float32, narrow bool) {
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
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(8, 14).Children(func() {
			a.httpRequestSection(c, tb)
		})
	}
	response := func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Children(func() {
			a.responsePane(c, tb)
		})
	}
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		ui.Column(c).Padding(pad, 14, 8, 14).Gap(gap).Children(func() {
			a.httpRequestHead(c, tb)
		})
		if tb.splitVertical || narrow {
			if narrow && v == 50 {
				v = 45
			}
			tb.paneVertical = v
			ui.SplitVerticalPercent(c, &tb.paneVertical, request, response).
				Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 100, SecondMin: 120})
			return
		}
		tb.panePercent = pct
		ui.SplitPercent(c, &tb.panePercent, request, response).
			Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 260, SecondMin: 240})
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
}

func (a *app) statusBar(c *ui.Context) {
	t := c.Theme()
	// Errors are not shown here: they go to the corner stack (see
	// errToastStack), where they stay readable until dismissed instead of being
	// overwritten by the next status. The bar keeps a single line of state, and
	// points at the corner while an error is still waiting to be dismissed.
	col := t.TextMuted
	ui.Row(c).Height(appControlHeight).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		status := a.status
		if status == "" {
			if len(a.errToasts) > 0 {
				status = T("操作未完成，详见左下角提示")
			} else {
				status = T("就绪 · Mock 服务") + map[bool]string{true: T("运行中"), false: T("未启动")}[a.mockOn]
			}
		}
		ui.Text(c, status).FontSize(11).Font("monospace").TextColor(col).Grow(1).SingleLine().Tooltip(status)

		statusAction(c, iconClock, T("请求历史"), false, func() { a.historyOpen = true })
		if col := a.currentCollection(); col != nil && len(col.Globals) > 0 {
			statusAction(c, iconGlobe, T("全局变量"), false, func() { a.envOpen = true })
		}
		// 底栏这一项打开的是 Mock 总览（集合开关 + 启停都在里面），
		// 不是「点一下顺手把服务切了」—— 那个误触代价太大，而且用户根本
		// 不知道自己刚关了什么。状态点仍然反映服务是否在跑。
		// 同步与 Mock 同构：底栏总览只管「哪些集合参与」，细节在集合概览里。
		syncOn := false
		for _, col := range a.collections {
			if a.syncRootEnabled(col) && col.Binding.IsBound() {
				syncOn = true
				break
			}
		}
		statusAction(c, iconLayers, T("同步"), syncOn, func() { a.syncPanelOpen = true })
		statusAction(c, iconServer, "Mock", a.mockOn, func() { a.mockPanelOpen = true })
		// The dot follows the listener, the same way Mock's follows its server,
		// so the bar answers "is it up?" without opening the panel.
		statusAction(c, iconPlug, "MCP", a.mcpOn, func() {
			a.panel, a.panelOpen = "mcp", true
		})
		// 状态栏的 Cookie 按钮总是弹出 Cookie 管理弹窗：之前有响应时只切到
		// 响应区的 Cookie 分段，按钮看着像没反应，也找不到 cookie 管理入口。
		statusAction(c, iconCookie, "Cookie", false, func() { a.cookieOpen = true })
		statusAction(c, iconTrash, T("回收站"), false, func() { a.trashOpen = true })
	})
}

// statusAction is a status-bar entry: icon + label, with an optional state
// dot for services such as the local Mock server.
func (a *app) openPlaceholder(title, body string) {
	a.placeholderTitle = title
	a.placeholderBody = body
	a.placeholderOpen = true
}

func statusAction(c *ui.Context, icon *ui.SVG, label string, running bool, run func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(20).Padding(0, 6).Radius(4).Gap(4).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, label).FontSize(11).Font("monospace").TextColor(t.TextMuted)
		if running {
			ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0)
		}
	})
	if b.Clicked() && run != nil {
		run()
	}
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
