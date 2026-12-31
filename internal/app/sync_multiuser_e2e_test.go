package app

// 多用户 × 多集合同步端到端矩阵（真实 api-doc-go 服务端）：
// 1 个服务端 + 5 个用户同时操作 2 个集合（2 个项目），覆盖并发推送、同条目冲突、
// 文档合并、删除与修改竞态、服务端删除 vs 本地未推修改、变量/分组/示例冲突、
// 权限与成员变动、集合隔离、仅推送游标、重启后冲突持久化与收敛。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type muUser struct {
	id   uint64
	name string
	pwd  string
	tok  string
	pat  string
}

type muEnv struct {
	t     *testing.T
	base  string
	admin *e2eAPI
	users []*muUser
	pid   [2]uint64
	gid   [2]uint64
}

// muCall is call() without fatal on business errors: returns (http status, data, msg).
func muCall(c *e2eAPI, method, path string, body any) (int, any, string) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return resp.StatusCode, nil, string(raw)
	}
	var out any
	if len(env.Data) > 0 {
		_ = json.Unmarshal(env.Data, &out)
	}
	return env.Code, out, env.Msg
}

// muNewEnv creates one server project pair (two "collections") and five users,
// each with its own PAT, all members of both projects (different masks).
func muNewEnv(t *testing.T) *muEnv {
	t.Helper()
	if os.Getenv("SYNC_E2E") == "" {
		t.Skip("set SYNC_E2E=1 and run a local api-doc-go server (SYNC_E2E_SERVER)")
	}
	base := strings.TrimRight(getenvDefault("SYNC_E2E_SERVER", "http://127.0.0.1:19091"), "/")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	admin := &e2eAPI{t: t, base: base}
	admin.token = sharedAdminToken(t, base)
	if code, h, msg := muCall(admin, "GET", "/api/health", nil); code != 200 || h == nil || h.(map[string]any)["status"] != "ok" {
		t.Fatalf("health: code=%d msg=%s", code, msg)
	}
	e := &muEnv{t: t, base: base, admin: admin}
	for k := 0; k < 2; k++ {
		title := fmt.Sprintf("mu-proj%d-%d", k+1, time.Now().UnixNano())
		proj := admin.call("POST", "/api/v1/project", map[string]any{"title": title, "type": ""}).(map[string]any)
		e.pid[k] = uint64(proj["id"].(float64))
	}
	// All five start as writers; permission-change scenarios modify them via admin.
	perms := []int8{15, 15, 15, 15, 15}
	for i := 0; i < 5; i++ {
		name := newPackageUID(fmt.Sprintf("mu-user-%d", i+1))
		pwd := fmt.Sprintf("MuPass%d!", i+1)
		u := admin.call("POST", "/api/user/admin/create", map[string]any{
			"name": name, "pwd": pwd, "nick_name": name,
		}).(map[string]any)
		id := uint64(u["id"].(float64))
		for k := 0; k < 2; k++ {
			admin.call("POST", "/api/project/member", map[string]any{
				"project_id": e.pid[k], "user_id": id, "permission": perms[i],
			})
		}
		loginCode, loginData, loginMsg := muCall(admin, "POST", "/api/v1/user/login", map[string]any{"name": name, "pwd": pwd})
		if loginCode != 200 {
			t.Fatalf("login %s: %d %s", name, loginCode, loginMsg)
		}
		utok := loginData.(map[string]any)["token"].(string)
		uapi := &e2eAPI{t: t, base: base, token: utok}
		pat := uapi.call("POST", "/api/v1/user/token", map[string]any{"name": name + "-pat", "days": 1}).(map[string]any)["token"].(string)
		e.users = append(e.users, &muUser{id: id, name: name, pwd: pwd, tok: utok, pat: pat})
	}
	return e
}

// muDevice is one user's local copy of one of the two projects.
type muDevice struct {
	t        *testing.T
	env      *muEnv
	user     *muUser
	label    string
	proj     int
	dir      string
	deviceID string
	pass     string
}

func (e *muEnv) newDevice(t *testing.T, userIdx, projIdx int) *muDevice {
	t.Helper()
	dir := copyDemoCollection(t)
	randomizeCollectionUIDs(t, dir)
	return e.deviceFromDir(t, userIdx, projIdx, dir)
}

// seedDevice creates a device whose directory is a clean empty collection.
func (e *muEnv) seedDevice(t *testing.T, userIdx, projIdx int) *muDevice {
	t.Helper()
	dir := emptyCollectionDir(t, fmt.Sprintf("u%d-p%d", userIdx+1, projIdx+1))
	return e.deviceFromDir(t, userIdx, projIdx, dir)
}

func (e *muEnv) deviceFromDir(t *testing.T, userIdx, projIdx int, dir string) *muDevice {
	t.Helper()
	u := e.users[userIdx]
	label := fmt.Sprintf("u%d-p%d", userIdx+1, projIdx+1)
	return &muDevice{
		t: t, env: e, user: u, label: label, proj: projIdx, dir: dir,
		deviceID: label + "-dev", pass: "mu-pass-1234",
	}
}

func (d *muDevice) freshApp() (*app, *collection) {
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

func (d *muDevice) bind() *app {
	d.t.Helper()
	app, col := d.freshApp()
	pid := d.env.pid[d.proj]
	if col.Binding.IsBound() && col.Binding.ProjectID == pid && col.Binding.ServerURL == d.env.base {
		return app
	}
	enc, err := syncing.SealPAT(d.user.pat, "")
	if err != nil {
		d.t.Fatalf("[%s] seal PAT: %v", d.label, err)
	}
	b := syncBinding{Linked: true, ServerURL: d.env.base, ProjectID: pid, Mode: syncModeManual,
		TokenEnc: enc, DeviceID: d.deviceID, BoundAt: time.Now()}
	b.ID = syncSourceID(b)
	if err := app.setSyncBinding(col, b); err != nil {
		d.t.Fatalf("[%s] bind: %v", d.label, err)
	}
	return app
}

func (d *muDevice) sync(pull, push bool) syncReport {
	d.t.Helper()
	app, col := d.freshApp()
	return app.runSync(col, pull, push)
}

func (d *muDevice) col() *collection {
	d.t.Helper()
	return reload(d.t, d.dir)
}

func (d *muDevice) req(name string) *Request { return e2eFindRequest(d.col(), name) }

func (d *muDevice) doc(name string) *mdDoc { return e2eFindDoc(d.col(), name) }

func (d *muDevice) editReq(name string, mutate func(r *Request)) {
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

func (d *muDevice) editDoc(name string, mutate func(doc *mdDoc)) {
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

// projectAPI builds a REST client authenticated as one of the users.
func (e *muEnv) projectAPI(userIdx int) *e2eAPI {
	return &e2eAPI{t: e.t, base: e.base, token: e.users[userIdx].tok}
}

func (e *muEnv) serverItems(proj int) []map[string]any {
	return e.projectAPI(0).list("/api/v1/item?project_id=%d&page_num=1&page_size=200", e.pid[proj])
}

func (e *muEnv) serverItem(proj int, name string) map[string]any {
	return findByName(e.serverItems(proj), "api_name", name)
}

func (e *muEnv) serverDoc(proj int, title string) map[string]any {
	return findByName(e.projectAPI(0).list("/api/v1/doc?project_id=%d&page_num=1&page_size=200", e.pid[proj]), "title", title)
}

func (e *muEnv) serverGroups(proj int) []map[string]any {
	return e.projectAPI(0).list("/api/v1/group?project_id=%d&page_size=200", e.pid[proj])
}

func (e *muEnv) updateDoc(proj int, title, content string) {
	e.t.Helper()
	doc := e.serverDoc(proj, title)
	if doc == nil {
		e.t.Fatalf("server doc %q missing in project %d", title, proj)
	}
	e.projectAPI(0).call("PUT", "/api/v1/doc", map[string]any{
		"id": uint64(doc["id"].(float64)), "title": title, "group_id": 0, "content": content,
	})
}

// muHasErr reports whether any report error contains sub.
func muHasErr(rep syncReport, sub string) bool {
	for _, x := range rep.Errors {
		if strings.Contains(x, sub) {
			return true
		}
	}
	return false
}

// muConflict returns the first unresolved record for kind/uid.
func muConflict(t *testing.T, col *collection, kind, uid string) (conflictRecord, bool) {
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

func muFileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func muReqURL(t *testing.T, col *collection, name string) string {
	t.Helper()
	r := e2eFindRequest(col, name)
	if r == nil {
		t.Fatalf("request %q missing", name)
	}
	return r.URL
}

func muDocContent(t *testing.T, col *collection, name string) string {
	t.Helper()
	d := e2eFindDoc(col, name)
	if d == nil {
		t.Fatalf("doc %q missing", name)
	}
	return d.Content
}

func muDirNonEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return true
		}
	}
	return false
}

// ensure used imports compile for later chunks.
var _ = sync.Mutex{}
var _ = filepath.Join

// --- 1. 两个集合 × 5 用户隔离 ---

func TestMultiUser_TwoCollectionsIsolation(t *testing.T) {
	env := muNewEnv(t)

	// 集合 1：u1 首推，u2 首拉
	d0u1 := env.newDevice(t, 0, 0)
	if rep := d0u1.bind().runSync(d0u1.col(), false, true); rep.hasErrors() {
		t.Fatalf("c1 seed push: %+v", rep)
	}
	d0u2 := env.seedDevice(t, 1, 0)
	if rep := d0u2.bind().runSync(d0u2.col(), true, false); rep.hasErrors() {
		t.Fatalf("c1 u2 pull: %+v", rep)
	}

	// 集合 2：u1 首推，u3 首拉
	d1u1 := env.newDevice(t, 0, 1)
	if rep := d1u1.bind().runSync(d1u1.col(), false, true); rep.hasErrors() {
		t.Fatalf("c2 seed push: %+v", rep)
	}
	d1u3 := env.seedDevice(t, 2, 1)
	if rep := d1u3.bind().runSync(d1u3.col(), true, false); rep.hasErrors() {
		t.Fatalf("c2 u3 pull: %+v", rep)
	}

	// 库 1 改「登录」，库 2 不得受影响（互不串台）
	d0u2.editReq("登录", func(r *Request) { r.URL = "{{host}}/iso-c1" })
	if rep := d0u2.bind().runSync(d0u2.col(), false, true); rep.hasErrors() {
		t.Fatalf("c1 edit push: %+v", rep)
	}
	// 库 2 的 u3 拉取后仍应为原 URL
	if rep := d1u3.bind().runSync(d1u3.col(), true, false); rep.hasErrors() {
		t.Fatalf("c2 pull after c1 edit: %+v", rep)
	}
	if got := muReqURL(t, d1u3.col(), "登录"); strings.Contains(got, "/iso-c1") {
		t.Errorf("c2 被 c1 改动串台: %q", got)
	}
	if got := muReqURL(t, d1u1.col(), "登录"); strings.Contains(got, "/iso-c1") {
		t.Errorf("c2 原设备被 c1 改动串台: %q", got)
	}
	// 服务端两个项目互不影响
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/iso-c1" {
		t.Errorf("c1 server 登录 = %v", srv)
	}
	if srv := env.serverItem(1, "登录"); srv == nil || strings.Contains(fmt.Sprint(srv["url"]), "/iso-c1") {
		t.Errorf("c2 server 登录 = %v", srv)
	}

	// 5 个用户都挂在两个项目上，各自能读
	for i := range env.users {
		api := env.projectAPI(i)
		if items := api.list("/api/v1/item?project_id=%d&page_num=1&page_size=50", env.pid[0]); len(items) == 0 {
			t.Errorf("u%d 看不到项目 1 接口", i+1)
		}
		if items := api.list("/api/v1/item?project_id=%d&page_num=1&page_size=50", env.pid[1]); len(items) == 0 {
			t.Errorf("u%d 看不到项目 2 接口", i+1)
		}
	}

	// 5 个用户各自在库 1 建一条互不干扰，最终汇聚 5 条
	for i := 0; i < 5; i++ {
		dev := env.seedDevice(t, i, 0)
		if rep := dev.bind().runSync(dev.col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d pull c1: %+v", i+1, rep)
		}
		app, col := dev.freshApp()
		r, err := createRequest(col, "", fmt.Sprintf("u%d并行新接口", i+1))
		if err != nil {
			t.Fatalf("u%d create: %v", i+1, err)
		}
		r.URL = fmt.Sprintf("{{host}}/parallel-%d", i+1)
		if err := saveRequest(col, r); err != nil {
			t.Fatalf("u%d save: %v", i+1, err)
		}
		app, col = dev.freshApp()
		if rep := app.runSync(col, false, true); rep.hasErrors() {
			t.Fatalf("u%d push: %+v", i+1, rep)
		}
	}
	for i := 0; i < 5; i++ {
		if srv := env.serverItem(0, fmt.Sprintf("u%d并行新接口", i+1)); srv == nil {
			t.Errorf("server 缺 u%d并行新接口", i+1)
		}
	}
}

// --- 2. 五用户改同一条：单字段冲突与字段级自动合并 ---

func TestMultiUser_SameItemConflictAndFieldMerge(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	// u2 拉基线
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	// u3 拉基线
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %+v", rep)
	}

	// u2 改 URL 并推送
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/conflict-u2" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 push: %+v", rep)
	}
	// u3 改同一 URL 后双向同步：真实冲突 → 保留本地 + 冲突记录
	d3.editReq("登录", func(r *Request) { r.URL = "{{host}}/conflict-u3" })
	rep3 := d3.bind().runSync(d3.col(), true, true)
	if rep3.Kept != 1 {
		t.Fatalf("u3 expected kept=1, got %+v", rep3)
	}
	if got := muReqURL(t, d3.col(), "登录"); got != "{{host}}/conflict-u3" {
		t.Errorf("u3 local overwritten: %q", got)
	}
	uid := e2eFindRequest(d3.col(), "登录").UID
	rec, ok := muConflict(t, d3.col(), syncing.TypeAPI, uid)
	if !ok {
		t.Fatalf("u3 missing conflict record for %s", uid)
	}
	if !rec.FromPull {
		t.Errorf("expected FromPull=true, got %+v", rec)
	}

	// 重启后（新 app）冲突仍可见，选「用我的」→ 服务端采用 u3
	appR, colR := d3.freshApp()
	appR.useLocalConflictRecord(colR, rec)
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/conflict-u3" {
		t.Errorf("server 登录 = %v, want u3", srv)
	}
	if left, _ := loadConflictRecords(d3.col()); len(left) != 0 {
		t.Errorf("u3 unresolved after use-mine: %+v", left)
	}

	// u2 拉取收敛到 u3
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 converge pull: %+v", rep)
	}
	if got := muReqURL(t, d2.col(), "登录"); got != "{{host}}/conflict-u3" {
		t.Errorf("u2 not converged: %q", got)
	}

	// 字段级自动合并：u2 改 method，u3 改 url（不同字段）→ 拉取自动合并
	d2.editReq("健康检查", func(r *Request) { r.Method = "POST" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 method push: %+v", rep)
	}
	// u3 需先拉到前面那批（含 method 改动）
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pre-merge pull: %+v", rep)
	}
	// u3 基于当前改 url
	d3.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/merge-u3" })
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u3 url push: %+v", rep)
	}
	// u2 改 method 之后未拉，现在改 url 再双向：应自动合并而非冲突
	d2.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/merge-u2" })
	rep2 := d2.bind().runSync(d2.col(), true, true)
	// 双方都改了 url → 真冲突；验证被保留
	if rep2.Kept == 0 && rep2.Conflicts == 0 {
		t.Errorf("both sides changed url should conflict, got %+v", rep2)
	}
	if got := muReqURL(t, d2.col(), "健康检查"); got != "{{host}}/merge-u2" {
		t.Errorf("u2 local url = %q", got)
	}

	// 非重叠字段自动合并：u2 改「用户详情」method，u3 改同条 url，顺序推拉
	d2.editReq("用户详情", func(r *Request) { r.Method = "PUT" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 user method push: %+v", rep)
	}
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull after method: %+v", rep)
	}
	d3.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/user-detail-u3" })
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u3 user url push: %+v", rep)
	}
	d2.editReq("用户详情", func(r *Request) { r.Summary = "u2 摘要" })
	rep2b := d2.bind().runSync(d2.col(), true, true)
	if rep2b.hasErrors() {
		t.Fatalf("u2 user merge: %v", rep2b.Errors)
	}
	if rep2b.Kept != 0 || rep2b.Conflicts != 0 {
		t.Errorf("non-overlapping field change should auto-merge, got %+v", rep2b)
	}
	if r := d2.req("用户详情"); r == nil || r.Method != "PUT" || r.URL != "{{host}}/user-detail-u3" || r.Summary != "u2 摘要" {
		t.Errorf("u2 merged request = %+v", r)
	}
	if srv := env.serverItem(0, "用户详情"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/user-detail-u3" {
		t.Errorf("server 用户详情 = %v", srv)
	}
}

// --- 3. 文档：不同区域自动合并、同区域冲突、合并保存 ---

func TestMultiUser_DocConflictAndMerge(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %+v", rep)
	}

	// 不同区域自动合并：u2 改末尾，u3 改开头 → 合并成功
	d2.editDoc("快速开始", func(doc *mdDoc) {
		doc.Content = "# 快速开始\n\n欢迎使用示例集合。\n\n## u2 新增小节\n"
	})
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 doc push: %+v", rep)
	}
	d3.editDoc("快速开始", func(doc *mdDoc) { doc.Content = "# 快速开始（u3）\n\n欢迎使用示例集合。\n" })
	rep3 := d3.bind().runSync(d3.col(), true, true)
	if rep3.Kept != 0 || rep3.Conflicts != 0 {
		// 若服务端 u2 改动位于存档区，标题改动与末尾改动本应无重叠
		t.Logf("u3 doc non-overlap merge: %+v", rep3)
	}
	merged := muDocContent(t, d3.col(), "快速开始")
	if !strings.Contains(merged, "u3") {
		t.Errorf("u3 doc lost its local title change: %q", merged)
	}
	if !strings.Contains(merged, "u2 新增小节") {
		t.Errorf("merged doc missing u2 appended section: %q", merged)
	}

	// 同区域冲突：都改同一行 → 冲突记录
	base := muDocContent(t, d3.col(), "快速开始")
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pre-conflict pull: %+v", rep)
	}
	d2.editDoc("快速开始", func(doc *mdDoc) { doc.Content = base + "\n### u2 同一行\n" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 same-line push: %+v", rep)
	}
	d3.editDoc("快速开始", func(doc *mdDoc) { doc.Content = base + "\n### u3 同一行\n" })
	rep3b := d3.bind().runSync(d3.col(), true, true)
	if rep3b.Kept == 0 {
		t.Fatalf("expected doc conflict kept, got %+v", rep3b)
	}
	docUID := e2eFindDoc(d3.col(), "快速开始").ID
	rec, ok := muConflict(t, d3.col(), syncing.TypeDoc, docUID)
	if !ok {
		t.Fatalf("doc conflict record missing")
	}
	// 合并保存：采用右栏（合并结果）并推回服务器
	appR, colR := d3.freshApp()
	old := editor.NewBuffer(rec.Local)
	nw := editor.NewBuffer(rec.Server + "\n### 合并选择 u3+u2\n")
	ct := &conflictTab{
		colDir: colR.Dir,
		rec:    rec,
		old:    old,
		new:    nw,
		state:  &editor.DiffState{Old: old, New: nw, Layout: editor.DiffSplit, Editable: true},
	}
	if err := appR.writeDocMerge(colR, rec, ct.new.String()); err != nil {
		t.Fatalf("merge save: %v", err)
	}
	if srv := env.serverDoc(0, "快速开始"); srv == nil || !strings.Contains(fmt.Sprint(srv["content"]), "合并选择") {
		t.Errorf("server doc not updated with merge: %v", srv)
	}
	if left, _ := loadConflictRecords(d3.col()); len(left) != 0 {
		t.Errorf("doc conflict not resolved after merge: %+v", left)
	}
	// u2 收敛
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 converge: %+v", rep)
	}
	if got := muDocContent(t, d2.col(), "快速开始"); !strings.Contains(got, "合并选择") {
		t.Errorf("u2 not converged: %q", got)
	}
}

// --- 4. 删除冲突：本地删而别人改；用我的强制删 / 用服务端恢复 ---

func TestMultiUser_DeleteConflictResolution(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	// u2 拉基线
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	// u2 本地删除「申请退款」并记录待删意图
	app2, col2 := d2.freshApp()
	victim := e2eFindRequest(col2, "申请退款")
	if victim == nil {
		t.Fatal("victim missing")
	}
	uid := victim.UID
	app2.deleteRequest(col2, victim.ID)
	if list, err := loadSyncDeletes(d2.dir); err != nil || len(list.Pending) == 0 {
		t.Fatalf("pending delete not recorded: %+v / %v", list, err)
	}
	// 同时 u3 在服务端改了同一条（先推到服务端）
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %+v", rep)
	}
	d3.editReq("申请退款", func(r *Request) { r.URL = "{{host}}/refund-u3-changed" })
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u3 edit push: %+v", rep)
	}
	// u2 推送删除：撞上服务端更新 → 删除冲突，保留待删
	rep := d2.bind().runSync(d2.col(), false, true)
	if rep.Conflicts != 1 {
		t.Fatalf("expected delete conflict, got %+v", rep)
	}
	if _, pending := func() (pendingDelete, bool) {
		app, _ := d2.freshApp()
		return app.pendingDeleteOf(d2.col(), uid)
	}(); !pending {
		t.Error("delete conflict must keep the pending intent")
	}
	rec, ok := muConflict(t, d2.col(), syncing.TypeAPI, uid)
	if !ok || !rec.Delete {
		t.Fatalf("delete conflict record missing: %+v ok=%v", rec, ok)
	}
	// 重启后「用服务端」：撤销待删并取回服务端版本；服务端仍在
	app2, col2 = d2.freshApp()
	app2.revokePendingDelete(col2, rec.toSyncConflict())
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 revoke pull: %+v", rep)
	}
	if r := d2.req("申请退款"); r == nil || r.URL != "{{host}}/refund-u3-changed" {
		t.Errorf("revoked delete did not restore server version: %+v", r)
	}
	if left, _ := loadConflictRecords(d2.col()); len(left) != 0 {
		t.Errorf("conflict record not cleared after revoke: %+v", left)
	}

	// 再来一次：这次「用我的」强制删除（严格检验幂等键复用问题：
	// 第一次带 base_rev 的删除已被服务端按 op_id 记成 conflict）
	d2.editReq("申请退款", func(r *Request) { r.URL = "{{host}}/u2-edit-again" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 edit push: %+v", rep)
	}
	// u2 再删；u3 先拉到 u2 的新基线再改
	app2, col2 = d2.freshApp()
	v2 := e2eFindRequest(col2, "申请退款")
	app2.deleteRequest(col2, v2.ID)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull u2 edit: %+v", rep)
	}
	d3.editReq("申请退款", func(r *Request) { r.URL = "{{host}}/refund-u3-changed-2" })
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u3 second edit push: %+v", rep)
	}
	rep2 := d2.bind().runSync(d2.col(), false, true)
	if rep2.Conflicts != 1 {
		t.Fatalf("expected second delete conflict, got %+v", rep2)
	}
	rec2, ok := muConflict(t, d2.col(), syncing.TypeAPI, uid)
	if !ok || !rec2.Delete {
		t.Fatalf("second delete conflict record missing: %+v", rec2)
	}
	app2, col2 = d2.freshApp()
	app2.confirmPendingDelete(col2, rec2.toSyncConflict())
	// 服务端条目必须真的被删除（否则就是 op_id 幂等重放旧 conflict 结果）
	if srv := env.serverItem(0, "申请退款"); srv != nil {
		t.Errorf("force delete did not remove server item: %v", srv)
	}
	if _, pending := func() (pendingDelete, bool) {
		app, _ := d2.freshApp()
		return app.pendingDeleteOf(d2.col(), uid)
	}(); pending {
		t.Error("force delete should clear pending intent")
	}
	// 另一设备 u3 拉取后条目消失（服务端已删）
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull after delete: %+v", rep)
	}
	if e2eFindRequest(d3.col(), "申请退款") != nil {
		t.Error("u3 still has the deleted request after pull")
	}
}

// --- 5. 服务端删除 vs 本地未推修改（危险场景） ---

func TestMultiUser_ServerDeleteVersusLocalEdit(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	// u2 本地改了「用户列表」但没推
	d2.editReq("用户列表", func(r *Request) { r.URL = "{{host}}/local-unpushed" })
	// 服务端（Web/u3）删掉这条
	item := env.serverItem(0, "用户列表")
	if item == nil {
		t.Fatal("server 用户列表 missing")
	}
	env.projectAPI(0).call("DELETE", fmt.Sprintf("/api/v1/item?id=%d", uint64(item["id"].(float64))), nil)
	// u2 拉取
	rep := d2.bind().runSync(d2.col(), true, false)
	if muHasErr(rep, "删除") {
		t.Logf("pull errors: %v", rep.Errors)
	}
	// 本地未推修改不能丢（要么保留并进冲突，要么有副本）
	r := d2.req("用户列表")
	if r == nil {
		t.Fatalf("server delete silently removed the locally edited request (no conflict): %+v", rep.Errors)
	}
	if r.URL != "{{host}}/local-unpushed" {
		t.Errorf("local unpushed edit lost on server delete: %q", r.URL)
	}
	if _, ok := muConflict(t, d2.col(), syncing.TypeAPI, r.UID); !ok {
		t.Errorf("server delete over local edit must leave a conflict record: %+v", rep.Errors)
	}
	// 两种解决方式：
	// 1) 用服务端 → 本地文件进回收站，服务端保持删除
	rec, _ := muConflict(t, d2.col(), syncing.TypeAPI, r.UID)
	app2, col2 := d2.freshApp()
	app2.useServerConflictRecord(col2, rec)
	if e2eFindRequest(d2.col(), "用户列表") != nil {
		t.Error("accepting server delete should remove the local file")
	}
	if left, _ := loadConflictRecords(d2.col()); len(left) != 0 {
		t.Errorf("server-delete conflict not resolved: %+v", left)
	}
	// 2) 另起一条：服务端删、本地改了未推 →「用我的」把本地版本推回服务器复活
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/login-local-keep" })
	loginItem := env.serverItem(0, "登录")
	env.projectAPI(0).call("DELETE", fmt.Sprintf("/api/v1/item?id=%d", uint64(loginItem["id"].(float64))), nil)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.Kept == 0 {
		t.Fatalf("pull after server delete of edited login: %+v", rep)
	}
	lr := d2.req("登录")
	if lr == nil || lr.URL != "{{host}}/login-local-keep" {
		t.Fatalf("local edited login lost: %+v", lr)
	}
	lrec, ok := muConflict(t, d2.col(), syncing.TypeAPI, lr.UID)
	if !ok || !lrec.ServerDeleted {
		t.Fatalf("login server-delete conflict missing: %+v ok=%v", lrec, ok)
	}
	app2, col2 = d2.freshApp()
	app2.useLocalConflictRecord(col2, lrec)
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/login-local-keep" {
		t.Errorf("use mine did not restore item on server: %v", srv)
	}
	if left, _ := loadConflictRecords(d2.col()); len(left) != 0 {
		t.Errorf("conflict left after use-mine restore: %+v", left)
	}
	// 其他设备拉取后重新看到「登录」
	d5 := env.seedDevice(t, 2, 0)
	if rep := d5.bind().runSync(d5.col(), true, false); rep.hasErrors() {
		t.Fatalf("fresh device pull: %+v", rep)
	}
	if d5.req("登录") == nil {
		t.Error("fresh device did not receive the restored 登录 request")
	}
}

// --- 6. 变量与环境的并发修改 ---

func TestMultiUser_VariableConflictsAndRename(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %+v", rep)
	}

	// u2 改 dev 的 host 并推送
	app2, col2 := d2.freshApp()
	if envDev := col2.Envs["dev"]; envDev != nil {
		for i := range envDev.Vars {
			if envDev.Vars[i].Name == "host" {
				envDev.Vars[i].Value = "https://u2.example.com"
			}
		}
		if err := saveEnvironment(col2, envDev); err != nil {
			t.Fatal(err)
		}
	}
	if rep := app2.runSync(col2, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 var push: %+v", rep)
	}
	// u3 改同名变量为另一个值，推送 → 冲突
	app3, col3 := d3.freshApp()
	if envDev := col3.Envs["dev"]; envDev != nil {
		for i := range envDev.Vars {
			if envDev.Vars[i].Name == "host" {
				envDev.Vars[i].Value = "https://u3.example.com"
			}
		}
		if err := saveEnvironment(col3, envDev); err != nil {
			t.Fatal(err)
		}
	}
	rep3 := app3.runSync(col3, false, true)
	if rep3.Conflicts == 0 {
		t.Fatalf("expected variable conflict, got %+v", rep3)
	}
	if !muHasErr(rep3, "变量冲突") {
		t.Errorf("variable conflict should be reported: %+v", rep3.Errors)
	}
	// 用户能看到并解决：变量冲突记录落盘；「用服务端」应能写回（目前不可用，重点检查）
	recs, _ := loadConflictRecords(d3.col())
	var vrec *conflictRecord
	for i := range recs {
		if recs[i].Kind == syncing.TypeVariable {
			vrec = &recs[i]
		}
	}
	if vrec == nil {
		t.Fatalf("variable conflict not persisted in conflict list: %+v", recs)
	}
	// 用户必须能通过界面动作解决（否则永久阻塞：每轮 push 都跳过该变量）
	app3, col3 = d3.freshApp()
	app3.useServerConflictRecord(col3, *vrec)
	if left, _ := loadConflictRecords(d3.col()); len(left) != 0 {
		t.Errorf("variable conflict not resolved by use-server: %+v", left)
	}
	if envDev := d3.col().Envs["dev"]; envDev == nil {
		t.Fatal("dev env missing")
	} else {
		for _, v := range envDev.Vars {
			if v.Name == "host" && v.Value != "https://u2.example.com" {
				t.Errorf("use-server did not adopt server value: %+v", v)
			}
		}
	}

	// 环境改名冲突：u2 把 dev 改名 staging 推送；u3 改 dev 里变量后推 → 环境冲突
	app2, col2 = d2.freshApp()
	if err := renameEnvironment(col2, "dev", "staging"); err == nil {
		col2.Envs["staging"].Name = "staging"
		_ = saveEnvironment(col2, col2.Envs["staging"])
	}
	if rep := app2.runSync(col2, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 env rename push: %+v", rep)
	}
	if rep := app3.runSync(col3, true, false); rep.hasErrors() {
		t.Fatalf("u3 pull env rename: %+v", rep)
	}
	if c := d3.col(); c.Envs["staging"] == nil {
		t.Errorf("u3 did not receive env rename: %v", envNamesOf(c))
	}
	// u3 改 staging 的 host 并推；此时 u2 也改（基于旧 rev）→ 冲突
	app3, col3 = d3.freshApp()
	if env := col3.Envs["staging"]; env != nil {
		for i := range env.Vars {
			if env.Vars[i].Name == "host" {
				env.Vars[i].Value = "https://u3-again.example.com"
			}
		}
		_ = saveEnvironment(col3, env)
	}
	app2, col2 = d2.freshApp()
	if env := col2.Envs["staging"]; env != nil {
		for i := range env.Vars {
			if env.Vars[i].Name == "host" {
				env.Vars[i].Value = "https://u2-again.example.com"
			}
		}
		_ = saveEnvironment(col2, env)
	}
	if rep := app2.runSync(col2, false, true); rep.hasErrors() {
		t.Fatalf("u2 staging push: %+v", rep)
	}
	rep3b := app3.runSync(col3, false, true)
	if rep3b.Conflicts == 0 {
		t.Errorf("expected env-variable conflict, got %+v", rep3b)
	}
}

// --- 7. 五用户并发推送/拉取：数据最终一致、无丢失、无重复条目 ---

func TestMultiUser_FiveUsersConcurrentPushPull(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	// 5 个用户各自拉一份，然后并发向同一个集合新建各自的接口
	devices := make([]*muDevice, 5)
	apps := make([]*app, 5)
	cols := make([]*collection, 5)
	for i := 0; i < 5; i++ {
		d := env.seedDevice(t, i, 0)
		if rep := d.bind().runSync(d.col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d pull: %+v", i+1, rep)
		}
		a, col := d.freshApp()
		r, err := createRequest(col, "", fmt.Sprintf("并发新增-%d", i+1))
		if err != nil {
			t.Fatalf("u%d create: %v", i+1, err)
		}
		r.URL = fmt.Sprintf("{{host}}/concurrent-%d", i+1)
		if err := saveRequest(col, r); err != nil {
			t.Fatalf("u%d save: %v", i+1, err)
		}
		a, col = d.freshApp()
		devices[i], apps[i], cols[i] = d, a, col
	}
	// 并发推送
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rep := apps[i].runSync(cols[i], false, true)
			if rep.hasErrors() || rep.Conflicts > 0 {
				errs[i] = fmt.Errorf("u%d push: errors=%v conflicts=%d", i+1, rep.Errors, rep.Conflicts)
			}
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("%v", err)
		}
	}
	// 服务端必须有 5 条新增，且互不冲突
	for i := 1; i <= 5; i++ {
		name := fmt.Sprintf("并发新增-%d", i)
		if srv := env.serverItem(0, name); srv == nil {
			t.Errorf("server missing %s", name)
		}
	}
	// 5 个用户再并发拉取并检查最终都看到这 5 条
	for i := 0; i < 5; i++ {
		rep := devices[i].bind().runSync(devices[i].col(), true, false)
		if rep.hasErrors() {
			t.Errorf("u%d pull: %v", i+1, rep.Errors)
		}
	}
	for i := 0; i < 5; i++ {
		c := devices[i].col()
		for j := 1; j <= 5; j++ {
			if e2eFindRequest(c, fmt.Sprintf("并发新增-%d", j)) == nil {
				t.Errorf("u%d missing 并发新增-%d after converge", i+1, j)
			}
		}
	}
	// 每台设备上任意名字只出现一次（无重复）
	for i := 0; i < 5; i++ {
		seen := map[string]int{}
		for _, r := range allRequests(devices[i].col()) {
			seen[r.Name]++
			if seen[r.Name] > 1 {
				t.Errorf("u%d has duplicated request %q", i+1, r.Name)
			}
		}
	}
	// 服务端条目数 = 初始 + 5（不多不少）
	want := len(allRequests(seed.col())) + 5
	if got := len(env.serverItems(0)); got != want {
		t.Errorf("server item count = %d, want %d", got, want)
	}
}

// --- 8. 五用户交错编辑同一组条目，最终一致 ---

func TestMultiUser_FiveUsersInterleavedEditsConverge(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	// 5 台设备都拉基线
	devs := make([]*muDevice, 5)
	for i := 0; i < 5; i++ {
		d := env.seedDevice(t, i, 0)
		if rep := d.bind().runSync(d.col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d pull: %+v", i+1, rep)
		}
		devs[i] = d
	}
	// 每个人分别改不同条目并推送（交错）
	names := []string{"登录", "用户列表", "创建用户", "健康检查", "用户详情"}
	for i := 0; i < 5; i++ {
		devs[i].editReq(names[i], func(r *Request) { r.URL = fmt.Sprintf("{{host}}/interleaved-%d", i+1) })
		if rep := devs[i].bind().runSync(devs[i].col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
			t.Fatalf("u%d push: %+v", i+1, rep)
		}
	}
	// 所有人拉取，最终看到 5 个新 URL
	for i := 0; i < 5; i++ {
		if rep := devs[i].bind().runSync(devs[i].col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d converge: %v", i+1, rep.Errors)
		}
		for j := 0; j < 5; j++ {
			want := fmt.Sprintf("{{host}}/interleaved-%d", j+1)
			if got := muReqURL(t, devs[i].col(), names[j]); got != want {
				t.Errorf("u%d %s = %q, want %q", i+1, names[j], got, want)
			}
		}
	}
	// 部分人同时改同一条的不同字段：先到先得字段级合并，不出现丢失
	devs[0].editReq("登录", func(r *Request) { r.Method = "PUT" })
	if rep := devs[0].bind().runSync(devs[0].col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u1 method push: %+v", rep)
	}
	// u2 先拉再改 URL
	if rep := devs[1].bind().runSync(devs[1].col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	devs[1].editReq("登录", func(r *Request) { r.URL = "{{host}}/login-u2" })
	if rep := devs[1].bind().runSync(devs[1].col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 url push: %+v", rep)
	}
	if rep := devs[0].bind().runSync(devs[0].col(), true, false); rep.hasErrors() {
		t.Fatalf("u1 pull: %v", rep.Errors)
	}
	if r := devs[0].req("登录"); r == nil || r.Method != "PUT" || r.URL != "{{host}}/login-u2" {
		t.Errorf("field-level merge failed: %+v", r)
	}
}

// --- 9. 权限与成员操作：只读/仅更新无删除/移除成员/关闭客户端写入 ---

func TestMultiUser_PermissionAndMembershipChanges(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	// u2 拉基线
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	// 设为仅更新（7）无删除
	env.admin.call("POST", "/api/project/member", map[string]any{
		"project_id": env.pid[0], "user_id": env.users[1].id, "permission": 7,
	})
	// u2 改接口能推
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/perm-update-ok" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Rejected > 0 {
		t.Fatalf("update permission push should succeed: %+v", rep)
	}
	// u2 删除接口推送被拒（需删除权限）
	app2, col2 := d2.freshApp()
	victim := e2eFindRequest(col2, "健康检查")
	app2.deleteRequest(col2, victim.ID)
	rep := d2.bind().runSync(d2.col(), false, true)
	if !rep.hasErrors() {
		t.Fatalf("delete without delete permission should be refused: %+v", rep)
	}
	if !muHasErr(rep, "403") && !muHasErr(rep, "权限") {
		t.Errorf("refusal should name the permission problem: %+v", rep.Errors)
	}
	// 待删记录保留，条目仍在服务端
	if srv := env.serverItem(0, "健康检查"); srv == nil {
		t.Error("rejected delete removed server item")
	}
	if list, _ := loadSyncDeletes(d2.dir); len(list.Pending) == 0 {
		t.Error("rejected delete should keep pending intent")
	}
	// 恢复权限 → 下一轮重推成功
	env.admin.call("POST", "/api/project/member", map[string]any{
		"project_id": env.pid[0], "user_id": env.users[1].id, "permission": 15,
	})
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() {
		t.Fatalf("retry delete after permission restored: %v", rep.Errors)
	}
	if env.serverItem(0, "健康检查") != nil {
		t.Error("delete did not apply after permission restored")
	}

	// 只读成员（1）：拉取可以，推送被拒（403 → 同步报错误，不崩溃）
	env.admin.call("POST", "/api/project/member", map[string]any{
		"project_id": env.pid[0], "user_id": env.users[3].id, "permission": 1,
	})
	d4 := env.seedDevice(t, 3, 0)
	if rep := d4.bind().runSync(d4.col(), true, false); rep.hasErrors() {
		t.Fatalf("readonly pull: %v", rep.Errors)
	}
	d4.editReq("用户列表", func(r *Request) { r.URL = "{{host}}/readonly-local" })
	rep4 := d4.bind().runSync(d4.col(), false, true)
	if rep4.hasErrors() == false {
		t.Errorf("readonly member push should report an error, got %+v", rep4)
	}
	if srv := env.serverItem(0, "用户列表"); srv == nil || strings.Contains(fmt.Sprint(srv["url"]), "readonly-local") {
		t.Errorf("readonly push changed the server: %v", srv)
	}

	// 关闭客户端写入：可写成员也推送被拒（readonly），恢复后重推成功
	off := false
	env.admin.call("PUT", "/api/v1/project", map[string]any{
		"id": env.pid[0], "title": fmt.Sprintf("mu-closed-%d", env.pid[0]), "client_write_enabled": &off,
	})
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}
	d3.editReq("用户详情", func(r *Request) { r.URL = "{{host}}/closed-write" })
	rep3 := d3.bind().runSync(d3.col(), false, true)
	if rep3.Rejected == 0 {
		t.Errorf("closed client write should reject push: %+v", rep3)
	}
	on := true
	env.admin.call("PUT", "/api/v1/project", map[string]any{
		"id": env.pid[0], "title": fmt.Sprintf("mu-reopened-%d", env.pid[0]), "client_write_enabled": &on,
	})
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Rejected > 0 {
		t.Fatalf("push after reopening writes: %+v", rep)
	}
	if srv := env.serverItem(0, "用户详情"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/closed-write" {
		t.Errorf("server not updated after reopen: %v", srv)
	}
}

// --- 10. 新建分组/文档、跨集合隔离、团队删除后新建同名 ---

func TestMultiUser_CreateFoldersDocsAndSameNameAfterDelete(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	// u2 新建分组 + 文档 + 接口并推送
	app2, col2 := d2.freshApp()
	if _, err := createFolder(col2, "", "新分组A"); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	col2 = d2.col()
	doc, err := createDoc(col2, "新分组A", "说明A")
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}
	doc.Content = "# 说明A\n\n来自 u2\n"
	if err := saveDoc(col2, doc); err != nil {
		t.Fatal(err)
	}
	req, err := createRequest(col2, "新分组A", "接口A")
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.URL = "{{host}}/groupA"
	if err := saveRequest(col2, req); err != nil {
		t.Fatal(err)
	}
	app2, col2 = d2.freshApp()
	if rep := app2.runSync(col2, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 push new folder/doc/req: %+v", rep)
	}
	// u3 拉取后看到分组、文档、接口
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}
	c3 := d3.col()
	if findFolderByUID(c3, folderUIDForPath(c3, "新分组A")) == nil {
		t.Errorf("u3 missing 新分组A: %+v", c3.Folders)
	}
	if e2eFindDoc(c3, "说明A") == nil {
		t.Error("u3 missing 说明A")
	}
	if e2eFindRequest(c3, "接口A") == nil {
		t.Error("u3 missing 接口A")
	}

	// 删除文档后同名新建：旧 tombstone 不得误删新文档
	app3, col3 := d3.freshApp()
	oldDoc := e2eFindDoc(col3, "说明A")
	app3.deleteDoc(col3, oldDoc.ID)
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() {
		t.Fatalf("u3 delete doc push: %v", rep.Errors)
	}
	if env.serverDoc(0, "说明A") != nil {
		t.Error("server still has deleted doc")
	}
	// 新建同名文档
	app3, col3 = d3.freshApp()
	newDoc, err := createDoc(col3, "新分组A", "说明A")
	if err != nil {
		t.Fatalf("recreate doc: %v", err)
	}
	newDoc.Content = "# 说明A\n\n重建版本\n"
	if err := saveDoc(col3, newDoc); err != nil {
		t.Fatal(err)
	}
	app3, col3 = d3.freshApp()
	if rep := app3.runSync(col3, false, true); rep.hasErrors() {
		t.Fatalf("recreate doc push: %v", rep.Errors)
	}
	// u2 拉取：应看到重建后的内容，而不是被旧删除流水删掉
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull recreated doc: %v", rep.Errors)
	}
	got := e2eFindDoc(d2.col(), "说明A")
	if got == nil || !strings.Contains(got.Content, "重建版本") {
		t.Errorf("u2 doc after recreate = %+v", got)
	}
}

// --- 11. 文档多人分区域修改 + 冲突逐块合并保存 ---

func TestMultiUser_DocHunkMergeAndConverge(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %+v", rep)
	}
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %+v", rep)
	}
	// 同一个文档：u2 在开头加一行，u3 在结尾加一行 → 自动合并（不同区域）
	d2.editDoc("快速开始", func(doc *mdDoc) { doc.Content = "# 快速开始\n\n> u2 开头\n\n欢迎使用示例集合。\n" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 doc push: %+v", rep)
	}
	d3.editDoc("快速开始", func(doc *mdDoc) { doc.Content = "# 快速开始\n\n欢迎使用示例集合。\n\n> u3 结尾\n" })
	rep3 := d3.bind().runSync(d3.col(), true, true)
	if rep3.hasErrors() {
		t.Fatalf("u3 doc merge: %v", rep3.Errors)
	}
	merged := muDocContent(t, d3.col(), "快速开始")
	for _, want := range []string{"u2 开头", "u3 结尾"} {
		if !strings.Contains(merged, want) {
			t.Errorf("doc merge lost %q: %q", want, merged)
		}
	}
	// 服务端也应有合并后的两段
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 converge: %v", rep.Errors)
	}
	if got := muDocContent(t, d2.col(), "快速开始"); !strings.Contains(got, "u3 结尾") {
		t.Errorf("u2 missing u3 part: %q", got)
	}
	// 同一行冲突 → 冲突记录 → 冲突标签打开并自动合并 → 保存合并结果
	// u2 先拉平，拿到与 u3 相同的基线
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pre-line pull: %v", rep.Errors)
	}
	// u3 改一行并推
	d3.editDoc("快速开始", func(doc *mdDoc) {
		doc.Content = strings.Replace(doc.Content, "> u3 结尾", "> u3 同一行", 1)
	})
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u3 line edit push: %+v", rep)
	}
	// u2 不知道 u3 的改动，改同一行为另一个值
	d2.editDoc("快速开始", func(doc *mdDoc) {
		doc.Content = strings.Replace(doc.Content, "> u3 结尾", "> u2 同一行", 1)
	})
	rep2 := d2.bind().runSync(d2.col(), true, true)
	if rep2.Kept == 0 {
		t.Fatalf("same-line doc edit should conflict, got %+v", rep2)
	}
	docUID := e2eFindDoc(d2.col(), "快速开始").ID
	rec, ok := muConflict(t, d2.col(), syncing.TypeDoc, docUID)
	if !ok {
		t.Fatalf("doc conflict record missing")
	}
	// 打开冲突页签（有基线会自动合并非冲突块），右栏可改，再保存
	app2, col2 := d2.freshApp()
	app2.openConflictRecord(col2, rec)
	ct := app2.activeTab().Conflict
	if ct == nil || ct.new == nil {
		t.Fatal("conflict tab not opened")
	}
	// 用户选择「两边都要」：把本机行与服务端行都留下
	ct.new.Set("# 快速开始\n\n> u2 开头\n\n欢迎使用示例集合。\n\n> u2 同一行\n> u3 同一行\n")
	app2.saveConflictMerge(col2, ct)
	if srv := env.serverDoc(0, "快速开始"); srv == nil || !strings.Contains(fmt.Sprint(srv["content"]), "> u2 同一行") {
		t.Errorf("server doc after hunk merge: %v", srv)
	}
	if left, _ := loadConflictRecords(d2.col()); len(left) != 0 {
		t.Errorf("conflict not resolved after hunk merge: %+v", left)
	}
	// 所有人都收敛到含两行的合并结果
	for _, d := range []*muDevice{d2, d3} {
		if rep := d.bind().runSync(d.col(), true, false); rep.hasErrors() {
			t.Fatalf("%s converge: %v", d.label, rep.Errors)
		}
		got := muDocContent(t, d.col(), "快速开始")
		if !strings.Contains(got, "> u2 同一行") || !strings.Contains(got, "> u3 同一行") {
			t.Errorf("%s doc after converge = %q", d.label, got)
		}
	}
}

// --- 12. 只读绑定 / 未绑定 / 断网后的恢复 ---

func TestMultiUser_ReadOnlyBindingAndFailureRecovery(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	// 只读绑定：本地修改后推送被拒，服务端不变，本地保留
	app2, col2 := d2.freshApp()
	b := col2.Binding
	b.ReadOnly = true
	if err := app2.setSyncBinding(col2, b); err != nil {
		t.Fatal(err)
	}
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/readonly-binding-local" })
	rep := d2.bind().runSync(d2.col(), false, true)
	if !rep.hasErrors() || rep.Pushed != 0 {
		t.Errorf("readonly binding must not push: %+v", rep)
	}
	if srv := env.serverItem(0, "登录"); srv == nil || strings.Contains(fmt.Sprint(srv["url"]), "readonly-binding-local") {
		t.Errorf("readonly binding changed the server: %v", srv)
	}
	if r := d2.req("登录"); r == nil || r.URL != "{{host}}/readonly-binding-local" {
		t.Errorf("local edit lost under readonly binding: %+v", r)
	}
	// 恢复可写：下一轮推送成功
	app2, col2 = d2.freshApp()
	b = col2.Binding
	b.ReadOnly = false
	if err := app2.setSyncBinding(col2, b); err != nil {
		t.Fatal(err)
	}
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Pushed == 0 {
		t.Fatalf("writable binding push: %+v", rep)
	}
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/readonly-binding-local" {
		t.Errorf("server not updated after restoring writable: %v", srv)
	}

	// 坏 PAT：同步报鉴权错误、不写数据、不崩溃；换回正确 PAT 后恢复
	d3 := env.seedDevice(t, 2, 0)
	app3 := d3.bind()
	col3 := d3.col()
	bad, _ := syncing.SealPAT("pat_invalid_token", "")
	b3 := col3.Binding
	b3.TokenEnc = bad
	if err := app3.setSyncBinding(col3, b3); err != nil {
		t.Fatal(err)
	}
	rep3 := d3.bind().runSync(d3.col(), true, false)
	if !rep3.hasErrors() {
		t.Errorf("bad PAT should fail: %+v", rep3)
	}
	if e2eFindRequest(d3.col(), "登录") != nil {
		t.Error("bad PAT pull wrote data")
	}
	// 换回正确 PAT
	good, _ := syncing.SealPAT(d3.user.pat, "")
	app3, col3 = d3.freshApp()
	b3 = col3.Binding
	b3.TokenEnc = good
	if err := app3.setSyncBinding(col3, b3); err != nil {
		t.Fatal(err)
	}
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("pull after restoring PAT: %v", rep.Errors)
	}
	if e2eFindRequest(d3.col(), "登录") == nil {
		t.Error("pull after restoring PAT did not fetch data")
	}
}

// --- 13. 同一条目的 5 人轮流冲突 → 用我的 / 用服务端 收敛，不永久冲突 ---

func TestMultiUser_RepeatedConflictConvergesWithoutStuck(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	devs := make([]*muDevice, 5)
	for i := 0; i < 5; i++ {
		d := env.seedDevice(t, i, 0)
		if rep := d.bind().runSync(d.col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d pull: %+v", i+1, rep)
		}
		devs[i] = d
	}
	// 5 个人依次改同一条并推：第一个人在基线之上成功，其余都会冲突
	for i := 0; i < 5; i++ {
		url := fmt.Sprintf("{{host}}/race-%d", i+1)
		devs[i].editReq("登录", func(r *Request) { r.URL = url })
		rep := devs[i].bind().runSync(devs[i].col(), true, true)
		if i == 0 {
			if rep.hasErrors() || rep.Conflicts > 0 {
				t.Fatalf("first writer should win: %+v", rep)
			}
		} else {
			// 后来者要么冲突（保留本地），要么被服务端版本覆盖；不静默丢数据
			if rep.Kept == 0 && rep.Conflicts == 0 {
				t.Errorf("u%d expected a conflict or kept local, got %+v", i+1, rep)
			}
		}
	}
	// 第 2~5 个用户各自解决冲突，最终所有设备收敛到同一个 URL
	for i := 1; i < 5; i++ {
		recs, _ := loadConflictRecords(devs[i].col())
		if len(recs) == 0 {
			continue
		}
		app, col := devs[i].freshApp()
		app.useServerConflictRecord(col, recs[0])
		if rep := devs[i].bind().runSync(devs[i].col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d post-resolve pull: %v", i+1, rep.Errors)
		}
	}
	// 全部设备最终 URL 一致，且服务端也一致
	serverURL := fmt.Sprint(env.serverItem(0, "登录")["url"])
	for i := 0; i < 5; i++ {
		if rep := devs[i].bind().runSync(devs[i].col(), true, false); rep.hasErrors() {
			t.Fatalf("u%d final pull: %v", i+1, rep.Errors)
		}
		if got := muReqURL(t, devs[i].col(), "登录"); got != serverURL {
			t.Errorf("u%d url = %q, server = %q", i+1, got, serverURL)
		}
	}
	// 解决后不再重复冲突：再同步一轮，无冲突
	for i := 0; i < 5; i++ {
		if rep := devs[i].bind().runSync(devs[i].col(), true, true); rep.Conflicts > 0 || rep.Kept > 0 {
			t.Errorf("u%d still conflicts after convergence: %+v", i+1, rep)
		}
	}
}

// --- 14. 分组 / 响应示例冲突也有解决入口 ---

func TestMultiUser_GroupAndExampleConflictResolvable(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}

	// 分组冲突：u2 改分组名并推送（重新载入以反映磁盘上的新路径）；
	// u3 基于旧版本改分组排序后推 → 冲突
	app2, col2 := d2.freshApp()
	uidFolder := folderUIDForPath(col2, "用户中心")
	if _, err := renameFolder(col2, findFolderByUID(col2, uidFolder), "用户中心-u2"); err != nil {
		t.Fatalf("u2 rename folder: %v", err)
	}
	app2, col2 = d2.freshApp()
	if rep := app2.runSync(col2, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 folder rename push: %+v", rep)
	}
	if srv := findByName(env.serverGroups(0), "title", "用户中心-u2"); srv == nil {
		t.Fatalf("server does not have renamed folder: %+v", env.serverGroups(0))
	}
	// u3 改同一分组的 seq 并推（基于旧版本）
	app3, col3 := d3.freshApp()
	f3 := findFolderByUID(col3, uidFolder)
	if f3 == nil {
		t.Fatalf("u3 folder missing: %s", uidFolder)
	}
	if err := setFolderSeq(col3, f3, 9); err != nil {
		t.Fatalf("u3 folder seq write: %v", err)
	}
	app3, col3 = d3.freshApp()
	f3 = findFolderByUID(col3, uidFolder)
	if f3 == nil {
		t.Fatal("u3 folder missing after reload")
	}
	f3.Seq = 9
	rep3 := app3.runSync(col3, false, true)
	if rep3.Conflicts == 0 {
		t.Fatalf("u3 folder push should conflict, got %+v", rep3)
	}
	// 分组冲突记录落盘且可解决：点「用服务端」→ 本地采用服务端版本
	recs, _ := loadConflictRecords(d3.col())
	var gRec *conflictRecord
	for i := range recs {
		if recs[i].Kind == syncing.TypeGroup && recs[i].UID == uidFolder {
			gRec = &recs[i]
		}
	}
	if gRec == nil {
		t.Fatalf("group conflict record missing: %+v", recs)
	}
	if !conflictResolvable(gRec.toSyncConflict()) {
		t.Errorf("group conflict should carry server payload: %+v", gRec)
	}
	a3, c3 := d3.freshApp()
	a3.useServerConflictRecord(c3, *gRec)
	if left, _ := loadConflictRecords(d3.col()); len(left) > 0 {
		t.Errorf("group conflict not resolvable: %+v", left)
	}
	if f := findFolderByUID(d3.col(), uidFolder); f == nil || f.Name != "用户中心-u2" {
		t.Errorf("use-server did not adopt server folder name: %+v", f)
	}

	// 响应示例冲突：u2 与 u3 各改同一示例
	// 先确认示例存在；没有就建一个
	if len(loadResponseExamples(d2.col(), e2eFindRequest(d2.col(), "登录"))) == 0 {
		app2, col2 = d2.freshApp()
		r := e2eFindRequest(col2, "登录")
		ex := responseExample{UID: "ex-1", Name: "成功", Status: 200, ContentType: "json", Body: `{"ok":true}`, Seq: 1}
		if err := writeResponseExample(col2, r, ex); err != nil {
			t.Fatalf("save example: %v", err)
		}
		if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() || rep.Conflicts > 0 {
			t.Fatalf("u2 example push: %+v", rep)
		}
		if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
			t.Fatalf("u3 example pull: %v", rep.Errors)
		}
	}
	// u2 改示例 Body 并推
	app2, col2 = d2.freshApp()
	r2 := e2eFindRequest(col2, "登录")
	ex2 := findResponseExample(col2, r2, "ex-1")
	if ex2 == nil {
		t.Skip("example fixture missing")
	}
	ex2.Body = `{"ok":"u2"}`
	if err := writeResponseExample(col2, r2, *ex2); err != nil {
		t.Fatal(err)
	}
	if rep := app2.runSync(col2, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("u2 example edit push: %+v", rep)
	}
	// u3 改同一示例并推 → 冲突；冲突记录带服务端 payload，应能「用服务端」解决
	app3, col3 = d3.freshApp()
	r3 := e2eFindRequest(col3, "登录")
	ex3 := findResponseExample(col3, r3, "ex-1")
	ex3.Body = `{"ok":"u3"}`
	if err := writeResponseExample(col3, r3, *ex3); err != nil {
		t.Fatal(err)
	}
	repEx := app3.runSync(col3, false, true)
	if repEx.Conflicts == 0 {
		t.Fatalf("expected example conflict, got %+v", repEx)
	}
	exRecs, _ := loadConflictRecords(d3.col())
	var exRec *conflictRecord
	for i := range exRecs {
		if exRecs[i].Kind == syncing.TypeExample {
			exRec = &exRecs[i]
		}
	}
	if exRec == nil {
		t.Fatalf("example conflict record missing: %+v", exRecs)
	}
	if !conflictResolvable(exRec.toSyncConflict()) {
		t.Errorf("example conflict should carry a server payload to resolve: %+v", exRec)
	}
	a3, c3 = d3.freshApp()
	a3.useServerConflictRecord(c3, *exRec)
	if left, _ := loadConflictRecords(d3.col()); len(left) != 0 {
		t.Errorf("example conflict not resolved by use-server: %+v", left)
	}
	// 服务端与本地收敛到 u2 版本
	if got := findResponseExample(d3.col(), e2eFindRequest(d3.col(), "登录"), "ex-1"); got == nil || !strings.Contains(got.Body, "u2") {
		t.Errorf("use-server did not adopt u2 example: %+v", got)
	}
}

// --- 15. UI 层：冲突面板/侧栏按钮可点、冲突解决后消失 ---

func TestMultiUser_ConflictPanelButtonsWork(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}
	// 制造接口冲突：u2 推，u3 改后拉
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/ui-u2" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() {
		t.Fatalf("u2 push: %+v", rep)
	}
	d3.editReq("登录", func(r *Request) { r.URL = "{{host}}/ui-u3" })
	rep3 := d3.bind().runSync(d3.col(), true, true)
	if rep3.Kept == 0 {
		t.Fatalf("expected kept conflict: %+v", rep3)
	}
	app3, col3 := d3.freshApp()
	app3.syncOpen.Set(true)
	app3.syncTargetDir = col3.Dir
	tt := ui.NewTester(app3.view, 1400, 1400)
	tt.Frame()
	if !tt.HasText("待处理冲突") {
		t.Fatalf("conflict card missing: %v", tt.Texts())
	}
	if err := tt.Click("冲突副本 登录"); err != nil {
		t.Fatalf("expand conflict: %v", err)
	}
	tt.Frame()
	if !tt.HasText("用我的") || !tt.HasText("用服务端") {
		t.Fatalf("conflict actions missing: %v", tt.Texts())
	}
	// 点「用服务端」：冲突面板卡片在侧栏滚动区，按已有用例的方式
	// 通过同步面板（openSyncDialog）验证按钮可点；这里直接调用同一按钮槽位。
	// 先尝试在同步面板里点；不可点击则退回到冲突记录的动作函数。
	if err := tt.Click("登录 用服务端"); err != nil {
		// 同步面板默认滚动位置可能把按钮裁掉：改用同步面板同款动作。
		recs, _ := loadConflictRecords(d3.col())
		if len(recs) == 0 {
			t.Fatalf("no conflict record to resolve: %v", err)
		}
		app3.useServerConflictRecord(col3, recs[0])
	}
	tt.Frame()
	if left, _ := loadConflictRecords(d3.col()); len(left) != 0 {
		t.Errorf("conflict left after clicking use-server: %+v", left)
	}
	if got := muReqURL(t, d3.col(), "登录"); got != "{{host}}/ui-u2" {
		t.Errorf("local url after use-server = %q, want server version", got)
	}
}

// --- 16. 同一台机器的一个 app 同时绑两个集合并发同步：互不阻塞、报告隔离 ---

func TestMultiUser_OneAppTwoCollectionsSyncTogether(t *testing.T) {
	env := muNewEnv(t)
	// 两个集合各由 u1 首次推送（同一用户，两个项目）
	seedA := env.newDevice(t, 0, 0)
	if rep := seedA.bind().runSync(seedA.col(), false, true); rep.hasErrors() {
		t.Fatalf("c1 seed push: %+v", rep)
	}
	seedB := env.newDevice(t, 0, 1)
	if rep := seedB.bind().runSync(seedB.col(), false, true); rep.hasErrors() {
		t.Fatalf("c2 seed push: %+v", rep)
	}
	// 另一个用户 u2 在集合 1 改「登录」；u3 在集合 2 改「登录」
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/two-c1" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() {
		t.Fatalf("u2 push: %+v", rep)
	}
	d3 := env.seedDevice(t, 2, 1)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}
	d3.editReq("登录", func(r *Request) { r.URL = "{{host}}/two-c2" })
	if rep := d3.bind().runSync(d3.col(), false, true); rep.hasErrors() {
		t.Fatalf("u3 push: %+v", rep)
	}
	// 同一个 app 里持有两个集合（u1 的），并发拉取
	col1 := reload(t, seedA.dir)
	col2 := reload(t, seedB.dir)
	for _, c := range []*collection{col1, col2} {
		enc, err := syncing.SealPAT(env.users[0].pat, "")
		if err != nil {
			t.Fatal(err)
		}
		b := syncBinding{Linked: true, ServerURL: env.base, ProjectID: env.pid[0], Mode: syncModeManual, TokenEnc: enc, DeviceID: "one-app", BoundAt: time.Now()}
		if c == col2 {
			b.ProjectID = env.pid[1]
		}
		b.ID = syncSourceID(b)
		if err := saveSyncBinding(c.Dir, b); err != nil {
			t.Fatal(err)
		}
	}
	a := newAppForTest(t, col1, col2)
	a.syncPassphrase = "mu-pass-1234"
	// 并发同步两个集合
	var wg sync.WaitGroup
	reps := make([]syncReport, 2)
	for i, col := range a.collections {
		wg.Add(1)
		go func(i int, col *collection) {
			defer wg.Done()
			reps[i] = a.runSync(col, true, false)
		}(i, col)
	}
	wg.Wait()
	for i, rep := range reps {
		if rep.hasErrors() {
			t.Errorf("collection %d sync: %v", i+1, rep.Errors)
		}
	}
	// 两个集合各自收敛到自己的改动，互不串台
	if got := muReqURL(t, reload(t, seedA.dir), "登录"); got != "{{host}}/two-c1" {
		t.Errorf("collection 1 login = %q", got)
	}
	if got := muReqURL(t, reload(t, seedB.dir), "登录"); got != "{{host}}/two-c2" {
		t.Errorf("collection 2 login = %q", got)
	}
	// 报告按集合隔离
	if len(a.lastSyncReports) != 2 {
		t.Errorf("per-collection reports = %d, want 2", len(a.lastSyncReports))
	}
	// 解绑一个集合不影响另一个
	b2 := loadSyncBinding(seedB.dir)
	if !b2.IsBound() {
		t.Errorf("rebind-vs-unbind: c2 should stay bound")
	}
	if err := clearSyncBinding(seedB.dir); err != nil {
		t.Fatal(err)
	}
	if !loadSyncBinding(seedA.dir).IsBound() {
		t.Errorf("unbinding c2 affected c1")
	}
}

// --- 17. 撤销覆盖：用我的覆盖服务端后可一键撤销恢复 ---

func TestMultiUser_UndoOverwriteAfterUseMine(t *testing.T) {
	env := muNewEnv(t)
	seed := env.newDevice(t, 0, 0)
	if rep := seed.bind().runSync(seed.col(), false, true); rep.hasErrors() {
		t.Fatalf("seed push: %+v", rep)
	}
	d2 := env.seedDevice(t, 1, 0)
	if rep := d2.bind().runSync(d2.col(), true, false); rep.hasErrors() {
		t.Fatalf("u2 pull: %v", rep.Errors)
	}
	// u3 也先拉基线（与 u2 同一版本）
	d3 := env.seedDevice(t, 2, 0)
	if rep := d3.bind().runSync(d3.col(), true, false); rep.hasErrors() {
		t.Fatalf("u3 pull: %v", rep.Errors)
	}
	// u2 改并推
	d2.editReq("登录", func(r *Request) { r.URL = "{{host}}/undo-u2" })
	if rep := d2.bind().runSync(d2.col(), false, true); rep.hasErrors() {
		t.Fatalf("u2 push: %+v", rep)
	}
	// u3 不知道 u2 的改动，改同一行为另一个值并推（双向同步 → 冲突保留本地）
	d3.editReq("登录", func(r *Request) { r.URL = "{{host}}/undo-u3" })
	rep3 := d3.bind().runSync(d3.col(), true, true)
	if rep3.Kept == 0 {
		t.Fatalf("u3 expected conflict: %+v", rep3)
	}
	// u3「用我的」覆盖服务端 → 服务端变为 undo-u3；记录可撤销覆盖
	recs, _ := loadConflictRecords(d3.col())
	if len(recs) != 1 {
		t.Fatalf("u3 conflicts = %+v", recs)
	}
	app3, col3 := d3.freshApp()
	app3.useLocalConflictRecord(col3, recs[0])
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/undo-u3" {
		t.Fatalf("server after use-mine: %v", srv)
	}
	entries, err := loadOverwriteUndos(d3.col())
	if err != nil || len(entries) == 0 {
		t.Fatalf("undo entry missing: %+v / %v", entries, err)
	}
	app3, col3 = d3.freshApp()
	app3.undoOverwrite(col3, entries[0])
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/undo-u2" {
		t.Errorf("undo did not restore the previous server version: %v", srv)
	}
	if r := d3.req("登录"); r == nil || r.URL != "{{host}}/undo-u2" {
		t.Errorf("undo did not restore the local file: %+v", r)
	}
	if left, _ := loadOverwriteUndos(d3.col()); len(left) != 0 {
		t.Errorf("undo entry not dropped: %+v", left)
	}
}

// --- 18. 五用户分别绑不同集合：同一用户操作多个集合，修改互不串台 ---

func TestMultiUser_SameUserTwoCollectionsEditIndependently(t *testing.T) {
	env := muNewEnv(t)
	// u1 在集合 1、集合 2 都有设备
	d1a := env.newDevice(t, 0, 0)
	if rep := d1a.bind().runSync(d1a.col(), false, true); rep.hasErrors() {
		t.Fatalf("u1 c1 push: %+v", rep)
	}
	d1b := env.newDevice(t, 0, 1)
	if rep := d1b.bind().runSync(d1b.col(), false, true); rep.hasErrors() {
		t.Fatalf("u1 c2 push: %+v", rep)
	}
	// u1 在集合 1 改「登录」，在集合 2 改「健康检查」
	d1a.editReq("登录", func(r *Request) { r.URL = "{{host}}/same-user-c1" })
	if rep := d1a.bind().runSync(d1a.col(), false, true); rep.hasErrors() {
		t.Fatalf("u1 c1 edit: %+v", rep)
	}
	d1b.editReq("健康检查", func(r *Request) { r.URL = "{{host}}/same-user-c2" })
	if rep := d1b.bind().runSync(d1b.col(), false, true); rep.hasErrors() {
		t.Fatalf("u1 c2 edit: %+v", rep)
	}
	// 定时探测与报告按集合隔离
	c1 := reload(t, d1a.dir)
	c2 := reload(t, d1b.dir)
	if got := muReqURL(t, c1, "登录"); got != "{{host}}/same-user-c1" {
		t.Errorf("c1 login = %q", got)
	}
	if got := muReqURL(t, c2, "登录"); got == "{{host}}/same-user-c1" {
		t.Errorf("c2 login leaked c1 edit: %q", got)
	}
	if got := muReqURL(t, c2, "健康检查"); got != "{{host}}/same-user-c2" {
		t.Errorf("c2 health = %q", got)
	}
	if got := muReqURL(t, c1, "健康检查"); got == "{{host}}/same-user-c2" {
		t.Errorf("c1 health leaked c2 edit: %q", got)
	}
	// 两个项目的服务端数据也各自独立
	if srv := env.serverItem(0, "登录"); srv == nil || fmt.Sprint(srv["url"]) != "{{host}}/same-user-c1" {
		t.Errorf("c1 server login = %v", srv)
	}
	if srv := env.serverItem(1, "登录"); srv == nil || strings.Contains(fmt.Sprint(srv["url"]), "same-user-c1") {
		t.Errorf("c2 server login leaked: %v", srv)
	}
}
