package app

// 同步后刷新已打开页签：拉取把服务器内容写到磁盘、集合树重载之后，
// 已打开的页签仍持有打开时克隆的旧对象。这里把同步到的内容回填到页签。
//
// 规则（与产品确认）：
//   - 本次同步过的集合，它打开的页签都刷新；只换该集合自己的页签；
//   - 未改动的页签直接用新内容替换，保留页签的界面状态；
//   - 有未保存修改的页签保留本地内容并提示，由用户确认是否覆盖（覆盖会丢编辑）；
//   - 服务器删除的条目保留页签并提示，提供「另存为」；
//   - 文档页签刷新时保留当前的查看模式。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// refreshAfterSync is called on the UI thread once a sync run finishes. It
// re-applies the synced collection content to the open tabs of that collection
// and reports anything that needs the user's attention.
func (a *app) refreshAfterSync(col *collection) {
	if col == nil || col.Dir == "" {
		return
	}
	live := a.collectionByDir(col.Dir)
	if live == nil {
		return
	}
	touched, dirty, deleted := a.refreshSyncedTabs(live)
	if dirty {
		return // the overwrite prompt takes the status line
	}
	switch {
	case deleted:
		a.setStatus(T("部分页签对应的条目已被服务器删除，可另存为保留内容"), false)
	case touched:
		a.setStatus(T("已刷新打开的页签"), false)
	}
}

// refreshSyncedTabs updates each open tab of col to match the reloaded tree.
// It returns whether anything changed, whether a dirty-tab prompt was raised,
// and whether a server-deleted tab was found.
func (a *app) refreshSyncedTabs(col *collection) (refreshed, dirtyPrompt, deleted bool) {
	if col == nil || col.Dir == "" {
		return false, false, false
	}
	var dirty []*tab
	for _, tb := range a.tabs {
		if tb == nil {
			continue
		}
		switch {
		case tb.isDoc() && tb.Doc != nil:
			if tb.colDir != "" && tb.colDir != col.Dir {
				continue
			}
			state := a.refreshDocTab(col, tb)
			switch state {
			case tabRefreshed:
				refreshed = true
			case tabKeptDirty:
				dirty = append(dirty, tb)
			case tabServerDeleted:
				tb.serverDeleted = true
				deleted = true
			}
		case tb.Req != nil && tb.Req.Root == col.Dir && tb.Req.ID != "":
			state := a.refreshRequestTab(col, tb)
			switch state {
			case tabRefreshed:
				refreshed = true
			case tabKeptDirty:
				dirty = append(dirty, tb)
			case tabServerDeleted:
				tb.serverDeleted = true
				deleted = true
			}
		}
	}
	if len(dirty) > 0 {
		a.promptOverwriteDirtyTabs(dirty)
		dirtyPrompt = true
	}
	return refreshed, dirtyPrompt, deleted
}

type openTabState int

const (
	tabUnchanged openTabState = iota
	tabRefreshed
	tabKeptDirty
	tabServerDeleted
)

func (a *app) refreshRequestTab(col *collection, tb *tab) openTabState {
	if tb.serverDeleted {
		// Already flagged: keep the tab as is; the user decides with Save As.
		return tabUnchanged
	}
	fresh := findRequest(col, tb.Req.ID)
	if fresh == nil && tb.Req.UID != "" {
		// A server-side rename/move changes the file path (the request ID);
		// the UID is the stable identity, so look it up before declaring the
		// tab server-deleted.
		if r := findRequestByUID(col, tb.Req.UID); r != nil {
			tb.Req.ID = r.ID
			fresh = r
		}
	}
	if fresh == nil {
		return tabServerDeleted
	}
	if tb.Dirty {
		if sameRequestData(col, tb.Req, fresh) {
			return tabUnchanged
		}
		return tabKeptDirty
	}
	if sameRequestData(col, tb.Req, fresh) {
		return tabUnchanged
	}
	a.applyRequestToTab(tb, fresh)
	return tabRefreshed
}

func (a *app) refreshDocTab(col *collection, tb *tab) openTabState {
	if tb.serverDeleted {
		return tabUnchanged
	}
	fresh := findDocByUID(col, tb.Doc.ID)
	if fresh == nil {
		return tabServerDeleted
	}
	// A doc tab holds the tree's own document pointer, which a sync mutates in
	// place before the tree reloads; the MD editor source is the copy that can
	// still be stale, so the comparison has to include it.
	editorStale := tb.Md != nil && tb.Md.currentSource() != fresh.Content
	if tb.Dirty || (tb.Md != nil && tb.Md.dirty) {
		if sameDocData(tb.Doc, fresh) && !editorStale {
			return tabUnchanged
		}
		return tabKeptDirty
	}
	if sameDocData(tb.Doc, fresh) && !editorStale {
		return tabUnchanged
	}
	a.applyDocToTab(col, tb, fresh)
	return tabRefreshed
}

// applyRequestToTab swaps the fresh request into a clean tab, keeping tab UI
// state (section, split, examples, response) and resetting editor buffers that
// were bound to the old request.
func (a *app) applyRequestToTab(tb *tab, fresh *Request) {
	if tb == nil || fresh == nil {
		return
	}
	r := fresh.Clone()
	r.Examples = tb.Req.Examples
	tb.Req = r
	tb.setDirty(false)
	tb.serverDeleted = false
	if tb.URLHL != nil {
		tb.URLHL.last = r.URL
		if tb.URLHL.state != nil {
			tb.URLHL.state.Buffer.Reset(r.URL)
		}
	}
	if tb.BodyHL != nil {
		tb.BodyHL.last = r.BodyRaw
		if tb.BodyHL.state != nil {
			tb.BodyHL.state.Buffer.Reset(r.BodyRaw)
		}
	}
	if tb.RespSampleHL != nil && r.RespDoc != nil {
		tb.RespSampleHL.last = r.RespDoc.Sample
		if tb.RespSampleHL.state != nil {
			tb.RespSampleHL.state.Buffer.Reset(r.RespDoc.Sample)
		}
	}
	// Sync the bound form fields too: undo/redo and a sync refresh replace the
	// whole request, and the request docs textarea sits on a persistent signal
	// that would otherwise keep showing the old Markdown.
	tb.syncTabForms()
	tb.bodyTree.reset()
	tb.syncSeeded = false
}

// applyDocToTab swaps the fresh document into a clean tab and reloads the MD
// editor source while keeping its current view mode and split ratio.
func (a *app) applyDocToTab(col *collection, tb *tab, fresh *mdDoc) {
	if tb == nil || fresh == nil {
		return
	}
	d := *fresh
	tb.Doc = &d
	tb.setDirty(false)
	tb.serverDeleted = false
	if tb.Md == nil {
		return
	}
	mode, lastMode := tb.Md.mode, tb.Md.lastMode
	split := tb.Md.splitPercent
	tb.Md.reload(fresh.Content)
	tb.Md.mode, tb.Md.lastMode = mode, lastMode
	// reload bumps its own reload signal, which rebuilds the view under the
	// mode above; push the restored mode into the selector so it agrees.
	if mode >= 0 && mode < len(modeLabels()) {
		tb.Md.setMode(mode)
		tb.Md.lastMode = mode
	}
	tb.Md.setSplitPercent(split)
	if col != nil {
		tb.Md.setImageLoader(docImageLoader(col, fresh.Path))
	}
}

// promptOverwriteDirtyTabs asks once whether the server version should replace
// the local edit of every dirty tab a sync could not refresh.
func (a *app) promptOverwriteDirtyTabs(dirty []*tab) {
	if len(dirty) == 0 {
		return
	}
	if len(dirty) == 1 {
		a.confirmText = "「" + dirty[0].title() + T("」在服务器上有更新，但本页还有未保存的修改。")
	} else {
		a.confirmText = Tf("%d 个打开的页签在服务器上有更新，但还有未保存的修改。", len(dirty))
	}
	a.confirmText += T("用服务器版本覆盖会丢失当前编辑内容。")
	a.confirmTitle = T("服务器内容已更新")
	a.confirmOK = T("覆盖本地修改")
	seqs := make([]int, 0, len(dirty))
	for _, tb := range dirty {
		seqs = append(seqs, tb.Seq)
	}
	a.confirmRun = func() { a.overwriteDirtyTabs(seqs) }
	a.confirmOpen.Set(true)
}

// overwriteDirtyTabs applies the server version to the listed dirty tabs. A
// tab closed or already clean in the meantime is skipped.
func (a *app) overwriteDirtyTabs(seqs []int) {
	changed := false
	for _, seq := range seqs {
		tb := a.tabBySeq(seq)
		if tb == nil {
			continue
		}
		if tb.isDoc() && tb.Doc != nil {
			col := a.collectionOfDoc(tb)
			if col == nil {
				continue
			}
			fresh := findDocByUID(col, tb.Doc.ID)
			if fresh == nil {
				continue
			}
			tb.setDirty(false)
			if tb.Md != nil {
				tb.Md.setDirty(false)
			}
			a.applyDocToTab(col, tb, fresh)
			changed = true
			continue
		}
		if tb.Req == nil || tb.Req.ID == "" {
			continue
		}
		col := a.collectionByDir(tb.Req.Root)
		if col == nil {
			continue
		}
		fresh := findRequest(col, tb.Req.ID)
		if fresh == nil {
			continue
		}
		tb.setDirty(false)
		a.applyRequestToTab(tb, fresh)
		changed = true
	}
	if changed {
		a.setStatus(T("已用服务器版本覆盖本地修改"), false)
	}
}

// collectionOfDoc finds the collection a document tab belongs to. The tab
// records its collection at open time; the tree lookup is a fallback for tabs
// created before that field existed.
func (a *app) collectionOfDoc(tb *tab) *collection {
	if tb == nil || tb.Doc == nil {
		return nil
	}
	if tb.colDir != "" {
		if col := a.collectionByDir(tb.colDir); col != nil {
			return col
		}
	}
	if d := tb.Doc; d.Path != "" {
		for _, col := range a.collections {
			if col == nil || col.Dir == "" {
				continue
			}
			if findDoc(col, d.Path) != nil {
				return col
			}
		}
	}
	return nil
}

// sameRequestData reports whether a tab's request already holds what the tree
// has for it, comparing the fields sync writes.
func sameRequestData(col *collection, a, b *Request) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.UID != b.UID || a.Name != b.Name || a.Method != b.Method || a.URL != b.URL ||
		a.Folder != b.Folder || a.LifecycleStatus != b.LifecycleStatus || a.Version != b.Version ||
		a.DeprecatedAt != b.DeprecatedAt || a.Docs != b.Docs || a.Summary != b.Summary {
		return false
	}
	pa, errA := syncPayloadFor(col, a)
	pb, errB := syncPayloadFor(col, b)
	if errA == nil && errB == nil {
		if string(pa) != string(pb) {
			return false
		}
	}
	return true
}

// sameDocData reports whether a document tab already holds the tree's content.
func sameDocData(a, b *mdDoc) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.ID == b.ID && a.Name == b.Name && a.Content == b.Content &&
		a.Seq == b.Seq && a.Path == b.Path && a.Folder == b.Folder
}

// saveDeletedRequestTab opens the regular Save As dialog for a request tab
// whose item the server deleted, so the user can keep the content as a new
// local request.
func (a *app) saveDeletedRequestTab(tb *tab) {
	if tb == nil || tb.Req == nil {
		return
	}
	a.openSaveAs(tb)
}

// docTabBody draws a document tab with the server-deleted banner above the
// embedded editor when the item is gone on the server.
func (a *app) docTabBody(tb *tab) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		if tb.serverDeleted {
			a.serverDeletedBanner(tb)
		}
		tb.Md.embeddedView()
	})
}

// saveDeletedDocTab writes a server-deleted document tab's current content as a
// new document beside its old folder, never overwriting the old file (which is
// already gone) and never colliding with an existing name.
func (a *app) saveDeletedDocTab(tb *tab) {
	if tb == nil || tb.Doc == nil {
		return
	}
	col := a.collectionOfDoc(tb)
	if col == nil {
		a.setStatus(T("找不到文档所属的集合"), true)
		return
	}
	src := tb.Doc.Content
	if tb.Md != nil {
		src = tb.Md.currentSource()
	}
	folder := tb.Doc.Folder
	name := tb.Doc.Name
	var newDoc *mdDoc
	var err error
	for i := 0; i < 50; i++ {
		attempt := name
		if i > 0 {
			attempt = name + " (" + itoa(i+1) + ")"
		}
		newDoc, err = createDoc(col, folder, attempt)
		if err == nil {
			break
		}
	}
	if err != nil || newDoc == nil {
		if err != nil {
			a.setStatus(err.Error(), true)
		}
		return
	}
	newDoc.Content = src
	if err := saveDoc(col, newDoc); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.reloadCollectionQuiet(col)
	// Point the tab at the saved copy so it is no longer marked deleted.
	d := *newDoc
	d.Content = src
	tb.Doc = &d
	tb.setDirty(false)
	tb.serverDeleted = false
	if tb.Md != nil {
		tb.Md.setDirty(false)
	}
	a.setStatus(T("已另存为文档 ")+newDoc.Name, false)
}

// serverDeletedBanner draws the notice on a tab whose item the server removed,
// with the Save As action that keeps the content.
func (a *app) serverDeletedBanner(tb *tab) {
	if tb == nil || !tb.serverDeleted {
		return
	}

	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Background(s.Palette.Warning.Alpha(0.12)), s.Radius(appControlRadius)).Children(func() {
		ui.Text(T("这条内容已在服务器上删除，当前页签保留的是本地内容。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if tb.isDoc() {
			controlButton(T("另存为"), T("另存为文档 ")+tb.Doc.Name).OnClick(func() {
				a.saveDeletedDocTab(tb)
			})
		} else if tb.Req != nil {
			controlButton(T("另存为"), T("另存为请求 ")+tb.Req.Name).OnClick(func() {
				a.saveDeletedRequestTab(tb)
			})
		}
	})
}
