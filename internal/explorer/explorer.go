// Package explorer owns the boundary between api-doc-mygo and the shared
// collection format. It deliberately contains no UI code: callers map the
// decoded files onto their own view models.
package explorer

import (
	"fmt"
	"os"

	share "github.com/leihenshang/api-doc-go-share/collection"
	"gopkg.in/yaml.v3"
)

// The shared format is the single definition of the on-disk collection files.
// These aliases keep the rest of the app independent of the concrete package.
type (
	Manifest        = share.Manifest
	FolderFile      = share.FolderFile
	RequestFile     = share.RequestFile
	FileInfo        = share.FileInfo
	HTTPBlock       = share.HTTPBlock
	Body            = share.Body
	Auth            = share.Auth
	KV              = share.KV
	BodyField       = share.BodyField
	RequestSettings = share.RequestSettings
	GRPCBlock       = share.GRPCBlock
	GRPCTLS         = share.GRPCTLS
	EnvFile         = share.EnvFile
	EnvVar          = share.EnvVar
	SecretsFile     = share.SecretsFile
	Defaults        = share.Defaults
)

// ReadManifest reads opencollection.yml.
func ReadManifest(path string) (*Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return share.DecodeManifest(b)
}

// ReadRequest reads one request file and applies the legacy default for
// `enabled`: older files omit it and mean true, while the shared KV now stores
// a plain bool whose zero value would otherwise turn every row off.
func ReadRequest(path string) (*RequestFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeRequest(b)
}

// DecodeRequest decodes a request file, normalizing omitted enabled flags.
func DecodeRequest(data []byte) (*RequestFile, error) {
	normalized, err := normalizeEnabled(data)
	if err != nil {
		return nil, err
	}
	return share.DecodeRequest(normalized)
}

// WriteRequest encodes a request file, including unknown top-level fields and
// unknown keys nested in blocks this build does not model.
func WriteRequest(path string, f *RequestFile) error {
	if f == nil {
		return fmt.Errorf("request is nil")
	}
	b, err := f.Encode()
	if err != nil {
		return err
	}
	return writePreservingUnknown(path, b, 0o644)
}

// ReadFolder reads a folder.yml.
func ReadFolder(path string) (*FolderFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return share.DecodeFolder(b)
}

// WriteManifest encodes opencollection.yml and writes it, keeping nested
// unknown fields of the file it replaces (top-level ones live in Extra).
func WriteManifest(path string, m *Manifest, version string) error {
	if m == nil {
		return fmt.Errorf("manifest is nil")
	}
	b, err := m.Encode(version)
	if err != nil {
		return err
	}
	return writePreservingUnknown(path, b, 0o644)
}

// WriteFolder encodes a folder.yml, keeping fields this build does not model.
func WriteFolder(path string, f *FolderFile) error {
	if f == nil {
		return fmt.Errorf("folder is nil")
	}
	b, err := f.Encode()
	if err != nil {
		return err
	}
	return writePreservingUnknown(path, b, 0o644)
}

// ReadEnv reads one environment file, normalizing omitted enabled flags.
func ReadEnv(path string) (*EnvFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeEnabled(b)
	if err != nil {
		return nil, err
	}
	var f EnvFile
	if err := yaml.Unmarshal(normalized, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// ReadSecrets reads an environment's *.secrets.yml.
func ReadSecrets(path string) (*SecretsFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return share.DecodeSecretsFile(b)
}

// normalizeEnabled adds `enabled: true` to table rows that omit it. The walk is
// generic because KVs also live under defaults, form bodies and legacy
// vars.pre-request that the shared struct treats as an unknown field.
func normalizeEnabled(data []byte) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	addEnabledDefaults(&root)
	return yaml.Marshal(&root)
}

func addEnabledDefaults(n *yaml.Node) {
	if n == nil {
		return
	}
	if n.Kind == yaml.MappingNode {
		var hasName, hasValue, hasEnabled bool
		for i := 0; i+1 < len(n.Content); i += 2 {
			switch n.Content[i].Value {
			case "name":
				hasName = true
			case "value":
				hasValue = true
			case "enabled":
				hasEnabled = true
			}
		}
		if hasName && hasValue && !hasEnabled {
			n.Content = append(n.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "enabled"},
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"},
			)
		}
	}
	for _, child := range n.Content {
		addEnabledDefaults(child)
	}
}

// WriteEnv encodes an environment's main file, preserving unknown top-level
// fields. Secret values live in the companion .secrets.yml.
func WriteEnv(path string, f *EnvFile) error {
	if f == nil {
		return fmt.Errorf("environment is nil")
	}
	b, err := f.Encode()
	if err != nil {
		return err
	}
	return writePreservingUnknown(path, b, 0o644)
}

// WriteSecrets encodes an environment's secret file.
func WriteSecrets(path string, f *SecretsFile) error {
	if f == nil {
		return fmt.Errorf("secrets are nil")
	}
	b, err := f.Encode()
	if err != nil {
		return err
	}
	return writePreservingUnknown(path, b, 0o600)
}
