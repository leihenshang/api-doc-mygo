package model

import (
	"path/filepath"
	"time"
)

// SyncDeletesFile is the per-root pending-delete record. Like .sync.json it is
// local runtime state and never syncs or exports.
const SyncDeletesFile = ".sync-deletes.json"

// PendingDelete is one locally deleted synced entity whose deletion has not
// been confirmed by the server yet. Type is one of api, doc, group,
// variable_env, variable; Name and DeletedAt are display-only and never sent.
type PendingDelete struct {
	UID       string    `json:"uid"`
	Type      string    `json:"type"`
	Name      string    `json:"name,omitempty"`
	DeletedAt time.Time `json:"deletedAt"`
}

// SyncDeletes is the root's pending-delete list. Source is the binding source
// id the entries belong to, so a rebind to another project cannot send old
// uids to the new project.
type SyncDeletes struct {
	Source  string          `json:"source,omitempty"`
	Pending []PendingDelete `json:"pending"`
}

// SyncDeletesPath is the on-disk path of the pending-delete list.
func SyncDeletesPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, SyncDeletesFile)
}
