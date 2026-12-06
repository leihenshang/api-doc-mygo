package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/syncing"
)

// SyncBindingFile is the per-root binding record. The field names and the file
// name match the desktop client's `.sync.json` exactly, so both apps can read
// the same directory: a root bound in one is bound in the other, and the
// cursors do not fight. Unknown keys (the client's hash maps, asset URLs) are
// kept in raw and written back untouched.
const SyncBindingFile = ".sync.json"

// Sync modes, matching the desktop client's .sync.json `mode`.
const (
	SyncModeAuto   = "auto"   // bidirectional
	SyncModeManual = "manual" // automatic push, manual pull
	SyncModeMirror = "mirror" // pull only
)

func SyncModeLabels() []string {
	return []string{i18n.T("auto（双向）"), i18n.T("manual（自动推、手动拉）"), i18n.T("mirror（只拉）")}
}

func SyncModeFromName(name string) string {
	switch {
	case strings.HasPrefix(name, "auto"):
		return SyncModeAuto
	case strings.HasPrefix(name, "manual"):
		return SyncModeManual
	case strings.HasPrefix(name, "mirror"):
		return SyncModeMirror
	}
	return SyncModeAuto
}

func SyncModeName(mode string) string {
	switch mode {
	case SyncModeManual:
		return i18n.T("manual（自动推、手动拉）")
	case SyncModeMirror:
		return i18n.T("mirror（只拉）")
	}
	return i18n.T("auto（双向）")
}

// SyncBinding is one root's attachment to a sync source.
//
// One directory may be bound to several projects (W06). The struct itself is
// always the *active* source, because every existing call site — the engine,
// the tree badge, the overview card — reads a single binding. The other sources
// travel in Sources, and the file keeps the active one at the top level so the
// desktop client, which knows only one source, still reads the directory the
// same way it always did.
type SyncBinding struct {
	ID           string    `json:"id,omitempty"`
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
	// only sends what changed instead of the whole Collection.
	Pushed map[string]string `json:"pushed,omitempty"`
	// Revs is the server item revision per UID, sent as base_rev so the server
	// can detect a concurrent edit instead of blindly overwriting.
	Revs map[string]int64 `json:"revs,omitempty"`
	// Sources are the other bindings of this directory, active one included;
	// ActiveSource names the one the top-level fields mirror.
	Sources      []SyncBinding `json:"sources,omitempty"`
	ActiveSource string        `json:"activeSource,omitempty"`
	// Raw holds keys this build does not model (the client's hash maps and
	// asset URLs); they are written back so the two apps can share a root.
	raw map[string]json.RawMessage
}

// IsBound reports whether the root is attached to a project.
func (b SyncBinding) IsBound() bool {
	return b.Linked && b.ServerURL != "" && b.ProjectID != 0
}

// ReadOnly reports whether local writes must be refused. A mirror is always
// read-only, whatever the explicit flag says.
func (b SyncBinding) IsReadOnly() bool {
	return b.ReadOnly || b.Mode == SyncModeMirror
}

// ModeLabel is the short Chinese label used by the tree badge.
func (b SyncBinding) ModeLabel() string {
	switch b.Mode {
	case SyncModeAuto:
		return i18n.T("云端")
	case SyncModeManual:
		return i18n.T("云端 · 手动拉")
	case SyncModeMirror:
		return i18n.T("镜像")
	}
	return i18n.T("本地")
}

// LastSyncLabel is the short human form used by the overview card.
func (b SyncBinding) LastSyncLabel() string {
	if b.LastSync.IsZero() {
		return i18n.T("从未")
	}
	return b.LastSync.Format("01-02 15:04")
}

func SyncBindingPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, SyncBindingFile)
}

// SyncSourceID names a source by where it points, not by when it was added:
// the same server and project must produce the same id across machines and
// across a re-bind, or the cursors and pushed hashes would start over.
func SyncSourceID(b SyncBinding) string {
	if b.ServerURL == "" || b.ProjectID == 0 {
		return ""
	}
	return strings.TrimSuffix(b.ServerURL, "/") + "#" + strconv.FormatUint(b.ProjectID, 10)
}

// ShortSourceID is the directory name used for a source's conflict copies: a
// hash keeps two servers with the same project id apart, and stays short enough
// to read in a path.
func ShortSourceID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:3])
}

// Flatten drops the multi-source fields so a source can be nested inside the
// file without carrying its siblings along.
func (b SyncBinding) Flatten() SyncBinding {
	b.Sources = nil
	b.ActiveSource = ""
	return b
}

// normalize fills the id, the active source and the source list, so every
// caller sees one consistent shape whether the file had one source or several.
func NormalizeBinding(b SyncBinding) SyncBinding {
	b = b.Flatten()
	if b.ID == "" {
		b.ID = SyncSourceID(b)
	}
	if b.ActiveSource == "" {
		b.ActiveSource = b.ID
	}
	return b
}

// SourceList returns every source of the directory, the active one first. It is
// what the picker and the conflict-copy naming use. An unbound placeholder (no
// server, no project) is never a source: it appears only while a directory has
// no binding at all, and listing it would add an empty row to the picker.
func (b SyncBinding) SourceList() []SyncBinding {
	active := NormalizeBinding(b)
	out := make([]SyncBinding, 0, 1+len(b.Sources))
	if active.ID != "" {
		out = append(out, active)
	}
	for _, s := range b.Sources {
		s = s.Flatten()
		if s.ID == "" {
			s.ID = SyncSourceID(s)
		}
		if s.ID == "" || s.ID == active.ID {
			continue
		}
		out = append(out, s)
	}
	return out
}

// WithSources replaces the source list and keeps the active source's fields as
// the top-level ones.
func (b SyncBinding) WithSources(sources []SyncBinding) SyncBinding {
	active := NormalizeBinding(b)
	merged := make([]SyncBinding, 0, len(sources))
	for _, s := range sources {
		s = s.Flatten()
		if s.ID == "" {
			s.ID = SyncSourceID(s)
		}
		if s.ID == "" || s.ID == active.ID {
			continue
		}
		merged = append(merged, s)
	}
	merged = append([]SyncBinding{active}, merged...)
	out := active
	out.Sources = merged
	out.ActiveSource = active.ID
	return out
}

// FindSource returns the source with id, active one included.
func (b SyncBinding) FindSource(id string) (SyncBinding, bool) {
	for _, s := range b.SourceList() {
		if s.ID == id {
			return s, true
		}
	}
	return SyncBinding{}, false
}

// LoadSyncBinding reads a root's binding. A missing file, unreadable bytes or
// an unknown mode degrade to "local" rather than failing the Collection load:
// a broken .sync.json must never hide a user's requests.
func LoadSyncBinding(dir string) SyncBinding {
	path := SyncBindingPath(dir)
	if path == "" {
		return SyncBinding{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return SyncBinding{}
	}
	var b SyncBinding
	if err := json.Unmarshal(data, &b); err != nil {
		return SyncBinding{}
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) == nil {
		b.raw = raw
	}
	if b.Mode == "" {
		b.Mode = SyncModeAuto
	}
	// A file written by this build carries every source; a file written by the
	// desktop client (or an older build of this one) carries only the top level.
	// Both load into the same shape: the active source plus its siblings.
	if len(b.Sources) > 0 {
		sources := make([]SyncBinding, 0, len(b.Sources))
		for _, s := range b.Sources {
			if s.Mode == "" {
				s.Mode = SyncModeAuto
			}
			if s.ID == "" {
				s.ID = SyncSourceID(s)
			}
			sources = append(sources, s)
		}
		b.Sources = sources
		active := b.ActiveSource
		if active == "" {
			active = SyncSourceID(b)
		}
		if picked, ok := b.FindSource(active); ok {
			// The nested copy is authoritative: it is what a run last wrote.
			// The full list is kept aside first, because replacing b with the
			// picked source drops the siblings it was loaded from.
			raw := b.raw
			all := b.Sources
			b = picked
			b.raw = raw
			b.Sources = all
		}
	} else {
		b = NormalizeBinding(b)
	}
	if len(b.Sources) > 0 {
		b.Sources = b.WithSources(b.Sources).Sources
	}
	b.ActiveSource = b.ID
	// A token written by an older build is plaintext in a file users copy
	// around. Sealing it in place is a one-way migration: the file keeps
	// working, but copying the directory no longer carries a usable secret.
	migratePlaintextToken(dir, &b)
	return b
}

// migratePlaintextToken re-seals a legacy plaintext token. Failure leaves the
// binding usable: an unsealed token still authenticates, just less safely.
func migratePlaintextToken(dir string, b *SyncBinding) {
	if b.TokenEnc == "" || strings.HasPrefix(b.TokenEnc, "pat:v1:") {
		return
	}
	sealed, err := syncing.SealPAT(b.TokenEnc, "")
	if err != nil {
		return
	}
	b.TokenEnc = sealed
	_ = SaveSyncBinding(dir, *b)
}

// TokenLocked reports whether a bound root's token cannot be decrypted here:
// the binding was copied from another machine and its local key is missing.
// The UI says so instead of showing an empty token field, which would read as
// "no token" and send the user looking for the wrong problem.
func TokenLocked(b SyncBinding) bool {
	if b.TokenEnc == "" || !b.IsBound() {
		return false
	}
	_, err := syncing.OpenPAT(b.TokenEnc, "")
	return err != nil
}

// SaveSyncBinding writes the binding atomically with 0600: it can carry a
// device id, and a half-written file would read as "local" and silently
// detach the root.
func SaveSyncBinding(dir string, b SyncBinding) error {
	path := SyncBindingPath(dir)
	if path == "" {
		return errors.New(i18n.T("集合没有目录，无法写入同步绑定"))
	}
	if b.Mode == "" {
		b.Mode = SyncModeAuto
	}
	// Merge unknown keys back before removing the raw view from the encoding:
	// a map keeps the fields, and json.Marshal of the struct would drop them.
	data, err := b.Marshal()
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

// Marshal encodes the binding, keeping keys this build does not model and
// writing the whole source list next to the active source's top-level copy.
func (b SyncBinding) Marshal() ([]byte, error) {
	// The top-level fields are the active source without its siblings; the
	// source list itself is read from the original value, which still has it.
	active := NormalizeBinding(b)
	type plain SyncBinding
	base, err := json.Marshal(plain(active))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	// Nested sources are the same shape without their own list, so the file
	// never nests a list inside a list.
	if len(b.Sources) > 0 {
		sources := b.SourceList()
		flat := make([]map[string]any, 0, len(sources))
		for _, s := range sources {
			raw, err := json.Marshal(plain(s.Flatten()))
			if err != nil {
				return nil, err
			}
			var one map[string]any
			if err := json.Unmarshal(raw, &one); err != nil {
				return nil, err
			}
			flat = append(flat, one)
		}
		m["sources"] = flat
		m["activeSource"] = active.ActiveSource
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

// ClearSyncBinding removes the binding, returning the root to local.
func ClearSyncBinding(dir string) error {
	path := SyncBindingPath(dir)
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// SyncBadge is what the tree row shows for a root: empty for a plain local
// Collection (the common case must stay quiet), otherwise the mode label and
// whether the root is read-only.
func SyncBadge(col *Collection) (label string, readOnly bool) {
	if col == nil {
		return "", false
	}
	// 只读分享的根没有目录，也没有 .sync.json；它自己的徽标说明来源。
	if col.ReadOnly {
		return i18n.T("只读分享"), true
	}
	if col.Dir == "" {
		return "", false
	}
	b := col.Binding
	if !b.IsBound() {
		return "", false
	}
	label = b.ModeLabel()
	if b.IsReadOnly() {
		label += " · 只读"
		readOnly = true
	}
	return label, readOnly
}
