package app

// 集合级（openCollection.yml mygoSettings.vars）与请求级（请求文件 vars.pre）
// 变量的同步。与服务端 variable 表一一对应：
//   - 集合变量 → scope=2 且 env_uid 为空（服务端项目通用变量）
//   - 请求变量 → scope=1 且 api_uid 指向所属接口
// 分组变量（scope=3）在同目录的 sync_folder_vars.go。
//
// 三类作用域共用同一套行结构（UID/Name/Value/Description/Enabled/Secret）与
// 推送/拉取规则：本地敏感值在磁盘上用 secretbox 密封，同步时改用同步口令的
// enc:v1: 密文，服务端只存密文；拉取时解出明文再写回本地（落盘时重新密封）。

import (
	"encoding/json"
	"strconv"
	"strings"

	"api-doc-mygo/internal/secretbox"
	"api-doc-mygo/internal/store"
	"api-doc-mygo/internal/syncing"
)

// ownerVarUID returns the sync identity of a scoped variable row. Rows created
// locally have no uid yet: <ownerUID>:<name> is a stable deterministic fallback
// until the server returns the canonical uid (see adoptScopeVarUID).
func ownerVarUID(ownerUID string, v KV) string {
	if uid := strings.TrimSpace(v.UID); uid != "" {
		return uid
	}
	if ownerUID == "" {
		return ""
	}
	name := strings.TrimSpace(v.Name)
	if name == "" {
		return ""
	}
	return ownerUID + ":" + name
}

// collectionVarUID is ownerVarUID with the collection's manifest uid as owner.
func collectionVarUID(col *collection, v KV) string {
	if col == nil {
		return ""
	}
	return ownerVarUID(col.UID, v)
}

func requestVarUID(r *Request, v KV) string {
	if r == nil {
		return ""
	}
	return ownerVarUID(r.UID, v)
}

// scopeVarHash hashes the plaintext fields a scoped variable sync compares.
func scopeVarHash(v KV) string {
	return syncVarHash(strings.TrimSpace(v.Name), v.Value, v.Description,
		strconv.FormatBool(v.Enabled), strconv.FormatBool(v.Secret))
}

// syncValueForPush encrypts a secret with the sync passphrase; returns ok=false
// when a secret cannot be pushed (no passphrase) so the caller can skip it.
func (a *app) syncValueForPush(v KV, vault *syncing.Vault) (string, bool) {
	if !v.Secret {
		return v.Value, true
	}
	if secretbox.IsSealed(v.Value) {
		// 本机无法解封的本地密文：不能当明文再用同步口令加密推上去。
		return "", false
	}
	if vault == nil {
		return "", false
	}
	sealed, err := vault.Encrypt(v.Value)
	if err != nil || sealed == "" {
		return "", false
	}
	return sealed, true
}

// recordScopeVarPushed records a pulled scoped variable in the push baseline so
// the next sync does not re-push content that already matches the server.
func recordScopeVarPushed(b *syncBinding, key, oldKey string, v KV) {
	if b == nil || key == "" {
		return
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if oldKey != "" && oldKey != key {
		delete(b.Pushed, oldKey)
	}
	b.Pushed[key] = scopeVarHash(v)
}

// syncedVarValue decrypts an incoming variable payload (enc:v1: secret) with
// the sync passphrase. ok=false means the value could not be used and the
// local row must be left untouched.
func (a *app) syncedVarValue(p syncing.Payload, raw string, rep *syncReport) (string, bool) {
	if !p.Secret || !syncing.IsEncrypted(raw) {
		return raw, true
	}
	vault := syncing.NewVault(a.syncPassphrase)
	if vault == nil {
		rep.Errors = append(rep.Errors, "未设置同步口令，无法解密变量："+p.Name)
		return "", false
	}
	plain, err := vault.Decrypt(raw)
	if err != nil {
		rep.Errors = append(rep.Errors, "变量 "+p.Name+" 解密失败："+err.Error())
		return "", false
	}
	return plain, true
}

// ---------- 集合级变量 ----------

func saveCollectionScopeForSync(col *collection) error {
	if col == nil || col.Dir == "" {
		return nil
	}
	if col.Settings == nil {
		col.Settings = &ScopeDefaults{}
	}
	if err := store.SaveCollectionScope(col.Dir, col.Settings); err != nil {
		return err
	}
	store.ApplyCollectionDefaults(col, &folder{Name: col.Name, Path: "", Children: col.Folders, Requests: col.Requests})
	return nil
}

func (r *syncReport) markCollectionDirty() {
	if r != nil {
		r.dirtyCollection = true
	}
}

func (r *syncReport) markFolderDirty(f *folder) {
	if r == nil || f == nil {
		return
	}
	if r.dirtyFolders == nil {
		r.dirtyFolders = map[string]*folder{}
	}
	r.dirtyFolders[f.UID+"\x00"+f.Path] = f
}

func (r *syncReport) markRequestDirty(req *Request) {
	if r == nil || req == nil {
		return
	}
	if r.dirtyRequests == nil {
		r.dirtyRequests = map[string]*Request{}
	}
	key := req.UID
	if key == "" {
		key = req.ID
	}
	r.dirtyRequests[key] = req
}

// flushDeferredScopeSaves 把一页拉取里累积的范围设置改动按 owner 写一次盘。
// 任一写盘失败都计入 rep.Errors 并返回 false，调用方据此不推进游标。
func (a *app) flushDeferredScopeSaves(col *collection, rep *syncReport) bool {
	if rep == nil {
		return true
	}
	ok := true
	if rep.dirtyCollection {
		rep.dirtyCollection = false
		if err := saveCollectionScopeForSync(col); err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			ok = false
		}
	}
	for _, f := range rep.dirtyFolders {
		if err := saveFolderScopeForSync(col, f); err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			ok = false
		}
	}
	rep.dirtyFolders = nil
	for _, req := range rep.dirtyRequests {
		if err := saveRequest(col, req); err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			ok = false
		}
	}
	rep.dirtyRequests = nil
	return ok
}

// findCollectionVariable locates a collection variable by stored uid, then by
// the <collectionUID>:<name> shape when the local row's computed uid matches.
func findCollectionVariable(col *collection, uid string) (string, bool) {
	if col == nil || col.Settings == nil || uid == "" {
		return "", false
	}
	for _, v := range col.Settings.Vars {
		if strings.TrimSpace(v.UID) == uid {
			return strings.TrimSpace(v.Name), true
		}
	}
	i := strings.IndexByte(uid, ':')
	if i <= 0 || col.UID == "" || uid[:i] != col.UID {
		return "", false
	}
	want := uid[i+1:]
	for _, v := range col.Settings.Vars {
		if strings.TrimSpace(v.Name) == want && collectionVarUID(col, v) == uid {
			return want, true
		}
	}
	return "", false
}

func (a *app) applyCollectionVariable(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	if col == nil || strings.TrimSpace(p.Name) == "" {
		rep.Skipped++
		return nil
	}
	value, ok := a.syncedVarValue(p, p.Value, rep)
	if !ok {
		rep.Skipped++
		return nil
	}
	if col.Settings == nil {
		col.Settings = &ScopeDefaults{}
	}
	name := strings.TrimSpace(p.Name)
	enabled := p.Enabled == nil || *p.Enabled
	for i := range col.Settings.Vars {
		if strings.TrimSpace(col.Settings.Vars[i].Name) != name {
			continue
		}
		oldUID := strings.TrimSpace(col.Settings.Vars[i].UID)
		fallbackUID := collectionVarUID(col, col.Settings.Vars[i])
		col.Settings.Vars[i].Value = value
		col.Settings.Vars[i].Description = p.Description
		col.Settings.Vars[i].Enabled = enabled
		col.Settings.Vars[i].Secret = p.Secret
		col.Settings.Vars[i].UID = it.UID
		rep.markCollectionDirty()
		oldKey := ""
		if oldUID != "" && oldUID != it.UID {
			oldKey = "colvar:" + oldUID
		}
		recordScopeVarPushed(b, "colvar:"+it.UID, oldKey, col.Settings.Vars[i])
		if b != nil && b.Pushed != nil && fallbackUID != "" && fallbackUID != it.UID {
			delete(b.Pushed, "colvar:"+fallbackUID)
		}
		rep.Applied++
		return nil
	}
	row := KV{
		UID: it.UID, Name: name, Value: value, Description: p.Description,
		Enabled: enabled, Secret: p.Secret,
	}
	col.Settings.Vars = append(col.Settings.Vars, row)
	rep.Applied++
	rep.markCollectionDirty()
	recordScopeVarPushed(b, "colvar:"+it.UID, "", row)
	return nil
}

func (a *app) applyCollectionVariableDelete(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	_ = a.dropPendingDelete(col, it.UID)
	a.clearDeletedRecord(b, syncing.TypeVariable, it.UID)
	name := strings.TrimSpace(p.Name)
	if name == "" {
		var ok bool
		name, ok = findCollectionVariable(col, it.UID)
		if !ok {
			rep.Skipped++
			return nil
		}
	}
	if col == nil || col.Settings == nil {
		rep.Skipped++
		return nil
	}
	kept := make([]KV, 0, len(col.Settings.Vars))
	found := false
	oldUID := ""
	for _, v := range col.Settings.Vars {
		if strings.TrimSpace(v.Name) == name {
			rowUID := strings.TrimSpace(v.UID)
			if rowUID != "" && it.UID != "" && rowUID != it.UID {
				rep.Skipped++
				return nil
			}
			oldUID = rowUID
			found = true
			continue
		}
		kept = append(kept, v)
	}
	if !found {
		rep.Skipped++
		return nil
	}
	col.Settings.Vars = kept
	rep.markCollectionDirty()
	if b != nil && b.Pushed != nil {
		delete(b.Pushed, "colvar:"+it.UID)
		if oldUID != "" {
			delete(b.Pushed, "colvar:"+oldUID)
		}
	}
	rep.Deleted++
	return nil
}

func (a *app) recordCollectionVarDeletes(col *collection, oldVars []KV) ([]string, error) {
	if col == nil || col.UID == "" || len(oldVars) == 0 {
		return nil, nil
	}
	current := map[string]bool{}
	if col.Settings != nil {
		for _, v := range col.Settings.Vars {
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
		uid := collectionVarUID(col, v)
		if uid == "" {
			continue
		}
		// 从没推上服务端的本地变量无需删除；避免 base_rev=0 产生「待确认删除」伪冲突。
		if col.Binding.Pushed["colvar:"+uid] == "" {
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

func (a *app) pushCollectionVars(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil || col.Settings == nil || col.UID == "" {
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
	live := map[string]bool{}
	skippedSecret := false
	type varOp struct{ key, uid, name string }
	opInfos := map[string]varOp{}
	for _, v := range col.Settings.Vars {
		name := strings.TrimSpace(v.Name)
		if name == "" {
			continue
		}
		uid := collectionVarUID(col, v)
		if uid == "" {
			continue
		}
		key := "colvar:" + uid
		live[key] = true
		hashes[key] = scopeVarHash(v)
		if b.Pushed[key] == hashes[key] {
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
			Scope: syncing.VarScopeProject, Name: name, Value: value,
			Description: v.Description, Secret: v.Secret, Enabled: &enabled,
		})
		if err != nil {
			continue
		}
		id := syncOpID("colvar", uid, hashes[key])
		opInfos[id] = varOp{key: key, uid: uid, name: name}
		ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeVariable, UID: uid, BaseRev: b.Revs[uid], Payload: p})
	}
	// Drop bookkeeping of variables removed locally so a re-added variable
	// pushes again (the server deletion itself goes through pending deletes).
	for key := range b.Pushed {
		if strings.HasPrefix(key, "colvar:") && !live[key] {
			delete(b.Pushed, key)
		}
	}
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
					if a.adoptCollectionVarUID(col, info.name, res.UID) == nil {
						delete(b.Pushed, info.key)
						b.Pushed["colvar:"+res.UID] = hashes[info.key]
					}
				}
				revKey := res.UID
				if revKey == "" {
					revKey = info.uid
				}
				if res.ItemRev > 0 {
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

func (a *app) adoptCollectionVarUID(col *collection, name, uid string) error {
	if col == nil || col.Settings == nil {
		return nil
	}
	for i := range col.Settings.Vars {
		if strings.TrimSpace(col.Settings.Vars[i].Name) == strings.TrimSpace(name) {
			if col.Settings.Vars[i].UID == uid {
				return nil
			}
			col.Settings.Vars[i].UID = uid
			return saveCollectionScopeForSync(col)
		}
	}
	return nil
}

// ---------- 请求级变量 ----------

// findRequestByVarUID scans every request for the variable row addressed by uid.
func findRequestVariable(col *collection, uid string) (*Request, string, bool) {
	if col == nil || uid == "" {
		return nil, "", false
	}
	var req *Request
	name := ""
	for _, r := range allRequests(col) {
		for _, v := range r.Vars {
			if strings.TrimSpace(v.UID) == uid {
				req, name = r, strings.TrimSpace(v.Name)
				break
			}
		}
		if req != nil {
			break
		}
	}
	if req != nil {
		return req, name, true
	}
	i := strings.IndexByte(uid, ':')
	if i <= 0 {
		return nil, "", false
	}
	for _, r := range allRequests(col) {
		if r.UID == "" || r.UID != uid[:i] {
			continue
		}
		want := uid[i+1:]
		for _, v := range r.Vars {
			if strings.TrimSpace(v.Name) == want && requestVarUID(r, v) == uid {
				return r, want, true
			}
		}
	}
	return nil, "", false
}

func (a *app) applyRequestVariable(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	if col == nil || p.APIUID == "" || strings.TrimSpace(p.Name) == "" {
		rep.Skipped++
		return nil
	}
	var req *Request
	for _, r := range allRequests(col) {
		if r.UID == p.APIUID {
			req = r
			break
		}
	}
	if req == nil {
		rep.Skipped++
		return nil
	}
	value, ok := a.syncedVarValue(p, p.Value, rep)
	if !ok {
		rep.Skipped++
		return nil
	}
	name := strings.TrimSpace(p.Name)
	enabled := p.Enabled == nil || *p.Enabled
	oldUID := ""
	for i := range req.Vars {
		if strings.TrimSpace(req.Vars[i].Name) != name {
			continue
		}
		oldUID = strings.TrimSpace(req.Vars[i].UID)
		req.Vars[i].Value = value
		req.Vars[i].Description = p.Description
		req.Vars[i].Enabled = enabled
		req.Vars[i].Secret = p.Secret
		req.Vars[i].UID = it.UID
		rep.Applied++
		rep.markRequestDirty(req)
		return a.finishRequestVarApply(col, req, it.UID, oldUID, name, b)
	}
	req.Vars = append(req.Vars, KV{
		UID: it.UID, Name: name, Value: value, Description: p.Description,
		Enabled: enabled, Secret: p.Secret,
	})
	rep.Applied++
	rep.markRequestDirty(req)
	return a.finishRequestVarApply(col, req, it.UID, "", name, b)
}

func (a *app) finishRequestVarApply(col *collection, req *Request, uid, oldUID, name string, b *syncBinding) error {
	// 磁盘写入由拉取页末的 flushDeferredScopeSaves 按请求聚合完成。
	if oldUID != "" && oldUID != uid && b != nil {
		delete(b.Revs, oldUID)
	}
	if b != nil {
		if b.Pushed == nil {
			b.Pushed = map[string]string{}
		}
		if oldUID != "" && oldUID != uid {
			delete(b.Pushed, "reqvar:"+oldUID)
		}
		if fallback := requestVarUID(req, KV{Name: name}); fallback != "" && fallback != uid {
			delete(b.Pushed, "reqvar:"+fallback)
		}
		for _, v := range req.Vars {
			if requestVarUID(req, v) == uid {
				b.Pushed["reqvar:"+uid] = scopeVarHash(v)
				break
			}
		}
	}
	return nil
}

func (a *app) applyRequestVariableDelete(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	_ = a.dropPendingDelete(col, it.UID)
	a.clearDeletedRecord(b, syncing.TypeVariable, it.UID)
	req, name, ok := findRequestVariable(col, it.UID)
	if !ok && p.APIUID != "" && p.Name != "" {
		for _, r := range allRequests(col) {
			if r.UID == p.APIUID {
				req, name, ok = r, strings.TrimSpace(p.Name), true
				break
			}
		}
	}
	if !ok || req == nil || name == "" {
		rep.Skipped++
		return nil
	}
	kept := make([]KV, 0, len(req.Vars))
	found := false
	oldUID := ""
	for _, v := range req.Vars {
		if strings.TrimSpace(v.Name) == name {
			oldUID = strings.TrimSpace(v.UID)
			found = true
			continue
		}
		kept = append(kept, v)
	}
	if !found {
		rep.Skipped++
		return nil
	}
	req.Vars = kept
	rep.markRequestDirty(req)
	if b != nil && b.Pushed != nil {
		delete(b.Pushed, "reqvar:"+it.UID)
		if oldUID != "" {
			delete(b.Pushed, "reqvar:"+oldUID)
		}
	}
	rep.Deleted++
	return nil
}

// pushRequestVars pushes request-scope variables after the requests themselves
// (an api_uid must exist on the server first). Deletions are derived from the
// last pushed hashes (`reqvar:<uid>`), so removing a request variable in any
// edit path propagates without extra hooks.
func (a *app) pushRequestVars(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	var vault *syncing.Vault
	if a.syncPassphrase != "" {
		vault = syncing.NewVault(a.syncPassphrase)
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	live := map[string]bool{}
	skippedSecret := false
	type varOp struct{ key, uid, name, apiUID string }
	opInfos := map[string]varOp{}
	delByOp := map[string]string{}
	for _, r := range allRequests(col) {
		if r == nil || r.UID == "" {
			continue
		}
		for _, v := range r.Vars {
			name := strings.TrimSpace(v.Name)
			if name == "" {
				continue
			}
			uid := requestVarUID(r, v)
			if uid == "" {
				continue
			}
			key := "reqvar:" + uid
			live[key] = true
			hashes[key] = scopeVarHash(v)
			if b.Pushed[key] == hashes[key] {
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
				Scope: syncing.VarScopeRequest, APIUID: r.UID, Name: name, Value: value,
				Description: v.Description, Secret: v.Secret, Enabled: &enabled,
			})
			if err != nil {
				continue
			}
			id := syncOpID("reqvar", uid, hashes[key])
			opInfos[id] = varOp{key: key, uid: uid, name: name, apiUID: r.UID}
			ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeVariable, UID: uid, BaseRev: b.Revs[uid], Payload: p})
		}
	}
	// Variables whose last pushed hash is no longer live locally are deleted.
	for key := range b.Pushed {
		if !strings.HasPrefix(key, "reqvar:") || live[key] {
			continue
		}
		uid := strings.TrimPrefix(key, "reqvar:")
		if uid == "" {
			continue
		}
		id := syncOpID("reqvar-del", uid, syncing.OpDelete)
		delByOp[id] = key
		ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpDelete, Type: syncing.TypeVariable, UID: uid, BaseRev: b.Revs[uid]})
	}
	if skippedSecret {
		rep.Errors = append(rep.Errors, T("未设置同步口令，secret 变量已跳过"))
	}
	if len(ops) == 0 {
		return nil
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			if key, ok := delByOp[res.OpID]; ok {
				if res.Status == syncing.StatusOK {
					rep.Pushed++
					delete(b.Pushed, key)
					delete(b.Revs, strings.TrimPrefix(key, "reqvar:"))
				}
				continue
			}
			info, ok := opInfos[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed[info.key] = hashes[info.key]
				if res.UID != "" && res.UID != info.uid {
					if a.adoptRequestVarUID(col, info.apiUID, info.name, res.UID) == nil {
						delete(b.Pushed, info.key)
						b.Pushed["reqvar:"+res.UID] = hashes[info.key]
					}
				}
				revKey := res.UID
				if revKey == "" {
					revKey = info.uid
				}
				if res.ItemRev > 0 {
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

func (a *app) adoptRequestVarUID(col *collection, apiUID, name, uid string) error {
	for _, r := range allRequests(col) {
		if r.UID != apiUID {
			continue
		}
		for i := range r.Vars {
			if strings.TrimSpace(r.Vars[i].Name) == strings.TrimSpace(name) {
				if r.Vars[i].UID == uid {
					return nil
				}
				r.Vars[i].UID = uid
				return saveRequest(col, r)
			}
		}
	}
	return nil
}
