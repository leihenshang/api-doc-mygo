package explorer

import (
	"fmt"
	"os"
	"path/filepath"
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
// copied, only below the top level (the caller owns top-level keys, so a
// deliberately removed field stays removed), and only inside mappings, so
// edited lists and values always win.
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
	mergeUnknownNodes(&oldNode, &nextNode, 0)
	return yaml.Marshal(&nextNode)
}

func mergeUnknownNodes(old, next *yaml.Node, depth int) {
	if old == nil || next == nil {
		return
	}
	switch {
	case old.Kind == yaml.DocumentNode && next.Kind == yaml.DocumentNode:
		if len(old.Content) > 0 && len(next.Content) > 0 {
			mergeUnknownNodes(old.Content[0], next.Content[0], depth)
		}
	case old.Kind == yaml.MappingNode && next.Kind == yaml.MappingNode:
		mergeUnknownMapping(old, next, depth)
	}
}

func mergeUnknownMapping(old, next *yaml.Node, depth int) {
	present := map[string]*yaml.Node{}
	for i := 0; i+1 < len(next.Content); i += 2 {
		present[next.Content[i].Value] = next.Content[i+1]
	}
	for i := 0; i+1 < len(old.Content); i += 2 {
		key, val := old.Content[i], old.Content[i+1]
		if newVal, ok := present[key.Value]; ok {
			// Known on both sides: recurse so nested blocks keep their extras
			// while the new value still wins for keys it wrote.
			mergeUnknownNodes(val, newVal, depth+1)
			continue
		}
		if depth == 0 {
			// Top-level keys are the caller's: it re-adds unknown ones through
			// Extra and removes fields it means to delete (a cleared respdoc).
			continue
		}
		next.Content = append(next.Content, key, val)
	}
}

// writePreservingUnknown writes encoded to path, merging back fields the old
// file had and this build does not model. A missing old file writes as-is.
// The result is written atomically (temp file in the same directory + rename)
// so a crash mid-write never leaves a half-written collection file behind.
func writePreservingUnknown(path string, encoded []byte, perm os.FileMode) error {
	old, err := os.ReadFile(path)
	if err != nil {
		return writeFileAtomic(path, encoded, perm)
	}
	merged, err := mergeUnknownYAML(old, encoded)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, merged, perm)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
