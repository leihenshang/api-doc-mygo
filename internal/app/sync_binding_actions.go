package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// setSyncBinding updates the in-memory badge and the file together, so a
// failed write leaves the UI on the old state. One collection is bound to one
// project: rebinding a different project would make two servers push the same
// UIDs, so it is refused until the user unbinds first.
func (a *app) setSyncBinding(col *collection, b syncBinding) error {
	var err error
	a.onMain(func() { err = a.setSyncBindingOnMain(col, b) })
	return err
}

// setSyncBindingOnMain is setSyncBinding on the window's thread: the binding
// is read by the sidebar and the fingerprint, and the bump writes signals.
func (a *app) setSyncBindingOnMain(col *collection, b syncBinding) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	// The sync panel, the sidebar and the rail's badge all show the binding, so
	// they are rebuilt after it changes.
	defer a.syncUIBump()
	if col.Binding.IsBound() && b.IsBound() && syncSourceID(b) != syncSourceID(col.Binding) {
		return errors.New(T("一个集合只能绑定一个项目，请先解绑再换绑"))
	}
	// A binding to a different project must not carry old deletion intents into
	// it: those uids belong to the previous server. Same project keeps them, so
	// an unbind/rebind does not lose a pending delete.
	if b.IsBound() {
		if old, err := loadSyncDeletes(col.Dir); err == nil && old.Source != "" && old.Source != syncSourceID(b) {
			_ = clearSyncDeletes(col.Dir)
		}
	}
	b = normalizeBinding(b.Flatten())
	if err := saveSyncBinding(col.Dir, b); err != nil {
		return err
	}
	// Binding writes take syncBindingMu, which guards the fingerprint and
	// sidebar reads that walk every collection's binding.
	a.syncBindingMu.Lock()
	col.Binding = b
	// A pull reloads the tree and swaps the collection pointer; keep every
	// live copy of this directory on the new binding (cursor, revs, pushed).
	for _, live := range a.collections {
		if live != nil && col.Dir != "" && live.Dir == col.Dir {
			live.Binding = b
		}
	}
	a.syncBindingMu.Unlock()
	// .sync.json 是运行时状态，既不在目录名下也不进 manifest，集合级短路看不见
	// 它。不失效的话下一次重载会拿回缓存里的旧 collection，游标退回绑定时的值，
	// 拉取会在下一次同步时重放。目录结构没变，所以要显式丢。
	dropCollectionCache(col.Dir)
	return nil
}

// deviceID returns this machine's stable sync id, creating and remembering it
// on first use. It lives in settings, not in a collection: one machine has one
// id even when it syncs several roots.
func (a *app) deviceID() string {
	a.deviceMu.Lock()
	defer a.deviceMu.Unlock()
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
