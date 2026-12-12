package app

// 集合树的行级菜单与集合级动作。

import (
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

// collectionMenu groups the collection's actions by what they do, each group
// separated by a line: view/settings · create · import-export · tree & file ·
// close. Separators are the only change; every item keeps its wording and its
// handler, so clicking behaves exactly as before.
func (a *app) collectionMenu(m *ui.Menu, col *collection) {
	// 视图与设置
	if m.Item(T("概览")).Chosen() {
		a.openOverview()
	}
	if m.Item(T("集合设置")).Chosen() {
		a.openCollectionScope()
	}
	// 复制提示信息：内置示例集合没有清单，也就没有 uid，菜单项灰显而不是
	// 复制一句 id 为空的提示。
	if m.Item(T("复制提示信息")).Disabled(col.UID == "").Chosen() {
		a.copyPromptTo(col, col.UID, T("集合"), col.Name)
	}
	m.Separator()
	// 新建
	if m.Item(T("新建请求")).Chosen() {
		a.newScratch()
	}
	if m.Item(T("新建 gRPC 请求")).Chosen() {
		a.newScratchKind("grpc")
	}
	if m.Item(T("新建 WebSocket 请求")).Chosen() {
		a.newScratchKind("websocket")
	}
	if m.Item(T("新建 SSE 请求")).Chosen() {
		a.newScratchKind("sse")
	}
	if m.Item(T("新建 MD 文档")).Chosen() {
		a.openNewDoc("")
	}
	if m.Item(T("新建分组")).Chosen() {
		a.newFolderOpen = true
		a.newFolderName = ""
		a.newFolderParent = ""
	}
	m.Separator()
	// 导入 / 导出
	if m.Item(T("导入集合…")).Chosen() {
		a.openTransfer(transferImport)
	}
	if m.Item(T("导出集合…")).Chosen() {
		a.openTransfer(transferExport)
	}
	m.Separator()
	// 树的展开与文件位置
	if m.Item(T("刷新集合")).Chosen() {
		// 手动刷新必须反映磁盘真相，不能被短路当成「没变」。
		a.forceReloadCollection(col)
	}
	if m.Item(T("展开全部")).Chosen() {
		a.expandAll()
	}
	if m.Item(T("折叠全部")).Chosen() {
		a.collapseAll()
	}
	if m.Item(T("在文件管理器中打开")).Chosen() && col.Dir != "" {
		if err := openPath(col.Dir); err != nil {
			a.setStatus(err.Error(), true)
		}
	}
	m.Separator()
	// 关闭
	if m.Item(T("关闭集合")).Disabled(len(a.collections) <= 1).Chosen() {
		a.askCloseCollection(col)
	}
}

// folderMenu mirrors collectionMenu's grouping: settings · create · open in
// file manager · manage (clone/rename/delete) · refresh. Order and handlers are
// untouched; only the lines between groups changed, so 在文件管理器中打开 no
// longer sits inside the create block where it did not belong.
func (a *app) folderMenu(m *ui.Menu, col *collection, f *folder) {
	// 设置
	if m.Item(T("分组设置")).Chosen() {
		a.openFolderScope(f)
	}
	// 老分组可能没有 folder.yml，也就没有 uid：退到集合内路径，它同样是
	// MCP 能解析的 id。
	if m.Item(T("复制提示信息")).Chosen() {
		id := f.UID
		if id == "" {
			id = f.Path
		}
		a.copyPromptTo(col, id, T("分组"), f.Name)
	}
	m.Separator()
	// 新建
	if m.Item(T("新建子分组")).Chosen() {
		a.newFolderOpen = true
		a.newFolderName = ""
		a.newFolderParent = f.Path
	}
	if m.Item(T("在此新建请求")).Chosen() {
		a.newRequestInFolder(f.Path)
	}
	if m.Item(T("在此新建 gRPC 请求")).Chosen() {
		a.newRequestInFolderKind(f.Path, "grpc")
	}
	if m.Item(T("在此新建 WebSocket 请求")).Chosen() {
		a.newRequestInFolderKind(f.Path, "websocket")
	}
	if m.Item(T("在此新建 SSE 请求")).Chosen() {
		a.newRequestInFolderKind(f.Path, "sse")
	}
	if m.Item(T("在此新建 MD 文档")).Chosen() {
		a.openNewDoc(f.Path)
	}
	m.Separator()
	// 文件位置
	if m.Item(T("在文件管理器中打开")).Chosen() && col.Dir != "" {
		if err := openPath(col.Dir + "/" + f.Path); err != nil {
			a.setStatus(err.Error(), true)
		}
	}
	m.Separator()
	// 管理：克隆 / 重命名 / 删除
	if m.Item(T("克隆分组")).Chosen() {
		a.cloneFolderAt(f)
	}
	if m.Item(T("重命名分组…")).Chosen() {
		a.openRenameFolder(f)
	}
	if m.Item(T("删除分组…")).Chosen() {
		a.confirmDeleteFolder(f)
	}
	m.Separator()
	// 刷新
	if m.Item(T("刷新集合")).Chosen() {
		// 手动刷新必须反映磁盘真相，不能被短路当成「没变」。
		a.forceReloadCollection(col)
	}
}

// requestMenu groups by what the action does to the request: open/copy/path ·
// manage (rename/save as) · delete. 重命名 and 另存为 are both "keep a copy
// under another name", so they read as one block instead of being split by the
// delete that followed them.
func (a *app) requestMenu(m *ui.Menu, r *Request) {
	// 打开与复制
	if m.Item(T("打开")).Chosen() {
		a.openRequest(r)
	}
	if m.Item(T("复制 URL")).Chosen() {
		mygo.Clipboard.WriteText(r.URL)
		a.setStatus(T("已复制 URL"), false)
	}
	// 老请求没有 meta.uid：灰显，而不是拿相对路径冒充唯一 id。
	if m.Item(T("复制提示信息")).Disabled(r.UID == "").Chosen() {
		a.copyPromptTo(a.currentCollection(), r.UID, T("请求"), r.Name)
	}
	if r.ID != "" && m.Item(T("在文件管理器中打开")).Chosen() {
		a.openContainingDir(r.ID)
	}
	m.Separator()
	// 管理：重命名 / 另存为
	if m.Item(T("重命名…")).Chosen() {
		a.openRenameRequest(r)
	}
	// Save As used to sit in the request's URL row; the design keeps only the
	// save icon there, so the copy-with-another-name lives here, where a
	// request is managed.
	if m.Item(T("另存为…")).Chosen() {
		if tb := a.activeTab(); tb == nil || tb.Req != r {
			a.openRequest(r)
		}
		a.openSaveAs(a.activeTab())
	}
	m.Separator()
	// 删除
	if m.Item(T("删除…")).Chosen() {
		a.confirmDeleteRequest(r)
	}
}

func (a *app) docMenu(m *ui.Menu, d *mdDoc) {
	if m.Item(T("打开")).Chosen() {
		a.openDoc(d)
	}
	if m.Item(T("复制路径")).Chosen() {
		mygo.Clipboard.WriteText(d.Path)
		a.setStatus(T("已复制文档路径 ")+d.Path, false)
	}
	// 文档的 ID 在有 frontmatter 时就是 uid；老文档退化成相对路径，get_doc
	// 同样认，所以这里不灰显。
	if m.Item(T("复制提示信息")).Chosen() {
		a.copyPromptTo(a.currentCollection(), d.ID, T("文档"), d.Name)
	}
	if d.Path != "" && m.Item(T("在文件管理器中打开")).Chosen() {
		a.openContainingDir(d.Path)
	}
	m.Separator()
	if m.Item(T("重命名…")).Chosen() {
		a.openRenameDoc(d)
	}
	if m.Item(T("删除…")).Chosen() {
		a.confirmDeleteDoc(d)
	}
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
		a.setStatus(err.Error(), true)
		return
	}
	// 按 Dir 定位而不是指针：并发写时后到的请求拿着重载前的旧指针，
	// 指针比较会落空，新树被静默丢弃，客户端随后读到旧数据。
	if i := a.collectionIndex(col); i >= 0 {
		a.collections[i] = nc
	}
	a.syncMockRoutes()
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
	a.confirmOpen = true
}

func (a *app) closeCollection(col *collection) {
	if len(a.collections) <= 1 {
		a.setStatus(T("至少保留一个集合"), true)
		return
	}
	a.saveRootUI()
	if i := a.collectionIndex(col); i >= 0 {
		a.collections = append(a.collections[:i], a.collections[i+1:]...)
		delete(a.envNames, col.Name)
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

func (a *app) toggleSelected(kind, id string) {
	if a.selectedIDs == nil {
		a.selectedIDs = map[string]bool{}
	}
	key := kind + "|" + id
	if a.selectedIDs[key] {
		delete(a.selectedIDs, key)
	} else {
		a.selectedIDs[key] = true
	}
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
	a.confirmOpen = true
}

func (a *app) deleteSelected() {
	c := a.currentCollection()
	if c == nil {
		return
	}
	keys := make([]string, 0, len(a.selectedIDs))
	for k := range a.selectedIDs {
		keys = append(keys, k)
	}
	for _, key := range keys {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "req":
			if r := findRequest(c, parts[1]); r != nil {
				if err := deleteRequestFile(c, r); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
			}
		case "doc":
			if d := findDoc(c, parts[1]); d != nil {
				if err := deleteDocFile(c, d); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
			}
		}
	}
	a.dropTabs(func(t *tab) bool {
		if t.Req != nil {
			return !a.selectedIDs["req|"+t.Req.ID]
		}
		if t.Doc != nil {
			return !a.selectedIDs["doc|"+t.Doc.Path]
		}
		return true
	})
	a.selectedIDs = map[string]bool{}
	a.reloadCollection(c)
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
func (a *app) chooseCollectionDir(c *ui.Context) {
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
			c.Invalidate()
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
