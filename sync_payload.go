package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// osHostname is a variable so tests can pin the device name.
var osHostname = os.Hostname

// syncRequestHash is the dirty check for pushing: the same request serialized
// twice yields the same hash, so an unchanged collection sends no ops.
func syncRequestHash(r *Request) string {
	if r == nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%s\n", r.UID, r.Name, r.Method, r.URL, r.Folder)
	b, _ := json.Marshal(syncExtraValues(r))
	h.Write(b)
	for _, kv := range append(append([]KV{}, r.Params...), r.Headers...) {
		fmt.Fprintf(h, "%s=%s;%t;", kv.Name, kv.Value, kv.Enabled)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// syncPayloadFor builds one api payload in the server's shape. Extra is the
// same aggregate JSON the desktop client produces, so the server and Web end
// read mygo's pushes exactly like the client's.
func syncPayloadFor(c *collection, r *Request) (json.RawMessage, error) {
	if r == nil {
		return nil, errors.New(T("请求为空"))
	}
	p := syncing.Payload{
		Name:     r.Name,
		Method:   r.Method,
		URL:      r.URL,
		GroupUID: folderUIDForPath(c, r.Folder),
	}
	b, err := json.Marshal(syncExtraValues(r))
	if err != nil {
		return nil, err
	}
	p.Extra = string(b)
	return json.Marshal(p)
}

// folderUIDForPath walks the tree to the folder's uid, which is what the
// server stores as group_uid.
func folderUIDForPath(c *collection, path string) string {
	if c == nil || path == "" {
		return ""
	}
	if f := findFolder(c, path); f != nil {
		return f.UID
	}
	return ""
}

// syncRow is one syncable table row: header, query param, form field or body
// field. One struct keeps the JSON shape the server expects for all of them.
type syncRow struct {
	Name        string `json:"name,omitempty"`
	Value       string `json:"value,omitempty"`
	FieldName   string `json:"fieldName,omitempty"`
	Type        string `json:"type,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

func rowsFromKVs(kvs []KV) []syncRow {
	out := make([]syncRow, 0, len(kvs))
	for _, kv := range kvs {
		row := syncRow{Name: kv.Name, Value: kv.Value, Description: kv.Description, Type: kv.Type}
		if !kv.Enabled {
			off := false
			row.Enabled = &off
		}
		out = append(out, row)
	}
	return out
}

func kvsFromRows(rows []syncRow) []KV {
	out := make([]KV, 0, len(rows))
	for _, row := range rows {
		name := row.Name
		if name == "" {
			name = row.FieldName
		}
		enabled := row.Enabled == nil || *row.Enabled
		out = append(out, KV{Name: name, Value: row.Value, Description: row.Description, Type: row.Type, Enabled: enabled})
	}
	return out
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// syncExtraValues is the aggregate the server stores in api.extras and hands
// back on pull. Keys follow the desktop client exactly (desc/summary/headers/
// params/ret*/body*/auth/settings/script/vars/asserts).
func syncExtraValues(r *Request) map[string]any {
	extra := map[string]any{
		"desc":           r.Docs,
		"summary":        r.Summary,
		"headers":        jsonString(rowsFromKVs(r.Headers)),
		"params":         jsonString(rowsFromKVs(r.Params)),
		"retType":        "",
		"retParams":      "",
		"retSample":      "",
		"retContentType": "",
		"bodyType":       r.BodyType,
		"body":           r.BodyRaw,
		"bodyForm":       jsonString(rowsFromKVs(r.BodyForm)),
		"bodyFields":     jsonString(bodyFieldsToRows(r.Fields)),
		"auth":           jsonString(authToMap(r)),
		"settings":       jsonString(settingsToMap(r)),
		"script":         jsonString(map[string]string{"preRequest": r.ScriptPre, "postResponse": r.ScriptPost}),
		"vars":           jsonString(rowsFromKVs(r.Vars)),
		"asserts":        jsonString(assertsToRows(r.Assertions)),
	}
	if d := r.RespDoc; d != nil {
		extra["retType"] = d.Type
		extra["retSample"] = d.Sample
		extra["retContentType"] = d.ContentType
		if len(d.Params) > 0 {
			extra["retParams"] = jsonString(d.Params)
		}
	}
	return extra
}

func bodyFieldsToRows(fields []Field) []syncRow {
	out := make([]syncRow, 0, len(fields))
	for _, f := range fields {
		out = append(out, syncRow{Name: f.Name, Type: f.Type, Required: f.Required, Description: f.Description, Example: f.Example})
	}
	return out
}

func assertsToRows(asserts []Assertion) []map[string]string {
	out := make([]map[string]string, 0, len(asserts))
	for _, a := range asserts {
		out = append(out, map[string]string{"name": a.Name, "expr": a.Expr})
	}
	return out
}

func authToMap(r *Request) map[string]string {
	return map[string]string{
		"type": r.AuthType, "username": r.AuthUser, "password": r.AuthPass,
		"token": r.AuthToken, "key": r.AuthKey, "value": r.AuthValue, "in": r.AuthIn,
	}
}

func settingsToMap(r *Request) map[string]any {
	return map[string]any{
		"timeout": r.TimeoutSec, "followRedirects": r.FollowRedirects,
		"maxRedirects": r.MaxRedirects, "insecureSsl": r.InsecureSSL, "encodeUrl": r.EncodeURL,
	}
}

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
		// example / doc assets are outside this build's sync scope.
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
		doc := r.ensureRespDoc()
		doc.Type, _ = v.(string)
	}
	if v, ok := m["retSample"]; ok {
		doc := r.ensureRespDoc()
		doc.Sample, _ = v.(string)
	}
	if v, ok := m["retContentType"]; ok {
		doc := r.ensureRespDoc()
		doc.ContentType, _ = v.(string)
	}
	if v, ok := m["retParams"].(string); ok && v != "" {
		var params []respParam
		if json.Unmarshal([]byte(v), &params) == nil {
			r.ensureRespDoc().Params = params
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

// findRequestByUID resolves a request by its file uid.
func findRequestByUID(c *collection, uid string) *Request {
	if uid == "" {
		return nil
	}
	for _, r := range allRequests(c) {
		if r.UID == uid {
			return r
		}
	}
	return nil
}

// findFolderByUID resolves a folder by its folder.yml uid.
func findFolderByUID(c *collection, uid string) *folder {
	if c == nil || uid == "" {
		return nil
	}
	var walk func([]*folder) *folder
	walk = func(folders []*folder) *folder {
		for _, f := range folders {
			if f.UID == uid {
				return f
			}
			if found := walk(f.Children); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(c.Folders)
}

// findDocByUID resolves a document by its frontmatter uid.
func findDocByUID(c *collection, uid string) *mdDoc {
	if c == nil || uid == "" {
		return nil
	}
	for _, d := range allDocs(c) {
		if d.ID == uid {
			return d
		}
	}
	return nil
}

// safeEntryName strips path separators and characters the filesystem refuses,
// so a server-provided name can be used as a file name.
func safeEntryName(name string) string {
	name = strings.TrimSpace(name)
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	name = replacer.Replace(name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return T("未命名")
	}
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	return name
}

// createFolderForSync wraps createFolder, tolerating an existing directory:
// two devices creating the same folder must not fail the whole pull.
func createFolderForSync(c *collection, parent, name string) (string, error) {
	rel, err := createFolder(c, parent, name)
	if err == nil {
		return rel, nil
	}
	rel = name
	if parent != "" {
		rel = parent + "/" + name
	}
	if findFolder(c, rel) != nil {
		return rel, nil
	}
	return "", err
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
