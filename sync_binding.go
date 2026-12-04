package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"
)

// syncBindingFile is the per-root binding record. The field names and the file
// name match the desktop client's `.sync.json` exactly, so both apps can read
// the same directory: a root bound in one is bound in the other, and the
// cursors do not fight. Unknown keys (the client's hash maps, asset URLs) are
// kept in raw and written back untouched.
const syncBindingFile = ".sync.json"

// Sync modes, matching the desktop client's .sync.json `mode`.
const (
	syncModeAuto   = "auto"   // bidirectional
	syncModeManual = "manual" // automatic push, manual pull
	syncModeMirror = "mirror" // pull only
)

func syncModeLabels() []string {
	return []string{T("auto（双向）"), T("manual（自动推、手动拉）"), T("mirror（只拉）")}
}

func syncModeFromName(name string) string {
	switch {
	case strings.HasPrefix(name, "auto"):
		return syncModeAuto
	case strings.HasPrefix(name, "manual"):
		return syncModeManual
	case strings.HasPrefix(name, "mirror"):
		return syncModeMirror
	}
	return syncModeAuto
}

func syncModeName(mode string) string {
	switch mode {
	case syncModeManual:
		return T("manual（自动推、手动拉）")
	case syncModeMirror:
		return T("mirror（只拉）")
	}
	return T("auto（双向）")
}

// syncBinding is one root's attachment to a sync source.
type syncBinding struct {
	Linked       bool      `json:"linked,omitempty"`
	ServerURL    string    `json:"serverUrl,omitempty"`
	ProjectID    uint64    `json:"projectId,omitempty"`
	Mode         string    `json:"mode,omitempty"`
	Cursor       int64     `json:"cursor,omitempty"`
	GlobalCursor int64     `json:"globalCursor,omitempty"`
	TokenEnc     string    `json:"tokenEnc,omitempty"` // pat:v1: ciphertext, never plaintext
	DeviceID     string    `json:"deviceId,omitempty"`
	ReadOnly     bool      `json:"readonly,omitempty"`
	LastSync     time.Time `json:"lastSync,omitempty"`
	BoundAt      time.Time `json:"boundAt,omitempty"`
	// Pushed keeps the last pushed content hash per request UID, so a sync run
	// only sends what changed instead of the whole collection.
	Pushed map[string]string `json:"pushed,omitempty"`
	// Revs is the server item revision per UID, sent as base_rev so the server
	// can detect a concurrent edit instead of blindly overwriting.
	Revs map[string]int64 `json:"revs,omitempty"`
	// Raw holds keys this build does not model (the client's hash maps and
	// asset URLs); they are written back so the two apps can share a root.
	raw map[string]json.RawMessage
}

// isBound reports whether the root is attached to a project.
func (b syncBinding) isBound() bool {
	return b.Linked && b.ServerURL != "" && b.ProjectID != 0
}

// readOnly reports whether local writes must be refused. A mirror is always
// read-only, whatever the explicit flag says.
func (b syncBinding) readOnly() bool {
	return b.ReadOnly || b.Mode == syncModeMirror
}

// modeLabel is the short Chinese label used by the tree badge.
func (b syncBinding) modeLabel() string {
	switch b.Mode {
	case syncModeAuto:
		return T("云端")
	case syncModeManual:
		return T("云端 · 手动拉")
	case syncModeMirror:
		return T("镜像")
	}
	return T("本地")
}

// LastSyncLabel is the short human form used by the overview card.
func (b syncBinding) LastSyncLabel() string {
	if b.LastSync.IsZero() {
		return T("从未")
	}
	return b.LastSync.Format("01-02 15:04")
}

func syncBindingPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, syncBindingFile)
}

// loadSyncBinding reads a root's binding. A missing file, unreadable bytes or
// an unknown mode degrade to "local" rather than failing the collection load:
// a broken .sync.json must never hide a user's requests.
func loadSyncBinding(dir string) syncBinding {
	path := syncBindingPath(dir)
	if path == "" {
		return syncBinding{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return syncBinding{}
	}
	var b syncBinding
	if err := json.Unmarshal(data, &b); err != nil {
		return syncBinding{}
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) == nil {
		b.raw = raw
	}
	if b.Mode == "" {
		b.Mode = syncModeAuto
	}
	// A token written by an older build is plaintext in a file users copy
	// around. Sealing it in place is a one-way migration: the file keeps
	// working, but copying the directory no longer carries a usable secret.
	migratePlaintextToken(dir, &b)
	return b
}

// migratePlaintextToken re-seals a legacy plaintext token. Failure leaves the
// binding usable: an unsealed token still authenticates, just less safely.
func migratePlaintextToken(dir string, b *syncBinding) {
	if b.TokenEnc == "" || strings.HasPrefix(b.TokenEnc, "pat:v1:") {
		return
	}
	sealed, err := syncing.SealPAT(b.TokenEnc, "")
	if err != nil {
		return
	}
	b.TokenEnc = sealed
	_ = saveSyncBinding(dir, *b)
}

// tokenLocked reports whether a bound root's token cannot be decrypted here:
// the binding was copied from another machine and its local key is missing.
// The UI says so instead of showing an empty token field, which would read as
// "no token" and send the user looking for the wrong problem.
func tokenLocked(b syncBinding) bool {
	if b.TokenEnc == "" || !b.isBound() {
		return false
	}
	_, err := syncing.OpenPAT(b.TokenEnc, "")
	return err != nil
}

// saveSyncBinding writes the binding atomically with 0600: it can carry a
// device id, and a half-written file would read as "local" and silently
// detach the root.
func saveSyncBinding(dir string, b syncBinding) error {
	path := syncBindingPath(dir)
	if path == "" {
		return errors.New(T("集合没有目录，无法写入同步绑定"))
	}
	if b.Mode == "" {
		b.Mode = syncModeAuto
	}
	// Merge unknown keys back before removing the raw view from the encoding:
	// a map keeps the fields, and json.Marshal of the struct would drop them.
	data, err := b.marshal()
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// marshal encodes the binding, keeping keys this build does not model.
func (b syncBinding) marshal() ([]byte, error) {
	type plain syncBinding
	base, err := json.Marshal(plain(b))
	if err != nil {
		return nil, err
	}
	if len(b.raw) == 0 {
		return append(base, '\n'), nil
	}
	var m map[string]any
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	for k, v := range b.raw {
		if _, known := m[k]; known {
			continue
		}
		var anyVal any
		if json.Unmarshal(v, &anyVal) == nil {
			m[k] = anyVal
		}
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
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
	if col == nil {
		return "", false
	}
	// 只读分享的根没有目录，也没有 .sync.json；它自己的徽标说明来源。
	if col.ReadOnly {
		return T("只读分享"), true
	}
	if col.Dir == "" {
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
	return label, readOnly
}

// setSyncBinding updates the in-memory badge and the file together, so a
// failed write leaves the UI on the old state.
func (a *app) setSyncBinding(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	if err := saveSyncBinding(col.Dir, b); err != nil {
		return err
	}
	col.Binding = b
	return nil
}

// deviceID returns this machine's stable sync id, creating and remembering it
// on first use. It lives in settings, not in a collection: one machine has one
// id even when it syncs several roots.
func (a *app) deviceID() string {
	if a.prefs.SyncDeviceID != "" {
		return a.prefs.SyncDeviceID
	}
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "mygo-device"
	}
	a.prefs.SyncDeviceID = hex.EncodeToString(buf)
	a.saveSettings()
	return a.prefs.SyncDeviceID
}
