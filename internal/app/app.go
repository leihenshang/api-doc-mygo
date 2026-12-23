package app

import (
	"context"
	"net"
	"net/http"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/jobs"
	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/settings"
	"api-doc-mygo/internal/syncindex"
	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
	overview     bool            // overview tab selected instead of activeTab
	tabScrollSeq int             // tab to reveal in the strip on the next build
	tabScroll    *ui.ScrollState // horizontal offset of the tab strip (wheel-mapped)
	// uiRev is the revision the sidebar and the work area rebuild from; see
	// uiRevSignal. filterSig mirrors a.filter for the tree's own rebuild, so
	// typing in the filter does not rebuild the field the user is typing in.
	uiRev     *ui.Signal[int]
	filterSig *ui.Signal[string]
	// activitySig mirrors a.activity for the rail, and syncBadge is the number
	// on the sync icon (see view_tools.go).
	activitySig *ui.Signal[int]
	syncBadge   *ui.Signal[int]
	// syncServerSig and syncTokenSig mirror the binding form's drafts for the
	// view, and syncFormSig rebuilds the parts of it that depend on them (the
	// http warning, the project list) — see view_sync.go.
	// findOpenSig and findTextSig mirror the response search for the view: the
	// bar and the virtual find list follow them, and the bridge carries a
	// write made straight into the fields.
	// appearanceSig is the language and appearance the whole view was built in:
	// the toolbar's theme button, the settings panes and every label follow it,
	// so a switch of either draws the view again. The bridge notices a change
	// made outside the app's own setters too.
	appearanceSig *ui.Signal[string]
	// insecureSig mirrors prefs.InsecureSSL for the request settings hint: the
	// global switch can be flipped from another pane, and the hint names it.
	insecureSig  *ui.Signal[bool]
	langHooked   bool
	findOpenSig  *ui.Signal[bool]
	findTextSig  *ui.Signal[string]
	findIndexSig *ui.Signal[int]
	// mockRev is the revision of the Mock dialogs: a route chosen for editing
	// or a collection switched on or off rebuilds them (see view_mock.go).
	mockRev     *ui.Signal[int]
	transferRev *ui.Signal[int]
	// toastSig is the revision of the error toast stack: a toast arriving or
	// being dismissed rebuilds the corner stack.
	toastSig      *ui.Signal[int]
	syncServerSig *ui.Signal[string]
	syncTokenSig  *ui.Signal[string]
	syncFormSig   *ui.Signal[int]
	seq           int
	selected      string            // ID of the request selected in the tree
	selectedIDs   map[string]bool   // multi-select keys: req|id / doc|path
	envNames      map[string]string // collection name -> selected env
	// envSel mirrors envNames for the env dialog's view, and envRev counts the
	// dialog's edits to a variable list kept in a plain slice; both are made on
	// first use (see dialogs_env.go).
	envSel         map[string]*ui.Signal[string]
	envRev         *ui.Signal[int]
	envShowSecretS *ui.Signal[bool]
	docModes       map[string]int         // document ID -> editor mode
	scopeStates    map[string]*ScopeState // collection/folder path -> scope settings tab state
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
	// statusMu guards the status line and error toasts: background sync runs
	// write them while the UI thread renders the same fields.
	statusMu sync.Mutex
	// deviceMu serializes the lazy SyncDeviceID creation: concurrent collection
	// syncs resolve their client on separate goroutines.
	deviceMu sync.Mutex
	// errToasts holds the system-level errors shown in the corner. Each entry
	// is one message with its own close state: a failure to open a collection
	// or export a file stays on screen until the user dismisses it, because the
	// bottom bar could show it only until the next status replaced it.
	errToasts     []errToast
	mock          *mockServer
	mockOn        bool
	mockErr       string
	mockPanelOpen *ui.Signal[bool]
	mockRoots     map[string]bool

	history         []*result
	historyFilter   string
	historySelected int
	// historySelectedKey is the identity of the selected row, so filtering can
	// keep the highlight on the same record instead of the same index.
	historySelectedKey string
	historyRootFilter  string // "" shows every collection; otherwise a collection root
	envOpen            *ui.Signal[bool]
	envNewOpen         *ui.Signal[bool] // the left column's inline "new environment" field
	envNewName         string
	envShowSecret      bool
	historyOpen        *ui.Signal[bool]
	trashOpen          *ui.Signal[bool]
	transferOpen       *ui.Signal[bool]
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
	runnerOpen       *ui.Signal[bool]
	runnerSelected   map[string]bool
	runnerRecords    []runnerRecord
	runnerRunning    bool
	runnerStopped    bool
	runnerTotal      int
	runnerDone       int
	runnerCancel     context.CancelFunc
	newColName       string
	saveAsOpen       *ui.Signal[bool]
	saveAsName       string
	saveAsCol        string // 目标集合的目录；空表示按当前集合推断
	saveAsFolder     string // 目标分组；空是集合根
	saveAsErr        string
	saveAsTab        *tab // Save As target tab; nil means the active one
	exampleOpen      *ui.Signal[bool]
	exampleUID       string // empty = save new, non-empty = rename
	exampleNameDraft string
	exampleNoteDraft string
	exampleErr       string
	newDocOpen       *ui.Signal[bool]
	newDocName       string
	newDocFolder     string
	newDocLoc        string // dialog's selected location label (maps back to folder)
	aboutOpen        *ui.Signal[bool]
	aboutStatus      string
	shortcutsOpen    *ui.Signal[bool]

	newFolderOpen   *ui.Signal[bool]
	newFolderName   string
	newFolderParent string // "" = collection root

	renameOpen *ui.Signal[bool]
	renameKind string // request / doc / folder
	renameID   string
	renameName string
	// renameCol is the collection the item belongs to. The rename runs from a
	// dialog, possibly after the user switched roots, so it must not resolve
	// the target through currentCollection().
	renameCol *collection

	folderDel folderDeleteChoice

	confirmOpen  *ui.Signal[bool]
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

	settingsOpen *ui.Signal[bool]
	// settingsSnapshot is the prefs from when the dialog opened; nil after a
	// save. Closing without saving restores it.
	settingsSnapshot *settings.Settings
	lineNumbers      bool
	settingsSection  int // left nav: 0 appearance, 1 network, 2 local, 3 sync, 4 about
	// settingsSectionSig mirrors settingsSection for the view: the dialog's
	// navigation and body follow it, and it is made from the field on first use.
	settingsSectionSig *ui.Signal[int]
	panelOpen          *ui.Signal[bool]
	panel              string // startup panel: "" or "mcp"
	mcpSrv             *mcp.Server
	mcpHTTP            *http.Server
	mcpListener        net.Listener
	mcpOn              bool
	mcpErr             string
	mcpRoots           []string
	mcpWritable        bool
	// mcpReadOnly 是「开了写入也不许写」的集合（名字或目录）。空 = 全部可写。
	mcpReadOnly []string
	// 集合级 Mock 设置弹窗：底栏只做开关，细节都在这里（概览「Mock 设置」进入）。
	// 同步的分层与 Mock 一样：底栏是总览 + 每集合开关，细节在集合概览的「同步设置」。
	syncRoots              map[string]bool
	syncRemoteUpdates      map[string]bool // collection key -> server has newer changes (poll result)
	syncRemoteUpdateCounts map[string]int  // collection key -> approximate count of new server changes
	syncPanelOpen          *ui.Signal[bool]
	mockColOpen            *ui.Signal[bool]
	mockCol                *collection
	mockSelID              string // 正在编辑的请求
	mockEditCode           string
	mockEditDelay          string
	mockEditBody           string
	mcpConfirmOpen         *ui.Signal[bool]
	mcpConfirmTool         string
	mcpConfirmArgs         string
	mcpConfirmCh           chan bool
	// mcpConfirmMu serializes consent dialogs. The server handles requests
	// concurrently, and the dialog state below holds one request at a time.
	mcpConfirmMu       sync.Mutex
	mcpConfirmDeadline time.Time
	placeholderOpen    *ui.Signal[bool]
	// 只读分享：session 持有当前打开的链接，输入框与错误跨帧保留。
	share        *shareSession
	shareOpen    *ui.Signal[bool]
	shareInput   string
	shareErr     string
	shareSection int
	syncOpen     *ui.Signal[bool]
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
	// syncStateMu guards the report/log fields below: concurrent collection
	// syncs run in background goroutines and each records its own result.
	syncStateMu sync.Mutex
	// syncBumpMu serializes syncUIBump: headless tests run collections on their
	// own goroutines with no window to marshal a bump onto, and the signals and
	// fingerprint it writes are not safe for concurrent writes.
	syncBumpMu sync.Mutex
	// syncBindingMu guards the binding fields against the fingerprint's and
	// sidebar's reads while another collection finishes and saves its binding.
	syncBindingMu sync.Mutex
	// syncConflictOpen is the conflict row whose diff is shown, as
	// "<root>|kind:uid"; empty when none is expanded.
	syncConflictOpen string
	// syncRev is bumped whenever something the sync sidebar shows changes (a
	// run starting or ending, a conflict handled, a block folded): the sidebar
	// is rebuilt from it, because the collections, reports and conflict lists it
	// reads are plain fields a once-run view cannot follow. syncFingerprint is
	// the last state the per-frame bridge has seen (see syncStateFingerprint).
	syncRev         *ui.Signal[int]
	syncFingerprint string
	// syncSidebarFold holds the per-collection fold state of the sync
	// sidebar blocks, keyed by root; only blocks with issues can fold.
	syncSidebarFold  map[string]bool
	syncServerDraft  string // binding form values
	syncTokenDraft   string
	syncProjectDraft string
	syncBindMsg      string
	syncTestMsg      string
	syncTestBusy     bool
	// syncProjects caches the server's project list for the binding dropdown.
	syncProjects     []syncing.Project
	syncProjectsKey  string
	syncProjectsErr  string
	syncProjectsBusy bool
	syncPassphrase   string // in-memory passphrase for secret variables
	syncIndexes      map[string]*syncindex.Index
	syncNextPoll     map[string]time.Time // per-collection next update-poll time
	syncInterval     time.Duration        // global poll period override; tests shorten it
	watchCancel      context.CancelFunc
	mcpGrants        map[string]time.Time // group -> 15-minute grant expiry
	mcpConfirmGroup  string
	mcpAuditFilter   string
	mcpAuditLimit    int
	updateURL        string
	grpcMethods      []string
	grpcSchemaMsg    string
	docGenOpen       *ui.Signal[bool]
	docGenReq        *Request
	docGenText       string
	placeholderTitle string
	placeholderBody  string
	codeOpen         *ui.Signal[bool]
	codeLang         string
	codeText         string
	curlOpen         *ui.Signal[bool]
	curlText         string
	bulkOpen         *ui.Signal[bool] // the key/value batch editor
	bulkKey          string           // which table it writes back: query / header
	bulkTitle        string
	bulkText         string
	paletteOpen      *ui.Signal[bool]
	paletteQuery     string
	paletteQuerySig  *ui.Signal[string]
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
	treeMenuOpen map[string]*ui.Signal[bool]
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
	cookieOpen   *ui.Signal[bool]
	// 历史响应对比：两条记录与算好的行级差异。差异在打开时算一次，
	// 不在每帧重算 —— 大响应体上的 LCS 不适合放进渲染循环。
	// 搜索范围：0 正文、1 响应头、2 全部。搜索文本随之拼接，正文高亮只在
	// 范围含正文时启用（否则偏移对不上渲染出来的字符串）。
	findScope int
	diffOpen  *ui.Signal[bool]
	diffFrom  *result
	diffTo    *result
	diffRows  []diffLine
	jobs      *jobs.Queue // background send/import/runner work
	// syncJobs keeps collection syncs off the shared jobs queue so several
	// collections can sync at once without waiting behind send/import work.
	syncJobs *jobs.Queue
}

func newApp(collections []*collection) *app {
	// A backstop, not a target: with a few large documents and responses alive,
	// Go's default goal of twice the live set lets the process reach gigabytes
	// before it collects hard. Two gibibytes is far above ordinary use and still
	// keeps a pathological body from taking the machine down.
	debug.SetMemoryLimit(2 << 30)
	registerUIFont()
	a := &app{
		collections:            collections,
		active:                 -1,
		overview:               true,
		envNames:               map[string]string{},
		mockRoots:              map[string]bool{},
		syncRoots:              map[string]bool{},
		syncRemoteUpdates:      map[string]bool{},
		syncRemoteUpdateCounts: map[string]int{},
		syncLogs:               map[string][]string{},
		lastSyncReports:        map[string]syncReport{},
		syncRunning:            map[string]bool{},
		syncNextPoll:           map[string]time.Time{},
		syncSidebarFold:        map[string]bool{},
		runnerSelected:         map[string]bool{},
		exportSelected:         map[string]bool{},
		docModes:               map[string]int{},
		docSplits:              map[string]float32{},
		scopeStates:            map[string]*ScopeState{},
		scopeExpanded:          map[string]bool{},
		urlHighlight:           true,
		themeSource:            mygo.Theme.Source(),
		sidebarWidth:           appSidebarWidth,
		panePercent:            54,
		paneVertical:           50,
		zoom:                   1.1, // a little larger than 100% on a default 1120px window
		treeOpen:               map[string]bool{},
		treeMenuOpen:           map[string]*ui.Signal[bool]{},
		rootUI:                 map[string]rootUIState{},
		selectedIDs:            map[string]bool{},
		prefs:                  settings.Default(),
		jobs:                   jobs.New(2),
		syncJobs:               jobs.New(8),
		randomTool:             randomDefaults(),
		tabScroll:              ui.NewScrollState(),
	}
	// Every dialog's open state is a signal, so ui.Dialog and ui.Popover
	// follow the handlers that open and close them: the view runs once, so a
	// plain bool could never bring a dialog on screen.
	for _, sig := range []**ui.Signal[bool]{
		&a.settingsOpen, &a.envOpen, &a.envNewOpen, &a.historyOpen, &a.trashOpen,
		&a.transferOpen, &a.syncOpen, &a.syncPanelOpen, &a.mockPanelOpen, &a.mockColOpen,
		&a.aboutOpen, &a.shortcutsOpen, &a.diffOpen, &a.cookieOpen, &a.runnerOpen,
		&a.saveAsOpen, &a.exampleOpen, &a.newDocOpen, &a.newFolderOpen, &a.renameOpen,
		&a.paletteOpen, &a.codeOpen, &a.curlOpen, &a.bulkOpen, &a.docGenOpen,
		&a.shareOpen, &a.placeholderOpen, &a.panelOpen, &a.mcpConfirmOpen, &a.confirmOpen,
	} {
		*sig = ui.NewSignal(false)
	}
	a.folderDel.Open = ui.NewSignal(false)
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

func (a *app) view() {
	// Content zoom: mygo lays the view out at 1/z the size and draws it z
	// times larger, so text and icons stay sharp instead of being upscaled.
	c := ui.Current()
	_ = c
	c.SetZoom(a.zoom)
	applyUIFont()
	a.trackUndo(a.activeRequestTab())
	// Send is Ctrl/Cmd+Enter, as in the desktop client.
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() {
		a.send()
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		a.redoActive()
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		a.undoActive()
	})
	a.autoSaveTick()
	a.autoSyncTick()
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		a.saveActive()
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if !a.paletteOpen.Peek() {
			a.openPalette()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		a.newScratch()
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		a.requestCloseTab(a.active)
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.openSettings()
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if tb := a.activeRequestTab(); tb != nil && tb.Res != nil {
			a.setFindOpen(true)
		}
	})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// The toolbar, the work area and the dialogs are drawn again when the
		// language or the appearance changes: every label is looked up in the
		// language of its build, and the toolbar's theme button names the state
		// the other one is in.
		ui.DynamicOn(a.appearanceSignal().Get, func(string) {
			a.toolbar()
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
				a.activityBar().Style(style.Width(appActivityWidth), style.Height(style.Percent(100)), style.NoShrink(true))
				split := ui.Split(splitSignal(&a.sidebarWidth), func() {
					// The sidebar and the work area are rebuilt whenever the app's
					// revision moves: everything they show — which collection is
					// selected, which tabs are open, which row is lit — lives in plain
					// fields the once-run view cannot follow (see app.uiBump).
					// DynamicOn, not Dynamic: the body is made again when the app's
					// revision moves, and what it reads while it makes its elements
					// (a scroll position, a hover) does not make it again every frame.
					ui.DynamicOn(a.revKey, func([2]int) {
						switch a.activity {
						case activityTools:
							a.toolsSidebar().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0))
						case activitySync:
							a.syncSidebar().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0))
						default:
							a.tree().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0))
						}
					})
				}, func() {
					// Fill the pane's height: without this the column centers its
					// children vertically, leaving a blank band above the tab bar.
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Percent(100)), style.MinWidth(0)).Children(func() {
						ui.DynamicOn(a.revKey, func([2]int) {
							if a.activity == activityTools {
								a.toolWorkspace()
								return
							}
							a.tabBar()
							a.workspace()
						})
					})
				}).Limits(ui.SplitLimits{
					FirstMin: appSidebarMin, FirstMax: appSidebarMax, SecondMin: 360,
				}).Reset(appSidebarWidth).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Label(T("调整集合侧栏宽度"))
				split.OnChange(func() {
					a.prefs.SidebarWidth = a.sidebarWidth
					a.sidebarSaveAt = time.Now().Add(600 * time.Millisecond)

				})
				if !a.sidebarSaveAt.IsZero() && time.Now().After(a.sidebarSaveAt) {
					a.sidebarSaveAt = time.Time{}
					a.saveSettings()
				}
			})
			a.statusBar()
		})
	})
	ui.DynamicOn(a.appearanceSignal().Get, func(string) {
		a.dialogs()
		// After the dialogs so a floating error stays visible over a modal that is
		// still open behind it.
		a.errToastStack()
	})
	// The bridge that carries a write made straight into a plain field over to
	// the signal its view follows; see uiBridge.
	ui.AfterFrame(a.uiBridge)
	// The URL field and the parameter table mirror each other after every
	// frame (0.11 ran syncURLAndParams every frame). The hook is registered on
	// the view itself: put on the URL editor it went when that subtree was
	// rebuilt — adding a row rebuilds the table, not the editor.
	ui.AfterFrame(a.urlParamsTick)
	// A language switch reaches the view at once, not on the next frame: the
	// picker in the settings dialog, and a test calling i18n.SetLang, both go
	// through i18n.
	if !a.langHooked {
		a.langHooked = true
		i18n.OnLangChange(func() {
			a.appearanceSignal().Set(a.appearanceKey())
		})
	}
}

// uiBridge copies a state change that bypassed the app's own setters into the
// signal the view reads. The migration left a good many of these states as
// plain fields (a tab's section, the tree's filter and selection, the dialog
// states that hold a collection or an environment name) whose views follow a
// mirror signal: a handler that goes through the app's setter writes both, but
// older code paths still write the field alone. Running after each frame, this
// notices the difference and sets the signal, so the next frame draws it.
//
// It writes nothing while the two agree, and a signal set to the value it
// already holds asks for no frame, so an idle window stays idle. As the tree,
// the panes and the dialogs grow their own signals this can shrink away.
func (a *app) uiBridge() {
	for _, tb := range a.tabs {
		if tb == nil {
			continue
		}
		if tb.sectionSig != nil && tb.sectionSig.Peek() != tb.Section {
			tb.sectionSig.Set(tb.Section)
		}
		if tb.respSectionSig != nil && tb.respSectionSig.Peek() != tb.RespSection {
			tb.respSectionSig.Set(tb.RespSection)
		}
		if tb.rawSig != nil && tb.rawSig.Peek() != tb.Raw {
			tb.rawSig.Set(tb.Raw)
		}
		if tb.bodyTreeSig != nil && tb.bodyTreeSig.Peek() != tb.BodyTreeOn {
			tb.bodyTreeSig.Set(tb.BodyTreeOn)
		}
		if tb.respSampleTreeSig != nil && tb.respSampleTreeSig.Peek() != tb.RespSampleTreeOn {
			tb.respSampleTreeSig.Set(tb.RespSampleTreeOn)
		}
		// A column width written into the tab's map (it is replaced wholesale by
		// a restore, and by a test) reaches the dividers the same way.
		for k, sig := range tb.colSigs {
			if sig == nil {
				continue
			}
			if p := tb.tableWidths[k]; p != nil {
				if sig.Peek() != *p {
					sig.Set(*p)
				}
				continue
			}
			// The map was replaced (a restored layout, a fresh tab): the width
			// the dividers already show is what the map holds now.
			if tb.tableWidths == nil {
				tb.tableWidths = map[string]*float32{}
			}
			w := sig.Peek()
			tb.tableWidths[k] = &w
		}
	}
	if a.settingsSectionSig != nil && a.settingsSectionSig.Peek() != a.settingsSection {
		a.settingsSectionSig.Set(a.settingsSection)
	}
	if a.filterSig != nil && a.filterSig.Peek() != a.filter {
		a.filterSig.Set(a.filter)
	}
	if a.envShowSecretS != nil && a.envShowSecretS.Peek() != a.envShowSecret {
		a.envShowSecretS.Set(a.envShowSecret)
	}
	for key, sig := range a.envSel {
		if sig == nil {
			continue
		}
		if v, ok := a.envNames[key]; ok && sig.Peek() != v {
			sig.Set(v)
		}
	}
	if a.findOpenSig != nil && a.findOpenSig.Peek() != a.findOpen {
		a.findOpenSig.Set(a.findOpen)
	}
	if a.findTextSig != nil && a.findTextSig.Peek() != a.findText {
		a.findTextSig.Set(a.findText)
	}
	if a.findIndexSig != nil && a.findIndexSig.Peek() != a.findIndex {
		a.findIndexSig.Set(a.findIndex)
	}
	if a.syncServerSig != nil && a.syncServerSig.Peek() != a.syncServerDraft {
		a.syncServerSig.Set(a.syncServerDraft)
		a.touchSyncForm()
	}
	if a.syncTokenSig != nil && a.syncTokenSig.Peek() != a.syncTokenDraft {
		a.syncTokenSig.Set(a.syncTokenDraft)
		a.touchSyncForm()
	}
	if a.insecureSig != nil && a.insecureSig.Peek() != a.prefs.InsecureSSL {
		a.insecureSig.Set(a.prefs.InsecureSSL)
	}
	if key := a.appearanceKey(); a.appearanceSig != nil && a.appearanceSig.Peek() != key {
		a.appearanceSig.Set(key)
	}
	// The sync sidebar reads a good deal of state kept in plain maps (which
	// roots take part, which collection is running, what the server reported):
	// a change to any of it only needs the sidebar rebuilt, so the state is
	// fingerprinted and the sidebar's revision bumped when it moves.
	if fp := a.syncStateFingerprint(); fp != a.syncFingerprint {
		first := a.syncFingerprint == ""
		a.syncFingerprint = fp
		// The first observation only records what the view was built from: a
		// rebuild here would replace the elements mid-click, and the release
		// would land on a node that is no longer the pressed one.
		if !first {
			a.syncUIBump()
		}
	}
}

// syncStateFingerprint is a cheap signature of the state the sync sidebar and
// the activity bar's sync badge show. It reads only what lives in memory, not
// the conflict lists, which walk the collection's files.
func (a *app) syncStateFingerprint() string {
	var b strings.Builder
	for _, col := range a.collections {
		if col == nil {
			continue
		}
		key := mockRootKey(col)
		b.WriteString(key)
		if a.syncRootEnabled(col) {
			b.WriteString("|on")
		} else {
			b.WriteString("|off")
		}
		if a.syncIsRunning(col) {
			b.WriteString("|run")
		}
		a.syncBindingMu.Lock()
		bound, readOnly := col.Binding.IsBound(), col.Binding.IsReadOnly()
		a.syncBindingMu.Unlock()
		if bound {
			b.WriteString("|bound")
			if readOnly {
				b.WriteString("|ro")
			}
		}
		b.WriteString(strconv.Itoa(a.syncRemoteUpdateCount(col)))
		// The report map is written by background runs under syncStateMu.
		a.syncStateMu.Lock()
		rep, ok := a.lastSyncReports[key]
		a.syncStateMu.Unlock()
		if ok {
			b.WriteString("|r")
			b.WriteString(strconv.Itoa(rep.Conflicts))
			b.WriteString(strconv.Itoa(len(rep.Errors)))
			b.WriteString(rep.At.String())
		}
		b.WriteString(";")
	}
	if a.syncSidebarFold != nil {
		keys := make([]string, 0, len(a.syncSidebarFold))
		for k := range a.syncSidebarFold {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(k)
			if a.syncSidebarFold[k] {
				b.WriteString("|fold")
			}
			b.WriteString(";")
		}
	}
	return b.String()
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
