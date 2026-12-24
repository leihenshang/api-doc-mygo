package app

// 编辑记录弹窗的状态与动作：选中、详情、恢复、清理、保存期限设置。

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) editHistoryRevision() *ui.Signal[int] {
	if a.editHistoryRev == nil {
		a.editHistoryRev = ui.NewSignal(0)
	}
	return a.editHistoryRev
}

func (a *app) editHistoryTouch() {
	sig := a.editHistoryRevision()
	sig.Set(sig.Peek() + 1)
}

func (a *app) openEditHistory() {
	a.editHistoryView = ""
	a.editHistoryVer = ""
	a.editHistoryText = ""
	if col := a.currentCollection(); col != nil && col.Dir != "" {
		_, _ = cleanupEditHistory(col)
	}
	items := listEditHistory(a.currentCollection())
	if a.editHistoryKey == "" || !editHistoryHasKey(items, a.editHistoryKey) {
		if len(items) > 0 {
			a.editHistoryKey = items[0].Key
		} else {
			a.editHistoryKey = ""
		}
	}
	a.editHistoryTouch()
	a.editHistoryOpen.Set(true)
}

// openEditHistoryFor 打开编辑记录弹窗并直接选中 rel 对应的文件，供请求/文档
// 详情上的历史按钮使用；找不到记录时退回列表第一项。
func (a *app) openEditHistoryFor(rel string) {
	a.editHistoryKey = ""
	if col := a.currentCollection(); col != nil && col.Dir != "" {
		for _, it := range listEditHistory(col) {
			if it.Rel == rel {
				a.editHistoryKey = it.Key
				break
			}
		}
	}
	a.openEditHistory()
}

func editHistoryHasKey(items []editHistoryItem, key string) bool {
	for _, it := range items {
		if it.Key == key {
			return true
		}
	}
	return false
}

func editHistoryFind(items []editHistoryItem, key string) (editHistoryItem, bool) {
	for _, it := range items {
		if it.Key == key {
			return it, true
		}
	}
	return editHistoryItem{}, false
}

func (a *app) selectEditHistoryKey(key string) {
	a.editHistoryKey = key
	a.editHistoryVer = ""
	a.editHistoryText = ""
	a.editHistoryView = ""
	a.editHistoryTouch()
}

func (a *app) openEditHistoryDetail(col *collection, key, ver string) {
	b, err := readEditHistorySnapshot(col, key, ver)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.editHistoryKey = key
	a.editHistoryVer = ver
	a.editHistoryText = string(b)
	a.editHistoryView = "detail"
	a.editHistoryTouch()
}

func (a *app) copyEditHistoryContent() {
	ui.Current().Clipboard().SetText(a.editHistoryText)
	a.setStatus(T("已复制版本内容，可以粘贴到请求里"), false)
}

func (a *app) askRestoreEditHistory(col *collection, key, ver string) {
	items := listEditHistory(col)
	it, ok := editHistoryFind(items, key)
	if !ok {
		a.setStatus(T("版本不存在"), true)
		return
	}
	var dirtyTab *tab
	for _, t := range a.tabs {
		if t == nil || !t.Dirty {
			continue
		}
		if (t.Req != nil && t.Req.ID == it.Rel) || (t.Doc != nil && t.Doc.Path == it.Rel) {
			dirtyTab = t
			break
		}
	}
	run := func() {
		if err := a.doRestoreEditHistory(col, it, ver); err != nil {
			a.setStatus(err.Error(), true)
		}
	}
	if dirtyTab != nil {
		a.confirmTitle = T("恢复旧版本")
		a.confirmText = T("「") + it.Name + T("」有未保存的修改，恢复会覆盖磁盘文件并放弃这些草稿。继续吗？")
		a.confirmOK = T("恢复")
		a.confirmRun = run
		a.confirmOpen.Set(true)
		return
	}
	run()
}

func (a *app) doRestoreEditHistory(col *collection, it editHistoryItem, ver string) error {
	if err := restoreEditRevision(col, it.Key, ver); err != nil {
		return err
	}
	// 写盘后刷新内存树，并把打开着的同一文件标签换成磁盘上的新内容。
	a.reloadCollection(col)
	for _, t := range a.tabs {
		if t == nil {
			continue
		}
		if t.Req != nil && t.Req.ID == it.Rel {
			if r := findRequest(a.currentCollection(), it.Rel); r != nil {
				t.Req = r.Clone()
				t.syncTabForms()
				t.setDirty(false)
			}
		} else if t.Doc != nil && t.Doc.Path == it.Rel {
			for _, d := range allDocs(a.currentCollection()) {
				if d.Path == it.Rel {
					t.Doc.Content = d.Content
					if t.Md != nil {
						t.Md.reload(d.Content)
					}
					t.setDirty(false)
					break
				}
			}
		}
	}
	a.editHistoryVer = ""
	a.editHistoryText = ""
	a.editHistoryView = ""
	a.editHistoryTouch()
	a.bumpWorkspace()
	a.setStatus(T("已恢复「")+it.Name+T("」的旧版本"), false)
	return nil
}

func (a *app) askDeleteEditHistoryVersion(col *collection, key, ver string) {
	items := listEditHistory(col)
	it, ok := editHistoryFind(items, key)
	if !ok {
		return
	}
	var found *editHistoryVersion
	for i := range it.Versions {
		if it.Versions[i].ID == ver {
			found = &it.Versions[i]
			break
		}
	}
	if found == nil {
		return
	}
	a.confirmTitle = T("删除这个版本")
	a.confirmText = fmt.Sprintf(T("将删除「%s」在 %s 的编辑记录，无法恢复；集合里的真实文件不受影响。"),
		it.Name, found.At.Format("2006-01-02 15:04:05"))
	a.confirmOK = T("删除")
	a.confirmRun = func() {
		if err := deleteEditRevisions(col, key, []string{ver}); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		if a.editHistoryVer == ver {
			a.editHistoryVer = ""
			a.editHistoryText = ""
			a.editHistoryView = ""
		}
		a.editHistoryTouch()
		a.setStatus(T("已删除该版本"), false)
	}
	a.confirmOpen.Set(true)
}

func (a *app) askCleanupEditHistoryItem(col *collection, key string) {
	items := listEditHistory(col)
	it, ok := editHistoryFind(items, key)
	if !ok || len(it.Versions) < 2 {
		return
	}
	ids := make([]string, 0, len(it.Versions)-1)
	for _, v := range it.Versions[1:] {
		ids = append(ids, v.ID)
	}
	a.confirmTitle = T("清理旧版本")
	a.confirmText = fmt.Sprintf(T("将删除「%s」的 %d 个旧版本，只保留最新一条；集合里的真实文件不受影响。"), it.Name, len(ids))
	a.confirmOK = T("清理")
	a.confirmRun = func() {
		if err := deleteEditRevisions(col, key, ids); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.editHistoryVer = ""
		a.editHistoryText = ""
		a.editHistoryView = ""
		a.editHistoryTouch()
		a.setStatus(T("已清理旧版本"), false)
	}
	a.confirmOpen.Set(true)
}

func (a *app) askCleanupAllEditHistory(col *collection) {
	items := listEditHistory(col)
	count := 0
	for _, it := range items {
		if len(it.Versions) > 1 {
			count += len(it.Versions) - 1
		}
	}
	if count == 0 {
		a.setStatus(T("没有可清理的旧版本"), false)
		return
	}
	a.confirmTitle = T("清理整个集合的旧记录")
	a.confirmText = fmt.Sprintf(T("将删除 %d 个旧版本，每个文件只保留最新一条；集合里的真实文件不受影响。"), count)
	a.confirmOK = T("清理")
	a.confirmRun = func() {
		for _, it := range items {
			ids := make([]string, 0, len(it.Versions)-1)
			for _, v := range it.Versions[1:] {
				ids = append(ids, v.ID)
			}
			if len(ids) > 0 {
				if err := deleteEditRevisions(col, it.Key, ids); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
			}
		}
		a.editHistoryVer = ""
		a.editHistoryText = ""
		a.editHistoryView = ""
		a.editHistoryTouch()
		a.setStatus(T("已清理旧版本"), false)
	}
	a.confirmOpen.Set(true)
}

func (a *app) askClearEditHistory(col *collection) {
	items := listEditHistory(col)
	count := 0
	for _, it := range items {
		count += len(it.Versions)
	}
	if count == 0 {
		a.setStatus(T("编辑记录已经是空的"), false)
		return
	}
	a.confirmTitle = T("清空编辑记录")
	a.confirmText = fmt.Sprintf(T("将删除「%s」的全部 %d 条编辑记录，包含清理设置，无法恢复；集合里的真实文件不受影响。"), col.Name, count)
	a.confirmOK = T("清空")
	a.confirmRun = func() {
		if err := clearEditHistory(col); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.editHistoryKey = ""
		a.editHistoryVer = ""
		a.editHistoryText = ""
		a.editHistoryView = ""
		a.editHistoryTouch()
		a.setStatus(T("已清空编辑记录"), false)
	}
	a.confirmOpen.Set(true)
}

func (a *app) setEditHistoryAuto(col *collection, on bool) {
	s := loadEditHistorySettings(col)
	s.Enabled = on
	if err := saveEditHistorySettings(col, s); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.editHistoryTouch()
	if on {
		a.setStatus(T("已开启自动清理"), false)
	} else {
		a.setStatus(T("已关闭自动清理"), false)
	}
}

func (a *app) setEditHistoryDays(col *collection, days int) {
	s := loadEditHistorySettings(col)
	s.Days = days
	if err := saveEditHistorySettings(col, s); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.editHistoryTouch()
	a.setStatus(T("已保存清理设置"), false)
}

func editHistorySizeLabel(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func editHistoryTimeLabel(at time.Time) string {
	return at.Format("2006-01-02 15:04:05")
}

func editHistorySourceLabel(source string) string {
	switch source {
	case "自动保存":
		return T("自动保存")
	case "同步":
		return T("同步")
	case "恢复":
		return T("恢复")
	default:
		return T("保存")
	}
}
