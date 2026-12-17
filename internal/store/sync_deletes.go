package store

import (
	"encoding/json"
	"errors"
	"os"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/model"
)

// LoadSyncDeletes reads a root's pending-delete list. A missing file is an
// empty list. A corrupt file is an error on purpose: treating it as empty
// would silently forget deletions that were never sent.
func LoadSyncDeletes(dir string) (model.SyncDeletes, error) {
	path := model.SyncDeletesPath(dir)
	if path == "" {
		return model.SyncDeletes{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return model.SyncDeletes{}, nil
		}
		return model.SyncDeletes{}, err
	}
	var d model.SyncDeletes
	if err := json.Unmarshal(data, &d); err != nil {
		return model.SyncDeletes{}, errors.New(i18n.T("待删清单已损坏：") + err.Error())
	}
	return d, nil
}

// SaveSyncDeletes writes the pending-delete list atomically with 0600: a
// half-written file would read as corrupt and pause all later deletions.
func SaveSyncDeletes(dir string, d model.SyncDeletes) error {
	path := model.SyncDeletesPath(dir)
	if path == "" {
		return errors.New(i18n.T("集合没有目录，无法写入待删清单"))
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// ClearSyncDeletes removes the pending-delete file when rebinding to a
// different project, so old uids are not sent to the new one.
func ClearSyncDeletes(dir string) error {
	path := model.SyncDeletesPath(dir)
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
