package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/secretbox"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/model"
	"gopkg.in/yaml.v3"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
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
	Pre []scopeVarFile `yaml:"pre-request"`
}

type requestScriptFile struct {
	Pre  string `yaml:"pre"`
	Post string `yaml:"post"`
}

type requestAssertFile struct {
	Name string `yaml:"name"`
	Expr string `yaml:"expr"`
}

func ExtraYAML(extra map[string]any, key string, out any) bool {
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

func ReadYAML(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(b, out)
}

func ToKVs(in []kvFile) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func ToEnvKVs(in []explorer.EnvVar) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{UID: k.UID, Name: k.Name, Value: k.Value, Enabled: k.Enabled, Secret: k.Secret})
	}
	return out
}

func FromEnvKVs(in []KV) []explorer.EnvVar {
	out := make([]explorer.EnvVar, 0, len(in))
	for _, k := range in {
		out = append(out, explorer.EnvVar{UID: k.UID, Name: k.Name, Value: k.Value, Enabled: k.Enabled, Secret: k.Secret})
	}
	return out
}

func ToFields(in []fieldFile) []Field {
	return append([]Field(nil), in...)
}

// ErrNeedsInit reports a directory that has no opencollection.yml. It is
// distinct from every other load failure because it is the one case the user
// can resolve: the caller may offer to initialise the directory instead of
// showing an error. Errors from LoadCollection wrap it, so errors.Is works.
var ErrNeedsInit = errors.New(i18n.T("目录不是集合（缺少 opencollection.yml）"))

// LoadCollection reads one collection root. A missing manifest is reported
// as ErrNeedsInit so callers can offer to initialise the directory; any other
// failure means the directory cannot be read as a collection.
// ExcludedFromTree reports whether a directory under a collection is storage
// the tree must not show: hidden ones, the asset store, the response examples
// and the environments map all belong to the app, not to the API.
//
// One function for every scan (root, sub-folder, directory snapshot): the three
// used to carry their own lists, and `examples/` was missing from two of them,
// so saved response examples showed up as an ordinary folder with requests in
// it — listed by MCP, run by the collection runner.
func ExcludedFromTree(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "assets", "environments", "examples":
		return true
	}
	return false
}

func LoadCollection(dir string) (*collection, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// 结构未变时直接返回上次的树：目录 mtime 覆盖增删改名，文件内容变化由
	// per-file 缓存覆盖，两层互补。快照必须在解析前取，解析期间发生的写入
	// 会让下一次比较失败——失败方向是安全的（多一次全量，不会读到旧数据）。
	snap := takeDirSnapshot(abs)
	if c := cachedCollection(abs, snap); c != nil {
		return c, nil
	}
	manifest := filepath.Join(abs, "opencollection.yml")
	if _, err := os.Stat(manifest); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s: %w", dir, ErrNeedsInit)
		}
		return nil, fmt.Errorf(i18n.T("%s: %w（目录需要 opencollection.yml）"), dir, err)
	}
	mf, err := explorer.ReadManifest(manifest)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("读 opencollection.yml: %w"), err)
	}
	name := mf.Info.Name
	if name == "" {
		name = filepath.Base(abs)
	}
	c := &collection{Name: name, UID: mf.Meta.UID, Dir: abs, Envs: map[string]*environment{}, Settings: LoadCollectionScope(abs)}
	c.Binding = LoadSyncBinding(abs)
	// A missing version means a file from before the field existed: it is
	// 1.0.0 by definition. A newer major still loads, with a warning, because
	// unknown fields are preserved and refusing to open would hide the data.
	c.Version, c.VersionWarning = explorer.CheckManifestVersion(mf)
	if mf.Defaults != nil {
		c.DefaultHeaders = ToKVs(mf.Defaults.Headers)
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
			env := &environment{Name: envName, UID: ef.UID, Vars: ToEnvKVs(ef.Vars), Secrets: map[string]string{}, Extra: ef.Extra}
			if sf, err := explorer.ReadSecrets(filepath.Join(envDir, envName+".secrets.yml")); err == nil {
				for k, v := range sf.Secrets {
					plain, err := secretbox.Unseal(v)
					if err != nil {
						// Keep the ciphertext so a save on this machine (which
						// cannot read it) writes it back unchanged instead of
						// deleting the secret the real key holder can read.
						env.SecretsErr = err.Error()
						if env.UnreadableSecrets == nil {
							env.UnreadableSecrets = map[string]string{}
						}
						env.UnreadableSecrets[k] = v
						plain = ""
					}
					env.Secrets[k] = plain
					// Mirror the plaintext into the row's Value when it was
					// unsealed. The editor writes env.Vars, so a row whose Value
					// stays empty loses its secret the moment the user renames
					// it or unticks 敏感 (the save then looks up Secrets[newName]
					// and finds nothing). SaveEnvironment still writes "" to the
					// main file for secret rows and re-seals the value.
					found := false
					for i := range env.Vars {
						if env.Vars[i].Name == k {
							if plain != "" && env.Vars[i].Secret && env.Vars[i].Value == "" {
								env.Vars[i].Value = plain
							}
							found = true
							break
						}
					}
					if !found {
						env.Vars = append(env.Vars, KV{Name: k, Value: plain, Enabled: true, Secret: true})
					}
				}
			}
			c.Envs[envName] = env
			c.EnvOrder = append(c.EnvOrder, envName)
		}
		sort.Strings(c.EnvOrder)
	}

	// Requests at the root.
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	root := &folder{Name: name, Path: ""}
	for _, e := range entries {
		if e.IsDir() {
			if ExcludedFromTree(e.Name()) {
				continue
			}
			// docs/ is an ordinary folder in the tree, as in the desktop client.
			root.Children = append(root.Children, LoadFolder(abs, e.Name(), "", abs))
			continue
		}
		// A .md at the collection root is a document; other .yml are requests.
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			if d := LoadDocFile(filepath.Join(abs, e.Name()), "", abs); d != nil {
				c.Docs = append(c.Docs, d)
			}
			continue
		}
		if r := loadRequestFileWithStat(filepath.Join(abs, e.Name()), "", abs, e); r != nil {
			c.Requests = append(c.Requests, r)
		}
	}
	c.Docs = SortDocs(c.Docs)
	c.Folders = root.Children
	ApplyCollectionDefaults(c, root)
	adoptCollectionUID(c, manifest, mf)
	// 补写 uid 会改 opencollection.yml 与根目录 mtime，所以用补写后的快照存：
	// 否则下一次加载永远比不上，短路形同虚设。
	storeCollection(abs, takeDirSnapshot(abs), c)
	return c, nil
}

// adoptCollectionUID gives a collection a stable identity when its manifest has
// none, which is the case for collections created before meta.uid existed.
//
// It has to be written back, not computed per load: the uid is what an MCP
// client uses to name the collection, so a value that changed between sessions
// would make every copied prompt stale. A write failure is not fatal — the
// collection still opens, and the next load retries — but it does leave the uid
// empty, so callers must treat empty as "no id yet" rather than as a name.
func adoptCollectionUID(c *collection, manifestPath string, mf *explorer.Manifest) {
	if c.UID != "" || c.Dir == "" {
		return
	}
	c.UID = NewPackageUID("collection")
	updated := *mf
	updated.Meta.UID = c.UID
	if err := explorer.WriteManifest(manifestPath, &updated, c.Version); err != nil {
		return
	}
}

// mergeScope layers a folder's local settings over the inherited scope.
// A field the folder left empty keeps the inherited value, so a folder can
// override just params or just auth without restating the rest.
//
// Params and headers merge by name, not by replacing the whole list: a folder
// that adds one header used to drop every collection-level header, so the
// collection's 公共 header stopped reaching the requests under that folder.
// A folder row with the same name replaces the inherited one; the rest of the
// inherited rows stay.
func mergeScope(base, over *ScopeDefaults) *ScopeDefaults {
	if over == nil {
		return base
	}
	out := base.Clone()
	if out == nil {
		out = &ScopeDefaults{}
	}
	if len(over.Params) > 0 {
		out.Params = mergeScopeKVs(out.Params, over.Params)
	}
	if len(over.Headers) > 0 {
		out.Headers = mergeScopeKVs(out.Headers, over.Headers)
	}
	if len(over.Vars) > 0 {
		out.Vars = mergeScopeKVs(out.Vars, over.Vars)
	}
	if over.ScriptPre != "" {
		out.ScriptPre = over.ScriptPre
	}
	if over.ScriptPost != "" {
		out.ScriptPost = over.ScriptPost
	}
	if over.Auth != nil {
		a := *over.Auth
		out.Auth = &a
	}
	return out
}

// collectionScope is the base every request inherits: locally editable
// settings first, then the server-owned defaults for headers/auth when the
// local block left them empty.
func collectionScope(c *collection) *ScopeDefaults {
	s := c.Settings.Clone()
	if s == nil {
		s = &ScopeDefaults{}
	}
	if len(s.Headers) == 0 && len(c.DefaultHeaders) > 0 {
		s.Headers = CloneKVs(c.DefaultHeaders)
	}
	if s.Auth == nil && c.DefaultAuth != nil {
		a := *c.DefaultAuth
		s.Auth = &a
	}
	return s
}

func applyScopeToRequest(r *Request, s *ScopeDefaults) {
	if s == nil || r == nil {
		return
	}
	r.DefaultParams = CloneKVs(s.Params)
	r.DefaultHeaders = CloneKVs(s.Headers)
	r.DefaultAuth = s.Auth
	r.DefaultScriptPre = s.ScriptPre
	r.DefaultScriptPost = s.ScriptPost
}

func ApplyCollectionDefaults(c *collection, root *folder) {
	if c == nil || root == nil {
		return
	}
	base := collectionScope(c)
	var walk func(*folder, *ScopeDefaults, []KV)
	walk = func(f *folder, scope *ScopeDefaults, folderVars []KV) {
		effective := mergeScope(scope, f.Settings)
		ownVars := folderVars
		if f.Settings != nil && len(f.Settings.Vars) > 0 {
			ownVars = mergeScopeKVs(folderVars, f.Settings.Vars)
		}
		for _, r := range f.Requests {
			applyScopeToRequest(r, effective)
			r.CollectionVars = CloneKVs(base.Vars)
			r.FolderVars = CloneKVs(ownVars)
		}
		for _, child := range f.Children {
			walk(child, effective, ownVars)
		}
	}
	walk(root, base, nil)
	for _, r := range c.Requests {
		applyScopeToRequest(r, base)
		r.CollectionVars = CloneKVs(base.Vars)
		r.FolderVars = nil
	}
}

func SortDocs(in []*mdDoc) []*mdDoc {
	out := append([]*mdDoc(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// LoadFolder reads one folder directory. base is the directory to scan, prefix
// is the folder's path from the collection root, and root is the collection
// root itself.
//
// root must stay the collection root on recursion, never the parent directory:
// request and document IDs are relative to it. Passing the parent made every
// folder below the first level lose its first segment ("a/x.yml" instead of
// "_mcp_probe/a/x.yml"), so the ID a writer returned no longer resolved.
func LoadFolder(base, name, prefix, root string) *folder {
	path := filepath.Join(base, name)
	full := name
	if prefix != "" {
		full = prefix + "/" + name
	}
	// One read of folder.yml: the name, seq and uid and the folder's local
	// scope all live in that file, and it used to be opened twice per folder
	// (once by LoadFolderScope, once here).
	f := &folder{Name: name, Path: full}
	if ff, err := explorer.ReadFolder(filepath.Join(path, "folder.yml")); err == nil {
		f.Settings = scopeFromExtra(ff.Extra, scopeKeyFolder)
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
			if ExcludedFromTree(e.Name()) {
				continue
			}
			f.Children = append(f.Children, LoadFolder(path, e.Name(), full, root))
			continue
		}
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			// A README without our frontmatter is repository documentation
			// (install notes, conventions), not part of the API spec, and the
			// desktop client hides it too. One that carries the uid/name/seq
			// header was created by this app, so it stays visible: hiding it
			// made create_doc report success and the document then vanish
			// from list_docs/get_doc after the next reload.
			if strings.EqualFold(e.Name(), "README.md") && !DocHasFrontmatter(filepath.Join(path, e.Name())) {
				continue
			}
			if d := LoadDocFile(filepath.Join(path, e.Name()), full, root); d != nil {
				f.Docs = append(f.Docs, d)
			}
			continue
		}
		if r := loadRequestFileWithStat(filepath.Join(path, e.Name()), full, root, e); r != nil {
			f.Requests = append(f.Requests, r)
		}
	}
	f.Docs = SortDocs(f.Docs)
	return f
}

func LoadRequestFile(path, folderPath, root string) *Request {
	return loadRequestFileWithStat(path, folderPath, root, nil)
}

// loadRequestFileWithStat is LoadRequestFile for a caller that already walked the
// directory. ReadDir returns a DirEntry whose Info() is one batched call for the
// whole directory, while a per-file os.Stat is one syscall each — measured at
// 5% of the cost (1ms vs 23ms for 500 files). Nothing else changes.
func loadRequestFileWithStat(path, folderPath, root string, entry os.DirEntry) *Request {
	name := filepath.Base(path)
	if name == "folder.yml" || name == "opencollection.yml" || name == "field_mappings.yml" ||
		!strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
		return nil
	}
	// A root-level globals.yml from before application-level globals were
	// removed is not a request: ignore it without deleting the file. A request
	// with that name inside a folder is still a normal request.
	if folderPath == "" {
		if lower := strings.ToLower(name); lower == "globals.yml" || lower == "globals.yaml" {
			return nil
		}
	}
	// 解析结果按 mtime+size 复用：重载时绝大多数文件没变，省掉读盘与两次 YAML
	// 解析。*Request 每次都是新对象，装配段只读 rf，所以共享 rf 不会让两处编辑
	// 互相污染。DiskHash 也一并缓存，否则命中后仍要读一次文件算哈希。
	info, statErr := statFor(entry, path)
	rf, diskHash := cachedRequestFile(path, root, info)
	if rf == nil {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		diskHash = FileHash(b)
		if rf, err = explorer.DecodeRequest(b); err != nil {
			return nil
		}
		if statErr == nil {
			storeRequestFile(path, root, rf, diskHash, info)
		}
	}
	if rf.Info.Type != "" && rf.Info.Type != "http" && rf.Info.Type != "grpc" && rf.Info.Type != "sse" && rf.Info.Type != "websocket" {
		return nil
	}
	var vars requestVarsFile
	ExtraYAML(rf.Extra, "vars", &vars)
	var script requestScriptFile
	ExtraYAML(rf.Extra, "script", &script)
	var asserts []requestAssertFile
	ExtraYAML(rf.Extra, "assert", &asserts)
	var mock mockRule
	hasMock := ExtraYAML(rf.Extra, "mock", &mock)
	var extracts []ExtractRule
	ExtraYAML(rf.Extra, "extract", &extracts)

	kind := rf.Info.Type
	if kind == "" {
		kind = "http"
	}
	reqVars, unreadableVars := scopeVarsToModel(vars.Pre)
	r := &Request{
		ID:              RelID(path, root),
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
		Params:          ToKVs(rf.HTTP.Params),
		Headers:         ToKVs(rf.HTTP.Headers),
		BodyType:        rf.HTTP.Body.Type,
		BodyRaw:         rf.HTTP.Body.Raw,
		BodyData:        rf.HTTP.Body.Data,
		BodyForm:        ToKVs(rf.HTTP.Body.Form),
		Fields:          ToFields(rf.HTTP.Body.Fields),
		BodyDescs:       cloneDescs(rf.HTTP.Body.Descs),
		Vars:            reqVars,
		VarsErr:         strings.Join(unreadableVars, "、"),
		ScriptPre:       script.Pre,
		ScriptPost:      script.Post,
		Docs:            rf.Docs,
	}
	if rf.GRPC != nil {
		r.Kind = "grpc"
		r.GRPC = &grpcConfig{
			Target: rf.GRPC.Target, Service: rf.GRPC.Service, Method: rf.GRPC.Method,
			Proto: rf.GRPC.Proto, Imports: append([]string(nil), rf.GRPC.Imports...),
			Metadata: ToKVs(rf.GRPC.Metadata), Message: rf.GRPC.Message,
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
		// nil/false both mean "follow the global TLS setting": the request only
		// stores an explicit opt-in to ignoring certificates.
		if settings.InsecureSSL != nil && *settings.InsecureSSL {
			v := true
			r.InsecureSSL = &v
		}
		r.FollowRedirects = settings.FollowRedirects
		r.MaxRedirects = settings.MaxRedirects
		r.EncodeURL = settings.EncodeURL
	}
	// Response documentation is HTTP-only, matching the desktop client: gRPC
	// requests keep no respdoc block.
	if kind != "grpc" {
		r.RespDoc = model.LoadRespDoc(rf.Extra)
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
	r.DiskHash = diskHash
	return r
}

func FileHash(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func RelID(path, root string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// SaveRequest writes an edited request back to its YAML file. The format is
// deliberately the same shape LoadRequestFile reads.
func SaveRequest(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r.ID == "" {
		return errors.New(i18n.T("临时请求只能「另存为」，不能保存到集合"))
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	if r.DiskHash != "" {
		if old, err := os.ReadFile(path); err == nil && FileHash(old) != r.DiskHash {
			return &ExternalModifiedError{Path: r.ID, CurrentVersion: docContentVersion(old)}
		}
	}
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
			Params:  FromKVs(r.Params),
			Headers: FromKVs(r.Headers),
			Body: explorer.Body{
				Type:   r.BodyType,
				Data:   r.BodyData,
				Raw:    r.BodyRaw,
				Form:   FromKVs(r.BodyForm),
				Descs:  cloneDescs(r.BodyDescs),
				Fields: FromFields(r.Fields),
			},
		},
		Settings: &explorer.RequestSettings{
			TimeoutSec:      r.TimeoutSec,
			InsecureSSL:     r.InsecureSSL,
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
			Metadata: FromKVs(r.GRPC.Metadata), Message: r.GRPC.Message,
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
	// 走缓存：重载通常刚刚解析过这个文件，`SaveRequest` 又要读同一次内容。
	// Extra 必须深拷贝——缓存里的 map 是只读的共享值，直接挂给 rf 后下面的
	// rf.Extra["vars"] = … 会污染缓存，让下一次装载读到本次写入的字段。
	if old := cachedRequestFileFor(path, c.Dir); old != nil {
		rf.Meta = old.Meta
		rf.Extra = cloneExtra(old.Extra)
	} else if old, err := explorer.ReadRequest(path); err == nil {
		rf.Meta = old.Meta
		rf.Extra = old.Extra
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
	reqVars, err := scopeVarsFromModel(r.Vars)
	if err != nil {
		return err
	}
	rf.Extra["vars"] = requestVarsFile{Pre: reqVars}
	rf.Extra["script"] = requestScriptFile{Pre: r.ScriptPre, Post: r.ScriptPost}
	asserts := make([]requestAssertFile, 0, len(r.Assertions))
	for _, a := range r.Assertions {
		asserts = append(asserts, requestAssertFile{Name: a.Name, Expr: a.Expr})
	}
	rf.Extra["assert"] = asserts
	if r.Mock != nil {
		rf.Extra["mock"] = r.Mock
	} else {
		// 规则被清空时必须把旧键删掉：Extra 是从磁盘上的旧文件继承来的，
		// 只写不删会让「清除规则」在重载后又冒出来（respdoc 一直是这么做的）。
		delete(rf.Extra, "mock")
	}
	// Write the respdoc block the desktop client also reads. An empty doc is
	// removed instead of written as {}, so clearing the type cleans the file.
	if kind != "grpc" {
		if doc := r.RespDoc; doc != nil && !doc.IsEmpty() {
			rf.Extra["respdoc"] = doc.ToExtra()
		} else {
			delete(rf.Extra, "respdoc")
		}
	}
	rf.Extra["extract"] = r.Extract
	old, _ := os.ReadFile(path)
	if err := explorer.WriteRequest(path, rf); err != nil {
		return err
	}
	// 写盘后必须让两级缓存都失效：
	// - 文件级：mtime 精度可能停在原地，命中写之前的解析结果；
	// - 集合级：改内容不改目录 mtime，短路会直接返回旧树。
	InvalidateRequest(path)
	DropCollectionCache(c.Dir)
	var written []byte
	if b, err := os.ReadFile(path); err == nil {
		r.DiskHash = FileHash(b)
		written = b
	}
	_ = RecordEditRevision(c, r.ID, r.UID, "request", r.Name, currentEditHistorySource(), old, written)
	return nil
}

func FromKVs(in []KV) []kvFile {
	out := make([]kvFile, 0, len(in))
	for _, k := range in {
		out = append(out, kvFile{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: k.Enabled, Type: k.Type})
	}
	return out
}

func FromFields(in []Field) []fieldFile {
	return append([]fieldFile(nil), in...)
}

// ValidEntryName rejects names that would escape their folder or break the
// collection layout. It is shared by request and document renaming.
func ValidEntryName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(i18n.T("名称不能为空"))
	}
	if name == "." || name == ".." {
		return errors.New(i18n.T("名称不合法"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return errors.New(i18n.T("名称不能包含路径分隔符或特殊字符"))
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return errors.New(i18n.T("名称不能包含换行或制表符"))
	}
	return nil
}

// FindRequest resolves a request by its ID (path relative to the collection
// root) across the tree.
func FindRequest(c *collection, id string) *Request {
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

// AllRequests returns every request in a collection, root and folders alike.
func AllRequests(c *collection) []*Request {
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

// AllFolders returns every folder in a collection, nested ones included, in
// tree order. MCP resolves a folder by uid or path and cannot do that by
// recursing the tree itself.
func AllFolders(c *collection) []*folder {
	if c == nil {
		return nil
	}
	var out []*folder
	var walk func([]*folder)
	walk = func(folders []*folder) {
		for _, f := range folders {
			out = append(out, f)
			walk(f.Children)
		}
	}
	walk(c.Folders)
	return out
}

// mergeScopeKVs layers one scope's rows over the inherited ones by name: a row
// in over replaces the inherited row with the same name, the remaining
// inherited rows are kept.
func mergeScopeKVs(inherited, over []KV) []KV {
	overNames := make(map[string]bool, len(over))
	for _, k := range over {
		// 停用行在解析时等同不存在，不能把上层/父分组的同名启用变量顶掉。
		if k.Enabled {
			overNames[k.Name] = true
		}
	}
	out := make([]KV, 0, len(inherited)+len(over))
	for _, k := range inherited {
		if !overNames[k.Name] {
			out = append(out, k)
		}
	}
	return append(out, CloneKVs(over)...)
}
