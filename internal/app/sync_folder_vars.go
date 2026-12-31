package app

// 分组变量的同步：folder.yml 的 mygoSettings.vars ↔ 服务端 variable（scope=3 + group_uid）。
//
// 服务端把分组变量存在 variable 表里（scope=3、group_id 指向目录分组），同步线上复用
// variable 条目：载荷 scope=3、group_uid=<分组 ext_uid>。客户端沿用环境变量的键形状
// <uid>:<name>，本地新建的用 <分组UID>:<变量名>，从服务端拉下来的沿用服务端 ext_uid
// （Web 建的变量 ext_uid 是随机 UUID），以便删除时能对上同一条。

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/store"
	"api-doc-mygo/internal/syncing"
)

// folderVarUID returns the sync identity of a folder variable: the server uid
// recorded on the row when it came down, else <folderUID>:<name>.
func folderVarUID(f *folder, v KV) string {
	if uid := strings.TrimSpace(v.UID); uid != "" {
		return uid
	}
	if f == nil || f.UID == "" {
		return ""
	}
	name := strings.TrimSpace(v.Name)
	if name == "" {
		return ""
	}
	return f.UID + ":" + name
}

// findFolderVariable locates a folder variable for a delete that is addressed
// only by uid (incremental delete items carry no payload): first by the stored
// uid, then by the <folderUID>:<name> shape. The name-based match only counts
// when the local row really carries that uid, so a local row re-created with a
// different server identity is not removed by a late delete of the old one.
func findFolderVariable(col *collection, uid string) (*folder, string, bool) {
	if col == nil || uid == "" {
		return nil, "", false
	}
	var found *folder
	name := ""
	walkFolders(col.Folders, func(f *folder) {
		if found != nil || f == nil || f.Settings == nil {
			return
		}
		for i := range f.Settings.Vars {
			v := f.Settings.Vars[i]
			if strings.TrimSpace(v.UID) == uid {
				found, name = f, strings.TrimSpace(v.Name)
				return
			}
		}
	})
	if found != nil {
		return found, name, true
	}
	i := strings.IndexByte(uid, ':')
	if i <= 0 {
		return nil, "", false
	}
	f := findFolderByUID(col, uid[:i])
	if f == nil || f.Settings == nil {
		return nil, "", false
	}
	want := uid[i+1:]
	for _, v := range f.Settings.Vars {
		if strings.TrimSpace(v.Name) == want && folderVarUID(f, v) == uid {
			return f, want, true
		}
	}
	return nil, "", false
}

// saveFolderScopeForSync writes a folder's scope settings (the folder.yml block
// that holds its variables) without dropping other fields.
func saveFolderScopeForSync(col *collection, f *folder) error {
	if col == nil || f == nil || col.Dir == "" {
		return nil
	}
	if f.Settings == nil {
		f.Settings = &ScopeDefaults{}
	}
	return store.SaveFolderScope(filepath.Join(col.Dir, filepath.FromSlash(f.Path)), f.Settings)
}

// walkFolders visits every folder, parents before children.
func walkFolders(folders []*folder, fn func(*folder)) {
	for _, f := range folders {
		if f == nil {
			continue
		}
		fn(f)
		walkFolders(f.Children, fn)
	}
}

// pushFolderVars sends folder-scope variables after pushGroups: the folder must
// exist on the server before its variables can point at it with group_uid.
func (a *app) pushFolderVars(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var vault *syncing.Vault
	if a.syncPassphrase != "" {
		vault = syncing.NewVault(a.syncPassphrase)
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	skippedSecret := false
	type folderVarOp struct {
		key, uid, name, ownerUID string
	}
	opInfos := map[string]folderVarOp{}
	walkFolders(col.Folders, func(f *folder) {
		if f.UID == "" || f.Settings == nil {
			return
		}
		// The folder must exist on the server before its variables can point
		// at it: skip a folder whose own push has not landed (no marker, no
		// known revision) instead of collecting parent_missing on every var.
		if b.Pushed["group:"+f.UID] == "" && b.Revs[f.UID] <= 0 {
			return
		}
		for _, v := range f.Settings.Vars {
			name := strings.TrimSpace(v.Name)
			if name == "" {
				continue
			}
			uid := folderVarUID(f, v)
			if uid == "" {
				continue
			}
			key := "var:" + f.UID + ":" + name
			hash := scopeVarHash(v)
			hashes[key] = hash
			if b.Pushed[key] == hash {
				continue
			}
			if rep.skipConflict(syncing.TypeVariable, uid) {
				rep.Skipped++
				continue
			}
			if rep.skipVersionlessPull(b, uid) {
				rep.Skipped++
				continue
			}
			value, ok := a.syncValueForPush(v, vault)
			if !ok {
				skippedSecret = true
				continue
			}
			enabled := v.Enabled
			p, err := json.Marshal(syncing.Payload{
				Scope: syncing.VarScopeFolder, GroupUID: f.UID, Name: name, Value: value,
				Description: v.Description, Secret: v.Secret, Enabled: &enabled,
			})
			if err != nil {
				continue
			}
			id := syncOpID("var", uid, hash)
			opInfos[id] = folderVarOp{key: key, uid: uid, name: name, ownerUID: f.UID}
			ops = append(ops, syncing.Op{
				OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeVariable, UID: uid,
				BaseRev: b.Revs[uid], Payload: p,
			})
		}
	})
	if skippedSecret {
		rep.Errors = append(rep.Errors, T("未设置同步口令，secret 变量已跳过"))
	}
	if len(ops) == 0 {
		return nil
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			info, ok := opInfos[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed[info.key] = hashes[info.key]
				if res.UID != "" && res.UID != info.uid {
					if a.adoptFolderVarUID(col, info.ownerUID, info.name, res.UID) == nil {
						b.Revs[res.UID] = res.ItemRev
					}
				}
				if res.ItemRev > 0 {
					revKey := res.UID
					if revKey == "" {
						revKey = info.uid
					}
					b.Revs[revKey] = res.ItemRev
				}
			case syncing.StatusConflict:
				rep.Conflicts++
				rep.Errors = append(rep.Errors, "变量冲突："+info.key+" "+res.Reason)
				cf := syncConflict{Kind: syncing.TypeVariable, UID: info.uid, Name: info.name, Reason: res.Reason, ServerRev: res.ItemRev}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = prettyJSON(res.Server)
				a.persistConflictRecord(col, &cf, b.ID)
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, "变量被拒绝："+info.key+" "+res.Reason)
			}
		}
	})
}

// applyFolderVariable applies one pulled folder-scope variable (scope=3 with a
// group_uid) into the folder's scope settings, saving folder.yml.
func (a *app) applyFolderVariable(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	f := findFolderByUID(col, p.GroupUID)
	if f == nil {
		// The folder has not been pulled yet (or no longer exists): nothing to
		// attach the variable to.
		rep.Skipped++
		return nil
	}
	if f.Settings == nil {
		f.Settings = &ScopeDefaults{}
	}
	value, ok := a.syncedVarValue(p, p.Value, rep)
	if !ok {
		rep.Skipped++
		return nil
	}
	enabled := p.Enabled == nil || *p.Enabled
	for i := range f.Settings.Vars {
		if strings.TrimSpace(f.Settings.Vars[i].Name) != strings.TrimSpace(p.Name) {
			continue
		}
		f.Settings.Vars[i].Value = value
		f.Settings.Vars[i].Description = p.Description
		f.Settings.Vars[i].Enabled = enabled
		f.Settings.Vars[i].Secret = p.Secret
		f.Settings.Vars[i].UID = it.UID
		rep.markFolderDirty(f)
		recordScopeVarPushed(b, "var:"+f.UID+":"+strings.TrimSpace(p.Name), "", f.Settings.Vars[i])
		rep.Applied++
		return nil
	}
	row := KV{
		UID: it.UID, Name: strings.TrimSpace(p.Name), Value: value, Description: p.Description,
		Enabled: enabled, Secret: p.Secret,
	}
	f.Settings.Vars = append(f.Settings.Vars, row)
	rep.Applied++
	rep.markFolderDirty(f)
	recordScopeVarPushed(b, "var:"+f.UID+":"+strings.TrimSpace(p.Name), "", row)
	return nil
}

// applyFolderVariableDelete removes a folder-scope variable the server deleted.
func (a *app) applyFolderVariableDelete(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	_ = a.dropPendingDelete(col, it.UID)
	a.clearDeletedRecord(b, syncing.TypeVariable, it.UID)
	var f *folder
	varName := ""
	if p.GroupUID != "" || p.Name != "" {
		// Snapshot deletes carry the payload (scope=3 + group_uid + name).
		groupUID := p.GroupUID
		varName = p.Name
		if i := strings.IndexByte(it.UID, ':'); i > 0 {
			if groupUID == "" {
				groupUID = it.UID[:i]
			}
			if varName == "" {
				varName = it.UID[i+1:]
			}
		}
		f = findFolderByUID(col, groupUID)
		// Prefer the local row carrying this uid: a same-name row re-created
		// locally with a new uid must not be removed by an old tombstone.
		if f != nil && f.Settings != nil && it.UID != "" {
			for _, v := range f.Settings.Vars {
				if strings.TrimSpace(v.UID) == it.UID {
					varName = strings.TrimSpace(v.Name)
					break
				}
			}
		}
	} else {
		// Incremental delete items carry no payload: locate the row by uid.
		f, varName, _ = findFolderVariable(col, it.UID)
	}
	if f == nil || f.Settings == nil || varName == "" {
		rep.Skipped++
		return nil
	}
	kept := make([]KV, 0, len(f.Settings.Vars))
	found := false
	for _, v := range f.Settings.Vars {
		if strings.TrimSpace(v.Name) == varName {
			// A name match with a different stored uid is a re-created row:
			// do not let an old tombstone delete it.
			if rowUID := strings.TrimSpace(v.UID); rowUID != "" && it.UID != "" && rowUID != it.UID {
				rep.Skipped++
				return nil
			}
			found = true
			continue
		}
		kept = append(kept, v)
	}
	if !found {
		rep.Skipped++
		return nil
	}
	f.Settings.Vars = kept
	rep.markFolderDirty(f)
	if b != nil && b.Pushed != nil {
		delete(b.Pushed, "var:"+f.UID+":"+varName)
	}
	rep.Deleted++
	return nil
}

// adoptFolderVarUID records the server's canonical ext_uid on a folder variable
// row after the server reused an existing (e.g. Web-created) row of the same name.
func (a *app) adoptFolderVarUID(col *collection, ownerUID, name, uid string) error {
	target := findFolderByUID(col, ownerUID)
	if target == nil || target.Settings == nil {
		return nil
	}
	for i := range target.Settings.Vars {
		if strings.TrimSpace(target.Settings.Vars[i].Name) == strings.TrimSpace(name) {
			if target.Settings.Vars[i].UID == uid {
				return nil
			}
			target.Settings.Vars[i].UID = uid
			return saveFolderScopeForSync(col, target)
		}
	}
	return nil
}

// recordFolderVarDeletes records pending deletes for folder variables the user
// removed from a folder's scope settings (oldVars is the pre-save copy).
func (a *app) recordFolderVarDeletes(col *collection, f *folder, oldVars []KV) ([]string, error) {
	if col == nil || f == nil || f.UID == "" || len(oldVars) == 0 {
		return nil, nil
	}
	current := map[string]bool{}
	if f.Settings != nil {
		for _, v := range f.Settings.Vars {
			if name := strings.TrimSpace(v.Name); name != "" {
				current[name] = true
			}
		}
	}
	var recorded []string
	for _, v := range oldVars {
		name := strings.TrimSpace(v.Name)
		if name == "" || current[name] {
			continue
		}
		uid := folderVarUID(f, v)
		if uid == "" {
			continue
		}
		if col.Binding.Pushed["var:"+f.UID+":"+name] == "" {
			continue
		}
		if err := a.recordPendingDelete(col, syncing.TypeVariable, uid, name); err != nil {
			a.discardPendingDeletes(col, recorded)
			return nil, err
		}
		recorded = append(recorded, uid)
	}
	return recorded, nil
}
