package store

import (
	"errors"
	"os"
	"path/filepath"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
)

// GlobalsPath is the collection-root globals file. It is a project-level
// mirror of the server's global variables: the app reads it on load and only
// writes it when a sync pull lands a new value or the user explicitly refreshes.
func GlobalsPath(c *collection) string {
	if c == nil || c.Dir == "" {
		return ""
	}
	return filepath.Join(c.Dir, "globals.yml")
}

// LoadGlobalsFromDisk reads globals.yml (or .yaml) into the collection.
func LoadGlobalsFromDisk(c *collection) ([]KV, error) {
	path := GlobalsPath(c)
	if path == "" {
		return nil, nil
	}
	for _, name := range []string{"globals.yml", "globals.yaml"} {
		p := filepath.Join(c.Dir, name)
		gf, err := explorer.ReadEnv(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		return ToEnvKVs(gf.Vars), nil
	}
	return nil, nil
}

// SaveGlobals writes globals.yml. Values are stored as-is: a secret value that
// came from the server is already ciphertext, and a locally typed one is the
// user's own file on disk.
func SaveGlobals(c *collection, vars []KV) error {
	path := GlobalsPath(c)
	if path == "" {
		return errors.New(i18n.T("临时集合不能保存全局变量"))
	}
	f := &explorer.EnvFile{}
	f.Info.Name = "globals"
	f.Vars = FromEnvKVs(vars)
	if err := explorer.WriteEnv(path, f); err != nil {
		return err
	}
	c.Globals = append([]KV(nil), vars...)
	return nil
}

// UpsertGlobal applies one server-pushed global variable. Global variables are
// project-independent and read-only on this side, so the only writer is a sync
// pull; the file is rewritten immediately so a crash cannot lose the value.
func UpsertGlobal(c *collection, kv KV) error {
	if c == nil || kv.Name == "" {
		return nil
	}
	vars := append([]KV(nil), c.Globals...)
	found := false
	for i := range vars {
		if vars[i].Name == kv.Name || (kv.UID != "" && vars[i].UID == kv.UID) {
			vars[i] = kv
			found = true
			break
		}
	}
	if !found {
		vars = append(vars, kv)
	}
	return SaveGlobals(c, vars)
}
