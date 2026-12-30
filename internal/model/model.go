// Package model holds the domain values shared by storage and UI. It has no
// UI state and never imports the app package.
package model

import (
	"time"

	share "github.com/leihenshang/api-doc-go-share/collection"

	"api-doc-mygo/internal/fields"
)

// KV is one enabled row of a query-string, header or variable table.
//
// 行字段（Name/Value/Description/Enabled/Type）复用共享 collection.KV；
// UID 与 Secret 只在环境变量行上使用（变量稳定身份、敏感值标记），
// 请求参数与请求头行为零值。
type KV struct {
	share.KV `yaml:",inline"`
	UID      string `yaml:"uid,omitempty" json:"uid,omitempty"`
	Secret   bool   `yaml:"secret,omitempty" json:"secret,omitempty"`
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
	// Vars 是集合/分组级变量：优先级 分组 > 集合 > 环境。
	Vars []KV
	// SecretsErr 记录本机无法解密的敏感变量名（如换了机器缺密钥）：这些行保留
	// 磁盘密文，界面据此提示，避免静默显示为空值。运行时字段，不参与序列化。
	SecretsErr string
}

func (s *ScopeDefaults) Clone() *ScopeDefaults {
	if s == nil {
		return nil
	}
	c := *s
	c.Params = cloneKVs(s.Params)
	c.Headers = cloneKVs(s.Headers)
	c.Vars = cloneKVs(s.Vars)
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
	Name    string
	UID     string
	Vars    []KV
	Secrets map[string]string
	// UnreadableSecrets keeps the original ciphertext of secret rows that
	// could not be unsealed on this machine (missing or wrong key). A save
	// writes them back unchanged, so editing the environment on a machine
	// without the key never destroys a secret another machine can read.
	UnreadableSecrets map[string]string
	SecretsErr        string
	Extra             map[string]any
}

// DisplayValue returns the value row i shows in the editor: a secret row
// loaded from disk keeps its plaintext in Secrets and an empty inline Value.
func (e *Environment) DisplayValue(i int) string {
	if e == nil || i < 0 || i >= len(e.Vars) {
		return ""
	}
	v := e.Vars[i]
	if v.Secret && v.Value == "" {
		if plain, ok := e.Secrets[v.Name]; ok {
			return plain
		}
	}
	return v.Value
}

// IsSecret reports whether the enabled row that wins for name is a secret.
func (e *Environment) IsSecret(name string) bool {
	if e == nil {
		return false
	}
	for i := len(e.Vars) - 1; i >= 0; i-- {
		v := e.Vars[i]
		if v.Enabled && v.Name == name {
			return v.Secret
		}
	}
	return false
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
			}
			e.Vars[i].Value = value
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
