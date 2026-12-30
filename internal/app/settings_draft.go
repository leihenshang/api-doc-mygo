package app

import (
	"math"

	"api-doc-mygo/internal/i18n"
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
	a.settingsSnapshot = a.copySettingsSnapshot()
	a.settingsDocSplits = a.copyDocSplits()
	a.settingsLangBefore = i18n.Current()
	// The controls bind the form's signals, so the values the dialog opens
	// with are put there first: the prefs as they stand now (which the snapshot
	// holds), the zoom, the appearance and the language.
	a.seedSettingsForm()
	a.settingsOpen.Set(true)
}

// copyDocSplits deep-copies the per-document split positions so a rollback can
// undo a 文档分屏比例 edit that also wrote the active document's split.
func (a *app) copyDocSplits() map[string]float32 {
	if a.docSplits == nil {
		return nil
	}
	out := make(map[string]float32, len(a.docSplits))
	for k, v := range a.docSplits {
		out[k] = v
	}
	return out
}

// copySettingsSnapshot deep-copies the prefs so the dialog's abandoned edits can
// be rolled back without touching maps shared with live state. The live UI
// state (zoom, appearance, line numbers, interface language) is captured too:
// newApp starts at 110% zoom before the first save writes prefs.UIScale, and a
// headless or freshly launched app can be ahead of prefs on those fields, so a
// rollback reads what was on screen rather than a stale preference.
func (a *app) copySettingsSnapshot() *settings.Settings {
	snap := a.prefs
	snap.Envs = copyStringMap(a.prefs.Envs)
	snap.CollapsedFolders = copyBoolMap(a.prefs.CollapsedFolders)
	snap.LastCollections = append([]settings.Collection(nil), a.prefs.LastCollections...)
	snap.RecentCollections = append([]string(nil), a.prefs.RecentCollections...)
	if a.zoom > 0 {
		snap.UIScale = int(math.Round(float64(a.zoom) * 100))
	}
	snap.Theme = themeName(a.themeSource)
	snap.LineNumbers = a.lineNumbers.Peek()
	return &snap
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
	// The saved values become the new baseline for the dialog: edits made
	// after this save and then closed without saving roll back to this saved
	// state instead of lingering in memory (and disagreeing with the file).
	a.settingsSnapshot = a.copySettingsSnapshot()
	a.settingsDocSplits = a.copyDocSplits()
	if a.mockOn != a.prefs.MockEnabled {
		// toggleMock writes prefs and calls saveSettings; with the new baseline
		// installed that write would be skipped by the unsaved-dialog guard.
		// Clear the snapshot around it so the service state reaches the file,
		// then take the post-toggle prefs (MockEnabled/MockAddr) as the baseline.
		a.settingsSnapshot = nil
		a.toggleMock()
		a.settingsSnapshot = a.copySettingsSnapshot()
		a.settingsDocSplits = a.copyDocSplits()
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
	if a.zoomCtx != nil {
		// The zoom picker applied c.SetZoom as it changed; roll the live zoom
		// back too when the dialog closes without saving. ui.Context is only
		// available inside a window frame, so it is kept from the picker's
		// handler instead of calling ui.Current() here.
		a.zoomCtx.SetZoom(a.zoom)
	}
	a.themeSource = themeSourceFor(a.prefs.Theme)
	setThemeSource(a.themeSource)
	a.lineNumbers.Set(a.prefs.LineNumbers)
	setSealSecrets(!a.prefs.NoSealSecrets)
	// Markdown default view is a package global the editor reads at creation;
	// an abandoned pick must not change documents opened afterwards.
	mdDefaultMode = mdModeFromName(a.prefs.MdEditorMode)
	// 文档分屏比例 also wrote the active document's split and the per-document
	// map; put those back with the preference.
	if a.settingsDocSplits != nil {
		a.docSplits = a.settingsDocSplits
	}
	for _, tb := range a.tabs {
		if tb != nil && tb.isDoc() && tb.Md != nil {
			if split, ok := a.docSplits[tb.Doc.ID]; ok && split >= 10 && split <= 90 {
				tb.Md.setSplitPercent(split)
			} else if a.prefs.DocSplit >= 10 && a.prefs.DocSplit <= 90 {
				tb.Md.setSplitPercent(a.prefs.DocSplit)
			}
		}
	}
	// The response cap and the insecure hint are live state too.
	setMaxResponseMiB(a.prefs.MaxResponseMB())
	a.setInsecureSSL(a.prefs.InsecureSSL)
	a.applyEditHistoryPolicy()
	// The language is a global live setting too: the picker switched i18n on
	// click, so rollback must restore it or closing without saving leaves the
	// screen in the abandoned language (and the next launch reads whatever the
	// last save wrote).
	// The interface language the dialog opened in (not necessarily
	// prefs.Language: a -lang flag or an external switch can be ahead of it)
	// is what a cancelled switch has to restore on screen.
	if a.settingsLangBefore != "" {
		setUILang(a.settingsLangBefore)
	} else {
		setUILang(a.prefs.Language)
	}
	// The Mock service is live state as well: a 启动/停止 Mock click in the
	// dialog or the tray while it was open must be undone with the rest when
	// the dialog is closed without saving.
	if a.mockOn != a.prefs.MockEnabled {
		a.toggleMock()
	}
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
