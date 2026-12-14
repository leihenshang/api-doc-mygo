package app

import (
	"math"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/settings"

	"github.com/egoist/mygo"
)

// loadAppSettings reads settings.json. If it does not exist, an old
// session.json is migrated once (the old file is kept untouched), matching the
// D4/A03 migration rule.
func loadAppSettings() (settings.Settings, bool) {
	s, ok, err := settings.Load()
	if err == nil && ok {
		return s, true
	}
	st, hasSession := loadSession()
	if !hasSession {
		return settings.Default(), false
	}
	s = settings.Default()
	if st.Zoom > 0 {
		s.UIScale = int(math.Round(float64(st.Zoom) * 100))
	}
	s.ActiveCollection = st.Active
	s.LastCollections = make([]settings.Collection, 0, len(st.Collections))
	s.RecentCollections = make([]string, 0, len(st.Collections))
	s.Envs = map[string]string{}
	for _, c := range st.Collections {
		s.LastCollections = append(s.LastCollections, settings.Collection{Dir: c.Dir, Env: c.Env})
		s.RecentCollections = append(s.RecentCollections, c.Dir)
	}
	if len(s.LastCollections) > 0 {
		s.LastCollection = s.LastCollections[0].Dir
	}
	// Generating settings.json here means the next launch reads the new file;
	// session.json is intentionally not removed or rewritten.
	_ = settings.Save(s)
	return s, true
}

func sessionFromSettings(s settings.Settings) sessionState {
	st := sessionState{
		Version: sessionVersion,
		Active:  s.ActiveCollection,
		Zoom:    float32(s.UIScale) / 100,
	}
	for _, c := range s.LastCollections {
		st.Collections = append(st.Collections, rememberedCollection{Dir: c.Dir, Env: c.Env})
	}
	return st
}

// saveSettings persists the fields the app currently changes. Other 36 fields
// stay untouched, so a future settings page can fill them in without losing
// what is already on disk.
func (a *app) saveSettings() {
	if !a.persist {
		return
	}
	a.prefs.UIScale = int(math.Round(float64(a.zoom) * 100))
	a.prefs.Theme = themeName(a.themeSource)
	a.prefs.LastCollections = make([]settings.Collection, 0, len(a.collections))
	a.prefs.RecentCollections = append([]string(nil), a.prefs.RecentCollections...)
	seen := map[string]bool{}
	for _, r := range a.prefs.RecentCollections {
		seen[r] = true
	}
	for i, col := range a.collections {
		if col.Dir == "" {
			continue
		}
		env := a.envNames[envKey(col)]
		a.prefs.LastCollections = append(a.prefs.LastCollections, settings.Collection{Dir: col.Dir, Env: env})
		if i == a.activeCol {
			a.prefs.ActiveCollection = len(a.prefs.LastCollections) - 1
		}
		if !seen[col.Dir] {
			a.prefs.RecentCollections = append(a.prefs.RecentCollections, col.Dir)
			seen[col.Dir] = true
		}
	}
	if len(a.prefs.LastCollections) > 0 {
		a.prefs.LastCollection = a.prefs.LastCollections[0].Dir
	}
	if a.prefs.Envs == nil {
		a.prefs.Envs = map[string]string{}
	}
	for name, env := range a.envNames {
		a.prefs.Envs[name] = env
	}
	a.flushSettings()
}

// flushSettings writes settings.json.
//
// It stays synchronous. A debounce (mark dirty, write 400ms later) was tried
// and reverted: saveSettings is observable — remember() is expected to have
// written by the time it returns, and a test that reads the file right after
// asserts exactly that. Splitting memory from disk bought 8ms per call and cost
// a whole class of "when does this land" questions plus an exit-time flush that
// must not race the timer. 8ms on the main thread is a frame; it happens on a
// deliberate click, not per keystroke.
func (a *app) flushSettings() {
	if !a.persist {
		return
	}
	_ = settings.Save(a.prefs)
}

// flushSettingsNow is kept as the name callers use at shutdown; with a
// synchronous write there is nothing left pending, so it does not need to do
// anything more than make that explicit.
func (a *app) flushSettingsNow() {}

// setLanguage switches the interface language and remembers it. The frame is
// rebuilt after the event, so every label already drawn this frame is redrawn
// in the new language on the next one; nothing else has to be reloaded.
func (a *app) setLanguage(tag string) {
	setUILang(tag)
	a.prefs.Language = i18n.Current()
	a.saveSettings()
	a.setStatus(T("语言已切换"), false)
}

func themeName(s mygo.ThemeSource) string {
	switch s {
	case mygo.ThemeLight:
		return "light"
	case mygo.ThemeDark:
		return "dark"
	default:
		return "system"
	}
}
