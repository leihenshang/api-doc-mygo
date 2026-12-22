package app

// 三方合并：基线、本机版、服务端版三份比较。只有一边改动的字段或文本块
// 自动采用改动方；两边改成同样内容的自动保留；两边改成不同内容的才算真正
// 冲突，留给用户逐块选。没有基线时退回两版对比（不猜）。

import (
	"encoding/json"
	"strings"

	"api-doc-mygo/internal/syncing"
)

// mergeAPIPayloadWithBase merges one server payload into the local request
// against the last synced baseline. It returns the updated request (the same
// pointer, mutated) and whether anything was written. Fields that changed on
// the server only are taken automatically; fields both sides changed to the
// same value are left as-is; fields both sides changed differently stay local.
func mergeAPIPayloadWithBase(col *collection, r *Request, base, server syncing.Payload) (*Request, bool) {
	if r == nil {
		return nil, false
	}
	changed := false
	if server.Name != "" && server.Name != r.Name && r.Name == base.Name {
		r.Name = server.Name
		changed = true
	}
	if server.Method != "" && !strings.EqualFold(server.Method, r.Method) && strings.EqualFold(base.Method, r.Method) {
		r.Method = strings.ToUpper(server.Method)
		changed = true
	}
	if server.URL != "" && server.URL != r.URL && r.URL == base.URL {
		r.URL = server.URL
		changed = true
	}
	localExtra := syncExtraValues(r)
	serverExtra := payloadExtraMap(server)
	baseExtra := payloadExtraMap(base)
	merged := map[string]any{}
	for k, lv := range localExtra {
		sv, hasServer := serverExtra[k]
		ls, ss, bs := extraString(localExtra, k), extraString(serverExtra, k), extraString(baseExtra, k)
		if hasServer && ss != ls && ls == bs {
			// The server moved this field and local did not: take it.
			merged[k] = sv
			changed = true
			continue
		}
		merged[k] = lv
	}
	for k, sv := range serverExtra {
		if _, ok := localExtra[k]; ok {
			continue
		}
		merged[k] = sv
		changed = true
	}
	if changed {
		buf, err := json.Marshal(merged)
		if err == nil {
			applyRequestExtra(r, string(buf))
		}
	}
	return r, changed
}

// mergeDocWithBase merges the server document text into the local content
// against the last synced baseline. Non-overlapping edits are applied
// automatically; overlapping edits keep local and return conflict=true so the
// user still gets a conflict tab for that region.
func mergeDocWithBase(local, base, server string) (merged string, auto int, conflict bool) {
	if base == "" || server == "" {
		return local, 0, true
	}
	merged, stat := threeWayMergeText(base, local, server)
	return merged, stat.Auto, stat.Conflicts > 0
}

// apiHasTrueConflicts reports whether any field both sides changed away from
// the baseline to different values. Without a baseline, any differing field
// counts as a conflict, matching the two-way compare.
func apiHasTrueConflicts(local, base, server syncing.Payload, haveBase bool) bool {
	diff := func(l, s string) bool { return l != s }
	if diff(local.Name, server.Name) && (!haveBase || (local.Name != base.Name && server.Name != base.Name && local.Name != server.Name)) {
		return true
	}
	if diff(strings.ToUpper(local.Method), strings.ToUpper(server.Method)) && (!haveBase || (local.Method != base.Method && server.Method != base.Method && !strings.EqualFold(local.Method, server.Method))) {
		return true
	}
	if diff(local.URL, server.URL) && (!haveBase || (local.URL != base.URL && server.URL != base.URL)) {
		return true
	}
	localExtra, baseExtra, serverExtra := payloadExtraMap(local), payloadExtraMap(base), payloadExtraMap(server)
	keys := map[string]bool{}
	for k := range localExtra {
		keys[k] = true
	}
	for k := range serverExtra {
		keys[k] = true
	}
	for k := range keys {
		ls, ss, bs := extraString(localExtra, k), extraString(serverExtra, k), extraString(baseExtra, k)
		if ls == ss {
			continue
		}
		if !haveBase {
			return true
		}
		if ls != bs && ss != bs {
			return true
		}
	}
	return false
}

// conflictDocAutoMerge applies a baseline three-way merge to a document
// conflict's right-hand (server) buffer so the diff only shows truly
// conflicting regions. It returns how many regions were auto-merged.
func (a *app) conflictDocAutoMerge(col *collection, ct *conflictTab) int {
	if ct == nil || ct.rec.Kind != syncing.TypeDoc || ct.rec.Local == "" {
		return 0
	}
	base, ok := a.baselineFor(col, ct.rec.SourceID, syncing.TypeDoc, ct.rec.UID)
	if !ok || base.Payload.Content == "" {
		return 0
	}
	merged, auto, conflict := mergeDocWithBase(ct.rec.Local, base.Payload.Content, ct.rec.Server)
	if auto == 0 {
		return 0
	}
	ct.new.Set(merged)
	if conflict {
		ct.autoMergeNote = Tf("已自动合并 %d 处仅服务端改动的块，其余差异请逐块选择。", auto)
	} else {
		ct.autoMergeNote = Tf("已自动合并 %d 处仅服务端改动的块。", auto)
	}
	return auto
}

// conflictAPIAutoMergeFields returns the field choices a baseline settles
// automatically for an API conflict.
func (a *app) conflictAPIAutoMergeFields(col *collection, ct *conflictTab) map[string]bool {
	if ct == nil || ct.rec.Kind != syncing.TypeAPI {
		return nil
	}
	base, ok := a.baselineFor(col, ct.rec.SourceID, syncing.TypeAPI, ct.rec.UID)
	if !ok {
		return nil
	}
	r := findRequestByUID(col, ct.rec.UID)
	if r == nil {
		return nil
	}
	return apiFieldAutoServer(requestBaselinePayload(col, r), base.Payload, ct.rec.Payload)
}
