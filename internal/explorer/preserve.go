package explorer

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SupportedVersionMajor is the opencollection major version this build writes
// and fully understands. A newer major loads with a warning instead of being
// refused: hiding the user's collection is worse than reading what we can.
const SupportedVersionMajor = 1

// DefaultVersion is assumed when a manifest omits `opencollection`, which
// every file written before the field existed does.
const DefaultVersion = "1.0.0"

// ManifestVersion returns the effective format version of a manifest and its
// major number. An empty or malformed version degrades to DefaultVersion.
func ManifestVersion(m *Manifest) (string, int) {
	if m == nil {
		return DefaultVersion, SupportedVersionMajor
	}
	v := strings.TrimSpace(m.OpenCollection)
	if v == "" {
		return DefaultVersion, SupportedVersionMajor
	}
	major := SupportedVersionMajor
	if i := strings.IndexByte(v, '.'); i > 0 {
		if n, err := strconv.Atoi(v[:i]); err == nil {
			major = n
		}
	} else if n, err := strconv.Atoi(v); err == nil {
		major = n
	}
	return v, major
}

// CheckManifestVersion reports a warning for a manifest this build cannot
// fully understand. A nil error means the file is readable as-is.
func CheckManifestVersion(m *Manifest) (version string, warning string) {
	version, major := ManifestVersion(m)
	if major > SupportedVersionMajor {
		return version, fmt.Sprintf("集合格式版本 %s 高于本版本支持的 %d.x；未知字段会原样保留，但新语义可能不生效",
			version, SupportedVersionMajor)
	}
	return version, ""
}

// mergeUnknownYAML keeps fields this build does not model. The shared structs
// already round-trip unknown top-level keys through Extra, but nested blocks
// (`http`, `info`, `body`, …) are decoded into typed structs and would lose
// anything new. Instead of re-encoding a schema we do not own, merge the old
// file's keys back into the new document: only keys the new document lacks are
// copied, and only inside mappings, so edited lists and values always win.
func mergeUnknownYAML(oldData, next []byte) ([]byte, error) {
	var oldNode, nextNode yaml.Node
	if err := yaml.Unmarshal(oldData, &oldNode); err != nil {
		// An unreadable old file must not block the save; the caller already
		// decided to rewrite it.
		return next, nil
	}
	if err := yaml.Unmarshal(next, &nextNode); err != nil {
		return nil, err
	}
	mergeUnknownNodes(&oldNode, &nextNode)
	return yaml.Marshal(&nextNode)
}

func mergeUnknownNodes(old, next *yaml.Node) {
	if old == nil || next == nil {
		return
	}
	switch {
	case old.Kind == yaml.DocumentNode && next.Kind == yaml.DocumentNode:
		if len(old.Content) > 0 && len(next.Content) > 0 {
			mergeUnknownNodes(old.Content[0], next.Content[0])
		}
	case old.Kind == yaml.MappingNode && next.Kind == yaml.MappingNode:
		mergeUnknownMapping(old, next)
	}
}

func mergeUnknownMapping(old, next *yaml.Node) {
	present := map[string]*yaml.Node{}
	for i := 0; i+1 < len(next.Content); i += 2 {
		present[next.Content[i].Value] = next.Content[i+1]
	}
	for i := 0; i+1 < len(old.Content); i += 2 {
		key, val := old.Content[i], old.Content[i+1]
		if newVal, ok := present[key.Value]; ok {
			// Known on both sides: recurse so nested blocks keep their extras
			// while the new value still wins for keys it wrote.
			mergeUnknownNodes(val, newVal)
			continue
		}
		next.Content = append(next.Content, key, val)
	}
}

// writePreservingUnknown writes encoded to path, merging back fields the old
// file had and this build does not model. A missing old file writes as-is.
func writePreservingUnknown(path string, encoded []byte, perm os.FileMode) error {
	old, err := os.ReadFile(path)
	if err != nil {
		return os.WriteFile(path, encoded, perm)
	}
	merged, err := mergeUnknownYAML(old, encoded)
	if err != nil {
		return err
	}
	return os.WriteFile(path, merged, perm)
}
