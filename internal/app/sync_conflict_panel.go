package app

// 同步冲突面板：把一次运行里「两边都改过」的条目列出来，并给出两条出路——
// 用本地版本覆盖服务端，或采用服务端版本写回本地。变量、示例没有
// 独立的本地文件，不能逐条改写，只列出来并指向「重新同步」。

import (
	"encoding/json"
	"errors"
	"strconv"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// syncConflictCard lists the conflicts of the collection's last run. Nothing is
// shown when there were none, so the panel keeps its shape for the common case.
func (a *app) syncConflictCard(c *ui.Context, col *collection) {
	rep, ok := a.collectionSyncReport(col)
	if !ok || len(rep.ConflictsDetail) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("待处理冲突")).Bold().FontSize(12)
		ui.Textf(c, "%d", len(rep.ConflictsDetail)).FontSize(11).TextColor(t.Danger)
		ui.Text(c, T("两处都改过同一条：选一边，另一边留在 .conflicts。")).FontSize(10.5).TextColor(t.TextMuted)
	})
	ui.Scroll(c).MaxHeight(240).Border(1, t.Border).Padding(6).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			for i, cf := range rep.ConflictsDetail {
				a.syncConflictRow(c, col, i, cf)
			}
		})
	})
}

// syncConflictRow draws one item: what it is, why it conflicts, and the actions
// its type supports.
func (a *app) syncConflictRow(c *ui.Context, col *collection, i int, cf syncConflict) {
	t := c.Theme()
	open := a.syncConflictOpen == conflictKeyFor(col, cf)
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, syncConflictKind(cf.Kind)).FontSize(10.5).TextColor(t.TextMuted).Width(40).Shrink(0)
			ui.Text(c, cf.Name).FontSize(11.5).Grow(1).MinWidth(0).SingleLine().Tooltip(cf.Reason)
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
							a.syncConflictOpen = conflictKey(cf)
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

// conflictKey identifies the open row across frames.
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

// conflictAt is the item behind a row, with the list's current length checked.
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

// dropConflict removes a row once it is resolved, keeping the counts in step
// with the list the panel draws.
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
	if a.lastSyncReport != nil && a.lastSyncReportKey == mockRootKey(col) {
		*a.lastSyncReport = rep
	}
	a.syncConflictOpen = ""
	a.closeConflictTabs(col.Dir, cf.UID, cf.RecordID)
}

// useLocalConflict pushes this device's version over the server's. base_rev 0
// is the server's "no baseline" case — the rule that lets a fresh device push
// at all, here used on purpose to mean "mine wins".
func (a *app) useLocalConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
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
			a.dropConflict(col, i)
			a.setStatus(T("已用本地版本覆盖服务端"), false)
		default:
			a.setStatus(T("推送被拒绝：")+res.Reason, true)
		}
	}
}

// useServerConflict writes the server's version into the local file, as a pull
// would have if the local edit had been pushed first.
func (a *app) useServerConflict(col *collection, i int) {
	cf, ok := a.conflictAt(col, i)
	if !ok {
		return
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
	a.dropConflict(col, i)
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
