package app

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/store"
	"api-doc-mygo/internal/syncing"
)

func collectionWithUID(t *testing.T, uid string) *collection {
	t.Helper()
	dir := t.TempDir()
	body := "opencollection: 1.0.0\ninfo:\n  name: 集合变量测试\nmeta:\n  uid: " + uid + "\n"
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func findPushedVar(t *testing.T, pushes []syncing.PushReq, uid string) *syncing.Op {
	t.Helper()
	for _, push := range pushes {
		for i := range push.Ops {
			op := push.Ops[i]
			if op.Type == syncing.TypeVariable && op.UID == uid {
				return &op
			}
		}
	}
	return nil
}

// 集合级变量 → scope=2 且 env_uid 为空；内容不变时二次同步不重复推送。
func TestSyncPushesCollectionVariables(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	c.Settings = &ScopeDefaults{Vars: []KV{{Name: "region", Value: "cn", Description: "区域", Enabled: true}}}
	if err := store.SaveCollectionScope(c.Dir, c.Settings); err != nil {
		t.Fatal(err)
	}

	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	op := findPushedVar(t, srv.pushes, "col-1:region")
	if op == nil {
		t.Fatalf("未推送集合变量, pushes=%+v", srv.pushes)
	}
	var p syncing.Payload
	if err := json.Unmarshal(op.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Scope != syncing.VarScopeProject || p.EnvUID != "" || p.Name != "region" || p.Value != "cn" || p.Description != "区域" {
		t.Fatalf("集合变量载荷异常: %+v", p)
	}
	before := len(srv.pushes)
	if rep2 := a.runSync(c, false, true); rep2.hasErrors() {
		t.Fatalf("second push errors: %v", rep2.Errors)
	}
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == syncing.TypeVariable && op.UID == "col-1:region" {
				t.Fatalf("未改动却重复推送集合变量: %+v", op)
			}
		}
	}
}

// 服务端 Web 建的集合变量（随机 UUID）拉取后写入 opencollection.yml；
// 服务端删除（无 payload）时按 UID 精确移除且不会因旧文件合并复活。
func TestSyncPullsAndDeletesCollectionVariables(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	srv.items = []syncing.Item{{
		Type: syncing.TypeVariable, UID: "web-col-var", Op: syncing.OpUpsert, ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{
			Scope: syncing.VarScopeProject, Name: "region", Value: "cn", Description: "来自 Web", Enabled: boolPtr(true),
		}),
	}}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Settings == nil || len(c.Settings.Vars) != 1 {
		t.Fatalf("集合变量未落盘: %+v", c.Settings)
	}
	v := c.Settings.Vars[0]
	if v.Name != "region" || v.Value != "cn" || v.UID != "web-col-var" || v.Description != "来自 Web" {
		t.Fatalf("集合变量字段异常: %+v", v)
	}

	srv.items = []syncing.Item{{Type: syncing.TypeVariable, UID: "web-col-var", Op: syncing.OpDelete, ItemRev: 2}}
	srv.cursor = 2
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("delete pull errors: %v", rep.Errors)
	}
	c, _ = loadCollection(c.Dir)
	if c.Settings != nil && len(c.Settings.Vars) != 0 {
		t.Fatalf("服务端删除后本地仍残留集合变量: %+v", c.Settings.Vars)
	}
	if c.Settings == nil {
		t.Fatalf("ScopeDefaults 块不应被整个清空")
	}
}

// 请求级变量走 variable 表（scope=1 + api_uid）：推送、拉取、删除；
// 删除额外通过 UID 精确匹配，不误删同名新行。
func TestSyncRequestVariablesRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	r, err := createRequest(c, "", "登录")
	if err != nil {
		t.Fatal(err)
	}
	r.UID = "req-1"
	r.Vars = []KV{{Name: "token", Value: "t0", Description: "令牌", Enabled: true}}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	op := findPushedVar(t, srv.pushes, "req-1:token")
	if op == nil {
		t.Fatalf("未推送请求变量, pushes=%+v", srv.pushes)
	}
	var p syncing.Payload
	if err := json.Unmarshal(op.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Scope != syncing.VarScopeRequest || p.APIUID != "req-1" || p.Name != "token" || p.Value != "t0" {
		t.Fatalf("请求变量载荷异常: %+v", p)
	}

	// 拉取服务端（Web 建）的同名变量：更新本地值与 UID。
	srv.items = []syncing.Item{{
		Type: syncing.TypeVariable, UID: "web-req-var", Op: syncing.OpUpsert, ItemRev: 5,
		Payload: payloadJSON(t, syncing.Payload{
			Scope: syncing.VarScopeRequest, APIUID: "req-1", Name: "token", Value: "t1", Enabled: boolPtr(true),
		}),
	}}
	srv.cursor = 5
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	c, _ = loadCollection(c.Dir)
	r = findRequestByUID(c, "req-1")
	if r == nil || len(r.Vars) != 1 || r.Vars[0].Value != "t1" || r.Vars[0].UID != "web-req-var" {
		t.Fatalf("请求变量拉取异常: %+v", r)
	}

	// 本地删掉请求变量再推送：应发 delete（UID 用服务端 UID）。
	r.Vars = nil
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("delete push errors: %v", rep.Errors)
	}
	var delOp *syncing.Op
	for _, push := range srv.pushes[before:] {
		for i := range push.Ops {
			if push.Ops[i].Type == syncing.TypeVariable && push.Ops[i].Op == syncing.OpDelete {
				delOp = &push.Ops[i]
			}
		}
	}
	if delOp == nil || delOp.UID != "web-req-var" {
		t.Fatalf("未推送请求变量删除: %+v", delOp)
	}
}

// 推送时服务端复用 Web 已建行并返回规范 UID：客户端更新本地 UID（集合/请求/分组）。
func TestSyncAdoptsServerVarUID(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, resultUID: "server-uid-1"}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	c.Settings = &ScopeDefaults{Vars: []KV{{Name: "region", Value: "cn", Enabled: true}}}
	if err := store.SaveCollectionScope(c.Dir, c.Settings); err != nil {
		t.Fatal(err)
	}
	r, err := createRequest(c, "", "登录")
	if err != nil {
		t.Fatal(err)
	}
	r.UID = "req-1"
	r.Vars = []KV{{Name: "token", Value: "t0", Enabled: true}}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	c, _ = loadCollection(c.Dir)
	if c.Settings == nil || len(c.Settings.Vars) != 1 || c.Settings.Vars[0].UID != "server-uid-1" {
		t.Fatalf("集合变量未采纳服务端 UID: %+v", c.Settings)
	}
	if rr := findRequestByUID(c, "req-1"); rr == nil || len(rr.Vars) != 1 || rr.Vars[0].UID != "server-uid-1" {
		t.Fatalf("请求变量未采纳服务端 UID: %+v", rr)
	}
}

// 分组敏感值：推送为 enc:v1: 密文；拉取后 folder.yml 存密封值，内存读出明文。
func TestSyncFolderVariableSecret(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	vault := syncing.NewVault("correct horse battery")
	sealed, err := vault.Encrypt("s3cr3t")
	if err != nil {
		t.Fatal(err)
	}
	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: syncing.TypeGroup, UID: "grp-1", Op: syncing.OpUpsert, ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "分组"})},
		{Type: syncing.TypeVariable, UID: "grp-1:apiKey", Op: syncing.OpUpsert, ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Scope: syncing.VarScopeFolder, GroupUID: "grp-1", Name: "apiKey", Value: sealed, Secret: true, Enabled: boolPtr(true),
		})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.syncPassphrase = "correct horse battery"

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f := findFolderByUID(c, "grp-1")
	if f == nil {
		t.Fatalf("group not created: %+v", c.Folders)
	}
	if f.Settings == nil || len(f.Settings.Vars) != 1 {
		t.Fatalf("分组变量未写入: %+v", f.Settings)
	}
	v := f.Settings.Vars[0]
	if v.Name != "apiKey" || v.Value != "s3cr3t" || !v.Secret {
		t.Fatalf("分组敏感变量读取异常: %+v", v)
	}
	// 磁盘上必须是密封值，不能出现明文。
	folderYML := filepath.Join(c.Dir, filepath.FromSlash(f.Path), "folder.yml")
	raw, err := os.ReadFile(folderYML)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cr3t") || !strings.Contains(string(raw), "seal:v1:") {
		t.Fatalf("folder.yml 应保存密封值: %s", raw)
	}

	// 本地修改后推送：载荷应为 enc:v1: 密文。
	f.Settings.Vars[0].Value = "changed"
	if err := saveFolderScopeForSync(c, f); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	op := findPushedVar(t, srv.pushes, "grp-1:apiKey")
	if op == nil {
		t.Fatalf("未推送分组变量")
	}
	var p syncing.Payload
	if err := json.Unmarshal(op.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if !p.Secret || !strings.HasPrefix(p.Value, "enc:v1:") || strings.Contains(p.Value, "changed") {
		t.Fatalf("分组敏感值推送应为密文: %+v", p)
	}
}

// 范围设置单次写盘：保留 mygoSettings 下未知子字段，同时清掉的已知字段不会复活。
func TestSaveFolderScopePreservesUnknownChildAndDropsCleared(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	body := "info:\n  name: 分组\n  type: folder\nmygoSettings:\n  vars:\n    - name: old\n      value: x\n      enabled: true\n  futureFlag: keep\n"
	if err := os.WriteFile(filepath.Join(dir, "folder.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveFolderScope(dir, &ScopeDefaults{Vars: []KV{{Name: "new", Value: "y", Enabled: true}}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "folder.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "futureFlag: keep") {
		t.Fatalf("未知子字段丢失: %s", text)
	}
	if strings.Contains(text, "name: old") || !strings.Contains(text, "name: new") {
		t.Fatalf("已删除变量应被清掉、新变量应写入: %s", text)
	}
}

// 分组变量与环境变量同样采纳服务端复用行回传的 UID。
func TestSyncAdoptsServerVarUIDFolderAndEnv(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, resultUID: "server-adopt-uid"}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := folderSyncCollection(t, true)
	c.UID = "col-1"
	env := &environment{Name: "dev", UID: "env-1", Secrets: map[string]string{}}
	env.Vars = []KV{{Name: "host", Value: "h", Enabled: true}}
	c.Envs["dev"] = env
	c.EnvOrder = []string{"dev"}
	if err := saveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f := findFolderByUID(c, "grp-1")
	if f == nil || f.Settings == nil || len(f.Settings.Vars) != 1 || f.Settings.Vars[0].UID != "server-adopt-uid" {
		t.Fatalf("分组变量未采纳服务端 UID: %+v", f)
	}
	env = c.Envs["dev"]
	if env == nil || len(env.Vars) != 1 || env.Vars[0].UID != "server-adopt-uid" {
		t.Fatalf("环境变量未采纳服务端 UID: %+v", env)
	}
}

// 服务端删除请求变量（带 payload / 无 payload）时，本地请求文件中的对应行被移除。
func TestSyncPullsServerDeletedRequestVariables(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	r, err := createRequest(c, "", "登录")
	if err != nil {
		t.Fatal(err)
	}
	r.UID = "req-1"
	r.Vars = []KV{{Name: "token1", Value: "a", Enabled: true}, {Name: "token2", Value: "b", Enabled: true}}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, _ = loadCollection(c.Dir)
	bindTestRoot(t, a, c, "http://127.0.0.1:1")

	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: syncing.TypeVariable, UID: "req-1:token1", Op: syncing.OpDelete, ItemRev: 1, Deleted: true,
			Payload: payloadJSON(t, syncing.Payload{Scope: syncing.VarScopeRequest, APIUID: "req-1", Name: "token1"})},
		{Type: syncing.TypeVariable, UID: "req-1:token2", Op: syncing.OpDelete, ItemRev: 2, Deleted: true},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c.Binding.ServerURL = ts.URL
	if err := a.setSyncBinding(c, c.Binding); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	rr := findRequestByUID(reloaded, "req-1")
	if rr == nil || len(rr.Vars) != 0 {
		t.Fatalf("服务端删除请求变量后本地应清空: %+v", rr)
	}
}

// 集合范围写盘同样保留 mygoSettings 下未知子字段，且清掉的已知字段不复活。
func TestSaveCollectionScopePreservesUnknownChildAndDropsCleared(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	body := "opencollection: 1.0.0\ninfo:\n  name: 集合\nmygoDefaults:\n  vars:\n    - name: old\n      value: x\n      enabled: true\n  futureFlag: keep\n"
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCollectionScope(dir, &ScopeDefaults{Vars: []KV{{Name: "new", Value: "y", Enabled: true}}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "opencollection.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "futureFlag: keep") {
		t.Fatalf("未知子字段丢失: %s", text)
	}
	if strings.Contains(text, "name: old") || !strings.Contains(text, "name: new") {
		t.Fatalf("已删除变量应被清掉、新变量应写入: %s", text)
	}
}

// 全新绑定首次只拉时，拉下来的请求变量也要进入推送基线；
// 本地删除后必须能发出 delete（不能等服务端快照把变量复活）。
func TestDeletedPulledRequestVarPropagatesWithFreshBinding(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: syncing.TypeGroup, UID: "grp-1", Op: syncing.OpUpsert, ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "分组"})},
		{Type: syncing.TypeAPI, UID: "req-1", Op: syncing.OpUpsert, ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Name: "登录", Method: "GET", URL: "/login", GroupUID: "grp-1"})},
		{Type: syncing.TypeVariable, UID: "web-req-var", Op: syncing.OpUpsert, ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Scope: syncing.VarScopeRequest, APIUID: "req-1", Name: "token", Value: "t0", Enabled: boolPtr(true),
		})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := collectionWithUID(t, "col-1")
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	c, _ = loadCollection(c.Dir)
	r := findRequestByUID(c, "req-1")
	if r == nil {
		t.Fatalf("请求未创建")
	}
	kept := make([]KV, 0, len(r.Vars))
	foundVar := false
	for _, v := range r.Vars {
		if strings.TrimSpace(v.Name) == "token" {
			if v.Value != "t0" || v.UID != "web-req-var" {
				t.Fatalf("请求变量拉取异常: %+v", v)
			}
			foundVar = true
			continue
		}
		kept = append(kept, v)
	}
	if !foundVar {
		t.Fatalf("请求变量未拉取: %+v", r.Vars)
	}
	r.Vars = kept
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	found := false
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == syncing.TypeVariable && op.Op == syncing.OpDelete && op.UID == "web-req-var" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("本地删除拉取的请求变量后未发送 delete: %+v", srv.pushes[before:])
	}
}
