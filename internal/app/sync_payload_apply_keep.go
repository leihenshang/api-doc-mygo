package app

// 拉取时的本机优先判断：本地改了却还没推送的文件不能被服务端版本悄悄盖掉，
// 所以先比出差异、再决定是跳过、合并还是保留本地并另存服务端版本。

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"
)

// requestDiffers reports whether the server's payload would change the local
// file. Only the fields the server owns are compared, so a partial payload
// never counts as a difference and never triggers a pointless rewrite.
func requestDiffers(r *Request, p syncing.Payload) bool {
	if r == nil {
		return true
	}
	if p.Name != "" && p.Name != r.Name {
		return true
	}
	if p.Method != "" && strings.ToUpper(p.Method) != r.Method {
		return true
	}
	if p.URL != "" && p.URL != r.URL {
		return true
	}
	if p.ApiStatus != 0 && p.ApiStatus != r.LifecycleStatus {
		return true
	}
	if p.Version != "" && p.Version != r.Version {
		return true
	}
	if p.DeprecatedAt != "" && p.DeprecatedAt != r.DeprecatedAt {
		return true
	}
	return extraDiffers(p.Extra, syncExtraValues(r))
}

// extraDiffers reports whether the aggregate JSON says something the local
// request does not. Keys the payload omits keep their local value, so only the
// keys it carries are compared.
func extraDiffers(serverExtra string, local map[string]any) bool {
	raw := strings.TrimSpace(serverExtra)
	if raw == "" {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return true // unreadable: treat it as newer rather than guess
	}
	for k, v := range m {
		sv, okS := v.(string)
		lv, okL := local[k].(string)
		if !okS || !okL || sv != lv {
			return true
		}
	}
	return false
}

// requestDirty reports whether the local file changed since this device last
// pushed it. Without a pushed hash there is no baseline — a fresh clone, or an
// item this device only ever pulled — so it counts as clean and the server
// version wins, exactly as it did before this check existed.
func requestDirty(r *Request, b *syncBinding) bool {
	if r == nil || b == nil || b.Pushed == nil {
		return false
	}
	pushed, ok := b.Pushed[r.UID]
	return ok && pushed != syncRequestHash(r)
}

// docDirty is requestDirty for a document, hashed the way pushDocs hashes it.
func (a *app) docDirty(c *collection, d *mdDoc, b *syncBinding) bool {
	if d == nil || b == nil || b.Pushed == nil {
		return false
	}
	pushed, ok := b.Pushed["doc:"+d.ID]
	if !ok {
		return false
	}
	folderUID := a.docFolderUID(c, d.Folder)
	return pushed != syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
}

// keepLocalRequest leaves a request this device edited but never pushed, and
// saves the server's version beside it: a pull must not silently swallow an
// edit, and there is no conflict report to fall back on here.
func (a *app) keepLocalRequest(col *collection, r *Request, p syncing.Payload, b *syncBinding, rep *syncReport, serverRev int64) error {
	// With a saved baseline, check whether the two sides really changed the
	// same field differently. If every difference is on one side only, merge
	// them and finish quietly; only a true conflict reaches the conflict list.
	if base, ok := a.baselineFor(col, bindingSourceID(b), syncing.TypeAPI, r.UID); ok {
		localPayload := requestBaselinePayload(col, r)
		if !apiHasTrueConflicts(localPayload, base.Payload, p, true) {
			merged, _ := mergeAPIPayloadWithBase(col, r, base.Payload, p)
			if err := saveRequest(col, merged); err != nil {
				return err
			}
			a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
				Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name, Payload: p, SavedAt: time.Now(),
			})
			rep.Applied++
			a.reloadCollectionQuiet(col)
			return nil
		}
	}
	rep.Kept++
	cf := syncConflict{Kind: syncing.TypeAPI, UID: r.UID, Name: conflictName(r.Name, r.UID), FromPull: true, Payload: p, ServerRev: serverRev}
	if payload, err := syncPayloadFor(col, r); err == nil {
		cf.Local = prettyJSON(payload)
	}
	data, _ := json.Marshal(p)
	cf.Server = prettyJSON(data)
	path, err := saveServerAPIConflict(col, r, p, bindingSourceID(b))
	if err != nil {
		cf.Reason = err.Error()
		rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地（服务端版本未能保存：%v）", r.Name, err))
		recordConflict(rep, cf)
		return nil
	}
	cf.Copy, cf.Reason = path, T("本地有未推送的修改")
	a.persistConflictRecord(col, &cf, bindingSourceID(b))
	rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地；服务端版本存于 %s", r.Name, path))
	recordConflict(rep, cf)
	return nil
}

// keepLocalDoc is keepLocalRequest for a document.
func (a *app) keepLocalDoc(col *collection, d *mdDoc, p syncing.Payload, b *syncBinding, rep *syncReport, serverRev int64) error {
	// Merge the non-overlapping edits against the baseline first; only regions
	// both sides changed differently remain for the conflict tab.
	if base, ok := a.baselineFor(col, bindingSourceID(b), syncing.TypeDoc, d.ID); ok {
		if merged, auto, conflict := mergeDocWithBase(d.Content, base.Payload.Content, p.Content); auto > 0 && !conflict {
			// No true conflict remains: the server version merged cleanly into
			// the local document, so apply it quietly and move on.
			d.Content = merged
			if p.DocSeq != 0 {
				d.Seq = p.DocSeq
			}
			if err := saveDoc(col, d); err != nil {
				return err
			}
			a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
				Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name, Payload: p, SavedAt: time.Now(),
			})
			rep.Applied++
			return nil
		}
	}
	rep.Kept++
	cf := syncConflict{Kind: syncing.TypeDoc, UID: d.ID, Name: conflictName(d.Name, d.ID), Local: d.Content, Server: p.Content, FromPull: true, Payload: p, ServerRev: serverRev}
	path, err := saveServerDocConflict(col, d, p, bindingSourceID(b))
	if err != nil {
		cf.Reason = err.Error()
		rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地（服务端版本未能保存：%v）", d.Name, err))
		recordConflict(rep, cf)
		return nil
	}
	cf.Copy, cf.Reason = path, T("本地有未推送的修改")
	a.persistConflictRecord(col, &cf, bindingSourceID(b))
	rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地；服务端版本存于 %s", d.Name, path))
	recordConflict(rep, cf)
	return nil
}

// bindingSourceID is the binding's id, empty when a test applies items without
// one. It dereferences because the model's syncSourceID takes the value.
func bindingSourceID(b *syncBinding) string {
	if b == nil {
		return ""
	}
	return syncSourceID(*b)
}
