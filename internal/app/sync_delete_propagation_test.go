package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

func newEnvForTest(name, uid string, vars ...KV) *environment {
	return &environment{Name: name, UID: uid, Vars: vars, Secrets: map[string]string{}}
}

func deleteOpsInPushes(pushes []syncing.PushReq) []syncing.Op {
	var out []syncing.Op
	for _, p := range pushes {
		for _, op := range p.Ops {
			if op.Op == syncing.OpDelete {
				out = append(out, op)
			}
		}
	}
	return out
}

func hasDeleteOp(ops []syncing.Op, typ, uid string) bool {
	for _, op := range ops {
		if op.Type == typ && op.UID == uid {
			return true
		}
	}
	return false
}

// Deleting an environment records pending deletes for its variables first and
// the environment itself; pushing sends all of them and clears bookkeeping.
func TestEnvironmentDeletePropagatesVariablesAndEnv(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	dev := newEnvForTest("dev", "env-1",
		KV{Name: "host", Value: "x", Enabled: true},
		KV{Name: "token", Value: "s", Enabled: true, Secret: true},
	)
	prod := newEnvForTest("prod", "env-2")
	c.Envs = map[string]*environment{"dev": dev, "prod": prod}
	c.EnvOrder = []string{"dev", "prod"}
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	if err := saveEnvironment(c, prod); err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	b := c.Binding
	b.Revs = map[string]int64{"env-1": 5, "env-1:host": 6, "env-1:token": 7}
	b.Pushed = map[string]string{
		"env:env-1": "h1", "var:env-1:host": "h2", "var:env-1:token": "h3",
		"env:env-2": "h4",
	}
	if err := a.setSyncBinding(c, b); err != nil {
		t.Fatal(err)
	}
	a.envDelete(c, "dev")
	list, err := loadSyncDeletes(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Pending) != 3 {
		t.Fatalf("pending after env delete = %+v, want 2 variables + env", list.Pending)
	}

	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push after env delete: %v", rep.Errors)
	}
	ops := deleteOpsInPushes(srv.pushes)
	if !hasDeleteOp(ops, syncing.TypeVarEnv, "env-1") ||
		!hasDeleteOp(ops, syncing.TypeVariable, "env-1:host") ||
		!hasDeleteOp(ops, syncing.TypeVariable, "env-1:token") {
		t.Errorf("delete ops missing env or variables: %+v", ops)
	}
	if left, _ := loadSyncDeletes(c.Dir); len(left.Pending) != 0 {
		t.Errorf("pending not cleared: %+v", left.Pending)
	}
	for _, key := range []string{"env:env-1", "var:env-1:host", "var:env-1:token"} {
		if _, ok := c.Binding.Pushed[key]; ok {
			t.Errorf("pushed key %s not cleared", key)
		}
	}
	for _, uid := range []string{"env-1", "env-1:host", "env-1:token"} {
		if _, ok := c.Binding.Revs[uid]; ok {
			t.Errorf("rev %s not cleared", uid)
		}
	}
}

// Saving an environment after removing a variable records just that variable
// as a pending delete, without propagating the whole environment.
func TestEnvironmentSaveRecordsRemovedVariable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ts := httptest.NewServer((&syncServer{t: t}).handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	dev := newEnvForTest("dev", "env-1", KV{Name: "host", Value: "x", Enabled: true}, KV{Name: "keep", Value: "y", Enabled: true})
	c.Envs = map[string]*environment{"dev": dev}
	c.EnvOrder = []string{"dev"}
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.envNames = map[string]string{envKey(c): "dev"}

	dev.Vars = []KV{{Name: "keep", Value: "y", Enabled: true}}
	a.envSave(c)

	list, err := loadSyncDeletes(c.Dir)
	if err != nil || len(list.Pending) != 1 {
		t.Fatalf("pending = %+v / %v, want only removed variable", list, err)
	}
	if list.Pending[0].Type != syncing.TypeVariable || list.Pending[0].UID != "env-1:host" {
		t.Errorf("pending entry = %+v", list.Pending[0])
	}
}

// Only empty groups propagate deletion; non-empty ones are removed locally
// with a visible note and never queued for the server.
func TestGroupDeleteOnlyPropagatesWhenEmpty(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	write := func(rel, body string) {
		p := filepath.Join(c.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("空组/folder.yml", "info:\n  name: 空组\n  type: folder\nmeta:\n  uid: group-empty\n")
	write("满组/folder.yml", "info:\n  name: 满组\n  type: folder\nmeta:\n  uid: group-full\n")
	write("满组/r.yml", "info:\n  name: r\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: 'http://x'\n")
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, loaded)
	bindTestRoot(t, a, loaded, "https://sync.example.com")

	for _, f := range loaded.Folders {
		trash, propagated, err := a.deleteFolderForSync(loaded, f, false)
		if err != nil {
			t.Fatalf("delete %s: %v", f.Name, err)
		}
		if trash == "" {
			t.Errorf("delete %s returned empty trash", f.Name)
		}
		want := folderEmptyForDelete(f)
		if propagated != want {
			t.Errorf("folder %s propagated=%v want %v", f.Name, propagated, want)
		}
	}
	list, _ := loadSyncDeletes(loaded.Dir)
	if len(list.Pending) != 1 || list.Pending[0].Type != syncing.TypeGroup || list.Pending[0].UID != "group-empty" {
		t.Errorf("pending groups = %+v, want only empty group", list.Pending)
	}
}

// Pulling deletes removes local environments, their variables, globals and
// empty folders; a non-empty folder deletion keeps local content with a note.
func TestPullAppliesEnvVariableGlobalAndGroupDeletes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	dev := newEnvForTest("dev", "env-1", KV{Name: "host", Value: "x", Enabled: true})
	prod := newEnvForTest("prod", "env-2")
	c.Envs = map[string]*environment{"dev": dev, "prod": prod}
	c.EnvOrder = []string{"dev", "prod"}
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	if err := saveEnvironment(c, prod); err != nil {
		t.Fatal(err)
	}
	c.Globals = []KV{{UID: "global-1", Name: "GLOBAL_HOST", Value: "g", Enabled: true}}
	if err := saveGlobals(c, c.Globals); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		p := filepath.Join(c.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("空组/folder.yml", "info:\n  name: 空组\n  type: folder\nmeta:\n  uid: group-empty\n")
	write("满组/folder.yml", "info:\n  name: 满组\n  type: folder\nmeta:\n  uid: group-full\n")
	write("满组/r.yml", "info:\n  name: r\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: 'http://x'\n")
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, loaded)
	bindTestRoot(t, a, loaded, ts.URL)
	b := loaded.Binding
	b.Pushed = map[string]string{"global:global-1": "GLOBAL_HOST", "env:env-1": "h", "var:env-1:host": "h2"}
	if err := a.setSyncBinding(loaded, b); err != nil {
		t.Fatal(err)
	}

	srv.items = []syncing.Item{
		{Type: "variable_env", UID: "env-1", Op: "delete", ItemRev: 1},
		{Type: "variable", UID: "env-1:host", Op: "delete", ItemRev: 2},
		{Type: "variable", UID: "global-1", Op: "delete", ItemRev: 3, Deleted: true,
			Payload: payloadJSON(t, syncing.Payload{Name: "GLOBAL_HOST", Scope: 3, Deleted: true})},
		{Type: "group", UID: "group-empty", Op: "delete", ItemRev: 4},
		{Type: "group", UID: "group-full", Op: "delete", ItemRev: 5},
	}
	srv.cursor = 5

	rep := a.runSync(loaded, true, false)
	live := a.collections[0]
	if live.Envs["dev"] != nil {
		t.Error("env-1 was not deleted on pull")
	}
	if live.Envs["prod"] == nil {
		t.Error("unrelated env was deleted")
	}
	if len(live.Globals) != 0 {
		t.Errorf("global tombstone not applied: %+v", live.Globals)
	}
	if findFolderByUID(live, "group-empty") != nil {
		t.Error("empty folder was not deleted on pull")
	}
	if findFolderByUID(live, "group-full") == nil {
		t.Error("non-empty folder must be kept")
	}
	if !strings.Contains(strings.Join(rep.Errors, "\n"), "本地仍非空") {
		t.Errorf("non-empty folder pull delete should explain keeping data: %v", rep.Errors)
	}
	for _, key := range []string{"global:global-1", "env:env-1", "var:env-1:host"} {
		if _, ok := live.Binding.Pushed[key]; ok {
			t.Errorf("pushed key %s not cleared on pull delete", key)
		}
	}
}

// Removing a mirrored global from globals.yml becomes a pending delete and is
// pushed to the server with the last seen revision.
func TestMissingGlobalRecordsAndPushesDelete(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	c := syncTestCollection(t)
	c.Globals = []KV{{UID: "global-1", Name: "GLOBAL_HOST", Value: "g", Enabled: true}}
	if err := saveGlobals(c, c.Globals); err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	b := c.Binding
	b.Pushed = map[string]string{"global:global-1": "GLOBAL_HOST"}
	b.Revs = map[string]int64{"global-1": 4}
	if err := a.setSyncBinding(c, b); err != nil {
		t.Fatal(err)
	}
	// The user removes it from globals.yml.
	if err := saveGlobals(c, nil); err != nil {
		t.Fatal(err)
	}
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push global delete: %v", rep.Errors)
	}
	ops := deleteOpsInPushes(srv.pushes)
	if !hasDeleteOp(ops, syncing.TypeVariable, "global-1") {
		t.Fatalf("global delete op missing: %+v", ops)
	}
	for _, op := range ops {
		if op.Type == syncing.TypeVariable && op.UID == "global-1" && op.BaseRev != 4 {
			t.Errorf("global delete BaseRev = %d, want 4", op.BaseRev)
		}
	}
	if left, _ := loadSyncDeletes(c.Dir); len(left.Pending) != 0 {
		t.Errorf("pending not cleared: %+v", left.Pending)
	}
	if _, ok := c.Binding.Pushed["global:global-1"]; ok {
		t.Error("global pushed marker not cleared")
	}
	if _, ok := c.Binding.Revs["global-1"]; ok {
		t.Error("global rev not cleared")
	}
}
