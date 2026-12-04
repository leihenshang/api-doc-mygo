package main

import (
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
}

type rememberedCollection struct {
	Dir string `json:"dir"`
	Env string `json:"env,omitempty"`
}

const sessionVersion = 1

// sessionFile is the JSON under the user's config directory, e.g.
// ~/.config/api-doc-mygo/session.json on Linux.
func sessionFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "api-doc-mygo", "session.json"), nil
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
	st := sessionState{Version: sessionVersion, Zoom: a.zoom, DocModes: a.docModes, DocSplits: a.docSplits}
	for i, col := range a.collections {
		if col.Dir == "" {
			continue
		}
		if i == a.activeCol {
			st.Active = len(st.Collections)
		}
		st.Collections = append(st.Collections, rememberedCollection{
			Dir: col.Dir,
			Env: a.envNames[col.Name],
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
	if i < 0 || i >= len(a.collections) || i == a.activeCol {
		return
	}
	a.saveRootUI()
	a.activeCol = i
	// Leaving a share root drops the share view; the read-only root stays in the
	// sidebar so the user can come back without fetching the link again.
	if a.share != nil && (a.share.Col == nil || a.share.Col != a.collections[i]) {
		a.share = nil
	}
	a.restoreRootUI()
	a.remember()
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
				envs[col.Name] = rc.Env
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
