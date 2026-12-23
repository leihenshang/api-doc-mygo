package app

// 冲突差异页签：用 MyGo 的并排差异视图（editor.DiffView）展示本机版与服务端版。
// 文档冲突的右侧可以直接编辑，保存时把合并结果写回文档；接口冲突只读对比，
// 写回仍走「用我的 / 用服务端」。同步面板与左侧侧栏都打开同一个页签。

import (
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type conflictTab struct {
	colDir          string
	rec             conflictRecord
	old             *editor.Buffer // 本机版（左侧）
	new             *editor.Buffer // 服务端版（右侧，文档冲突可编辑）
	state           *editor.DiffState
	fieldTakeServer map[string]bool // API 冲突：字段是否取服务端版
	autoMergeNote   string          // 基线自动合并后的提示（文档冲突）
}

func (ct *conflictTab) editable() bool {
	return ct != nil && ct.rec.Kind == "doc"
}

// openConflictRecord opens (or focuses) the difference tab for a persisted
// conflict record.
func (a *app) openConflictRecord(col *collection, rec conflictRecord) {
	defer a.uiBump()
	if a == nil || col == nil || col.Dir == "" {
		return
	}
	colDir := col.Dir
	for i, t := range a.tabs {
		if t != nil && t.Conflict != nil && t.Conflict.colDir == colDir && t.Conflict.rec.ID == rec.ID {
			a.activateTab(i)
			return
		}
	}
	rec.dir = conflictSourceDir(col, rec.SourceID)
	ct := &conflictTab{
		colDir: colDir,
		rec:    rec,
		old:    editor.NewBuffer(rec.Local),
		new:    editor.NewBuffer(rec.Server),
	}
	ct.state = &editor.DiffState{
		Old:         ct.old,
		New:         ct.new,
		Layout:      editor.DiffSplit,
		Editable:    ct.editable(),
		HunkActions: ct.editable(),
		Wrap:        true,
	}
	if ct.editable() {
		ct.state.RenderHunkActions = a.conflictHunkActions(ct)
	}
	// With a saved baseline, pre-merge the parts only one side changed so the
	// diff shows only true conflicts; without a baseline the tab stays two-way.
	if ct.editable() {
		a.conflictDocAutoMerge(col, ct)
	} else if col != nil {
		auto := a.conflictAPIAutoMergeFields(col, ct)
		if len(auto) > 0 {
			ct.fieldTakeServer = map[string]bool{}
			for k := range auto {
				ct.fieldTakeServer[k] = true
			}
		}
	}
	a.seq++
	a.tabs = append(a.tabs, &tab{Conflict: ct, Seq: a.seq, colDir: colDir})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.tabScrollSeq = a.seq
	a.selected = ""
	a.clearStatus()
}

// closeConflictTabs closes viewer tabs for a resolved conflict so a stale
// diff does not stay open after choosing a side.
func (a *app) closeConflictTabs(colDir, uid, recordID string) {
	defer a.uiBump()
	kept := a.tabs[:0]
	for _, t := range a.tabs {
		if t != nil && t.Conflict != nil && t.Conflict.colDir == colDir &&
			(t.Conflict.rec.ID == recordID || (recordID == "" && t.Conflict.rec.UID == uid)) {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) != len(a.tabs) {
		a.tabs = kept
		if a.active >= len(a.tabs) {
			a.active = len(a.tabs) - 1
		}
		if a.active >= 0 {
			a.activateTab(a.active)
		}
	}
}

// conflictView renders the difference tab: title, actions, then the side-by-side
// diff viewer. The document side's right column is editable; the API side is
// read-only so field-level writes stay under the two explicit actions.
func (a *app) conflictView(ct *conflictTab) {
	col := a.collectionByDir(ct.colDir)
	rec := ct.rec
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(12, 12), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(syncConflictKind(rec.Kind)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(rec.Name).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(rec.Name)
			ui.Text(conflictCopySide(rec)).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(rec.Reason) != "" {
			ui.Text(rec.Reason).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(rec.Reason)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct.autoMergeNote != "" {
			ui.Text(ct.autoMergeNote).Style(s.FontSize(10.5), s.TextColor(s.Palette.Success))
		}
		ui.Text(conflictViewHint(ct)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			a.conflictViewActions(col, ct)
		})
		ui.Row().Style(s.Height(appControlHeight), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(T("本机版")).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			ui.Text(T("← →")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(T("服务端版")).Style(s.FontSize(11), s.TextColor(s.Palette.Success), s.NoShrink(true))
		})
		if !ct.editable() && col != nil {
			a.conflictAPIFieldsView(col, ct)
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(appControlRadius)).Children(func() {
			editor.DiffView(ct.state).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

func conflictViewHint(ct *conflictTab) string {
	if ct.editable() {
		return T("文档冲突：右栏可直接编辑，每个变更块可选用本地 / 用服务端 / 两边都要，改完点「保存合并结果」。")
	}
	return T("接口冲突：按字段选择用本机或服务端，再点「保存合并结果」。")
}

func (a *app) conflictViewActions(col *collection, ct *conflictTab) {
	rec := ct.rec
	canWrite := col != nil && col.Binding.IsBound() && !col.Binding.IsReadOnly() && !a.syncIsRunning(col)
	if canWrite {
		controlPrimaryButton(T("保存合并结果"), Tf("%s 保存合并结果", rec.Name)).OnClick(func() {
			a.saveConflictMerge(col, ct)
		})
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	controlButton(T("用我的"), Tf("%s 用我的", rec.Name)).Disabled(!canWrite).OnClick(func() {
		if canWrite {
			a.useLocalConflictRecord(col, rec)
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	controlButton(T("用服务端"), Tf("%s 用服务端", rec.Name)).Disabled(!canWrite).OnClick(func() {
		if canWrite {
			a.useServerConflictRecord(col, rec)
		}
	})
	controlButton(T("标为已处理"), Tf("%s 标为已处理", rec.Name)).OnClick(func() {
		a.markConflictCopyHandled(col, rec)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if col != nil && col.Binding.IsBound() && col.Binding.IsReadOnly() {
		ui.Text(T("只读模式：可查看与标为已处理，不能写回。")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
	}
}

// saveConflictMerge writes the editable right column into the document, backing
// up the current local file first, then records the push baseline and marks the
// conflict resolved.
func (a *app) saveConflictMerge(col *collection, ct *conflictTab) {
	if col == nil || ct == nil {
		return
	}
	if !ct.editable() {
		a.saveConflictAPIMerge(col, ct)
		return
	}
	if err := a.writeDocMerge(col, ct.rec, ct.new.String()); err != nil {
		a.setStatus(T("保存合并结果失败：")+err.Error(), true)
		return
	}
	a.closeConflictTabs(ct.colDir, ct.rec.UID, ct.rec.ID)
	a.setStatus(T("已保存合并结果"), false)
}

func (a *app) writeDocMerge(col *collection, rec conflictRecord, merged string) error {
	if release, ok := a.lockForAction(col); !ok {
		return errors.New(T("另一个进程正在同步这个集合，请等它完成后再试"))
	} else {
		defer release()
	}
	cf := rec.toSyncConflict()
	cur := findDocByUID(col, rec.UID)
	if cur == nil {
		return errors.New(T("本地已找不到这篇文档，请重新拉取"))
	}
	// Validate the merged document on a copy before backing up or touching the
	// in-memory tree: a malformed merge must leave both disk and memory intact.
	d := *cur
	if rec.Payload.Title != "" {
		d.Name = rec.Payload.Title
	} else if rec.Payload.Name != "" {
		d.Name = rec.Payload.Name
	}
	if rec.Payload.DocSeq != 0 {
		d.Seq = rec.Payload.DocSeq
	}
	d.Content = merged
	if err := validateDocFormat(&d); err != nil {
		return errors.New(T("保存合并结果失败：") + err.Error())
	}
	if err := a.backupLocalBeforeOverwrite(col, cf, bindingSourceID(&col.Binding)); err != nil {
		return err
	}
	if err := saveDoc(col, &d); err != nil {
		return err
	}
	*cur = d
	// The merge must reach the server too; otherwise the local file would look
	// "already uploaded" and a later pull could overwrite it with the server
	// version. Push against the revision the server reported at conflict time.
	itemRev, key, hash, err := a.pushConflictLocal(col, cf, rec.ServerRev)
	if err != nil {
		return errors.New(T("合并结果已保存到本地，但同步到服务器失败：") + err.Error())
	}
	b := col.Binding
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	b.Pushed[key] = hash
	if itemRev > 0 {
		b.Revs[rec.UID] = itemRev
	}
	if err := a.setSyncBinding(col, b); err != nil {
		return err
	}
	a.saveDocBaseline(col, bindingSourceID(&col.Binding), &d)
	if err := markConflictResolved(conflictRecordDir(col, rec), rec.ID, "merged", rec.UID); err != nil {
		a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
	}
	a.reloadCollectionQuiet(col)
	a.refreshAfterSync(col)
	if i, ok := a.conflictCopyMatch(col, rec); ok {
		a.dropConflict(col, i)
	}
	return nil
}

// saveConflictTab saves the active conflict tab when it is a mergeable
// document; API conflicts report that they have no merged text to save.
func (a *app) saveConflictTab(t *tab) (string, error) {
	if t == nil || t.Conflict == nil {
		return "", errors.New(T("当前标签没有可保存的冲突"))
	}
	col := a.collectionByDir(t.Conflict.colDir)
	if col == nil {
		return "", errors.New(T("找不到冲突所属的集合"))
	}
	if !t.Conflict.editable() {
		a.saveConflictAPIMerge(col, t.Conflict)
		return T("已保存合并结果"), nil
	}
	if err := a.writeDocMerge(col, t.Conflict.rec, t.Conflict.new.String()); err != nil {
		return "", err
	}
	a.closeConflictTabs(t.Conflict.colDir, t.Conflict.rec.UID, t.Conflict.rec.ID)
	return T("已保存合并结果"), nil
}

// conflictRecFor looks up a persisted record for the live in-memory conflict
// so the sync panel's "差异" button opens the same viewer.
func (a *app) conflictRecForLive(col *collection, cf syncConflict) (conflictRecord, bool) {
	if col == nil || col.Dir == "" {
		return conflictRecord{}, false
	}
	recs, err := loadConflictRecords(col)
	if err != nil {
		return conflictRecord{}, false
	}
	for _, r := range recs {
		if r.UID == cf.UID && r.Kind == cf.Kind {
			r.dir = conflictSourceDir(col, r.SourceID)
			return r, true
		}
	}
	return conflictRecord{}, false
}
