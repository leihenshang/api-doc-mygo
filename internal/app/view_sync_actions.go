package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"
)

// 同步与索引的动作：绑定、测试连接、执行一次同步、重建索引。这些都是被面板
// 按钮和后台任务调用的过程，画界面的代码在 view_sync.go。

// testSyncConnection checks the draft server and token: URL shape, protocol
// compatibility and a lightweight authenticated request. It does not save the
// binding or start any sync.
func (a *app) testSyncConnection() {
	base, err := syncing.ValidateServerURL(a.syncServerDraft)
	if err != nil {
		a.syncTestMsg = T("连接失败：") + err.Error()
		return
	}
	token := strings.TrimSpace(a.syncTokenDraft)
	if token == "" {
		a.syncTestMsg = T("请填写访问令牌")
		return
	}
	key := base + "|" + token
	a.syncTestBusy = true
	a.syncTestMsg = ""
	deviceID, deviceName := a.deviceID(), a.deviceName()
	do := func() {
		var msg string
		cl, cerr := syncing.NewClient(base, token, deviceID, deviceName)
		if cerr != nil {
			msg = T("连接失败：") + cerr.Error()
		} else if meta, merr := cl.Meta(); merr != nil {
			msg = T("连接失败：") + merr.Error()
		} else if perr := syncing.CheckProtocol(meta); perr != nil {
			msg = T("连接失败：") + perr.Error()
		} else if projects, perr := cl.Projects(); perr != nil {
			msg = T("连接失败：") + perr.Error()
		} else {
			msg = fmt.Sprintf(T("连接成功：协议 %d，可读取 %d 个项目"), meta.SyncProto, len(projects))
		}
		apply := func() {
			if a.syncServerDraft+"|"+strings.TrimSpace(a.syncTokenDraft) != key {
				return
			}
			a.syncTestBusy = false
			a.syncTestMsg = msg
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

// bindSync validates the form, seals the token and stores the binding. The
// first pull runs immediately: a binding without data is not useful, and it
// surfaces a wrong URL or token while the user is still looking at the form.
func (a *app) bindSync(col *collection) {
	base, err := syncing.ValidateServerURL(a.syncServerDraft)
	if err != nil {
		a.syncBindMsg = err.Error()
		a.setStatus(err.Error(), true)
		return
	}
	token := strings.TrimSpace(a.syncTokenDraft)
	if token == "" {
		a.syncBindMsg = T("请填写访问令牌")
		a.setStatus(T("请填写访问令牌"), true)
		return
	}
	projectID, err := strconv.ParseUint(strings.TrimSpace(a.syncProjectDraft), 10, 64)
	if err != nil || projectID == 0 {
		a.syncBindMsg = T("项目 ID 必须是正整数")
		a.setStatus(T("项目 ID 必须是正整数"), true)
		return
	}
	sealed, err := syncing.SealPAT(token, "")
	if err != nil {
		a.syncBindMsg = T("令牌加密失败：") + err.Error()
		a.setStatus(a.syncBindMsg, true)
		return
	}
	b := syncBinding{
		Linked: true, ServerURL: base, ProjectID: projectID, Mode: syncModeManual,
		TokenEnc: sealed, DeviceID: a.deviceID(), BoundAt: time.Now(),
		Pushed: map[string]string{}, Revs: map[string]int64{},
	}
	// A rebind to a different project must not reuse the old cursor.
	if col.Binding.ProjectID != projectID || col.Binding.ServerURL != base {
		b.Cursor = 0
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.syncBindMsg = T("保存绑定失败：") + err.Error()
		a.setStatus(a.syncBindMsg, true)
		return
	}
	a.prefs.SyncServer, a.prefs.SyncProject = base, projectID
	a.saveSettings()
	a.setSyncTokenDraft("")
	a.syncBindMsg = ""
	a.setStatus(T("已绑定项目 ")+strconv.FormatUint(projectID, 10), false)
	a.startSync(col, true, true)
}

// startSync runs one collection's sync in the background when there is a
// window, inline in tests (no window). Different collections run concurrently;
// only the same collection is refused while its own run is still in flight,
// and each sync holds that collection's directory lock.
func (a *app) startSync(col *collection, pull, push bool) {
	if col == nil || !col.Binding.IsBound() {
		a.setStatus(T("请先绑定同步项目"), true)
		return
	}
	if a.syncIsRunning(col) {
		a.setStatus(T("这个集合已有同步在进行"), true)
		return
	}
	a.setSyncRunning(col, true)
	// The sidebar's spinner and the run buttons follow the running state.
	a.syncUIBump()
	run := func() {
		// Hashing every request and rebuilding the sqlite index is work for the
		// sync queue, not the main thread: the click used to stall the window
		// on a large collection before anything was even sent. Headless runs
		// still execute it inline, so the index is there when startSync returns.
		a.refreshIndex(col)
		rep := a.runSync(col, pull, push)
		done := func() {
			a.setSyncRunning(col, false)
			// Runs on the window's thread: this is where the sidebar learns the
			// run is over, with its report and its conflicts.
			a.syncUIBump()
			if pull && !rep.pullFailed {
				a.setSyncRemoteUpdate(col, false)
			}
			// Apply the synced content to tabs that are already open for this
			// collection; a dirty tab keeps its local edit and gets a prompt.
			a.refreshAfterSync(col)
			if rep.hasErrors() {
				a.setStatus(T("同步有问题：")+rep.summary(), true)
			}
		}
		if a.win != nil {
			a.win.Update(done)
		} else {
			done()
		}
	}
	if a.win != nil {
		// The HTTP calls are not UI work; only the state change is marshalled
		// back to the main thread. A dedicated queue keeps one collection's
		// sync from queueing behind unrelated send/import jobs.
		q := a.syncJobs
		if q == nil {
			q = a.jobs
		}
		q.Go(run)
		return
	}
	run()
}

// refreshIndex rebuilds the uid → path index from the current tree. The index
// is a cache: rebuilding it is always safe and is what the panel's button does.
func (a *app) refreshIndex(col *collection) {
	if col == nil || col.Dir == "" {
		return
	}
	idx, err := a.indexFor(col)
	if err != nil {
		return
	}
	entries := make([]syncIndexEntry, 0, 64)
	for _, r := range allRequests(col) {
		entries = append(entries, syncIndexEntry{
			UID: r.UID, Path: r.ID, Kind: "api", Hash: syncRequestHash(r),
			Name: r.Name, Method: r.Method, URL: r.URL,
		})
	}
	for _, d := range allDocs(col) {
		entries = append(entries, syncIndexEntry{UID: d.ID, Path: d.Path, Kind: "doc", Name: d.Name})
	}
	var walk func([]*folder)
	walk = func(folders []*folder) {
		for _, f := range folders {
			entries = append(entries, syncIndexEntry{UID: f.UID, Path: f.Path, Kind: "group", Name: f.Name})
			walk(f.Children)
		}
	}
	walk(col.Folders)
	_, _ = idx.Rebuild(entries)
}

// rebuildIndex is the user-facing action behind the panel button.
func (a *app) rebuildIndex(col *collection) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	start := time.Now()
	a.refreshIndex(col)
	idx, err := a.indexFor(col)
	if err != nil {
		a.setStatus(T("重建索引失败：")+err.Error(), true)
		return
	}
	n, _ := idx.Count()
	a.setStatus(fmt.Sprintf(T("已重建索引：%d 条（%d ms）"), n, time.Since(start).Milliseconds()), false)
}
