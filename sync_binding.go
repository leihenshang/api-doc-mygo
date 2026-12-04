package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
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
//
// One directory may be bound to several projects (W06). The struct itself is
// always the *active* source, because every existing call site — the engine,
// the tree badge, the overview card — reads a single binding. The other sources
// travel in Sources, and the file keeps the active one at the top level so the
// desktop client, which knows only one source, still reads the directory the
// same way it always did.
type syncBinding struct {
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
	// only sends what changed instead of the whole collection.
	Pushed map[string]string `json:"pushed,omitempty"`
	// Revs is the server item revision per UID, sent as base_rev so the server
	// can detect a concurrent edit instead of blindly overwriting.
	Revs map[string]int64 `json:"revs,omitempty"`
	// Sources are the other bindings of this directory, active one included;
	// ActiveSource names the one the top-level fields mirror.
	Sources      []syncBinding `json:"sources,omitempty"`
	ActiveSource string        `json:"activeSource,omitempty"`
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

// syncSourceID names a source by where it points, not by when it was added:
// the same server and project must produce the same id across machines and
// across a re-bind, or the cursors and pushed hashes would start over.
func syncSourceID(b syncBinding) string {
	if b.ServerURL == "" || b.ProjectID == 0 {
		return ""
	}
	return strings.TrimSuffix(b.ServerURL, "/") + "#" + strconv.FormatUint(b.ProjectID, 10)
}

// shortSourceID is the directory name used for a source's conflict copies: a
// hash keeps two servers with the same project id apart, and stays short enough
// to read in a path.
func shortSourceID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:3])
}

// flatten drops the multi-source fields so a source can be nested inside the
// file without carrying its siblings along.
func (b syncBinding) flatten() syncBinding {
	b.Sources = nil
	b.ActiveSource = ""
	return b
}

// normalize fills the id, the active source and the source list, so every
// caller sees one consistent shape whether the file had one source or several.
func normalizeBinding(b syncBinding) syncBinding {
	b = b.flatten()
	if b.ID == "" {
		b.ID = syncSourceID(b)
	}
	if b.ActiveSource == "" {
		b.ActiveSource = b.ID
	}
	return b
}

// sourceList returns every source of the directory, the active one first. It is
// what the picker and the conflict-copy naming use. An unbound placeholder (no
// server, no project) is never a source: it appears only while a directory has
// no binding at all, and listing it would add an empty row to the picker.
func (b syncBinding) sourceList() []syncBinding {
	active := normalizeBinding(b)
	out := make([]syncBinding, 0, 1+len(b.Sources))
	if active.ID != "" {
		out = append(out, active)
	}
	for _, s := range b.Sources {
		s = s.flatten()
		if s.ID == "" {
			s.ID = syncSourceID(s)
		}
		if s.ID == "" || s.ID == active.ID {
			continue
		}
		out = append(out, s)
	}
	return out
}

// withSources replaces the source list and keeps the active source's fields as
// the top-level ones.
func (b syncBinding) withSources(sources []syncBinding) syncBinding {
	active := normalizeBinding(b)
	merged := make([]syncBinding, 0, len(sources))
	for _, s := range sources {
		s = s.flatten()
		if s.ID == "" {
			s.ID = syncSourceID(s)
		}
		if s.ID == "" || s.ID == active.ID {
			continue
		}
		merged = append(merged, s)
	}
	merged = append([]syncBinding{active}, merged...)
	out := active
	out.Sources = merged
	out.ActiveSource = active.ID
	return out
}

// findSource returns the source with id, active one included.
func (b syncBinding) findSource(id string) (syncBinding, bool) {
	for _, s := range b.sourceList() {
		if s.ID == id {
			return s, true
		}
	}
	return syncBinding{}, false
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
	// A file written by this build carries every source; a file written by the
	// desktop client (or an older build of this one) carries only the top level.
	// Both load into the same shape: the active source plus its siblings.
	if len(b.Sources) > 0 {
		sources := make([]syncBinding, 0, len(b.Sources))
		for _, s := range b.Sources {
			if s.Mode == "" {
				s.Mode = syncModeAuto
			}
			if s.ID == "" {
				s.ID = syncSourceID(s)
			}
			sources = append(sources, s)
		}
		b.Sources = sources
		active := b.ActiveSource
		if active == "" {
			active = syncSourceID(b)
		}
		if picked, ok := b.findSource(active); ok {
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
		b = normalizeBinding(b)
	}
	b.Sources = b.withSources(b.Sources).Sources
	b.ActiveSource = b.ID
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

// marshal encodes the binding, keeping keys this build does not model and
// writing the whole source list next to the active source's top-level copy.
func (b syncBinding) marshal() ([]byte, error) {
	// The top-level fields are the active source without its siblings; the
	// source list itself is read from the original value, which still has it.
	active := normalizeBinding(b)
	type plain syncBinding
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
	if sources := b.sourceList(); len(sources) > 0 {
		flat := make([]map[string]any, 0, len(sources))
		for _, s := range sources {
			raw, err := json.Marshal(plain(s.flatten()))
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
// failed write leaves the UI on the old state. A binding without an explicit
// source list inherits the directory's other sources, which is what re-binding
// the active source means: replace that one, keep the rest.
func (a *app) setSyncBinding(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	if len(b.Sources) == 0 && len(col.Binding.Sources) > 0 {
		b.Sources = col.Binding.sourceList()
	}
	b = b.withSources(b.Sources)
	if err := saveSyncBinding(col.Dir, b); err != nil {
		return err
	}
	col.Binding = b
	return nil
}

// addSyncSource binds one more project to the same directory and makes it the
// active source, so the pull that follows the bind goes to the project the user
// just typed instead of the one that happened to be active.
func (a *app) addSyncSource(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	b = normalizeBinding(b)
	all := append(col.Binding.sourceList(), b)
	merged := b.withSources(all)
	if err := saveSyncBinding(col.Dir, merged); err != nil {
		return err
	}
	col.Binding = merged
	return nil
}

// switchSyncSource makes another bound source active. Cursors, pushed hashes
// and revisions live inside each source, so switching never resumes from the
// other project's position.
func (a *app) switchSyncSource(col *collection, id string) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	target, ok := col.Binding.findSource(id)
	if !ok {
		return errors.New(T("同步源不存在"))
	}
	merged := target.withSources(col.Binding.sourceList())
	if err := saveSyncBinding(col.Dir, merged); err != nil {
		return err
	}
	col.Binding = merged
	return nil
}

// removeSyncSource unbinds one source. Removing the last one clears the file and
// returns the root to local; removing the active one activates the first that
// remains, so the panel never shows an empty binding with sources behind it.
func (a *app) removeSyncSource(col *collection, id string) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	var keep []syncBinding
	for _, s := range col.Binding.sourceList() {
		if s.ID != id {
			keep = append(keep, s)
		}
	}
	if len(keep) == 0 {
		if err := clearSyncBinding(col.Dir); err != nil {
			return err
		}
		col.Binding = syncBinding{}
		return nil
	}
	merged := keep[0].withSources(keep)
	if err := saveSyncBinding(col.Dir, merged); err != nil {
		return err
	}
	col.Binding = merged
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
