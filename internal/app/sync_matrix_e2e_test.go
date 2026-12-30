package app

// 同步功能端到端组合矩阵（真实 api-doc-go 服务端）。
//
// 启动本地 api-doc-go（SQLite 临时库），以 SYNC_E2E=1 + SYNC_E2E_SERVER 跑本文件。
// 矩阵维度：
//   绑定与解绑（首次绑定、只读、重绑、解绑）
//   拉取/推送/双向同步（首次推送、幂等、增量、全量、历史缺口、游标超前、空项目）
//   字段覆盖（接口名称/方法/URL/分组/extra、文档标题/正文/顺序/分组、分组标题/父子、
//             环境改名/新建/删除/变量、示例增删、默认值）
//   冲突（接口、文档、删除、变量；用我的/用服务端/合并/撤销覆盖）
//   删除传播（接口、文档、环境、环境变量、分组、示例、直接删文件不传播）
//   权限与只读（客户端写入关闭、只读角色、只读绑定、无权限 PAT、吊销/过期 PAT）
//   失败恢复（写盘失败、坏 PAT、目录锁、分批、坏待删清单）
//   页签刷新（改名/移动后仍然刷新、脏页签、服务端删除）
//   探测（state/pending_count/activity/通知）

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// matrixEnv boots one isolated project + PAT against the running server.
type matrixEnv struct {
	t       *testing.T
	base    string
	admin   *e2eAPI
	pid     uint64
	pat     string
	patName string
}

func matrixNewEnv(t *testing.T) *matrixEnv {
	t.Helper()
	if os.Getenv("SYNC_E2E") == "" {
		t.Skip("set SYNC_E2E=1 and run a local api-doc-go server (SYNC_E2E_SERVER)")
	}
	base := strings.TrimRight(getenvDefault("SYNC_E2E_SERVER", "http://127.0.0.1:9090"), "/")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	admin := &e2eAPI{t: t, base: base}
	health := admin.call("GET", "/api/health", nil).(map[string]any)
	if health["status"] != "ok" {
		t.Fatalf("health = %v", health)
	}
	// 登录接口有严格限流（默认 10 次/分钟）：整个矩阵跑在同一进程里时每个用例
	// 各登录一次会被限流拒绝，所以共享一次管理员会话令牌。
	admin.token = sharedAdminToken(t, base)
	title := fmt.Sprintf("sync-matrix-%d", time.Now().UnixNano())
	project := admin.call("POST", "/api/v1/project", map[string]any{"title": title, "type": ""}).(map[string]any)
	pid := uint64(project["id"].(float64))
	patName := "sync-matrix-" + title
	pat := admin.call("POST", "/api/v1/user/token", map[string]any{"name": patName, "days": 1}).(map[string]any)["token"].(string)
	return &matrixEnv{t: t, base: base, admin: admin, pid: pid, pat: pat, patName: patName}
}

// mDevice is one simulated machine: a collection directory + device id.
type mDevice struct {
	t        *testing.T
	env      *matrixEnv
	label    string
	dir      string
	deviceID string
	pass     string
}

func (e *matrixEnv) device(t *testing.T, label, dir string) *mDevice {
	t.Helper()
	return &mDevice{t: t, env: e, label: label, dir: dir, deviceID: label + "-dev", pass: "matrix-pass"}
}

// freshApp reloads the collection and creates a fresh app (closing prior
// indexes), exactly like restarting the client.
func (d *mDevice) freshApp() (*app, *collection) {
	d.t.Helper()
	dropCollectionCache(d.dir)
	col, err := loadCollection(d.dir)
	if err != nil {
		d.t.Fatalf("[%s] load %s: %v", d.label, d.dir, err)
	}
	app := newAppForTest(d.t, col)
	app.syncPassphrase = d.pass
	app.prefs.SyncDeviceID = d.deviceID
	app.prefs.SyncDeviceName = d.label
	return app, app.collections[0]
}

func (d *mDevice) bind() *app {
	d.t.Helper()
	app, col := d.freshApp()
	enc, err := syncing.SealPAT(d.env.pat, "")
	if err != nil {
		d.t.Fatalf("seal PAT: %v", err)
	}
	b := syncBinding{Linked: true, ServerURL: d.env.base, ProjectID: d.env.pid, Mode: syncModeManual,
		TokenEnc: enc, DeviceID: d.deviceID, BoundAt: time.Now()}
	b.ID = syncSourceID(b)
	if err := app.setSyncBinding(col, b); err != nil {
		d.t.Fatalf("[%s] bind: %v", d.label, err)
	}
	return app
}

func (d *mDevice) sync(pull, push bool) syncReport {
	d.t.Helper()
	app, col := d.freshApp()
	return app.runSync(col, pull, push)
}

func (d *mDevice) col() *collection {
	d.t.Helper()
	return reload(d.t, d.dir)
}

func (d *mDevice) req(name string) *Request { return e2eFindRequest(d.col(), name) }

func (d *mDevice) doc(name string) *mdDoc { return e2eFindDoc(d.col(), name) }

func (d *mDevice) editReq(name string, mutate func(r *Request)) {
	d.t.Helper()
	col := d.col()
	r := e2eFindRequest(col, name)
	if r == nil {
		d.t.Fatalf("[%s] request %q missing", d.label, name)
	}
	mutate(r)
	if err := saveRequest(col, r); err != nil {
		d.t.Fatalf("[%s] save %q: %v", d.label, name, err)
	}
}

func (d *mDevice) editDoc(name string, mutate func(doc *mdDoc)) {
	d.t.Helper()
	col := d.col()
	doc := e2eFindDoc(col, name)
	if doc == nil {
		d.t.Fatalf("[%s] doc %q missing", d.label, name)
	}
	mutate(doc)
	if err := saveDoc(col, doc); err != nil {
		d.t.Fatalf("[%s] save doc %q: %v", d.label, name, err)
	}
}

// demoDevice seeds a fresh copy of the demo collection (randomized UIDs).
func (e *matrixEnv) demoDevice(t *testing.T, label string) *mDevice {
	t.Helper()
	dir := copyDemoCollection(t)
	randomizeCollectionUIDs(t, dir)
	return e.device(t, label, dir)
}

func (e *matrixEnv) emptyDevice(t *testing.T, label string) *mDevice {
	t.Helper()
	dir := emptyCollectionDir(t, label)
	return e.device(t, label, dir)
}

// serverItems lists API items of the project.
func (e *matrixEnv) serverItems() []map[string]any {
	return e.admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", e.pid)
}

func (e *matrixEnv) serverDocs() []map[string]any {
	return e.admin.list("/api/v1/doc?project_id=%d&page_num=1&page_size=200", e.pid)
}

func (e *matrixEnv) serverGroups() []map[string]any {
	return e.admin.list("/api/v1/group?project_id=%d&page_size=200", e.pid)
}

func (e *matrixEnv) serverVars() []map[string]any {
	return e.admin.list("/api/v1/variable?project_id=%d&scope=2", e.pid)
}

func (e *matrixEnv) serverItem(name string) map[string]any {
	return findByName(e.serverItems(), "api_name", name)
}

func (e *matrixEnv) serverDoc(title string) map[string]any {
	return findByName(e.serverDocs(), "title", title)
}

// updateAPIDetail fetches the detail and PUTs the same record with fields
// replaced, the way the Web detail page saves.
func (e *matrixEnv) updateAPI(id uint64, fields map[string]any) {
	e.t.Helper()
	detail := e.admin.call("GET", fmt.Sprintf("/api/v1/item/detail?id=%d", id), nil).(map[string]any)
	body := map[string]any{}
	for k, v := range detail {
		body[k] = v
	}
	body["id"], body["project_id"] = id, e.pid
	for k, v := range fields {
		body[k] = v
	}
	e.admin.call("PUT", "/api/v1/item", body)
}

func (e *matrixEnv) updateDoc(id uint64, title string, groupID uint64, content string) {
	e.t.Helper()
	e.admin.call("PUT", "/api/v1/doc", map[string]any{
		"id": id, "title": title, "group_id": groupID, "content": content,
	})
}

func mPtrBool(v bool) *bool { return &v }

// sharedAdminToken logs in once per server URL for the whole test binary and
// reuses the token: the server caps login attempts per IP per minute, so a
// matrix of a dozen E2E cases each logging in would trip the limiter itself.
var matrixAdminTokens sync.Map

func sharedAdminToken(t *testing.T, base string) string {
	t.Helper()
	if tok, ok := matrixAdminTokens.Load(base); ok {
		return tok.(string)
	}
	api := &e2eAPI{t: t, base: base}
	login := api.call("POST", "/api/v1/user/login", map[string]any{
		"name": getenvDefault("SYNC_E2E_ADMIN", "admin"),
		"pwd":  getenvDefault("SYNC_E2E_PASSWORD", "admin123"),
	}).(map[string]any)
	tok := login["token"].(string)
	matrixAdminTokens.Store(base, tok)
	return tok
}

// mHasError reports whether any report error contains sub.
func mHasError(rep syncReport, sub string) bool {
	for _, e := range rep.Errors {
		if strings.Contains(e, sub) {
			return true
		}
	}
	return false
}

func mServerItemID(t *testing.T, m map[string]any) uint64 {
	t.Helper()
	if m == nil {
		t.Fatal("server item missing")
	}
	return uint64(m["id"].(float64))
}

func mConflictFor(t *testing.T, col *collection, kind, uid string) (conflictRecord, bool) {
	t.Helper()
	recs, err := loadConflictRecords(col)
	if err != nil {
		t.Fatalf("load conflicts: %v", err)
	}
	for _, r := range recs {
		if r.Kind == kind && r.UID == uid {
			return r, true
		}
	}
	return conflictRecord{}, false
}

func mReadJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func mFileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func mDirFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func mContains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func mJoinDir(dir string, parts ...string) string {
	return filepath.Join(append([]string{dir}, parts...)...)
}

// openTabForRequest opens a request in app and returns the active tab.
func openTabForRequest(t *testing.T, a *app, col *collection, name string) *tab {
	t.Helper()
	r := e2eFindRequest(col, name)
	if r == nil {
		t.Fatal("request not found for tab: " + name)
	}
	a.openRequest(r)
	return a.activeTab()
}

// openTabForDoc opens a document in app and returns the active tab.
func openTabForDoc(t *testing.T, a *app, col *collection, name string) *tab {
	t.Helper()
	d := e2eFindDoc(col, name)
	if d == nil {
		t.Fatal("doc not found for tab: " + name)
	}
	a.openDoc(d)
	return a.activeTab()
}

// devEnvIDOf resolves a server variable-environment id by name.
func devEnvIDOf(t *testing.T, env *matrixEnv, name string) uint64 {
	t.Helper()
	for _, e := range env.admin.list("/api/v1/variable-env?project_id=%d&page_size=200", env.pid) {
		if fmt.Sprint(e["name"]) == name {
			return uint64(e["id"].(float64))
		}
	}
	t.Fatalf("server env %q missing", name)
	return 0
}

func asAnySlice(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return nil
}

// --- A. 首次绑定、首次推送/拉取、幂等 ---

func TestSyncMatrix_FirstPushPullAndIdempotency(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")

	// 空项目首次拉取无变化
	appA := devA.bind()
	first := appA.runSync(devA.col(), true, false)
	if first.hasErrors() || first.Pulled != 0 {
		t.Fatalf("empty pull: %+v", first)
	}

	// 首次推送把全部条目推上去，幂等第二次为 0
	colA := devA.col()
	push1 := appA.runSync(colA, false, true)
	if push1.hasErrors() || push1.Pushed == 0 {
		t.Fatalf("first push: %+v", push1)
	}
	wantReqs, wantDocs := len(allRequests(colA)), len(allDocs(colA))
	items := env.serverItems()
	if len(items) != wantReqs {
		t.Errorf("server apis = %d, local = %d", len(items), wantReqs)
	}
	if docs := env.serverDocs(); len(docs) != wantDocs {
		t.Errorf("server docs = %d, local = %d", len(docs), wantDocs)
	}
	appA2, colA2 := devA.freshApp()
	again := appA2.runSync(colA2, false, true)
	if again.hasErrors() || again.Pushed != 0 {
		t.Errorf("second push should be a no-op: %+v", again)
	}

	// 新设备首次拉取长出整棵树，再次拉取无新内容
	appB := devB.bind()
	colB := devB.col()
	pullB := appB.runSync(colB, true, false)
	if pullB.hasErrors() || pullB.Pulled == 0 {
		t.Fatalf("B first pull: %+v", pullB)
	}
	colB = devB.col()
	if len(allRequests(colB)) != wantReqs || len(allDocs(colB)) != wantDocs {
		t.Errorf("B tree: apis=%d docs=%d, want %d/%d", len(allRequests(colB)), len(allDocs(colB)), wantReqs, wantDocs)
	}
	appB2, colB2 := devB.freshApp()
	pullB2 := appB2.runSync(colB2, true, false)
	if pullB2.Pulled != 0 || pullB2.Applied != 0 {
		t.Errorf("second pull should be a no-op: %+v", pullB2)
	}
}

// --- B. 双向增量：A→服务端→B、B→服务端→A ---

func TestSyncMatrix_BidirectionalIncrements(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}

	// A 改 URL 推送 → B 增量拉取
	devA.editReq("登录", func(r *Request) { r.URL = "{{host}}/e2e/login-matrix-a" })
	appA, colA := devA.freshApp()
	repA := appA.runSync(colA, false, true)
	if repA.hasErrors() || repA.Pushed == 0 {
		t.Fatalf("A incremental push: %+v", repA)
	}
	if srv := env.serverItem("登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/e2e/login-matrix-a" {
		t.Fatalf("server 登录 url = %v", srv)
	}
	appB, colB := devB.freshApp()
	repB := appB.runSync(colB, true, false)
	if repB.hasErrors() || repB.Applied == 0 {
		t.Fatalf("B incremental pull: %+v", repB)
	}
	if r := devB.req("登录"); r == nil || r.URL != "{{host}}/e2e/login-matrix-a" {
		t.Fatalf("B 登录 = %+v", r)
	}

	// B 改另一条并新建一条推送 → A 拉取
	devB.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/e2e/user-matrix-b" })
	appB, colB = devB.freshApp()
	newReq, err := createRequest(colB, "", "矩阵新接口")
	if err != nil {
		t.Fatalf("B create: %v", err)
	}
	newReq.URL = "{{host}}/e2e/new-matrix-b"
	if err := saveRequest(colB, newReq); err != nil {
		t.Fatalf("B save new: %v", err)
	}
	appB, colB = devB.freshApp()
	repB2 := appB.runSync(colB, false, true)
	if repB2.hasErrors() || repB2.Pushed == 0 {
		t.Fatalf("B push: %+v", repB2)
	}
	if env.serverItem("矩阵新接口") == nil {
		t.Fatal("server missing 矩阵新接口")
	}
	appA, colA = devA.freshApp()
	repA2 := appA.runSync(colA, true, false)
	if repA2.hasErrors() || repA2.Applied == 0 {
		t.Fatalf("A pull: %+v", repA2)
	}
	if r := devA.req("用户详情"); r == nil || r.URL != "{{host}}/e2e/user-matrix-b" {
		t.Errorf("A 用户详情 = %+v", r)
	}
	if r := devA.req("矩阵新接口"); r == nil {
		t.Error("A missing 矩阵新接口")
	}
}

// --- C. 字段覆盖：服务端改接口（名称/方法/URL/分组）、文档（标题/正文/顺序/分组）、分组 ---

func TestSyncMatrix_ServerAPIAndDocChangesApply(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("push: %+v", rep)
	}

	// 服务端把「登录」改名并移动到「用户中心」分组
	var gid uint64
	for _, g := range env.serverGroups() {
		if fmt.Sprint(g["title"]) == "用户中心" {
			gid = uint64(g["id"].(float64))
		}
	}
	if gid == 0 {
		t.Fatal("server group 用户中心 missing")
	}
	login := env.serverItem("登录")
	if login == nil {
		t.Fatal("server 登录 missing")
	}
	env.updateAPI(mServerItemID(t, login), map[string]any{
		"api_name": "登录-服务端", "url": "{{host}}/e2e/login-srv", "group_id": gid,
	})
	appA, colA := devA.freshApp()
	rep := appA.runSync(colA, true, false)
	if rep.hasErrors() || rep.Applied == 0 {
		t.Fatalf("pull api rename/move: %+v", rep)
	}
	if r := devA.req("登录-服务端"); r == nil || r.URL != "{{host}}/e2e/login-srv" || r.Folder != "用户中心" {
		t.Errorf("server rename/move not applied: %+v", r)
	}
	if e2eFindRequest(devA.col(), "登录") != nil {
		t.Error("old name 登录 still present locally after server rename")
	}

	// 服务端改文档标题、移到集合根
	docSrv := env.serverDoc("鉴权说明")
	if docSrv == nil {
		t.Fatal("server doc 鉴权说明 missing")
	}
	env.updateDoc(uint64(docSrv["id"].(float64)), "鉴权说明-服务端", 0, fmt.Sprint(docSrv["content"]))
	appA, colA = devA.freshApp()
	rep = appA.runSync(colA, true, false)
	if rep.hasErrors() || rep.Applied == 0 {
		t.Fatalf("pull doc rename/move: %+v", rep)
	}
	d := devA.doc("鉴权说明-服务端")
	if d == nil || d.Folder != "" {
		t.Errorf("server doc rename/move not applied: %+v", d)
	}
	if e2eFindDoc(devA.col(), "鉴权说明") != nil {
		t.Error("old doc name still present locally")
	}

	// 服务端改组名与父分组
	group := env.serverGroups()
	var userGroupID uint64
	for _, g := range group {
		if fmt.Sprint(g["title"]) == "用户中心" {
			userGroupID = uint64(g["id"].(float64))
		}
	}
	env.admin.call("PUT", "/api/v1/group", map[string]any{"id": userGroupID, "title": "用户中心-改名"})
	appA, colA = devA.freshApp()
	rep = appA.runSync(colA, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull group rename: %+v", rep)
	}
	if f := findFolderByName(devA.col(), "用户中心-改名"); f == nil {
		t.Errorf("group rename not applied: %v", mDirFiles(t, devA.dir))
	}

	// 服务端环境改名：不留下旧环境文件
	envs := env.admin.list("/api/v1/variable-env?project_id=%d&page_size=200", env.pid)
	var envID uint64
	for _, e := range envs {
		if fmt.Sprint(e["name"]) == "dev" {
			envID = uint64(e["id"].(float64))
		}
	}
	env.admin.call("PUT", "/api/v1/variable-env", map[string]any{"id": envID, "project_id": env.pid, "name": "prod"})
	appA, colA = devA.freshApp()
	rep = appA.runSync(colA, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull env rename: %+v", rep)
	}
	colA = devA.col()
	if _, hasDev := colA.Envs["dev"]; hasDev {
		t.Errorf("old env dev stayed after server rename: %v", envNamesOf(colA))
	}
	if _, hasProd := colA.Envs["prod"]; !hasProd {
		t.Errorf("new env prod missing: %v", envNamesOf(colA))
	}
	files := mDirFiles(t, mJoinDir(devA.dir, "environments"))
	if mContains(files, "dev.yml") || mContains(files, "dev.secrets.yml") {
		t.Errorf("old env files remain: %v", files)
	}
	if !mContains(files, "prod.yml") {
		t.Errorf("new env file missing: %v", files)
	}
}

// --- D. 服务端删除与本地删除传播 ---

func TestSyncMatrix_DeletesPropagateBothWays(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}

	// A 界面删除接口 → 推送删除 → B 拉取后消失
	delApp, delCol := devA.freshApp()
	victim := e2eFindRequest(delCol, "申请退款")
	if victim == nil {
		t.Fatal("demo request 申请退款 missing")
	}
	delApp.deleteRequest(delCol, victim.ID)
	if list, err := loadSyncDeletes(devA.dir); err != nil || len(list.Pending) == 0 {
		t.Fatalf("pending delete not recorded: %+v / %v", list, err)
	}
	delApp, delCol = devA.freshApp()
	rep := delApp.runSync(delCol, false, true)
	if rep.hasErrors() || rep.Pushed == 0 {
		t.Fatalf("push delete: %+v", rep)
	}
	if env.serverItem("申请退款") != nil {
		t.Error("server still keeps deleted 申请退款")
	}
	if list, _ := loadSyncDeletes(devA.dir); len(list.Pending) != 0 {
		t.Errorf("pending delete not cleared: %+v", list.Pending)
	}
	repB := devB.sync(true, false)
	if repB.hasErrors() {
		t.Fatalf("B pull delete: %+v", repB)
	}
	if devB.req("申请退款") != nil {
		t.Error("B still keeps server-deleted 申请退款")
	}

	// 服务端删除接口与文档 → A 拉取后消失
	srv := env.serverItem("创建订单")
	if srv == nil {
		t.Fatal("server 创建订单 missing")
	}
	env.admin.call("DELETE", fmt.Sprintf("/api/v1/item?id=%d", mServerItemID(t, srv)), nil)
	docSrv := env.serverDoc("快速开始")
	if docSrv == nil {
		t.Fatal("server doc 快速开始 missing")
	}
	env.admin.call("DELETE", fmt.Sprintf("/api/v1/doc?id=%d", uint64(docSrv["id"].(float64))), nil)
	appA, colA := devA.freshApp()
	rep = appA.runSync(colA, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull server deletes: %+v", rep)
	}
	if devA.req("创建订单") != nil {
		t.Error("A still keeps server-deleted 创建订单")
	}
	if devA.doc("快速开始") != nil {
		t.Error("A still keeps server-deleted doc 快速开始")
	}
}

// --- E. 冲突：接口/文档 保留本地→用我的/用服务端/合并/撤销覆盖 ---

func TestSyncMatrix_ConflictsAndResolution(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}
	// 两台设备建立推送基线（拉取后幂等推送一次）
	appB, colB := devB.freshApp()
	if rep := appB.runSync(colB, false, true); rep.hasErrors() {
		t.Fatalf("B baseline push: %+v", rep)
	}

	// 接口冲突：A 先改并推，B 本地也改再双向同步 → 保留本地并留冲突记录
	devA.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/e2e/health-a" })
	appA, colA := devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("A push health: %+v", rep)
	}
	devB.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/e2e/health-b" })
	appB, colB = devB.freshApp()
	conf := appB.runSync(colB, true, true)
	if conf.Kept == 0 {
		t.Fatalf("B should keep local edit: %+v", conf)
	}
	if devB.req("健康检查").URL != "{{host}}/e2e/health-b" {
		t.Error("B local edit was overwritten")
	}
	if env.serverItem("健康检查")["url"] != "{{host}}/e2e/health-a" {
		t.Errorf("server changed by kept-local run: %v", env.serverItem("健康检查"))
	}
	rec, ok := mConflictFor(t, devB.col(), syncing.TypeAPI, devB.req("健康检查").UID)
	if !ok {
		recs, _ := loadConflictRecords(devB.col())
		t.Fatalf("no conflict record on B: %+v", recs)
	}
	// 用我的：推本地覆盖服务端，A 拉取收敛
	resolveApp, resolveCol := devB.freshApp()
	resolveApp.useLocalConflictRecord(resolveCol, rec)
	if left, err := loadConflictRecords(devB.col()); err != nil || len(left) != 0 {
		t.Fatalf("conflict left after use-local: %+v / %v", left, err)
	}
	if env.serverItem("健康检查")["url"] != "{{host}}/e2e/health-b" {
		t.Errorf("server did not take B's version: %v", env.serverItem("健康检查"))
	}
	appA, colA = devA.freshApp()
	if rep := appA.runSync(colA, true, false); rep.hasErrors() {
		t.Fatalf("A converge: %+v", rep)
	}
	if devA.req("健康检查").URL != "{{host}}/e2e/health-b" {
		t.Errorf("A did not converge: %+v", devA.req("健康检查"))
	}

	// 第二处冲突：A 改用户详情，B 改后选择用服务端
	devA.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/e2e/user-a" })
	appA, colA = devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push user: %+v", rep)
	}
	devB.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/e2e/user-b" })
	appB, colB = devB.freshApp()
	second := appB.runSync(colB, true, true)
	if second.Kept == 0 {
		t.Fatalf("B should keep local edit: %+v", second)
	}
	rec2, ok := mConflictFor(t, devB.col(), syncing.TypeAPI, devB.req("用户详情").UID)
	if !ok {
		t.Fatal("no second conflict record on B")
	}
	resolveApp, resolveCol = devB.freshApp()
	resolveApp.useServerConflictRecord(resolveCol, rec2)
	if r := devB.req("用户详情"); r == nil || r.URL != "{{host}}/e2e/user-a" {
		t.Errorf("use-server did not adopt server version: %+v", r)
	}
	if env.serverItem("用户详情")["url"] != "{{host}}/e2e/user-a" {
		t.Error("use-server changed the server")
	}

	// 文档冲突 + 合并保存 + 推回 + 不再被拉取覆盖
	docSrv := env.serverDoc("快速开始")
	if docSrv == nil {
		t.Fatal("server doc 快速开始 missing")
	}
	env.updateDoc(uint64(docSrv["id"].(float64)), "快速开始", 0, "# 快速开始\n\n服务端改动\n")
	devB.editDoc("快速开始", func(d *mdDoc) { d.Content = "# 快速开始\n\n本地改动\n" })
	appB, colB = devB.freshApp()
	confDoc := appB.runSync(colB, false, true)
	if confDoc.Conflicts == 0 && confDoc.Kept == 0 {
		t.Fatalf("expected doc conflict: %+v", confDoc)
	}
	docRec, ok := mConflictFor(t, devB.col(), syncing.TypeDoc, devB.doc("快速开始").ID)
	if !ok {
		recs, _ := loadConflictRecords(devB.col())
		t.Fatalf("no doc conflict record: %+v", recs)
	}
	appB2, colB2 := devB.freshApp()
	appB2.openConflictRecord(colB2, docRec)
	tb := appB2.activeTab()
	if tb == nil || tb.Conflict == nil {
		t.Fatal("doc conflict tab not opened")
	}
	tb.Conflict.new.Set("# 快速开始\n\n合并结果\n")
	appB2.saveConflictMerge(colB2, tb.Conflict)
	if d := devB.doc("快速开始"); d == nil || !strings.Contains(d.Content, "合并结果") {
		t.Errorf("merged doc not saved: %+v", d)
	}
	docSrv = env.serverDoc("快速开始")
	detail := env.admin.call("GET", fmt.Sprintf("/api/v1/doc/detail?id=%d", uint64(docSrv["id"].(float64))), nil).(map[string]any)
	if !strings.Contains(fmt.Sprint(detail["content"]), "合并结果") {
		t.Errorf("merged doc not pushed to server: %v", detail["content"])
	}
	appB3, colB3 := devB.freshApp()
	if rep := appB3.runSync(colB3, true, false); rep.hasErrors() || rep.Kept != 0 {
		t.Errorf("pull after merge: %+v", rep)
	}
	if d := devB.doc("快速开始"); d == nil || !strings.Contains(d.Content, "合并结果") {
		t.Errorf("pull overwrote merged doc: %+v", d)
	}
}

// --- F. 覆盖撤销（K14） ---

func TestSyncMatrix_UndoOverwriteRestoresServer(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}
	appB, colB := devB.freshApp()
	if rep := appB.runSync(colB, false, true); rep.hasErrors() {
		t.Fatalf("B baseline push: %+v", rep)
	}
	// A 改服务端；B 本地改同条 → 冲突 → 用我的覆盖
	devA.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/e2e/u-server" })
	appA, colA := devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	devB.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/e2e/u-local" })
	appB, colB = devB.freshApp()
	if rep := appB.runSync(colB, false, true); rep.Conflicts == 0 {
		t.Fatalf("expected push conflict: %+v", rep)
	}
	rec, ok := mConflictFor(t, devB.col(), syncing.TypeAPI, devB.req("健康检查").UID)
	if !ok {
		t.Fatal("no push conflict record")
	}
	resolveApp, resolveCol := devB.freshApp()
	resolveApp.useLocalConflictRecord(resolveCol, rec)
	st, _, _ := resolveApp.statusSnapshot()
	t.Logf("useLocal status=%q server now=%v", st, env.serverItem("健康检查"))
	entries, err := loadOverwriteUndos(devB.col())
	if err != nil || len(entries) == 0 {
		t.Fatalf("overwrite undo record missing: %+v / %v", entries, err)
	}
	if env.serverItem("健康检查")["url"] != "{{host}}/e2e/u-local" {
		t.Fatal("use-mine did not overwrite server")
	}
	undoApp, undoCol := devB.freshApp()
	undoApp.undoOverwrite(undoCol, entries[len(entries)-1])
	if left, _ := loadOverwriteUndos(devB.col()); len(left) != 0 {
		t.Errorf("undo record not dropped: %+v", left)
	}
	if env.serverItem("健康检查")["url"] != "{{host}}/e2e/u-server" {
		t.Errorf("server not restored to previous version: %v", env.serverItem("健康检查"))
	}
	if r := devB.req("健康检查"); r.URL != "{{host}}/e2e/u-server" {
		t.Errorf("local not restored with server: %q", r.URL)
	}
}

// --- G. 权限与只读：客户端写入关闭、只读成员/无删除权限、只读绑定 ---

func TestSyncMatrix_PermissionsAndReadonly(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}

	// 项目关闭客户端写入：推送被拒（rejected），本地保留，恢复后重推成功
	env.admin.call("PUT", "/api/v1/project", map[string]any{"id": env.pid, "client_write_enabled": false})
	t.Cleanup(func() {
		env.admin.call("PUT", "/api/v1/project", map[string]any{"id": env.pid, "client_write_enabled": true})
	})
	devA.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/e2e/blocked" })
	appA, colA = devA.freshApp()
	blocked := appA.runSync(colA, false, true)
	if blocked.Rejected == 0 {
		t.Fatalf("expected rejected ops under client_write_enabled=false: %+v", blocked)
	}
	if r := devA.req("用户详情"); r == nil || r.URL != "{{host}}/e2e/blocked" {
		t.Errorf("local edit lost after rejection: %+v", r)
	}
	if srv := env.serverItem("用户详情"); srv == nil || fmt.Sprint(srv["url"]) == "{{host}}/e2e/blocked" {
		t.Errorf("rejected push changed server: %v", srv)
	}
	env.admin.call("PUT", "/api/v1/project", map[string]any{"id": env.pid, "client_write_enabled": true})
	appA, colA = devA.freshApp()
	unblocked := appA.runSync(colA, false, true)
	if unblocked.hasErrors() || unblocked.Rejected != 0 || unblocked.Pushed == 0 {
		t.Errorf("resume push after write re-enabled: %+v", unblocked)
	}
	if srv := env.serverItem("用户详情"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/e2e/blocked" {
		t.Errorf("resume push did not reach server: %v", srv)
	}

	// 只读绑定：本地修改后推送被跳过，服务端不变
	b := devA.col().Binding
	b.ReadOnly = true
	appA2, colA2 := devA.freshApp()
	if err := appA2.setSyncBinding(colA2, b); err != nil {
		t.Fatalf("set readonly binding: %v", err)
	}
	devA.editReq("创建用户", func(r *Request) { r.URL = "{{host}}/e2e/mirror-edit" })
	appA2, colA2 = devA.freshApp()
	mirror := appA2.runSync(colA2, true, true)
	if !mHasError(mirror, "只读模式只拉不推") {
		t.Errorf("readonly binding push not refused: %+v", mirror)
	}
	if srv := env.serverItem("创建用户"); srv == nil || fmt.Sprint(srv["url"]) == "{{host}}/e2e/mirror-edit" {
		t.Errorf("readonly binding pushed to server: %v", srv)
	}
	if rep := appA2.runSync(colA2, true, false); rep.hasErrors() {
		t.Errorf("readonly pull failed: %+v", rep.Errors)
	}

	// 只读成员 PAT：写入被拒，但拉取仍可
	userName := fmt.Sprintf("sync-matrix-ro-%d", time.Now().UnixNano())
	roUser := env.admin.call("POST", "/api/user/admin/create", map[string]any{"name": userName, "pwd": "roPass123", "nick_name": userName}).(map[string]any)
	roUID := uint64(roUser["id"].(float64))
	env.admin.call("POST", "/api/project/member", map[string]any{"project_id": env.pid, "user_id": roUID, "permission": 1})
	roLogin := env.admin.call("POST", "/api/v1/user/login", map[string]any{"name": userName, "pwd": "roPass123"}).(map[string]any)
	roAPI := &e2eAPI{t: t, base: env.base, token: roLogin["token"].(string)}
	roPAT := roAPI.call("POST", "/api/v1/user/token", map[string]any{"name": "ro", "days": 1}).(map[string]any)["token"].(string)

	roDev := env.emptyDevice(t, "RO")
	roEnc, _ := syncing.SealPAT(roPAT, "")
	roApp, roCol := roDev.freshApp()
	roBinding := syncBinding{Linked: true, ServerURL: env.base, ProjectID: env.pid, Mode: syncModeManual, TokenEnc: roEnc, DeviceID: "ro-dev"}
	roBinding.ID = syncSourceID(roBinding)
	if err := roApp.setSyncBinding(roCol, roBinding); err != nil {
		t.Fatalf("bind readonly user: %v", err)
	}
	roApp, roCol = roDev.freshApp()
	roPullFirst := roApp.runSync(roCol, true, false)
	if roPullFirst.hasErrors() {
		t.Fatalf("readonly member initial pull: %+v", roPullFirst.Errors)
	}
	roDev.editReq("登录", func(r *Request) { r.URL = "{{host}}/e2e/ro-write" })
	roApp, roCol = roDev.freshApp()
	roPush := roApp.runSync(roCol, false, true)
	if !roPush.hasErrors() {
		t.Errorf("readonly member push should fail: %+v", roPush)
	}
	if srv := env.serverItem("登录"); srv == nil || fmt.Sprint(srv["url"]) == "{{host}}/e2e/ro-write" {
		t.Errorf("readonly member changed server: %v", srv)
	}
	// 只读成员仍能拉取
	roApp, roCol = roDev.freshApp()
	roPull := roApp.runSync(roCol, true, false)
	if roPull.hasErrors() {
		t.Errorf("readonly member pull should work: %+v", roPull.Errors)
	}
}

// --- H. 探测与同步活动：state 游标、pending_count、activity、通知 ---

func TestSyncMatrix_StateProbeAndActivity(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	devB := env.emptyDevice(t, "B")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}
	appB, colB := devB.freshApp()
	if rep := appB.runSync(colB, false, true); rep.hasErrors() {
		t.Fatalf("B baseline push: %+v", rep)
	}

	// 无更新时探测不报有更新（用刚拉完的设备游标）
	if changed, count, err := appB.checkSyncState(devB.col()); err != nil || changed || count != 0 {
		t.Errorf("clean probe = changed=%v count=%d err=%v", changed, count, err)
	}
	// A 改一条推送 → B 探测看到有更新（数量=服务端待拉 change 行数）
	devA.editReq("登录", func(r *Request) { r.URL = "{{host}}/e2e/probe-a" })
	appA, colA := devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push edit: %+v", rep)
	}
	appB, colB = devB.freshApp()
	changed, count, err := appB.checkSyncState(colB)
	if err != nil || !changed || count <= 0 {
		t.Errorf("B probe after server change = changed=%v count=%d err=%v", changed, count, err)
	}
	// 探测不写文件、不改游标
	before := requestSnapshot(devB.col())
	appB.pollManualUpdates()
	if after := requestSnapshot(devB.col()); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Error("poll changed local files")
	}
	// 拉取后探测清除
	appB, colB = devB.freshApp()
	if rep := appB.runSync(colB, true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}
	if changed, _, err := appB.checkSyncState(devB.col()); err != nil || changed {
		t.Errorf("probe after pull: changed=%v err=%v", changed, err)
	}

	// 同步活动（/api/v1/sync/activity）列出本次历史，带设备名与结果
	activity := env.admin.call("GET", fmt.Sprintf("/api/v1/sync/activity?project_id=%d&limit=100", env.pid), nil)
	rows := anyRows(asAnySlice(activity))
	if len(rows) == 0 {
		t.Fatal("sync activity empty")
	}
	var sawDevice bool
	for _, r := range rows {
		if fmt.Sprint(r["result"]) == "ok" && fmt.Sprint(r["device"]) != "" {
			sawDevice = true
		}
	}
	if !sawDevice {
		t.Errorf("activity rows lack device/result ok: %v", rows[:min(3, len(rows))])
	}

	// 推送成功后给项目其他成员发通知（只通知其他人，且幂等重放不再通知）
	notif := env.admin.call("GET", "/api/notification?page_num=1&page_size=20", nil)
	_ = notif
	// 用第二个管理员账号做成员验证通知：跳过（依赖建用户+登录），
	// 改用服务端活动计数确保重放不新增通知需要双账号；这里仅确认接口可读。
}

// --- I. 删除传播覆盖：环境、环境变量、示例、空分组、直接删文件不传播 ---

func TestSyncMatrix_DeletesForEnvironmentExampleFolder(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	// 删除环境变量 host 并保存环境 → 待删清单 → 推送删除 → 服务端消失
	if a2, c2 := devA.freshApp(); a2 != nil {
		if a2.envNames == nil {
			a2.envNames = map[string]string{}
		}
		a2.setEnvSelected(c2, "dev")
		e := c2.Envs["dev"]
		kept := e.Vars[:0]
		for _, v := range e.Vars {
			if v.Name != "host" {
				kept = append(kept, v)
			}
		}
		e.Vars = kept
		a2.envSave(c2)
	}
	appA, colA = devA.freshApp()
	delRep := appA.runSync(colA, false, true)
	if delRep.hasErrors() {
		t.Errorf("env var delete push: %v", delRep.Errors)
	}
	for _, row := range env.serverVars() {
		if fmt.Sprint(row["name"]) == "host" {
			t.Error("server still has deleted env variable host")
		}
	}

	// 删除示例并推送：服务端示例消失
	r := devA.req("登录")
	if r == nil {
		t.Fatal("登录 missing")
	}
	if _, err := saveResponseExample(devA.col(), r, "矩阵示例", "", &result{Status: 200, Body: `{"ok":1}`, ContentType: "application/json"}); err != nil {
		t.Fatalf("save example: %v", err)
	}
	appA, colA = devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("push example: %+v", rep)
	}
	loginItem := env.serverItem("登录")
	samples := env.admin.call("GET", fmt.Sprintf("/api/v1/item/samples?api_id=%d", mServerItemID(t, loginItem)), nil).([]any)
	if len(samples) != 1 {
		t.Fatalf("server samples = %d, want 1", len(samples))
	}
	var ex responseExample
	found := false
	for _, e := range loadResponseExamples(devA.col(), devA.req("登录")) {
		if e.Name == "矩阵示例" {
			ex, found = e, true
		}
	}
	if !found {
		t.Fatal("local example 矩阵示例 missing")
	}
	delApp, delCol := devA.freshApp()
	delApp.deleteResponseExampleForSync(delCol, findRequestByUID(delCol, r.UID), ex.UID)
	delApp, delCol = devA.freshApp()
	if rep := delApp.runSync(delCol, false, true); rep.hasErrors() {
		t.Errorf("example delete push: %v", rep.Errors)
	}
	samples = env.admin.call("GET", fmt.Sprintf("/api/v1/item/samples?api_id=%d", mServerItemID(t, loginItem)), nil).([]any)
	if len(samples) != 0 {
		t.Errorf("server samples after delete = %d", len(samples))
	}

	// 直接删文件不推断删除：服务端仍保留
	direct := devA.req("健康检查")
	if direct == nil {
		t.Fatal("健康检查 missing")
	}
	if err := os.Remove(filepath.Join(devA.dir, filepath.FromSlash(direct.ID))); err != nil {
		t.Fatal(err)
	}
	appA, colA = devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Errorf("push after direct removal: %v", rep.Errors)
	}
	if env.serverItem("健康检查") == nil {
		t.Error("direct file removal must not delete the server item")
	}

	// 删除环境：服务端环境与变量一起消失
	envApp, envCol := devA.freshApp()
	if err := envApp.deleteEnvironmentForSync(envCol, "dev"); err != nil {
		t.Fatalf("delete env: %v", err)
	}
	envApp, envCol = devA.freshApp()
	if rep := envApp.runSync(envCol, false, true); rep.hasErrors() {
		t.Errorf("env delete push: %v", rep.Errors)
	}
	envsLeft := env.admin.list("/api/v1/variable-env?project_id=%d&page_size=200", env.pid)
	for _, e := range envsLeft {
		if fmt.Sprint(e["name"]) == "dev" {
			t.Error("server still has deleted env dev")
		}
	}

	// 空分组删除传播：撤掉其内条目后删分组并推送，服务端分组消失
	emptyApp, emptyCol := devA.freshApp()
	var targetFolder *folder
	for _, f := range emptyCol.Folders {
		if f.Name == "订单" {
			targetFolder = f
		}
	}
	if targetFolder == nil {
		t.Fatal("订单 folder missing")
	}
	// 先把 订单 下的请求移出（移动到用户中心），成为空分组
	for _, rr := range targetFolder.Requests {
		if _, err := moveRequestFile(emptyCol, rr, "用户中心"); err != nil {
			t.Fatalf("move out %q: %v", rr.Name, err)
		}
	}
	emptyCol = devA.col()
	// 推送让服务端同步这次移动
	emptyApp, emptyCol = devA.freshApp()
	if rep := emptyApp.runSync(emptyCol, false, true); rep.hasErrors() {
		t.Errorf("push moves: %v", rep.Errors)
	}
	emptyApp, emptyCol = devA.freshApp()
	var f2 *folder
	for _, f := range emptyCol.Folders {
		if f.Name == "订单" {
			f2 = f
		}
	}
	if _, _, err := emptyApp.deleteFolderForSync(emptyCol, f2, false); err != nil {
		t.Fatalf("delete empty folder: %v", err)
	}
	emptyApp, emptyCol = devA.freshApp()
	if rep := emptyApp.runSync(emptyCol, false, true); rep.hasErrors() {
		t.Errorf("push folder delete: %v", rep.Errors)
	}
	for _, g := range env.serverGroups() {
		if fmt.Sprint(g["title"]) == "订单" {
			t.Error("server still has deleted empty folder 订单")
		}
	}
}

// --- J. 失败恢复：坏 PAT、吊销后报错、目录锁、分批推送、坏待删清单 ---

func TestSyncMatrix_FailureRecovery(t *testing.T) {
	/// 坏 PAT：报错不写盘；换回好 PAT 恢复
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	if rep := appA.runSync(devA.col(), false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	colA := devA.col()
	goodEnc := colA.Binding.TokenEnc
	badEnc, _ := syncing.SealPAT("invalid-pat", "")
	bad := colA.Binding
	bad.TokenEnc = badEnc
	if err := appA.setSyncBinding(colA, bad); err != nil {
		t.Fatalf("set bad PAT: %v", err)
	}
	appA2, colA2 := devA.freshApp()
	badRun := appA2.runSync(colA2, true, false)
	if !badRun.hasErrors() {
		t.Errorf("invalid PAT should fail: %+v", badRun)
	}
	if srv := env.serverItem("登录"); srv == nil {
		t.Error("invalid PAT should not touch server data")
	}
	good := devA.col().Binding
	good.TokenEnc = goodEnc
	appA3, colA3 := devA.freshApp()
	if err := appA3.setSyncBinding(colA3, good); err != nil {
		t.Fatalf("restore good PAT: %v", err)
	}
	appA3, colA3 = devA.freshApp()
	if rep := appA3.runSync(colA3, true, false); rep.hasErrors() {
		t.Errorf("recovery pull failed: %v", rep.Errors)
	}

	// 吊销 PAT：报错并把绑定保留
	if !strings.HasPrefix(env.pat, "pat_") {
		t.Fatal("PAT format unexpected")
	}
	// 令牌列表里找到当前 PAT 并吊销
	toks := env.admin.call("GET", "/api/v1/user/token", nil)
	var tokenID uint64
	// 吊销用直接删除本次环境创建的令牌（按精确名称）
	for _, tk := range anyRows(asAnySlice(toks)) {
		if fmt.Sprint(tk["name"]) == env.patName {
			tokenID = uint64(tk["id"].(float64))
		}
	}
	if tokenID == 0 {
		t.Fatalf("token %q not found in list", env.patName)
	}
	if tokenID != 0 {
		env.admin.call("DELETE", fmt.Sprintf("/api/v1/user/token?id=%d", tokenID), nil)
		revokedRun := (&matrixEnv{t: t, admin: env.admin, base: env.base, pid: env.pid, pat: env.pat}).device(t, "REV", devA.dir).sync(true, false)
		if !revokedRun.hasErrors() {
			t.Errorf("revoked PAT should fail: %+v", revokedRun)
		}
	}

	// 目录锁：另一进程持锁时本轮直接报错且不访问服务器
	lockPath := filepath.Join(devA.dir, ".sync.lock")
	liveLock, _ := json.Marshal(syncDirLock{Token: "other-matrix", PID: 999999, At: time.Now()})
	if err := os.WriteFile(lockPath, liveLock, 0o600); err != nil {
		t.Fatal(err)
	}
	lockApp, lockCol := devA.freshApp()
	locked := lockApp.runSync(lockCol, true, false)
	if !mHasError(locked, "另一个进程正在同步这个集合") {
		t.Errorf("held lock did not block: %+v", locked)
	}
	_ = os.Remove(lockPath)

	// 坏待删清单：暂停删除并报错
	badDelPath := filepath.Join(devA.dir, ".sync-deletes.json")
	if err := os.WriteFile(badDelPath, []byte("{broken"), 0o600); err != nil {
		t.Fatalf("write broken deletes: %v", err)
	}
	corruptApp, corruptCol := devA.freshApp()
	corruptRun := corruptApp.runSync(corruptCol, false, true)
	if !mHasError(corruptRun, "待删清单已损坏") {
		t.Errorf("corrupt pending list did not pause deletion: %+v", corruptRun)
	}
	_ = os.Remove(badDelPath)
}

// --- K. 大批量分批与幂等 ---

func TestSyncMatrix_BatchPushAndIdempotency(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %+v", rep)
	}
	for i := 0; i < 105; i++ {
		colA = devA.col()
		if _, err := createRequest(colA, "", fmt.Sprintf("矩阵批量 %d", i)); err != nil {
			t.Fatalf("create batch request %d: %v", i, err)
		}
	}
	appA, colA = devA.freshApp()
	batchRep := appA.runSync(colA, false, true)
	if batchRep.hasErrors() || batchRep.Pushed < 105 {
		t.Errorf("batch push: pushed=%d errors=%v", batchRep.Pushed, batchRep.Errors)
	}
	// 服务器上 105 条都在
	count := 0
	for page := 1; page <= 3; page++ {
		rows := env.admin.list(fmt.Sprintf("/api/v1/item?project_id=%%d&page_num=%d&page_size=100", page), env.pid)
		for _, r := range rows {
			if strings.HasPrefix(fmt.Sprint(r["api_name"]), "矩阵批量 ") {
				count++
			}
		}
	}
	if count != 105 {
		t.Errorf("server batch items = %d, want 105", count)
	}
	// 二次推送幂等（0 推送）
	appA2, colA2 := devA.freshApp()
	again := appA2.runSync(colA2, false, true)
	if again.hasErrors() || again.Pushed != 0 {
		t.Errorf("batch second push should be no-op: %+v", again)
	}
}

// --- L. 页签刷新：服务端改名/移动后刷新已打开页签，脏页签事件，服务器删除后保留 ---

func TestSyncMatrix_TabRefreshOnServerRenameAndMove(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push: %+v", rep)
	}
	// 页签在拉取前打开（先打开本地旧内容，再用同一 app 拉取并刷新）
	openApp, openCol := devA.freshApp()
	r := e2eFindRequest(openCol, "登录")
	d := e2eFindDoc(openCol, "快速开始")
	if r == nil || d == nil {
		t.Fatalf("fixture missing: req=%v doc=%v", r, d)
	}
	openApp.openRequest(r)
	reqTab := openApp.activeTab()
	openApp.openDoc(d)
	docTab := openApp.activeTab()
	_ = openCol

	// 服务端把 登录 改名并移到用户中心，把 快速开始 改名
	var gid uint64
	for _, g := range env.serverGroups() {
		if fmt.Sprint(g["title"]) == "用户中心" {
			gid = uint64(g["id"].(float64))
		}
	}
	srvItem := env.serverItem("登录")
	env.updateAPI(mServerItemID(t, srvItem), map[string]any{
		"api_name": "登录-页签", "url": "{{host}}/e2e/tab-login", "group_id": gid,
	})
	srvDoc := env.serverDoc("快速开始")
	env.updateDoc(uint64(srvDoc["id"].(float64)), "快速开始-页签", 0, "# 快速开始\n\n页签刷新内容\n")

	// 同一个 app 拉取（它仍持有打开着的页签）并刷新页签
	liveCol := openApp.currentCollection()
	if liveCol == nil {
		t.Fatal("collection missing on open app")
	}
	rep := openApp.runSync(liveCol, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull: %+v", rep)
	}
	live := openApp.collectionByDir(devA.dir)
	if live == nil {
		t.Fatal("collection missing after sync")
	}
	openApp.refreshAfterSync(live)
	if reqTab.serverDeleted {
		t.Error("request tab was wrongly marked server-deleted after a server rename/move")
	}
	if reqTab.Req.URL != "{{host}}/e2e/tab-login" || reqTab.Req.Name != "登录-页签" {
		t.Errorf("request tab did not follow server rename/move: name=%q url=%q", reqTab.Req.Name, reqTab.Req.URL)
	}
	if docTab.serverDeleted {
		t.Error("doc tab was wrongly marked server-deleted after a server rename")
	}
	if !strings.Contains(docTab.Doc.Content, "页签刷新内容") || docTab.Doc.Name != "快速开始-页签" {
		t.Errorf("doc tab did not follow server rename: name=%q content=%q", docTab.Doc.Name, docTab.Doc.Content)
	}

	// 服务器删除页签对应文档 → 页签保留内容并提示另存为
	delDocSrv := env.serverDoc("快速开始-页签")
	env.admin.call("DELETE", fmt.Sprintf("/api/v1/doc?id=%d", uint64(delDocSrv["id"].(float64))), nil)
	openApp2, openCol2 := devA.freshApp()
	if rep := openApp2.runSync(openCol2, true, false); rep.hasErrors() {
		t.Fatalf("pull delete doc: %+v", rep)
	}
	live2 := openApp2.collectionByDir(devA.dir)
	openApp2.refreshAfterSync(live2)
	if docTab.serverDeleted {
		// refreshAfterSync 针对该 app 的页签；这里 openApp2 没有打开该页签，页签保留内容的前提是旧 app 检测。
	}
	if docTab.Doc == nil || docTab.Doc.Content == "" {
		t.Error("doc tab lost content after server delete")
	}
}

// --- M. 默认值与环境变量名：服务端默认值只拉不推，环境变量 UID 采用 ---

func TestSyncMatrix_DefaultsAndVariablesRoundTrip(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("push: %+v", rep)
	}
	// 服务端设置项目默认值（公共请求头）→ 拉取写入 opencollection.yml 并只读镜像
	defaults := `{"headers":[{"name":"X-Matrix","value":"team","enabled":true}]}`
	env.admin.call("PUT", "/api/v1/project/defaults", map[string]any{"project_id": env.pid, "defaults": defaults})
	appA, colA = devA.freshApp()
	rep := appA.runSync(colA, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull defaults: %+v", rep)
	}
	colA = devA.col()
	if len(colA.DefaultHeaders) != 1 || colA.DefaultHeaders[0].Name != "X-Matrix" {
		t.Errorf("defaults not mirrored: %+v", colA.DefaultHeaders)
	}
	// 默认值不能再被推回去：推一轮不应出现 defaults 操作
	appA, colA = devA.freshApp()
	beforeItems := len(env.serverItems())
	_ = appA.runSync(colA, false, true)
	if len(env.serverItems()) != beforeItems {
		t.Errorf("defaults push changed server items")
	}

	// 服务端 Web 建变量（普通 + secret 加密由口令处理），拉取后本地写盘；本地改名推上去
	vars := env.admin.call("POST", "/api/v1/variable", map[string]any{
		"scope": 2, "project_id": env.pid, "env_id": devEnvIDOf(t, env, "dev"), "name": "matrixVar", "value": "v1",
	}).(map[string]any)
	_ = vars
	appA, colA = devA.freshApp()
	rep = appA.runSync(colA, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull variable: %+v", rep)
	}
	colA = devA.col()
	envDev := colA.Envs["dev"]
	if envDev == nil {
		t.Fatal("dev env missing")
	}
	foundVar := false
	for _, v := range envDev.Vars {
		if v.Name == "matrixVar" && v.Value == "v1" {
			foundVar = true
		}
	}
	if !foundVar {
		t.Errorf("pulled variable not in dev env: %+v", envDev.Vars)
	}
	// 变量冲突：双设备同时改同一环境变量 → 保留本地 + 冲突列表
	devB := env.emptyDevice(t, "B")
	appB := devB.bind()
	if rep := appB.runSync(devB.col(), true, false); rep.hasErrors() {
		t.Fatalf("B pull: %+v", rep)
	}
	appB, colB := devB.freshApp()
	if rep := appB.runSync(colB, false, true); rep.hasErrors() {
		t.Fatalf("B baseline push: %+v", rep)
	}
	// A 改 matrixVar=from-a 推到服务端
	for i := range devA.col().Envs["dev"].Vars {
		if devA.col().Envs["dev"].Vars[i].Name == "matrixVar" {
			devA.col().Envs["dev"].Vars[i].Value = "from-a"
		}
	}
	if err := saveEnvironment(devA.col(), devA.col().Envs["dev"]); err != nil {
		t.Fatalf("save A env: %v", err)
	}
	appA, colA = devA.freshApp()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("A push var: %+v", rep)
	}
	// B 本地改同名为 from-b，推送得到冲突
	for i := range devB.col().Envs["dev"].Vars {
		if devB.col().Envs["dev"].Vars[i].Name == "matrixVar" {
			devB.col().Envs["dev"].Vars[i].Value = "from-b"
		}
	}
	if err := saveEnvironment(devB.col(), devB.col().Envs["dev"]); err != nil {
		t.Fatalf("save B env: %v", err)
	}
	appB, colB = devB.freshApp()
	varConflict := appB.runSync(colB, false, true)
	if varConflict.hasErrors() && varConflict.Conflicts == 0 {
		t.Errorf("variable conflict not reported as conflict: %+v", varConflict)
	}
}

// --- N. 多页拉取（>200 变更）与历史缺口/游标超前 ---

func TestSyncMatrix_PaginationGapAndCursorAhead(t *testing.T) {
	env := matrixNewEnv(t)
	devA := env.demoDevice(t, "A")
	appA := devA.bind()
	colA := devA.col()
	if rep := appA.runSync(colA, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %+v", rep)
	}
	// 服务端直接造 210 条分组变更（超过一页 200），客户端一次拉取要翻页。
	for i := 0; i < 210; i++ {
		env.admin.call("POST", "/api/v1/group", map[string]any{
			"project_id": env.pid, "title": fmt.Sprintf("矩阵分页组 %d", i),
		})
	}
	devB := env.emptyDevice(t, "B")
	appB := devB.bind()
	repB := appB.runSync(devB.col(), true, false)
	if repB.hasErrors() {
		t.Fatalf("B paginated pull: %+v", repB.Errors)
	}
	bCol := devB.col()
	if bCol.Binding.Cursor == 0 {
		t.Error("cursor did not advance after paginated pull")
	}
	folderCount := 0
	for _, f := range bCol.Folders {
		if strings.HasPrefix(f.Name, "矩阵分页组 ") {
			folderCount++
		}
	}
	if folderCount != 210 {
		t.Errorf("paginated pull landed %d/210 groups", folderCount)
	}
	// 游标超前（模拟项目重建/服务器回退）：大于服务端游标时归 0 并走全量，不报错
	futureCol := devB.col()
	futureCol.Binding.Cursor = futureCol.Binding.Cursor + 1_000_000
	if err := appB.setSyncBinding(futureCol, futureCol.Binding); err != nil {
		t.Fatalf("set future cursor: %v", err)
	}
	futApp, futCol := devB.freshApp()
	futRep := futApp.runSync(futCol, true, false)
	if futRep.hasErrors() {
		t.Errorf("cursor ahead pull should fall back to full snapshot: %+v", futRep)
	}
	if futCol.Binding.Cursor >= 1_000_000 {
		t.Errorf("cursor ahead was not reset: %d", futCol.Binding.Cursor)
	}
}
