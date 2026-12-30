// Package settings stores user preferences in one JSON file. It owns the
// field names, the config path and the atomic write, so UI code never has to
// know the on-disk shape.
package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"api-doc-mygo/internal/channel"
)

const Version = 3

// Collection is one remembered collection root.
type Collection struct {
	Dir string `json:"dir"`
	Env string `json:"env,omitempty"`
}

// Settings is the 36-field preference set migrated from the desktop client.
// Version is file metadata and does not count toward the 36 fields.
type Settings struct {
	Version int `json:"version"`

	Theme             string            `json:"theme"`
	TimeoutSec        int               `json:"timeoutSec"`
	NoFollowRedirects bool              `json:"noFollowRedirects"`
	InsecureSSL       bool              `json:"insecureSsl"`
	UpdateRepo        string            `json:"updateRepo"`
	CloseToTray       bool              `json:"closeToTray"`
	StartWindowed     bool              `json:"startWindowed"`
	NoSealSecrets     bool              `json:"noSealSecrets"`
	NoCookiePersist   bool              `json:"noCookiePersist"`
	Proxy             string            `json:"proxy"`
	ClientCert        string            `json:"clientCert"`
	ClientKey         string            `json:"clientKey"`
	NoAutoSave        bool              `json:"noAutoSave"`
	AutoSaveSec       int               `json:"autoSaveSec"`
	SplitSideBySide   bool              `json:"splitSideBySide"`
	SidebarWidth      float32           `json:"sidebarWidth,omitempty"`
	RecentCollections []string          `json:"recentCollections"`
	DocSplit          float32           `json:"docSplit"`
	UIScale           int               `json:"uiScale"`
	Envs              map[string]string `json:"envs"`
	CollapsedFolders  map[string]bool   `json:"collapsedFolders"`
	CollectionRoot    string            `json:"collectionRoot"`
	LastCollection    string            `json:"lastCollection"`
	LastCollections   []Collection      `json:"lastCollections"`
	SortMode          int               `json:"sortMode"`
	ActiveCollection  int               `json:"activeCollection"`

	MCPEnabled         bool     `json:"mcpEnabled"`
	MCPAddr            string   `json:"mcpAddr"`
	MCPToken           string   `json:"mcpToken"`
	MCPReadOnly        bool     `json:"mcpReadOnly"`
	MCPAllowOrigins    []string `json:"mcpAllowOrigins"`
	MCPConsentDisabled bool     `json:"mcpConsentDisabled"`
	MCPGroups          []string `json:"mcpGroups"`
	MCPAllow           []string `json:"mcpAllow"`
	// MCPAlwaysGroups are tool groups the user chose to trust permanently.
	// The 15-minute grants are session-only and live in memory, so a restart
	// always returns to asking.
	MCPAlwaysGroups []string `json:"mcpAlwaysGroups,omitempty"`

	MockDirs    []string `json:"mockDirs"`
	MockEnabled bool     `json:"mockEnabled"`
	MockAddr    string   `json:"mockAddr"`

	// App-only preferences. The 36 fields above are the desktop contract;
	// these are additions of this client and are ignored by older builds.
	MaxResponseMiB int    `json:"maxResponseMiB"` // response read cap, 1..200
	MdEditorMode   string `json:"mdEditorMode"`   // source | preview | split (旧值 rich 视为 preview)
	// NoSyncScroll leaves the split view's two panes scrolling on their own.
	// It is stored without the default so that a file written before this
	// preference existed still scrolls them together.
	NoSyncScroll bool `json:"noSyncScroll,omitempty"`
	// Language is the interface language: "zh" (default) or "en". Empty means
	// Chinese, which is also the source language of the message table.
	Language string `json:"language,omitempty"`
	// NoOverwriteConfirm turns off the confirmation prompt shown before generated
	// response data or response fields replace existing content. Stored negative
	// so an older settings.json without this key keeps prompting.
	NoOverwriteConfirm bool `json:"noOverwriteConfirm,omitempty"`
	// NoAutoDetectType turns off automatic type detection when pasting into the
	// request body or the response data editor. Stored negative so old files
	// keep detecting.
	NoAutoDetectType bool `json:"noAutoDetectType,omitempty"`
	// LineNumbers shows line numbers in the request/response source editors.
	// A settings-dialog switch that used to live only in memory: it vanished on
	// restart and an abandoned edit survived closing the dialog.
	LineNumbers bool `json:"lineNumbers,omitempty"`
	// PDFFont is a TrueType font used for PDF export. Empty means the platform
	// candidates are tried; fpdf cannot read .ttc or CFF outlines, so a user
	// whose only CJK font is one of those has to point this at a .ttf.
	PDFFont string `json:"pdfFont,omitempty"`
	// CopyPromptTemplate is the sentence the tree's 复制提示信息 writes to the
	// clipboard. It carries one resource so a user can hand it to an agent
	// without explaining where to look. Placeholders: {id} {collection} {kind}
	// {name}. Empty falls back to DefaultCopyPromptTemplate, so an old
	// settings.json keeps working without a migration.
	CopyPromptTemplate string `json:"copyPromptTemplate,omitempty"`

	// 编辑记录的清理策略是全局的，所有集合共用一套。开关存成负向字段：
	// 旧 settings.json 没有这个键时零值表示「开启自动清理」，与新默认一致。
	NoEditHistoryCleanup bool `json:"noEditHistoryCleanup,omitempty"`
	// EditHistoryDays is how many days a revision is kept; 0 (an older file
	// without the key) falls back to the 30-day default.
	EditHistoryDays int `json:"editHistoryDays,omitempty"`

	// SyncDeviceID is this machine's stable id in sync pushes. One machine has
	// one id even when it syncs several roots.
	SyncDeviceID string `json:"syncDeviceId,omitempty"`
	// SyncServer / SyncToken / SyncProject are the last binding form values, so
	// the sync panel reopens where the user left it. The token here is a PAT;
	// a bound root keeps only its ciphertext (W07 hardens this further).
	SyncServer     string `json:"syncServer,omitempty"`
	SyncProject    uint64 `json:"syncProject,omitempty"`
	SyncDeviceName string `json:"syncDeviceName,omitempty"`

	// Extra holds keys this build does not know about, so a file written by a
	// newer build survives being opened and saved here. The project ships a
	// dev and a prod channel against the same config directory: without this,
	// switching channels once silently dropped every new field. Request files
	// already carry their unknown keys this way (explorer's Extra), and
	// settings should behave the same.
	Extra map[string]any `json:"-"`
}

// DefaultCopyPromptTemplate is what 复制提示信息 writes before the user edits
// the setting. It names the tool the agent has to call, because a bare id tells
// it nothing about which of mygo's tools takes one.
const DefaultCopyPromptTemplate = "使用 mygo 获取集合「{collection}」中 id 为 {id} 的{kind}「{name}」"

// CopyPrompt renders the template for one resource. An empty template falls
// back to the default so callers never have to check. Placeholders are plain
// string replacement rather than fmt: the text is user data and may legitimately
// contain braces or percent signs.
func (s Settings) CopyPrompt(id, collection, kind, name string) string {
	tpl := s.CopyPromptTemplate
	if tpl == "" {
		tpl = DefaultCopyPromptTemplate
	}
	return strings.NewReplacer(
		"{id}", id,
		"{collection}", collection,
		"{kind}", kind,
		"{name}", name,
	).Replace(tpl)
}

// Default returns the launch defaults used before a settings file exists.
func Default() Settings {
	return Settings{
		Version:          Version,
		Theme:            "system",
		TimeoutSec:       20,
		AutoSaveSec:      30,
		SplitSideBySide:  true,
		SidebarWidth:     190,
		DocSplit:         50,
		UIScale:          125,
		Envs:             map[string]string{},
		CollapsedFolders: map[string]bool{},
		MockAddr:         channel.DefaultMockAddr(),
		MCPAddr:          channel.DefaultMCPAddr(),
		MaxResponseMiB:   10,
		MdEditorMode:     "preview",
		EditHistoryDays:  30,
		// Local servers start off until the user turns them on; a fresh
		// install must not listen on 2027/3010 behind the user's back.
		MockEnabled: false,
		MCPEnabled:  false,
	}
}

// MaxResponseMiBLimit is the ceiling for the response cap, in MiB.
const MaxResponseMiBLimit = 200

// clampInt keeps v inside [lo, hi]; an out-of-range value falls back to def
// when def is inside the range, which is what a settings file should mean by
// "nonsense here".
func clampInt(v, lo, hi, def int) int {
	if v >= lo && v <= hi {
		return v
	}
	if def >= lo && def <= hi {
		return def
	}
	return lo
}

// MaxResponseMB is the effective response cap in MiB, clamped so a hand-edited
// settings.json cannot set 0 (no cap) or an absurd value.
func (s Settings) MaxResponseMB() int {
	if s.MaxResponseMiB < 1 {
		return 1
	}
	if s.MaxResponseMiB > MaxResponseMiBLimit {
		return MaxResponseMiBLimit
	}
	return s.MaxResponseMiB
}

// EditHistoryRetentionDays is the effective edit-history retention in days,
// clamped to 1..3650. A zero value (an older settings.json without the key)
// means the 30-day default.
func (s Settings) EditHistoryRetentionDays() int {
	if s.EditHistoryDays < 1 {
		return 30
	}
	if s.EditHistoryDays > 3650 {
		return 3650
	}
	return s.EditHistoryDays
}

// Path returns ~/.config/<channel.AppDir()>/settings.json (os.UserConfigDir
// on every platform); the dev build uses a separate directory.
func Path() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), "settings.json"), nil
}

// Load reads settings from the default path. ok is false when the file does
// not exist yet; callers then use Default or migrate the old session.
func Load() (Settings, bool, error) {
	path, err := Path()
	if err != nil {
		return Default(), false, err
	}
	return LoadFrom(path)
}

// LoadFrom reads settings from an explicit path, for tests and migration.
func LoadFrom(path string) (Settings, bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), false, nil
		}
		return Default(), false, err
	}
	s := Default()
	if err := json.Unmarshal(b, &s); err != nil {
		// Keep the broken file. Falling through to Default and letting the next
		// save overwrite it destroys every preference — including the MCP
		// token — with no way to recover them by hand. The rename is best
		// effort: a failure here must not stop the app from starting.
		backupBroken(path)
		return Default(), false, fmt.Errorf("读 settings.json: %w", err)
	}
	// Keep the keys this build does not model. They are written back on save,
	// so a downgrade (or the other channel) cannot erase them.
	if extra := unknownJSONKeys(b); len(extra) > 0 {
		s.Extra = extra
	}
	if s.Version < 2 {
		// v1 auto-started Mock on every launch and saved MockEnabled=true, so
		// an existing file cannot tell opt-in from the old default. Turn both
		// local servers off once when upgrading; the user can turn them back
		// on in the panel and later versions keep that choice.
		s.MockEnabled, s.MCPEnabled = false, false
	}
	if s.Version < 3 && s.UIScale == 110 {
		// 110% was the old default; 125% is the new one. A deliberate other
		// scale is preserved.
		s.UIScale = 125
	}
	if s.Version < Version {
		s.Version = Version
	}
	if s.Envs == nil {
		s.Envs = map[string]string{}
	}
	if s.CollapsedFolders == nil {
		s.CollapsedFolders = map[string]bool{}
	}
	// Clamp every bounded number on read, not only the response cap. A negative
	// autoSaveSec reaches time.NewTicker and panics; a zero UIScale collapses
	// the whole layout; a negative timeout is nonsense even though the send
	// path happens to guard it.
	if s.MaxResponseMiB <= 0 {
		s.MaxResponseMiB = Default().MaxResponseMiB
	}
	if s.MaxResponseMiB > MaxResponseMiBLimit {
		s.MaxResponseMiB = MaxResponseMiBLimit
	}
	s.TimeoutSec = clampInt(s.TimeoutSec, 0, 300, Default().TimeoutSec)
	s.AutoSaveSec = clampInt(s.AutoSaveSec, 1, 600, Default().AutoSaveSec)
	s.UIScale = clampInt(s.UIScale, 80, 200, Default().UIScale)
	if s.MdEditorMode == "" {
		s.MdEditorMode = Default().MdEditorMode
	}
	return s, true, nil
}

// Save writes settings atomically with 0600 permissions. The temporary file
// lives in the same directory so rename is atomic on one filesystem.
func Save(s Settings) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return SaveTo(path, s)
}

// SaveTo writes settings to an explicit path.
func SaveTo(path string, s Settings) error {
	if s.Version == 0 {
		s.Version = Version
	}
	// Clamp before writing, not only on read: a file that holds 999 for the
	// response cap looks valid to the next reader and misleads anyone
	// debugging with it in hand.
	s.MaxResponseMiB = s.MaxResponseMB()
	s.TimeoutSec = clampInt(s.TimeoutSec, 0, 300, Default().TimeoutSec)
	s.AutoSaveSec = clampInt(s.AutoSaveSec, 1, 600, Default().AutoSaveSec)
	s.UIScale = clampInt(s.UIScale, 80, 200, Default().UIScale)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.marshalFields(), "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// knownJSONKeys lists the json names this struct models, so unknownJSONKeys can
// tell a key from a newer build apart from one already handled here. It is read
// off the struct once through reflection; a hardcoded list would drift.
func knownJSONKeys() map[string]bool {
	t := reflect.TypeOf(Settings{})
	out := make(map[string]bool, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}

// unknownJSONKeys returns the top-level keys in data that Settings does not
// model. Only the top level: a nested unknown field inside a known struct would
// need the whole-file merge explorer does, and nothing writes those.
func unknownJSONKeys(data []byte) map[string]any {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	known := knownJSONKeys()
	out := map[string]any{}
	for k, v := range raw {
		if !known[k] {
			out[k] = v
		}
	}
	return out
}

// marshalFields returns the struct as a map with Extra merged back in, so the
// encoder writes both the modelled fields and the ones carried through from a
// newer build. A known key always wins over Extra: for this build the field is
// the truth.
func (s Settings) marshalFields() map[string]any {
	out := map[string]any{}
	for k, v := range s.Extra {
		out[k] = v
	}
	// alias has no methods, so marshalling it cannot call back into here.
	type alias Settings
	raw, err := json.Marshal(alias(s))
	if err != nil {
		return out
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return out
	}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

// backupBroken moves an unreadable settings file aside so the next save cannot
// destroy what it holds. The suffix carries the time so several bad files in a
// row all survive, which matters when the cause is a half-written sync.
func backupBroken(path string) {
	if path == "" {
		return
	}
	backup := path + ".broken-" + time.Now().Format("20060102-150405")
	if err := os.Rename(path, backup); err != nil {
		// Copy instead: a rename across a permission boundary fails, and
		// leaving the original untouched is still better than overwriting it.
		if data, readErr := os.ReadFile(path); readErr == nil {
			_ = os.WriteFile(backup, data, 0o600)
		}
	}
}
