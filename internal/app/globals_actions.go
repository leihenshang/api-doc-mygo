package app

import (
	"errors"
)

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
