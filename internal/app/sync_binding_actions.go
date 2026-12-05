package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// setSyncBinding updates the in-memory badge and the file together, so a
// failed write leaves the UI on the old state. A binding without an explicit
// source list inherits the directory's other sources, which is what re-binding
// the active source means: replace that one, keep the rest.
func (a *app) setSyncBinding(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	if len(b.Sources) == 0 && len(col.Binding.Sources) > 0 {
		b.Sources = col.Binding.SourceList()
	}
	b = b.WithSources(b.Sources)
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
	all := append(col.Binding.SourceList(), b)
	merged := b.WithSources(all)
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
	target, ok := col.Binding.FindSource(id)
	if !ok {
		return errors.New(T("同步源不存在"))
	}
	merged := target.WithSources(col.Binding.SourceList())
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
	for _, s := range col.Binding.SourceList() {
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
	merged := keep[0].WithSources(keep)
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
