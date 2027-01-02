package app

// 压力测试的本地历史：路径按通道的配置目录拼出，读写交给 internal/loadtest。
// 历史只在这台电脑上：不进集合、不同步、不接入 MCP，也和请求历史
//（history.jsonl）完全分开。

import (
	"errors"
	"path/filepath"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/loadtest"
)

// loadtestHistoryPath is <配置目录>/<应用目录>/loadtest-history.jsonl, next to
// settings.json and history.jsonl and apart from both.
func loadtestHistoryPath() string {
	p, _ := loadtestHistoryFilePath()
	return p
}

// loadtestHistoryFilePath refuses to guess when the config directory cannot be
// resolved, so no history operation ever falls back to a relative path in the
// working directory.
func loadtestHistoryFilePath() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", errors.New(T("无法确定配置目录"))
	}
	return filepath.Join(dir, channel.AppDir(), "loadtest-history.jsonl"), nil
}

func appendLoadtestHistory(rec loadtest.Record) error {
	path, err := loadtestHistoryFilePath()
	if err != nil {
		return err
	}
	return loadtest.AppendHistory(path, rec)
}

// loadtestLoadHistory reads the file once when the dialog opens; the memory
// list is the truth from then on. The file stores oldest first, the list shows
// the newest record on top.
func (a *app) loadtestLoadHistory() {
	lt := a.lt
	lt.hist = nil
	lt.histLoadErr = ""
	lt.histMsg = ""
	lt.showDetail = false
	lt.selID = ""
	path, err := loadtestHistoryFilePath()
	if err != nil {
		lt.histLoadErr = err.Error()
		return
	}
	recs, err := loadtest.LoadHistory(path)
	if err != nil {
		lt.histLoadErr = err.Error()
		return
	}
	for i := len(recs) - 1; i >= 0; i-- {
		lt.hist = append(lt.hist, recs[i])
	}
}

// loadtestSelected returns the record the detail pane shows.
func (a *app) loadtestSelected() (loadtest.Record, bool) {
	for _, rec := range a.lt.hist {
		if rec.ID == a.lt.selID {
			return rec, true
		}
	}
	return loadtest.Record{}, false
}

func (a *app) loadtestOpenDetail(id string) {
	a.lt.selID = id
	a.lt.showDetail = true
	a.lt.histExport = loadtestNote{}
	a.lt.bump()
}

func (a *app) loadtestBackToList() {
	a.lt.showDetail = false
	a.lt.histExport = loadtestNote{}
	a.lt.bump()
}

// loadtestAskDelete asks before deleting one record. Deleting history never
// touches the current result: it is kept apart from the list.
func (a *app) loadtestAskDelete(id string) {
	a.confirmTitle = T("删除测试记录")
	a.confirmText = T("删除后不能恢复；不会影响「本次测试」里还在的结果。")
	a.confirmOK = T("删除")
	a.confirmRun = func() { a.loadtestDelete(id) }
	a.confirmOpen.Set(true)
}

func (a *app) loadtestAskClear() {
	a.confirmTitle = T("清空测试历史")
	a.confirmText = T("将删除全部测试记录，不能恢复。")
	a.confirmOK = T("清空")
	a.confirmRun = a.loadtestClear
	a.confirmOpen.Set(true)
}

// loadtestDelete removes one record from the file and then from the list, so a
// failed write leaves both as they were.
func (a *app) loadtestDelete(id string) {
	lt := a.lt
	path, err := loadtestHistoryFilePath()
	if err == nil {
		err = loadtest.DeleteHistory(path, id)
	}
	if err != nil {
		lt.histMsg = T("删除测试记录失败：") + err.Error()
		lt.bump()
		return
	}
	kept := make([]loadtest.Record, 0, len(lt.hist))
	for _, rec := range lt.hist {
		if rec.ID != id {
			kept = append(kept, rec)
		}
	}
	lt.hist = kept
	lt.histMsg = ""
	if lt.selID == id {
		lt.selID = ""
		lt.showDetail = false
		lt.histExport = loadtestNote{}
	}
	lt.bump()
}

func (a *app) loadtestClear() {
	lt := a.lt
	path, err := loadtestHistoryFilePath()
	if err == nil {
		err = loadtest.ClearHistory(path)
	}
	if err != nil {
		lt.histMsg = T("清空测试历史失败：") + err.Error()
		lt.bump()
		return
	}
	lt.hist = nil
	lt.histMsg = ""
	lt.selID = ""
	lt.showDetail = false
	lt.histExport = loadtestNote{}
	lt.bump()
}
