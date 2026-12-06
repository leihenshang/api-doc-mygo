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
	if col == nil {
		return errors.New(T("没有集合"))
	}
	if col.Binding.IsBound() && b.IsBound() && syncSourceID(b) != syncSourceID(col.Binding) {
		return errors.New(T("一个集合只能绑定一个项目，请先解绑再换绑"))
	}
	b = normalizeBinding(b.Flatten())
	if err := saveSyncBinding(col.Dir, b); err != nil {
		return err
	}
	col.Binding = b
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
