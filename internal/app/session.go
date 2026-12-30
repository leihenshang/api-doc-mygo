package app

import (
	"api-doc-mygo/internal/channel"
	"encoding/json"
	"os"
	"path/filepath"
)

// sessionState is what the app remembers between launches: the collections
// that were open (in order), their selected environments, and the active one.
// Only collections loaded from disk are remembered; the built-in demo has no
// directory and is used only when nothing else is left.
type sessionState struct {
	Version     int                    `json:"version"`
	Collections []rememberedCollection `json:"collections"`
	Active      int                    `json:"active"`
	Zoom        float32                `json:"zoom,omitempty"`
	DocModes    map[string]int         `json:"docModes,omitempty"`
	DocSplits   map[string]float32     `json:"docSplits,omitempty"`
	// DocModeV2 marks DocModes as the numbering that starts at 源码: 0 source,
	// 1 preview, 2 split. Files written while the rich-text view existed hold
	// 0 rich, 1 source, 2 preview, 3 split, and are remapped on load.
	DocModeV2 bool `json:"docModeV2,omitempty"`
}

// docModeV2 maps the old view numbers onto the current ones: the rich view is
// gone, so its slot goes to 源码 — the editing view that replaced it.
func docModeV2(m map[string]int) map[string]int {
	if m == nil {
		return nil
	}
	out := make(map[string]int, len(m))
	for id, old := range m {
		switch old {
		case 0, 1:
			out[id] = modeSource
		case 2:
			out[id] = modePreview
		case 3:
			out[id] = modeSplit
		}
	}
	return out
}

type rememberedCollection struct {
	Dir string `json:"dir"`
	Env string `json:"env,omitempty"`
}

const sessionVersion = 1

// sessionFile is the JSON under the user's config directory, e.g.
// ~/.config/api-doc-mygo/session.json on Linux.
func sessionFile() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), "session.json"), nil
}

func loadSession() (sessionState, bool) {
	path, err := sessionFile()
	if err != nil {
		return sessionState{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return sessionState{}, false
	}
	var st sessionState
	if err := json.Unmarshal(b, &st); err != nil || st.Version != sessionVersion {
		return sessionState{}, false
	}
	if !st.DocModeV2 {
		st.DocModes = docModeV2(st.DocModes)
		st.DocModeV2 = true
	}
	return st, true
}

func saveSession(st sessionState) error {
	path, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// remember writes the current collections, environments and active root.
// It does nothing in tests (persist is set by main) and when only the demo
// collection is open, so a temporarily missing directory never erases the
// remembered list.
func (a *app) remember() {
	if !a.persist {
		return
	}
	// While the settings dialog holds unsaved edits, a remember triggered by a
	// control (zoom, theme) must not land on disk: closing without saving would
	// roll the screen back but the file would keep the abandoned value.
	if a.settingsSnapshot != nil {
		return
	}
	st := sessionState{Version: sessionVersion, Zoom: a.zoom, DocModes: a.docModes, DocSplits: a.docSplits, DocModeV2: true}
	for i, col := range a.collections {
		if col.Dir == "" {
			continue
		}
		if i == a.activeCol {
			st.Active = len(st.Collections)
		}
		st.Collections = append(st.Collections, rememberedCollection{
			Dir: col.Dir,
			Env: a.envNames[envKey(col)],
		})
	}
	// An empty list is written too: closing the last disk collection must
	// leave the next launch on the demo, not reopen what was closed. Startup
	// only calls remember when it actually had roots, so a temporarily
	// missing directory does not erase the list.
	_ = saveSession(st)
	a.saveSettings()
}

// setActiveCollection switches the root shown by the top bar and remembers it.
func (a *app) setActiveCollection(i int) {
	defer a.uiBump()
	if i < 0 || i >= len(a.collections) || i == a.activeCol {
		return
	}
	a.saveRootUI()
	a.activeCol = i
	// A selection belongs to the rows it was made on. Keeping it across a root
	// switch left another root's entries selected, and "delete selection" then
	// acted on objects the user could no longer see.
	a.selectedIDs = map[string]bool{}
	// Runner results belong to the rows they ran against. Switching roots left
	// the previous collection's records in runnerRecords: they were not shown
	// (reloadLookup had no match) but nothing freed them either.
	a.runnerRecords.Update(func(l *[]runnerRecord) { *l = nil })
	// Leaving a share root drops the share view; the read-only root stays in the
	// sidebar so the user can come back without fetching the link again.
	if a.share != nil && (a.share.Col == nil || a.share.Col != a.collections[i]) {
		a.share = nil
	}
	a.restoreRootUI()
	a.remember()
	a.bumpTopbar()
	// Follow the newly active root: watching every root at once multiplies
	// inotify watches for collections the user is not looking at.
	if col := a.currentCollection(); col != nil {
		a.startFileWatch(col)
	}
}

// collectionsFromSession loads the remembered collections, skipping
// directories that no longer load. It returns the collections, their
// environments and the active index among the loaded ones.
func collectionsFromSession(st sessionState) ([]*collection, map[string]string, int) {
	var collections []*collection
	envs := map[string]string{}
	active := 0
	for i, rc := range st.Collections {
		if rc.Dir == "" {
			continue
		}
		col, err := loadCollection(rc.Dir)
		if err != nil {
			continue
		}
		if rc.Env != "" {
			if _, ok := col.Envs[rc.Env]; ok {
				envs[envKey(col)] = rc.Env
			}
		}
		if i == st.Active {
			active = len(collections)
		}
		collections = append(collections, col)
	}
	if len(collections) == 0 {
		return nil, nil, 0
	}
	if active >= len(collections) {
		active = 0
	}
	return collections, envs, active
}

// restoreSession reads the session and loads its collections. It returns the
// collections, environments, active index and the remembered zoom (0 when
// the file has none).
func restoreSession() ([]*collection, map[string]string, int, float32) {
	st, ok := loadSession()
	if !ok {
		return nil, nil, 0, 0
	}
	collections, envs, active := collectionsFromSession(st)
	return collections, envs, active, st.Zoom
}

// envKey is the key for the per-collection environment selection. It used to
// be the collection's display name, which two different directories can share;
// they then shared one selection, and switching to the second resolved against
// an environment it did not have. Dir is what identifies a root everywhere else
// (treeOpen, rootUI), and it survives a reload.
func envKey(col *collection) string {
	if col == nil {
		return ""
	}
	if col.Dir == "" {
		return "col:" + col.Name
	}
	return "col:" + col.Dir
}

// currentEnv is the environment the active collection resolves {{vars}}
// against. An empty or unknown selection falls back to the first environment:
// returning nil made every variable resolve as missing, which reads as "the
// environment has nothing" rather than "nothing was picked". MCP's send path
// indexes Envs directly and never had that fallback.
func (a *app) currentEnv() *environment {
	return a.envForCollection(a.currentCollection())
}

// envForCollection is currentEnv for a named collection: MCP can address a
// root other than the active one, and the fallback must still apply there.
func (a *app) envForCollection(c *collection) *environment {
	if c == nil {
		return nil
	}
	key := a.envNames[envKey(c)]
	if env := c.Envs[key]; env != nil {
		return env
	}
	for _, name := range c.EnvOrder {
		if env := c.Envs[name]; env != nil {
			return env
		}
	}
	return nil
}
