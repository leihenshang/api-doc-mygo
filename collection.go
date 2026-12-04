package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/secretbox"

	"gopkg.in/yaml.v3"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
type (
	manifestFile = explorer.Manifest
	folderFile   = explorer.FolderFile
	kvFile       = explorer.KV
	fieldFile    = explorer.BodyField
	envFile      = explorer.EnvFile
	secretsFile  = explorer.SecretsFile
)

type requestVarsFile struct {
	Pre []kvFile `yaml:"pre-request"`
}

type requestScriptFile struct {
	Pre  string `yaml:"pre"`
	Post string `yaml:"post"`
}

type requestAssertFile struct {
	Name string `yaml:"name"`
	Expr string `yaml:"expr"`
}

func extraYAML(extra map[string]any, key string, out any) bool {
	v, ok := extra[key]
	if !ok {
		return false
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		return false
	}
	return yaml.Unmarshal(b, out) == nil
}

func readYAML(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(b, out)
}

func toKVs(in []kvFile) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func toEnvKVs(in []explorer.EnvVar) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{UID: k.UID, Name: k.Name, Value: k.Value, Enabled: k.Enabled, Secret: k.Secret})
	}
	return out
}

func fromEnvKVs(in []KV) []explorer.EnvVar {
	out := make([]explorer.EnvVar, 0, len(in))
	for _, k := range in {
		out = append(out, explorer.EnvVar{UID: k.UID, Name: k.Name, Value: k.Value, Enabled: k.Enabled, Secret: k.Secret})
	}
	return out
}

func toFields(in []fieldFile) []Field {
	out := make([]Field, 0, len(in))
	for _, f := range in {
		out = append(out, Field{Name: f.Name, Type: f.Type, Required: f.Required, Example: f.Example, Description: f.Description})
	}
	return out
}

// loadCollection reads one collection root. A missing manifest is reported
// so callers can tell a bad directory from an empty one.
func loadCollection(dir string) (*collection, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	manifest := filepath.Join(abs, "opencollection.yml")
	if _, err := os.Stat(manifest); err != nil {
		return nil, fmt.Errorf(T("%s: %w（目录需要 opencollection.yml）"), dir, err)
	}
	mf, err := explorer.ReadManifest(manifest)
	if err != nil {
		return nil, fmt.Errorf(T("读 opencollection.yml: %w"), err)
	}
	name := mf.Info.Name
	if name == "" {
		name = filepath.Base(abs)
	}
	c := &collection{Name: name, Dir: abs, Envs: map[string]*environment{}}
	c.Binding = loadSyncBinding(abs)
	// A missing version means a file from before the field existed: it is
	// 1.0.0 by definition. A newer major still loads, with a warning, because
	// unknown fields are preserved and refusing to open would hide the data.
	c.Version, c.VersionWarning = explorer.CheckManifestVersion(mf)
	if mf.Defaults != nil {
		c.DefaultHeaders = toKVs(mf.Defaults.Headers)
		if a := mf.Defaults.Auth; a != nil {
			c.DefaultAuth = &authDefaults{Type: a.Type, User: a.Username, Pass: a.Password, Token: a.Token, Key: a.Key, Value: a.Value, In: a.In}
		}
	}

	// Envs first: a request's {{vars}} can refer to them.
	envDir := filepath.Join(abs, "environments")
	if entries, err := os.ReadDir(envDir); err == nil {
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".secrets.yml") {
				continue
			}
			envName := strings.TrimSuffix(n, ".yml")
			ef, err := explorer.ReadEnv(filepath.Join(envDir, n))
			if err != nil {
				continue
			}
			env := &environment{Name: envName, UID: ef.UID, Vars: toEnvKVs(ef.Vars), Secrets: map[string]string{}, Extra: ef.Extra}
			if sf, err := explorer.ReadSecrets(filepath.Join(envDir, envName+".secrets.yml")); err == nil {
				for k, v := range sf.Secrets {
					plain, err := secretbox.Unseal(v)
					if err != nil {
						env.SecretsErr = err.Error()
						plain = ""
					}
					env.Secrets[k] = plain
					found := false
					for _, existing := range env.Vars {
						if existing.Name == k {
							found = true
							break
						}
					}
					if !found {
						env.Vars = append(env.Vars, KV{Name: k, Enabled: true, Secret: true})
					}
				}
			}
			c.Envs[envName] = env
			c.EnvOrder = append(c.EnvOrder, envName)
		}
		sort.Strings(c.EnvOrder)
	}

	if vars, err := loadGlobalsFromDisk(c); err == nil {
		c.Globals = vars
	}

	// Requests at the root.
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	root := &folder{Name: name, Path: "", Open: true}
	for _, e := range entries {
		if e.IsDir() {
			if e.Name() == "environments" || strings.HasPrefix(e.Name(), ".") || e.Name() == "assets" {
				continue
			}
			// docs/ is an ordinary folder in the tree, as in the desktop client.
			root.Children = append(root.Children, loadFolder(abs, e.Name(), ""))
			continue
		}
		// A .md at the collection root is a document; other .yml are requests.
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			if d := loadDocFile(filepath.Join(abs, e.Name()), "", abs); d != nil {
				c.Docs = append(c.Docs, d)
			}
			continue
		}
		if r := loadRequestFile(filepath.Join(abs, e.Name()), "", abs); r != nil {
			c.Requests = append(c.Requests, r)
		}
	}
	c.Docs = sortDocs(c.Docs)
	c.Folders = root.Children
	applyCollectionDefaults(c, root)
	return c, nil
}

func applyCollectionDefaults(c *collection, root *folder) {
	if c == nil || root == nil || (len(c.DefaultHeaders) == 0 && c.DefaultAuth == nil) {
		return
	}
	var walk func(*folder)
	walk = func(f *folder) {
		for _, r := range f.Requests {
			r.DefaultHeaders = c.DefaultHeaders
			r.DefaultAuth = c.DefaultAuth
		}
		for _, child := range f.Children {
			walk(child)
		}
	}
	walk(root)
	for _, r := range c.Requests {
		r.DefaultHeaders = c.DefaultHeaders
		r.DefaultAuth = c.DefaultAuth
	}
}

func sortDocs(in []*mdDoc) []*mdDoc {
	out := append([]*mdDoc(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func loadFolder(base, name, prefix string) *folder {
	path := filepath.Join(base, name)
	full := name
	if prefix != "" {
		full = prefix + "/" + name
	}
	f := &folder{Name: name, Path: full, Open: true}
	if ff, err := explorer.ReadFolder(filepath.Join(path, "folder.yml")); err == nil {
		if ff.Info.Name != "" {
			f.Name = ff.Info.Name
		}
		f.Seq = ff.Info.Seq
		f.UID = ff.Meta.UID
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return f
	}
	for _, e := range entries {
		if e.IsDir() {
			if strings.HasPrefix(e.Name(), ".") || e.Name() == "assets" {
				continue
			}
			f.Children = append(f.Children, loadFolder(path, e.Name(), full))
			continue
		}
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			// Only the collection-root README is a document. A README inside a
			// folder is repository documentation (install notes, conventions),
			// not part of the API spec, and the desktop client hides it too.
			if strings.EqualFold(e.Name(), "README.md") {
				continue
			}
			if d := loadDocFile(filepath.Join(path, e.Name()), full, base); d != nil {
				f.Docs = append(f.Docs, d)
			}
			continue
		}
		if r := loadRequestFile(filepath.Join(path, e.Name()), full, base); r != nil {
			f.Requests = append(f.Requests, r)
		}
	}
	f.Docs = sortDocs(f.Docs)
	return f
}

func loadRequestFile(path, folderPath, root string) *Request {
	name := filepath.Base(path)
	if name == "folder.yml" || name == "opencollection.yml" || !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
		return nil
	}
	rf, err := explorer.ReadRequest(path)
	if err != nil {
		return nil
	}
	if rf.Info.Type != "" && rf.Info.Type != "http" && rf.Info.Type != "grpc" && rf.Info.Type != "sse" && rf.Info.Type != "websocket" {
		return nil
	}
	var vars requestVarsFile
	extraYAML(rf.Extra, "vars", &vars)
	var script requestScriptFile
	extraYAML(rf.Extra, "script", &script)
	var asserts []requestAssertFile
	extraYAML(rf.Extra, "assert", &asserts)
	var mock mockRule
	hasMock := extraYAML(rf.Extra, "mock", &mock)
	var extracts []ExtractRule
	extraYAML(rf.Extra, "extract", &extracts)

	kind := rf.Info.Type
	if kind == "" {
		kind = "http"
	}
	r := &Request{
		ID:              relID(path, root),
		UID:             rf.Meta.UID,
		LifecycleStatus: rf.Meta.Status,
		Version:         rf.Meta.Version,
		DeprecatedAt:    rf.Meta.DeprecatedAt,
		Kind:            kind,
		Root:            root,
		Name:            rf.Info.Name,
		Folder:          folderPath,
		Seq:             rf.Info.Seq,
		Method:          strings.ToUpper(rf.HTTP.Method),
		URL:             rf.HTTP.URL,
		Summary:         rf.Summary,
		Params:          toKVs(rf.HTTP.Params),
		Headers:         toKVs(rf.HTTP.Headers),
		BodyType:        rf.HTTP.Body.Type,
		BodyRaw:         rf.HTTP.Body.Raw,
		BodyForm:        toKVs(rf.HTTP.Body.Form),
		Fields:          toFields(rf.HTTP.Body.Fields),
		Vars:            toKVs(vars.Pre),
		ScriptPre:       script.Pre,
		ScriptPost:      script.Post,
		Docs:            rf.Docs,
	}
	if rf.GRPC != nil {
		r.Kind = "grpc"
		r.GRPC = &grpcConfig{
			Target: rf.GRPC.Target, Service: rf.GRPC.Service, Method: rf.GRPC.Method,
			Proto: rf.GRPC.Proto, Imports: append([]string(nil), rf.GRPC.Imports...),
			Metadata: toKVs(rf.GRPC.Metadata), Message: rf.GRPC.Message,
			Stream: rf.GRPC.Stream, Compress: rf.GRPC.Compress,
		}
		if rf.GRPC.TLS != nil {
			r.GRPC.TLS = &grpcTLS{Mode: rf.GRPC.TLS.Mode, CA: rf.GRPC.TLS.CA, Cert: rf.GRPC.TLS.Cert, Key: rf.GRPC.TLS.Key, InsecureSkipVerify: rf.GRPC.TLS.InsecureSkipVerify}
		}
	}
	if auth := rf.HTTP.Auth; auth != nil {
		r.AuthType = auth.Type
		r.AuthUser = auth.Username
		r.AuthPass = auth.Password
		r.AuthToken = auth.Token
		r.AuthKey = auth.Key
		r.AuthValue = auth.Value
		r.AuthIn = auth.In
	}
	if settings := rf.Settings; settings != nil {
		r.TimeoutSec = settings.TimeoutSec
		if settings.InsecureSSL != nil {
			r.InsecureSSL = *settings.InsecureSSL
		}
		r.FollowRedirects = settings.FollowRedirects
		r.MaxRedirects = settings.MaxRedirects
		r.EncodeURL = settings.EncodeURL
	}
	// Response documentation is HTTP-only, matching the desktop client: gRPC
	// requests keep no respdoc block.
	if kind != "grpc" {
		r.RespDoc = loadRespDoc(rf.Extra)
	}
	if r.Name == "" {
		r.Name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.BodyType == "" {
		r.BodyType = "none"
	}
	if r.AuthType == "" {
		r.AuthType = "none"
	}
	for _, a := range asserts {
		r.Assertions = append(r.Assertions, Assertion{Name: a.Name, Expr: a.Expr})
	}
	if hasMock {
		r.Mock = &mock
	}
	r.Extract = extracts
	if b, err := os.ReadFile(path); err == nil {
		r.DiskHash = fileHash(b)
	}
	return r
}

func fileHash(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func relID(path, root string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// saveRequest writes an edited request back to its YAML file. The format is
// deliberately the same shape loadRequestFile reads.
func saveRequest(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r.ID == "" {
		return errors.New(T("临时请求只能「另存为」，不能保存到集合"))
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	if r.DiskHash != "" {
		if old, err := os.ReadFile(path); err == nil && fileHash(old) != r.DiskHash {
			return fmt.Errorf(T("文件已被其他程序修改，已拒绝覆盖：%s"), r.ID)
		}
	}
	insecure := r.InsecureSSL
	kind := r.Kind
	if kind == "" {
		kind = "http"
	}
	rf := &explorer.RequestFile{
		Info:    explorer.FileInfo{Name: r.Name, Type: kind, Seq: r.Seq},
		Summary: r.Summary,
		HTTP: explorer.HTTPBlock{
			Method:  r.Method,
			URL:     r.URL,
			Params:  fromKVs(r.Params),
			Headers: fromKVs(r.Headers),
			Body: explorer.Body{
				Type:   r.BodyType,
				Raw:    r.BodyRaw,
				Form:   fromKVs(r.BodyForm),
				Fields: fromFields(r.Fields),
			},
		},
		Settings: &explorer.RequestSettings{
			TimeoutSec:      r.TimeoutSec,
			InsecureSSL:     &insecure,
			FollowRedirects: r.FollowRedirects,
			MaxRedirects:    r.MaxRedirects,
			EncodeURL:       r.EncodeURL,
		},
		Docs: r.Docs,
	}
	if kind == "grpc" && r.GRPC != nil {
		rf.HTTP = explorer.HTTPBlock{}
		rf.GRPC = &explorer.GRPCBlock{
			Target: r.GRPC.Target, Service: r.GRPC.Service, Method: r.GRPC.Method,
			Proto: r.GRPC.Proto, Imports: append([]string(nil), r.GRPC.Imports...),
			Metadata: fromKVs(r.GRPC.Metadata), Message: r.GRPC.Message,
			Stream: r.GRPC.Stream, Compress: r.GRPC.Compress,
		}
		if r.GRPC.TLS != nil {
			rf.GRPC.TLS = &explorer.GRPCTLS{Mode: r.GRPC.TLS.Mode, CA: r.GRPC.TLS.CA, Cert: r.GRPC.TLS.Cert, Key: r.GRPC.TLS.Key, InsecureSkipVerify: r.GRPC.TLS.InsecureSkipVerify}
		}
	}
	if kind != "grpc" && r.AuthType != "" && r.AuthType != "none" {
		rf.HTTP.Auth = &explorer.Auth{
			Type:     r.AuthType,
			Username: r.AuthUser,
			Password: r.AuthPass,
			Token:    r.AuthToken,
			Key:      r.AuthKey,
			Value:    r.AuthValue,
			In:       r.AuthIn,
		}
	}
	// Preserve top-level unknown fields and the known data Mygo does not edit.
	if old, err := explorer.ReadRequest(path); err == nil {
		rf.Meta = old.Meta
		rf.Extra = old.Extra
		if kind != "grpc" {
			rf.HTTP.Body.Data = old.HTTP.Body.Data
			rf.HTTP.Body.Descs = old.HTTP.Body.Descs
		}
	}
	if r.UID != "" {
		rf.Meta.UID = r.UID
	}
	// Lifecycle metadata is read-only in this build but must survive a save:
	// the value came from the server (or the file) and dropping it here would
	// silently un-deprecate a request on the next push/pull cycle.
	rf.Meta.Status = r.LifecycleStatus
	rf.Meta.Version = r.Version
	rf.Meta.DeprecatedAt = r.DeprecatedAt
	if rf.Extra == nil {
		rf.Extra = map[string]any{}
	}
	rf.Extra["vars"] = requestVarsFile{Pre: fromKVs(r.Vars)}
	rf.Extra["script"] = requestScriptFile{Pre: r.ScriptPre, Post: r.ScriptPost}
	asserts := make([]requestAssertFile, 0, len(r.Assertions))
	for _, a := range r.Assertions {
		asserts = append(asserts, requestAssertFile{Name: a.Name, Expr: a.Expr})
	}
	rf.Extra["assert"] = asserts
	if r.Mock != nil {
		rf.Extra["mock"] = r.Mock
	}
	// Write the respdoc block the desktop client also reads. An empty doc is
	// removed instead of written as {}, so clearing the type cleans the file.
	if kind != "grpc" {
		if doc := r.RespDoc; doc != nil && !doc.isEmpty() {
			rf.Extra["respdoc"] = doc.toExtra()
		} else {
			delete(rf.Extra, "respdoc")
		}
	}
	rf.Extra["extract"] = r.Extract
	if err := explorer.WriteRequest(path, rf); err != nil {
		return err
	}
	if b, err := os.ReadFile(path); err == nil {
		r.DiskHash = fileHash(b)
	}
	return nil
}

func fromKVs(in []KV) []kvFile {
	out := make([]kvFile, 0, len(in))
	for _, k := range in {
		out = append(out, kvFile{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func fromFields(in []Field) []fieldFile {
	out := make([]fieldFile, 0, len(in))
	for _, f := range in {
		out = append(out, fieldFile{Name: f.Name, Type: f.Type, Required: f.Required, Example: f.Example, Description: f.Description})
	}
	return out
}

// validEntryName rejects names that would escape their folder or break the
// collection layout. It is shared by request and document renaming.
func validEntryName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(T("名称不能为空"))
	}
	if name == "." || name == ".." {
		return errors.New(T("名称不合法"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return errors.New(T("名称不能包含路径分隔符或特殊字符"))
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return errors.New(T("名称不能包含换行或制表符"))
	}
	return nil
}

// findRequest resolves a request by its ID (path relative to the collection
// root) across the tree.
func findRequest(c *collection, id string) *Request {
	if c == nil || id == "" {
		return nil
	}
	for _, r := range c.Requests {
		if r.ID == id {
			return r
		}
	}
	var walk func([]*folder) *Request
	walk = func(folders []*folder) *Request {
		for _, f := range folders {
			for _, r := range f.Requests {
				if r.ID == id {
					return r
				}
			}
			if got := walk(f.Children); got != nil {
				return got
			}
		}
		return nil
	}
	return walk(c.Folders)
}

// allRequests returns every request in a collection, root and folders alike.
func allRequests(c *collection) []*Request {
	if c == nil {
		return nil
	}
	out := append([]*Request(nil), c.Requests...)
	var walk func([]*folder)
	walk = func(folders []*folder) {
		for _, f := range folders {
			out = append(out, f.Requests...)
			walk(f.Children)
		}
	}
	walk(c.Folders)
	return out
}

// writeRequestName rewrites only the info.name line, keeping every other
// field (including ones this verification app does not model) untouched.
func writeRequestName(path, name string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	scalar, err := yaml.Marshal(name)
	if err != nil {
		return err
	}
	value := strings.TrimSpace(string(scalar))
	lines := strings.Split(string(b), "\n")
	inInfo := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inInfo {
			if trimmed == "info:" {
				inInfo = true
			}
			continue
		}
		// A line starting at column 0 ends the info block.
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			break
		}
		if strings.HasPrefix(trimmed, "name:") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			lines[i] = indent + "name: " + value
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	return errors.New(T("请求文件缺少 info.name"))
}

// createRequest writes a new request file into a folder ("" = collection
// root), choosing a non-colliding name. The caller reloads the collection.
func createRequest(c *collection, folder, name string) (*Request, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(T("请先打开磁盘集合再新建请求"))
	}
	folder = strings.Trim(filepath.ToSlash(folder), "/")
	if folder != "" && findFolder(c, folder) == nil {
		return nil, fmt.Errorf(T("分组 %q 不存在"), folder)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = T("新建请求")
	}
	if err := validEntryName(name); err != nil {
		return nil, err
	}
	base := name
	for n := 2; ; n++ {
		id := name + ".yml"
		if folder != "" {
			id = folder + "/" + id
		}
		if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(id))); os.IsNotExist(err) {
			r := newRequest()
			r.ID = id
			r.UID = newPackageUID("request")
			r.Name = name
			r.Folder = folder
			seedRequestDefaults(c, r)
			if err := saveRequest(c, r); err != nil {
				return nil, err
			}
			return r, nil
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// seedRequestDefaults seeds a new request with the manifest's公共参数:
// default headers become visible rows and a default auth turns into
// "inherit", so the request follows the collection without copying secrets.
func seedRequestDefaults(c *collection, r *Request) {
	if c == nil || r == nil {
		return
	}
	if len(c.DefaultHeaders) > 0 {
		r.Headers = append(cloneKVs(c.DefaultHeaders), r.Headers...)
	}
	if c.DefaultAuth != nil && (r.AuthType == "" || r.AuthType == "none") {
		r.AuthType = "inherit"
		r.DefaultAuth = c.DefaultAuth
	}
}

// renameRequestFile renames the request's YAML file in place and updates
// info.name. The caller reloads the collection afterwards.
func renameRequestFile(c *collection, r *Request, newName string) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(T("临时请求不能重命名，请先另存为"))
	}
	newName = strings.TrimSpace(newName)
	if err := validEntryName(newName); err != nil {
		return err
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(r.ID)))
	newID := newName + ".yml"
	if dir != "." && dir != "" {
		newID = dir + "/" + newName + ".yml"
	}
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if newPath == oldPath {
		if err := writeRequestName(oldPath, newName); err != nil {
			return err
		}
		r.Name = newName
		return nil
	}
	if _, err := os.Stat(newPath); err == nil {
		return fmt.Errorf(T("%q 已存在"), newName)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := writeRequestName(newPath, newName); err != nil {
		_ = os.Rename(newPath, oldPath)
		return err
	}
	r.Name, r.ID = newName, newID
	return nil
}

func deleteRequestFile(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(T("临时请求没有可删除的文件"))
	}
	_, err := moveToTrash(c, r.ID)
	return err
}

// moveRequestFile moves a request into another folder ("" is the collection
// root) without rewriting its YAML, so unknown fields and metadata survive.
// The caller reloads the collection after a successful move.
func moveRequestFile(c *collection, r *Request, targetFolder string) (string, error) {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return "", errors.New(T("临时请求不能移动，请先另存为"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" && findFolder(c, targetFolder) == nil {
		return "", fmt.Errorf(T("目标分组 %q 不存在"), targetFolder)
	}
	if targetFolder == strings.Trim(filepath.ToSlash(r.Folder), "/") {
		return r.ID, nil
	}
	name := filepath.Base(filepath.FromSlash(r.ID))
	newID := name
	if targetFolder != "" {
		newID = targetFolder + "/" + name
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(T("目标分组已有同名文件 %q"), name)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	r.ID = newID
	r.Folder = targetFolder
	return newID, nil
}

// nextFolderSeq returns the next info.seq among a folder's siblings.
func nextFolderSeq(c *collection, parent string) int {
	seq := 1
	var siblings []*folder
	if parent == "" {
		siblings = c.Folders
	} else if f := findFolder(c, parent); f != nil {
		siblings = f.Children
	}
	for _, f := range siblings {
		if f.Seq >= seq {
			seq = f.Seq + 1
		}
	}
	return seq
}

// createFolder makes a real folder with a folder.yml and returns its path
// relative to the collection root. The caller reloads the collection.
func createFolder(c *collection, parent, name string) (string, error) {
	if c == nil || c.Dir == "" {
		return "", errors.New(T("请先打开磁盘集合再新建分组"))
	}
	name = strings.TrimSpace(name)
	if err := validEntryName(name); err != nil {
		return "", err
	}
	parent = strings.Trim(filepath.ToSlash(parent), "/")
	rel := name
	if parent != "" {
		if findFolder(c, parent) == nil {
			return "", fmt.Errorf(T("父分组 %q 不存在"), parent)
		}
		rel = parent + "/" + name
	}
	dir := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf(T("分组 %q 已存在"), name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ff := &explorer.FolderFile{}
	ff.Info.Name = name
	ff.Info.Type = "folder"
	ff.Info.Seq = nextFolderSeq(c, parent)
	ff.Meta.UID = newPackageUID("folder")
	if err := explorer.WriteFolder(filepath.Join(dir, "folder.yml"), ff); err != nil {
		return "", err
	}
	return rel, nil
}

const trashDir = ".trash"

// moveToTrash moves a collection-relative file or directory into .trash and
// returns its trash-relative path. The original path is gone, so callers can
// reload the tree exactly as before.
func moveToTrash(c *collection, rel string) (string, error) {
	if c == nil || c.Dir == "" || rel == "" {
		return "", errors.New(T("没有可删除的磁盘条目"))
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if _, err := os.Stat(src); err != nil {
		return "", err
	}
	dir := filepath.Join(c.Dir, trashDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := time.Now().Format("20060102-150405.000") + "-" + filepath.Base(rel)
	dest := filepath.Join(dir, name)
	if err := os.Rename(src, dest); err != nil {
		return "", err
	}
	_ = os.WriteFile(dest+".origin", []byte(filepath.ToSlash(rel)), 0o600)
	return filepath.ToSlash(filepath.Join(trashDir, name)), nil
}

// restoreFromTrash moves a .trash entry back to a collection-relative path.
func restoreFromTrash(c *collection, trashRel, destRel string) error {
	if c == nil || c.Dir == "" || trashRel == "" || destRel == "" {
		return errors.New(T("无效的回收站恢复路径"))
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	dest := filepath.Join(c.Dir, filepath.FromSlash(destRel))
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf(T("目标位置已存在：%s"), destRel)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dest)
}

// trashEntries lists .trash contents for a future restore panel.
func trashEntries(c *collection) []string {
	if c == nil || c.Dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(c.Dir, trashDir))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".origin") {
			continue
		}
		out = append(out, filepath.ToSlash(filepath.Join(trashDir, e.Name())))
	}
	return out
}

// trashOrigin reads the original collection-relative path recorded when the
// entry was deleted. Old trash entries without a sidecar fall back to the file
// name after the timestamp.
func trashOrigin(c *collection, trashRel string) string {
	if c == nil || c.Dir == "" || trashRel == "" {
		return ""
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	if b, err := os.ReadFile(src + ".origin"); err == nil && strings.TrimSpace(string(b)) != "" {
		return filepath.ToSlash(strings.TrimSpace(string(b)))
	}
	name := filepath.Base(trashRel)
	if i := strings.Index(name, "-"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func restoreTrashEntry(c *collection, trashRel string) error {
	origin := trashOrigin(c, trashRel)
	if origin == "" {
		return errors.New(T("找不到回收站条目的原路径"))
	}
	return restoreFromTrash(c, trashRel, origin)
}

func deleteTrashEntry(c *collection, trashRel string) error {
	if c == nil || c.Dir == "" || trashRel == "" {
		return errors.New(T("没有可删除的回收站条目"))
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	_ = os.Remove(path + ".origin")
	return nil
}

func emptyTrash(c *collection) error {
	for _, rel := range trashEntries(c) {
		if err := deleteTrashEntry(c, rel); err != nil {
			return err
		}
	}
	return nil
}

// cloneFolder deep-copies a folder, gives every copied folder/request/doc a
// fresh uid, and returns the new folder's collection-relative path.
func cloneFolder(c *collection, src *folder) (string, error) {
	if c == nil || c.Dir == "" || src == nil || src.Path == "" {
		return "", errors.New(T("没有可克隆的分组"))
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(src.Path)))
	if parent == "." {
		parent = ""
	}
	base := src.Name + T(" 副本")
	name := base
	for n := 2; ; n++ {
		rel := name
		if parent != "" {
			rel = parent + "/" + name
		}
		if findFolder(c, rel) == nil {
			break
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
	destRel := name
	if parent != "" {
		destRel = parent + "/" + name
	}
	srcDir := filepath.Join(c.Dir, filepath.FromSlash(src.Path))
	destDir := filepath.Join(c.Dir, filepath.FromSlash(destRel))
	if err := copyTree(srcDir, destDir); err != nil {
		return "", err
	}
	if err := rewriteCloneUIDs(c, destRel, name); err != nil {
		_ = os.RemoveAll(destDir)
		return "", err
	}
	return destRel, nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode().Perm())
	})
}

func rewriteCloneUIDs(c *collection, rel, rootName string) error {
	rootDir := filepath.Join(c.Dir, filepath.FromSlash(rel))
	return filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		name := info.Name()
		switch {
		case name == "folder.yml":
			ff, err := explorer.ReadFolder(path)
			if err != nil {
				return err
			}
			ff.Meta.UID = fmt.Sprintf("folder-%d", time.Now().UnixNano())
			if filepath.Dir(path) == rootDir {
				ff.Info.Name = rootName
			}
			return explorer.WriteFolder(path, ff)
		case strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml"):
			rf, err := explorer.ReadRequest(path)
			if err != nil {
				return err
			}
			rf.Meta.UID = fmt.Sprintf("request-%d", time.Now().UnixNano())
			return explorer.WriteRequest(path, rf)
		case strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".markdown"):
			d := loadDocFile(path, "", c.Dir)
			if d == nil {
				return nil
			}
			d.ID = newDocUID(d.Name)
			return saveDoc(c, d)
		}
		return nil
	})
}

// moveFolderBetweenCollections moves a folder directory, preserving its
// contents, and returns the destination-relative path. Cross-device moves fall
// back to a copy followed by removal.
func moveFolderBetweenCollections(srcCol *collection, srcRel string, dstCol *collection, targetParent string) (string, error) {
	if srcCol == nil || dstCol == nil || srcCol.Dir == "" || dstCol.Dir == "" {
		return "", errors.New(T("跨根移动需要两个磁盘集合"))
	}
	srcRel = strings.Trim(filepath.ToSlash(srcRel), "/")
	targetParent = strings.Trim(filepath.ToSlash(targetParent), "/")
	if srcRel == "" {
		return "", errors.New(T("不能移动集合根"))
	}
	if targetParent == srcRel || strings.HasPrefix(targetParent, srcRel+"/") {
		return "", errors.New(T("不能把分组移动到自身内部"))
	}
	if targetParent != "" && findFolder(dstCol, targetParent) == nil {
		return "", fmt.Errorf(T("目标分组 %q 不存在"), targetParent)
	}
	name := filepath.Base(filepath.FromSlash(srcRel))
	destRel := name
	if targetParent != "" {
		destRel = targetParent + "/" + name
	}
	if srcCol == dstCol {
		if destRel == srcRel {
			return srcRel, nil
		}
		if strings.HasPrefix(destRel, srcRel+"/") {
			return "", errors.New(T("不能把分组移动到自身内部"))
		}
	}
	src := filepath.Join(srcCol.Dir, filepath.FromSlash(srcRel))
	dest := filepath.Join(dstCol.Dir, filepath.FromSlash(destRel))
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf(T("目标位置已有同名分组 %q"), name)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(src, dest); err != nil {
		if err := copyTree(src, dest); err != nil {
			return "", err
		}
		if err := os.RemoveAll(src); err != nil {
			return "", err
		}
	}
	return destRel, nil
}

// renameFolder moves the directory and rewrites folder.yml info.name.
func renameFolder(c *collection, f *folder, newName string) (string, error) {
	if c == nil || c.Dir == "" || f == nil || f.Path == "" {
		return "", errors.New(T("没有可重命名的分组"))
	}
	newName = strings.TrimSpace(newName)
	if err := validEntryName(newName); err != nil {
		return "", err
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f.Path)))
	if parent == "." {
		parent = ""
	}
	newRel := newName
	if parent != "" {
		newRel = parent + "/" + newName
	}
	if newRel == f.Path {
		return f.Path, nil
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(f.Path))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newRel))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(T("分组 %q 已存在"), newName)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	ff, err := explorer.ReadFolder(filepath.Join(newPath, "folder.yml"))
	if err != nil {
		_ = os.Rename(newPath, oldPath)
		return "", err
	}
	ff.Info.Name = newName
	if err := explorer.WriteFolder(filepath.Join(newPath, "folder.yml"), ff); err != nil {
		_ = os.Rename(newPath, oldPath)
		return "", err
	}
	return newRel, nil
}

// deleteFolder moves a folder into .trash.
func deleteFolder(c *collection, f *folder) (string, error) {
	if f == nil || f.Path == "" {
		return "", errors.New(T("没有可删除的分组"))
	}
	return moveToTrash(c, f.Path)
}
