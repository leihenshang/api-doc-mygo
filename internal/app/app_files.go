package app

// 文件级动作：保存、另存为、重命名、删除、新建分组与集合。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/store"
)

func (a *app) saveActive() {
	t := a.activeTab()
	if t == nil {
		return
	}
	if a.needsSaveAs(t) {
		// 没有落盘路径的请求（临时请求，或示例集合里的请求）Ctrl/Cmd+S
		// 直接开「另存为」：先前的实现只对 ID=="" 开窗，示例集合的请求
		// ID 非空却没有目录，于是只弹一句「只能另存为」而没有窗口。
		a.openSaveAs(t)
		a.setStatus(T("临时请求请先另存为"), false)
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

// saveAndCloseTab saves the dirty tab and closes it only when the write
// succeeds; a request without a file goes through Save As and closes after it.
func (a *app) saveAndCloseTab(seq int) {
	for i, tb := range a.tabs {
		if tb.Seq != seq {
			continue
		}
		if a.needsSaveAs(tb) {
			a.openSaveAs(tb)
			a.saveAsCloseSeq = seq
			a.setStatus(T("临时请求请先另存为"), false)
			return
		}
		msg, err := a.saveTab(tb)
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.lastSaved = time.Now()
		a.setStatus(msg, false)
		a.closeTab(i)
		return
	}
}

// needsSaveAs reports whether t has nowhere to be saved: a scratch request
// (no ID yet), or a request whose collection is not on disk — the built-in
// demo collection has a name but no directory.
func (a *app) needsSaveAs(t *tab) bool {
	if t == nil || t.isDoc() || t.Conflict != nil || t.Req == nil {
		return false
	}
	if t.Req.ID == "" {
		return true
	}
	c := a.currentCollection()
	return c == nil || c.Dir == ""
}

// saveTab writes one tab to disk and clears its dirty marker. The caller
// decides whether to report the message, so save-all can summarize once.
func (a *app) saveTab(t *tab) (string, error) {
	if t == nil {
		return "", errors.New(T("当前标签没有可保存的请求"))
	}
	if t.Conflict != nil {
		return a.saveConflictTab(t)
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
			t.Md.setDirty(false)
			t.Md.status = T("已保存")
		}
		t.setDirty(false)
		return T("已保存文档 ") + t.Doc.Name, nil
	}
	if t.Req == nil {
		return "", errors.New(T("当前标签没有可保存的请求"))
	}
	if t.Req.ID == "" {
		return "", errors.New(T("临时请求没有落盘路径，请用「另存为」保存"))
	}
	c := a.currentCollection()
	if err := saveRequest(c, t.Req); err != nil {
		return "", err
	}
	// The tree reads the collection's Request objects, not the tab's draft.
	// Write the saved draft back in place so a renamed title shows up now
	// instead of waiting for the file watcher to reload the whole collection.
	if r := findRequest(c, t.Req.ID); r != nil {
		*r = *t.Req.Clone()
	}
	deleteDraft(c, t.Req.ID)
	t.setDirty(false)
	// The tree reads the collection's requests (a renamed request is drawn
	// from this revision) and the strip draws the dirty dot: save only says
	// so to those two regions, so the pane being edited keeps its focus.
	a.bumpSidebar()
	a.bumpTabBar()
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
		if a.needsSaveAs(t) {
			// 临时请求和示例集合里的请求都没有落盘位置：跳过，别用一句
			// 「只能另存为」把整批的保存结果盖掉。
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

// openNewDoc resets the dialog for a new document. folder is the tree path to
// prefill ("" or ".", collection root; otherwise a folder's full path).
// Clearing newDocLoc matters: the dialog selects by location label, and a label
// left over from a previous open would silently override this folder.
func (a *app) openNewDoc(folder string) {
	a.newDocOpen.Set(true)
	a.newDocName = ""
	a.newDocFolder = folder
	a.newDocLoc = ""
}

// newDocAt creates a document from a tree node and opens it in the editor.
// folder "" or "." = collection root.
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
	a.newDocOpen.Set(false)
	a.newDocName = ""
	a.setStatus(T("已新建文档 ")+d.Name, false)
	a.openDoc(d)
}

// openSaveAs fills the Save As dialog for t. The target is the current
// collection when it is on disk, else the first disk collection: a scratch
// request usually belongs wherever the user is working, but the built-in demo
// collection cannot take files, so pointing there would only produce an error.
func (a *app) openSaveAs(t *tab) {
	if t == nil || t.Req == nil {
		return
	}
	a.saveAsTab = t
	a.saveAsCloseSeq = 0
	a.saveAsName = t.Req.Name
	a.saveAsErr = ""
	a.saveAsCol = ""
	if c := a.currentCollection(); c != nil && c.Dir != "" {
		a.saveAsCol = c.Dir
	}
	if a.saveAsCol == "" {
		if cols := a.diskCollections(); len(cols) > 0 {
			a.saveAsCol = cols[0].Dir
		}
	}
	// A request whose own collection is known keeps its target there, even
	// when the tab is not the active one (a server-deleted tab saved while
	// another tab is in front).
	if t.Req.Root != "" {
		if c := a.collectionByDir(t.Req.Root); c != nil && c.Dir != "" {
			a.saveAsCol = c.Dir
		}
	}
	a.saveAsFolder = ""
	if c := a.collectionByDir(a.saveAsCol); c != nil && c.Dir != "" {
		a.saveAsFolder = existingFolder(c, t.Req.Folder)
	}
	a.saveAsOpen.Set(true)
}

// diskCollections lists the collections with a directory to write to.
func (a *app) diskCollections() []*collection {
	out := make([]*collection, 0, len(a.collections))
	for _, c := range a.collections {
		if c != nil && c.Dir != "" {
			out = append(out, c)
		}
	}
	return out
}

// existingFolder returns folder when the collection has it, else "" (root):
// the folder a request came from may not exist in the collection picked now.
func existingFolder(c *collection, folder string) string {
	folder = strings.Trim(strings.TrimSpace(folder), "/")
	if folder == "" || c == nil {
		return ""
	}
	for _, path := range requestFolderPaths(c) {
		if path == folder {
			return folder
		}
	}
	return ""
}

// requestFolderPaths lists every folder of c as a path from the root, in tree
// order; the root itself ("") is not included.
func requestFolderPaths(c *collection) []string {
	var out []string
	var walk func(*folder)
	walk = func(f *folder) {
		if f == nil {
			return
		}
		out = append(out, f.Path)
		for _, child := range f.Children {
			walk(child)
		}
	}
	if c != nil {
		for _, f := range c.Folders {
			walk(f)
		}
	}
	return out
}

// saveAs writes the active request under the name, collection and folder the
// dialog holds, then switches to that collection so the file is visible in the
// tree: saving into a collection the user is not looking at used to look like
// nothing happened.
func (a *app) saveAs(name string) {
	t := a.saveAsTab
	if a.saveAsCloseSeq != 0 {
		for _, tb := range a.tabs {
			if tb.Seq == a.saveAsCloseSeq {
				t = tb
				break
			}
		}
	}
	if t == nil {
		t = a.activeRequestTab()
	}
	if t == nil || t.Req == nil {
		a.saveAsErr = T("当前标签没有可保存的请求")
		a.setStatus(a.saveAsErr, true)
		return
	}
	c := a.collectionByDir(a.saveAsCol)
	if c != nil && c.Dir == "" {
		c = nil // 示例集合没有目录，写不进去
	}
	if c == nil {
		if cur := a.currentCollection(); cur != nil && cur.Dir != "" {
			c = cur
		}
	}
	if c == nil {
		a.saveAsErr = T("没有可写入的磁盘集合，请先打开一个集合目录")
		a.setStatus(a.saveAsErr, true)
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		a.saveAsErr = T("名称不能为空")
		return
	}
	folder := strings.Trim(strings.TrimSpace(a.saveAsFolder), "/")
	dir := c.Dir
	if folder != "" {
		dir = filepath.Join(dir, filepath.FromSlash(folder))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.saveAsErr = err.Error()
		a.setStatus(a.saveAsErr, true)
		return
	}
	r := t.Req.Clone()
	r.Name = name
	r.Folder = folder
	r.ID = name + ".yml"
	if folder != "" {
		r.ID = filepath.ToSlash(filepath.Join(folder, name+".yml"))
	}
	if _, err := os.Stat(filepath.Join(dir, name+".yml")); err == nil {
		r.ID = nextAvailableID(dir, name, folder)
	}
	if err := saveRequest(c, r); err != nil {
		a.saveAsErr = err.Error()
		a.setStatus(a.saveAsErr, true)
		return
	}
	t.Req = r
	t.setDirty(false)
	t.serverDeleted = false
	a.lastSaved = time.Now()
	a.saveAsOpen.Set(false)
	a.saveAsErr = ""
	a.saveAsTab = nil
	// Reload the target and switch to it: the tree must show the new file, and
	// a save into another collection must not look like a silent no-op. The tab
	// travels with the file — tabs are per collection, so leaving it behind
	// would close it and the next Ctrl/Cmd+S would ask again.
	idx := -1
	for i, col := range a.collections {
		if col == c {
			idx = i
			break
		}
	}
	a.reloadCollectionQuiet(c)
	if idx >= 0 && idx != a.activeCol {
		a.detachTab(t)
		a.setActiveCollection(idx)
		a.tabs = append(a.tabs, t)
		a.active = len(a.tabs) - 1
		a.overview = false
		a.tabScrollSeq = t.Seq
	}
	a.setStatus(T("已另存为 ")+r.Name, false)
	if seq := a.saveAsCloseSeq; seq != 0 {
		a.saveAsCloseSeq = 0
		for i, tb := range a.tabs {
			if tb.Seq == seq {
				a.closeTab(i)
				break
			}
		}
	}
}

// detachTab removes t from the tab strip, keeping the active index valid.
func (a *app) detachTab(t *tab) {
	out := a.tabs[:0]
	for _, x := range a.tabs {
		if x != t {
			out = append(out, x)
		}
	}
	a.tabs = out
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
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
func (a *app) openRenameRequest(c *collection, r *Request) {
	if r == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "request", r.ID, r.Name
	a.renameCol = c
	a.renameOpen.Set(true)
}

func (a *app) openRenameDoc(c *collection, d *mdDoc) {
	if d == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "doc", d.ID, d.Name
	a.renameCol = c
	a.renameOpen.Set(true)
}

func (a *app) openRenameFolder(c *collection, f *folder) {
	if f == nil {
		return
	}
	a.renameKind, a.renameID, a.renameName = "folder", f.Path, f.Name
	a.renameCol = c
	a.renameOpen.Set(true)
}

func (a *app) confirmDeleteFolder(c *collection, f *folder) {
	if f == nil {
		return
	}
	path := f.Path
	// A non-empty folder on a writable binding asks how far the deletion
	// reaches: local only (the safe default) or through the server's subtree.
	if n := len(folderRemoteDeleteTargets(c, f)); n > 0 {
		a.folderDel = folderDeleteChoice{Open: a.folderDel.Open, Path: path, Name: f.Name, Remote: n, Col: c}
		// The dialog's open signal is kept across the reassignment: it is the
		// one ui.Dialog follows, so reusing it is what brings the question up.
		a.folderDel.Open.Set(true)
		return
	}
	a.confirmTitle = T("删除分组")
	a.confirmText = T("将把「") + f.Name + T("」移动到 .trash，可从回收站恢复。")
	a.confirmOK = T("删除分组")
	a.confirmRun = func() { a.deleteFolderAt(c, path, false) }
	a.confirmOpen.Set(true)
}

func (a *app) deleteFolderAt(c *collection, path string, cascade bool) {
	if c == nil {
		c = a.currentCollection()
	}
	f := findFolder(c, path)
	if f == nil {
		a.setStatus(T("分组已不存在"), true)
		return
	}
	trash, propagated, err := a.deleteFolderForSync(c, f, cascade)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool {
		if !a.tabBelongsToRoot(t, c) {
			return true
		}
		return !(t.Req != nil && strings.HasPrefix(t.Req.ID, path+"/")) &&
			!(t.Doc != nil && strings.HasPrefix(t.Doc.Path, path+"/"))
	})
	a.selected = ""
	a.reloadCollection(c)
	msg := T("已移动分组到回收站 ") + trash
	if !propagated && c.Binding.IsBound() && !c.Binding.IsReadOnly() {
		msg += " · " + T("非空分组仅在本机删除，不会从服务器删除")
	} else if propagated && cascade {
		msg += " · " + T("已加入待删清单，下次同步会从服务器删除整棵子树")
	}
	a.setStatus(msg, false)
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
	a.newFolderOpen.Set(false)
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
	c := a.renameCol
	if c == nil {
		c = a.currentCollection()
	}
	if c == nil || c.Dir == "" {
		a.setStatus(T("内置示例集合不能重命名，请先打开磁盘集合"), true)
		return
	}
	a.renameCol = nil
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
		// Keep the tab, retarget it. Dropping it closed an open request — and
		// any unsaved edit on it vanished with no prompt. The rename already
		// wrote the new ID back onto r, so pointing the tab at it is enough.
		a.retargetTabs(func(t *tab) bool { return t.Req != nil && t.Req.ID == a.renameID },
			func(t *tab) { t.Req.ID = r.ID })
	case "doc":
		d := findDoc(c, a.renameID)
		if d == nil {
			a.setStatus(T("文档已不存在"), true)
			return
		}
		oldPath := d.Path
		if err := renameDocFile(c, d, name); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		// Other documents' relative links that pointed at this one follow the
		// rename; a document's own links are unaffected by its own rename.
		if oldPath != "" && oldPath != d.Path {
			if _, err := rewriteDocLinksOnDisk(c.Dir, map[string]string{oldPath: d.Path}); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
		}
		a.retargetTabs(func(t *tab) bool { return t.Doc != nil && t.Doc.ID == a.renameID },
			func(t *tab) { t.Doc.ID, t.Doc.Path = d.ID, d.Path })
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
		// Relative links inside or pointing into the renamed folder follow it.
		if _, err := rewriteDocLinksOnDisk(c.Dir, docsMovedUnderFolder(c, old, newRel)); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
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
	a.renameOpen.Set(false)
	a.reloadCollection(c)
	a.setStatus(T("已重命名为 ")+name, false)
}

func (a *app) confirmDeleteRequest(c *collection, r *Request) {
	if r == nil {
		return
	}
	id := r.ID
	a.confirmTitle = T("删除请求")
	a.confirmText = fmt.Sprintf(T("将从磁盘删除「%s」，无法撤销。"), displayName(r))
	if c != nil && c.Binding.IsBound() {
		a.confirmText += T("下次同步会从服务器删除它。")
	}
	a.confirmRun = func() { a.deleteRequest(c, id) }
	a.confirmOpen.Set(true)
}

func (a *app) deleteRequest(c *collection, id string) {
	if c == nil {
		c = a.currentCollection()
	}
	if release, ok := a.lockForAction(c); !ok {
		return
	} else {
		defer release()
	}
	r := findRequest(c, id)
	if r == nil {
		a.setStatus(T("请求已不存在"), true)
		return
	}
	// Record the intent first: if the record fails the file stays, so the
	// deletion can never reach the tree without reaching the server.
	if err := a.recordPendingDelete(c, "api", r.UID, r.Name); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.removeRequestExamplesForDelete(c, r)
	if err := deleteRequestFile(c, r); err != nil {
		_ = a.dropPendingDelete(c, r.UID)
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool {
		if t.Req == nil || t.Req.ID != id {
			return true
		}
		return !a.tabBelongsToRoot(t, c)
	})
	a.reloadCollection(c)
	a.setStatus(T("已删除 ")+displayName(r), false)
}

func (a *app) confirmDeleteDoc(c *collection, d *mdDoc) {
	if d == nil {
		return
	}
	id := d.ID
	a.confirmTitle = T("删除文档")
	a.confirmText = fmt.Sprintf(T("将从磁盘删除「%s」，无法撤销。"), d.Name)
	if c != nil && c.Binding.IsBound() {
		a.confirmText += T("下次同步会从服务器删除它。")
	}
	a.confirmRun = func() { a.deleteDoc(c, id) }
	a.confirmOpen.Set(true)
}

func (a *app) deleteDoc(c *collection, id string) {
	if c == nil {
		c = a.currentCollection()
	}
	if release, ok := a.lockForAction(c); !ok {
		return
	} else {
		defer release()
	}
	d := findDoc(c, id)
	if d == nil {
		a.setStatus(T("文档已不存在"), true)
		return
	}
	name := d.Name
	if err := a.recordPendingDelete(c, "doc", d.ID, name); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if err := deleteDocFile(c, d); err != nil {
		_ = a.dropPendingDelete(c, d.ID)
		a.setStatus(err.Error(), true)
		return
	}
	a.dropTabs(func(t *tab) bool {
		if t.Doc == nil || t.Doc.ID != id {
			return true
		}
		return !a.tabBelongsToRoot(t, c)
	})
	a.reloadCollection(c)
	a.setStatus(T("已删除文档 ")+name, false)
}

func (a *app) addCollection(dir string) {
	c, err := loadCollection(dir)
	if err != nil {
		// A directory without opencollection.yml is the one failure the user can
		// resolve, so it becomes a question instead of an error. Everything else
		// is a real failure and is reported as such.
		if errors.Is(err, store.ErrNeedsInit) {
			a.confirmInitCollection(dir)
			return
		}
		// The picker now leads straight here, so the failure has to say what
		// failed: the raw message ("目录里没有 opencollection.yml") reads as if
		// the app broke rather than the chosen folder.
		a.setStatus(T("打开集合失败：")+err.Error(), true)
		return
	}
	a.adoptCollection(c)
}

// adoptCollection adds an already loaded collection to the open set and makes
// it active. Split out of addCollection so the init path can share it: after
// initialising the directory the collection loads normally and must go through
// exactly the same bookkeeping.
func (a *app) adoptCollection(c *collection) {
	for _, existing := range a.collections {
		if existing.Dir == c.Dir {
			a.setStatus(T("这个集合已经打开"), true)
			return
		}
	}
	a.saveRootUI()
	// A collection opened from now on starts with the default sort mode from
	// the settings dialog; the tree's own toggle changes it per collection.
	c.SortMode = normSortMode(a.prefs.SortMode)
	a.collections = append(a.collections, c)
	a.activeCol = len(a.collections) - 1
	// Startup folds every root; a root opened later must behave the same, or
	// the sidebar shows one closed root and one wide open for no reason the
	// user can see.
	a.treeOpen[collectionKey(c)] = false
	a.syncMockRoutes()
	a.restoreRootUI()
	if len(c.EnvOrder) > 0 {
		a.envNames[envKey(c)] = c.EnvOrder[0]
	}
	a.remember()
	a.bumpTopbar()
	a.bumpWorkspace()
	a.setStatus(T("已打开集合 ")+c.Name, false)
}

// confirmInitCollection asks whether to initialise a directory that has no
// opencollection.yml. Yes creates the manifest and the folder structure, then
// opens the collection; No closes the dialog and leaves the disk untouched.
func (a *app) confirmInitCollection(dir string) {
	name := filepath.Base(filepath.Clean(dir))
	a.confirmTitle = T("初始化集合")
	a.confirmText = T("所选目录不是集合：缺少 opencollection.yml。") +
		"「" + name + "」" +
		T("初始化会创建 opencollection.yml，并让目录里已有的 .yml 文件成为这个集合的接口。") +
		T("是否继续？")
	a.confirmOK = T("初始化")
	a.confirmRun = func() { a.initCollectionDir(dir, name) }
	a.confirmOpen.Set(true)
}

// initCollectionDir creates the manifest and folder structure, then opens the
// collection. A failure leaves the status explaining what went wrong and does
// not add anything to the open set.
func (a *app) initCollectionDir(dir, name string) {
	if err := initCollectionDir(dir, name); err != nil {
		a.setStatus(T("初始化集合失败：")+err.Error(), true)
		return
	}
	c, err := loadCollection(dir)
	if err != nil {
		// The manifest now exists but the directory still will not load (bad
		// permissions, a malformed file written by someone else). Say so rather
		// than claiming the collection opened.
		a.setStatus(T("初始化后打开集合失败：")+err.Error(), true)
		return
	}
	a.adoptCollection(c)
}
