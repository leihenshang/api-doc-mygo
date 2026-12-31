package app

// 推送：分组、请求、示例、变量、文档各自一个批次。每条 op 带
// base_rev，服务端据此判定是否被别处改过（见 syncapi 的冲突规则）。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// pushDeletes sends locally deleted requests and documents, one batch of its
// own: the server checks the delete permission for a whole batch, and folding
// these into the upsert batch would fail ordinary edits on a project where the
// user cannot delete.
//
// Each op carries the revision this device last saw, so a teammate's edit made
// after the local delete is a conflict rather than a silent removal.
func (a *app) pushDeletes(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	list, err := loadSyncDeletes(col.Dir)
	if err != nil {
		// A corrupt list pauses deletion instead of silently forgetting it.
		rep.Errors = append(rep.Errors, err.Error())
		return nil
	}
	source := syncSourceID(*b)
	if list.Source != "" && list.Source != source {
		// Leftover from another project: rebinding clears it; never send it here.
		return nil
	}
	if len(list.Pending) == 0 {
		return nil
	}
	var ops []syncing.Op
	byOp := map[string]pendingDelete{}
	unknown := map[string]pendingDelete{}
	for _, p := range list.Pending {
		switch p.Type {
		case syncing.TypeAPI, syncing.TypeDoc, syncing.TypeGroup, syncing.TypeVarEnv, syncing.TypeVariable, syncing.TypeExample:
		default:
			continue
		}
		rev := b.Revs[p.UID]
		if rev <= 0 {
			// No revision this device ever saw: the item may be hand-copied or
			// come from another machine, and a delete at base_rev 0 would drop
			// a server version nobody here has seen. Ask the user first.
			unknown[p.UID] = p
			continue
		}
		id := syncOpID(p.Type+"-del", p.UID, syncing.OpDelete)
		ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpDelete, Type: p.Type, UID: p.UID, BaseRev: rev})
		byOp[id] = p
	}
	for _, p := range unknown {
		// Pending confirmation, not a conflict: the row is shown so the user
		// can choose to force the delete, but the cursor still advances.
		cf := syncConflict{
			Kind: p.Type, UID: p.UID, Name: conflictName(p.Name, p.UID),
			Reason: T("不清楚服务器上的版本，确认后才删除"), Delete: true,
		}
		a.persistConflictRecord(col, &cf, b.ID)
		recordConflict(rep, cf)
	}
	if len(ops) == 0 {
		return nil
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			p, ok := byOp[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				_ = a.dropPendingDelete(col, p.UID)
				a.resolveDeleteConflictRecords(col, p.UID, "server")
				a.clearDeletedRecord(b, p.Type, p.UID)
			case syncing.StatusConflict:
				rep.Conflicts++
				rep.Errors = append(rep.Errors, Tf("删除冲突：%s 在删除前被改过", conflictName(p.Name, p.UID)))
				cf := syncConflict{
					Kind: p.Type, UID: p.UID, Name: conflictName(p.Name, p.UID),
					Reason: T("删除前这条被别人改过"), Delete: true,
				}
				a.persistConflictRecord(col, &cf, b.ID)
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, Tf("删除被拒绝：%s %s", conflictName(p.Name, p.UID), res.Reason))
			}
		}
		// The push reply's cursor also covers concurrent changes from other
		// devices that this client never pulled. Advancing the pull cursor
		// here would skip them on the next pull, so only a pull moves it.
	})
}

// clearDeletedRecord drops the pushed hashes and revision of an item the
// server confirmed deleted, per entity type's bookkeeping keys.
func (a *app) clearDeletedRecord(b *syncBinding, typ, uid string) {
	if b == nil {
		return
	}
	switch typ {
	case syncing.TypeAPI:
		delete(b.Pushed, uid)
	case syncing.TypeDoc:
		delete(b.Pushed, "doc:"+uid)
	case syncing.TypeGroup:
		delete(b.Pushed, "group:"+uid)
	case syncing.TypeVarEnv:
		delete(b.Pushed, "env:"+uid)
	case syncing.TypeVariable:
		delete(b.Pushed, "var:"+uid)
	case syncing.TypeExample:
		delete(b.Pushed, "example:"+uid)
	}
	delete(b.Revs, uid)
}

// syncOpID is the idempotency key of one op. The server keys sync_op by op_id
// alone, not by project, so a constant "<uid>:upsert" makes every later edit of
// the same item look like a retry and be skipped. Hashing the content version
// keeps retries idempotent while making a new edit a new op.
func syncOpID(kind, uid, version string) string {
	sum := sha256.Sum256([]byte(uid + "|" + version))
	return kind + ":" + hex.EncodeToString(sum[:10])
}

// pushGroups sends the folder tree before anything that points at it. Requests
// and documents carry group_uid; the server answers parent_missing when that
// UID has no group yet, so a collection with folders used to push nothing.
func (a *app) pushGroups(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	opIDs := map[string]string{}
	var walk func(folders []*Folder, parent string)
	walk = func(folders []*Folder, parent string) {
		for _, f := range folders {
			if f == nil {
				continue
			}
			if f.UID == "" {
				// A folder without folder.yml (hand-made, docs, dragged in) gets
				// one now so it can be pushed and its items keep a group_uid.
				if uid, err := a.ensureFolderUID(col, f); err == nil {
					f.UID = uid
				}
			}
			if f.UID == "" {
				if len(f.Requests) > 0 || len(f.Docs) > 0 {
					rep.Errors = append(rep.Errors, Tf("分组 %s 缺少 UID，已跳过（其下请求会因 parent_missing 被拒）", f.Name))
				}
				walk(f.Children, parent)
				continue
			}
			key := "group:" + f.UID
			hash := syncVarHash(f.UID, f.Name, f.Path, parent, strconv.Itoa(f.Seq))
			hashes[key] = hash
			if b.Pushed[key] != hash {
				if rep.skipVersionlessPull(b, f.UID) {
					rep.Skipped++
					walk(f.Children, f.UID)
					continue
				}
				p, _ := json.Marshal(syncing.Payload{Title: f.Name, PID: parent, Priority: f.Seq})
				id := syncOpID("group", f.UID, hash)
				opIDs[id] = f.UID
				ops = append(ops, syncing.Op{
					OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeGroup, UID: f.UID,
					BaseRev: b.Revs[f.UID], Payload: p,
				})
			}
			walk(f.Children, f.UID)
		}
	}
	walk(col.Folders, "")
	if len(ops) == 0 {
		return nil
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			uid, ok := opIDs[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed["group:"+uid] = hashes["group:"+uid]
				if res.ItemRev > 0 {
					b.Revs[uid] = res.ItemRev
				}
			case syncing.StatusConflict:
				rep.Conflicts++
				rep.Errors = append(rep.Errors, T("分组冲突：")+uid+" "+(res.Reason))
				f := findFolderByUID(col, uid)
				cf := syncConflict{Kind: syncing.TypeGroup, UID: uid, Reason: res.Reason, ServerRev: res.ItemRev}
				if f != nil {
					cf.Name = conflictName(f.Name, uid)
					parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f.Path)))
					if parent == "." {
						parent = ""
					}
					if lb, lerr := json.Marshal(syncing.Payload{Title: f.Name, PID: folderUIDForPath(col, parent), Priority: f.Seq}); lerr == nil {
						cf.Local = prettyJSON(lb)
					}
				}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = prettyJSON(res.Server)
				a.persistConflictRecord(col, &cf, b.ID)
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, T("分组被拒绝：")+uid+" "+(res.Reason))
			}
		}
		// The push reply's cursor also covers concurrent changes from other
		// devices that this client never pulled. Advancing the pull cursor
		// here would skip them on the next pull, so only a pull moves it.
	})
}

// ensureFolderUID writes a folder.yml for a folder that has none and returns
// its uid, so a directory created outside the app still syncs as a group.
func (a *app) ensureFolderUID(col *collection, f *folder) (string, error) {
	if col == nil || col.Dir == "" || f == nil || f.Path == "" {
		return "", errors.New("no folder")
	}
	dir := filepath.Join(col.Dir, filepath.FromSlash(f.Path))
	if err := ensureFolderMeta(dir, f.Name, f.Seq); err != nil {
		return "", err
	}
	ff, err := explorer.ReadFolder(filepath.Join(dir, "folder.yml"))
	if err != nil {
		return "", err
	}
	return ff.Meta.UID, nil
}

// pushLocal sends requests whose content changed since the last push. Deletes
// are not inferred: a request missing locally may simply never have been
// pulled on this machine, and a wrong tombstone destroys server data.
func (a *app) pushLocal(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	byUID := map[string]*Request{}
	opIDs := map[string]string{}
	for _, r := range allRequests(col) {
		if r.UID == "" {
			r.UID = newPackageUID("request")
			if err := saveRequest(col, r); err != nil {
				rep.Errors = append(rep.Errors, "写入 UID 失败："+err.Error())
				continue
			}
		}
		hash := syncRequestHash(r)
		hashes[r.UID] = hash
		byUID[r.UID] = r
		if b.Pushed[r.UID] == hash {
			continue
		}
		if rep.skipConflict(syncing.TypeAPI, r.UID) || rep.skipVersionlessPull(b, r.UID) {
			rep.Skipped++
			continue
		}
		payload, err := syncPayloadFor(col, r)
		if err != nil {
			rep.Errors = append(rep.Errors, r.Name+"："+err.Error())
			continue
		}
		id := syncOpID("api", r.UID, hash)
		opIDs[id] = r.UID
		ops = append(ops, syncing.Op{
			OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeAPI, UID: r.UID,
			BaseRev: b.Revs[r.UID], Payload: payload,
		})
	}
	if len(ops) == 0 {
		return nil
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			uid, ok := opIDs[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed[uid] = hashes[uid]
				if res.ItemRev > 0 {
					b.Revs[uid] = res.ItemRev
				}
				a.saveRequestBaseline(col, b.ID, byUID[uid])
			case syncing.StatusConflict:
				rep.Conflicts++
				r := byUID[uid]
				cf := syncConflict{Kind: syncing.TypeAPI, UID: uid, Reason: res.Reason, ServerRev: res.ItemRev}
				if r != nil {
					cf.Name = conflictName(r.Name, uid)
					if payload, perr := syncPayloadFor(col, r); perr == nil {
						cf.Local = prettyJSON(payload)
					}
				}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = prettyJSON(res.Server)
				// Keep the local edit before the next pull overwrites the file; the
				// copy is per source so two sources cannot clobber each other's.
				if r != nil {
					if path, cerr := saveConflictCopy(col, r, b.ID); cerr == nil {
						cf.Copy = path
						a.persistConflictRecord(col, &cf, b.ID)
						rep.Errors = append(rep.Errors, Tf("冲突：%s %s（本地副本 %s）", uid, res.Reason, path))
						recordConflict(rep, cf)
						continue
					}
				}
				a.persistConflictRecord(col, &cf, b.ID)
				rep.Errors = append(rep.Errors, T("冲突：")+uid+" "+(res.Reason))
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, "拒绝："+uid+" "+(res.Reason))
			}
		}
		// A conflict means the server version was not applied locally. Moving the
		// cursor past it would make the next pull skip that change and leave the
		// stale local file in place, so the conflict keeps the cursor where it was.
		// The push reply's cursor also covers concurrent changes from other
		// devices that this client never pulled. Advancing the pull cursor
		// here would skip them on the next pull, so only a pull moves it.
	})
}

// pushExamples uploads saved responses after their requests. The example UID
// is the server identity; the request's uid is the parent. Deletions are not
// inferred here: they travel through the pending-delete list in pushDeletes.
func (a *app) pushExamples(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	var ops []syncing.Op
	hashes := map[string]string{}
	opKeys := map[string]string{}
	for _, r := range allRequests(col) {
		if r == nil || r.UID == "" {
			continue
		}
		for _, ex := range loadResponseExamples(col, r) {
			if ex.UID == "" {
				continue
			}
			key := "example:" + ex.UID
			hash := syncVarHash(ex.UID, ex.Name, ex.Body, strconv.Itoa(ex.Status), ex.ContentType, strconv.Itoa(ex.Seq))
			hashes[key] = hash
			if b.Pushed[key] == hash {
				continue
			}
			if rep.skipVersionlessPull(b, ex.UID) {
				rep.Skipped++
				continue
			}
			p, err := json.Marshal(syncing.Payload{
				APIUID: r.UID, Name: ex.Name, Sample: ex.Body,
				Status: ex.Status, ContentType: ex.ContentType, Seq: ex.Seq,
			})
			if err != nil {
				continue
			}
			id := syncOpID("example", ex.UID, hash)
			opKeys[id] = key
			ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeExample, UID: ex.UID,
				BaseRev: b.Revs[ex.UID], Payload: p})
		}
	}
	if len(ops) == 0 {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			key, ok := opKeys[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				if hash := hashes[key]; hash != "" {
					b.Pushed[key] = hash
					if uid, cut := strings.CutPrefix(key, "example:"); cut && res.ItemRev > 0 {
						b.Revs[uid] = res.ItemRev
					}
				} else if uid, cut := strings.CutPrefix(key, "example:"); cut {
					// A delete clears its uploaded record only after the server
					// accepted it; a failed or rejected delete must be retried.
					delete(b.Pushed, key)
					delete(b.Revs, uid)
				}
			case syncing.StatusConflict:
				rep.Conflicts++
				rep.Errors = append(rep.Errors, T("响应示例冲突：")+key+" "+res.Reason)
				uid := strings.TrimPrefix(key, "example:")
				cf := syncConflict{Kind: syncing.TypeExample, UID: uid, Name: uid, Reason: res.Reason, ServerRev: res.ItemRev}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = prettyJSON(res.Server)
				a.persistConflictRecord(col, &cf, b.ID)
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, "响应示例被拒绝："+key+" "+res.Reason)
			}
		}
		// The push reply's cursor also covers concurrent changes from other
		// devices that this client never pulled. Advancing the pull cursor
		// here would skip them on the next pull, so only a pull moves it.
	})
}

// pushVariables sends environments and their variables. Secret values are
// encrypted with the sync passphrase; without it they are skipped, never sent
// as plaintext. Variable pushes are not dirty-checked by hash: the count is
// small and the server's upsert is idempotent.
func (a *app) pushVariables(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if len(col.Envs) == 0 {
		return nil
	}
	var vault *syncing.Vault
	if a.syncPassphrase != "" {
		vault = syncing.NewVault(a.syncPassphrase)
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	opKeys := map[string]string{}
	type envVarOp struct {
		envName, varName, uid string
	}
	varOps := map[string]envVarOp{}
	skippedSecret := false
	for _, name := range col.EnvOrder {
		env := col.Envs[name]
		if env == nil {
			continue
		}
		if env.UID == "" {
			env.UID = newPackageUID("env")
			if err := saveEnvironment(col, env); err != nil {
				rep.Errors = append(rep.Errors, "写入环境 UID 失败："+err.Error())
				continue
			}
		}
		envKey := "env:" + env.UID
		envHash := syncVarHash(env.Name)
		hashes[envKey] = envHash
		if b.Pushed[envKey] != envHash {
			if !rep.skipVersionlessPull(b, env.UID) {
				envPayload, _ := json.Marshal(syncing.Payload{Name: env.Name})
				id := syncOpID("env", env.UID, envHash)
				opKeys[id] = envKey
				ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeVarEnv, UID: env.UID,
					BaseRev: b.Revs[env.UID], Payload: envPayload})
			} else {
				rep.Skipped++
			}
		}
		for i := range env.Vars {
			v := env.Vars[i]
			if !v.Enabled || v.Name == "" {
				continue
			}
			value := v.Value
			plain := env.DisplayValue(i)
			if v.Secret {
				if vault == nil {
					skippedSecret = true
					continue
				}
				sealed, err := vault.Encrypt(plain)
				if err != nil {
					rep.Errors = append(rep.Errors, "加密变量 "+v.Name+" 失败："+err.Error())
					continue
				}
				value = sealed
			}
			// The dirty check hashes the plaintext, never the ciphertext: the
			// ciphertext changes on every encryption because of its salt.
			varHash := scopeVarHash(KV{Name: v.Name, Value: plain, Description: v.Description, Enabled: v.Enabled, Secret: v.Secret})
			varKey := "var:" + env.UID + ":" + v.Name
			hashes[varKey] = varHash
			if b.Pushed[varKey] == varHash {
				continue
			}
			uid := strings.TrimSpace(v.UID)
			if uid == "" {
				uid = env.UID + ":" + v.Name
			}
			if rep.skipVersionlessPull(b, uid) {
				rep.Skipped++
				continue
			}
			enabled := v.Enabled
			p, _ := json.Marshal(syncing.Payload{
				EnvUID: env.UID, Name: v.Name, Value: value, Secret: v.Secret,
				Description: v.Description, Enabled: &enabled, Scope: syncing.VarScopeProject,
			})
			id := syncOpID("var", uid, varHash)
			opKeys[id] = varKey
			varOps[id] = envVarOp{envName: name, varName: v.Name, uid: uid}
			ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeVariable, UID: uid,
				BaseRev: b.Revs[uid], Payload: p})
		}
	}
	if skippedSecret {
		rep.Errors = append(rep.Errors, T("未设置同步口令，secret 变量已跳过"))
	}
	if len(ops) == 0 {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			key, ok := opKeys[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed[key] = hashes[key]
				// The revision of an environment or a variable is keyed by the same
				// uid the pull reports, so the next push carries a base_rev the
				// server accepts instead of overwriting a teammate's edit.
				if info, ok := varOps[res.OpID]; ok {
					revUID := info.uid
					if res.UID != "" && res.UID != info.uid {
						if a.adoptEnvVarUID(col, info.envName, info.varName, res.UID) == nil {
							revUID = res.UID
						}
					}
					if res.UID != "" {
						revUID = res.UID
					}
					if res.ItemRev > 0 {
						b.Revs[revUID] = res.ItemRev
					}
					continue
				}
				if res.ItemRev > 0 {
					switch {
					case strings.HasPrefix(key, "var:"):
						b.Revs[strings.TrimPrefix(key, "var:")] = res.ItemRev
					case strings.HasPrefix(key, "env:"):
						b.Revs[strings.TrimPrefix(key, "env:")] = res.ItemRev
					}
				}
			case syncing.StatusConflict:
				rep.Conflicts++
				rep.Errors = append(rep.Errors, T("变量冲突：")+key+" "+res.Reason)
				cf := syncConflict{UID: key, Name: strings.TrimPrefix(strings.TrimPrefix(key, "var:"), "env:"), Reason: res.Reason, ServerRev: res.ItemRev}
				if info, ok := varOps[res.OpID]; ok {
					cf.Kind, cf.UID, cf.Name = syncing.TypeVariable, info.uid, info.varName
				} else if strings.HasPrefix(key, "env:") {
					cf.Kind, cf.UID = syncing.TypeVarEnv, strings.TrimPrefix(key, "env:")
					if env := environmentByUID(col, cf.UID); env != nil {
						cf.Name, cf.Local = env.Name, env.Name
					}
				} else {
					cf.Kind = syncing.TypeVariable
					if rest := strings.TrimPrefix(key, "var:"); rest != key {
						cf.UID = rest
					}
				}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = prettyJSON(res.Server)
				a.persistConflictRecord(col, &cf, b.ID)
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, "变量被拒绝："+key+" "+res.Reason)
			}
		}
	})
}

// adoptEnvVarUID records the server's canonical ext_uid on an environment
// variable row after the server reused a Web-created row of the same name.
func (a *app) adoptEnvVarUID(col *collection, envName, varName, uid string) error {
	env := col.Envs[envName]
	if env == nil {
		return nil
	}
	for i := range env.Vars {
		if env.Vars[i].Name == varName {
			if env.Vars[i].UID == uid {
				return nil
			}
			env.Vars[i].UID = uid
			return saveEnvironment(col, env)
		}
	}
	return nil
}

// docFolderUID resolves a document's folder to its group uid, creating a
// missing folder.yml on the way so a plain directory (docs or hand-made)
// syncs under its own group instead of "未分组".
func (a *app) docFolderUID(col *collection, folderPath string) string {
	return folderUIDForPath(col, folderPath)
}

// pushDocs sends markdown documents. DocSeq rides along because ordering is
// part of the document: a teammate who reorders a chapter expects the same
// order after pulling.
func (a *app) pushDocs(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	byUID := map[string]*mdDoc{}
	opIDs := map[string]string{}
	for _, d := range allDocs(col) {
		if docSyncUID(d) == "" {
			// No frontmatter uid: the ID is a relative path. Sync addresses
			// documents by uid, and inventing one here would need a file rewrite
			// that the next save performs anyway.
			continue
		}
		folderUID := a.docFolderUID(col, d.Folder)
		hash := syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
		key := "doc:" + d.ID
		hashes[key] = hash
		byUID[d.ID] = d
		if b.Pushed[key] == hash {
			continue
		}
		if rep.skipConflict(syncing.TypeDoc, d.ID) || rep.skipVersionlessPull(b, d.ID) {
			rep.Skipped++
			continue
		}
		p, err := json.Marshal(syncing.Payload{
			Title: d.Name, Name: d.Name, Content: d.Content, DocSeq: d.Seq,
			GroupUID: folderUID,
		})
		if err != nil {
			continue
		}
		id := syncOpID("doc", d.ID, hash)
		opIDs[id] = d.ID
		ops = append(ops, syncing.Op{OpID: id, Op: syncing.OpUpsert, Type: syncing.TypeDoc, UID: d.ID,
			BaseRev: b.Revs[d.ID], Payload: p})
	}
	if len(ops) == 0 {
		return nil
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	return pushBatches(cl, b.ProjectID, ops, func(resp *syncing.PushResp, _ []syncing.Op) {
		for _, res := range resp.Results {
			uid, ok := opIDs[res.OpID]
			if !ok {
				continue
			}
			switch res.Status {
			case syncing.StatusOK:
				rep.Pushed++
				b.Pushed["doc:"+uid] = hashes["doc:"+uid]
				if res.ItemRev > 0 {
					b.Revs[uid] = res.ItemRev
				}
				a.saveDocBaseline(col, b.ID, byUID[uid])
			case syncing.StatusConflict:
				rep.Conflicts++
				d := byUID[uid]
				cf := syncConflict{Kind: syncing.TypeDoc, UID: uid, Reason: res.Reason, ServerRev: res.ItemRev}
				if d != nil {
					cf.Name = conflictName(d.Name, uid)
					cf.Local = d.Content
				}
				_ = json.Unmarshal(res.Server, &cf.Payload)
				cf.Server = cf.Payload.Content
				if d != nil {
					if path, cerr := saveDocConflictCopy(col, d, b.ID); cerr == nil {
						cf.Copy = path
						a.persistConflictRecord(col, &cf, b.ID)
						rep.Errors = append(rep.Errors, Tf("文档冲突：%s %s（本地副本 %s）", uid, res.Reason, path))
						recordConflict(rep, cf)
						continue
					}
				}
				a.persistConflictRecord(col, &cf, b.ID)
				rep.Errors = append(rep.Errors, T("文档冲突：")+uid+" "+(res.Reason))
				recordConflict(rep, cf)
			case syncing.StatusRejected:
				rep.Rejected++
				rep.Errors = append(rep.Errors, "文档被拒绝："+uid+" "+(res.Reason))
			}
		}
		// The push reply's cursor also covers concurrent changes from other
		// devices that this client never pulled. Advancing the pull cursor
		// here would skip them on the next pull, so only a pull moves it.
	})
}

// syncPushBatchLimit caps how many ops go in one push request (R9). A large
// category is split into sequential batches: a failure or timeout resends only
// the unfinished batch, and op ids keep every retry idempotent on the server.
var syncPushBatchLimit = 100

// syncPushBatchBytes caps the approximate payload bytes per batch so a few
// large documents cannot form an oversized request. A single op larger than the
// cap still goes out alone.
var syncPushBatchBytes = 2 << 20

// pushBatches sends ops in chunks bounded by op count and payload size. apply
// runs once per successful batch with that batch's response and ops.
func pushBatches(cl *syncing.Client, projectID uint64, ops []syncing.Op, apply func(resp *syncing.PushResp, batch []syncing.Op)) error {
	for start := 0; start < len(ops); {
		end := start
		size := 0
		for end < len(ops) && end-start < syncPushBatchLimit {
			n := len(ops[end].Payload) + len(ops[end].OpID) + 64
			if end > start && syncPushBatchBytes > 0 && size+n > syncPushBatchBytes {
				break
			}
			size += n
			end++
		}
		if end == start {
			end = start + 1
		}
		batch := ops[start:end]
		resp, err := cl.Push(&syncing.PushReq{ProjectID: projectID, Ops: batch})
		if err != nil {
			return err
		}
		apply(resp, batch)
		start = end
	}
	return nil
}
