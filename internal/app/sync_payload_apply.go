package app

// 同步负载落地：把服务端的 group/api/doc/环境变量/变量写到集合目录。

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// osHostname is a variable so tests can pin the device name.
// applySyncItem dispatches one item. Unknown types are counted, not failed:
// a newer server may add entities this build ignores.
func (a *app) applySyncItem(col *collection, it syncing.Item, rep *syncReport) error {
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
		return a.applySyncAPI(col, it, rep)
	case "doc":
		if it.Op == "delete" || it.Deleted {
			return a.applySyncDocDelete(col, it, rep)
		}
		return a.applySyncDoc(col, it, rep)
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
func (a *app) applySyncAPI(col *collection, it syncing.Item, rep *syncReport) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if r := findRequestByUID(col, it.UID); r != nil {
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
// document's ID (frontmatter uid), so the same rule applies as for requests.
func (a *app) applySyncDoc(col *collection, it syncing.Item, rep *syncReport) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if d := findDocByUID(col, it.UID); d != nil {
		changed := false
		if p.Content != "" && p.Content != d.Content {
			d.Content = p.Content
			changed = true
		}
		if p.DocSeq != 0 && p.DocSeq != d.Seq {
			d.Seq = p.DocSeq
			changed = true
		}
		if changed {
			if err := saveDoc(col, d); err != nil {
				return err
			}
			rep.Applied++
			a.reloadCollectionQuiet(col)
		}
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
				a.envNames[col.Name] = name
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
	a.envNames[col.Name] = name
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
			r.TimeoutSec, r.MaxRedirects, r.InsecureSSL = st.Timeout, st.MaxRedirect, st.Insecure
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
