package app

// 逐块合并：文档冲突在并排差异的每个变更块上给「用本地 / 用服务端 / 两边都要」，
// 直接改右侧文本，保存合并结果时整段写回；接口冲突按字段块选择本机版或服务端版，
// 按字段重建请求后写回，未知字段由 SaveRequest 原样保留。

import (
	"encoding/json"
	"sort"
	"strings"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// mergeConflictHunk edits the hunk at index from the old text, the new text,
// or both. "both" keeps the local lines followed by the server lines.
func (ct *conflictTab) mergeConflictHunk(index int, mode string) {
	if ct == nil || ct.state == nil {
		return
	}
	if index < 0 || index >= len(ct.state.Hunks()) {
		return
	}
	switch mode {
	case "local":
		ct.state.Revert(index)
	case "server":
		ct.state.Accept(index)
	case "both":
		h := ct.state.Hunks()[index]
		ct.new.Set(mergeHunkBoth(ct.old.String(), ct.new.String(), h))
	}
}

// mergeHunkBoth replaces new lines [NewStart, NewEnd) with old lines
// [OldStart, OldEnd) followed by the original new lines.
func mergeHunkBoth(oldText, newText string, h editor.DiffHunk) string {
	ol := splitKeepLines(oldText)
	nl := splitKeepLines(newText)
	a0, a1 := clampLine(h.OldStart, len(ol)), clampLine(h.OldEnd, len(ol))
	b0, b1 := clampLine(h.NewStart, len(nl)), clampLine(h.NewEnd, len(nl))
	out := make([]string, 0, len(nl)+a1-a0)
	out = append(out, nl[:b0]...)
	out = append(out, ol[a0:a1]...)
	out = append(out, nl[b0:b1]...)
	out = append(out, nl[b1:]...)
	return strings.Join(out, "")
}

func splitKeepLines(s string) []string {
	if s == "" {
		return nil
	}
	out := strings.SplitAfter(s, "\n")
	if len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func clampLine(n, max int) int {
	if n < 0 {
		return 0
	}
	if n > max {
		return max
	}
	return n
}

// conflictHunkActions renders the three per-hunk choices on the active change.
func (a *app) conflictHunkActions(ct *conflictTab) func(bar ui.Element, h *editor.DiffHunkActions) {
	return func(bar ui.Element, h *editor.DiffHunkActions) {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		bar.Style(style.Gap(4)).Children(func() {
			controlButton(T("用本地"), T("这个变更用本地版本")).OnClick(func() {
				ct.mergeConflictHunk(h.Index, "local")
			})
			controlButton(T("用服务端"), T("这个变更用服务端版本")).OnClick(func() {
				ct.mergeConflictHunk(h.Index, "server")
			})
			controlButton(T("两边都要"), T("这个变更两边都保留")).OnClick(func() {
				ct.mergeConflictHunk(h.Index, "both")
			})
		})
	}
}

// apiField is one selectable block of an API conflict. Local / Server are
// compact text previews; Key identifies the payload field.
type apiField struct {
	Key    string
	Label  string
	Local  string
	Server string
}

// apiConflictFields lists the fields both sides can carry, showing only fields
// whose two versions differ.
func apiConflictFields(r *Request, p syncing.Payload) []apiField {
	if r == nil {
		return nil
	}
	localExtra := syncExtraValues(r)
	serverExtra := map[string]any{}
	if raw := strings.TrimSpace(p.Extra); raw != "" {
		_ = json.Unmarshal([]byte(raw), &serverExtra)
	}
	type row struct {
		key, label, local, server string
	}
	rows := []row{
		{"name", T("名称"), r.Name, p.Name},
		{"method", T("方法"), r.Method, p.Method},
		{"url", T("地址"), r.URL, p.URL},
	}
	keys := map[string]bool{}
	for k := range localExtra {
		keys[k] = true
	}
	for k := range serverExtra {
		keys[k] = true
	}
	labels := map[string]string{
		"desc": T("文档"), "summary": T("概述"), "headers": T("请求头"), "params": T("参数"),
		"bodyType": T("请求体类型"), "body": T("请求体"), "bodyForm": T("表单"), "bodyDescs": T("字段备注"),
		"bodyFields": T("字段表"), "auth": T("认证"), "settings": T("请求设置"), "script": T("脚本"),
		"vars": T("变量"), "asserts": T("断言"), "retType": T("响应类型"), "retParams": T("响应字段"),
		"retSample": T("响应样例"), "retContentType": T("响应内容类型"), "protocol": T("协议"),
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		ls := previewExtra(localExtra[k])
		ss := previewExtra(serverExtra[k])
		if ls == ss {
			continue
		}
		label := labels[k]
		if label == "" {
			label = k
		}
		rows = append(rows, row{k, label, ls, ss})
	}
	out := make([]apiField, 0, len(rows))
	for _, rr := range rows {
		if rr.local == rr.server {
			continue
		}
		out = append(out, apiField{Key: rr.key, Label: rr.label, Local: rr.local, Server: rr.server})
	}
	return out
}

func previewExtra(v any) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		s = string(b)
	}
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80]) + "…"
	}
	return s
}

// apiFieldChoice decides which side a field takes: false local (default),
// true server.
func (ct *conflictTab) apiFieldChoice(key string) bool {
	if ct.fieldTakeServer == nil {
		ct.fieldTakeServer = map[string]bool{}
	}
	return ct.fieldTakeServer[key]
}

func (ct *conflictTab) toggleAPIField(key string) {
	if ct.fieldTakeServer == nil {
		ct.fieldTakeServer = map[string]bool{}
	}
	ct.fieldTakeServer[key] = !ct.fieldTakeServer[key]
}

// conflictAPIFieldsView renders the API conflict's field blocks with a toggle
// per field between local and server.
func (a *app) conflictAPIFieldsView(col *collection, ct *conflictTab) {
	var r *Request
	if col != nil {
		r = findRequestByUID(col, ct.rec.UID)
	}
	if r == nil {
		ui.Text(T("本地已找不到这条请求，请重新拉取")).Style(style.FontSize(11), style.TextColor(style.Palette.Danger))
		return
	}
	fields := apiConflictFields(r, ct.rec.Payload)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(fields) == 0 {
		ui.Text(T("两版字段内容相同。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		return
	}
	ui.ScrollView().Style(style.MaxHeight(220), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(appControlRadius)).Children(func() {
		ui.Column().Style(style.Gap(0)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, f := range fields {
				f := f
				row := ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Height(28), style.Padding(0, 8), style.BorderColor(style.Palette.
					Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					ui.Text(f.Label).Style(style.Width(72), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))
					take := ct.apiFieldChoice(f.Key)
					side := T("本机")
					val := f.Local
					if take {
						side, val = T("服务端"), f.Server
					}
					b := controlButton(side, Tf("%s 切换版本", f.Label))
					b.OnClick(func() {
						ct.toggleAPIField(f.Key)
					})
					ui.Text(val).Style(style.Grow(1), style.MinWidth(0), style.Font("monospace"), style.FontSize(10.5), style.TextColor(style.Palette.
						Text), style.SingleLine(true)).Tooltip(val)
				})
				_ = row
			}
		})
	})
}

// mergeAPIRequest writes the chosen fields into the local request, saves it,
// updates the push baseline and marks the conflict resolved.
func (a *app) saveConflictAPIMerge(col *collection, ct *conflictTab) {
	if col == nil || ct == nil {
		return
	}
	if release, ok := a.lockForAction(col); !ok {
		return
	} else {
		defer release()
	}
	r := findRequestByUID(col, ct.rec.UID)
	if r == nil {
		a.setStatus(T("本地已找不到这条请求，请重新拉取"), true)
		return
	}
	// Work on a clone: a format failure below must not leave the in-memory
	// tree holding a half-merged draft that differs from the file on disk.
	draft := r.Clone()
	p := ct.rec.Payload
	if ct.apiFieldChoice("name") && p.Name != "" {
		draft.Name = p.Name
	}
	if ct.apiFieldChoice("method") && p.Method != "" {
		draft.Method = strings.ToUpper(p.Method)
	}
	if ct.apiFieldChoice("url") {
		draft.URL = p.URL
	}
	// Build a payload carrying only the server fields chosen by the user, so
	// applyRequestExtra rewrites those keys and leaves the rest local.
	localExtra := syncExtraValues(draft)
	serverExtra := map[string]any{}
	if raw := strings.TrimSpace(p.Extra); raw != "" {
		_ = json.Unmarshal([]byte(raw), &serverExtra)
	}
	merged := map[string]any{}
	for k, v := range localExtra {
		if ct.apiFieldChoice(k) {
			if sv, ok := serverExtra[k]; ok {
				merged[k] = sv
			}
			continue
		}
		merged[k] = v
	}
	for k, sv := range serverExtra {
		if _, exists := localExtra[k]; !exists && ct.apiFieldChoice(k) {
			merged[k] = sv
		}
	}
	buf, err := json.Marshal(merged)
	if err != nil {
		a.setStatus(T("保存合并结果失败：")+err.Error(), true)
		return
	}
	applyRequestExtra(draft, string(buf))
	if err := validateRequestFormat(draft); err != nil {
		a.setStatus(T("保存合并结果失败：")+err.Error(), true)
		return
	}
	if err := a.backupLocalBeforeOverwrite(col, ct.rec.toSyncConflict(), bindingSourceID(&col.Binding)); err != nil {
		a.setStatus(T("备份本机版本失败，未覆盖：")+err.Error(), true)
		return
	}
	if err := saveRequest(col, draft); err != nil {
		a.setStatus(T("保存合并结果失败：")+err.Error(), true)
		return
	}
	r = draft
	if cur := findRequestByUID(col, draft.UID); cur != nil {
		*cur = *draft
	}
	itemRev, key, hash, err := a.pushConflictLocal(col, ct.rec.toSyncConflict(), ct.rec.ServerRev)
	if err != nil {
		a.setStatus(T("合并结果已保存到本地，但同步到服务器失败：")+err.Error(), true)
		return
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
		b.Revs[r.UID] = itemRev
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return
	}
	a.saveRequestBaseline(col, bindingSourceID(&col.Binding), r)
	if err := markConflictResolved(conflictRecordDir(col, ct.rec), ct.rec.ID, "merged", ct.rec.UID); err != nil {
		a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
	}
	a.reloadCollectionQuiet(col)
	if live := a.collectionByDir(col.Dir); live != nil {
		if merged := findRequestByUID(live, r.UID); merged != nil {
			*merged = *r
		}
	}
	a.closeConflictTabs(ct.colDir, ct.rec.UID, ct.rec.ID)
	a.refreshAfterSync(col)
	a.setStatus(T("已保存合并结果"), false)
}
