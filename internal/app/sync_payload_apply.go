package app

// 同步负载落地：把服务端的 group/api/doc/环境变量/变量写到集合目录。

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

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
	case "group":
		if it.Op == "delete" || it.Deleted {
			rep.Skipped++ // deleting a folder would drop its requests; leave it to the user
			return nil
		}
		return a.applySyncGroup(col, it)
	case "api":
		if it.Op == "delete" || it.Deleted {
			return a.applySyncAPIDelete(col, it, rep)
		}
		return a.applySyncAPI(col, it, rep, b)
	case "doc":
		if it.Op == "delete" || it.Deleted {
			return a.applySyncDocDelete(col, it, rep)
		}
		return a.applySyncDoc(col, it, rep, b)
	case "variable_env":
		return a.applySyncEnv(col, it)
	case "variable":
		return a.applySyncVariable(col, it, rep)
	case "defaults":
		dp, err := payloadOf(it)
		if err != nil {
			return err
		}
		if err := a.applySyncDefaults(col, dp); err != nil {
			return err
		}
		rep.Applied++
		return nil
	case "example":
		if it.Op == "delete" || it.Deleted {
			return a.applySyncExampleDelete(col, it, rep)
		}
		return a.applySyncExample(col, it, rep)
	case "field_mapping":
		fp, err := payloadOf(it)
		if err != nil {
			return err
		}
		if err := a.applySyncFieldMapping(col, it, fp); err != nil {
			return err
		}
		rep.Applied++
		return nil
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
			return a.keepLocalRequest(col, r, p, b, rep)
		}
		if err := a.overwriteRequestFromPayload(col, r, p); err != nil {
			return err
		}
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
	return saveDoc(col, d)
}

// applySyncAPIDelete removes a request the server deleted.
func (a *app) applySyncAPIDelete(col *collection, it syncing.Item, rep *syncReport) error {
	r := findRequestByUID(col, it.UID)
	if r == nil {
		rep.Skipped++
		return nil
	}
	if err := deleteRequestFile(col, r); err != nil {
		return err
	}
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
		if docDirty(col, d, b) {
			return a.keepLocalDoc(col, d, p, b, rep)
		}
		if err := a.overwriteDocFromPayload(col, d, p); err != nil {
			return err
		}
		rep.Applied++
		a.reloadCollectionQuiet(col)
		return nil
	}
	name := strings.TrimSpace(p.Title)
	if name == "" {
		name = T("未命名文档")
	}
	d, err := createDoc(col, "", safeEntryName(name))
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
	rep.Applied++
	a.reloadCollectionQuiet(col)
	return nil
}

func (a *app) applySyncDocDelete(col *collection, it syncing.Item, rep *syncReport) error {
	d := findDocByUID(col, it.UID)
	if d == nil {
		rep.Skipped++
		return nil
	}
	if err := deleteDocFile(col, d); err != nil {
		return err
	}
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncEnv creates or renames an environment.
func (a *app) applySyncEnv(col *collection, it syncing.Item) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if it.Op == "delete" || it.Deleted {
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

// applySyncVariable upserts one variable into its environment. Secret values
// arrive as ciphertext and are decrypted with the sync passphrase; without a
// passphrase the value is kept as a placeholder rather than stored as garbage.
func (a *app) applySyncVariable(col *collection, it syncing.Item, rep *syncReport) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if p.Scope == 3 {
		// Global variables are a read-only mirror: they live in globals.yml and
		// rank below environment and request variables at send time.
		if p.Redacted {
			rep.Skipped++ // no plaintext permission: keep the local value
			return nil
		}
		value := p.Value
		if p.Secret && syncing.IsEncrypted(value) {
			vault := syncing.NewVault(a.syncPassphrase)
			plain, derr := vault.Decrypt(value)
			if derr != nil {
				rep.Errors = append(rep.Errors, "全局变量 "+p.Name+" 解密失败："+derr.Error())
				return nil
			}
			value = plain
		}
		enabled := p.Enabled == nil || *p.Enabled
		if err := upsertGlobal(col, KV{UID: it.UID, Name: p.Name, Value: value, Enabled: enabled, Secret: p.Secret}); err != nil {
			return err
		}
		rep.Applied++
		return nil
	}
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
	value := p.Value
	if p.Secret && syncing.IsEncrypted(value) {
		vault := syncing.NewVault(a.syncPassphrase)
		if plain, err := vault.Decrypt(value); err == nil {
			value = plain
		} else {
			rep.Errors = append(rep.Errors, "变量 "+p.Name+" 解密失败："+err.Error())
			return nil
		}
	}
	// A secret's plaintext lives in env.Secrets (the .secrets.yml side), never
	// in the visible value column; saveEnvironment seals it on the way out.
	if p.Secret {
		if env.Secrets == nil {
			env.Secrets = map[string]string{}
		}
		env.Secrets[p.Name] = value
	}
	for i := range env.Vars {
		if env.Vars[i].Name == p.Name {
			if !p.Secret {
				env.Vars[i].Value = value
			}
			if p.Enabled != nil {
				env.Vars[i].Enabled = *p.Enabled
			}
			return saveEnvironment(col, env)
		}
	}
	enabled := p.Enabled == nil || *p.Enabled
	row := KV{Name: p.Name, Enabled: enabled, Secret: p.Secret}
	if !p.Secret {
		row.Value = value
	}
	env.Vars = append(env.Vars, row)
	rep.Applied++
	return saveEnvironment(col, env)
}

// applyRequestExtra applies the aggregate JSON from a pull. A key that is
// absent leaves the local field alone, so a server that sends only part of the
// payload cannot wipe the rest.
func applyRequestExtra(r *Request, extraJSON string) {
	raw := strings.TrimSpace(extraJSON)
	if raw == "" || r == nil {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	if v, ok := m["desc"].(string); ok {
		r.Docs = v
	}
	if v, ok := m["summary"].(string); ok {
		r.Summary = v
	}
	if v, ok := m["headers"].(string); ok {
		r.Headers = kvsFromJSON(v)
	}
	if v, ok := m["params"].(string); ok {
		r.Params = kvsFromJSON(v)
	}
	if v, ok := m["retType"]; ok {
		doc := r.EnsureRespDoc()
		doc.Type, _ = v.(string)
	}
	if v, ok := m["retSample"]; ok {
		doc := r.EnsureRespDoc()
		doc.Sample, _ = v.(string)
	}
	if v, ok := m["retContentType"]; ok {
		doc := r.EnsureRespDoc()
		doc.ContentType, _ = v.(string)
	}
	if v, ok := m["retParams"].(string); ok && v != "" {
		var params []respParam
		if json.Unmarshal([]byte(v), &params) == nil {
			r.EnsureRespDoc().Params = params
		}
	}
	if v, ok := m["bodyType"].(string); ok {
		r.BodyType = v
	}
	if v, ok := m["body"].(string); ok {
		r.BodyRaw = v
	}
	if v, ok := m["bodyForm"].(string); ok {
		r.BodyForm = kvsFromJSON(v)
	}
	if v, ok := m["bodyFields"].(string); ok {
		var rows []syncRow
		if json.Unmarshal([]byte(v), &rows) == nil {
			fields := make([]Field, 0, len(rows))
			for _, row := range rows {
				fields = append(fields, Field{Name: row.Name, Type: row.Type, Required: row.Required, Description: row.Description, Example: row.Example})
			}
			r.Fields = fields
		}
	}
	if v, ok := m["auth"].(string); ok && v != "" {
		var auth map[string]string
		if json.Unmarshal([]byte(v), &auth) == nil {
			r.AuthType, r.AuthUser, r.AuthPass = auth["type"], auth["username"], auth["password"]
			r.AuthToken, r.AuthKey, r.AuthValue, r.AuthIn = auth["token"], auth["key"], auth["value"], auth["in"]
		}
	}
	if v, ok := m["settings"].(string); ok && v != "" {
		var st struct {
			Timeout     int  `json:"timeout"`
			MaxRedirect int  `json:"maxRedirects"`
			Insecure    bool `json:"insecureSsl"`
			Follow      *bool
			Encode      *bool `json:"encodeUrl"`
		}
		if json.Unmarshal([]byte(v), &st) == nil {
			r.TimeoutSec, r.MaxRedirects = st.Timeout, st.MaxRedirect
			if st.Insecure {
				v := true
				r.InsecureSSL = &v
			} else {
				r.InsecureSSL = nil
			}
		}
	}
	if v, ok := m["script"].(string); ok && v != "" {
		var sc struct {
			Pre  string `json:"preRequest"`
			Post string `json:"postResponse"`
		}
		if json.Unmarshal([]byte(v), &sc) == nil {
			r.ScriptPre, r.ScriptPost = sc.Pre, sc.Post
		}
	}
	if v, ok := m["vars"].(string); ok {
		r.Vars = kvsFromJSON(v)
	}
	if v, ok := m["asserts"].(string); ok {
		var rows []map[string]string
		if json.Unmarshal([]byte(v), &rows) == nil {
			asserts := make([]Assertion, 0, len(rows))
			for _, row := range rows {
				asserts = append(asserts, Assertion{Name: row["name"], Expr: row["expr"]})
			}
			r.Assertions = asserts
		}
	}
}

func kvsFromJSON(s string) []KV {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var rows []syncRow
	if json.Unmarshal([]byte(s), &rows) != nil {
		return nil
	}
	return kvsFromRows(rows)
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

// applySyncFieldMapping upserts or deletes one dictionary row. The file is
// rewritten per item: a dictionary is small, and a partial write on crash would
// leave rows the server thinks exist missing locally.
func (a *app) applySyncFieldMapping(col *collection, it syncing.Item, p syncing.Payload) error {
	if col == nil || col.Dir == "" {
		return errors.New(T("集合没有目录"))
	}
	items, err := loadFieldMappings(col.Dir)
	if err != nil {
		return err
	}
	if it.Op == "delete" || it.Deleted {
		items = deleteFieldMapping(items, it.UID)
		return saveFieldMappings(col.Dir, items)
	}
	field := strings.TrimSpace(p.Field)
	if field == "" {
		return nil
	}
	items, err = upsertFieldMapping(items, fieldMapping{
		UID: it.UID, Field: field, Type: p.FieldType, Description: p.Description,
	})
	if err != nil {
		return err
	}
	return saveFieldMappings(col.Dir, items)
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
func docDirty(c *collection, d *mdDoc, b *syncBinding) bool {
	if d == nil || b == nil || b.Pushed == nil {
		return false
	}
	pushed, ok := b.Pushed["doc:"+d.ID]
	if !ok {
		return false
	}
	folderUID := folderUIDForPath(c, d.Folder)
	return pushed != syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
}

// keepLocalRequest leaves a request this device edited but never pushed, and
// saves the server's version beside it: a pull must not silently swallow an
// edit, and there is no conflict report to fall back on here.
func (a *app) keepLocalRequest(col *collection, r *Request, p syncing.Payload, b *syncBinding, rep *syncReport) error {
	rep.Kept++
	cf := syncConflict{Kind: "api", UID: r.UID, Name: conflictName(r.Name, r.UID), FromPull: true, Payload: p}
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
	rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地；服务端版本存于 %s", r.Name, path))
	recordConflict(rep, cf)
	return nil
}

// keepLocalDoc is keepLocalRequest for a document.
func (a *app) keepLocalDoc(col *collection, d *mdDoc, p syncing.Payload, b *syncBinding, rep *syncReport) error {
	rep.Kept++
	cf := syncConflict{Kind: "doc", UID: d.ID, Name: conflictName(d.Name, d.ID), Local: d.Content, Server: p.Content, FromPull: true, Payload: p}
	path, err := saveServerDocConflict(col, d, p, bindingSourceID(b))
	if err != nil {
		cf.Reason = err.Error()
		rep.Errors = append(rep.Errors, Tf("拉取冲突：%s 本地有未推送的修改，已保留本地（服务端版本未能保存：%v）", d.Name, err))
		recordConflict(rep, cf)
		return nil
	}
	cf.Copy, cf.Reason = path, T("本地有未推送的修改")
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
