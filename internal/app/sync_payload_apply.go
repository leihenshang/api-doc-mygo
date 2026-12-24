package app

// 同步负载落地：把服务端的 group/api/doc/环境变量/变量写到集合目录。

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// osHostname is a variable so tests can pin the device name.
// applySyncItem dispatches one item. Unknown types are counted, not failed:
// a newer server may add entities this build ignores. The binding is what a
// pull needs to tell an untouched local file from one edited since the last
// push, so api and doc items get it.
func (a *app) applySyncItem(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	switch it.Type {
	case syncing.TypeGroup:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncGroupDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			rep.Skipped++
			return nil
		}
		return a.applySyncGroup(col, it)
	case syncing.TypeAPI:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncAPIDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			// Deleted here and not yet confirmed: bringing it back would undo
			// the user's deletion, so the local intent stays in charge.
			rep.Skipped++
			return nil
		}
		return a.applySyncAPI(col, it, rep, b)
	case syncing.TypeDoc:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncDocDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			rep.Skipped++
			return nil
		}
		return a.applySyncDoc(col, it, rep, b)
	case syncing.TypeVarEnv:
		return a.applySyncEnv(col, it, rep, b)
	case syncing.TypeVariable:
		return a.applySyncVariable(col, it, rep, b)
	case syncing.TypeDefaults:
		dp, err := payloadOf(it)
		if err != nil {
			return err
		}
		if err := a.applySyncDefaults(col, dp); err != nil {
			return err
		}
		rep.Applied++
		return nil
	case syncing.TypeExample:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncExampleDelete(col, it, rep, b)
		}
		return a.applySyncExample(col, it, rep)
	default:
		// doc assets are outside this build's sync scope.
		rep.Skipped++
		return nil
	}
}

func payloadOf(it syncing.Item) (syncing.Payload, error) {
	var p syncing.Payload
	if len(it.Payload) == 0 {
		return p, nil
	}
	err := json.Unmarshal(it.Payload, &p)
	return p, err
}

// applySyncGroup creates or updates a folder, addressed by uid so a rename or
// move on the server does not duplicate the tree locally.
func (a *app) applySyncGroup(col *collection, it syncing.Item) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = T("未命名分组")
	}
	if f := findFolderByUID(col, it.UID); f != nil {
		// Follow a rename and a parent change.
		if p.Title != "" && p.Title != f.Name {
			if _, err := renameFolder(col, f, p.Title); err == nil {
				a.reloadCollectionQuiet(col)
			}
		}
		return nil
	}
	parent := ""
	if p.PID != "" {
		if pf := findFolderByUID(col, p.PID); pf != nil {
			parent = pf.Path
		}
	}
	rel, err := createFolderForSync(col, parent, title)
	if err != nil {
		return err
	}
	// Stamp the server's uid onto the new folder.yml, so nested items that
	// reference it resolve on the next pass.
	path := filepath.Join(col.Dir, filepath.FromSlash(rel), "folder.yml")
	ff, err := explorer.ReadFolder(path)
	if err == nil {
		ff.Meta.UID = it.UID
		_ = explorer.WriteFolder(path, ff)
	}
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncGroupDelete removes an empty folder the server deleted. A folder
// that still holds requests, docs or child folders is kept with an error: only
// empty-folder deletions are propagated, and silently wiping local content
// from a pull would be worse than staying visibly out of sync.
func (a *app) applySyncGroupDelete(col *collection, it syncing.Item, rep *syncReport) error {
	f := findFolderByUID(col, it.UID)
	if f == nil {
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	if len(f.Requests) > 0 || len(f.Docs) > 0 || len(f.Children) > 0 {
		rep.Skipped++
		rep.Errors = append(rep.Errors, Tf("分组 %s 在服务器已删除但本地仍非空，已保留本地内容", f.Name))
		return nil
	}
	_ = a.dropPendingDelete(col, it.UID)
	if _, err := deleteFolder(col, f); err != nil {
		return err
	}
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncAPI creates or updates a request. Creation derives the file name
// from the server name; updates keep the local file (the path is the tree's
// identity) and only rewrite content.
//
// An update never overwrites edits this device has not pushed yet: those would
// vanish with no copy anywhere, because a pull is not a conflict. The local
// file stays, and the server's version is saved beside it for a manual merge.
func (a *app) applySyncAPI(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if r := findRequestByUID(col, it.UID); r != nil {
		if !requestDiffers(r, p) {
			// The server version says nothing the local file does not already
			// have: rewriting it would only touch the mtime.
			return nil
		}
		if requestDirty(r, b) {
			return a.keepLocalRequest(col, r, p, b, rep, it.ItemRev)
		}
		if err := a.overwriteRequestFromPayload(col, r, p); err != nil {
			return err
		}
		a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
			Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name, Payload: p, SavedAt: time.Now(),
		})
		rep.Applied++
		a.reloadCollectionQuiet(col)
		return nil
	}
	folder := ""
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil {
			folder = f.Path
		}
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = T("未命名请求")
	}
	r, err := createRequest(col, folder, safeEntryName(name))
	if err != nil {
		return err
	}
	r.UID = it.UID
	if p.Method != "" {
		r.Method = strings.ToUpper(p.Method)
	}
	r.URL = p.URL
	applyLifecycle(r, p.ApiStatus, p.Version, p.DeprecatedAt)
	applyRequestExtra(r, p.Extra)
	if err := saveRequest(col, r); err != nil {
		return err
	}
	a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
		Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name, Payload: p, SavedAt: time.Now(),
	})
	rep.Applied++
	a.reloadCollectionQuiet(col)
	return nil
}

// overwriteRequestFromPayload writes the server's fields into r and saves it. A
// pull does this to a file nobody edited here; the conflict panel does it when
// the user picks the server's side.
func (a *app) overwriteRequestFromPayload(col *collection, r *Request, p syncing.Payload) error {
	if r == nil {
		return nil
	}
	if p.Name != "" {
		r.Name = p.Name
	}
	if p.Method != "" {
		r.Method = strings.ToUpper(p.Method)
	}
	if p.URL != "" {
		r.URL = p.URL
	}
	// Lifecycle is server-owned: copy it down, never push it back.
	applyLifecycle(r, p.ApiStatus, p.Version, p.DeprecatedAt)
	applyRequestExtra(r, p.Extra)
	setEditHistorySource("同步")
	defer setEditHistorySource("")
	if err := saveRequest(col, r); err != nil {
		return fmt.Errorf("%s：%w", r.Name, err)
	}
	return nil
}

// overwriteDocFromPayload is overwriteRequestFromPayload for a document.
func (a *app) overwriteDocFromPayload(col *collection, d *mdDoc, p syncing.Payload) error {
	if d == nil {
		return nil
	}
	if p.Content != "" {
		d.Content = p.Content
	}
	if p.DocSeq != 0 {
		d.Seq = p.DocSeq
	}
	setEditHistorySource("同步")
	defer setEditHistorySource("")
	return saveDoc(col, d)
}

// applySyncAPIDelete removes a request the server deleted.
func (a *app) applySyncAPIDelete(col *collection, it syncing.Item, rep *syncReport) error {
	r := findRequestByUID(col, it.UID)
	if r == nil {
		// Both sides deleted it: nothing left to send, so drop the intent.
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	for _, ex := range loadResponseExamples(col, r) {
		_ = deleteResponseExample(col, r, ex.UID)
	}
	if err := deleteRequestFile(col, r); err != nil {
		return err
	}
	_ = a.dropPendingDelete(col, it.UID)
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncDoc creates or updates a markdown document. The uid is the
// document's ID (frontmatter uid), so the same rule applies as for requests:
// an update never overwrites local edits that were never pushed.
func (a *app) applySyncDoc(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if d := findDocByUID(col, it.UID); d != nil {
		contentChanged := p.Content != "" && p.Content != d.Content
		seqChanged := p.DocSeq != 0 && p.DocSeq != d.Seq
		if !contentChanged && !seqChanged {
			return nil
		}
		if a.docDirty(col, d, b) {
			return a.keepLocalDoc(col, d, p, b, rep, it.ItemRev)
		}
		if err := a.overwriteDocFromPayload(col, d, p); err != nil {
			return err
		}
		a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
			Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name, Payload: p, SavedAt: time.Now(),
		})
		rep.Applied++
		a.reloadCollectionQuiet(col)
		return nil
	}
	name := strings.TrimSpace(p.Title)
	if name == "" {
		name = T("未命名文档")
	}
	folder := ""
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil {
			folder = f.Path
		}
	}
	d, err := createDoc(col, folder, safeEntryName(name))
	if err != nil {
		return err
	}
	d.ID = it.UID
	d.Content = p.Content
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
	a.reloadCollectionQuiet(col)
	return nil
}

func (a *app) applySyncDocDelete(col *collection, it syncing.Item, rep *syncReport) error {
	d := findDocByUID(col, it.UID)
	if d == nil {
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	if err := deleteDocFile(col, d); err != nil {
		return err
	}
	_ = a.dropPendingDelete(col, it.UID)
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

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
				env.Name = name
				a.envNames[envKey(col)] = name
			}
			return saveEnvironment(col, env)
		}
	}
	env := &environment{Name: name, UID: it.UID, Secrets: map[string]string{}}
	col.Envs[name] = env
	col.EnvOrder = append(col.EnvOrder, name)
	if a.envNames == nil {
		a.envNames = map[string]string{}
	}
	a.envNames[envKey(col)] = name
	return saveEnvironment(col, env)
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
	// A secret's plaintext lives in env.Secrets (the .secrets.yml side), never
	// in the visible value column; saveEnvironment seals it on the way out.
	if p.Secret {
		if env.Secrets == nil {
			env.Secrets = map[string]string{}
		}
		env.Secrets[p.Name] = value
	}
	enabled := p.Enabled == nil || *p.Enabled
	for i := range env.Vars {
		if env.Vars[i].Name == p.Name {
			if !p.Secret {
				env.Vars[i].Value = value
			}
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
	row := KV{UID: it.UID, Name: p.Name, Description: p.Description, Enabled: enabled, Secret: p.Secret}
	if !p.Secret {
		row.Value = value
	}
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
