package app

// 文件级动作：保存、另存为、重命名、删除、新建分组与集合。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *app) saveActive() {
	t := a.activeTab()
	if t == nil {
		return
	}
	if !t.isDoc() && t.Req != nil && t.Req.ID == "" {
		// A scratch tab has no disk path yet; Ctrl/Cmd+S asks for the name
		// instead of failing with a message that points at a menu item.
		a.saveAsName = t.Req.Name
		a.saveAsOpen = true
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
	r := t.Req.Clone()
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
		// The picker now leads straight here, so the failure has to say what
		// failed: the raw message ("目录里没有 opencollection.yml") reads as if
		// the app broke rather than the chosen folder.
		a.setStatus(T("打开集合失败：")+err.Error(), true)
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
	a.remember()
	a.setStatus(T("已打开集合 ")+c.Name, false)
}
