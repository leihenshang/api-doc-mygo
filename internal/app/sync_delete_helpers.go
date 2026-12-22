package app

// 删除传播辅助：环境/变量/空分组的待删意图记录与回滚。

import (
	"strings"

	"api-doc-mygo/internal/syncing"
)

// discardPendingDeletes removes pending intents recorded for a multi-step
// deletion that then failed, so a failed local action cannot delete on the
// server later.
func (a *app) discardPendingDeletes(col *collection, uids []string) {
	for _, uid := range uids {
		_ = a.dropPendingDelete(col, uid)
	}
}

// recordEnvironmentPendingDeletes records one pending delete for every
// variable in the environment and then for the environment itself. Variables
// go first so a failure never leaves an environment delete without its
// variables; the caller rolls back via discardPendingDeletes on failure.
func (a *app) recordEnvironmentPendingDeletes(col *collection, env *environment) ([]string, error) {
	if col == nil || env == nil || env.UID == "" {
		return nil, nil
	}
	var recorded []string
	for _, v := range env.Vars {
		if strings.TrimSpace(v.Name) == "" {
			continue
		}
		uid := env.UID + ":" + v.Name
		if err := a.recordPendingDelete(col, syncing.TypeVariable, uid, v.Name); err != nil {
			a.discardPendingDeletes(col, recorded)
			return nil, err
		}
		recorded = append(recorded, uid)
	}
	if err := a.recordPendingDelete(col, syncing.TypeVarEnv, env.UID, env.Name); err != nil {
		a.discardPendingDeletes(col, recorded)
		return nil, err
	}
	recorded = append(recorded, env.UID)
	return recorded, nil
}

// deleteEnvironmentForSync is the shared environment deletion path: it records
// the pending deletes first, then removes the files, rolling the intents back
// if the local removal fails.
func (a *app) deleteEnvironmentForSync(col *collection, name string) error {
	env := col.Envs[name]
	recorded, err := a.recordEnvironmentPendingDeletes(col, env)
	if err != nil {
		return err
	}
	if err := deleteEnvironment(col, name); err != nil {
		a.discardPendingDeletes(col, recorded)
		return err
	}
	return nil
}

// recordEnvironmentVarDeletes compares the saved variable names against the
// edited environment and records pending deletes for names the user removed.
func (a *app) recordEnvironmentVarDeletes(col *collection, env *environment, oldNames map[string]bool) ([]string, error) {
	if col == nil || env == nil || env.UID == "" || len(oldNames) == 0 {
		return nil, nil
	}
	current := map[string]bool{}
	for _, v := range env.Vars {
		if name := strings.TrimSpace(v.Name); name != "" {
			current[name] = true
		}
	}
	var recorded []string
	for name := range oldNames {
		if current[name] {
			continue
		}
		uid := env.UID + ":" + name
		if err := a.recordPendingDelete(col, syncing.TypeVariable, uid, name); err != nil {
			a.discardPendingDeletes(col, recorded)
			return nil, err
		}
		recorded = append(recorded, uid)
	}
	return recorded, nil
}

// folderEmptyForDelete reports whether deleting f can propagate: only empty
// groups (no requests, docs or child folders) are deleted on the server.
func folderEmptyForDelete(f *folder) bool {
	return f != nil && len(f.Requests) == 0 && len(f.Docs) == 0 && len(f.Children) == 0
}

// deleteFolderForSync is the shared folder deletion path: empty bound folders
// record a pending group delete first; non-empty groups stay local-only.
func (a *app) deleteFolderForSync(col *collection, f *folder) (trash string, propagated bool, err error) {
	if f == nil {
		return "", false, nil
	}
	empty := folderEmptyForDelete(f)
	if empty && f.UID != "" {
		if err := a.recordPendingDelete(col, syncing.TypeGroup, f.UID, f.Name); err != nil {
			return "", false, err
		}
	}
	trash, err = deleteFolder(col, f)
	if err != nil {
		if empty && f.UID != "" {
			_ = a.dropPendingDelete(col, f.UID)
		}
		return "", false, err
	}
	return trash, empty && f.UID != "", nil
}

// deleteResponseExampleForSync removes one response example while recording the
// pending delete intent first, replacing the old "missing from pushed" guess.
func (a *app) deleteResponseExampleForSync(col *collection, r *Request, uid string) error {
	name := uid
	if ex := findResponseExample(col, r, uid); ex != nil && ex.Name != "" {
		name = ex.Name
	}
	if err := a.recordPendingDelete(col, syncing.TypeExample, uid, name); err != nil {
		return err
	}
	if err := deleteResponseExample(col, r, uid); err != nil {
		_ = a.dropPendingDelete(col, uid)
		return err
	}
	return nil
}

// removeRequestExamplesForDelete deletes the local response examples that
// belong to a request being removed; the server cascades the same examples on
// an API delete, so they must not remain orphaned locally.
func (a *app) removeRequestExamplesForDelete(col *collection, r *Request) {
	if col == nil || r == nil {
		return
	}
	for _, ex := range loadResponseExamples(col, r) {
		_ = deleteResponseExample(col, r, ex.UID)
	}
}

// deleteGlobalVariableForSync removes one mirrored global variable from
// globals.yml and records a pending server delete when it has a synced UID.
func (a *app) deleteGlobalVariableForSync(col *collection, idx int) error {
	if col == nil || idx < 0 || idx >= len(col.Globals) {
		return nil
	}
	g := col.Globals[idx]
	if g.UID != "" {
		if err := a.recordPendingDelete(col, syncing.TypeVariable, g.UID, g.Name); err != nil {
			return err
		}
	}
	vars := make([]KV, 0, len(col.Globals)-1)
	vars = append(vars, col.Globals[:idx]...)
	vars = append(vars, col.Globals[idx+1:]...)
	if err := saveGlobals(col, vars); err != nil {
		if g.UID != "" {
			_ = a.dropPendingDelete(col, g.UID)
		}
		return err
	}
	return nil
}
