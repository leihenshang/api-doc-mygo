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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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

// uiRevSignal is the app-wide revision the sidebar and the work area rebuild
// from. The migration moved the state that drives them (selection, open tabs,
// filters, fold state) out of a per-frame render loop and into plain fields,
// so a handler that changes them has to say so: uiBump is that notice.
//
// The long-term shape is per-field signals (the dialogs, the settings sections
// and the env manager already work that way); this revision is the bridge that
// keeps navigation working until the tree, tab strip and panes are converted.
func (a *app) uiRevSignal() *ui.Signal[int] {
	if a.uiRev == nil {
		a.uiRev = ui.NewSignal(0)
	}
	return a.uiRev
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
	matches := findMatches(a.responseSearchText(), a.findText, a.findCase, a.findRegex)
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

// revKey is what the sidebar and the work area are rebuilt from: the app's
// revision and the sync surfaces' own.
func (a *app) revKey() [2]int {
	return [2]int{a.uiRevSignal().Get(), a.syncRevSignal().Get()}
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

// uiBump tells the sidebar and the work area that what they show has changed.
// Call it from handlers, on the window's thread.
func (a *app) uiBump() {
	rev := a.uiRevSignal()
	rev.Set(rev.Peek() + 1)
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
	a.statusMu.Lock()
	before := len(a.errToasts)
	a.setStatusLocked(s, err)
	grew := len(a.errToasts) != before
	a.statusMu.Unlock()
	if grew {
		a.toastBump()
	}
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
	defer a.statusMu.Unlock()
	a.pushErrorToastLocked(msg)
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
	sig := a.toastSignal()
	sig.Set(sig.Peek() + 1)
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
	a.remember()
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
	// TODO(mygo 1.0): this handler changes a.findOpen, a.findFocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
				// TODO(mygo 1.0): ui.Split takes a signal in 1.0, not a pointer: keep a.sidebarWidth in a *ui.Signal and pass it
				// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
				// TODO(mygo 1.0): SplitLimits is a split's .Limits in 1.0, called before Style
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
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
		if col.Binding.IsBound() {
			b.WriteString("|bound")
			if col.Binding.IsReadOnly() {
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep tb.paneVertical in a *ui.Signal and pass it
		// TODO(mygo 1.0): SplitLimits is a split's .Limits in 1.0, called before Style
		ui.SplitVerticalPercent(splitSignal(&tb.paneVertical), request, response).
			Limits(ui.SplitLimits{FirstMin: 120, SecondMin: 160}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
		return
	}
	tb.panePercent = pct
	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep tb.panePercent in a *ui.Signal and pass it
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tb.splitVertical || narrow {
			if narrow && v == 50 {
				v = 45
			}
			tb.paneVertical = v
			// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep tb.paneVertical in a *ui.Signal and pass it
			// TODO(mygo 1.0): SplitLimits is a split's .Limits in 1.0, called before Style
			ui.SplitVerticalPercent(splitSignal(&tb.paneVertical), request, response).
				Limits(ui.SplitLimits{FirstMin: 100, SecondMin: 120}).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0))
			return
		}
		tb.panePercent = pct
		// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep tb.panePercent in a *ui.Signal and pass it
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
