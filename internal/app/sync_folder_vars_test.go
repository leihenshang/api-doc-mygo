package app

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// folderSyncCollection writes a collection with one group folder (uid grp-1)
// and optionally one folder variable in its mygoSettings block.
func folderSyncCollection(t *testing.T, withVar bool) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: 分组变量集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fdir := filepath.Join(dir, "分组")
	if err := os.MkdirAll(fdir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "info:\n  name: 分组\n  type: folder\nmeta:\n  uid: grp-1\n"
	if withVar {
		body += "mygoSettings:\n  vars:\n    - name: region\n      value: cn\n      enabled: true\n"
	}
	if err := os.WriteFile(filepath.Join(fdir, "folder.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestSyncPushesFolderVariables 推送分组变量：转成 variable 项（scope=3、group_uid、
// UID=<分组UID>:<变量名>），并在分组之后发送；第二次同步不重复推。
func TestSyncPushesFolderVariables(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := folderSyncCollection(t, true)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	var varOp *syncing.Op
	for pi, push := range srv.pushes {
		for i := range push.Ops {
			op := push.Ops[i]
			if op.Type == syncing.TypeVariable && op.UID == "grp-1:region" {
				varOp = &op
				_ = pi
			}
		}
	}
	if varOp == nil {
		t.Fatalf("没有推送分组变量，pushes=%+v", srv.pushes)
	}
	var p syncing.Payload
	if err := json.Unmarshal(varOp.Payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if p.Scope != 3 || p.GroupUID != "grp-1" || p.Name != "region" || p.Value != "cn" || p.Enabled == nil || !*p.Enabled {
		t.Fatalf("分组变量载荷异常: %+v", p)
	}
	if varOp.Op != syncing.OpUpsert {
		t.Fatalf("分组变量应 upsert，got %s", varOp.Op)
	}

	// 分组项必须先于变量项（服务端拒绝 group 不存在的变量）。
	groupIdx, varIdx := -1, -1
	for pi, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == syncing.TypeGroup && op.UID == "grp-1" && groupIdx < 0 {
				groupIdx = pi
			}
			if op.Type == syncing.TypeVariable && op.UID == "grp-1:region" && varIdx < 0 {
				varIdx = pi
			}
		}
	}
	if groupIdx < 0 || varIdx < 0 || groupIdx > varIdx {
		t.Fatalf("分组应在变量之前推送: group push=%d var push=%d", groupIdx, varIdx)
	}

	// 二次同步无新变更：不再推变量项。
	before := len(srv.pushes)
	rep2 := a.runSync(c, false, true)
	if rep2.hasErrors() {
		t.Fatalf("second push errors: %v", rep2.Errors)
	}
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == syncing.TypeVariable && op.UID == "grp-1:region" {
				t.Fatalf("未改动却重复推送了分组变量: %+v", op)
			}
		}
	}
}

// TestSyncPullsFolderVariablesAndDeletes 拉取分组变量写入 folder.yml（带 UID）；
// 服务端删除后从 folder.yml 移除。
func TestSyncPullsFolderVariablesAndDeletes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	const webUID = "7f7d6a8e-9b1c-4c1d-9d0e-000000000001"
	srv.items = []syncing.Item{
		{Type: "group", UID: "grp-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "分组"})},
		{Type: "variable", UID: "grp-1:region", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Scope: 3, GroupUID: "grp-1", Name: "region", Value: "cn", Description: "地区", Enabled: boolPtr(true),
		})},
		// Web 建的分组变量：ext_uid 是随机 UUID（不含冒号），同样以 scope=3 + group_uid 下发。
		{Type: "variable", UID: webUID, Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{
			Scope: 3, GroupUID: "grp-1", Name: "token", Value: "t", Enabled: boolPtr(true),
		})},
	}
	srv.cursor = 3

	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f := findFolder(reloaded, "分组")
	if f == nil || f.Settings == nil || len(f.Settings.Vars) != 2 {
		t.Fatalf("分组变量未拉取到 folder.yml: %+v", f)
	}
	v := f.Settings.Vars[0]
	if v.Name != "region" || v.Value != "cn" || v.UID != "grp-1:region" || v.Description != "地区" || !v.Enabled {
		t.Fatalf("分组变量字段异常: %+v", v)
	}
	if f.Settings.Vars[1].Name != "token" || f.Settings.Vars[1].UID != webUID {
		t.Fatalf("Web 建的分组变量字段异常: %+v", f.Settings.Vars[1])
	}

	// 服务端删除这两个变量：增量删除条目不携带 payload（服务端 changeItems 的
	// 真实形态，只给 UID + Op=delete），客户端必须仍能按 UID 找到并移除它们。
	srv.items = append(srv.items,
		syncing.Item{Type: "variable", UID: "grp-1:region", Op: "delete", ItemRev: 4, Deleted: true},
		syncing.Item{Type: "variable", UID: webUID, Op: "delete", ItemRev: 5, Deleted: true},
	)
	srv.cursor = 5
	rep = a.runSync(reloaded, true, false)
	if rep.hasErrors() {
		t.Fatalf("delete pull errors: %v", rep.Errors)
	}
	if rep.Deleted != 2 {
		t.Fatalf("应删除 2 个分组变量，deleted=%d skipped=%d", rep.Deleted, rep.Skipped)
	}
	reloaded, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f = findFolder(reloaded, "分组")
	if f == nil {
		t.Fatal("删除分组变量不应删掉分组")
	}
	if f.Settings != nil && len(f.Settings.Vars) != 0 {
		t.Fatalf("服务端删除后本地仍有分组变量: %+v", f.Settings.Vars)
	}
}

// TestFolderVarLocalDeleteRecorded 本地编辑/删除分组时记录待删（UID 优先用已保存的服务端 UID）；
// 删除分组时分组变量作为待删目标排在分组之前。
func TestFolderVarLocalDeleteRecorded(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := folderSyncCollection(t, true)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, "http://127.0.0.1:1")
	f := findFolder(c, "分组")
	if f == nil || f.Settings == nil || len(f.Settings.Vars) != 1 {
		t.Fatalf("fixture folders: %+v", c.Folders)
	}
	// 模拟服务端建的变量 UID（随机 UUID），且此前已推送/拉取过（有推送基线）。
	f.Settings.Vars[0].UID = "7f7d6a8e-folder-var-uid"
	c.Binding.Pushed = map[string]string{"var:grp-1:region": "seen"}
	oldVars := append([]KV(nil), f.Settings.Vars...)
	f.Settings.Vars = nil
	recorded, err := a.recordFolderVarDeletes(c, f, oldVars)
	if err != nil {
		t.Fatalf("recordFolderVarDeletes: %v", err)
	}
	if len(recorded) != 1 || recorded[0] != "7f7d6a8e-folder-var-uid" {
		t.Fatalf("recorded = %v", recorded)
	}
	if _, pending := a.pendingDeleteOf(c, "7f7d6a8e-folder-var-uid"); !pending {
		t.Fatal("没有记录分组变量的待删意图")
	}

	// 删除分组时的待删目标包含分组变量，且排在分组本身之前。
	c2 := folderSyncCollection(t, true)
	f2 := findFolder(c2, "分组")
	targets := folderDeleteTargets(c2, f2)
	varIdx, grpIdx := -1, -1
	for i, tg := range targets {
		if tg.Kind == syncing.TypeVariable && tg.UID == "grp-1:region" {
			varIdx = i
		}
		if tg.Kind == syncing.TypeGroup && tg.UID == "grp-1" {
			grpIdx = i
		}
	}
	if varIdx < 0 || grpIdx < 0 || varIdx > grpIdx {
		t.Fatalf("分组删除目标顺序/内容异常: %+v", targets)
	}
}
