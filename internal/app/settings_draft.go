package app

import (
	"api-doc-mygo/internal/settings"

	"github.com/egoist/mygo"
)

// Settings used to be applied the moment a control moved: every widget in the
// dialog writes an a.prefs field directly, and the send path reads a.prefs. So
// "保存" saved what had already taken effect, and closing with the cross left
// a half-edited config in force for the rest of the session while the file
// still held the old one — the two runs disagreed.
//
// The dialog keeps binding a.prefs (31 widgets across four panes; a draft copy
// would mean threading it through all of them), but the values are snapshotted
// when the dialog opens. 保存 and 保存并关闭 clear the snapshot; closing
// otherwise restores it, so an abandoned edit leaves no trace.

// settingsSnapshot is the prefs as they were when the dialog opened. Nil means
// no edit is in progress.
func (a *app) openSettings() {
	if a.settingsOpen.Peek() {
		return
	}
	snap := a.prefs
	// The snapshot is a value copy, but the maps inside are shared. Deep-copy
	// the ones the dialog can touch, or restoring would also undo an edit that
	// legitimately happened elsewhere.
	snap.Envs = copyStringMap(a.prefs.Envs)
	snap.CollapsedFolders = copyBoolMap(a.prefs.CollapsedFolders)
	snap.LastCollections = append([]settings.Collection(nil), a.prefs.LastCollections...)
	snap.RecentCollections = append([]string(nil), a.prefs.RecentCollections...)
	a.settingsSnapshot = &snap
	// The controls bind the form's signals, so the values the dialog opens
	// with are put there first: the prefs as they stand now (which the snapshot
	// holds), the zoom, the appearance and the language.
	a.seedSettingsForm()
	a.settingsOpen.Set(true)
}

// closeSettings closes the dialog. Without a save in this session the edits are
// rolled back; with one, saveSettings already cleared the snapshot.
func (a *app) closeSettings() {
	if a.settingsSnapshot != nil {
		a.restoreSettings(*a.settingsSnapshot)
		a.settingsSnapshot = nil
	}
	a.settingsOpen.Set(false)
}

// confirmSettingsSave keeps the current values as the new baseline. Called by
// the 保存 button after it writes the file. The settings switch writes
// prefs.MockEnabled directly, so apply it to the running service here.
func (a *app) confirmSettingsSave() {
	a.settingsSnapshot = nil
	if a.mockOn != a.prefs.MockEnabled {
		a.toggleMock()
	}
	// 「不加密敏感值」: apply the sealing policy now so the next environment
	// save writes plaintext where the switch says it will.
	setSealSecrets(!a.prefs.NoSealSecrets)
	// 编辑记录的清理策略是全局设置：保存后立即推给存储层并按新期限清理一次。
	a.applyEditHistoryPolicy()
}

// restoreSettings puts the prefs back and re-applies the side effects the
// dialog may have triggered: the zoom and theme are read from prefs on
// rebuild, but the client and the cookie jar were rebuilt from the edited
// values and must follow.
func (a *app) restoreSettings(snap settings.Settings) {
	a.prefs = snap
	if a.prefs.UIScale > 0 {
		a.zoom = float32(a.prefs.UIScale) / 100
	}
	a.themeSource = themeSourceFor(a.prefs.Theme)
	setThemeSource(a.themeSource)
	setSealSecrets(!a.prefs.NoSealSecrets)
	// The client and the jar are rebuilt only for a live app: newHTTPClient
	// reads files and cookiesPath resolves the config dir, neither of which a
	// headless test wants to trigger when it only checks that prefs rolled back.
	if a.persist {
		if client, err := newHTTPClient(clientOptions(a.prefs)); err == nil {
			a.client = client
		}
		a.cookies.SetPersist(!a.prefs.NoCookiePersist, cookiesPath())
	}
	// The dialog's controls hold the form's signals: roll them back too, so a
	// reopen shows the restored values and not the abandoned edits.
	a.seedSettingsForm()
}

func copyStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyBoolMap(in map[string]bool) map[string]bool {
	if in == nil {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// themeSourceFor is the inverse of themeName: the stored string back to a
// ThemeSource. An unknown value keeps the current appearance rather than
// guessing.
func themeSourceFor(name string) mygo.ThemeSource {
	switch name {
	case "dark":
		return mygo.ThemeDark
	case "light":
		return mygo.ThemeLight
	}
	return mygo.ThemeSystem
}
