package app

// 页签栏与页签动作：打开、关闭、拖拽、批量关闭与页签菜单。

import (
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	ed.syncScroll = !a.prefs.NoSyncScroll
	ed.onSync = func(on bool) {
		a.prefs.NoSyncScroll = !on
		a.remember()
	}
	ed.onSave = a.saveActiveDoc
	ed.onExport = a.exportDoc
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
	tb := &tab{Req: draft, Section: 0, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical}
	// 默认落在「有内容的那一页」：只有字段表、没有原文/示例时直接显示表格。
	// 否则 MCP 或同步写进来的字段藏在第三个子页里，看起来像没写进去。
	if len(draft.Fields) > 0 && strings.TrimSpace(draft.BodyRaw) == "" {
		tb.BodyMode = 1
	}
	if doc := draft.RespDoc; doc != nil && len(doc.Params) > 0 && strings.TrimSpace(doc.Sample) == "" {
		tb.RespFieldsMode = 2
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
		ed.splitPercent = split
	} else if a.prefs.DocSplit >= 10 && a.prefs.DocSplit <= 90 {
		ed.splitPercent = a.prefs.DocSplit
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
		// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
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
	a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical})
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
		}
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

// tabBar is the request/document/overview strip: a method or MD tag, the
// dirty dot, the name, a close button, a trailing + for a new request, and a
// context menu / drag reorder per tab. The active tab is marked with a bottom
// accent line rather than a card. The overview is a normal closeable tab.
func (a *app) tabBar() {
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	ui.Row().Style(s.Height(appTabFrame), s.Padding(0, 8), s.Gap(2), s.Align(s.Center), s.BorderColor(s.Palette.
		Border), s.Background(s.Palette.
		Surface), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if len(a.tabs) > 0 {
			a.tabStepButton(-1)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.tabs) == 0 {
			ui.Text(T("没有打开的标签 — 从左侧树打开，或点右侧 + 新建请求")).
				Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
		} else {
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0), s.Gap(2)).ScrollbarAxes(false, false).
				TrackScroll(a.tabScroll).
				OnScroll(func(ev ui.ScrollEvent) bool {
					println("DEBUG tab OnScroll dx=", ev.DX, "dy=", ev.DY)
					// Shift or a touchpad's horizontal delta already scrolls
					// the strip sideways; only a plain wheel's vertical notch
					// maps onto it.
					if ev.Mods&ui.Shift != 0 || ev.DX != 0 {
						return false
					}
					if ev.DY == 0 {
						return false
					}
					a.tabScroll.ScrollTo(a.tabScroll.X()+ev.DY, a.tabScroll.Y())
					return true
				}).Children(func() {
				for i, tb := range a.tabs {
					a.tabItem(tb, i)
				}
			})
			// The strip consumed the pending reveal; later frames keep the
			// user's own horizontal position. Clear before running a pending
			// action so the new active tab's reveal survives to the next frame.
			a.tabScrollSeq = 0
		}
		if len(a.tabs) > 0 {
			a.tabListButton()
			a.tabStepButton(1)
		}
		a.tabAddButton()
	})
}

func (a *app) tabItem(tb *tab, i int) {
	title := a.tabDisplayTitle(tb, i)
	active := i == a.active
	wrap := ui.Row().Style(s.Height(appTabFrame), s.NoShrink(true), s.Align(s.Center))
	wrap.Drag(tb.Seq)
	wrap.ContextMenu(func(m *ui.Menu) { a.tabMenu(m, i) })
	wrap.Children(func() {
		body := ui.ButtonBase().Label(T("标签：")+title).
			Style(s.Height(appTabHeight), s.Padding(0, 8), s.Gap(4), s.Radius(0), s.Shrink(1), s.MaxWidth(230))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !active {
			body.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		}
		body.Children(func() {
			tabTag(tb)
			ui.Text(title).Style(s.FontSize(12.5), s.SingleLine(true), s.MaxWidth(190)).Tooltip(title)
			// The dot follows the tab's unsaved signal: typing in the editor
			// marks the tab dirty, and the strip is not rebuilt for that.
			ui.Show(func() bool {
				tb.dirtySignal().Get()
				return a.tabDirty(tb)
			}, func() {
				// The dot and the close glyph sit on the text's optical centre, which is
				// a little above the line box's centre: negative top margins keep them
				// from looking low against CJK names.
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent), s.NoShrink(true), s.Margin(-1.5, 0, 0, 0)).Tooltip(T("未保存")).Label(T("未保存"))
			})
		})
		body.OnClick(func() {
			a.activateTab(i)
		})
		if active && a.tabScrollSeq == tb.Seq {
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			body.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
		// The action runs at once: the deferral existed for a render loop that
		// rebuilt the strip every frame, and the view runs once now, so a
		// deferred action was never run at all.
		tabCloseButton(T("关闭 ")+title, func() { a.requestCloseTab(i) })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if active {
			// Span the body and the close button; a border on the body stopped
			// at the close button and left the tab looking half selected.
			ui.Box().Style(s.Height(2), s.Background(s.Palette.Accent), s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0)).Label(T("选中标签下划线"))
		}
	})
	wrap.OnDragOver(func(_ int, over bool) {
		if over {
			wrap.Style(s.Background(s.Palette.Accent.Alpha(0.08)))
		}
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	wrap.OnDrop(func(from int, at ui.Point) {
		a.moveTab(from, tb.Seq)
	})
}

// tabTag is the compact colored HTTP method (or MD) prefix. Unlike the tree,
// it sizes to its text so several tabs fit on one line.
func tabTag(tb *tab) {
	c := ui.Current()
	_ = c
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.isOverview() {
		ui.Icon(iconLayers).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.Scope != nil {
		ui.Text("设置").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0e, 0x74, 0x90)), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.Conflict != nil {
		ui.Text("冲突").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0xdc, 0x26, 0x26)), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.isDoc() {
		ui.Text("MD").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x00, 0x78, 0xd4)), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.Req != nil && tb.Req.Kind == "grpc" {
		ui.Text("gRPC").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x7c, 0x3a, 0xed)), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.Req != nil && tb.Req.Kind == "websocket" {
		ui.Text("WS").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0f, 0x9d, 0x6e)), s.NoShrink(true))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tb.Req != nil && tb.Req.Kind == "sse" {
		ui.Text("SSE").Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(s.RGB(0x0f, 0x9d, 0x6e)), s.NoShrink(true))
		return
	}
	m := "GET"
	if tb.Req != nil {
		m = strings.ToUpper(strings.TrimSpace(tb.Req.Method))
		if m == "" {
			m = "GET"
		}
	}
	// TODO(mygo 1.0): .TextColor(methodColor(m, c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(m).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(methodColor(m, c.Theme().Dark)), s.NoShrink(true))
}

func tabCloseButton(label string, run func()) {
	b := ui.ButtonBase().Label(label).Style(s.Width(20), s.Height(20), s.Padding(2), s.Radius(3), s.NoShrink(true)).Tooltip(T("关闭"))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.Danger.Alpha(0.14))))
	b.Children(func() {
		ui.Icon(iconClose).Style(s.FontSize(11), s.Margin(-2, 0, 0, 0), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Danger)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
}

func (a *app) tabStepButton(delta int) {
	label := T("下一个标签")
	icon := iconChevron
	if delta < 0 {
		label = T("上一个标签")
		icon = iconChevron
	}
	// 点击区域比可见图标大 25%，落在 25×34 的按钮上：图标只占中间，四周
	// 留白供误点，交互逻辑（循环切换下一个/上一个）保持不变。
	b := ui.ButtonBase().Label(label).Style(s.Width(25), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(s.Background(s.Palette.SurfaceHover))
	}
	b.Children(func() {
		el := ui.Icon(icon).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		if delta < 0 {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			el.Style(s.Rotate(180))
		}
	})
	b.OnClick(func() {
		next := a.active + delta
		if next < 0 {
			next = len(a.tabs) - 1
		}
		if next >= len(a.tabs) {
			next = 0
		}
		if next >= 0 && next < len(a.tabs) {
			a.activateTab(next)
		}
	})
}

func (a *app) tabListButton() {
	b := ui.ButtonBase().Label(T("标签列表")).Style(s.Width(24), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(s.Background(s.Palette.SurfaceHover))
	}
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, tb := range a.tabs {
			title := a.tabDisplayTitle(tb, i)
			m.Item(title).Checked(i == a.active).OnClick(func() {
				a.activateTab(i)
			})
		}
		m.Separator()
		m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).OnClick(func() {
			a.confirmBatchClose(T("关闭其他标签"), func(i int) bool { return i != a.active }, func() { a.closeOtherTabs(a.active) })
		})
		m.Item(T("全部关闭")).OnClick(func() {
			a.confirmBatchClose(T("关闭全部标签"), func(int) bool { return true }, a.closeAllTabs)
		})
	})
}

func (a *app) tabAddButton() {
	b := ui.ButtonBase().Label(T("新建请求")).Style(s.Width(30), s.Height(appTabHeight), s.Padding(0), s.Radius(0), s.NoShrink(true)).Tooltip(T("新建请求（HTTP / gRPC / WS / SSE）"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(s.Background(s.Palette.SurfaceHover))
	}
	b.Children(func() {
		icon := ui.Icon(iconPlus).Style(s.FontSize(14))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			icon.Style(s.TextColor(s.Palette.Accent))
		} else {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			icon.Style(s.TextColor(s.Palette.TextMuted))
		}
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(T("新建请求")).OnClick(func() {
			a.newScratch()
		})
		m.Item(T("新建 gRPC 请求")).OnClick(func() {
			a.newScratchKind("grpc")
		})
		m.Item(T("新建 WebSocket 请求")).OnClick(func() {
			a.newScratchKind("websocket")
		})
		m.Item(T("新建 SSE 请求")).OnClick(func() {
			a.newScratchKind("sse")
		})
	})
}

func (a *app) tabMenu(m *ui.Menu, i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	// A right-click activates the tab it opened on, as editors do.
	a.activateTab(i)
	m.Item(T("关闭")).OnClick(func() {
		a.requestCloseTab(i)
	})
	m.Item(T("关闭其他")).Disabled(len(a.tabs) <= 1).OnClick(func() {
		a.confirmBatchClose(T("关闭其他标签"), func(x int) bool { return x != i }, func() { a.closeOtherTabs(i) })
	})
	m.Item(T("关闭左侧")).Disabled(i == 0).OnClick(func() {
		a.confirmBatchClose(T("关闭左侧标签"), func(x int) bool { return x < i }, func() { a.closeTabsBefore(i) })
	})
	m.Item(T("关闭右侧")).Disabled(i == len(a.tabs)-1).OnClick(func() {
		a.confirmBatchClose(T("关闭右侧标签"), func(x int) bool { return x > i }, func() { a.closeTabsAfter(i) })
	})
	m.Item(T("保存全部")).OnClick(func() {
		a.saveAll()
	})
	m.Separator()
	if tb := a.tabs[i]; tb != nil && tb.Req != nil {
		m.Item(T("复制新建")).OnClick(func() {
			a.duplicateTab(i)
		})
	}
	m.Item(T("全部关闭")).OnClick(func() {
		a.confirmBatchClose(T("关闭全部标签"), func(int) bool { return true }, a.closeAllTabs)
	})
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
	defer a.uiBump()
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
	defer a.uiBump()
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
	a.tabs = append(a.tabs, &tab{Req: r, Dirty: true, Section: src.Section, Seq: a.seq, splitSet: true, splitVertical: src.splitVertical, panePercent: src.panePercent, paneVertical: src.paneVertical})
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
		}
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
	a.tabs = nil
	a.active = -1
	a.overview = false
	a.selected = ""
	a.selectedIDs = nil
	a.tabScrollSeq = 0
}
