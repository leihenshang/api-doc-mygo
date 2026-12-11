// Package settings stores user preferences in one JSON file. It owns the
// field names, the config path and the atomic write, so UI code never has to
// know the on-disk shape.
package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

	// SyncDeviceID is this machine's stable id in sync pushes. One machine has
	// one id even when it syncs several roots.
	SyncDeviceID string `json:"syncDeviceId,omitempty"`
	// SyncServer / SyncToken / SyncProject are the last binding form values, so
	// the sync panel reopens where the user left it. The token here is a PAT;
	// a bound root keeps only its ciphertext (W07 hardens this further).
	SyncServer     string `json:"syncServer,omitempty"`
	SyncProject    uint64 `json:"syncProject,omitempty"`
	SyncDeviceName string `json:"syncDeviceName,omitempty"`
}

// DefaultCopyPromptTemplate is what 复制提示信息 writes before the user edits
// the setting. It names the tool the agent has to call, because a bare id tells
// it nothing about which of mygo's tools takes one.
const DefaultCopyPromptTemplate = "使用 mygo 获取集合「{collection}」中 id 为 {id} 的{kind}「{name}」，接着按需读取或修改。"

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
		// Local servers start off until the user turns them on; a fresh
		// install must not listen on 2027/3010 behind the user's back.
		MockEnabled: false,
		MCPEnabled:  false,
	}
}

// MaxResponseMB is the effective response cap in MiB, clamped so a hand-edited
// settings.json cannot set 0 (no cap) or an absurd value.
func (s Settings) MaxResponseMB() int {
	if s.MaxResponseMiB < 1 {
		return 1
	}
	if s.MaxResponseMiB > 200 {
		return 200
	}
	return s.MaxResponseMiB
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
		return Default(), false, fmt.Errorf("读 settings.json: %w", err)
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
	if s.MaxResponseMiB <= 0 {
		s.MaxResponseMiB = Default().MaxResponseMiB
	}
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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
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
