package app

// 集合树的行级菜单与集合级动作。

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// writeClipboard is a variable so headless tests can observe a copy: mygo's
// Clipboard needs a real window, so the menus would otherwise panic under the
// UI tester. Same convention as openPath and pickDirectory above.
var writeClipboard = mygo.Clipboard.WriteText

// copyPromptTo writes the agent prompt for one resource to the clipboard. The
// four menus share it so the placeholder names, the collection name and the
// feedback can never drift apart between row types.
//
// An empty uid means the resource has no stable identity to hand out (a request
// saved before meta.uid existed, the built-in sample collection). Callers pass
// Disabled instead of reaching this, so an empty id here is a programming
// mistake rather than something to paper over with the path.
func (a *app) copyPromptTo(col *collection, uid, kind, name string) {
	colName := ""
	if col != nil {
		colName = col.Name
	}
	writeClipboard(a.prefs.CopyPrompt(uid, colName, kind, name))
	a.setStatus(T("已复制提示信息"), false)
}

// activateFor focuses the collection a menu action is about to change. Most
// actions (new request, new document, new folder, import, export) read the
// active root, and a right-click on another root is not a request to keep
// working in the old one; without this the action landed in the wrong
// collection.
func (a *app) activateFor(col *collection) {
	if col == nil {
		return
	}
	if i := a.collectionIndex(col); i >= 0 && i != a.activeCol {
		a.setActiveCollection(i)
	}
}

// collectionMenu groups the collection's actions by what they do, each group
// separated by a line: view/settings · create · import-export · tree & file ·
// close. Separators are the only change; every item keeps its wording and its
// handler, so clicking behaves exactly as before.
func (a *app) collectionMenu(m *ui.Menu, col *collection) {
	// 视图与设置
	m.Item(T("概览")).OnClick(func() {
		a.activateFor(col)
		a.openOverview()
	})
	m.Item(T("集合设置")).OnClick(func() {
		a.activateFor(col)
		a.openCollectionScope()
	})
	// 复制提示信息：内置示例集合没有清单，也就没有 uid，菜单项灰显而不是
	// 复制一句 id 为空的提示。
	m.Item(T("复制提示信息")).Disabled(col.UID == "").OnClick(func() {
		a.copyPromptTo(col, col.UID, T("集合"), col.Name)
	})
	m.Separator()
	// 新建
	m.Item(T("新建请求")).OnClick(func() {
		a.activateFor(col)
		a.newScratch()
	})
	m.Item(T("新建 gRPC 请求")).OnClick(func() {
		a.activateFor(col)
		a.newScratchKind("grpc")
	})
	m.Item(T("新建 WebSocket 请求")).OnClick(func() {
		a.activateFor(col)
		a.newScratchKind("websocket")
	})
	m.Item(T("新建 SSE 请求")).OnClick(func() {
		a.activateFor(col)
		a.newScratchKind("sse")
	})
	m.Item(T("新建 MD 文档")).OnClick(func() {
		a.activateFor(col)
		a.openNewDoc("")
	})
	// TODO(mygo 1.0): this handler changes a.newFolderOpen, a.newFolderName, a.newFolderParent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(T("新建分组")).OnClick(func() {
		a.activateFor(col)
		a.newFolderOpen.Set(true)
		a.newFolderName = ""
		a.newFolderParent = ""
	})
	m.Separator()
	// 导入 / 导出
	m.Item(T("导入集合…")).OnClick(func() {
		a.activateFor(col)
		a.openTransfer(transferImport)
	})
	m.Item(T("导出集合…")).OnClick(func() {
		a.activateFor(col)
		a.openTransfer(transferExport)
	})
	m.Separator()
	// 树的展开与文件位置
	m.Item(T("刷新集合")).OnClick(func() {
		// 手动刷新必须反映磁盘真相，不能被短路当成「没变」。
		a.forceReloadCollection(col)
	})
	m.Item(T("展开全部")).OnClick(func() {
		a.expandAll()
	})
	m.Item(T("折叠全部")).OnClick(func() {
		a.collapseAll()
	})
	m.Item(T("在文件管理器中打开")).OnClick(func() {
		if col.Dir == "" {
			return
		}
		if err := openPath(col.Dir); err != nil {
			a.setStatus(err.Error(), true)
		}
	})
	m.Separator()
	// 关闭
	m.Item(T("关闭集合")).Disabled(len(a.collections) <= 1).OnClick(func() {
		a.askCloseCollection(col)
	})
}

// folderMenu mirrors collectionMenu's grouping: settings · create · open in
// file manager · manage (clone/rename/delete) · refresh. Order and handlers are
// untouched; only the lines between groups changed, so 在文件管理器中打开 no
// longer sits inside the create block where it did not belong.
func (a *app) folderMenu(m *ui.Menu, col *collection, f *folder) {
	// 设置
	m.Item(T("分组设置")).OnClick(func() {
		a.openFolderScope(f)
	})
	// 老分组可能没有 folder.yml，也就没有 uid：退到集合内路径，它同样是
	// MCP 能解析的 id。
	m.Item(T("复制提示信息")).OnClick(func() {
		id := f.UID
		if id == "" {
			id = f.Path
		}
		a.copyPromptTo(col, id, T("分组"), f.Name)
	})
	m.Separator()
	// 新建
	// TODO(mygo 1.0): this handler changes a.newFolderOpen, a.newFolderName, a.newFolderParent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(T("新建子分组")).OnClick(func() {
		a.newFolderOpen.Set(true)
		a.newFolderName = ""
		a.newFolderParent = f.Path
	})
	m.Item(T("在此新建请求")).OnClick(func() {
		a.newRequestInFolder(f.Path)
	})
	m.Item(T("在此新建 gRPC 请求")).OnClick(func() {
		a.newRequestInFolderKind(f.Path, "grpc")
	})
	m.Item(T("在此新建 WebSocket 请求")).OnClick(func() {
		a.newRequestInFolderKind(f.Path, "websocket")
	})
	m.Item(T("在此新建 SSE 请求")).OnClick(func() {
		a.newRequestInFolderKind(f.Path, "sse")
	})
	m.Item(T("在此新建 MD 文档")).OnClick(func() {
		a.openNewDoc(f.Path)
	})
	m.Separator()
	// 文件位置
	m.Item(T("在文件管理器中打开")).OnClick(func() {
		if col.Dir == "" {
			return
		}
		if err := openPath(col.Dir + "/" + f.Path); err != nil {
			a.setStatus(err.Error(), true)
		}
	})
	m.Separator()
	// 管理：克隆 / 重命名 / 删除
	m.Item(T("克隆分组")).OnClick(func() {
		a.cloneFolderAt(f)
	})
	m.Item(T("重命名分组…")).OnClick(func() {
		a.openRenameFolder(col, f)
	})
	m.Item(T("删除分组…")).OnClick(func() {
		a.confirmDeleteFolder(col, f)
	})
	m.Separator()
	// 刷新
	m.Item(T("刷新集合")).OnClick(func() {
		// 手动刷新必须反映磁盘真相，不能被短路当成「没变」。
		a.forceReloadCollection(col)
	})
}

// requestMenu groups by what the action does to the request: open/copy/path ·
// manage (rename/save as) · delete. 重命名 and 另存为 are both "keep a copy
// under another name", so they read as one block instead of being split by the
// delete that followed them.
func (a *app) requestMenu(m *ui.Menu, col *collection, r *Request) {
	// 打开与复制
	m.Item(T("打开")).OnClick(func() {
		a.openRequest(r)
	})
	m.Item(T("复制 URL")).OnClick(func() {
		mygo.Clipboard.WriteText(r.URL)
		a.setStatus(T("已复制 URL"), false)
	})
	// 老请求没有 meta.uid：灰显，而不是拿相对路径冒充唯一 id。
	m.Item(T("复制提示信息")).Disabled(r.UID == "").OnClick(func() {
		a.copyPromptTo(col, r.UID, T("请求"), r.Name)
	})
	m.Item(T("在文件管理器中打开")).OnClick(func() {
		if r.ID != "" {
			a.openContainingDir(r.ID)
		}
	})
	m.Separator()
	// 管理：重命名 / 另存为
	m.Item(T("重命名…")).OnClick(func() {
		a.openRenameRequest(col, r)
	})
	// Save As used to sit in the request's URL row; the design keeps only the
	// save icon there, so the copy-with-another-name lives here, where a
	// request is managed.
	m.Item(T("另存为…")).OnClick(func() {
		if tb := a.activeTab(); tb == nil || tb.Req != r {
			a.openRequest(r)
		}
		a.openSaveAs(a.activeTab())
	})
	m.Separator()
	// 删除
	m.Item(T("删除…")).OnClick(func() {
		a.confirmDeleteRequest(col, r)
	})
}

func (a *app) docMenu(m *ui.Menu, col *collection, d *mdDoc) {
	m.Item(T("打开")).OnClick(func() {
		a.openDoc(d)
	})
	m.Item(T("复制路径")).OnClick(func() {
		mygo.Clipboard.WriteText(d.Path)
		a.setStatus(T("已复制文档路径 ")+d.Path, false)
	})
	// 文档的 ID 在有 frontmatter 时就是 uid；老文档退化成相对路径，get_doc
	// 同样认，所以这里不灰显。
	m.Item(T("复制提示信息")).OnClick(func() {
		a.copyPromptTo(col, d.ID, T("文档"), d.Name)
	})
	m.Item(T("在文件管理器中打开")).OnClick(func() {
		if d.Path != "" {
			a.openContainingDir(d.Path)
		}
	})
	m.Separator()
	m.Item(T("重命名…")).OnClick(func() {
		a.openRenameDoc(col, d)
	})
	m.Item(T("删除…")).OnClick(func() {
		a.confirmDeleteDoc(col, d)
	})
}

func (a *app) expandAll() {
	a.treeOpen = map[string]bool{}
	a.setStatus(T("已展开全部分组"), false)
}

func (a *app) collapseAll() {
	if a.treeOpen == nil {
		a.treeOpen = map[string]bool{}
	}
	for _, col := range a.collections {
		// The root row is a branch too; folding every group but leaving the
		// roots open was not what "collapse all" says.
		a.treeOpen[collectionKey(col)] = false
		var walk func([]*folder)
		walk = func(folders []*folder) {
			for _, f := range folders {
				a.treeOpen[folderKey(col, f)] = false
				walk(f.Children)
			}
		}
		walk(col.Folders)
	}
	a.setStatus(T("已折叠全部分组"), false)
}

func (a *app) reloadCollection(col *collection) {
	defer a.uiBump()
	a.reloadCollectionInner(col, false)
}

// forceReloadCollection rebuilds regardless of the structural shortcut. The
// "refresh collection" action uses it: a manual refresh must never be a no-op
// just because the directory looks unchanged.
func (a *app) forceReloadCollection(col *collection) {
	a.reloadCollectionInner(col, true)
}

// reloadCollectionInner rebuilds one collection from disk. Unless forced it lets
// the structural shortcut decide whether a rebuild is needed at all: an unchanged
// directory returns the previous tree in about a millisecond.
//
// Content edits are what the shortcut cannot see (writing a file does not move
// its directory's mtime); those are covered by the write paths, the file watcher
// and setSyncBinding, each of which drops the shortcut where it changes state.
func (a *app) reloadCollectionInner(col *collection, force bool) {
	if col.Dir == "" {
		a.setStatus(T("内置示例集合没有可刷新的目录"), true)
		return
	}
	if force {
		dropCollectionCache(col.Dir)
	}
	nc, err := loadCollection(col.Dir)
	if err != nil {
		// A directory that is gone is not a temporary read failure: keeping the
		// root in the sidebar means every request under it fails with an OS
		// error and nothing says the collection no longer exists.
		if _, statErr := os.Stat(col.Dir); os.IsNotExist(statErr) {
			a.dropMissingCollection(col)
			a.setStatus(T("集合目录已不存在，已从列表移除：")+col.Name, true)
			return
		}
		a.setStatus(err.Error(), true)
		return
	}
	// 按 Dir 定位而不是指针：并发写时后到的请求拿着重载前的旧指针，
	// 指针比较会落空，新树被静默丢弃，客户端随后读到旧数据。
	// SortMode is view state that lives on the model: carry it over, or every
	// reload silently put the tree back to "in order".
	nc.SortMode = col.SortMode
	if i := a.collectionIndex(col); i >= 0 {
		a.collections[i] = nc
	}
	// The tree changed, so the export selection must be seeded again: a request
	// created since the last seed would otherwise be missing from the dialog.
	a.resetExportSelection()
	a.syncMockRoutes()
	// A reload can drop rows (deleted outside the app, or by a rename), so the
	// menu-state map must not keep keys for rows that are gone.
	a.pruneTreeMenuOpen()
	a.setStatus(T("已刷新集合 ")+nc.Name, false)
}

func (a *app) askCloseCollection(col *collection) {
	if len(a.collections) <= 1 {
		a.setStatus(T("至少保留一个集合"), true)
		return
	}
	a.confirmTitle = T("关闭集合")
	a.confirmText = T("关闭「") + col.Name + T("」只会从工作区移除，不会删除磁盘文件。")
	a.confirmOK = T("关闭集合")
	a.confirmRun = func() { a.closeCollection(col) }
	a.confirmOpen.Set(true)
}

func (a *app) closeCollection(col *collection) {
	if len(a.collections) <= 1 {
		a.setStatus(T("至少保留一个集合"), true)
		return
	}
	a.saveRootUI()
	if i := a.collectionIndex(col); i >= 0 {
		a.collections = append(a.collections[:i], a.collections[i+1:]...)
		delete(a.envNames, envKey(col))
		// Closing the root of an open share ends the session with it; the
		// pane would otherwise draw a collection that is no longer listed.
		if a.share != nil && a.share.Col == col {
			a.share = nil
		}
		if a.activeCol > i {
			a.activeCol--
		}
		if a.activeCol >= len(a.collections) {
			a.activeCol = len(a.collections) - 1
		}
		if a.activeCol < 0 {
			a.activeCol = 0
		}
		a.restoreRootUI()
		a.remember()
		// 关掉的集合不再重载，它缓存下来的解析结果没有用了。
		dropRequestCache(col.Dir)
		a.setStatus(T("已关闭集合 ")+col.Name, false)
	}
}

// selectionKey identifies a selected row. It carries the collection because the
// tree draws every root at once: "req|users.yml" alone cannot say which root's
// users.yml was picked, and deleting by that key used to delete the active
// root's file instead of the selected one.
func selectionKey(col *collection, kind, id string) string {
	dir := ""
	if col != nil {
		dir = col.Dir
	}
	return dir + "|" + kind + "|" + id
}

func (a *app) toggleSelected(col *collection, kind, id string) {
	if a.selectedIDs == nil {
		a.selectedIDs = map[string]bool{}
	}
	key := selectionKey(col, kind, id)
	if a.selectedIDs[key] {
		delete(a.selectedIDs, key)
	} else {
		a.selectedIDs[key] = true
	}
	// The rows' multi-select marks and the toolbar's delete action follow this.
	a.uiBump()
}

func (a *app) confirmDeleteSelected() {
	if len(a.selectedIDs) == 0 {
		return
	}
	n := len(a.selectedIDs)
	a.confirmTitle = T("删除所选")
	a.confirmText = T("将把选中的 ") + itoa(n) + T(" 项移动到 .trash，可从回收站恢复。")
	a.confirmOK = T("删除所选")
	a.confirmRun = a.deleteSelected
	a.confirmOpen.Set(true)
}

func (a *app) deleteSelected() {
	// Group the keys by collection: a selection can span roots, and each file
	// must be deleted from the root it actually belongs to.
	type target struct{ kind, id string }
	perRoot := map[*collection][]target{}
	for key := range a.selectedIDs {
		parts := strings.SplitN(key, "|", 3)
		if len(parts) != 3 {
			continue
		}
		col := a.collectionByDir(parts[0])
		if col == nil {
			continue
		}
		perRoot[col] = append(perRoot[col], target{kind: parts[1], id: parts[2]})
	}
	for col, items := range perRoot {
		for _, it := range items {
			switch it.kind {
			case "req":
				if r := findRequest(col, it.id); r != nil {
					if err := a.recordPendingDelete(col, "api", r.UID, r.Name); err != nil {
						a.setStatus(err.Error(), true)
						return
					}
					a.removeRequestExamplesForDelete(col, r)
					if err := deleteRequestFile(col, r); err != nil {
						_ = a.dropPendingDelete(col, r.UID)
						a.setStatus(err.Error(), true)
						return
					}
				}
			case "doc":
				if d := findDoc(col, it.id); d != nil {
					if err := a.recordPendingDelete(col, "doc", d.ID, d.Name); err != nil {
						a.setStatus(err.Error(), true)
						return
					}
					if err := deleteDocFile(col, d); err != nil {
						_ = a.dropPendingDelete(col, d.ID)
						a.setStatus(err.Error(), true)
						return
					}
				}
			}
		}
	}
	a.dropTabs(func(t *tab) bool {
		if t.Req != nil {
			for col := range perRoot {
				if a.selectedIDs[selectionKey(col, "req", t.Req.ID)] {
					return false
				}
			}
			return true
		}
		if t.Doc != nil {
			for col := range perRoot {
				if a.selectedIDs[selectionKey(col, "doc", t.Doc.Path)] {
					return false
				}
			}
			return true
		}
		return true
	})
	a.selectedIDs = map[string]bool{}
	for col := range perRoot {
		a.reloadCollection(col)
	}
	a.setStatus(T("已移动所选到回收站"), false)
}

func (a *app) cloneFolderAt(f *folder) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("请先打开磁盘集合再克隆分组"), true)
		return
	}
	rel, err := cloneFolder(c, f)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.reloadCollection(c)
	a.setStatus(T("已克隆分组到 ")+rel, false)
}

func (a *app) newRequestInFolder(folder string) { a.newRequestInFolderKind(folder, "http") }

// newRequestInFolderKind creates a disk-backed request and saves its protocol
// before opening it. The store's CreateRequest defaults to HTTP.
func (a *app) newRequestInFolderKind(folder, kind string) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("请先打开磁盘集合再新建请求"), true)
		return
	}
	name := T("新建请求")
	switch kind {
	case "grpc":
		name = T("新建 gRPC 请求")
	case "websocket":
		name = T("新建 WebSocket 请求")
	case "sse":
		name = T("新建 SSE 请求")
	}
	r, err := createRequest(c, folder, name)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if kind != "http" {
		r.Kind = kind
		if kind == "grpc" {
			r.GRPC = &grpcConfig{Stream: "unary"}
		}
		if err := saveRequest(c, r); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
	}
	a.reloadCollection(c)
	nc := a.currentCollection()
	if nc != nil {
		if found := findRequest(nc, r.ID); found != nil {
			a.openRequest(found)
		}
	}
	a.setStatus(T("已新建请求 ")+r.Name, false)
}

func (a *app) openContainingDir(rel string) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("内置示例集合没有所在目录"), true)
		return
	}
	path := filepath.Dir(filepath.Join(c.Dir, filepath.FromSlash(rel)))
	if err := openPath(path); err != nil {
		a.setStatus(T("打开目录失败：")+err.Error(), true)
	}
}

// chooseCollectionDir opens the system's directory picker. Dialogs block, so
// it runs on its own goroutine; Context.Invalidate may be called from any.
func (a *app) chooseCollectionDir() {
	c := ui.Current()
	_ = c
	choose := func() {
		paths, err := pickDirectory(a.win, T("选择集合目录"))
		if err != nil {
			a.setStatus(T("选择目录失败：")+err.Error(), true)
			return
		}
		if len(paths) == 0 {
			return
		}
		a.addCollection(paths[0])
		if c != nil {
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		}
	}
	// Without a window (headless tests) there is no dialog to block, and
	// running inline keeps the state change observable without a race.
	if a.win == nil {
		choose()
		return
	}
	go choose()
}

// dropMissingCollection removes a root whose directory no longer exists. It is
// deliberately not closeCollection: that one refuses to leave zero roots, which
// is right for a user action but wrong here — the directory is gone, so keeping
// the row would keep a tree that cannot load.
func (a *app) dropMissingCollection(col *collection) {
	i := a.collectionIndex(col)
	if i < 0 {
		return
	}
	a.saveRootUI()
	a.collections = append(a.collections[:i], a.collections[i+1:]...)
	delete(a.envNames, envKey(col))
	if a.share != nil && a.share.Col == col {
		a.share = nil
	}
	if a.activeCol > i {
		a.activeCol--
	}
	if a.activeCol >= len(a.collections) {
		a.activeCol = len(a.collections) - 1
	}
	if a.activeCol < 0 {
		a.activeCol = 0
	}
	a.restoreRootUI()
	a.remember()
}
