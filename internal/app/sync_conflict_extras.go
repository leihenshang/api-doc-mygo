package app

// 变量 / 环境 / 分组 / 响应示例冲突的解决：这四类没有独立可编辑的文件，
// 但服务端拒绝时会回传当前版本（Payload 已随冲突记录落盘）。只要拿到了
// 服务端版本，就允许「用服务端」直接写回本地、「用我的」以 base_rev=0
// 覆盖服务端，避免这些冲突每轮重复、永久阻塞同步。拿不到服务端版本的旧
// 记录仍维持原提示（去对应面板核对后重新同步）。

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"api-doc-mygo/internal/syncing"
)

// conflictResolvable reports whether a conflict of a non-file kind carries a
// server payload that can be written back locally or pushed over.
func conflictResolvable(cf syncConflict) bool {
	switch cf.Kind {
	case syncing.TypeVariable, syncing.TypeVarEnv, syncing.TypeGroup, syncing.TypeExample:
	default:
		return false
	}
	return strings.TrimSpace(cf.Server) != "" || payloadUsable(cf.Payload) ||
		strings.TrimSpace(cf.Payload.Title+cf.Payload.Name+cf.Payload.Value+cf.Payload.Sample) != ""
}

// conflictLocalOpForExtras builds the push that overrides the server with the
// local value for a non-file conflict (base_rev 0 = forced overwrite).
func (a *app) conflictLocalOpForExtras(col *collection, cf syncConflict) (syncing.Op, string, string, error) {
	switch cf.Kind {
	case syncing.TypeVarEnv:
		env := environmentByUID(col, cf.UID)
		if env == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这个环境，请重新拉取"))
		}
		hash := syncVarHash(env.Name)
		p, err := json.Marshal(syncing.Payload{Name: env.Name})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		return syncing.Op{
			OpID: syncOpID("env", env.UID, hash+"|override"), Op: syncing.OpUpsert, Type: syncing.TypeVarEnv,
			UID: env.UID, BaseRev: 0, Payload: p,
		}, "env:" + env.UID, hash, nil
	case syncing.TypeVariable:
		uid, envName, varName, ok := locateEnvVarForConflict(col, cf.UID, cf.Name)
		if !ok {
			return syncing.Op{}, "", "", errText(T("本地已找不到这个变量，请重新拉取"))
		}
		v := findEnvVarRow(col, envName, varName)
		if v == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这个变量，请重新拉取"))
		}
		plain := v.Value
		if v.Secret {
			if env := col.Envs[envName]; env != nil {
				plain = env.DisplayValue(indexOfEnvVar(env, varName))
			}
		}
		hash := scopeVarHash(KV{Name: v.Name, Value: plain, Description: v.Description, Enabled: v.Enabled, Secret: v.Secret})
		enabled := v.Enabled
		secretValue := plain
		if v.Secret {
			secretValue = v.Value
		}
		p, err := json.Marshal(syncing.Payload{
			Scope: syncing.VarScopeProject, EnvUID: envUIDByName(col, envName), Name: v.Name,
			Value: secretValue, Secret: v.Secret, Description: v.Description, Enabled: &enabled,
		})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		return syncing.Op{
			OpID: syncOpID("var", uid, hash+"|override"), Op: syncing.OpUpsert, Type: syncing.TypeVariable,
			UID: uid, BaseRev: 0, Payload: p,
		}, "var:" + envUIDByName(col, envName) + ":" + v.Name, hash, nil
	case syncing.TypeGroup:
		f := findFolderByUID(col, cf.UID)
		if f == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这个分组，请重新拉取"))
		}
		parent := filepathParentSlash(f.Path)
		pid := folderUIDForPath(col, parent)
		hash := syncVarHash(f.UID, f.Name, f.Path, pid, strconv.Itoa(f.Seq))
		p, err := json.Marshal(syncing.Payload{Title: f.Name, PID: pid, Priority: f.Seq})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		return syncing.Op{
			OpID: syncOpID("group", f.UID, hash+"|override"), Op: syncing.OpUpsert, Type: syncing.TypeGroup,
			UID: f.UID, BaseRev: 0, Payload: p,
		}, "group:" + f.UID, hash, nil
	case syncing.TypeExample:
		uid := cf.UID
		r, ex := findResponseExampleByUID(col, uid)
		if ex == nil || r == nil {
			return syncing.Op{}, "", "", errText(T("本地已找不到这个响应示例，请重新拉取"))
		}
		hash := syncVarHash(uid, ex.Name, ex.Body, strconv.Itoa(ex.Status), ex.ContentType, strconv.Itoa(ex.Seq))
		p, err := json.Marshal(syncing.Payload{
			APIUID: r.UID, Name: ex.Name, Sample: ex.Body, Status: ex.Status,
			ContentType: ex.ContentType, Seq: ex.Seq,
		})
		if err != nil {
			return syncing.Op{}, "", "", err
		}
		return syncing.Op{
			OpID: syncOpID("example", uid, hash+"|override"), Op: syncing.OpUpsert, Type: syncing.TypeExample,
			UID: uid, BaseRev: 0, Payload: p,
		}, "example:" + uid, hash, nil
	}
	return syncing.Op{}, "", "", errText(T("该类型不能单独推送"))
}

// applyServerValueForExtras writes the server payload from a non-file conflict
// into the local collection and records the adopted revision/baseline.
func (a *app) applyServerValueForExtras(col *collection, rec conflictRecord) bool {
	cf := rec.toSyncConflict()
	rep := syncReport{}
	b := col.Binding
	switch cf.Kind {
	case syncing.TypeVarEnv:
		it := syncing.Item{Type: syncing.TypeVarEnv, UID: cf.UID, Op: syncing.OpUpsert, Payload: rawPayload(cf.Payload)}
		if err := a.applySyncEnv(col, it, &rep, &b); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return false
		}
	case syncing.TypeVariable:
		it := syncing.Item{Type: syncing.TypeVariable, UID: cf.UID, Op: syncing.OpUpsert, Payload: rawPayload(cf.Payload)}
		if err := a.applySyncVariable(col, it, &rep, &b); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return false
		}
	case syncing.TypeGroup:
		it := syncing.Item{Type: syncing.TypeGroup, UID: cf.UID, Op: syncing.OpUpsert, Payload: rawPayload(cf.Payload)}
		if err := a.applySyncGroup(col, it, &rep, &b); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return false
		}
	case syncing.TypeExample:
		it := syncing.Item{Type: syncing.TypeExample, UID: cf.UID, Op: syncing.OpUpsert, Payload: rawPayload(cf.Payload)}
		if err := a.applySyncExample(col, it, &rep, &b); err != nil {
			a.setStatus(T("写入服务端版本失败：")+err.Error(), true)
			return false
		}
	default:
		return false
	}
	if !a.flushDeferredScopeSaves(col, &rep) {
		a.setStatus(T("写入服务端版本失败：")+strings.Join(rep.Errors, T("；")), true)
		return false
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	if rec.ServerRev > 0 {
		b.Revs[cf.UID] = rec.ServerRev
	}
	if err := a.setSyncBinding(col, b); err != nil {
		a.setStatus(T("保存绑定失败：")+err.Error(), true)
		return false
	}
	a.reloadCollectionQuiet(col)
	return true
}

// rawPayload marshals a conflict's server payload back to JSON bytes.
func rawPayload(p syncing.Payload) json.RawMessage {
	b, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	return b
}

func environmentByUID(col *collection, uid string) *environment {
	if col == nil || uid == "" {
		return nil
	}
	uid = strings.TrimPrefix(uid, "env:")
	for _, env := range col.Envs {
		if env != nil && env.UID == uid {
			return env
		}
	}
	return nil
}

func envUIDByName(col *collection, name string) string {
	if env := col.Envs[name]; env != nil {
		return env.UID
	}
	return ""
}

// locateEnvVarForConflict resolves a variable conflict record's identity to a
// local environment + variable name.
func locateEnvVarForConflict(col *collection, uid, fallbackName string) (resolvedUID, envName, varName string, ok bool) {
	if col == nil {
		return "", "", "", false
	}
	// Old records stored the push key ("var:<envUID>:<name>") as the UID.
	if rest := strings.TrimPrefix(uid, "var:"); rest != uid {
		uid = rest
	}
	if rest := strings.TrimPrefix(uid, "env:"); rest != uid {
		uid = rest
	}
	for _, name := range col.EnvOrder {
		env := col.Envs[name]
		if env == nil {
			continue
		}
		for _, v := range env.Vars {
			if strings.TrimSpace(v.UID) == strings.TrimSpace(uid) && uid != "" {
				return v.UID, name, v.Name, true
			}
		}
	}
	// Fall back to "<envUID>:<name>" (the historical conflict key shape).
	if i := strings.IndexByte(uid, ':'); i > 0 {
		envUID := uid[:i]
		name := uid[i+1:]
		for _, envName := range col.EnvOrder {
			env := col.Envs[envName]
			if env == nil || env.UID != envUID {
				continue
			}
			for _, v := range env.Vars {
				if v.Name == name || (fallbackName != "" && v.Name == fallbackName) {
					return strings.TrimSpace(v.UID), envName, v.Name, true
				}
			}
		}
	}
	return "", "", "", false
}

func findEnvVarRow(col *collection, envName, varName string) *KV {
	env := col.Envs[envName]
	if env == nil {
		return nil
	}
	for i := range env.Vars {
		if env.Vars[i].Name == varName {
			return &env.Vars[i]
		}
	}
	return nil
}

func indexOfEnvVar(env *environment, name string) int {
	if env == nil {
		return -1
	}
	for i := range env.Vars {
		if env.Vars[i].Name == name {
			return i
		}
	}
	return -1
}

func filepathParentSlash(p string) string {
	p = strings.Trim(filepath.ToSlash(p), "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func findResponseExampleByUID(col *collection, uid string) (*Request, *responseExample) {
	if col == nil || uid == "" {
		return nil, nil
	}
	for _, r := range allRequests(col) {
		if r == nil || r.UID == "" {
			continue
		}
		if ex := findResponseExample(col, r, uid); ex != nil {
			cp := *ex
			return r, &cp
		}
	}
	return nil, nil
}

// isFileConflictKind reports whether the conflict kind has its own editable
// file (request / document), which uses the diff-tab resolution path.
func isFileConflictKind(kind string) bool {
	return kind == syncing.TypeAPI || kind == syncing.TypeDoc
}

// conflictLocalOpFor builds the local push for any conflict kind.
func (a *app) conflictLocalOpFor(col *collection, cf syncConflict) (syncing.Op, string, string, error) {
	if isFileConflictKind(cf.Kind) {
		return a.conflictLocalOp(col, cf)
	}
	return a.conflictLocalOpForExtras(col, cf)
}

// useLocalConflictExtras pushes the local value over the server for a non-file
// conflict that arrived with a server payload.
func (a *app) useLocalConflictExtras(col *collection, rec conflictRecord, cf syncConflict) {
	op, key, hash, err := a.conflictLocalOpForExtras(col, cf)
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
		if res.Status != syncing.StatusOK {
			a.setStatus(T("推送被拒绝：")+res.Reason, true)
			return
		}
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
		if dir := conflictRecordDir(col, rec); dir != "" {
			_ = markConflictResolved(dir, rec.ID, "local", rec.UID)
		}
		if i, ok := a.conflictCopyMatch(col, rec); ok {
			a.dropConflict(col, i)
		}
		a.closeConflictTabs(col.Dir, rec.UID, rec.ID)
		a.setStatus(T("已用本地版本覆盖服务端"), false)
		return
	}
}

// useServerConflictExtras writes the server payload into the local collection
// for a non-file conflict and records the adopted revision.
func (a *app) useServerConflictExtras(col *collection, rec conflictRecord, cf syncConflict) {
	if !a.applyServerValueForExtras(col, rec) {
		return
	}
	b := col.Binding
	if cf.ServerRev > 0 {
		if b.Revs == nil {
			b.Revs = map[string]int64{}
		}
		b.Revs[cf.UID] = cf.ServerRev
		_ = a.setSyncBinding(col, b)
	}
	if dir := conflictRecordDir(col, rec); dir != "" {
		_ = markConflictResolved(dir, rec.ID, "server", rec.UID)
	}
	if i, ok := a.conflictCopyMatch(col, rec); ok {
		a.dropConflict(col, i)
	}
	a.closeConflictTabs(col.Dir, rec.UID, rec.ID)
	a.setStatus(T("已采用服务端版本"), false)
}
