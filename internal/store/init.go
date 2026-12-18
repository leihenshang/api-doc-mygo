package store

// Collection bootstrapping helpers: write a minimal manifest, and ensure a
// folder has a folder.yml. Used when materializing the built-in demo as a real
// on-disk collection so its contents can be edited and saved.

import (
	"os"
	"path/filepath"

	"api-doc-mygo/internal/explorer"
)

// InitCollectionDir writes a minimal opencollection.yml into dir, creating it
// if needed. An existing manifest is left untouched.
func InitCollectionDir(dir, name string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "opencollection.yml")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	mf := &explorer.Manifest{}
	mf.Info.Name = name
	return explorer.WriteManifest(path, mf, "1.0.0")
}

// EnsureFolderMeta writes a folder.yml at dir when it has none, and fills in
// a missing meta.uid on an existing one, so every folder can be synced as a
// group with a stable identity.
func EnsureFolderMeta(dir, name string, seq int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "folder.yml")
	if _, err := os.Stat(path); err == nil {
		ff, err := explorer.ReadFolder(path)
		if err != nil {
			return nil
		}
		if ff.Meta.UID != "" {
			return nil
		}
		ff.Meta.UID = NewPackageUID("folder")
		return explorer.WriteFolder(path, ff)
	}
	ff := &explorer.FolderFile{}
	ff.Info.Name = name
	ff.Info.Type = "folder"
	ff.Info.Seq = seq
	ff.Meta.UID = NewPackageUID("folder")
	return explorer.WriteFolder(path, ff)
}
