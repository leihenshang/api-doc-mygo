// Package model holds the domain values shared by storage and UI. It has no
// UI state and never imports the app package.
package model

import (
	"time"

	"api-doc-mygo/internal/fields"
)

// KV is one enabled row of a query-string, header or variable table.
//
// The json tags are lower-case because this struct is what an MCP client reads
// when it fetches a request and what it writes back. Before them, JSON carried
// the Go field names (Name/Value/Enabled) while every other MCP key was
// lower-case, so a response mixed `headers[].Name` with `fields[].name`. YAML
// keeps its own tags: the on-disk format is unchanged.
type KV struct {
	UID         string `yaml:"uid,omitempty" json:"uid,omitempty"`
	Name        string `yaml:"name" json:"name"`
	Value       string `yaml:"value" json:"value"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	Type        string `yaml:"type,omitempty" json:"type,omitempty"`
	Secret      bool   `yaml:"secret,omitempty" json:"secret,omitempty"`
}

// Field is the field-table row shared with internal/fields.
type Field = fields.Field

// Assertion is a check evaluated after a response arrives.
type Assertion struct {
	Name string `yaml:"name" json:"name"`
	Expr string `yaml:"expr" json:"expr"`
}

// ExtractRule pulls a value out of a response into a runner variable.
type ExtractRule struct {
	Name     string `yaml:"name" json:"name"`
	JSONPath string `yaml:"json,omitempty" json:"json,omitempty"`
	Header   string `yaml:"header,omitempty" json:"header,omitempty"`
	Status   bool   `yaml:"status,omitempty" json:"status,omitempty"`
}

// AuthDefaults is the auth inherited from a collection or folder. It is
// runtime-only: requests with auth: inherit apply it without rewriting YAML.
type AuthDefaults struct {
	Type  string
	User  string
	Pass  string
	Token string
	Key   string
	Value string
	In    string
}

// ScopeDefaults is the effective defaults a request inherits from its
// collection and folder scope. Each field is applied when the request does
// not override it: params and headers merge by name (request wins), scripts
// run in addition to the request's own, auth is used when the request is
// unset or "inherit".
type ScopeDefaults struct {
	Params     []KV
	Headers    []KV
	ScriptPre  string
	ScriptPost string
	Auth       *AuthDefaults
}

func (s *ScopeDefaults) Clone() *ScopeDefaults {
	if s == nil {
		return nil
	}
	c := *s
	c.Params = cloneKVs(s.Params)
	c.Headers = cloneKVs(s.Headers)
	if s.Auth != nil {
		a := *s.Auth
		c.Auth = &a
	}
	return &c
}

// MockRule is a request-level Mock stub read from the request YAML's `mock:`
// block. Presence of the block enables the rule.
type MockRule struct {
	Status  int    `yaml:"status" json:"status"`
	DelayMs int    `yaml:"delayMs" json:"delayMs"`
	Body    string `yaml:"body" json:"body"`
	Headers []KV   `yaml:"headers" json:"headers,omitempty"`
}

// GRPCTLS mirrors settings for a gRPC request.
type GRPCTLS struct {
	Mode               string `json:"mode,omitempty"`
	CA                 string `json:"ca,omitempty"`
	Cert               string `json:"cert,omitempty"`
	Key                string `json:"key,omitempty"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify,omitempty"`
}

// GRPCConfig is the request-level gRPC definition. Its json tags are lower-case
// because get_request returns this struct as-is under "grpc".
type GRPCConfig struct {
	Target   string   `json:"target,omitempty"`
	Service  string   `json:"service,omitempty"`
	Method   string   `json:"method,omitempty"`
	Proto    string   `json:"proto,omitempty"`
	Imports  []string `json:"imports,omitempty"`
	Metadata []KV     `json:"metadata,omitempty"`
	Message  string   `json:"message,omitempty"`
	Stream   string   `json:"stream,omitempty"` // unary | server
	Compress string   `json:"compress,omitempty"`
	TLS      *GRPCTLS `json:"tls,omitempty"`
}

// MDDoc is a Markdown document inside a collection.
type MDDoc struct {
	ID string
	// UID is the document's frontmatter uid when it has one; empty for a file
	// written before the field existed. ID falls back to the path in that case,
	// so this is the only value that stays with the document across a rename.
	UID      string
	Name     string
	Folder   string
	Path     string
	Content  string
	Seq      int
	DiskHash string
	ReadOnly bool
}

// DisplayName returns the name used in tabs and the tree.
func (d *MDDoc) DisplayName() string { return d.Name }

// Environment is one named set of {{variables}}.
type Environment struct {
	Name       string
	UID        string
	Vars       []KV
	Secrets    map[string]string
	SecretsErr string
	Extra      map[string]any
}

// Value resolves one variable, preferring sealed secret values.
//
// Duplicate names are not rejected, so the last enabled one wins: that is what
// Set writes, and reading the first made "edit the second row" appear to do
// nothing.
func (e *Environment) Value(name string) (string, bool) {
	for i := len(e.Vars) - 1; i >= 0; i-- {
		v := e.Vars[i]
		if v.Enabled && v.Name == name {
			if v.Secret {
				// A secret row may keep its plaintext in Secrets instead of
				// Value (that is how a loaded environment stores it). Only
				// fall back there when this row has no inline value, so
				// duplicate rows each answer with their own.
				if v.Value != "" {
					return v.Value, true
				}
				if secret, ok := e.Secrets[name]; ok {
					return secret, true
				}
			}
			return v.Value, true
		}
	}
	return "", false
}

// Set updates or appends one variable.
func (e *Environment) Set(name, value string) {
	for i := range e.Vars {
		if e.Vars[i].Name == name {
			if e.Vars[i].Secret {
				if e.Secrets == nil {
					e.Secrets = map[string]string{}
				}
				e.Secrets[name] = value
			} else {
				e.Vars[i].Value = value
			}
			e.Vars[i].Enabled = true
			return
		}
	}
	e.Vars = append(e.Vars, KV{Name: name, Value: value, Enabled: true})
}

// Remove deletes one variable and its sealed value.
func (e *Environment) Remove(name string) {
	for i, v := range e.Vars {
		if v.Name == name {
			delete(e.Secrets, name)
			e.Vars = append(e.Vars[:i], e.Vars[i+1:]...)
			return
		}
	}
}

// ResponseExample is one saved response under examples/<request>/.
type ResponseExample struct {
	// UID is the stable identity used by sync, rename and the default picker.
	// Older files without one get a generated id on load.
	UID         string    `json:"uid,omitempty"`
	Name        string    `json:"name"`
	Note        string    `json:"note,omitempty"`
	Status      int       `json:"status"`
	StatusText  string    `json:"statusText,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Headers     []KV      `json:"headers,omitempty"`
	Body        string    `json:"body"`
	Seq         int       `json:"seq,omitempty"`
	SavedAt     time.Time `json:"savedAt"`
}
