package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// syncBindingFile is the per-root binding record shared by the tree badge and
// the P-series sync engine. It lives next to opencollection.yml so moving the
// directory keeps the binding, and it is deliberately plain JSON: a teammate's
// older build must be able to ignore it, and a hand edit must stay readable.
const syncBindingFile = ".sync.json"

// Sync modes. "local" means the root is not attached to a remote at all; a
// missing file is the same as local.
const (
	syncModeLocal  = "local"
	syncModeCloud  = "cloud"  // remote is authoritative; local edits push back
	syncModeMirror = "mirror" // remote mirror, read-only locally
)

// syncBinding is one root's attachment to a sync source.
type syncBinding struct {
	Version  int       `json:"version"`
	Mode     string    `json:"mode,omitempty"`     // cloud | mirror | local
	Remote   string    `json:"remote,omitempty"`   // server base URL
	DeviceID string    `json:"deviceId,omitempty"` // stable id of this machine
	ReadOnly bool      `json:"readonly,omitempty"` // local writes refused
	BoundAt  time.Time `json:"boundAt,omitempty"`
	// LastSync is the cursor of the last completed pull/push, used by P02 for
	// incremental sync; it is zero before the first run.
	LastSync time.Time `json:"lastSync,omitempty"`
	// LastRev is the server revision the local copy is based on.
	LastRev int64 `json:"lastRev,omitempty"`
}

// isBound reports whether the root talks to a remote at all.
func (b syncBinding) isBound() bool {
	return b.Mode != "" && b.Mode != syncModeLocal && b.Remote != ""
}

// readOnly reports whether local writes must be refused. A mirror is always
// read-only, whatever the explicit flag says.
func (b syncBinding) readOnly() bool {
	return b.ReadOnly || b.Mode == syncModeMirror
}

// modeLabel is the short Chinese label used by the tree badge and the sync
// panel.
func (b syncBinding) modeLabel() string {
	switch b.Mode {
	case syncModeCloud:
		return "云端"
	case syncModeMirror:
		return "镜像"
	}
	return "本地"
}

func syncBindingPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, syncBindingFile)
}

// loadSyncBinding reads a root's binding. A missing file, an unreadable one or
// an unknown mode all degrade to "local" rather than failing the collection
// load: a broken .sync.json must never hide a user's requests.
func loadSyncBinding(dir string) syncBinding {
	path := syncBindingPath(dir)
	if path == "" {
		return syncBinding{}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return syncBinding{}
	}
	var sb syncBinding
	if err := json.Unmarshal(b, &sb); err != nil {
		return syncBinding{}
	}
	if sb.Mode == "" {
		sb.Mode = syncModeLocal
	}
	return sb
}

// saveSyncBinding writes the binding atomically with 0600: it may carry a
// device id, and a half-written file would read as "local" and silently
// detach the root.
func saveSyncBinding(dir string, b syncBinding) error {
	path := syncBindingPath(dir)
	if path == "" {
		return errors.New("集合没有目录，无法写入同步绑定")
	}
	if b.Mode == "" {
		b.Mode = syncModeLocal
	}
	if b.Version == 0 {
		b.Version = 1
	}
	if !b.isBound() {
		return clearSyncBinding(dir)
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// clearSyncBinding removes the binding, returning the root to local.
func clearSyncBinding(dir string) error {
	path := syncBindingPath(dir)
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// syncBadge is what the tree row shows for a root: empty for a plain local
// collection (the common case must stay quiet), otherwise the mode label and
// whether the root is read-only.
func syncBadge(col *collection) (label string, readOnly bool) {
	if col == nil || col.Dir == "" {
		return "", false
	}
	b := col.Binding
	if !b.isBound() {
		return "", false
	}
	label = b.modeLabel()
	if b.readOnly() {
		label += " · 只读"
		readOnly = true
	}
	return strings.TrimSpace(label), readOnly
}

// setSyncBinding updates the in-memory badge and the file together, so a
// failed write leaves the UI on the old state.
func (a *app) setSyncBinding(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New("没有集合")
	}
	if err := saveSyncBinding(col.Dir, b); err != nil {
		return err
	}
	col.Binding = b
	return nil
}
