package app

import (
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
	_ = c
	appModalAtClose(a.syncOpen, appDialogMedium, T("同步"), func() {
		a.syncTargetDir = ""
	}, func() {
		t := c.Theme()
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): this handler changes a.syncOpen, a.syncTargetDir, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		a.syncServerDraft = b.ServerURL
		a.syncProjectDraft = strconv.FormatUint(b.ProjectID, 10)
		return
	}
	if a.syncServerDraft == "" && a.prefs.SyncServer != "" {
		a.syncServerDraft = a.prefs.SyncServer
		a.syncProjectDraft = strconv.FormatUint(a.prefs.SyncProject, 10)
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.syncHasRemoteUpdate(col) {
		ui.Text(T("服务器有更新，点「立即同步」或「仅拉取」获取。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case b.TokenEnc == "":
		ui.Text(T("访问令牌未保存，请重新绑定。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	case tokenLocked(b):
		ui.Text(T("令牌已锁定：本机密钥与绑定不匹配（多半是从别的机器拷来的集合），请重新填写令牌。")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	default:
		ui.Text(T("令牌已加密保存在 .sync.json（pat:v1:），界面不回显。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	}
	paused := !a.syncRootEnabled(col)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if paused {
		ui.Text(T("这个集合的同步已暂停（在底栏「同步」总览里重新开启后才能执行）。")).
			Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		running := a.syncIsRunning(col)
		busy := running
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): this handler changes a.confirmTitle, a.confirmText, a.confirmOK, a.confirmRun, a.confirmOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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

// syncFormSignal is the revision of the parts of the binding form that are
// rebuilt when the drafts change: the project list arrives, fails, or is asked
// for again.
func (a *app) syncFormSignal() *ui.Signal[int] {
	if a.syncFormSig == nil {
		a.syncFormSig = ui.NewSignal(0)
	}
	return a.syncFormSig
}

func (a *app) touchSyncForm() {
	sig := a.syncFormSignal()
	sig.Set(sig.Peek() + 1)
}

// setSyncServerDraft writes the server draft in the field and in the signal the
// warning and the project list follow.
func (a *app) setSyncServerDraft(v string) {
	a.syncServerDraft = v
	a.syncServerSignal().Set(v)
	a.touchSyncForm()
}

// setSyncTokenDraft writes the token draft the same way.
func (a *app) setSyncTokenDraft(v string) {
	a.syncTokenDraft = v
	a.syncTokenSignal().Set(v)
	a.touchSyncForm()
}

// setSyncProjectDraft writes the chosen project id and rebuilds the picker.
func (a *app) setSyncProjectDraft(v string) {
	a.syncProjectDraft = v
	a.touchSyncForm()
}

func (a *app) syncBindForm(col *collection) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	ui.Text(T("绑定项目")).Style(s.FontWeight(s.Bold), s.FontSize(12))
	// The drafts are typed into, so the fields themselves are not rebuilt (the
	// caret stays where it is); what depends on them follows their signals.
	server := ui.TextInput(a.syncServerSignal())
	server.Placeholder("https://api-doc.example.com").Label(T("同步服务器")).Style(s.Width(420)).OnChange(func() {
		a.syncServerDraft = a.syncServerSignal().Get()
		a.touchSyncForm()
	})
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
	token.Password(true).Placeholder(T("PAT 或个人访问令牌")).Label(T("同步令牌")).Style(s.Width(420)).OnChange(func() {
		a.syncTokenDraft = a.syncTokenSignal().Get()
		a.touchSyncForm()
	})
	// The picker is rebuilt when the drafts change: its list is fetched for
	// them, and arriving projects replace the spinner.
	ui.DynamicOn(a.syncFormSignal().Get, func(int) {
		a.syncProjectPicker(t)
	})
	ui.Text(T("绑定后定时只检查服务器是否有更新；拉取和推送都在这里点击执行。")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		controlPrimaryButton(T("绑定"), T("绑定同步")).OnClick(func() {
			a.bindSync(col)
		})
		controlButton(T("测试连接"), T("测试同步连接")).Disabled(a.syncTestBusy).OnClick(func() {
			a.testSyncConnection()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.syncTestBusy {
			ui.Spinner()
			ui.Text(T("正在测试连接…")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.syncTestMsg != "" {
			ui.Text(a.syncTestMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(a.syncTestMsg)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

// syncProjectPicker draws the project row: a dropdown of the server's projects
// when they were loaded, otherwise a "加载项目列表" button plus the manual ID
// field. Changing server/token drops the cached list so the next open refetches.
func (a *app) syncProjectPicker(t *ui.Theme) {
	base, baseErr := syncing.ValidateServerURL(a.syncServerDraft)
	token := strings.TrimSpace(a.syncTokenDraft)
	key := base + "|" + token
	if baseErr != nil || token == "" {
		key = ""
	}
	if key != a.syncProjectsKey {
		a.syncProjectsKey = key
		a.syncProjects = nil
		a.syncProjectsErr = ""
		a.syncProjectsBusy = false
	}
	if key != "" && a.syncProjects == nil && !a.syncProjectsBusy && a.syncProjectsErr == "" {
		a.fetchSyncProjects(key)
	}

	label := T("同步项目")
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.syncProjectsBusy:
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner()
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("正在加载项目列表…")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		return
	case len(a.syncProjects) > 0:
		names := make([]string, 0, len(a.syncProjects))
		for _, p := range a.syncProjects {
			names = append(names, fmt.Sprintf("%s（#%d）", p.Title, p.ID))
		}
		cur := names[0]
		if a.syncProjectDraft != "" {
			for i, p := range a.syncProjects {
				if strconv.FormatUint(p.ID, 10) == a.syncProjectDraft {
					cur = names[i]
					break
				}
			}
		}
		// The picker writes the chosen project back on change; the old shape
		// compared the value once at build time, so picking another project did
		// nothing.
		selectField(&cur, names).Style(s.Height(appControlHeight), s.Width(420)).Label(label).OnChange(func() {
			if i := indexOf(names, cur); i >= 0 {
				a.setSyncProjectDraft(strconv.FormatUint(a.syncProjects[i].ID, 10))
			}
		})
		return
	case a.syncProjectsErr != "":
		// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(T("读取项目列表失败：")+a.syncProjectsErr).Style(s.FontSize(11), s.TextColor(t.Warning)).Selectable()
	}

	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		singleLineInput(&a.syncProjectDraft).Placeholder(T("项目 ID")).Style(s.Width(200)).Label(label)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		controlButton(T("加载项目列表"), T("加载同步项目列表")).OnClick(func() {
			if key != "" {
				a.syncProjectsErr = ""
				a.fetchSyncProjects(key)
			}
		})
	})
}

// fetchSyncProjects loads the project list for the draft server + token off
// the main thread (inline when headless) and caches it on the app.
func (a *app) fetchSyncProjects(key string) {
	a.syncProjectsBusy = true
	a.syncProjectsErr = ""
	a.touchSyncForm()
	base, err := syncing.ValidateServerURL(a.syncServerDraft)
	if err != nil {
		a.syncProjectsBusy = false
		a.syncProjectsErr = err.Error()
		a.touchSyncForm()
		return
	}
	token := strings.TrimSpace(a.syncTokenDraft)
	deviceID, deviceName := a.deviceID(), a.deviceName()
	do := func() {
		cl, cerr := syncing.NewClient(base, token, deviceID, deviceName)
		var list []syncing.Project
		if cerr == nil {
			list, cerr = cl.Projects()
		}
		apply := func() {
			if a.syncProjectsKey != key {
				return // draft changed while the request was in flight
			}
			a.syncProjectsBusy = false
			if cerr != nil {
				a.syncProjectsErr = cerr.Error()
				a.touchSyncForm()
				return
			}
			a.syncProjects = list
			a.syncProjectsErr = ""
			a.touchSyncForm()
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
	singleLineInput(&a.syncPassphrase).Password(true).Placeholder(T("同步口令（至少 8 位）")).Style(s.Width(300)).Label(T("同步口令"))
	ui.Row().Style(s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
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
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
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
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	a.syncTokenDraft = ""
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
	_ = c
	appModalAt(a.syncPanelOpen, appDialogWide, T("同步总览"), func() {
		t := c.Theme()
		ui.DynamicOn(a.syncRevSignal().Get, func(int) {
			a.syncPanelBody(t)
		})
	})
}

func (a *app) syncPanelBody(t *ui.Theme) {
	{
		ui.Text(T("这里只管每个集合是否参与同步；服务器、项目与令牌在集合概览的「同步设置」里。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d", len(cols)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
	})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
		for i, col := range cols {
			col := col
			row := ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
			if i < len(cols)-1 {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
				row = row.Style(s.BorderWidth(0, 0, 1, 0)).Style(s.BorderColor(t.Border))
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if false {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(t.Surface))
			}
			row.Children(func() {
				on := a.syncRootEnabled(col)
				checkboxField(&on, "").Label(T("同步启用 ") + a.mockPanelLabel(col)).OnChange(func() {
					a.setSyncRootEnabled(col, on)
				})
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
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(T("定时探测间隔")).Style(s.FontSize(11), s.TextColor(t.TextMuted)).Tooltip(T("仅影响当前集合"))
		minutes := 5.0
		if col != nil && col.Binding.PollMinutes > 0 {
			minutes = float64(col.Binding.PollMinutes)
		}
		a.numberStepper("sync-poll-minutes", &minutes, 1, 1440, 1, func() {
			if err := a.setSyncPollMinutes(col, int(minutes)); err != nil {
				a.setStatus(T("保存同步间隔失败：")+err.Error(), true)
				return
			}
			a.setStatus(Tf("定时探测间隔已设为 %d 分钟", int(minutes)), false)
		})
		settingsUnits(T("分钟"))
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(T("只探测服务器是否有更新，不会拉取或推送")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
	})
}

// syncConflictCleanupRow edits automatic pruning of resolved conflict copies
// for this collection: on by default, keeping them for 30 days unless changed.
func (a *app) syncConflictCleanupRow(col *collection, t *ui.Theme) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		b := col.Binding
		auto := !b.DisableConflictAutoClean
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep auto in a *ui.Signal and pass it
		cb := checkboxField(&auto, T("自动清理已处理冲突副本")).Label(T("自动清理已处理冲突副本"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		cb.OnChange(func() {
			b.DisableConflictAutoClean = !auto
			if err := a.setSyncBinding(col, b); err != nil {
				a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
				return
			}
			a.setStatus(T("冲突清理设置已保存"), false)

		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("冲突副本保留天数")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			days := float64(conflictRetentionDays(col.Binding))
			a.numberStepperNamed("conflict-retention-days", &days, 1, 3650, 1, func() {
				nb := col.Binding
				nb.ConflictRetentionDays = int(days)
				if err := a.setSyncBinding(col, nb); err != nil {
					a.setStatus(T("保存冲突清理设置失败：")+err.Error(), true)
					return
				}
				a.setStatus(Tf("冲突副本保留 %d 天", int(days)), false)
			}, T("增加保留天数"), T("减少保留天数"))
			settingsUnits(T("天"))
		})
	})
}
