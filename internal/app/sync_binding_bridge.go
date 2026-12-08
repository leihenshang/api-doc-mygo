package app

import (
	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/store"
	"api-doc-mygo/internal/syncing"
)

type syncBinding = model.SyncBinding

const (
	syncBindingFile = model.SyncBindingFile
	syncModeAuto    = model.SyncModeAuto
	syncModeManual  = model.SyncModeManual
	syncModeMirror  = model.SyncModeMirror
)

var (
	syncModeLabels   = model.SyncModeLabels
	syncModeFromName = model.SyncModeFromName
	syncModeName     = model.SyncModeName
	syncBindingPath  = model.SyncBindingPath
	syncSourceID     = model.SyncSourceID
	shortSourceID    = model.ShortSourceID
	normalizeBinding = model.NormalizeBinding
	loadSyncBinding  = store.LoadSyncBinding
	saveSyncBinding  = model.SaveSyncBinding
	clearSyncBinding = model.ClearSyncBinding
	syncBadge        = model.SyncBadge
)

// tokenLocked reports whether a bound root's token cannot be decrypted here:
// the binding was copied from another machine and its local key is missing. The
// judgement lives in syncing, beside the envelope it knows about.
func tokenLocked(b syncBinding) bool {
	return b.IsBound() && syncing.TokenLocked(b.TokenEnc)
}
