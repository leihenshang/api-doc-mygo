package model

// Request is one HTTP/gRPC request, with the same sections the checklist
// lists for a request file: params, body, headers, auth, vars, scripts, docs.
type Request struct {
	ID string
	// UID is the file's meta.uid. Sync addresses entries by it, while the tree
	// addresses requests by their relative path (ID); both must survive a save.
	UID      string
	Name     string
	Folder   string
	Seq      int
	Kind     string // http | grpc | sse | websocket
	GRPC     *GRPCConfig
	Root     string // collection directory, runtime only
	Method   string
	URL      string
	Summary  string
	Params   []KV
	Headers  []KV
	BodyType string // none / json / text / form
	BodyRaw  string
	// BodyData is Bruno's legacy data field; the shared format keeps both Data
	// and Raw, and the sync contract prefers Data when it is non-empty.
	BodyData string
	BodyForm []KV
	Fields   []Field
	// BodyDescs is the legacy path→note map kept for round-trip and sync.
	BodyDescs map[string]string
	AuthType  string // none / basic / bearer / apikey
	AuthUser  string
	AuthPass  string
	AuthToken string
	AuthKey   string
	AuthValue string
	AuthIn    string // header / query
	Vars      []KV
	// Globals mirrors the collection's globals.yml for variable substitution.
	// It is a read-only copy filled when the request is loaded: it ranks below
	// environment and request variables, so a project-level value can still be
	// overridden per environment. Not persisted per request.
	Globals         []KV
	ScriptPre       string
	ScriptPost      string
	Assertions      []Assertion
	Docs            string
	TimeoutSec      int
	InsecureSSL     *bool // nil follows the global setting; true ignores certs
	FollowRedirects *bool
	MaxRedirects    int
	// ReadOnly requests come from a share link: they can be sent and copied as
	// cURL, but never edited, saved or recorded in history.
	ReadOnly  bool
	EncodeURL *bool
	Examples  []ResponseExample
	Mock      *MockRule
	Extract   []ExtractRule
	// RespDoc is the response-side documentation stored in the file's
	// top-level respdoc block, shared with the desktop client.
	RespDoc *RespDoc
	// Lifecycle metadata is owned by the server: mygo shows it and never
	// pushes it back.
	LifecycleStatus   int
	Version           string
	DeprecatedAt      string
	DefaultHeaders    []KV
	DefaultAuth       *AuthDefaults
	DefaultParams     []KV   // params inherited from collection/folder scope
	DefaultScriptPre  string // script inherited from collection/folder scope
	DefaultScriptPost string
	// CollectionVars / FolderVars 是集合与分组级变量（分组优先于集合，二者都优先于环境）。
	CollectionVars []KV
	FolderVars     []KV
	DiskHash       string
}

// Folder holds requests, documents and subfolders of a collection.
type Folder struct {
	UID      string // folder.yml meta.uid; sync addresses folders by it
	Name     string
	Path     string
	Seq      int
	Requests []*Request
	Docs     []*MDDoc
	Children []*Folder
	// Local scope settings: params/headers/scripts/auth set on this folder.
	// Stored under a dedicated key in folder.yml so the server can later take
	// ownership of the same block without changing the on-disk layout.
	Settings *ScopeDefaults
}

// Clone makes an independent draft so the on-disk request is not edited
// until the user saves.
func (r *Request) Clone() *Request {
	c := *r
	c.Params = cloneKVs(r.Params)
	c.Headers = cloneKVs(r.Headers)
	c.BodyForm = cloneKVs(r.BodyForm)
	c.Vars = cloneKVs(r.Vars)
	c.Globals = cloneKVs(r.Globals)
	c.CollectionVars = cloneKVs(r.CollectionVars)
	c.FolderVars = cloneKVs(r.FolderVars)
	c.Fields = append([]Field(nil), r.Fields...)
	c.Assertions = append([]Assertion(nil), r.Assertions...)
	if len(r.BodyDescs) > 0 {
		c.BodyDescs = make(map[string]string, len(r.BodyDescs))
		for k, v := range r.BodyDescs {
			c.BodyDescs[k] = v
		}
	} else {
		c.BodyDescs = nil
	}
	if r.InsecureSSL != nil {
		v := *r.InsecureSSL
		c.InsecureSSL = &v
	}
	c.RespDoc = r.RespDoc.Clone()
	if r.GRPC != nil {
		g := *r.GRPC
		g.Imports = append([]string(nil), r.GRPC.Imports...)
		g.Metadata = cloneKVs(r.GRPC.Metadata)
		if r.GRPC.TLS != nil {
			t := *r.GRPC.TLS
			g.TLS = &t
		}
		c.GRPC = &g
	}
	return &c
}

// EnsureRespDoc returns the request's block, creating it on first edit.
func (r *Request) EnsureRespDoc() *RespDoc {
	if r.RespDoc == nil {
		r.RespDoc = &RespDoc{}
	}
	return r.RespDoc
}

func cloneKVs(in []KV) []KV { return append([]KV(nil), in...) }

// Collection is one root opened in the tree.
type Collection struct {
	Name string
	// UID is the collection's identity across machines, from opencollection.yml's
	// meta.uid. It is the id an MCP client uses to name this root, so it has to
	// be stable: a rename of the directory must not change it. The built-in
	// sample collection is not backed by a manifest and leaves it empty.
	UID            string
	DefaultHeaders []KV
	DefaultAuth    *AuthDefaults
	// Local settings editable from the overview page. They mirror the
	// server-owned defaults for headers/auth and add params/scripts; a future
	// server implementation can own this block without a layout change.
	Settings       *ScopeDefaults
	Dir            string
	Folders        []*Folder
	Requests       []*Request
	Docs           []*MDDoc
	Envs           map[string]*Environment
	Globals        []KV
	EnvOrder       []string
	SortMode       int
	Binding        SyncBinding
	Version        string
	VersionWarning string
	ReadOnly       bool
	ShareURL       string
}
