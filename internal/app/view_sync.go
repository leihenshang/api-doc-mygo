package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// syncDialog is the sync surface: binding form, run buttons, report card, log
// and the secret passphrase. It is the only place that starts a run, so the
// auto/manual/mirror rules live here and in runSync, not spread over the app.
func (a *app) syncDialog(c *ui.Context) {
	if !a.syncOpen {
		return
	}
	a.initSyncForm()
	appModalAt(c, &a.syncOpen, appDialogMedium, func() {
		t := c.Theme()
		col := a.currentCollection()
		ui.Text(c, T("同步")).Bold().FontSize(16)
		ui.Text(c, T("绑定一个服务端项目后，集合目录即成为该项目的本地副本；绑定信息写在该目录的 .sync.json。")).FontSize(11).TextColor(t.TextMuted)
		// The footer is drawn even when the body has nothing to show: the panel
		// used to return early on a collection without a directory, and the user
		// was left with no button to close it.
		closeRow := func() {
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if controlButton(c, T("关闭"), T("关闭同步面板")).Clicked() {
					a.syncOpen = false
				}
			})
		}
		if col == nil {
			ui.Text(c, T("未打开集合。")).TextColor(t.TextMuted)
			closeRow()
			return
		}
		ui.Textf(c, T("当前集合：%s"), col.Name).FontSize(12)
		if col.Dir == "" {
			ui.Text(c, T("内置示例集合没有目录，无法同步。")).FontSize(11).TextColor(t.Warning)
			closeRow()
			return
		}

		b := col.Binding
		if b.IsBound() {
			a.syncSourcePicker(c, col, b)
			a.syncBoundPanel(c, col, b)
			if a.syncAdding {
				a.syncBindForm(c, col)
			}
		} else {
			a.syncBindForm(c, col)
		}
		a.syncPassphraseForm(c)
		a.syncReportCard(c)
		a.syncLogView(c)

		closeRow()
	})
}

// initSyncForm fills the binding form from settings and the saved binding, so
// reopening the panel shows the last values instead of blanks.
func (a *app) initSyncForm() {
	if a.syncModeDraft == "" {
		a.syncModeDraft = syncModeName(syncModeAuto)
	}
	// While adding a source the form belongs to the user: filling it from the
	// active binding would overwrite the server or project mid-typing.
	if a.syncAdding {
		return
	}
	if col := a.currentCollection(); col != nil && col.Binding.IsBound() {
		b := col.Binding
		a.syncServerDraft = b.ServerURL
		a.syncProjectDraft = strconv.FormatUint(b.ProjectID, 10)
		a.syncModeDraft = syncModeName(b.Mode)
		return
	}
	if a.syncServerDraft == "" && a.prefs.SyncServer != "" {
		a.syncServerDraft = a.prefs.SyncServer
		a.syncProjectDraft = strconv.FormatUint(a.prefs.SyncProject, 10)
	}
}

// syncSourceLabel names a source in the picker. The project id is what tells
// two projects on the same server apart, so it stays visible even when the URL
// is long.
func syncSourceLabel(b syncBinding) string {
	url := strings.TrimSuffix(b.ServerURL, "/")
	return fmt.Sprintf("%s · %s %d", url, T("项目"), b.ProjectID)
}

// syncSourcePicker shows the source list when a directory is bound to more than
// one project. With a single source there is nothing to pick, so the row stays
// out of the panel.
func (a *app) syncSourcePicker(c *ui.Context, col *collection, b syncBinding) {
	sources := b.SourceList()
	if len(sources) < 2 {
		return
	}
	t := c.Theme()
	labels := make([]string, len(sources))
	for i, s := range sources {
		labels[i] = syncSourceLabel(s)
	}
	shown := syncSourceLabel(b)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Select(c, &shown, labels).Height(appControlHeight).Width(420).Label(T("同步源")).Changed() {
			for _, s := range sources {
				if syncSourceLabel(s) == shown {
					if err := a.switchSyncSource(col, s.ID); err != nil {
						a.setStatus(err.Error(), true)
					} else {
						a.setStatus(Tf("已切换同步源：%s", shown), false)
					}
					break
				}
			}
		}
		if controlButton(c, T("添加同步源"), T("添加同步源")).Clicked() {
			a.syncAdding = true
			a.syncTokenDraft = ""
			a.syncBindMsg = ""
		}
		if controlButton(c, T("移除该源"), T("移除该同步源")).Clicked() {
			label := syncSourceLabel(b)
			a.confirmTitle = T("移除同步源")
			a.confirmText = Tf("只从 %s 的 .sync.json 里移除「%s」，不会删除本地文件，也不会动服务端数据。", col.Name, label)
			a.confirmOK = T("移除")
			a.confirmRun = func() {
				if err := a.removeSyncSource(col, b.ID); err != nil {
					a.setStatus(T("移除同步源失败：")+err.Error(), true)
					return
				}
				a.setStatus(T("已移除同步源"), false)
			}
			a.confirmOpen = true
		}
		ui.Spacer(c).Grow(1)
		ui.Textf(c, T("共 %d 个同步源"), len(sources)).FontSize(11).TextColor(t.TextMuted)
	})
}

// syncBoundPanel is the state after binding: what is bound, run buttons and
// the unbind action. Pull-only is explicit so a mirror user is never surprised
// by a push.
func (a *app) syncBoundPanel(c *ui.Context, col *collection, b syncBinding) {
	t := c.Theme()
	ui.Row(c).Gap(16).PaddingY(4).Children(func() {
		ui.Text(c, T("已绑定")).FontSize(12).Bold().TextColor(t.Success)
		ui.Textf(c, T("项目 %d · %s"), b.ProjectID, b.ModeLabel()).FontSize(12)
		ui.Text(c, b.ServerURL).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(b.ServerURL)
	})
	ui.Textf(c, T("游标 %d · 上次同步 %s"), b.Cursor, formatSyncTime(b.LastSync)).FontSize(11).TextColor(t.TextMuted)
	switch {
	case b.TokenEnc == "":
		ui.Text(c, T("访问令牌未保存，请重新绑定。")).FontSize(11).TextColor(t.Warning)
	case tokenLocked(b):
		ui.Text(c, T("令牌已锁定：本机密钥与绑定不匹配（多半是从别的机器拷来的集合），请重新填写令牌。")).FontSize(11).TextColor(t.Warning)
	default:
		ui.Text(c, T("令牌已加密保存在 .sync.json（pat:v1:），界面不回显。")).FontSize(11).TextColor(t.TextMuted)
	}
	paused := !a.syncRootEnabled(col)
	if paused {
		ui.Text(c, T("这个集合的同步已暂停（在底栏「同步」总览里重新开启后才能执行）。")).
			FontSize(11).TextColor(t.Warning)
	}
	ui.Row(c).Gap(8).Children(func() {
		if a.syncBusy {
			ui.Spinner(c)
			ui.Text(c, T("同步中…")).FontSize(11).TextColor(t.TextMuted)
		}
		if controlPrimaryButton(c, T("同步"), T("立即同步")).Disabled(a.syncBusy || paused).Clicked() {
			a.startSync(col, true, b.Mode != syncModeMirror)
		}
		if controlButton(c, T("仅拉取"), T("仅拉取")).Disabled(a.syncBusy || paused).Clicked() {
			a.startSync(col, true, false)
		}
		if b.Mode != syncModeMirror && controlButton(c, T("仅推送"), T("仅推送")).Disabled(a.syncBusy || paused).Clicked() {
			a.startSync(col, false, true)
		}
		if controlButton(c, T("重建索引"), T("重建索引")).Clicked() {
			a.rebuildIndex(col)
		}
		if controlButton(c, T("解绑…"), T("解除同步绑定")).Clicked() {
			a.confirmTitle = T("解除同步绑定")
			a.confirmText = T("只删除本目录的 .sync.json，不会删除本地文件，也不会动服务端数据。")
			a.confirmOK = T("解绑")
			a.confirmRun = func() {
				if err := clearSyncBinding(col.Dir); err != nil {
					a.setStatus(T("解绑失败：")+err.Error(), true)
					return
				}
				col.Binding = syncBinding{}
				a.setStatus(T("已解除同步绑定"), false)
			}
			a.confirmOpen = true
		}
	})
}

// syncBindForm collects the server, PAT, project and mode. The PAT is sealed
// with the local key before it touches disk; the form field itself is cleared
// on success so the token is not left on screen.
func (a *app) syncBindForm(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Text(c, T("绑定项目")).Bold().FontSize(12)
	singleLineInput(c, &a.syncServerDraft).Placeholder("https://api-doc.example.com").Width(420).Label(T("同步服务器"))
	singleLineInput(c, &a.syncTokenDraft).Password().Placeholder(T("PAT 或个人访问令牌")).Width(420).Label(T("同步令牌"))
	singleLineInput(c, &a.syncProjectDraft).Placeholder(T("项目 ID")).Width(200).Label(T("同步项目"))
	ui.Select(c, &a.syncModeDraft, syncModeLabels()).Height(appControlHeight).Width(240).Label(T("同步模式"))
	ui.Text(c, T("mirror 只拉不推；auto 双向；manual 自动推、手动拉。")).FontSize(10.5).TextColor(t.TextMuted)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if controlPrimaryButton(c, T("绑定"), T("绑定同步")).Clicked() {
			a.bindSync(col)
		}
		if a.syncBindMsg != "" {
			ui.Text(c, a.syncBindMsg).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

// syncPassphraseForm sets the passphrase used to encrypt secret variable
// values in transit. Without it, secret values are not pushed at all.
func (a *app) syncPassphraseForm(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("敏感值口令")).Bold().FontSize(12)
	path, _ := syncing.PassphrasePath()
	_, saved, _ := syncing.LoadPassphrase(path)
	status := T("未设置：secret 变量不会推送")
	if saved {
		status = T("已设置（") + path + "，0600）"
	}
	ui.Text(c, status).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Tooltip(path)
	singleLineInput(c, &a.syncPassphrase).Password().Placeholder(T("同步口令（至少 8 位）")).Width(300).Label(T("同步口令"))
	ui.Row(c).Gap(8).Children(func() {
		if controlButton(c, T("保存口令"), T("保存同步口令")).Clicked() {
			if len(strings.TrimSpace(a.syncPassphrase)) < 8 {
				a.setStatus(T("同步口令至少 8 位"), true)
				return
			}
			if err := syncing.SavePassphrase(path, a.syncPassphrase); err != nil {
				a.setStatus(T("保存口令失败：")+err.Error(), true)
				return
			}
			a.setStatus(T("同步口令已保存（0600）"), false)
		}
		if controlButton(c, T("清除口令"), T("清除同步口令")).Disabled(!saved).Clicked() {
			if err := syncing.ClearPassphrase(path); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			a.syncPassphrase = ""
			a.setStatus(T("已清除同步口令"), false)
		}
	})
}

// syncReportCard shows the last run's counts and errors.
func (a *app) syncReportCard(c *ui.Context) {
	rep := a.lastSyncReport
	if rep == nil {
		return
	}
	t := c.Theme()
	ui.Text(c, T("上次同步")).Bold().FontSize(12)
	color := t.TextMuted
	if rep.hasErrors() {
		color = t.Danger
	}
	ui.Textf(c, T("%s · 用时 %d ms"), rep.summary(), rep.Duration.Milliseconds()).FontSize(11).TextColor(color)
	for _, e := range rep.Errors {
		ui.Text(c, "· "+e).FontSize(10.5).TextColor(t.Danger).SingleLine().Tooltip(e)
	}
}

// syncLogView lists recent runs, newest first.
func (a *app) syncLogView(c *ui.Context) {
	if len(a.syncLog) == 0 {
		return
	}
	t := c.Theme()
	ui.Text(c, T("同步日志")).Bold().FontSize(12)
	ui.Scroll(c).MaxHeight(120).Border(1, t.Border).Padding(6).Children(func() {
		for _, line := range a.syncLog {
			ui.Text(c, line).Font("monospace").FontSize(10.5).SingleLine().TextColor(t.TextMuted).Selectable()
		}
	})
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
	mode := syncModeFromName(a.syncModeDraft)
	b := syncBinding{
		Linked: true, ServerURL: base, ProjectID: projectID, Mode: mode,
		TokenEnc: sealed, DeviceID: a.deviceID(), BoundAt: time.Now(),
		Pushed: map[string]string{}, Revs: map[string]int64{},
	}
	// A rebind to a different project must not reuse the old cursor.
	if col.Binding.ProjectID != projectID || col.Binding.ServerURL != base {
		b.Cursor = 0
	}
	adding := a.syncAdding
	if adding {
		if err := a.addSyncSource(col, b); err != nil {
			a.syncBindMsg = T("保存绑定失败：") + err.Error()
			a.setStatus(a.syncBindMsg, true)
			return
		}
	} else if err := a.setSyncBinding(col, b); err != nil {
		a.syncBindMsg = T("保存绑定失败：") + err.Error()
		a.setStatus(a.syncBindMsg, true)
		return
	}
	a.syncAdding = false
	a.prefs.SyncServer, a.prefs.SyncProject = base, projectID
	a.saveSettings()
	a.syncTokenDraft = ""
	a.syncBindMsg = ""
	if adding {
		a.setStatus(Tf("已添加同步源：项目 %d", projectID), false)
	} else {
		a.setStatus(T("已绑定项目 ")+strconv.FormatUint(projectID, 10), false)
	}
	a.startSync(col, true, mode != syncModeMirror)
}

// startSync runs one sync in the background when there is a window, inline in
// tests (no window). syncBusy keeps two runs from interleaving cursors.
func (a *app) startSync(col *collection, pull, push bool) {
	if a.syncBusy {
		a.setStatus(T("已有同步在进行"), true)
		return
	}
	if col == nil || !col.Binding.IsBound() {
		a.setStatus(T("请先绑定同步项目"), true)
		return
	}
	a.syncBusy = true
	a.refreshIndex(col)
	run := func() {
		rep := a.runSync(col, pull, push)
		done := func() {
			a.syncBusy = false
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
		// back to the main thread.
		a.jobs.Go(run)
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

func formatSyncTime(t time.Time) string {
	if t.IsZero() {
		return T("从未")
	}
	return t.Format("2006-01-02 15:04:05")
}

// syncPanel is the bottom-bar overview: every open collection with just its
// sync switch and binding state. Detailed settings (server, project, mode,
// passphrase, run buttons) live in the collection's own 同步设置 dialog.
func (a *app) syncPanel(c *ui.Context) {
	if !a.syncPanelOpen {
		return
	}
	appModal(c, &a.syncPanelOpen, func() {
		t := c.Theme()
		ui.Text(c, T("同步总览")).Bold().FontSize(16)
		ui.Text(c, T("这里只管每个集合是否参与同步；服务器、项目、模式与令牌在集合概览的「同步设置」里。")).FontSize(11).TextColor(t.TextMuted)

		if len(a.collections) == 0 {
			ui.Text(c, T("还没有打开的集合。")).FontSize(12).TextColor(t.TextMuted)
		} else {
			on, off := a.syncRootsByState()
			a.syncPanelGroup(c, t, T("已启用"), on)
			a.syncPanelGroup(c, t, T("未启用"), off)
		}

		bound := 0
		for _, col := range a.collections {
			if a.syncRootEnabled(col) && col.Binding.IsBound() {
				bound++
			}
		}
		ui.Text(c, fmt.Sprintf(T("参与同步 %d 个集合 · 其中已绑定 %d 个"), len(a.collections)-len(mustOff(a)), bound)).
			FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("关闭"), T("关闭同步总览")).Clicked() {
				a.syncPanelOpen = false
			}
		})
	})
}

// mustOff returns the disabled collections; a tiny helper so the summary line
// can be written in one expression.
func mustOff(a *app) []*collection {
	off, _ := a.syncRootsByState()
	return off
}

func (a *app) syncPanelGroup(c *ui.Context, t *ui.Theme, title string, cols []*collection) {
	if len(cols) == 0 {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Text(c, title).Bold().FontSize(12)
		ui.Textf(c, "%d", len(cols)).FontSize(11).TextColor(t.TextMuted)
	})
	ui.Column(c).Border(1, t.Border).Radius(appControlRadius).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row(c).Height(32).FillWidth().Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if i < len(cols)-1 {
				row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			if row.Hovered() {
				row.Background(t.Surface)
			}
			row.Children(func() {
				on := a.syncRootEnabled(col)
				if ui.Checkbox(c, &on, "").Label(T("同步启用 ") + a.mockPanelLabel(col)).Changed() {
					a.syncRoots[mockRootKey(col)] = on
				}
				ui.Text(c, a.mockPanelLabel(col)).Grow(1).MinWidth(0).FontSize(12).SingleLine().Tooltip(col.Dir)
				state := T("未绑定")
				color := t.TextMuted
				if col.Binding.IsBound() {
					state = fmt.Sprintf(T("项目 %d · %s"), col.Binding.ProjectID, formatSyncTimeShort(col.Binding.LastSync))
					color = t.Text
				}
				if col.Dir == "" {
					state = T("内置示例，无目录")
				}
				ui.Text(c, state).FontSize(11).TextColor(color).Shrink(0).SingleLine()
			})
		}
	})
}

// formatSyncTimeShort keeps the overview row narrow: full timestamps belong to
// the collection's own settings dialog.
func formatSyncTimeShort(d time.Time) string {
	if d.IsZero() {
		return T("还没同步过")
	}
	return d.Format("01-02 15:04")
}
