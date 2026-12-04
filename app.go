package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"api-doc-mygo/internal/jobs"
	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/settings"
	"api-doc-mygo/internal/syncindex"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const mockAddr = "127.0.0.1:2027"

// setThemeSource is a variable so headless UI tests can observe appearance
// changes without driving mygo's real main loop.
var setThemeSource = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }

// app holds all state the window draws. It is read and changed on the main
// thread; send results come back through Window.Update.
type app struct {
	win           *mygo.Window
	collections   []*collection
	activeCol     int // index into collections shown by the top bar
	tabs          []*tab
	active        int
	overview      bool   // overview tab selected instead of activeTab
	tabScrollSeq  int    // tab to reveal in the strip on the next build
	tabAction     func() // close/reorder requested while the strip is built
	seq           int
	selected      string             // ID of the request selected in the tree
	selectedIDs   map[string]bool    // multi-select keys: req|id / doc|path
	envNames      map[string]string  // collection name -> selected env
	docModes      map[string]int     // document ID -> editor mode
	docSplits     map[string]float32 // document ID -> split position
	filter        string
	rootUI        map[string]rootUIState // per-root filter/selected snapshot
	status        string
	statusErr     bool
	mock          *mockServer
	mockOn        bool
	mockErr       string
	mockAddr      string
	mockPanelOpen bool
	mockRoots     map[string]bool

	history         []*result
	historyFilter   string
	historySelected int
	historyAllRoots bool // show rows from every root instead of the active one
	envOpen         bool
	envKey          string // collection name of the env being edited
	envDraftName    string
	envDraftVal     string
	envNewName      string
	envRenameName   string
	envShowSecret   bool
	historyOpen     bool
	trashOpen       bool
	transferOpen    bool
	transferMode    string
	transferPath    string
	transferFormat  string
	exportSelected  map[string]bool
	exportScope     string
	importFormat    string
	transferFolder  string
	transferMsg     string
	runnerOpen      bool
	runnerSelected  map[string]bool
	runnerRecords   []runnerRecord
	runnerRunning   bool
	runnerStopped   bool
	runnerTotal     int
	runnerDone      int
	runnerCancel    context.CancelFunc
	newColOpen      bool
	newColName      string
	newColDir       string
	saveAsOpen      bool
	saveAsName      string
	newDocOpen      bool
	newDocName      string
	newDocFolder    string
	newDocLoc       string // dialog's selected location label (maps back to folder)
	aboutOpen       bool
	aboutStatus     string
	shortcutsOpen   bool

	newFolderOpen   bool
	newFolderName   string
	newFolderParent string // "" = collection root

	renameOpen bool
	renameKind string // request / doc
	renameID   string
	renameName string

	confirmOpen  bool
	confirmTitle string
	confirmText  string
	confirmRun   func()
	confirmOK    string

	findOpen  bool
	findText  string
	findCase  bool
	findRegex bool
	findIndex int

	settingsOpen       bool
	lineNumbers        bool
	settingsSection    int // left nav: 0 appearance, 1 network, 2 local, 3 sync, 4 MCP, 5 about
	panelOpen          bool
	panel              string // startup panel: "" or "mcp"
	mcpSrv             *mcp.Server
	mcpHTTP            *http.Server
	mcpListener        net.Listener
	mcpOn              bool
	mcpErr             string
	mcpRoots           []string
	mcpWritable        bool
	mcpSection         int
	mcpConfirmOpen     bool
	mcpConfirmTool     string
	mcpConfirmArgs     string
	mcpConfirmCh       chan bool
	mcpConfirmDeadline time.Time
	placeholderOpen    bool
	// 只读分享：session 持有当前打开的链接，输入框与错误跨帧保留。
	share            *shareSession
	shareOpen        bool
	shareInput       string
	shareErr         string
	shareSection     int
	syncOpen         bool
	syncLastCheck    time.Time
	syncLog          []string    // newest run summaries, shown in the sync panel
	lastSyncReport   *syncReport // report card of the last run
	syncBusy         bool        // a run is in flight
	syncServerDraft  string      // binding form values
	syncTokenDraft   string
	syncProjectDraft string
	syncModeDraft    string
	syncAdding       bool // the bind form is adding a source, not rebinding the active one
	syncBindMsg      string
	syncPassphrase   string // in-memory passphrase for secret variables
	syncIndexes      map[string]*syncindex.Index
	nextAutoSync     time.Time     // next automatic run for auto/mirror roots
	syncInterval     time.Duration // auto-sync period; tests shorten it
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
	fieldMapOpen     bool
	fieldMapDraft    []fieldMapping
	placeholderTitle string
	placeholderBody  string
	codeOpen         bool
	codeLang         string
	codeText         string
	curlOpen         bool
	curlText         string
	reqSettingsOpen  bool
	paletteOpen      bool
	paletteQuery     string
	paletteSelected  int
	titlebarMode     string    // -titlebar flag value, shown in settings
	lastSaved        time.Time // last successful write, shown in the status bar
	persist          bool      // remember the opened collections (real app only)
	zoom             float32   // content zoom, applied with Context.SetZoom

	urlHighlight  bool             // experimental: inline {{var}} highlighting in the URL field
	themeSource   mygo.ThemeSource // appearance override used by the toolbar toggle
	panePercent   float32          // request pane width, draggable via the splitter
	paneVertical  float32          // request pane height in vertical split
	splitVertical bool             // request above response instead of side by side
	tray          *mygo.Tray       // native notification-area icon, toggled from the toolbar
	treeOpen      map[string]bool  // tree branches the user collapsed (absent = open)
	dragHoverKey  string
	dragHoverAt   time.Time
	prefs         settings.Settings // settings.json, loaded by main or defaults in tests
	client        *http.Client      // shared cookie jar, proxy and mTLS settings
	cookies       *cookieJar
	cookieOpen    bool
	jobs          *jobs.Queue // background send/import/runner work
}

func newApp(collections []*collection) *app {
	a := &app{
		collections:    collections,
		active:         -1,
		overview:       true,
		envNames:       map[string]string{},
		mockAddr:       mockAddr,
		mockRoots:      map[string]bool{},
		runnerSelected: map[string]bool{},
		exportSelected: map[string]bool{},
		docModes:       map[string]int{},
		docSplits:      map[string]float32{},
		urlHighlight:   true,
		themeSource:    mygo.Theme.Source(),
		panePercent:    54,
		paneVertical:   50,
		zoom:           1.1, // a little larger than 100% on a default 1120px window
		treeOpen:       map[string]bool{},
		rootUI:         map[string]rootUIState{},
		selectedIDs:    map[string]bool{},
		prefs:          settings.Default(),
		jobs:           jobs.New(2),
	}
	a.client, _ = newHTTPClient(a.prefs)
	setMaxResponseMiB(a.prefs.MaxResponseMB())
	mdDefaultMode = mdModeFromName(a.prefs.MdEditorMode)
	if a.client != nil {
		a.cookies, _ = a.client.Jar.(*cookieJar)
	}
	if a.cookies == nil {
		a.cookies = newCookieJar(!a.prefs.NoCookiePersist)
	}
	for _, c := range collections {
		if len(c.EnvOrder) > 0 {
			a.envNames[c.Name] = c.EnvOrder[0]
		}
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

func (a *app) currentEnv() *environment {
	c := a.currentCollection()
	if c == nil {
		return nil
	}
	return c.Envs[a.envNames[c.Name]]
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

func (a *app) setStatus(s string, err bool) {
	a.status, a.statusErr = s, err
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

func (a *app) openRequest(r *Request) {
	if r.ReadOnly {
		if a.share != nil {
			a.share.Sel, a.share.SelD = r, nil
			a.shareSection = 0
			a.overview = false
		}
		return
	}
	for i, t := range a.tabs {
		if t.Req != nil && t.Req.ID != "" && t.Req.ID == r.ID {
			a.active = i
			a.tabScrollSeq = t.Seq
			return
		}
	}
	a.seq++
	draft := r.clone()
	draft.ID = r.ID
	if saved := loadDraft(a.currentCollection(), r.ID); saved != nil {
		draft = saved
		draft.ID = r.ID
		a.setStatus(T("已恢复草稿 ")+displayName(r), false)
	}
	draft.Examples = loadResponseExamples(a.currentCollection(), draft)
	a.tabs = append(a.tabs, &tab{Req: draft, Section: 0, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.selected = r.ID
	a.setStatus(T("已打开 ")+displayName(r), false)
}

// openDoc opens a markdown document in a tab. An already-open document is
// reused rather than duplicated, matching how request tabs work.
func (a *app) openDoc(d *mdDoc) {
	if d == nil {
		return
	}
	if d.ReadOnly {
		if a.share != nil {
			a.share.SelD, a.share.Sel = d, nil
			a.overview = false
		}
		return
	}
	for i, t := range a.tabs {
		if t.isDoc() && t.Doc.ID == d.ID {
			a.active = i
			a.tabScrollSeq = t.Seq
			return
		}
	}
	a.seq++
	ed := newMDEditor(d.Content)
	if col := a.currentCollection(); col != nil {
		ed.setImageLoader(docImageLoader(col, d.Path))
	}
	var tb *tab
	ed.onEdit = func() {
		if tb != nil {
			tb.Dirty = true
			tb.lastEdit = time.Now()
		}
	}
	ed.onLayout = func(mode int, split float32) {
		a.docModes[d.ID] = mode
		a.docSplits[d.ID] = split
		a.remember()
	}
	ed.onImage = func(data []byte) (string, error) {
		return a.attachPastedImage(tb, data)
	}
	if mode, ok := a.docModes[d.ID]; ok && mode >= 0 && mode < len(modeLabels()) {
		ed.mode, ed.lastMode = mode, mode
	}
	if split, ok := a.docSplits[d.ID]; ok && split >= 10 && split <= 90 {
		ed.splitPercent = split
	} else if a.prefs.DocSplit >= 10 && a.prefs.DocSplit <= 90 {
		ed.splitPercent = a.prefs.DocSplit
	}
	tb = &tab{Doc: d, Md: ed, Seq: a.seq}
	a.tabs = append(a.tabs, tb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.selected = d.ID
	a.setStatus(T("已打开文档 ")+d.Name, false)
}

// closeTab removes a tab; document drafts that are dirty are still discarded
// here (the save button is explicit in this verification build).
func (a *app) closeTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	switch {
	case len(a.tabs) == 0:
		a.active = -1
		a.overview = true
		a.tabScrollSeq = 0
		return
	case i < a.active:
		a.active-- // the same tab stays active, one place left
	case a.active >= len(a.tabs):
		a.active = len(a.tabs) - 1
	}
	if a.active >= 0 {
		a.tabScrollSeq = a.tabs[a.active].Seq
	}
}

func (a *app) newScratch() {
	a.seq++
	r := newRequest()
	r.Name = fmt.Sprintf(T("临时请求 %d"), a.seq)
	r.ID = ""
	seedRequestDefaults(a.currentCollection(), r)
	a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.setStatus(T("临时请求不会落盘，用「另存为」保存"), false)
}

// send runs the active request. With a window it runs in a goroutine so the
// main thread keeps drawing; ui.Tester has no window, so tests run inline.
func (a *app) send() {
	t := a.activeRequestTab()
	if t == nil {
		a.setStatus(T("请先打开一个请求"), true)
		return
	}
	if t.Sending {
		return
	}
	t.Sending = true
	t.Res = nil
	t.StreamEvents = nil
	ctx, cancel := context.WithCancel(context.Background())
	t.sendCancel = cancel
	seq := t.Seq
	r := t.Req.clone()
	// The root is fixed now: the environment and collection defaults used by
	// this send come from it, even if the user switches roots while it runs.
	root, rootName := r.Root, ""
	if col := a.currentCollection(); col != nil {
		if root == "" {
			root = col.Dir
		}
		if col.Dir == root || root == "" {
			rootName = col.Name
		}
	}
	if rootName == "" {
		rootName = a.collectionNameByDir(root)
	}
	if r.TimeoutSec <= 0 {
		r.TimeoutSec = a.prefs.TimeoutSec
	}
	env := a.currentEnv()
	emit := func(ev StreamEvent) {
		apply := func() {
			if target := a.tabBySeq(seq); target != nil {
				target.StreamEvents = append(target.StreamEvents, ev)
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	do := func() {
		defer cancel()
		var res *result
		switch r.Kind {
		case "grpc":
			res = a.sendGRPC(ctx, r, env)
		case "sse":
			res = sendSSE(ctx, r, env, a.client, emit)
		case "websocket":
			res = sendWebSocket(ctx, r, env, emit)
		default:
			res = send(ctx, r, env, a.client)
		}
		apply := func() {
			// The user may have closed or reordered tabs while the request
			// was in flight; Seq is the stable identity, not the slice index.
			target := a.tabBySeq(seq)
			if target == nil {
				return
			}
			if res != nil {
				res.Root, res.RootName = root, rootName
				res.ReqID, res.ReqName = r.ID, r.Name
			}
			target.Sending = false
			target.sendCancel = nil
			target.Res = res
			if res.Err != nil {
				a.setStatus(res.Err.Error(), true)
			} else {
				a.setStatus(res.summary(), false)
				a.addHistory(res)
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.jobs.Go(do)
	} else {
		do()
	}
}

func (a *app) saveActive() {
	t := a.activeTab()
	if t == nil {
		return
	}
	msg, err := a.saveTab(t)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.lastSaved = time.Now()
	a.setStatus(msg, false)
}

// saveTab writes one tab to disk and clears its dirty marker. The caller
// decides whether to report the message, so save-all can summarize once.
func (a *app) saveTab(t *tab) (string, error) {
	if t == nil {
		return "", errors.New(T("当前标签没有可保存的请求"))
	}
	if t.isDoc() {
		c := a.currentCollection()
		if c == nil || c.Dir == "" {
			return "", errors.New(T("文档没有关联的磁盘集合，无法保存"))
		}
		if t.Md != nil {
			t.Doc.Content = t.Md.currentSource()
		}
		if err := saveDoc(c, t.Doc); err != nil {
			return "", err
		}
		if t.Md != nil {
			t.Md.dirty = false
			t.Md.status = T("已保存")
		}
		t.Dirty = false
		return T("已保存文档 ") + t.Doc.Name, nil
	}
	if t.Req == nil {
		return "", errors.New(T("当前标签没有可保存的请求"))
	}
	if t.Req.ID == "" {
		return "", errors.New(T("临时请求没有落盘路径，请用「另存为」保存"))
	}
	if err := saveRequest(a.currentCollection(), t.Req); err != nil {
		return "", err
	}
	deleteDraft(a.currentCollection(), t.Req.ID)
	t.Dirty = false
	return T("已保存 ") + t.Req.Name, nil
}

// saveActiveDoc is the MD editor's save callback; saveTab already syncs the
// editor source, so this stays a thin status wrapper.
func (a *app) saveActiveDoc() {
	t := a.activeTab()
	if t == nil || !t.isDoc() {
		return
	}
	msg, err := a.saveTab(t)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.lastSaved = time.Now()
	a.setStatus(msg, false)
}

// saveAll saves every dirty tab once, skipping scratch requests that have no
// on-disk ID. It reports one summary instead of one status per tab.
func (a *app) saveAll() {
	saved, skipped, failed := 0, 0, 0
	var firstErr error
	for _, t := range a.tabs {
		if t == nil || !t.Dirty {
			continue
		}
		if !t.isDoc() && (t.Req == nil || t.Req.ID == "") {
			skipped++
			continue
		}
		if _, err := a.saveTab(t); err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		saved++
	}
	if saved > 0 {
		a.lastSaved = time.Now()
	}
	switch {
	case failed > 0:
		a.setStatus(fmt.Sprintf(T("保存 %d 个，失败 %d 个：%v"), saved, failed, firstErr), true)
	case saved == 0 && skipped > 0:
		a.setStatus(T("临时请求未保存，请用「另存为」"), true)
	case saved == 0:
		a.setStatus(T("没有需要保存的标签"), false)
	default:
		a.setStatus(fmt.Sprintf(T("已保存 %d 个标签"), saved), false)
	}
}

// newDocAt creates a document from a tree node and opens it in the editor.
// folder "" = docs/, "." = collection root.
func (a *app) newDocAt(folder, name string) {
	c := a.currentCollection()
	if c == nil {
		a.setStatus(T("请先打开一个集合"), true)
		return
	}
	d, err := createDoc(c, folder, name)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.newDocOpen = false
	a.newDocName = ""
	a.setStatus(T("已新建文档 ")+d.Name, false)
	a.openDoc(d)
}

func (a *app) saveAs(name string) {
	t := a.activeRequestTab()
	c := a.currentCollection()
	if t == nil || c == nil || c.Dir == "" {
		a.setStatus(T("请先打开一个磁盘集合里的请求再另存为"), true)
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		a.setStatus(T("名称不能为空"), true)
		return
	}
	folder := strings.TrimSpace(strings.Split(t.Req.Folder, "/")[0])
	dir := c.Dir
	if folder != "" {
		dir = filepath.Join(dir, filepath.FromSlash(folder))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	r := t.Req.clone()
	r.Name = name
	r.ID = filepath.ToSlash(filepath.Join(filepath.Base(dir), name+".yml"))
	if folder == "" {
		r.ID = name + ".yml"
	}
	path := filepath.Join(dir, name+".yml")
	if _, err := os.Stat(path); err == nil {
		r.ID = nextAvailableID(dir, name, folder)
	}
	t.Req = r
	if err := saveRequest(c, r); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	t.Dirty = false
	a.lastSaved = time.Now()
	a.saveAsOpen = false
	a.setStatus(T("已另存为 ")+r.Name, false)
}

func nextAvailableID(dir, name, folder string) string {
	for i := 2; ; i++ {
		id := fmt.Sprintf("%s-%d.yml", name, i)
		if _, err := os.Stat(filepath.Join(dir, id)); err != nil {
			if folder != "" {
				return folder + "/" + id
			}
			return id
		}
	}
}

// openRenameRequest and openRenameDoc fill the shared rename dialog. Renaming
// edits the file on disk, so it only works for collections loaded from disk.
func (a *app) openRenameRequest(r *Request) {
	if r == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "request", r.ID, r.Name
	a.renameOpen = true
}

func (a *app) openRenameDoc(d *mdDoc) {
	if d == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "doc", d.ID, d.Name
	a.renameOpen = true
}

func (a *app) openRenameFolder(f *folder) {
	if f == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "folder", f.Path, f.Name
	a.renameOpen = true
}

func (a *app) confirmDeleteFolder(f *folder) {
	if f == nil {
		return
	}
	path := f.Path
	a.confirmTitle = T("删除分组")
	a.confirmText = T("将把「") + f.Name + T("」移动到 .trash，可从回收站恢复。")
	a.confirmOK = T("删除分组")
	a.confirmRun = func() { a.deleteFolderAt(path) }
	a.confirmOpen = true
}

func (a *app) deleteFolderAt(path string) {
	c := a.currentCollection()
	f := findFolder(c, path)
	if f == nil {
		a.setStatus(T("分组已不存在"), true)
		return
	}
	trash, err := deleteFolder(c, f)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool {
		return !(t.Req != nil && strings.HasPrefix(t.Req.ID, path+"/")) &&
			!(t.Doc != nil && strings.HasPrefix(t.Doc.Path, path+"/"))
	})
	a.selected = ""
	a.reloadCollection(c)
	a.setStatus(T("已移动分组到回收站 ")+trash, false)
}

// newFolderAt creates a real folder (with folder.yml) under parent, then
// reloads the collection and expands the parent so the new node is visible.
func (a *app) newFolderAt(parent string) {
	name := strings.TrimSpace(a.newFolderName)
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("请先打开磁盘集合再新建分组"), true)
		return
	}
	rel, err := createFolder(c, parent, name)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.newFolderOpen = false
	a.newFolderName = ""
	a.reloadCollection(c)
	if col := a.currentCollection(); col != nil {
		if parent != "" {
			a.setBranchOpen(folderKey(col, &folder{Path: parent}), true)
		}
		a.setBranchOpen(folderKey(col, &folder{Path: rel}), true)
	}
	a.setStatus(T("已新建分组 ")+rel, false)
}

func (a *app) applyRename() {
	name := strings.TrimSpace(a.renameName)
	if name == "" {
		a.setStatus(T("名称不能为空"), true)
		return
	}
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("内置示例集合不能重命名，请先打开磁盘集合"), true)
		return
	}
	switch a.renameKind {
	case "request":
		r := findRequest(c, a.renameID)
		if r == nil {
			a.setStatus(T("请求已不存在"), true)
			return
		}
		if err := renameRequestFile(c, r, name); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.dropTabs(func(t *tab) bool { return t.Req == nil || t.Req.ID != a.renameID })
	case "doc":
		d := findDoc(c, a.renameID)
		if d == nil {
			a.setStatus(T("文档已不存在"), true)
			return
		}
		if err := renameDocFile(c, d, name); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.dropTabs(func(t *tab) bool { return t.Doc == nil || t.Doc.ID != a.renameID })
	case "folder":
		f := findFolder(c, a.renameID)
		if f == nil {
			a.setStatus(T("分组已不存在"), true)
			return
		}
		newRel, err := renameFolder(c, f, name)
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		old := a.renameID
		for _, t := range a.tabs {
			if t.Req != nil && strings.HasPrefix(t.Req.ID, old+"/") {
				t.Req.ID = newRel + strings.TrimPrefix(t.Req.ID, old)
				t.Req.Folder = filepath.ToSlash(filepath.Dir(filepath.FromSlash(t.Req.ID)))
			}
			if t.Doc != nil && strings.HasPrefix(t.Doc.Path, old+"/") {
				t.Doc.Path = newRel + strings.TrimPrefix(t.Doc.Path, old)
				t.Doc.Folder = filepath.ToSlash(filepath.Dir(filepath.FromSlash(t.Doc.Path)))
			}
		}
		if strings.HasPrefix(a.selected, old+"/") {
			a.selected = newRel + strings.TrimPrefix(a.selected, old)
		}
	default:
		a.setStatus(T("没有可重命名的条目"), true)
		return
	}
	a.renameOpen = false
	a.reloadCollection(c)
	a.setStatus(T("已重命名为 ")+name, false)
}

// dropTabs removes every tab keep rejects and keeps the active index valid.
func (a *app) dropTabs(keep func(*tab) bool) {
	out := a.tabs[:0]
	for _, t := range a.tabs {
		if keep(t) {
			out = append(out, t)
		}
	}
	a.tabs = out
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active >= 0 && a.active < len(a.tabs) {
		a.tabScrollSeq = a.tabs[a.active].Seq
	}
}

func (a *app) confirmDeleteRequest(r *Request) {
	if r == nil {
		return
	}
	id := r.ID
	a.confirmTitle = T("删除请求")
	a.confirmText = fmt.Sprintf(T("将从磁盘删除「%s」，无法撤销。"), displayName(r))
	a.confirmRun = func() { a.deleteRequest(id) }
	a.confirmOpen = true
}

func (a *app) deleteRequest(id string) {
	c := a.currentCollection()
	r := findRequest(c, id)
	if r == nil {
		a.setStatus(T("请求已不存在"), true)
		return
	}
	if err := deleteRequestFile(c, r); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool { return t.Req == nil || t.Req.ID != id })
	a.reloadCollection(c)
	a.setStatus(T("已删除 ")+displayName(r), false)
}

func (a *app) confirmDeleteDoc(d *mdDoc) {
	if d == nil {
		return
	}
	id := d.ID
	a.confirmTitle = T("删除文档")
	a.confirmText = fmt.Sprintf(T("将从磁盘删除「%s」，无法撤销。"), d.Name)
	a.confirmRun = func() { a.deleteDoc(id) }
	a.confirmOpen = true
}

func (a *app) deleteDoc(id string) {
	c := a.currentCollection()
	d := findDoc(c, id)
	if d == nil {
		a.setStatus(T("文档已不存在"), true)
		return
	}
	name := d.Name
	if err := deleteDocFile(c, d); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool { return t.Doc == nil || t.Doc.ID != id })
	a.reloadCollection(c)
	a.setStatus(T("已删除文档 ")+name, false)
}

func (a *app) addCollection(dir string) {
	c, err := loadCollection(dir)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	for _, existing := range a.collections {
		if existing.Dir == c.Dir {
			a.setStatus(T("这个集合已经打开"), true)
			return
		}
	}
	a.saveRootUI()
	a.collections = append(a.collections, c)
	a.activeCol = len(a.collections) - 1
	a.syncMockRoutes()
	a.restoreRootUI()
	if len(c.EnvOrder) > 0 {
		a.envNames[c.Name] = c.EnvOrder[0]
	}
	a.newColOpen = false
	a.remember()
	a.setStatus(T("已打开集合 ")+c.Name, false)
}

func (a *app) toggleMock() {
	if a.mockOn {
		if a.mock != nil {
			_ = a.mock.Close()
		}
		a.mockOn = false
		a.prefs.MockEnabled = false
		a.saveSettings()
		a.setStatus(T("本地 Mock 服务已停止"), false)
		return
	}
	addr := strings.TrimSpace(a.mockAddr)
	if addr == "" {
		addr = mockAddr
	}
	a.mock = newMockServer(addr)
	a.mock.setRoutes(mockRoutesFromCollections(a.mockEnabledCollections()))
	if err := a.mock.Start(); err != nil {
		a.mockErr = err.Error()
		a.setStatus(T("Mock 启动失败：")+err.Error(), true)
		return
	}
	a.mockErr = ""
	a.mockOn = true
	a.prefs.MockAddr = addr
	a.prefs.MockEnabled = true
	a.saveSettings()
	a.setStatus(T("本地 Mock 服务已启动：")+addr, false)
}

func (a *app) view(c *ui.Context) {
	// Content zoom: mygo lays the view out at 1/z the size and draws it z
	// times larger, so text and icons stay sharp instead of being upscaled.
	c.SetZoom(a.zoom)
	t := c.Theme()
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
		a.settingsOpen = true
	}
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		if tb := a.activeRequestTab(); tb != nil && tb.Res != nil {
			a.findOpen = true
		}
	}
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c)
		ui.Row(c).Fill().MinHeight(0).Children(func() {
			a.tree(c).Width(appSidebarWidth).MaxWidth(appSidebarWidth).MinWidth(appSidebarMin).Shrink(0).HeightPercent(100)
			ui.Box(c).Width(1).HeightPercent(100).Background(t.Border)
			// Fill the row's height: without this the row centers its children
			// vertically, leaving a large blank band above the tab bar.
			ui.Column(c).Grow(1).MinWidth(0).HeightPercent(100).Children(func() {
				a.tabBar(c)
				a.workspace(c)
			})
		})
		a.statusBar(c)
	})
	a.dialogs(c)
}

// Top bar: the brand block is fixed to the sidebar's width, then the
// collection / environment / search chips the desktop client merged into its
// title bar, and finally the appearance and window actions.
const (
	appBrand   = "api-doc-mygo"
	appVersion = "v0.1.0"

	// appNarrowWidth is where the layout stops trying to fit side by side.
	// Below it the request row (method, URL, four buttons) cannot share a line
	// with the response pane, so the panes stack and the request actions move
	// to their own row. 860 leaves the 252-wide tree plus two usable panes.
	appNarrowWidth = 860
)

func (a *app) toolbar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	row := ui.Row(c).Height(appToolbarHeight).
		Padding(0, 6+bar.Right, 0, bar.Left).
		Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		Background(t.Background)
	row.DragWindow()
	row.Children(func() {
		a.brandBlock(c)
		a.collectionChip(c)
		a.envChip(c)
		a.searchChip(c)
		ui.Spacer(c).Grow(1)
		if a.topbarIcon(c, iconLayers, T("分栏"), T("切换请求/响应分栏方向")).Clicked() {
			a.toggleSplit()
		}
		a.themeButton(c)
		if a.topbarIcon(c, iconGear, T("设置"), T("设置")).Clicked() {
			a.settingsOpen = true
		}
		more := a.topbarIcon(c, iconMore, T("更多"), T("更多"))
		more.PopoverMenuButton(func(m *ui.Menu) { a.moreMenu(m) })
	})
}

func (a *app) brandBlock(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Width(252).PaddingStart(13).Gap(7).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Icon(c, iconBrand).FontSize(15).TextColor(t.Accent).Shrink(0)
		ui.Text(c, appBrand).FontSize(13.5).FontWeight(600).SingleLine()
		ui.Text(c, appVersion).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		ui.Spacer(c).Grow(1)
	})
}

// chipBase is the bordered 28px control shared by the collection,
// environment and search chips.
func (a *app) chipBase(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(appControlHeight).Padding(0, 8).Radius(appControlRadius).Gap(6).
		Border(1, t.Border).Background(t.Surface).Shrink(1)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	return b
}

func (a *app) collectionChip(c *ui.Context) {
	t := c.Theme()
	name := T("打开集合")
	if col := a.currentCollection(); col != nil {
		name = col.Name
	}
	b := a.chipBase(c, T("切换集合"))
	b.Children(func() {
		ui.Icon(c, iconLayers).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, name).FontSize(12.5).SingleLine().Tooltip(name).MaxWidth(150)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted).Rotate(90).Shrink(0)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, col := range a.collections {
			label := col.Name
			if i == a.activeCol {
				label = "● " + label
			}
			if m.Item(label).Chosen() {
				a.setActiveCollection(i)
			}
		}
		m.Separator()
		for _, dir := range a.prefs.RecentCollections {
			if len(a.collections) >= 8 {
				break
			}
			seen := false
			for _, col := range a.collections {
				if col.Dir == dir {
					seen = true
					break
				}
			}
			if seen {
				continue
			}
			if m.Item(T("最近：") + filepath.Base(dir)).Chosen() {
				a.addCollection(dir)
			}
		}
		if m.Item(T("新建集合…")).Chosen() {
			a.newColOpen = true
			if a.newColDir == "" {
				a.newColDir, _ = os.Getwd()
			}
		}
		if m.Item(T("打开集合…")).Chosen() {
			a.chooseCollectionDir(nil)
		}
		if m.Item(T("关闭当前集合")).Disabled(len(a.collections) <= 1).Chosen() {
			if col := a.currentCollection(); col != nil {
				a.askCloseCollection(col)
			}
		}
	})
}

func (a *app) envChip(c *ui.Context) {
	t := c.Theme()
	name := T("无环境")
	if e := a.currentEnv(); e != nil {
		name = e.Name
	}
	b := a.chipBase(c, T("环境设置"))
	b.Children(func() {
		ui.Icon(c, iconGlobe).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, name).FontSize(12.5).SingleLine().Tooltip(name).MaxWidth(120)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted).Rotate(90).Shrink(0)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		col := a.currentCollection()
		if col == nil {
			m.Item(T("没有打开的集合")).Disabled(true)
			return
		}
		if len(col.EnvOrder) == 0 {
			m.Item(T("没有环境")).Disabled(true)
		}
		for _, env := range col.EnvOrder {
			label := env
			if a.envNames[col.Name] == env {
				label = "● " + label
			}
			if m.Item(label).Chosen() {
				a.envNames[col.Name] = env
				a.remember()
			}
		}
		m.Separator()
		if m.Item(T("管理环境…")).Chosen() {
			a.envOpen = true
		}
	})
}

func (a *app) searchChip(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("打开命令面板")).Width(240).MinWidth(140).Height(appControlHeight).
		Padding(0, 7).Radius(6).Gap(6).
		Border(1, t.Border).Background(t.Surface).Shrink(1)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconSearch).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, T("搜索请求、环境、命令")).FontSize(12.5).TextColor(t.TextMuted).SingleLine().Grow(1)
		kbdChip(c, modKey())
		kbdChip(c, "K")
	})
	if b.Clicked() {
		a.openPalette()
	}
}

func modKey() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

func kbdChip(c *ui.Context, s string) {
	t := c.Theme()
	ui.Text(c, s).FontSize(10).Font("monospace").TextColor(t.TextMuted).
		Padding(0, 4).Border(1, t.Border).Radius(4).Background(t.Background).Shrink(0)
}

func (a *app) topbarIcon(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(30).Height(30).Padding(2).Radius(6).Shrink(0).Tooltip(tip)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(t.TextMuted)
	})
	return b
}

func (a *app) themeButton(c *ui.Context) {
	label, icon := T("深色模式"), iconMoon
	if a.themeSource == mygo.ThemeDark {
		label, icon = "浅色模式", iconSun
	}
	if a.topbarIcon(c, icon, label, label).Clicked() {
		a.toggleTheme()
	}
}

func (a *app) moreMenu(m *ui.Menu) {
	if m.Item(T("新建请求")).Chosen() {
		a.newScratch()
	}
	if m.Item(T("新建文档")).Chosen() {
		a.newDocOpen = true
		a.newDocName = ""
		a.newDocFolder = ""
	}
	if m.Item(T("新建分组")).Chosen() {
		a.newFolderOpen = true
		a.newFolderName = ""
		a.newFolderParent = ""
	}
	if m.Item(T("打开集合…")).Chosen() {
		a.chooseCollectionDir(nil)
	}
	if m.Item(T("导入 / 导出…")).Chosen() {
		a.transferOpen = true
		a.transferMode = "import"
		a.transferMsg = ""
	}
	if m.Item(T("打开分享链接…")).Chosen() {
		a.shareOpen = true
		a.shareErr = ""
	}
	if m.Item("Runner…").Chosen() {
		a.runnerOpen = true
		a.initRunnerSelection()
	}
	m.Separator()
	hl := T("变量高亮：关")
	if a.urlHighlight {
		hl = T("变量高亮：开")
	}
	if m.Item(hl).Chosen() {
		a.urlHighlight = !a.urlHighlight
	}
	mock := T("启动 Mock")
	if a.mockOn {
		mock = T("停止 Mock")
	}
	if m.Item(mock).Chosen() {
		a.toggleMock()
	}
	if m.Item(T("Mock 面板…")).Chosen() {
		a.mockPanelOpen = true
	}
	tray := T("托盘：关")
	if a.tray != nil {
		tray = T("托盘：开")
	}
	if m.Item(tray).Chosen() {
		a.toggleTray()
	}
	m.Separator()
	if m.Item(T("请求历史")).Chosen() {
		a.historyOpen = true
	}
	if m.Item(T("快捷键")).Chosen() {
		a.shortcutsOpen = true
	}
	if m.Item(T("关于")).Chosen() {
		a.aboutOpen = true
	}
}

// Zoom options offered by the settings dialog. mygo clamps SetZoom to
// 0.25–5, so everything here is safely inside its range.
var zoomLabels = []string{"80%", "90%", "100%", "110%", "125%", "150%", "175%", "200%"}
var zoomValues = []float32{0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

func zoomLabel(z float32) string {
	best, bestDiff := 0, float32(1<<30)
	for i, v := range zoomValues {
		d := v - z
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			best, bestDiff = i, d
		}
	}
	return zoomLabels[best]
}

func zoomValue(label string) float32 {
	for i, l := range zoomLabels {
		if l == label {
			return zoomValues[i]
		}
	}
	return 1
}

func themeIndex(s mygo.ThemeSource) int {
	switch s {
	case mygo.ThemeLight:
		return 1
	case mygo.ThemeDark:
		return 2
	}
	return 0
}

func (a *app) applyThemeIndex(i int) {
	switch i {
	case 1:
		a.themeSource = mygo.ThemeLight
	case 2:
		a.themeSource = mygo.ThemeDark
	default:
		a.themeSource = mygo.ThemeSystem
	}
	setThemeSource(a.themeSource)
	a.remember()
}

// command is one row of the top bar's search palette.
type command struct {
	label string
	hint  string
	// kind says what the command opens ("request"/"doc"/""), so grouping never
	// depends on the label text, which changes with the interface language.
	kind string
	run  func()
}

func (a *app) openPalette() {
	a.paletteOpen = true
	a.paletteQuery = ""
	a.paletteSelected = 0
}

func (a *app) runCommand(cmd command) {
	a.paletteOpen = false
	a.paletteQuery = ""
	if cmd.run != nil {
		cmd.run()
	}
}

// paletteCommands lists requests and documents first, then the app's
// commands, filtered by the palette's query.
func (a *app) paletteCommands() []command {
	q := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	var out []command
	match := func(cmd command) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(cmd.label), q) ||
			strings.Contains(strings.ToLower(cmd.hint), q)
	}
	for i, col := range a.collections {
		idx := i
		for _, r := range allRequests(col) {
			req := r
			// The hint carries method, URL and root so one query matches any of
			// them: searching "api.example.com/users" across roots is the point
			// of the palette, not just searching names.
			cmd := command{
				label: Tf("打开：%s", r.Name),
				kind:  "request",
				hint:  strings.ToUpper(r.Method) + " · " + r.URL + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openRequest(req) },
			}
			if match(cmd) {
				out = append(out, cmd)
			}
		}
		for _, d := range allDocs(col) {
			doc := d
			cmd := command{
				label: Tf("打开文档：%s", d.Name),
				kind:  "doc",
				hint:  "MD · " + d.Path + " · " + col.Name,
				run:   func() { a.setActiveCollection(idx); a.openDoc(doc) },
			}
			if match(cmd) {
				out = append(out, cmd)
			}
		}
	}
	hl := T("变量高亮：关")
	if a.urlHighlight {
		hl = T("变量高亮：开")
	}
	mock := T("启动 Mock")
	if a.mockOn {
		mock = T("停止 Mock")
	}
	tray := T("托盘：关")
	if a.tray != nil {
		tray = T("托盘：开")
	}
	commands := []command{
		{T("新建请求"), T("临时请求，保存时另存为"), "", a.newScratch},
		{T("新建文档"), T("docs/ 或当前分组"), "", func() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = ""
		}},
		{T("新建分组"), T("写入 folder.yml"), "", func() {
			a.newFolderOpen = true
			a.newFolderName = ""
			a.newFolderParent = ""
		}},
		{T("打开集合…"), T("选择含 opencollection.yml 的目录"), "", func() { a.chooseCollectionDir(nil) }},
		{T("导入 / 导出…"), "Postman / OpenAPI / Markdown", "", func() { a.transferOpen = true; a.transferMode = "import" }},
		{T("打开分享链接…"), T("只读浏览服务端分享的项目"), "", func() { a.shareOpen = true; a.shareErr = "" }},
		{"Runner…", T("批量顺序执行与 JUnit"), "", func() { a.runnerOpen = true; a.initRunnerSelection() }},
		{hl, "地址栏 {{var}} 行内高亮", "", func() { a.urlHighlight = !a.urlHighlight }},
		{mock, a.mockAddr, "", a.toggleMock},
		{T("Mock 面板…"), T("集合开关、端口、路由"), "", func() { a.mockPanelOpen = true }},
		{T("环境设置"), T("环境与变量"), "", func() { a.envOpen = true }},
		{T("请求历史"), T("本次会话最近 100 条"), "", func() { a.historyOpen = true }},
		{tray, "系统托盘图标", "", a.toggleTray},
		{T("快捷键"), T("查看快捷键"), "", func() { a.shortcutsOpen = true }},
		{T("设置…"), T("外观与顶栏"), "", func() { a.settingsOpen = true }},
		{T("关于"), T("版本与验证范围"), "", func() { a.aboutOpen = true }},
	}
	for _, cmd := range commands {
		if match(cmd) {
			out = append(out, cmd)
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

// tabBar is the request/document strip: a method or MD tag, the dirty dot,
// the name, a close button, a trailing + for a new request, and a context
// menu / drag reorder per tab. The active tab is marked with a bottom accent
// line rather than a card, as in the desktop client.
// overviewTab is the fixed leftmost tab. It stays visible with no open tabs
// and is the only way back to the aggregate view after opening a request.
func (a *app) overviewTab(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("标签：概览")).Height(appTabBarHeight).Padding(0, 10).Gap(4).Radius(0).Shrink(0)
	if a.overview {
		b.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconLayers).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, T("概览")).FontSize(12.5)
	})
	if b.Clicked() {
		a.overview = true
	}
}

func (a *app) tabBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(appTabBarHeight).Padding(0, 8).Gap(2).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Background(t.Surface).Children(func() {
		a.overviewTab(c)
		if len(a.tabs) == 0 {
			ui.Text(c, T("没有打开的标签 — 从左侧树打开，或点右侧 + 新建请求")).
				FontSize(11.5).TextColor(t.TextMuted).Grow(1).SingleLine()
		} else {
			ui.ScrollHorizontal(c).Grow(1).MinWidth(0).ScrollbarAxes(false, false).Gap(2).Children(func() {
				for i, tb := range a.tabs {
					a.tabItem(c, tb, i)
				}
			})
			// The strip consumed the pending reveal; later frames keep the
			// user's own horizontal position. Clear before running a pending
			// action so the new active tab's reveal survives to the next frame.
			a.tabScrollSeq = 0
			// Close and reorder mutate the tab slice; run them after the strip
			// has been built so the range above never sees a moving slice.
			if a.tabAction != nil {
				fn := a.tabAction
				a.tabAction = nil
				fn()
			}
		}
		if len(a.tabs) > 0 {
			a.tabStepButton(c, -1)
			a.tabListButton(c)
			a.tabStepButton(c, 1)
		}
		a.tabAddButton(c)
	})
}

func (a *app) tabItem(c *ui.Context, tb *tab, i int) {
	t := c.Theme()
	title := a.tabDisplayTitle(tb, i)
	active := i == a.active
	wrap := ui.Row(c).Height(appTabBarHeight).Shrink(0).AlignItems(ui.Center)
	if active {
		wrap.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
	}
	wrap.Drag(tb.Seq)
	wrap.ContextMenu(func(m *ui.Menu) { a.tabMenu(m, i) })
	wrap.Children(func() {
		body := ui.ButtonBase(c).Label(T("标签：")+title).
			Height(appTabBarHeight).Padding(0, 8).Gap(4).Radius(0).Shrink(1).MaxWidth(230)
		if body.Hovered() && !active {
			body.Background(t.SurfaceHover)
		}
		body.Children(func() {
			tabTag(c, tb)
			if tb.Dirty || (tb.Md != nil && tb.Md.dirty) {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0).Tooltip(T("未保存"))
			}
			ui.Text(c, title).FontSize(12.5).SingleLine().MaxWidth(190).Tooltip(title)
		})
		if body.Clicked() {
			a.active = i
			a.overview = false
		}
		if active && a.tabScrollSeq == tb.Seq {
			body.ScrollIntoView()
		}
		tabCloseButton(c, T("关闭 ")+title, func() { a.tabAction = func() { a.requestCloseTab(i) } })
	})
	if _, over := ui.DragOver[int](wrap); over {
		wrap.Background(t.Accent.Alpha(0.08))
	}
	if from, ok := ui.Drop[int](wrap); ok {
		a.tabAction = func() { a.moveTab(from, tb.Seq) }
	}
}

// tabTag is the compact colored HTTP method (or MD) prefix. Unlike the tree,
// it sizes to its text so several tabs fit on one line.
func tabTag(c *ui.Context, tb *tab) {
	if tb.isDoc() {
		ui.Text(c, "MD").FontSize(11.5).FontWeight(500).
			TextColor(ui.RGB(0x00, 0x78, 0xd4)).Shrink(0)
		return
	}
	m := "GET"
	if tb.Req != nil {
		m = strings.ToUpper(strings.TrimSpace(tb.Req.Method))
		if m == "" {
			m = "GET"
		}
	}
	ui.Text(c, m).FontSize(11.5).FontWeight(500).
		TextColor(methodColor(m, c.Theme().Dark)).Shrink(0)
}

func tabCloseButton(c *ui.Context, label string, run func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(20).Height(20).Padding(2).Radius(3).Shrink(0).Tooltip(T("关闭"))
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.Danger.Alpha(0.14))
	}
	b.Children(func() {
		icon := ui.Icon(c, iconClose).FontSize(11)
		if b.Hovered() {
			icon.TextColor(t.Danger)
		} else {
			icon.TextColor(t.TextMuted)
		}
	})
	if b.Clicked() && run != nil {
		run()
	}
}

func (a *app) tabStepButton(c *ui.Context, delta int) {
	t := c.Theme()
	label := T("下一个标签")
	icon := iconChevron
	if delta < 0 {
		label = T("上一个标签")
		icon = iconChevron
	}
	b := ui.ButtonBase(c).Label(label).Width(20).Height(appTabBarHeight).Padding(0).Radius(0).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		el := ui.Icon(c, icon).FontSize(10).TextColor(t.TextMuted)
		if delta < 0 {
			el.Rotate(180)
		}
	})
	if b.Clicked() {
		next := a.active + delta
		if next < 0 {
			next = len(a.tabs) - 1
		}
		if next >= len(a.tabs) {
			next = 0
		}
		if next >= 0 && next < len(a.tabs) {
			a.active = next
			a.overview = false
			a.tabScrollSeq = a.tabs[next].Seq
		}
	}
}

func (a *app) tabListButton(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("标签列表")).Width(24).Height(appTabBarHeight).Padding(0).Radius(0).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconMore).FontSize(13).TextColor(t.TextMuted)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, tb := range a.tabs {
			label := a.tabDisplayTitle(tb, i)
			if i == a.active && !a.overview {
				label = "● " + label
			}
			if m.Item(label).Chosen() {
				a.active = i
				a.overview = false
				a.tabScrollSeq = tb.Seq
			}
		}
		m.Separator()
		if m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).Chosen() {
			a.confirmBatchClose(T("关闭其他标签"), func() { a.closeOtherTabs(a.active) })
		}
		if m.Item(T("全部关闭")).Chosen() {
			a.confirmBatchClose(T("关闭全部标签"), a.closeAllTabs)
		}
	})
}

func (a *app) tabAddButton(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("新建请求")).Width(30).Height(appTabBarHeight).Padding(0).Radius(0).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		icon := ui.Icon(c, iconPlus).FontSize(14)
		if b.Hovered() {
			icon.TextColor(t.Accent)
		} else {
			icon.TextColor(t.TextMuted)
		}
	})
	if b.Clicked() {
		a.newScratch()
	}
}

func (a *app) tabMenu(m *ui.Menu, i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	// A right-click activates the tab it opened on, as editors do.
	a.active = i
	// Build (and read) every item before acting: an action may shrink the
	// slice, and later reads would index past it.
	closeCurrent := m.Item(T("关闭")).Chosen()
	closeOthers := m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).Chosen()
	closeLeft := m.Item(T("关闭左侧")).Disabled(i == 0).Chosen()
	closeRight := m.Item(T("关闭右侧")).Disabled(i == len(a.tabs)-1).Chosen()
	saveAll := m.Item(T("保存全部")).Chosen()
	m.Separator()
	duplicate := false
	if tb := a.tabs[i]; tb != nil && tb.Req != nil {
		duplicate = m.Item(T("复制新建")).Chosen()
	}
	closeAll := m.Item(T("全部关闭")).Chosen()
	switch {
	case closeCurrent:
		a.requestCloseTab(i)
	case closeOthers:
		a.confirmBatchClose(T("关闭其他标签"), func() { a.closeOtherTabs(i) })
	case closeLeft:
		a.confirmBatchClose(T("关闭左侧标签"), func() { a.closeTabsBefore(i) })
	case closeRight:
		a.confirmBatchClose(T("关闭右侧标签"), func() { a.closeTabsAfter(i) })
	case saveAll:
		a.saveAll()
	case duplicate:
		a.duplicateTab(i)
	case closeAll:
		a.confirmBatchClose(T("关闭全部标签"), a.closeAllTabs)
	}
}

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
	a.confirmOpen = true
}

func (a *app) confirmBatchClose(label string, run func()) {
	dirty := 0
	for _, tb := range a.tabs {
		if a.tabDirty(tb) {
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
	a.confirmOpen = true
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
	if i < 0 || i >= len(a.tabs) || a.tabs[i].Req == nil {
		return
	}
	a.seq++
	src := a.tabs[i]
	r := src.Req.clone()
	r.ID = ""
	r.Name = src.Req.Name + " 副本"
	a.tabs = append(a.tabs, &tab{Req: r, Section: src.Section, Seq: a.seq, splitSet: true, splitVertical: src.splitVertical, panePercent: src.panePercent, paneVertical: src.paneVertical})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.setStatus(T("已复制新建 ")+r.Name, false)
}

func (a *app) closeOtherTabs(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	keep := a.tabs[i]
	a.tabs = []*tab{keep}
	a.active = 0
	a.tabScrollSeq = keep.Seq
}

func (a *app) closeTabsBefore(i int) {
	if i <= 0 || i >= len(a.tabs) {
		return
	}
	a.tabs = a.tabs[i:]
	a.active = 0
	a.tabScrollSeq = a.tabs[0].Seq
}

func (a *app) closeTabsAfter(i int) {
	if i < 0 || i >= len(a.tabs)-1 {
		return
	}
	a.tabs = a.tabs[:i+1]
	if a.active > i {
		a.active = i
	}
	a.tabScrollSeq = a.tabs[a.active].Seq
}

func (a *app) closeAllTabs() {
	a.tabs = nil
	a.active = -1
	a.overview = true
	a.tabScrollSeq = 0
}

func (a *app) workspace(c *ui.Context) {
	if len(a.collections) == 0 {
		a.welcomePane(c)
		return
	}
	if a.share != nil && (a.share.Sel != nil || a.share.SelD != nil) {
		a.sharePane(c)
		return
	}
	if a.overview {
		a.overviewPane(c)
		return
	}
	tb := a.activeTab()
	if tb == nil {
		emptyState(c, T("还没有打开的内容"), T("从左侧集合树点一条请求或文档，或点「新建请求 / 新建文档」。"))
		return
	}
	if tb.isDoc() {
		// Document tabs use the embedded MD editor across the whole workspace.
		if tb.Md == nil {
			tb.Md = newMDEditor(tb.Doc.Content)
			if col := a.currentCollection(); col != nil {
				tb.Md.setImageLoader(docImageLoader(col, tb.Doc.Path))
			}
		}
		tb.Md.onSave = a.saveActiveDoc
		tb.Md.onExport = a.exportDoc
		ui.Column(c).Fill().MinHeight(0).Children(func() {
			tb.Md.embeddedView(c)
		})
		return
	}
	// Each request tab remembers its own direction and ratio. The toolbar
	// toggles both the current tab and the default for newly opened tabs.
	pct := tb.panePercent
	if !tb.splitSet || pct <= 0 {
		pct = a.panePercent
	}
	verticalPct := tb.paneVertical
	if verticalPct <= 0 {
		verticalPct = a.paneVertical
	}
	request := func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Gap(10).Children(func() {
			a.requestPane(c, tb)
		})
	}
	response := func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Children(func() {
			a.responsePane(c, tb)
		})
	}
	width, _ := c.Size()
	narrow := width > 0 && width < appNarrowWidth
	if tb.splitVertical || narrow {
		tb.paneVertical = verticalPct
		ui.SplitVerticalPercent(c, &tb.paneVertical, request, response).
			Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 120, SecondMin: 120})
		return
	}
	tb.panePercent = pct
	ui.SplitPercent(c, &tb.panePercent, request, response).
		Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 260, SecondMin: 240})
}

// toggleLineNumbers is the status-bar entry for editor gutters. It is a view
// preference, not collection data, so it stays in the running app.
func (a *app) toggleLineNumbers() {
	a.lineNumbers = !a.lineNumbers
	for _, tb := range a.tabs {
		if tb != nil && tb.URLHL != nil {
			if a.lineNumbers {
				tb.URLHL.state.LineNumbers = editor.LineNumbersOn
			} else {
				tb.URLHL.state.LineNumbers = editor.LineNumbersOff
			}
		}
	}
	a.setStatus(T("编辑器行号：")+map[bool]string{true: T("开"), false: T("关")}[a.lineNumbers], false)
}

// applySplitSettings applies the persisted left/right preference to the
// global default and every open request tab.
func (a *app) applySplitSettings() {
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
	col := t.TextMuted
	if a.statusErr {
		col = t.Danger
	}
	ui.Row(c).Height(appControlHeight).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		status := a.status
		if status == "" {
			status = T("就绪 · Mock 服务") + map[bool]string{true: T("运行中"), false: T("未启动")}[a.mockOn]
		}
		ui.Text(c, status).FontSize(11).Font("monospace").TextColor(col).Grow(1).SingleLine().Tooltip(status)
		if a.mockErr != "" {
			ui.Text(c, a.mockErr).FontSize(11).Font("monospace").TextColor(t.Danger).SingleLine().Tooltip(a.mockErr)
		}

		statusAction(c, iconClock, T("请求历史"), false, func() { a.historyOpen = true })
		statusAction(c, iconGlobe, T("环境变量"), false, func() { a.envOpen = true })
		if col := a.currentCollection(); col != nil && len(col.Globals) > 0 {
			statusAction(c, iconGlobe, T("全局变量"), false, func() { a.envOpen = true })
		}
		statusAction(c, iconCode, "Mock", a.mockOn, func() { a.toggleMock() })
		statusAction(c, iconLayers, "MCP", false, func() {
			a.panel, a.panelOpen = "mcp", true
		})
		statusAction(c, iconSearch, "Cookie", false, func() { a.cookieOpen = true })
		statusAction(c, iconClose, T("回收站"), false, func() { a.trashOpen = true })
		statusAction(c, iconSort, T("同步状态"), false, func() { a.syncOpen = true })
		running := a.lineNumbers
		statusAction(c, iconCode, T("行号"), running, func() { a.toggleLineNumbers() })
		statusAction(c, iconGear, T("全局设置"), false, func() { a.settingsOpen = true })

		if col := a.currentCollection(); col != nil {
			ui.Textf(c, T("%d 个请求 · %d 个环境"), len(allRequests(col)), len(col.EnvOrder)).
				FontSize(11).Font("monospace").TextColor(t.TextMuted).Shrink(0)
		}
		if !a.lastSaved.IsZero() {
			ui.Text(c, T("已保存 ")+a.lastSaved.Format("15:04")).
				FontSize(11).Font("monospace").TextColor(t.TextMuted).Shrink(0)
		}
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

func (a *app) mockEnabledCollections() []*collection {
	out := make([]*collection, 0, len(a.collections))
	for _, c := range a.collections {
		if a.mockRootEnabled(c) {
			out = append(out, c)
		}
	}
	return out
}
