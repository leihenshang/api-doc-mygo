package main

import (
	"context"
	"fmt"
	"time"

	"api-doc-mygo/internal/fields"

	"github.com/egoist/mygo/ui"
)

// KV is one enabled row of a query-string, header or variable table.
type KV struct {
	UID         string `yaml:"uid,omitempty"`
	Name        string `yaml:"name"`
	Value       string `yaml:"value"`
	Description string `yaml:"description,omitempty"`
	Enabled     bool   `yaml:"enabled"`
	Type        string `yaml:"type,omitempty"`
	Secret      bool   `yaml:"secret,omitempty"`
}

// Field is the field-table row shared with internal/fields.
type Field = fields.Field

// Assertion is a check evaluated after a response arrives.
type Assertion struct {
	Name string `yaml:"name"`
	Expr string `yaml:"expr"`
}

// ExtractRule pulls a value out of a response into a runner variable.
type ExtractRule struct {
	Name     string `yaml:"name" json:"name"`
	JSONPath string `yaml:"json,omitempty" json:"json,omitempty"`
	Header   string `yaml:"header,omitempty" json:"header,omitempty"`
	Status   bool   `yaml:"status,omitempty" json:"status,omitempty"`
}

// authDefaults is the collection-level auth copied into requests. It is
// runtime-only: requests with auth: inherit apply it without rewriting YAML.
type authDefaults struct {
	Type  string
	User  string
	Pass  string
	Token string
	Key   string
	Value string
	In    string
}

// mockRule is a request-level Mock stub read from the request YAML's `mock:`
// block. Presence of the block enables the rule.
type mockRule struct {
	Status  int    `yaml:"status" json:"status"`
	DelayMs int    `yaml:"delayMs" json:"delayMs"`
	Body    string `yaml:"body" json:"body"`
	Headers []KV   `yaml:"headers" json:"headers,omitempty"`
}

// grpcTLS mirrors settings for a gRPC request.
type grpcTLS struct {
	Mode               string
	CA                 string
	Cert               string
	Key                string
	InsecureSkipVerify bool
}

// grpcConfig is the request-level gRPC definition. Service/Method identify the
// RPC; Proto is relative to the collection root.
type grpcConfig struct {
	Target   string
	Service  string
	Method   string
	Proto    string
	Imports  []string
	Metadata []KV
	Message  string
	Stream   string // unary | server
	Compress string
	TLS      *grpcTLS
}

// Request is one HTTP/gRPC request, with the same sections the checklist lists
// for a request file: params, body, headers, auth, vars, scripts and docs.
type Request struct {
	ID string
	// UID is the file's meta.uid. Sync addresses entries by it, while the tree
	// addresses requests by their relative path (ID); both must survive a save.
	UID             string
	Name            string
	Folder          string
	Seq             int
	Kind            string // http | grpc | sse | websocket
	GRPC            *grpcConfig
	Root            string // collection directory, runtime only
	Method          string
	URL             string
	Summary         string
	Params          []KV
	Headers         []KV
	BodyType        string // none / json / text / form
	BodyRaw         string
	BodyForm        []KV
	Fields          []Field
	AuthType        string // none / basic / bearer / apikey
	AuthUser        string
	AuthPass        string
	AuthToken       string
	AuthKey         string
	AuthValue       string
	AuthIn          string // header / query
	Vars            []KV
	ScriptPre       string
	ScriptPost      string
	Assertions      []Assertion
	Docs            string
	TimeoutSec      int
	InsecureSSL     bool
	FollowRedirects *bool
	MaxRedirects    int
	// ReadOnly requests come from a share link: they can be sent and copied as
	// cURL, but never edited, saved or recorded in history.
	ReadOnly  bool
	EncodeURL *bool
	Examples  []responseExample
	Mock      *mockRule
	Extract   []ExtractRule
	// RespDoc is the response-side documentation (type/sample/content type)
	// stored in the file's top-level respdoc block, shared with the desktop
	// client so both read the same bytes.
	RespDoc *respDoc
	// Lifecycle metadata is owned by the server: mygo shows it and never pushes
	// it back, so a Web-side publish or deprecation is not undone by a desktop
	// save. Status 1=draft 2=published 3=deprecated; empty means no opinion.
	LifecycleStatus int
	Version         string
	DeprecatedAt    string
	DefaultHeaders  []KV
	DefaultAuth     *authDefaults
	DiskHash        string
}

// mdDoc is a Markdown document inside a collection, mirroring api-doc-go's
// .md files (frontmatter uid/name/seq + body). It is a first-class tree node
// like a request, but opens in the MD editor instead of the HTTP panes.
type mdDoc struct {
	ID       string // uid from frontmatter, or the relative path when absent
	Name     string
	Folder   string // folder path, "" for the collection root
	Path     string // path relative to the collection dir
	Content  string // body without frontmatter
	Seq      int
	DiskHash string
	// ReadOnly documents come from a share link; the editor opens them as
	// preview only.
	ReadOnly bool
}

// folder holds requests, documents and subfolders of a collection.
type folder struct {
	UID      string // folder.yml meta.uid; sync addresses folders by it
	Name     string
	Path     string
	Seq      int
	Requests []*Request
	Docs     []*mdDoc
	Children []*folder
	Open     bool
}

// displayName returns the name used in tabs and the tree.
func (d *mdDoc) displayName() string {
	return d.Name
}

// environment is one named set of {{variables}}.
type environment struct {
	Name       string
	UID        string
	Vars       []KV
	Secrets    map[string]string
	SecretsErr string
	Extra      map[string]any
}

// collection is one root opened in the tree.
type collection struct {
	Name           string
	DefaultHeaders []KV
	DefaultAuth    *authDefaults
	Dir            string
	Folders        []*folder
	Requests       []*Request // requests at the collection root
	Docs           []*mdDoc   // markdown documents at the collection root
	Envs           map[string]*environment
	Globals        []KV // read-only globals.yml mirror
	EnvOrder       []string
	SortMode       int // 0 disk, 1 name asc, 2 name desc
	Filter         string
	// Binding is the .sync.json attachment of this root; zero value is local
	// and shows no badge in the tree.
	Binding syncBinding
	// Version is the effective opencollection format version, and
	// VersionWarning is set when the file needs a newer build.
	Version        string
	VersionWarning string
	// ReadOnly marks a collection that exists only in memory: the read-only
	// share view. Nothing may write it to disk or push it to a sync server.
	ReadOnly bool
	// ShareURL is the link a read-only collection came from, shown in its badge
	// and used by "refresh".
	ShareURL string
}

// result is the outcome of one send, kept for the response pane and history.
type result struct {
	Status      int
	StatusText  string
	Duration    time.Duration
	Size        int
	Body        string
	Raw         []byte // undecoded bytes, kept so binary responses save intact
	Binary      bool   // content is not text; Body holds a base64 preview
	Headers     []KV
	ContentType string
	Proto       string
	TLS         string
	Host        string
	Truncated   bool
	Err         error
	URL         string
	Method      string
	At          time.Time
	Passed      int
	Failed      int
	Failures    []string
	ScriptErr   string
	Code        string   // gRPC status code
	Messages    []string // server-stream messages
	Stream      bool
	Trailers    []KV // gRPC trailer metadata, shown after the body
	RespHeaders []KV // gRPC response header metadata

	// Root/RootName/ReqID/ReqName identify what produced the result. History
	// is written to one file for every root, so each row must carry its root
	// to keep switching roots from showing another root's traffic.
	Root     string
	RootName string
	ReqID    string
	ReqName  string
}

// tab is one open item: either a request (Req) or a markdown document (Doc).
// Req is nil for document tabs; the MD editor state lives in Md.
type tab struct {
	Req            *Request
	Doc            *mdDoc
	Md             *mdEditor
	URLHL          *urlHighlight // experimental inline URL variable editor
	jsonDoc        *jsonDoc      // formatted response body and its colored spans
	jsonDepth      int           // 0 all, 1-3 collapse deeper containers
	xmlDoc         *xmlDoc       // colored XML response body
	Res            *result
	exampleName    string
	formattedBody  string // response body formatted in place; "" means original
	formattedSrc   string // body the formatting was derived from (auto-invalidates)
	formattedKind  string // json | xml, for the toggle label
	Dirty          bool
	undo           []*Request
	redo           []*Request
	undoBase       *Request
	undoAt         time.Time
	lastEdit       time.Time
	lastDraft      time.Time
	Sending        bool
	sendCancel     context.CancelFunc
	StreamEvents   []StreamEvent
	Section        int
	DocsMode       int // request docs segment: 0 rendered, 1 Markdown source
	BodyMode       int // request body segment: 0 source, 1 field table
	RespFieldsMode int // response fields segment: 0 sample, 1 headers, 2 field table
	RespSection    int
	Raw            bool
	Seq            int
	splitSet       bool
	splitVertical  bool
	panePercent    float32
	paneVertical   float32
}

func (t *tab) isDoc() bool { return t != nil && t.Doc != nil }

// title is the label shown in the tab bar and used in status messages.
func (t *tab) title() string {
	if t.isDoc() {
		return t.Doc.Name
	}
	if t.Req != nil {
		return t.Req.Name
	}
	return ""
}

func newRequest() *Request {
	return &Request{
		Method: "GET", URL: "http://127.0.0.1:2027/echo",
		Params: []KV{{Enabled: true}}, Headers: []KV{{Enabled: true}},
		Vars: []KV{{Enabled: true}}, BodyType: "none", AuthType: "none",
		TimeoutSec: 0, // 0 follows settings.json
	}
}

// clone makes an independent draft so the on-disk request is not edited
// until the user saves.
func (r *Request) clone() *Request {
	c := *r
	c.Params = cloneKVs(r.Params)
	c.Headers = cloneKVs(r.Headers)
	c.BodyForm = cloneKVs(r.BodyForm)
	c.Vars = cloneKVs(r.Vars)
	c.Fields = append([]Field(nil), r.Fields...)
	c.Assertions = append([]Assertion(nil), r.Assertions...)
	c.RespDoc = r.RespDoc.clone()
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

func cloneKVs(in []KV) []KV {
	return append([]KV(nil), in...)
}

func (c *environment) value(name string) (string, bool) {
	for _, v := range c.Vars {
		if v.Enabled && v.Name == name {
			if v.Secret {
				if secret, ok := c.Secrets[name]; ok {
					return secret, true
				}
			}
			return v.Value, true
		}
	}
	return "", false
}

func (c *environment) set(name, value string) {
	for i := range c.Vars {
		if c.Vars[i].Name == name {
			if c.Vars[i].Secret {
				if c.Secrets == nil {
					c.Secrets = map[string]string{}
				}
				c.Secrets[name] = value
			} else {
				c.Vars[i].Value = value
			}
			c.Vars[i].Enabled = true
			return
		}
	}
	c.Vars = append(c.Vars, KV{Name: name, Value: value, Enabled: true})
}

func (c *environment) remove(name string) {
	for i, v := range c.Vars {
		if v.Name == name {
			delete(c.Secrets, name)
			c.Vars = append(c.Vars[:i], c.Vars[i+1:]...)
			return
		}
	}
}

func (r *result) summary() string {
	if r.Err != nil {
		return T("请求失败")
	}
	return fmt.Sprintf("%d %s · %d ms · %s", r.Status, r.StatusText, r.Duration.Milliseconds(), formatBytes(r.Size))
}

// timing is the summary without the status code, for the response header
// where the code is already shown as a badge.
func (r *result) timing() string {
	return fmt.Sprintf("%d ms · %s", r.Duration.Milliseconds(), formatBytes(r.Size))
}

func formatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

func statusColor(status int, failed bool, danger, success, text ui.Color) ui.Color {
	if failed || status >= 400 {
		return danger
	}
	if status >= 200 && status < 300 {
		return success
	}
	return text
}

func displayName(r *Request) string {
	if r.Folder == "" {
		return r.Name
	}
	return r.Folder + "/" + r.Name
}
