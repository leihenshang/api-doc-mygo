package app

import "api-doc-mygo/internal/model"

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
	loadSyncBinding  = model.LoadSyncBinding
	saveSyncBinding  = model.SaveSyncBinding
	clearSyncBinding = model.ClearSyncBinding
	tokenLocked      = model.TokenLocked
	syncBadge        = model.SyncBadge
)
