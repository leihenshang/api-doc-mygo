package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/explorer"
)

// globalsPath is the collection-root globals file. It is a project-level
// mirror of the server's global variables: the app reads it on load and only
// writes it when a sync pull lands a new value or the user explicitly refreshes.
func globalsPath(c *collection) string {
	if c == nil || c.Dir == "" {
		return ""
	}
	return filepath.Join(c.Dir, "globals.yml")
}

// loadGlobalsFromDisk reads globals.yml (or .yaml) into the collection.
func loadGlobalsFromDisk(c *collection) ([]KV, error) {
	path := globalsPath(c)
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
		return toEnvKVs(gf.Vars), nil
	}
	return nil, nil
}

// saveGlobals writes globals.yml. Values are stored as-is: a secret value that
// came from the server is already ciphertext, and a locally typed one is the
// user's own file on disk.
func saveGlobals(c *collection, vars []KV) error {
	path := globalsPath(c)
	if path == "" {
		return errors.New(T("临时集合不能保存全局变量"))
	}
	f := &explorer.EnvFile{}
	f.Info.Name = "globals"
	f.Vars = fromEnvKVs(vars)
	if err := explorer.WriteEnv(path, f); err != nil {
		return err
	}
	c.Globals = append([]KV(nil), vars...)
	return nil
}

// upsertGlobal applies one server-pushed global variable. Global variables are
// project-independent and read-only on this side, so the only writer is a sync
// pull; the file is rewritten immediately so a crash cannot lose the value.
func upsertGlobal(c *collection, kv KV) error {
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
	return saveGlobals(c, vars)
}

// reloadGlobals re-reads globals.yml. The file can change under the app (sync
// pull in another process, a teammate's commit, an editor), and the status bar
// entry is the place a user looks when a {{global}} value seems stale.
func (a *app) reloadGlobals(col *collection) error {
	if col == nil || col.Dir == "" {
		return errors.New(T("当前集合没有目录"))
	}
	vars, err := loadGlobalsFromDisk(col)
	if err != nil {
		return err
	}
	col.Globals = vars
	return nil
}

// globalValue looks a variable up in the collection's global mirror. Globals
// rank below environment and request variables: a project-level value must be
// able to override a company-wide default.
func (a *app) globalValue(col *collection, name string) (string, bool) {
	if col == nil {
		return "", false
	}
	for _, v := range col.Globals {
		if v.Name == name && v.Enabled {
			return v.Value, true
		}
	}
	return "", false
}

// globalDisplayValue hides a secret value from the UI while keeping the real
// value available to the sender.
func globalDisplayValue(v KV) string {
	if v.Secret && strings.TrimSpace(v.Value) != "" {
		return "••••••"
	}
	return v.Value
}
