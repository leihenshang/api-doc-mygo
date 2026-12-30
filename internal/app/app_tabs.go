package app

// 页签的打开与激活：打开请求/文档、新建临时请求、激活、丢弃与重定向页签。
// 页签栏的绘制见 app_tabs_bar.go，关闭动作见 app_tabs_close.go。

import (
	"fmt"
	"runtime/debug"
	"strings"
	"time"
)

// docEditor builds an MD editor already wired to the app: the split-sync switch
// follows settings.json, saving and exporting go through the active tab, and an
// edit marks the tab dirty.
//
// The per-tab callbacks live here rather than at each call site because there
// are several ways to get an editor — opening a document, rebuilding one whose
// tab was created before the collection loaded, the standalone experiment
// window — and a site that forgot to set them produced a tab that edited
// silently and showed no unsaved dot.
func (a *app) docEditor(src string) *mdEditor {
	ed := newMDEditor(src)
	ed.setSyncScroll(!a.prefs.NoSyncScroll)
	ed.onSync = func(on bool) {
		a.prefs.NoSyncScroll = !on
		a.remember()
	}
	ed.onImage = func(data []byte) (string, error) {
		tb := a.activeTab()
		if tb == nil || !tb.isDoc() {
			return "", nil
		}
		return a.attachPastedImage(tb, data)
	}
	ed.onSave = a.saveActiveDoc
	ed.onExport = a.exportDoc
	ed.onHistory = func() {
		if tb := a.activeTab(); tb != nil && tb.isDoc() {
			a.openEditHistoryFor(tb.Doc.Path)
		}
	}
	ed.onEdit = func() {
		if tb := a.activeTab(); tb != nil && tb.Md == ed {
			tb.setDirty(true)
			tb.lastEdit = time.Now()
		}
	}
	return ed
}

// collectionOwning returns the root a tree row belongs to. The sidebar draws
// every root at once, so a click can land on a request of a collection that is
// not the active one; opening it must move the root with it, or the tabs land
// in the wrong collection and the tree highlight stays on the old root.
func (a *app) collectionOwning(r *Request, d *mdDoc) int {
	if col := a.currentCollection(); col != nil {
		if r != nil {
			for _, own := range allRequests(col) {
				if own == r {
					return a.activeCol
				}
			}
		}
		if d != nil {
			if findDoc(col, d.Path) == d {
				return a.activeCol
			}
		}
	}
	for i, col := range a.collections {
		if i == a.activeCol {
			continue
		}
		if r != nil {
			for _, own := range allRequests(col) {
				if own == r {
					return i
				}
			}
		}
		if d != nil {
			if findDoc(col, d.Path) == d {
				return i
			}
		}
	}
	return -1
}

// followRoot switches the active root to the one that owns the row about to be
// opened. It is a no-op when the row already belongs to the active root, and
// when the root cannot be located (a scratch request, a history reopen).
func (a *app) followRoot(r *Request, d *mdDoc) {
	if idx := a.collectionOwning(r, d); idx >= 0 && idx != a.activeCol {
		a.setActiveCollection(idx)
	}
}

func (a *app) openRequest(r *Request) {
	defer a.uiBump()
	if r.ReadOnly {
		if a.share != nil {
			a.share.Sel, a.share.SelD = r, nil
			a.shareSection = 0
			a.overview = false
		}
		return
	}
	// The tree renders every root, so the row clicked may belong to another
	// collection; the root has to move first, before tabs or drafts are read
	// from the current one.
	a.followRoot(r, nil)
	for i, t := range a.tabs {
		if t.Req != nil && t.Req.ID != "" && t.Req.ID == r.ID {
			a.activateTab(i)
			// Reusing an open tab is still navigation: the tree highlight has to
			// follow, or the row clicked last stays lit and the one just picked
			// never is.
			a.selected = r.ID
			a.clearStatus()
			return
		}
	}
	a.seq++
	draft := r.Clone()
	draft.ID = r.ID
	if saved := loadDraft(a.currentCollection(), r.ID); saved != nil {
		draft = saved
		draft.ID = r.ID
		a.setStatus(T("已恢复草稿 ")+displayName(r), false)
	}
	draft.Examples = loadResponseExamples(a.currentCollection(), draft)
	tb := &tab{Req: draft, Section: 0, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical}
	tb.setPanePercent(a.panePercent())
	tb.setPaneVertical(a.paneVertical())
	// 默认落在「有内容的那一页」：只有字段表、没有原文/示例时直接显示表格。
	// 否则 MCP 或同步写进来的字段藏在字段表格子页里，看起来像没写进去。
	if len(draft.Fields) > 0 && strings.TrimSpace(draft.BodyRaw) == "" {
		tb.BodyMode = 1
	}
	a.tabs = append(a.tabs, tb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.selected = r.ID
	// Opening a tab is navigation, not an operation result: do not put the
	// request's folder/name path in the status bar. The base readiness line
	// (or the previous action's result) stays there instead.
	a.clearStatus()
}

// openDoc opens a markdown document in a tab. An already-open document is
// reused rather than duplicated, matching how request tabs work.
func (a *app) openDoc(d *mdDoc) {
	defer a.uiBump()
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
	a.followRoot(nil, d)
	for i, t := range a.tabs {
		if t.isDoc() && t.Doc.ID == d.ID {
			// The tree's copy may be newer than the tab (an MCP write, a reload
			// after an external edit, a link-rewriting move): a clean tab takes
			// it, keeping its mode and split; a dirty tab keeps the local edit.
			if !a.tabDirty(t) && (t.Md == nil || t.Md.currentSource() != d.Content || !sameDocData(t.Doc, d)) {
				a.applyDocToTab(a.currentCollection(), t, d)
			}
			a.activateTab(i)
			// Same as requests: refocusing an open document is navigation, so the
			// tree highlight moves with it.
			a.selected = d.ID
			a.clearStatus()
			return
		}
	}
	a.seq++
	ed := a.docEditor(d.Content)
	if col := a.currentCollection(); col != nil {
		ed.setImageLoader(docImageLoader(col, d.Path))
	}
	ed.onLayout = func(mode int, split float32) {
		a.docModes[d.ID] = mode
		a.docSplits[d.ID] = split
		a.remember()
	}
	if mode, ok := a.docModes[d.ID]; ok && mode >= 0 && mode < len(modeLabels()) {
		ed.mode, ed.lastMode = mode, mode
	}
	if split, ok := a.docSplits[d.ID]; ok && split >= 10 && split <= 90 {
		ed.setSplitPercent(split)
	} else if a.prefs.DocSplit >= 10 && a.prefs.DocSplit <= 90 {
		ed.setSplitPercent(a.prefs.DocSplit)
	}
	tb := &tab{Doc: d, Md: ed, Seq: a.seq}
	if col := a.currentCollection(); col != nil {
		tb.colDir = col.Dir
	}
	a.tabs = append(a.tabs, tb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.selected = d.ID
	a.clearStatus()
}

// closeTab removes a tab; document drafts that are dirty are still discarded
// here (the save button is explicit in this verification build).
// cacheTrimBytes is the body size above which a hidden tab lets go of its
// derived views. Below it rebuilding costs more than keeping, so small
// responses stay warm.
const cacheTrimBytes = 256 << 10

// tabHoldsLargeBody tells whether closing a tab is worth a forced collection.
func tabHoldsLargeBody(t *tab) bool {
	if t == nil {
		return false
	}
	if t.Res != nil && len(t.Res.Body) >= cacheTrimBytes {
		return true
	}
	return t.Md != nil && len(t.Md.source) >= cacheTrimBytes
}

// trimInactiveResponseCaches drops the derived body views of every tab but the
// one on screen. The body itself stays: tokens, spans and the JSON tree are
// rebuilt from it when the tab comes back, so a dozen large responses no longer
// hold a dozen parsed copies at once.
func (a *app) trimInactiveResponseCaches(active *tab) {
	for _, t := range a.tabs {
		if t == nil || t == active || t.Res == nil || len(t.Res.Body) < cacheTrimBytes {
			continue
		}
		t.jsonDoc = nil
		t.jsonTree.reset()
		t.bodyTree.reset()
		t.respSampleTree.reset()
		t.xmlDoc = nil
		t.findView = nil
		t.findList = nil
		t.findScrollKey = ""
		t.formattedBody, t.formattedSrc, t.formattedKind = "", "", ""
	}
}

func (a *app) closeTab(i int) {
	defer a.uiBump()
	if i < 0 || i >= len(a.tabs) {
		return
	}
	closed := a.tabs[i]
	closed.cancelSend()
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	// A big body just went out of reach; hand its pages back now instead of
	// waiting for Go's next cycle, which the process would hold in the meantime.
	if tabHoldsLargeBody(closed) {
		debug.FreeOSMemory()
	}
	switch {
	case len(a.tabs) == 0:
		a.active = -1
		a.overview = false
		a.selected = ""
		a.selectedIDs = nil
		a.tabScrollSeq = 0
		return
	case i < a.active:
		a.active-- // the same tab stays active, one place left
	case a.active >= len(a.tabs):
		a.active = len(a.tabs) - 1
	}
	if a.active >= 0 {
		a.activateTab(a.active)
	}
}

// openOverview activates the overview as a normal tab, reusing an existing
// one. It is the only way back to the aggregate view once a request is open.
func (a *app) openOverview() {
	defer a.uiBump()
	for i, t := range a.tabs {
		if t.isOverview() {
			a.activateTab(i)
			return
		}
	}
	a.seq++
	a.tabs = append(a.tabs, &tab{Overview: true, Seq: a.seq})
	a.activateTab(len(a.tabs) - 1)
}

// activateTab selects a tab by index and keeps the overview flag in sync. The
// tree's selection follows the tab: switching tabs in the strip has to move the
// highlighted row, or the tree keeps pointing at the tab left behind.
func (a *app) activateTab(i int) {
	defer a.uiBump()
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.active = i
	tb := a.tabs[i]
	a.overview = tb.isOverview()
	a.tabScrollSeq = tb.Seq
	a.selectedIDs = nil
	switch {
	case tb.isOverview():
		// The overview belongs to whichever collection this root shows: light
		// that root, not none.
		a.selected = ""
		if col := a.currentCollection(); col != nil {
			a.selected = overviewSelection(col)
		}
	case tb.Req != nil && tb.Req.ID != "":
		a.selected = tb.Req.ID
	case tb.Doc != nil && tb.Doc.ID != "":
		a.selected = tb.Doc.ID
	case tb.Scope != nil:
		// A scope tab selects the row it belongs to: a folder's settings light
		// that folder, a collection's settings light the collection itself
		// (the same synthetic token its overview uses, so the two entries do not
		// light two things).
		switch {
		case tb.Scope.FolderPath != "":
			a.selected = folderSelection(tb.Scope.Collection, tb.Scope.FolderPath)
		case tb.Scope.Collection != "":
			a.selected = overviewKeySelection(tb.Scope.Collection)
		default:
			a.selected = ""
		}
	default:
		// A scratch request with no ID has no row in the tree.
		a.selected = ""
	}
}

// overviewSelection is the synthetic selection a collection gets while its own
// overview tab is active. It is not a request or document ID, which is exactly
// what collectionSelected looks for: only the root's own overview lights it.
func overviewSelection(col *collection) string {
	return overviewKeySelection(collectionKey(col))
}

// overviewKeySelection is overviewSelection for a collection already reduced to
// its key (scope tabs keep the key, not the pointer).
func overviewKeySelection(key string) string {
	return "overview:" + key
}

func (a *app) newScratch() { a.newScratchKind("http") }

// newScratchKind opens an unsaved request of the given protocol. HTTP keeps
// the existing label; gRPC starts with a unary config so its pane is ready.
func (a *app) newScratchKind(kind string) {
	defer a.uiBump()
	a.seq++
	r := newRequest()
	r.Kind = kind
	switch kind {
	case "grpc":
		r.Name = fmt.Sprintf(T("临时 gRPC 请求 %d"), a.seq)
		r.GRPC = &grpcConfig{Stream: "unary"}
	case "websocket":
		r.Name = fmt.Sprintf(T("临时 WebSocket 请求 %d"), a.seq)
	case "sse":
		r.Name = fmt.Sprintf(T("临时 SSE 请求 %d"), a.seq)
	default:
		r.Name = fmt.Sprintf(T("临时请求 %d"), a.seq)
	}
	r.ID = ""
	seedRequestDefaults(a.currentCollection(), r)
	nb := &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical}
	nb.setPanePercent(a.panePercent())
	nb.setPaneVertical(a.paneVertical())
	a.tabs = append(a.tabs, nb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.setStatus(T("临时请求不会落盘，用「另存为」保存"), false)
}

// dropTabs removes every tab keep rejects and keeps the active index valid.
func (a *app) dropTabs(keep func(*tab) bool) {
	defer a.uiBump()
	out := a.tabs[:0]
	for _, t := range a.tabs {
		if keep(t) {
			out = append(out, t)
			continue
		}
		t.cancelSend()
	}
	a.tabs = out
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active >= 0 && a.active < len(a.tabs) {
		a.activateTab(a.active)
	} else {
		a.selected = ""
		a.selectedIDs = nil
	}
}

// retargetTabs rewrites the tabs that match, keeping them open. A rename used
// to drop the tab instead, which silently discarded unsaved edits on the very
// file the user had open.
func (a *app) retargetTabs(match func(*tab) bool, apply func(*tab)) {
	defer a.uiBump()
	for _, t := range a.tabs {
		if match(t) {
			apply(t)
		}
	}
}

// tabBelongsToRoot reports whether t belongs to collection col. A request tab
// records its root on Req.Root; a document tab records it on colDir. Tabs
// without either (built directly in tests) fall back to the active root.
func (a *app) tabBelongsToRoot(t *tab, col *collection) bool {
	if t == nil || col == nil {
		return false
	}
	if t.Req != nil {
		if t.Req.Root != "" {
			return t.Req.Root == col.Dir
		}
		return col == a.currentCollection()
	}
	if t.Doc != nil {
		if t.colDir != "" {
			return t.colDir == col.Dir
		}
		return col == a.currentCollection()
	}
	return col == a.currentCollection()
}
