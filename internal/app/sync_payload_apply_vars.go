package app

// 同步负载里的环境变量、变量与公共默认：按作用域写进对应文件，删除按 Scope
// 或 uid 定位。全量实体的落地见 sync_payload_apply.go。

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// applySyncEnv creates, renames or deletes an environment.
func (a *app) applySyncEnv(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if it.Op == syncing.OpDelete || it.Deleted {
		return a.applySyncEnvDelete(col, it, rep, b)
	}
	if _, pending := a.pendingDeleteOf(col, it.UID); pending {
		rep.Skipped++
		return nil
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil
	}
	for _, env := range col.Envs {
		if env.UID == it.UID {
			if env.Name != name {
				// Rename on disk too: writing the old file under the new map
				// key left both dev.yml and prod.yml on disk, so the next
				// reload brought the old environment back alongside the new.
				oldName := env.Name
				env.Name = name
				if err := renameEnvironment(col, oldName, name); err != nil {
					env.Name = oldName
					// A colliding name falls back to the in-memory map only; the
					// file on disk stays where it was.
					return err
				}
				a.envNames[envKey(col)] = name
				// The renamed env keeps its secrets file; save re-seals rows.
				env.UID = it.UID
				if err := saveEnvironment(col, env); err != nil {
					return err
				}
				recordEnvPushed(b, it.UID, name)
				return nil
			}
			if err := saveEnvironment(col, env); err != nil {
				return err
			}
			recordEnvPushed(b, it.UID, name)
			return nil
		}
	}
	env := &environment{Name: name, UID: it.UID, Secrets: map[string]string{}}
	col.Envs[name] = env
	col.EnvOrder = append(col.EnvOrder, name)
	if a.envNames == nil {
		a.envNames = map[string]string{}
	}
	a.envNames[envKey(col)] = name
	if err := saveEnvironment(col, env); err != nil {
		return err
	}
	recordEnvPushed(b, it.UID, name)
	return nil
}

// recordEnvPushed records a pulled environment in the push baseline so the
// next push does not re-send it and a local rename is detected as dirty.
func recordEnvPushed(b *syncBinding, uid, name string) {
	if b == nil || uid == "" {
		return
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	b.Pushed["env:"+uid] = syncVarHash(name)
}

// applySyncEnvDelete deletes an environment the server deleted, clearing the
// pending intent and per-variable bookkeeping of everything it contained.
func (a *app) applySyncEnvDelete(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	var env *environment
	for _, e := range col.Envs {
		if e.UID == it.UID {
			env = e
			break
		}
	}
	if env == nil {
		_ = a.dropPendingDelete(col, it.UID)
		a.clearDeletedRecord(b, syncing.TypeVarEnv, it.UID)
		rep.Skipped++
		return nil
	}
	for _, v := range env.Vars {
		if v.Name == "" {
			continue
		}
		uid := env.UID + ":" + v.Name
		_ = a.dropPendingDelete(col, uid)
		a.clearDeletedRecord(b, syncing.TypeVariable, uid)
	}
	_ = a.dropPendingDelete(col, it.UID)
	a.clearDeletedRecord(b, syncing.TypeVarEnv, it.UID)
	if err := deleteEnvironment(col, env.Name); err != nil {
		return err
	}
	if a.envNames[envKey(col)] == env.Name {
		a.envNames[envKey(col)] = ""
		if len(col.EnvOrder) > 0 {
			a.envNames[envKey(col)] = col.EnvOrder[0]
		}
	}
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncVariable upserts one variable into its bucket, routed by Scope:
// request (scope=1 + api_uid) → request file; collection (scope=2 + empty
// env_uid) → opencollection.yml scope block; environment (scope=2 + env_uid);
// folder (scope=3 + group_uid) → folder.yml scope block.
// Secret values arrive as ciphertext and are decrypted with the sync passphrase;
// without a passphrase the local value is left untouched.
func (a *app) applySyncVariable(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if it.Op == syncing.OpDelete || it.Deleted {
		return a.applySyncVariableDelete(col, it, p, rep, b)
	}
	if _, pending := a.pendingDeleteOf(col, it.UID); pending {
		rep.Skipped++
		return nil
	}
	// The server may hide a value this token has no plaintext permission for
	// (Redacted). Never overwrite a local value with an empty placeholder.
	if p.Redacted {
		rep.Skipped++
		return nil
	}
	switch p.Scope {
	case syncing.VarScopeRequest:
		return a.applyRequestVariable(col, it, p, rep, b)
	case syncing.VarScopeFolder:
		if p.GroupUID == "" {
			rep.Skipped++
			return nil
		}
		return a.applyFolderVariable(col, it, p, rep, b)
	case syncing.VarScopeProject:
		if p.EnvUID == "" {
			return a.applyCollectionVariable(col, it, p, rep, b)
		}
	default:
		rep.Skipped++
		return nil
	}
	// Environment-scoped project variable.
	var env *environment
	for _, e := range col.Envs {
		if e.UID == p.EnvUID {
			env = e
			break
		}
	}
	if env == nil {
		rep.Skipped++
		return nil
	}
	value, ok := a.syncedVarValue(p, p.Value, rep)
	if !ok {
		rep.Skipped++
		return nil
	}
	// A secret's plaintext lives in env.Secrets (the .secrets.yml side) and is
	// mirrored into the row's Value so the editor and push see the same value;
	// saveEnvironment re-seals it and writes "" to the main file.
	if p.Secret {
		if env.Secrets == nil {
			env.Secrets = map[string]string{}
		}
		env.Secrets[p.Name] = value
	}
	enabled := p.Enabled == nil || *p.Enabled
	for i := range env.Vars {
		if env.Vars[i].Name == p.Name {
			env.Vars[i].Value = value
			env.Vars[i].Enabled = enabled
			env.Vars[i].Description = p.Description
			env.Vars[i].Secret = p.Secret
			env.Vars[i].UID = it.UID
			if err := saveEnvironment(col, env); err != nil {
				return err
			}
			rep.Applied++
			recordScopeVarPushed(b, "var:"+env.UID+":"+p.Name, "", KV{
				Name: p.Name, Value: value, Description: p.Description, Enabled: enabled, Secret: p.Secret,
			})
			return nil
		}
	}
	row := KV{UID: it.UID, Name: p.Name, Value: value, Description: p.Description, Enabled: enabled, Secret: p.Secret}
	env.Vars = append(env.Vars, row)
	rep.Applied++
	if err := saveEnvironment(col, env); err != nil {
		return err
	}
	recordScopeVarPushed(b, "var:"+env.UID+":"+p.Name, "", KV{
		Name: p.Name, Value: value, Description: p.Description, Enabled: enabled, Secret: p.Secret,
	})
	return nil
}

// applySyncVariableDelete removes a variable the server deleted. Deletes with a
// payload are routed by Scope; incremental tombstones carry no payload, so the
// uid is looked up in every scoped variable bucket before the environment
// fallback (<envUID>:<name>).
func (a *app) applySyncVariableDelete(col *collection, it syncing.Item, p syncing.Payload, rep *syncReport, b *syncBinding) error {
	uid := it.UID
	switch p.Scope {
	case syncing.VarScopeRequest:
		return a.applyRequestVariableDelete(col, it, p, rep, b)
	case syncing.VarScopeFolder:
		if p.GroupUID != "" || p.Name != "" {
			return a.applyFolderVariableDelete(col, it, p, rep, b)
		}
		if f, name, ok := findFolderVariable(col, uid); ok && f != nil && name != "" {
			return a.applyFolderVariableDelete(col, it, p, rep, b)
		}
		_ = a.dropPendingDelete(col, uid)
		a.clearDeletedRecord(b, syncing.TypeVariable, uid)
		rep.Skipped++
		return nil
	case syncing.VarScopeProject:
		if p.EnvUID == "" {
			return a.applyCollectionVariableDelete(col, it, p, rep, b)
		}
	case 0:
		// Incremental delete without payload: locate the bucket by uid.
		if f, name, ok := findFolderVariable(col, uid); ok && f != nil && name != "" {
			return a.applyFolderVariableDelete(col, it, p, rep, b)
		}
		if _, ok := findCollectionVariable(col, uid); ok {
			return a.applyCollectionVariableDelete(col, it, p, rep, b)
		}
		if _, _, ok := findRequestVariable(col, uid); ok {
			return a.applyRequestVariableDelete(col, it, p, rep, b)
		}
	default:
		rep.Skipped++
		return nil
	}
	// Environment-scoped variable (scope=2 with env_uid, or scope=0 fallback).
	if !strings.Contains(uid, ":") {
		_ = a.dropPendingDelete(col, uid)
		a.clearDeletedRecord(b, syncing.TypeVariable, uid)
		rep.Skipped++
		return nil
	}
	envUID, varName := "", ""
	if p.EnvUID != "" {
		envUID = p.EnvUID
	}
	if i := strings.IndexByte(uid, ':'); i >= 0 {
		if envUID == "" {
			envUID = uid[:i]
		}
		varName = uid[i+1:]
	}
	if p.Name != "" {
		varName = p.Name
	}
	_ = a.dropPendingDelete(col, uid)
	a.clearDeletedRecord(b, syncing.TypeVariable, uid)
	if envUID == "" || varName == "" {
		rep.Skipped++
		return nil
	}
	var env *environment
	for _, e := range col.Envs {
		if e.UID == envUID {
			env = e
			break
		}
	}
	if env == nil {
		rep.Skipped++
		return nil
	}
	vars := make([]KV, 0, len(env.Vars))
	found := false
	for _, v := range env.Vars {
		if v.Name == varName {
			found = true
			continue
		}
		vars = append(vars, v)
	}
	delete(env.Secrets, varName)
	if !found {
		rep.Skipped++
		return nil
	}
	env.Vars = vars
	if err := saveEnvironment(col, env); err != nil {
		return err
	}
	rep.Deleted++
	return nil
}

// applySyncDefaults mirrors the project's shared request defaults. The server
// is authoritative: this build never pushes them back, because merging two
// independently edited header lists has no obvious correct answer and a wrong
// merge silently changes every request in the project.
func (a *app) applySyncDefaults(col *collection, p syncing.Payload) error {
	if col == nil || col.Dir == "" {
		return errors.New(T("集合没有目录"))
	}
	raw := strings.TrimSpace(p.Defaults)
	var d *explorer.Defaults
	if raw != "" {
		var parsed explorer.Defaults
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return fmt.Errorf(T("公共参数解析失败：%w"), err)
		}
		d = &parsed
	}
	path := filepath.Join(col.Dir, "opencollection.yml")
	mf, err := explorer.ReadManifest(path)
	if err != nil {
		return fmt.Errorf(T("读 opencollection.yml: %w"), err)
	}
	mf.Defaults = d
	version := col.Version
	if version == "" {
		version = "1.0.0"
	}
	if err := explorer.WriteManifest(path, mf, version); err != nil {
		return err
	}
	// Mirror the change into memory, including the clear case: a teammate
	// deleting a default header must stop it from being sent here too.
	col.DefaultHeaders = nil
	col.DefaultAuth = nil
	if d != nil {
		col.DefaultHeaders = toKVs(d.Headers)
		if au := d.Auth; au != nil {
			col.DefaultAuth = &authDefaults{Type: au.Type, User: au.Username, Pass: au.Password, Token: au.Token, Key: au.Key, Value: au.Value, In: au.In}
		}
	}
	setRequestDefaults(col)
	return nil
}

// setRequestDefaults replaces (not merges) the inherited defaults on every
// request, so clearing them locally clears them everywhere.
func setRequestDefaults(col *collection) {
	apply := func(r *Request) {
		r.DefaultHeaders = col.DefaultHeaders
		r.DefaultAuth = col.DefaultAuth
	}
	var walk func(*folder)
	walk = func(f *folder) {
		for _, r := range f.Requests {
			apply(r)
		}
		for _, ch := range f.Children {
			walk(ch)
		}
	}
	for _, f := range col.Folders {
		walk(f)
	}
	for _, r := range col.Requests {
		apply(r)
	}
}
