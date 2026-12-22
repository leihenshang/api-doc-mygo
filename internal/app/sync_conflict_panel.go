package app

// 同步冲突面板：与左侧同步侧栏共用同一份未解决冲突——接口和文档的冲突
// 一律以磁盘记录为准，面板和侧栏读同一份记录、点开看同一份差异、用同一组
// 按钮处理。内存里最近一轮的清单只用来展示没有落盘记录的当轮冲突（待删
// 冲突、变量、环境、响应示例），它们不能逐条写回，只列出并指向对应面板。

import (
	"encoding/json"
	"errors"
	"strconv"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// syncConflictCard lists the collection's unresolved conflicts for the sync
// dialog. Persisted records come from disk; in-memory rows not covered by a
// record are shown as run-only conflicts.
func (a *app) syncConflictCard(c *ui.Context, col *collection) {
	recs, readErr := loadConflictRecords(col)
	live := a.unpersistedConflicts(col, recs)
	total := len(recs) + len(live)
	cleanable := a.cleanableConflictCount(col)
	if readErr == nil && total == 0 && cleanable == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		title := T("待处理冲突")
		if total == 0 {
			title = T("冲突副本")
		}
		ui.Text(c, title).Bold().FontSize(12)
		if total > 0 {
			ui.Textf(c, "%d", total).FontSize(11).TextColor(t.Danger)
		}
		if total > 0 {
			ui.Text(c, T("冲突副本与未处理的冲突共用一份列表；处理完会从两处一起消失。")).FontSize(10.5).TextColor(t.TextMuted)
		}
		if cleanable > 0 {
			ui.Spacer(c).Grow(1)
			a.syncConflictCleanupButton(c, col, "panel", t)
		}
	})
	if readErr != nil {
		ui.Text(c, T("冲突副本读取失败")).FontSize(10.5).TextColor(t.Danger).SingleLine().
			Tooltip(readErr.Error())
	}
	if kept := a.keptLocalConflictCount(col); kept > 0 {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 8).Radius(appControlRadius).Background(t.Warning.Alpha(0.12)).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(t.Warning).Shrink(0)
			ui.Text(c, Tf("%d 条冲突由拉取保留了本地，需要你选边（采用本机版本或服务端版本）", kept)).
				FontSize(11).TextColor(t.Warning).Grow(1).MinWidth(0).SingleLine().
				Tooltip(T("拉取保留了本机未推送的修改，并另存了服务端版本；在下方选择采用本机或采用服务端即可消除"))
		})
	}
	if total == 0 {
		return
	}
	ui.Scroll(c).MaxHeight(240).Border(1, t.Border).Padding(6).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			for _, rec := range recs {
				a.syncConflictRecordRow(c, col, rec, t)
			}
			for i, cf := range live {
				a.syncLiveConflictRow(c, col, i, cf, t)
			}
		})
	})
}

// conflictBadgeCount is the unresolved conflict count shown on a sidebar
// block: persisted records plus the run-only conflicts that were never
// written to disk.
func (a *app) conflictBadgeCount(col *collection) int {
	recs, err := loadConflictRecords(col)
	n := 0
	if err == nil {
		n += len(recs)
	}
	return n + len(a.unpersistedConflicts(col, recs))
}

// unpersistedConflicts returns the run's in-memory conflicts that no disk
// record covers. Matching includes Delete so a content conflict record cannot
// hide a delete conflict for the same item.
func (a *app) unpersistedConflicts(col *collection, recs []conflictRecord) []syncConflict {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return nil
	}
	out := make([]syncConflict, 0, len(rep.ConflictsDetail))
	for _, cf := range rep.ConflictsDetail {
		covered := false
		for _, r := range recs {
			if r.UID == cf.UID && r.Kind == cf.Kind && r.Delete == cf.Delete {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, cf)
		}
	}
	return out
}

// syncConflictRecordRow draws one persisted conflict: clicking it expands the
// same diff and actions the sidebar shows.
func (a *app) syncConflictRecordRow(c *ui.Context, col *collection, rec conflictRecord, t *ui.Theme) {
	open := a.syncConflictOpen == conflictCopyKey(col, rec)
	ui.Column(c).Gap(4).Children(func() {
		accent := t.Danger
		if rec.FromPull || rec.Delete {
			accent = t.Warning
		}
		row := ui.ButtonBase(c).Label(T("冲突副本 ")+rec.Name).
			FillWidth().Height(34).Padding(0, 6).Radius(5).Gap(6).Justify(ui.Start).
			Border(1, accent.Alpha(0.45))
		if open {
			row.Background(accent.Alpha(0.14))
		} else if row.Hovered() {
			row.Background(accent.Alpha(0.10))
		} else {
			row.Background(accent.Alpha(0.06))
		}
		row.Children(func() {
			if rec.FromPull {
				a.syncPendingDeleteBadge(c, 1, t)
			} else {
				a.syncIssueBadge(c, 1, t)
			}
			ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, rec.Name).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine().Tooltip(rec.Reason)
				ui.Text(c, conflictSubtitle(rec)).FontSize(10).TextColor(t.TextMuted).SingleLine()
			})
		})
		if row.Clicked() {
			if open {
				a.syncConflictOpen = ""
			} else {
				a.syncConflictOpen = conflictCopyKey(col, rec)
			}
		}
		if open {
			a.syncConflictCopyDetail(c, col, rec, t)
		}
	})
}

// syncLiveConflictRow draws a run-only conflict. Delete conflicts keep their
// two actions; everything else points at the panel that owns it.
func (a *app) syncLiveConflictRow(c *ui.Context, col *collection, i int, cf syncConflict, t *ui.Theme) {
	open := a.syncConflictOpen == conflictKeyFor(col, cf)
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Height(30).Padding(0, 6).Radius(5).
			Border(1, t.Danger.Alpha(0.35)).Background(t.Danger.Alpha(0.05)).Children(func() {
			a.syncIssueBadge(c, 1, t)
			ui.Text(c, syncConflictKind(cf.Kind)).FontSize(10.5).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, cf.Name).FontSize(11.5).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine().Tooltip(cf.Reason)
			ui.Text(c, syncConflictSide(cf)).FontSize(10.5).TextColor(t.TextMuted).Shrink(0)
			if cf.Kind == syncing.TypeAPI || cf.Kind == syncing.TypeDoc {
				if _, isDelete := a.pendingDeleteOf(col, cf.UID); isDelete {
					// A delete conflict resolves to "delete it anyway" or "drop
					// the intent": there is no local file left to rewrite.
					if controlButton(c, T("用我的"), Tf("%s 用我的", cf.Name)).Clicked() {
						a.confirmPendingDelete(col, cf)
					}
					if controlButton(c, T("用服务端"), Tf("%s 用服务端", cf.Name)).Clicked() {
						a.revokePendingDelete(col, cf)
					}
				} else {
					if controlButton(c, T("差异"), Tf("%s 看差异", cf.Name)).Clicked() {
						if rec, ok := a.conflictRecForLive(col, cf); ok {
							a.openConflictRecord(col, rec)
						} else if open {
							a.syncConflictOpen = ""
						} else {
							a.syncConflictOpen = conflictKeyFor(col, cf)
						}
					}
					if controlButton(c, T("用我的"), Tf("%s 用我的", cf.Name)).Clicked() {
						a.useLocalConflict(col, i)
					}
					if controlButton(c, T("用服务端"), Tf("%s 用服务端", cf.Name)).Clicked() {
						a.useServerConflict(col, i)
					}
				}
			} else {
				ui.Text(c, T("在对应面板核对后重新同步")).FontSize(10.5).TextColor(t.TextMuted).Shrink(0)
			}
		})
		if open {
			a.syncConflictDiff(c, cf, t)
		}
	})
}

// syncConflictDiff draws the two versions line by line, capped so the actions
// do not scroll out of reach.
func (a *app) syncConflictDiff(c *ui.Context, cf syncConflict, t *ui.Theme) {
	lines := lineDiff(cf.Local, cf.Server)
	capped := len(lines) > diffLineCount
	if capped {
		lines = lines[:diffLineCount]
	}
	ui.Column(c).Gap(0).Padding(4, 6).Background(t.Surface).Radius(t.Radius).Children(func() {
		for _, l := range lines {
			color := t.TextMuted
			text := "  " + l.Text
			switch l.Kind {
			case diffDel:
				color, text = t.Danger, "- "+l.Text
			case diffAdd:
				color, text = t.Success, "+ "+l.Text
			}
			ui.Text(c, text).Font("monospace").FontSize(10).TextColor(color).SingleLine().Selectable()
		}
		if capped {
			ui.Textf(c, T("差异较长，仅显示前 %d 行"), diffLineCount).FontSize(10).TextColor(t.TextMuted)
		}
		if cf.Copy != "" {
			ui.Textf(c, T("另一版本存于 %s"), cf.Copy).FontSize(10).TextColor(t.TextMuted).SingleLine().Tooltip(cf.Copy)
		}
	})
}

// conflictKey identifies the open memory row across frames.
func conflictKey(cf syncConflict) string { return cf.Kind + ":" + cf.UID }

// conflictKeyFor scopes the open-row key by collection so two collections
// cannot open each other's conflict diff.
func conflictKeyFor(col *collection, cf syncConflict) string {
	return mockRootKey(col) + "|" + conflictKey(cf)
}

// syncConflictKind is the short label the row starts with.
func syncConflictKind(kind string) string {
	switch kind {
	case syncing.TypeAPI:
		return T("接口")
	case syncing.TypeDoc:
		return T("文档")
	case syncing.TypeGroup:
		return T("分组")
	case syncing.TypeExample:
		return T("示例")
	case syncing.TypeVariable:
		return T("变量")
	case syncing.TypeVarEnv:
		return T("环境")
	default:
		return kind
	}
}

// syncConflictSide says which copy is now where: a pull kept the local file, a
// push had the local one refused.
func syncConflictSide(cf syncConflict) string {
	if cf.FromPull {
		return T("保留本地")
	}
	return T("服务端为准")
}

// conflictAt is the item behind a live row, with the list's current length
// checked.
func (a *app) conflictAt(col *collection, i int) (syncConflict, bool) {
	rep, ok := a.collectionSyncReport(col)
	if !ok {
		return syncConflict{}, false
	}
	list := rep.ConflictsDetail
	if i < 0 || i >= len(list) {
		return syncConflict{}, false
	}
	return list[i], true
}

// dropConflict removes a live row once it is resolved, keeping the counts in
// step with the list the panel draws.
func (a *app) dropConflict(col *collection, i int) {
	rep, ok := a.collectionSyncReport(col)
	if !ok || i < 0 || i >= len(rep.ConflictsDetail) {
		return
	}
	cf := rep.ConflictsDetail[i]
	list := make([]syncConflict, 0, len(rep.ConflictsDetail)-1)
	list = append(list, rep.ConflictsDetail[:i]...)
	list = append(list, rep.ConflictsDetail[i+1:]...)
	rep.ConflictsDetail = list
	if cf.FromPull {
		if rep.Kept > 0 {
			rep.Kept--
		}
	} else if rep.Conflicts > 0 {
		rep.Conflicts--
	}
	a.setCollectionSyncReport(mockRootKey(col), rep)
	a.syncStateMu.Lock()
	if a.lastSyncReport != nil && a.lastSyncReportKey == mockRootKey(col) {
		*a.lastSyncReport = rep
	}
	a.syncStateMu.Unlock()
	if a.syncConflictOpen == conflictKeyFor(col, cf) {
		a.syncConflictOpen = ""
	}
	a.closeConflictTabs(col.Dir, cf.UID, cf.RecordID)
}

// useLocalConflict resolves a live conflict row by pushing this device's
// version over the server's with base_rev 0. When the item has a persisted
// record, that record is the single source of truth and handles it instead.
func (a *app) useLocalConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
	}
	if rec, ok := a.conflictRecForLive(col, cf); ok {
		a.useLocalConflictRecord(col, rec)
		return
	}
	a.useLocalConflictLive(col, i, cf)
}

func (a *app) useLocalConflictLive(col *collection, i int, cf syncConflict) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	op, key, hash, err := a.conflictLocalOp(col, cf)
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	b := col.Binding
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: []syncing.Op{op}})
	if err != nil {
		a.setStatus(T("无法推送本地版本：")+err.Error(), true)
		return
	}
	for _, res := range resp.Results {
		if res.OpID != op.OpID {
			continue
		}
		switch res.Status {
		case syncing.StatusOK:
			if b.Pushed == nil {
				b.Pushed = map[string]string{}
			}
			if b.Revs == nil {
				b.Revs = map[string]int64{}
			}
			b.Pushed[key] = hash
			if res.ItemRev > 0 {
				b.Revs[cf.UID] = res.ItemRev
			}
			if err := a.setSyncBinding(col, b); err != nil {
				a.setStatus(T("保存绑定失败：")+err.Error(), true)
				return
			}
			a.markConflictResolvedByRecord(col, cf, "local")
			if j := a.indexOfConflict(col, cf.UID); j >= 0 {
				a.dropConflict(col, j)
			}
			a.setStatus(T("已用本地版本覆盖服务端"), false)
		default:
			a.setStatus(T("推送被拒绝：")+res.Reason, true)
		}
	}
}

// useServerConflict resolves a live conflict row by writing the server's
// version into the local file. A persisted record handles it instead.
func (a *app) useServerConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
	}
	if rec, ok := a.conflictRecForLive(col, cf); ok {
		a.useServerConflictRecord(col, rec)
		return
	}
	a.useServerConflictLive(col, i, cf)
}

func (a *app) useServerConflictLive(col *collection, i int, cf syncConflict) {
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	if cf.Kind != syncing.TypeAPI && cf.Kind != syncing.TypeDoc {
		a.setStatus(T("该类型请在对应面板核对后重新同步"), true)
		return
	}
	b := col.Binding
	if err := a.backupLocalBeforeOverwrite(col, cf, bindingSourceID(&b)); err != nil {
		a.setStatus(T("备份本机版本失败，未覆盖：")+err.Error(), true)
		return
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	if cf.ServerRev > 0 {
		b.Revs[cf.UID] = cf.ServerRev
	}
	switch cf.Kind {
	case syncing.TypeAPI:
		r := findRequestByUID(col, cf.UID)
		if r == nil {
			a.setStatus(T("本地已找不到这条请求，请重新拉取"), true)
			return
		}
		if err := a.overwriteRequestFromPayload(col, r, cf.Payload); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return
		}
		b.Pushed[r.UID] = syncRequestHash(r)
	case syncing.TypeDoc:
		d := findDocByUID(col, cf.UID)
		if d == nil {
			a.setStatus(T("本地已找不到这篇文档，请重新拉取"), true)
			return
		}
		if err := a.overwriteDocFromPayload(col, d, cf.Payload); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return
		}
		b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUIDForPath(col, d.Folder))
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return
	}
	a.reloadCollectionQuiet(col)
	a.refreshAfterSync(col)
	a.markConflictResolvedByRecord(col, cf, "server")
	if j := a.indexOfConflict(col, cf.UID); j >= 0 {
		a.dropConflict(col, j)
	}
	a.setStatus(T("已采用服务端版本"), false)
}

// conflictLocalOp builds the push that overrides the server with the local
// copy, with the key and hash the binding records on success.
func (a *app) conflictLocalOp(col *collection, cf syncConflict) (syncing.Op, string, string, error) {
	switch cf.Kind {
	case syncing.TypeAPI:
		r := findRequestByUID(col, cf.UID)
		if r == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这条请求，请重新拉取"))
		}
		payload, err := syncPayloadFor(col, r)
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		hash := syncRequestHash(r)
		return syncing.Op{
			OpID: syncOpID("api", r.UID, hash), Op: syncing.OpUpsert, Type: syncing.TypeAPI, UID: r.UID,
			BaseRev: 0, Payload: payload,
		}, r.UID, hash, nil
	case syncing.TypeDoc:
		d := findDocByUID(col, cf.UID)
		if d == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这篇文档，请重新拉取"))
		}
		folderUID := folderUIDForPath(col, d.Folder)
		p, err := json.Marshal(syncing.Payload{Title: d.Name, Name: d.Name, Content: d.Content, DocSeq: d.Seq, GroupUID: folderUID})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		hash := syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
		return syncing.Op{
			OpID: syncOpID("doc", d.ID, hash), Op: syncing.OpUpsert, Type: syncing.TypeDoc, UID: d.ID,
			BaseRev: 0, Payload: p,
		}, "doc:" + d.ID, hash, nil
	}
	return syncing.Op{}, "", "", errText(T("该类型不能单独推送"))
}

// errText is errors.New for a translated message, kept short at the call sites.
func errText(msg string) error { return errors.New(msg) }
