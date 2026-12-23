package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/redact"
	"api-doc-mygo/internal/syncing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// syncDialog is the sync surface: binding form, run buttons, report card, log
// and the secret passphrase. It is the only place that starts a run, so the
// manual sync rules live here and in runSync, not spread over the app.
func (a *app) syncDialog() {
	c := ui.Current()
	appModalAtClose(a.syncOpen, appDialogMedium, T("同步"), func() {
		a.syncTargetDir = ""
	}, func() {
		t := ui.Untrack(c.Theme)
		// The panel is rebuilt when the sync state moves: a binding saved, a run
		// starting or ending, a conflict row opened or closed.
		ui.DynamicOn(a.syncRevSignal().Get, func(int) {
			a.syncDialogBody(c, t)
		})
	})
}

func (a *app) syncDialogBody(c *ui.Context, t *ui.Theme) {
	{
		col := a.syncDialogCollection()
		if col == nil {
			ui.Text(T("未打开集合。")).Style(s.TextColor(s.Palette.TextMuted))
		}
		a.initSyncFormFor(col)
		ui.Text(T("绑定一个服务端项目后，集合目录即成为该项目的本地副本；绑定信息写在该目录的 .sync.json。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// The footer is drawn even when the body has nothing to show: the panel
		// used to return early on a collection without a directory, and the user
		// was left with no button to close it.
		closeRow := func() {
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				controlButton(T("关闭"), T("关闭同步面板")).OnClick(func() {
					a.syncOpen.Set(false)
					a.syncTargetDir = ""
				})
			})
		}
		if col == nil {
			closeRow()
			return
		}
		ui.Textf(T("当前集合：%s"), col.Name).Style(s.FontSize(12))
		if col.Dir == "" {
			ui.Text(T("内置示例集合没有目录，无法同步。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
			closeRow()
			return
		}

		b := col.Binding
		if b.IsBound() {
			a.syncBoundPanel(col, b)
			a.syncPollIntervalRow(col, t)
			a.syncConflictCleanupRow(col, t)
			a.syncDiagnosticsRow(col, t)
		} else {
			a.syncBindForm(col)
		}
		a.syncPassphraseForm()
		a.syncReportCard(col)
		a.syncConflictCard(col)
		a.syncLogView(col)

		closeRow()
	}
}

// syncDialogCollection resolves which collection the sync dialog edits. An
// explicit target (set when opening from the sidebar row) wins; otherwise the
// active one. Resolving by Dir keeps the pointer valid after a reload.
func (a *app) syncDialogCollection() *collection {
	if a.syncTargetDir != "" {
		for _, col := range a.collections {
			if col != nil && col.Dir == a.syncTargetDir {
				return col
			}
		}
	}
	return a.currentCollection()
}

// openSyncDialog opens the dialog for a specific collection. dir == "" falls
// back to the active collection.
func (a *app) openSyncDialog(dir string) {
	a.syncTargetDir = dir
	a.syncOpen.Set(true)
}

// initSyncFormFor fills the binding form from settings and the saved binding,
// so reopening the panel shows the last values instead of blanks.
func (a *app) initSyncFormFor(col *collection) {
	if col != nil && col.Binding.IsBound() {
		b := col.Binding
		a.setSyncServerDraft(b.ServerURL)
		a.setSyncProjectDraft(strconv.FormatUint(b.ProjectID, 10))
		return
	}
	if a.syncServerDraft == "" && a.prefs.SyncServer != "" {
		a.setSyncServerDraft(a.prefs.SyncServer)
		a.setSyncProjectDraft(strconv.FormatUint(a.prefs.SyncProject, 10))
	}
}

// syncBoundPanel is the state after binding: what is bound, run buttons and
// the unbind action. Pull-only is explicit so a mirror user is never surprised
// by a push.
func (a *app) syncBoundPanel(col *collection, b syncBinding) {
	ui.Row().Style(s.Gap(16), s.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(T("已绑定")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Success))
		ui.Textf(T("项目 %d"), b.ProjectID).Style(s.FontSize(12))
		ui.Text(b.ServerURL).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(b.ServerURL)
	})
	if syncing.UsesPlainHTTP(b.ServerURL) {
		ui.Text(T("当前服务器地址使用 http（明文传输），访问令牌会以明文在网络中传输；非本机服务建议改用 https。")).
			Style(s.FontSize(10.5), s.TextColor(s.Palette.Warning))
	}
	ui.Textf(T("游标 %d · 上次同步 %s"), b.Cursor, formatSyncTime(b.LastSync)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	if a.syncHasRemoteUpdate(col) {
		ui.Text(T("服务器有更新，点「立即同步」或「仅拉取」获取。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	}
	switch {
	case b.TokenEnc == "":
		ui.Text(T("访问令牌未保存，请重新绑定。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	case tokenLocked(b):
		ui.Text(T("令牌已锁定：本机密钥与绑定不匹配（多半是从别的机器拷来的集合），请重新填写令牌。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	default:
		ui.Text(T("令牌已加密保存在 .sync.json（pat:v1:），界面不回显。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	}
	paused := !a.syncRootEnabled(col)
	if paused {
		ui.Text(T("这个集合的同步已暂停（在底栏「同步」总览里重新开启后才能执行）。")).
			Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		running := a.syncIsRunning(col)
		busy := running
		if running {
			ui.Spinner()
			ui.Text(T("同步中…")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		controlPrimaryButton(T("同步"), T("立即同步")).Disabled(busy || paused).OnClick(func() {
			a.startSync(col, true, !b.IsReadOnly())
		})
		controlButton(T("仅拉取"), T("仅拉取")).Disabled(busy || paused).OnClick(func() {
			a.startSync(col, true, false)
		})
		controlButton(T("仅推送"), T("仅推送")).Disabled(busy || paused).OnClick(func() {
			if !b.IsReadOnly() {
				a.pushOnly(col)
			}
		})
		controlButton(T("重建索引"), T("重建索引")).OnClick(func() {
			a.rebuildIndex(col)
		})
		controlButton(T("解绑…"), T("解除同步绑定")).OnClick(func() {
			a.confirmTitle = T("解除同步绑定")
			a.confirmText = T("只删除本目录的 .sync.json，不会删除本地文件，也不会动服务端数据。")
			a.confirmOK = T("解绑")
			a.confirmRun = func() {
				if release, ok := a.lockForAction(col); !ok {
					return
				} else {
					defer release()
				}
				if err := clearSyncBinding(col.Dir); err != nil {
					a.setStatus(T("解绑失败：")+err.Error(), true)
					return
				}
				col.Binding = syncBinding{}
				a.setStatus(T("已解除同步绑定"), false)
			}
			a.confirmOpen.Set(true)
		})
	})
}

// syncBindForm collects the server, PAT, project and mode. The PAT is sealed
// with the local key before it touches disk; the form field itself is cleared
// on success so the token is not left on screen.
//
// The project is picked from the server's project list (fetched once the
// server + token are valid) instead of typing an ID; a free-text fallback is
// kept for servers that do not answer the project list.
// syncServerSignal mirrors a.syncServerDraft: the http warning and the project
// picker follow it, so typing or a direct write to the field both show.
func (a *app) syncServerSignal() *ui.Signal[string] {
	if a.syncServerSig == nil {
		a.syncServerSig = ui.NewSignal(a.syncServerDraft)
	}
	return a.syncServerSig
}

// syncTokenSignal mirrors a.syncTokenDraft for the project list's cache key.
func (a *app) syncTokenSignal() *ui.Signal[string] {
	if a.syncTokenSig == nil {
		a.syncTokenSig = ui.NewSignal(a.syncTokenDraft)
	}
	return a.syncTokenSig
}

// syncProjectSignal mirrors a.syncProjectDraft for the project picker: the
// dropdown chooses by project ID, and picking writes both the field the bind
// button reads and this signal.
func (a *app) syncProjectSignal() *ui.Signal[string] {
	if a.syncProjectSig == nil {
		a.syncProjectSig = ui.NewSignal(a.syncProjectDraft)
	}
	return a.syncProjectSig
}

// setSyncServerDraft writes the server draft in the field and in the signal the
// warning and the project list's fetch follow.
func (a *app) setSyncServerDraft(v string) {
	a.syncServerDraft = v
	a.syncServerSignal().Set(v)
}

// setSyncTokenDraft writes the token draft the same way.
func (a *app) setSyncTokenDraft(v string) {
	a.syncTokenDraft = v
	a.syncTokenSignal().Set(v)
}

// setSyncProjectDraft writes the chosen project id in the field and in the
// signal the picker shows.
func (a *app) setSyncProjectDraft(v string) {
	a.syncProjectDraft = v
	a.syncProjectSignal().Set(v)
}

func (a *app) syncBindForm(col *collection) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Text(T("绑定项目")).Style(s.FontWeight(s.Bold), s.FontSize(12))
	// The drafts are typed into, so the fields themselves are not rebuilt (the
	// caret stays where it is); what depends on them follows their signals.
	server := ui.TextInput(a.syncServerSignal())
	server.Placeholder("https://api-doc.example.com").Label(T("同步服务器")).Style(s.Width(420))
	// The field writes its signal; the watch carries an edit into the draft
	// field (a draft set through the setter matches it and is skipped).
	watchAfterChange(a.syncServerSignal().Get, func() string { return a.syncServerDraft }, a.setSyncServerDraft)
	ui.Show(func() bool {
		// Subscribe to the draft's signal, then read the draft itself: a write
		// that went straight into the field (the app's own older paths, or a
		// test) is picked up by the bridge, and the warning then follows the
		// field as it stands instead of the copy the signal was made with.
		a.syncServerSignal().Get()
		return syncing.UsesPlainHTTP(a.syncServerDraft)
	}, func() {
		ui.Text(T("当前服务器地址使用 http（明文传输），访问令牌会以明文在网络中传输；非本机服务建议改用 https。")).
			Style(s.FontSize(10.5), s.TextColor(s.Palette.Warning))
	})
	token := ui.TextInput(a.syncTokenSignal())
	token.Password(true).Placeholder(T("PAT 或个人访问令牌")).Label(T("同步令牌")).Style(s.Width(420))
	watchAfterChange(a.syncTokenSignal().Get, func() string { return a.syncTokenDraft }, a.setSyncTokenDraft)
	// The picker follows the drafts: its list is fetched for them with
	// ui.NewAsync when both are filled, so the form never starts a fetch from
	// its body.
	a.syncProjectPicker(t)
	ui.Text(T("绑定后定时只检查服务器是否有更新；拉取和推送都在这里点击执行。")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		controlPrimaryButton(T("绑定"), T("绑定同步")).OnClick(func() {
			a.bindSync(col)
		})
		controlButton(T("测试连接"), T("测试同步连接")).Disabled(a.syncTestBusy).OnClick(func() {
			a.testSyncConnection()
		})
		if a.syncTestBusy {
			ui.Spinner()
			ui.Text(T("正在测试连接…")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		if a.syncTestMsg != "" {
			ui.Text(a.syncTestMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(a.syncTestMsg)
		}
		if a.syncBindMsg != "" {
			ui.Text(a.syncBindMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(a.syncBindMsg)
		}
	})
}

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

// syncProjectPicker draws the project row of the binding form. With a valid
// server and a token filled it fetches the server's projects with ui.NewAsync:
// the work runs on a goroutine, a loading row shows until the first answer,
// and a failure shows the error with a retry beside the manual ID field.
// Without them, or with an empty list, the manual ID field stands alone.
func (a *app) syncProjectPicker(t *ui.Theme) {
	label := T("同步项目")
	// key is the drafts as the fetch knows them: "" while there is nothing to
	// ask (an invalid URL or no token), which shows the manual field alone.
	key := func() string {
		base, err := syncing.ValidateServerURL(a.syncServerSignal().Get())
		token := strings.TrimSpace(a.syncTokenSignal().Get())
		if err != nil || token == "" {
			return ""
		}
		return base + "|" + token
	}
	ui.Show(func() bool { return key() == "" }, func() {
		a.syncProjectManualRow(label, nil)
	}, func() {
		// The device identity is read here, on the window's thread, so the
		// fetch on its goroutine touches no app state.
		deviceID, deviceName := a.deviceID(), a.deviceName()
		projects := ui.NewAsync(key, func(_ context.Context, k string) ([]syncing.Project, error) {
			// The syncing client takes no context; a result that lands for a
			// draft the user has since changed is dropped by ui.NewAsync.
			return fetchSyncProjects(k, deviceID, deviceName)
		})
		ui.Errored(func(err error, reset func()) {
			ui.Text(T("读取项目列表失败：")+err.Error()).Style(s.FontSize(11), s.TextColor(t.Warning)).Selectable()
			a.syncProjectManualRow(label, reset)
		}, func() {
			ui.Loading(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(T("正在加载项目列表…")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
			}, func() {
				// Dynamic reads the list: the first answer lands and draws the
				// dropdown (or the manual field, for an empty list), and a
				// later answer for a new key draws the options anew.
				ui.Dynamic(func() {
					list := projects.Get()
					if len(list) == 0 {
						a.syncProjectManualRow(label, func() { ui.Refresh(projects) })
						return
					}
					a.syncProjectSelect(projects, list, label)
				})
			})
		})
	})
}

// syncProjectManualRow is the fallback project field: the ID input and the
// "加载项目列表" button, which asks again when the fetch failed and does
// nothing where there is no server and token to ask.
func (a *app) syncProjectManualRow(label string, retry func()) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		in := ui.TextInput(a.syncProjectSignal())
		in.Placeholder(T("项目 ID")).Style(s.Padding(appControlPadY, appControlPadX), s.FontSize(12)).Label(label).Style(s.Width(200))
		watchAfterChange(a.syncProjectSignal().Get, func() string { return a.syncProjectDraft }, a.setSyncProjectDraft)
		controlButton(T("加载项目列表"), T("加载同步项目列表")).OnClick(func() {
			if retry != nil {
				retry()
			}
		})
	})
}

// syncProjectSelect draws the fetched projects as a dropdown: the signal holds
// the project ID and each option shows as "标题（#ID）", so switching the
// language renames the options without losing the choice.
func (a *app) syncProjectSelect(projects *ui.Async[[]syncing.Project], list []syncing.Project, label string) {
	ids := make([]string, 0, len(list))
	names := make(map[string]string, len(list))
	for _, p := range list {
		id := strconv.FormatUint(p.ID, 10)
		ids = append(ids, id)
		names[id] = fmt.Sprintf("%s（#%d）", p.Title, p.ID)
	}
	// An empty or stale draft shows the first project, as the form always
	// did; it is written to the draft only when the user picks one.
	name := func(id string) string {
		if s, ok := names[id]; ok {
			return s
		}
		if len(ids) > 0 {
			return names[ids[0]]
		}
		return ""
	}
	sig := a.syncProjectSignal()
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.SelectNamed(sig, ids, name).Style(s.Height(appControlHeight), s.Width(420)).Label(label)
		// The picker writes the project's signal; the watch carries a pick into
		// the draft field the bind button reads (a draft set through the setter
		// matches it and is skipped).
		watchAfterChange(sig.Get, func() string { return a.syncProjectDraft }, a.setSyncProjectDraft)
		// Refreshing while a fetch is in flight lets that answer land and then
		// fetches once more, however many times it was asked (coalesced), so
		// a burst of clicks is one more request rather than a canceled one.
		iconbuttonGhost(iconRefresh, T("刷新项目列表"), T("刷新项目列表")).OnClick(func() {
			ui.RefreshCoalesced(projects)
		})
	})
}

// fetchSyncProjects loads the server's projects for a "base|token" key on the
// Async's goroutine. It touches no app state: the device ID and name are read
// on the window's thread and passed in. A key with no server or token asks
// nothing and returns an empty list.
func fetchSyncProjects(key, deviceID, deviceName string) ([]syncing.Project, error) {
	base, token, ok := strings.Cut(key, "|")
	if !ok || base == "" || token == "" {
		return nil, nil
	}
	cl, err := syncing.NewClient(base, token, deviceID, deviceName)
	if err != nil {
		return nil, err
	}
	return cl.Projects()
}

// syncPassphraseForm sets the passphrase used to encrypt secret variable
// values in transit. Without it, secret values are not pushed at all.
func (a *app) syncPassphraseForm() {
	ui.Text(T("敏感值口令")).Style(s.FontWeight(s.Bold), s.FontSize(12))
	path, _ := syncing.PassphrasePath()
	_, saved, _ := syncing.LoadPassphrase(path)
	status := T("未设置：secret 变量不会推送")
	if saved {
		// The status line only names the file: the full path is the user's own
		// home layout, and a window is not where it needs showing.
		status = T("已设置（") + redact.Path(path) + "，0600）"
	}
	ui.Text(status).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	a.ensureForms().input("sync-passphrase", a.syncPassphrase, func(v string) { a.syncPassphrase = v }).
		Password(true).Placeholder(T("同步口令（至少 8 位）")).Style(s.Width(300)).Label(T("同步口令"))
	ui.Row().Style(s.Gap(8)).Children(func() {
		controlButton(T("保存口令"), T("保存同步口令")).OnClick(func() {
			if len(strings.TrimSpace(a.syncPassphrase)) < 8 {
				a.setStatus(T("同步口令至少 8 位"), true)
				return
			}
			if err := syncing.SavePassphrase(path, a.syncPassphrase); err != nil {
				a.setStatus(T("保存口令失败：")+err.Error(), true)
				return
			}
			a.setStatus(T("同步口令已保存（0600）"), false)

		})
		controlButton(T("清除口令"), T("清除同步口令")).Disabled(!saved).OnClick(func() {
			if err := syncing.ClearPassphrase(path); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			a.syncPassphrase = ""
			a.setStatus(T("已清除同步口令"), false)

		})
	})
}

// syncReportCard shows the last run's counts and errors.
func (a *app) syncReportCard(col *collection) {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return
	}

	ui.Text(T("上次同步")).Style(s.FontWeight(s.Bold), s.FontSize(12))
	color := s.Palette.TextMuted
	if rep.hasErrors() {
		color = s.Palette.Danger
	}
	ui.Textf(T("%s · 用时 %d ms"), rep.summary(), rep.Duration.Milliseconds()).Style(s.FontSize(11), s.TextColor(color))
	for _, e := range rep.Errors {
		ui.Text("· "+e).Style(s.FontSize(10.5), s.TextColor(s.Palette.Danger), s.SingleLine(true)).Tooltip(e).Selectable()
	}
}

// syncLogView lists the collection's recent runs, newest first.
func (a *app) syncLogView(col *collection) {
	lines := a.collectionSyncLog(col)
	if len(lines) == 0 {
		return
	}

	ui.Text(T("同步日志")).Style(s.FontWeight(s.Bold), s.FontSize(12))
	ui.ScrollView().Style(s.MaxHeight(120), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(6)).Children(func() {
		for _, line := range lines {
			ui.Text(line).Style(s.Font("monospace"), s.FontSize(10.5), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Selectable()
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
	a.refreshIndex(col)
	run := func() {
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

func formatSyncTime(t time.Time) string {
	if t.IsZero() {
		return T("从未")
	}
	return t.Format("2006-01-02 15:04:05")
}

// syncPanel is the bottom-bar overview: every open collection with just its
// sync switch and binding state. Detailed settings (server, project, mode,
// passphrase, run buttons) live in the collection's own 同步设置 dialog.
func (a *app) syncPanel() {
	c := ui.Current()
	appModalAt(a.syncPanelOpen, appDialogWide, T("同步总览"), func() {
		t := ui.Untrack(c.Theme)
		ui.DynamicOn(a.syncRevSignal().Get, func(int) {
			a.syncPanelBody(t)
		})
	})
}

func (a *app) syncPanelBody(t *ui.Theme) {
	{
		ui.Text(T("这里只管每个集合是否参与同步；服务器、项目与令牌在集合概览的「同步设置」里。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

		if len(a.collections) == 0 {
			ui.Text(T("还没有打开的集合。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		} else {
			on, off := a.syncRootsByState()
			a.syncPanelGroup(t, T("已启用"), on)
			a.syncPanelGroup(t, T("未启用"), off)
		}

		bound := 0
		for _, col := range a.collections {
			if a.syncRootEnabled(col) && col.Binding.IsBound() {
				bound++
			}
		}
		ui.Textf(T("参与同步 %d 个集合 · 其中已绑定 %d 个"), len(a.collections)-len(mustOff(a)), bound).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			controlButton(T("关闭"), T("关闭同步总览")).OnClick(func() {
				a.syncPanelOpen.Set(false)
			})
		})
	}
}

// mustOff returns the disabled collections; a tiny helper so the summary line
// can be written in one expression.
func mustOff(a *app) []*collection {
	off, _ := a.syncRootsByState()
	return off
}

func (a *app) syncPanelGroup(t *ui.Theme, title string, cols []*collection) {
	if len(cols) == 0 {
		return
	}
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(12))
		ui.Textf("%d", len(cols)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
	})
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Hover(s.Background(t.Surface)))
			if i < len(cols)-1 {
				row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(t.Border))
			}
			row.Children(func() {
				a.ensureForms().checkbox("sync-root-on:"+mockRootKey(col), a.syncRootEnabled(col), "", func(v bool) {
					a.setSyncRootEnabled(col, v)
				}).Label(T("同步启用 ") + a.mockPanelLabel(col))
				ui.Text(a.mockPanelLabel(col)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true)).Tooltip(col.Dir)
				state := T("未绑定")
				color := t.TextMuted
				if col.Binding.IsBound() {
					state = fmt.Sprintf(T("项目 %d · %s"), col.Binding.ProjectID, formatSyncTimeShort(col.Binding.LastSync))
					if a.syncHasRemoteUpdate(col) {
						state += " · " + T("有更新")
					}
					color = t.Text
				}
				if col.Dir == "" {
					state = T("内置示例，无目录")
				}
				ui.Text(state).Style(s.FontSize(11), s.TextColor(color), s.NoShrink(true), s.SingleLine(true))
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

// syncPollIntervalRow edits one collection's update-poll interval, stored in
// its .sync.json. It only changes how often the server is asked whether it has
// updates; pulling and pushing stay manual. The setting lives in each
// collection's sync settings dialog (not the bottom-bar overview).
func (a *app) syncPollIntervalRow(col *collection, t *ui.Theme) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Text(T("定时探测间隔")).Style(s.FontSize(11), s.TextColor(t.TextMuted)).Tooltip(T("仅影响当前集合"))
		minutes := 5.0
		if col != nil && col.Binding.PollMinutes > 0 {
			minutes = float64(col.Binding.PollMinutes)
		}
		// The stepper binds a persistent signal keyed by the collection: the
		// typed buffer and the value survive the panel being drawn again, and
		// the setter below still writes the collection's .sync.json.
		f := a.ensureForms()
		pollKey := "sync-poll-minutes:" + mockRootKey(col)
		pollSig := f.floats.get(pollKey, minutes)
		a.numberStepperSignalAt(pollKey, "sync-poll-minutes", pollSig, 1, 1440, 1, func() {
			v := pollSig.Get()
			f.floats.wrote(pollKey, v)
			if err := a.setSyncPollMinutes(col, int(v)); err != nil {
				a.setStatus(T("保存同步间隔失败：")+err.Error(), true)
				return
			}
			a.setStatus(Tf("定时探测间隔已设为 %d 分钟", int(v)), false)
		}, T("增加"), T("减少"))
		settingsUnits(T("分钟"))
		ui.Text(T("只探测服务器是否有更新，不会拉取或推送")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
	})
}

// syncConflictCleanupRow edits automatic pruning of resolved conflict copies
// for this collection: on by default, keeping them for 30 days unless changed.
func (a *app) syncConflictCleanupRow(col *collection, t *ui.Theme) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		b := col.Binding
		auto := !b.DisableConflictAutoClean
		a.ensureForms().checkbox("sync-conflict-auto:"+mockRootKey(col), auto, T("自动清理已处理冲突副本"), func(v bool) {
			b.DisableConflictAutoClean = !v
			if err := a.setSyncBinding(col, b); err != nil {
				a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
				return
			}
			a.setStatus(T("冲突清理设置已保存"), false)
		}).Label(T("自动清理已处理冲突副本"))
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(T("冲突副本保留天数")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			f := a.ensureForms()
			daysKey := "conflict-retention-days:" + mockRootKey(col)
			daysSig := f.floats.get(daysKey, float64(conflictRetentionDays(col.Binding)))
			a.numberStepperSignalAt(daysKey, "conflict-retention-days", daysSig, 1, 3650, 1, func() {
				v := daysSig.Get()
				f.floats.wrote(daysKey, v)
				nb := col.Binding
				nb.ConflictRetentionDays = int(v)
				if err := a.setSyncBinding(col, nb); err != nil {
					a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
					return
				}
				a.setStatus(Tf("冲突副本保留 %d 天", int(v)), false)
			}, T("增加保留天数"), T("减少保留天数"))
			settingsUnits(T("天"))
		})
	})
}
