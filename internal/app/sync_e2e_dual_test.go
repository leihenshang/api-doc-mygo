package app

// 双设备真实服务端 E2E：两个 app 实例、两个集合目录、两个设备 id，对同一项目做
// 「首次推送 → 首次拉取 → 增量 → 冲突保留本地 → 选边收敛 → 删除传播 → 反向增量」
// 的完整链路。默认跳过，需要一台本地 api-doc-go 服务端：
//
//	SYNC_E2E=1 SYNC_E2E_SERVER=http://127.0.0.1:9090 go test ./internal/app -run TestSyncE2EDualDeviceLiveServer -v
//
// 两台设备共用同一台机器上的密钥库（XDG_CONFIG_HOME），但用不同的集合目录、
// 不同的 deviceID 与不同的 PAT，因此除密钥库以外没有任何共享状态：绑定、游标、
// 基线、冲突记录、待删清单都落在各自集合目录里。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// dualE2EPassphrase 是两台设备的同步口令：secret 变量用它加密上传，另一台设备
// 用同一口令解密，否则拉取只能拿到密文占位。
const dualE2EPassphrase = "e2e-dual-passphrase"

// dualDevice 是一台「机器」：一个集合目录 + 一个设备 id + 一个 PAT。
type dualDevice struct {
	t        *testing.T
	label    string
	dir      string
	deviceID string
	pat      string
}

// fresh 每次都重新读集合、重新建 app，等价于用户关掉再打开客户端：跨轮真正
// 存活的状态（绑定、基线、冲突记录、待删清单）只在磁盘上。
func (d *dualDevice) fresh() (*app, *collection) {
	d.t.Helper()
	dropCollectionCache(d.dir)
	col, err := loadCollection(d.dir)
	if err != nil {
		d.t.Fatalf("[%s] 读取集合失败：%v", d.label, err)
	}
	a := newApp([]*collection{col})
	a.syncPassphrase = dualE2EPassphrase
	a.prefs.SyncDeviceID = d.deviceID
	a.prefs.SyncDeviceName = d.label
	return a, a.collections[0]
}

// bind 把设备绑到项目上（写各自目录下的 .sync.json）。
func (d *dualDevice) bind(base string, pid uint64) {
	d.t.Helper()
	a, col := d.fresh()
	enc, err := syncing.SealPAT(d.pat, "")
	if err != nil {
		d.t.Fatalf("[%s] 密封 PAT 失败：%v", d.label, err)
	}
	b := syncBinding{
		Linked: true, ServerURL: base, ProjectID: pid, Mode: syncModeManual,
		TokenEnc: enc, DeviceID: d.deviceID, BoundAt: time.Now(),
	}
	b.ID = syncSourceID(b)
	if err := a.setSyncBinding(col, b); err != nil {
		d.t.Fatalf("[%s] 绑定失败：%v", d.label, err)
	}
}

// editURL 改本机一条接口的 URL 并保存，返回持有该树的 app，调用方接着同步。
func (d *dualDevice) editURL(name, url string) (*app, *collection) {
	d.t.Helper()
	a, col := d.fresh()
	r := e2eFindRequest(col, name)
	if r == nil {
		d.t.Fatalf("[%s] 找不到接口 %q", d.label, name)
	}
	r.URL = url
	if err := saveRequest(col, r); err != nil {
		d.t.Fatalf("[%s] 保存接口 %q 失败：%v", d.label, name, err)
	}
	return a, col
}

func (d *dualDevice) request(name string) *Request {
	d.t.Helper()
	return e2eFindRequest(reload(d.t, d.dir), name)
}

// sync 用新 app 跑一轮拉/推。
func (d *dualDevice) sync(pull, push bool) syncReport {
	d.t.Helper()
	a, col := d.fresh()
	return a.runSync(col, pull, push)
}

// emptyCollectionDir 造一个只有 opencollection.yml 的集合目录：一台从没同步过
// 的新机器，第一次拉取要把服务端内容全部长出来。
func emptyCollectionDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "collection")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建空集合目录失败：%v", err)
	}
	manifest := fmt.Sprintf("info:\n    name: %s\nmeta:\n    uid: %s\nopencollection: 1.0.0\n",
		name, newPackageUID("collection"))
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("写 opencollection.yml 失败：%v", err)
	}
	return dir
}

// requestSnapshot 记下本机所有接口的「名字 → 方法 + URL」，用来断言一轮拉取
// 没有改动任何内容。
func requestSnapshot(col *collection) map[string]string {
	out := map[string]string{}
	for _, r := range allRequests(col) {
		out[r.Name] = r.Method + " " + r.URL
	}
	return out
}

func findConflictRecord(t *testing.T, col *collection, kind, uid string) (conflictRecord, bool) {
	t.Helper()
	recs, err := loadConflictRecords(col)
	if err != nil {
		t.Fatalf("读取冲突记录失败：%v", err)
	}
	for _, r := range recs {
		if r.Kind == kind && r.UID == uid {
			return r, true
		}
	}
	return conflictRecord{}, false
}

func serverItemByName(t *testing.T, api *e2eAPI, pid uint64, name string) map[string]any {
	t.Helper()
	items := api.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	return findByName(items, "api_name", name)
}

// TestSyncE2EDualDeviceLiveServer 是双设备真实服务端 E2E。默认跳过。
func TestSyncE2EDualDeviceLiveServer(t *testing.T) {
	if os.Getenv("SYNC_E2E") == "" {
		t.Skip("设 SYNC_E2E=1 并启动本地 api-doc-go 服务端后再跑（见文件头注释）")
	}
	base := strings.TrimRight(getenvDefault("SYNC_E2E_SERVER", "http://127.0.0.1:9090"), "/")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // 两机共用这台机器的密钥库，集合目录仍各自独立

	admin := &e2eAPI{t: t, base: base}
	health := admin.call("GET", "/api/health", nil).(map[string]any)
	if health["status"] != "ok" {
		t.Fatalf("[D00] health = %v", health)
	}
	login := admin.call("POST", "/api/v1/user/login", map[string]any{
		"name": getenvDefault("SYNC_E2E_ADMIN", "admin"),
		"pwd":  getenvDefault("SYNC_E2E_PASSWORD", "admin123"),
	}).(map[string]any)
	admin.token = login["token"].(string)

	title := fmt.Sprintf("sync-e2e-dual-%d", time.Now().UnixNano())
	project := admin.call("POST", "/api/v1/project", map[string]any{"title": title, "type": ""}).(map[string]any)
	pid := uint64(project["id"].(float64))
	patA := admin.call("POST", "/api/v1/user/token", map[string]any{"name": "sync-e2e-A", "days": 1}).(map[string]any)["token"].(string)
	patB := admin.call("POST", "/api/v1/user/token", map[string]any{"name": "sync-e2e-B", "days": 1}).(map[string]any)["token"].(string)

	// 设备 A：本地已经有一份示例集合，是这次协作的起点。
	dirA := copyDemoCollection(t)
	randomizeCollectionUIDs(t, dirA)
	if _, err := loadCollection(dirA); err != nil {
		t.Fatalf("[D00] 载入设备 A 集合失败：%v", err)
	}
	devA := &dualDevice{t: t, label: "device-A", dir: dirA, deviceID: "e2e-dual-device-a", pat: patA}
	// 设备 B：全新的空集合目录，第一次交互就是拉取。
	dirB := emptyCollectionDir(t, "设备B")
	devB := &dualDevice{t: t, label: "device-B", dir: dirB, deviceID: "e2e-dual-device-b", pat: patB}
	if _, err := loadCollection(dirB); err != nil {
		t.Fatalf("[D00] 载入设备 B 空集合失败：%v", err)
	}

	devA.bind(base, pid)
	devB.bind(base, pid)

	// D01 设备 A 首次推送：示例集合全部上云。
	pushA := devA.sync(false, true)
	if pushA.hasErrors() || pushA.Pushed == 0 {
		t.Fatalf("[D01] 设备 A 首次推送失败：errors=%v pushed=%d", pushA.Errors, pushA.Pushed)
	}
	colA := reload(t, dirA)
	if got := len(admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)); got != len(allRequests(colA)) {
		t.Fatalf("[D01] 服务端接口 %d 条，设备 A 本地 %d 条", got, len(allRequests(colA)))
	}
	t.Logf("[D01] PASS pushed=%d apis=%d docs=%d", pushA.Pushed, len(allRequests(colA)), len(allDocs(colA)))

	// D02 设备 B 首次拉取：空目录长出整棵树。
	pullB := devB.sync(true, false)
	if pullB.hasErrors() || pullB.Pulled == 0 {
		t.Fatalf("[D02] 设备 B 首次拉取失败：errors=%v pulled=%d", pullB.Errors, pullB.Pulled)
	}
	colB := reload(t, dirB)
	reqsA, reqsB := allRequests(colA), allRequests(colB)
	if len(reqsB) != len(reqsA) {
		t.Fatalf("[D02] 设备 B 拉到 %d 条接口，设备 A 有 %d 条", len(reqsB), len(reqsA))
	}
	flat := 0
	for _, ra := range reqsA {
		rb := e2eFindRequest(colB, ra.Name)
		if rb == nil {
			t.Errorf("[D02] 设备 B 缺少接口 %q", ra.Name)
			continue
		}
		if rb.UID != ra.UID {
			t.Errorf("[D02] %q 的 uid 不一致：B=%s A=%s", ra.Name, rb.UID, ra.UID)
		}
		if rb.Method != ra.Method || rb.URL != ra.URL {
			t.Errorf("[D02] %q 内容不一致：B=%s %s A=%s %s", ra.Name, rb.Method, rb.URL, ra.Method, ra.URL)
		}
		if rb.Folder != ra.Folder {
			// 分组必须先在服务端落地、再被接口/子分组按 group_uid 找到：拉取循环
			// 若仍拿着未刷新的集合树，整棵树会被拉平到集合根目录。
			flat++
			t.Errorf("[D02] %q 所在分组不一致：B=%q A=%q", ra.Name, rb.Folder, ra.Folder)
		}
	}
	if len(allDocs(colB)) != len(allDocs(colA)) {
		t.Errorf("[D02] 设备 B 拉到 %d 篇文档，设备 A 有 %d 篇", len(allDocs(colB)), len(allDocs(colA)))
	}
	// secret 变量跨设备：A 用同步口令加密上传，B 用同一口令解密。
	if env := colB.Envs["dev"]; env == nil {
		t.Errorf("[D02] 设备 B 没有拉到 dev 环境（got %v）", envNamesOf(colB))
	} else if env.Secrets["token"] != "demo-token-9f3c" {
		t.Errorf("[D02] 设备 B 的 secret token = %q，期望解密回 demo-token-9f3c", env.Secrets["token"])
	}
	if flat == 0 {
		t.Logf("[D02] PASS pulled=%d applied=%d apis=%d docs=%d envs=%v", pullB.Pulled, pullB.Applied, len(reqsB), len(allDocs(colB)), envNamesOf(colB))
	} else {
		t.Logf("[D02] pulled=%d applied=%d apis=%d docs=%d envs=%v（%d 条接口分组层级不对）", pullB.Pulled, pullB.Applied, len(reqsB), len(allDocs(colB)), envNamesOf(colB), flat)
	}

	// D03 设备 B 首次推送：内容与服务器一致，只能产生幂等写入，不能改内容；
	// 设备 A 随后拉取不应发生任何内容变化。
	pushB := devB.sync(false, true)
	if pushB.hasErrors() || pushB.Conflicts > 0 {
		t.Fatalf("[D03] 设备 B 首次推送出错：errors=%v pushed=%d conflicts=%d", pushB.Errors, pushB.Pushed, pushB.Conflicts)
	}
	beforeA := requestSnapshot(reload(t, dirA))
	pullA := devA.sync(true, false)
	if pullA.hasErrors() || pullA.Conflicts > 0 || pullA.Kept > 0 {
		t.Fatalf("[D03] 设备 A 回拉出错：errors=%v conflicts=%d kept=%d", pullA.Errors, pullA.Conflicts, pullA.Kept)
	}
	afterA := requestSnapshot(reload(t, dirA))
	for name, want := range beforeA {
		if got := afterA[name]; got != want {
			t.Errorf("[D03] 设备 A 的 %q 被内容相同的回推改动：%s → %s", name, want, got)
		}
	}
	if len(beforeA) != len(afterA) {
		t.Errorf("[D03] 设备 A 接口数量变了：%d → %d", len(beforeA), len(afterA))
	}
	t.Logf("[D03] PASS B pushed=%d（幂等）A applied=%d skipped=%d", pushB.Pushed, pullA.Applied, pullA.Skipped)

	// D04 普通增量同步（A 改 → 推送 → B 增量拉取）。
	const loginA = "{{host}}/e2e/login-a"
	aEdit, aCol := devA.editURL("登录", loginA)
	if rep := aEdit.runSync(aCol, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("[D04] 设备 A 推送登录失败：errors=%v conflicts=%d", rep.Errors, rep.Conflicts)
	} else if rep.Pushed == 0 {
		t.Fatalf("[D04] 设备 A 推送登录没有产生任何操作：%+v", rep)
	}
	if srv := serverItemByName(t, admin, pid, "登录"); srv == nil || fmt.Sprint(srv["url"]) != loginA {
		t.Fatalf("[D04] 服务端登录接口 = %v", srv)
	}
	pullB2 := devB.sync(true, false)
	if pullB2.hasErrors() || pullB2.Applied == 0 {
		t.Fatalf("[D04] 设备 B 增量拉取失败：errors=%v applied=%d pulled=%d", pullB2.Errors, pullB2.Applied, pullB2.Pulled)
	}
	if r := devB.request("登录"); r == nil || r.URL != loginA {
		t.Fatalf("[D04] 设备 B 的登录接口 = %+v", r)
	}
	t.Logf("[D04] PASS pulled=%d applied=%d url=%s", pullB2.Pulled, pullB2.Applied, loginA)

	// D05 冲突：A 先改同一条并推送，B 本地也改了同一条，B 做双向同步。
	// 期望：B 保留本地改动、不改服务器、留下冲突记录。
	const (
		healthA = "{{host}}/e2e/health-a"
		healthB = "{{host}}/e2e/health-b"
	)
	aEdit, aCol = devA.editURL("健康检查", healthA)
	if rep := aEdit.runSync(aCol, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("[D05] 设备 A 推送健康检查失败：errors=%v conflicts=%d", rep.Errors, rep.Conflicts)
	}
	bEdit, bCol := devB.editURL("健康检查", healthB)
	dualConflict := bEdit.runSync(bCol, true, true)
	if dualConflict.Kept == 0 {
		t.Fatalf("[D05] 设备 B 没有保留本地改动：%+v", dualConflict)
	}
	if got := devB.request("健康检查"); got == nil || got.URL != healthB {
		t.Fatalf("[D05] 设备 B 的本地改动被覆盖：%+v", got)
	}
	if srv := serverItemByName(t, admin, pid, "健康检查"); srv == nil || fmt.Sprint(srv["url"]) != healthA {
		t.Fatalf("[D05] 保留本地的同时把服务端改了：%v", srv)
	}
	colB = reload(t, dirB)
	healthReq := e2eFindRequest(colB, "健康检查")
	if healthReq == nil {
		t.Fatalf("[D05] 设备 B 找不到健康检查接口")
	}
	rec, ok := findConflictRecord(t, colB, syncing.TypeAPI, healthReq.UID)
	if !ok {
		recs, _ := loadConflictRecords(colB)
		t.Fatalf("[D05] 设备 B 没有留下冲突记录：%+v", recs)
	}
	if !rec.FromPull {
		t.Errorf("[D05] 冲突记录应来自拉取（本地有未推送的修改），得到 FromPull=%v", rec.FromPull)
	}
	if copies, _ := filepath.Glob(filepath.Join(dirB, ".conflicts", "*", "*")); len(copies) == 0 {
		t.Errorf("[D05] 设备 B 没有保存服务端版本的冲突副本")
	}
	t.Logf("[D05] PASS kept=%d conflicts=%d record=%s errors=%v", dualConflict.Kept, dualConflict.Conflicts, rec.ID, dualConflict.Errors)

	// D06 设备 B 选择「用我的」：本地版本推上服务器，冲突消解，A 拉取收敛。
	bResolve, bCol := devB.fresh()
	bResolve.useLocalConflictRecord(bCol, rec)
	colB = reload(t, dirB)
	if left, err := loadConflictRecords(colB); err != nil || len(left) != 0 {
		t.Fatalf("[D06] 设备 B 选「用我的」之后仍有未解决冲突：%+v / %v", left, err)
	}
	if srv := serverItemByName(t, admin, pid, "健康检查"); srv == nil || fmt.Sprint(srv["url"]) != healthB {
		t.Fatalf("[D06] 服务端没有采用设备 B 的版本：%v", srv)
	}
	pullA3 := devA.sync(true, false)
	if pullA3.hasErrors() {
		t.Fatalf("[D06] 设备 A 收敛拉取失败：%v", pullA3.Errors)
	}
	if r := devA.request("健康检查"); r == nil || r.URL != healthB {
		t.Fatalf("[D06] 设备 A 没有收敛到设备 B 的版本：%+v", r)
	}
	t.Logf("[D06] PASS 设备 A 收敛 url=%s (applied=%d)", healthB, pullA3.Applied)

	// D07 再冲突一次，这次 B 选择「用服务端」：B 采用服务端版本，双方一致。
	const (
		detailA = "{{host}}/e2e/user-a"
		detailB = "{{host}}/e2e/user-b"
	)
	aEdit, aCol = devA.editURL("用户详情", detailA)
	if rep := aEdit.runSync(aCol, false, true); rep.hasErrors() || rep.Conflicts > 0 {
		t.Fatalf("[D07] 设备 A 推送用户详情失败：errors=%v conflicts=%d", rep.Errors, rep.Conflicts)
	}
	bEdit, bCol = devB.editURL("用户详情", detailB)
	second := bEdit.runSync(bCol, true, true)
	if second.Kept == 0 {
		t.Fatalf("[D07] 设备 B 没有保留本地改动：%+v", second)
	}
	colB = reload(t, dirB)
	detailReq := e2eFindRequest(colB, "用户详情")
	if detailReq == nil {
		t.Fatalf("[D07] 设备 B 找不到用户详情接口")
	}
	rec2, ok := findConflictRecord(t, colB, syncing.TypeAPI, detailReq.UID)
	if !ok {
		recs, _ := loadConflictRecords(colB)
		t.Fatalf("[D07] 设备 B 没有留下冲突记录：%+v", recs)
	}
	bResolve, bCol = devB.fresh()
	bResolve.useServerConflictRecord(bCol, rec2)
	colB = reload(t, dirB)
	if r := e2eFindRequest(colB, "用户详情"); r == nil || r.URL != detailA {
		t.Fatalf("[D07] 设备 B 选「用服务端」之后本地 = %+v", r)
	}
	if left, err := loadConflictRecords(colB); err != nil || len(left) != 0 {
		t.Fatalf("[D07] 设备 B 选「用服务端」之后仍有未解决冲突：%+v / %v", left, err)
	}
	if srv := serverItemByName(t, admin, pid, "用户详情"); srv == nil || fmt.Sprint(srv["url"]) != detailA {
		t.Fatalf("[D07] 选「用服务端」却改了服务器：%v", srv)
	}
	beforeA = requestSnapshot(reload(t, dirA))
	settle := devA.sync(true, false)
	if settle.hasErrors() || settle.Conflicts > 0 {
		t.Fatalf("[D07] 设备 A 复查拉取出错：errors=%v conflicts=%d", settle.Errors, settle.Conflicts)
	}
	afterA = requestSnapshot(reload(t, dirA))
	if !strings.Contains(afterA["用户详情"], detailA) || !strings.Contains(afterA["健康检查"], healthB) {
		t.Fatalf("[D07] 设备 A 内容漂移：用户详情=%s 健康检查=%s", afterA["用户详情"], afterA["健康检查"])
	}
	if r := devB.request("健康检查"); r == nil || r.URL != healthB {
		t.Fatalf("[D07] 设备 B 的健康检查被带偏：%+v", r)
	}
	t.Logf("[D07] PASS 冲突用服务端解决，两台设备一致：用户详情=%s", detailA)

	// D08 删除传播：设备 A 在界面删掉一条接口并推送，设备 B 拉取后文件消失。
	delApp, delCol := devA.fresh()
	victim := e2eFindRequest(delCol, "申请退款")
	if victim == nil {
		t.Fatalf("[D08] 设备 A 找不到申请退款接口")
	}
	victimUID := victim.UID
	delApp.deleteRequest(delCol, victim.ID)
	delCol = reload(t, dirA)
	if list, err := loadSyncDeletes(delCol.Dir); err != nil || len(list.Pending) == 0 {
		t.Fatalf("[D08] 设备 A 没有记下待删清单：%+v / %v", list, err)
	}
	delApp, delCol = devA.fresh()
	if rep := delApp.runSync(delCol, false, true); rep.hasErrors() || rep.Pushed == 0 {
		t.Fatalf("[D08] 设备 A 推送删除失败：errors=%v pushed=%d", rep.Errors, rep.Pushed)
	}
	if srv := serverItemByName(t, admin, pid, "申请退款"); srv != nil {
		t.Fatalf("[D08] 服务端仍保留已删除的申请退款：%v", srv)
	}
	if list, err := loadSyncDeletes(dirA); err != nil || len(list.Pending) != 0 {
		t.Fatalf("[D08] 设备 A 待删清单没有清空：%+v / %v", list, err)
	}
	pullDel := devB.sync(true, false)
	if pullDel.hasErrors() {
		t.Fatalf("[D08] 设备 B 拉取删除失败：%v", pullDel.Errors)
	}
	if e2eFindRequest(reload(t, dirB), "申请退款") != nil {
		t.Errorf("[D08] 设备 B 仍保留已删除的申请退款")
	}
	if e2eFindRequest(reload(t, dirA), "申请退款") != nil {
		t.Errorf("[D08] 设备 A 本地仍保留已删除的申请退款")
	}
	t.Logf("[D08] PASS 删除传播 uid=%s deleted=%d pulled=%d", victimUID, pullDel.Deleted, pullDel.Pulled)

	// D09 反向增量：设备 B 本地新建一条接口并推送，设备 A 拉取后看到它。
	newAppB, newColB := devB.fresh()
	created, err := createRequest(newColB, "", "双设备新接口")
	if err != nil {
		t.Fatalf("[D09] 设备 B 新建接口失败：%v", err)
	}
	created.URL = "{{host}}/e2e/from-device-b"
	if err := saveRequest(newColB, created); err != nil {
		t.Fatalf("[D09] 设备 B 保存新接口失败：%v", err)
	}
	// 新建后重新载入集合与 app：与用户重新打开客户端后的状态一致。
	newAppB, newColB = devB.fresh()
	if rep := newAppB.runSync(newColB, false, true); rep.hasErrors() || rep.Pushed == 0 {
		t.Fatalf("[D09] 设备 B 推送新接口失败：errors=%v pushed=%d", rep.Errors, rep.Pushed)
	}
	if srv := serverItemByName(t, admin, pid, "双设备新接口"); srv == nil {
		t.Fatalf("[D09] 服务端没有收到设备 B 新建的接口")
	} else if fmt.Sprint(srv["url"]) != "{{host}}/e2e/from-device-b" {
		t.Errorf("[D09] 服务端新接口 url = %v", srv["url"])
	}
	pullNew := devA.sync(true, false)
	if pullNew.hasErrors() || pullNew.Applied == 0 {
		t.Fatalf("[D09] 设备 A 拉取新接口失败：errors=%v applied=%d", pullNew.Errors, pullNew.Applied)
	}
	if r := devA.request("双设备新接口"); r == nil || r.URL != "{{host}}/e2e/from-device-b" {
		t.Errorf("[D09] 设备 A 没有拉到设备 B 新建的接口：%+v", r)
	}
	t.Logf("[D09] PASS 反向增量 pulled=%d applied=%d", pullNew.Pulled, pullNew.Applied)

	// D10 服务端删除：管理员在服务端删掉一条接口，两台设备拉取后都消失。
	srvTarget := serverItemByName(t, admin, pid, "创建订单")
	if srvTarget == nil {
		t.Fatalf("[D10] 服务端找不到创建订单接口")
	}
	admin.call("DELETE", fmt.Sprintf("/api/v1/item?id=%d", uint64(srvTarget["id"].(float64))), nil)
	for _, dev := range []*dualDevice{devA, devB} {
		rep := dev.sync(true, false)
		if rep.hasErrors() {
			t.Fatalf("[D10] %s 拉取服务端删除失败：%v", dev.label, rep.Errors)
		}
		if e2eFindRequest(reload(t, dev.dir), "创建订单") != nil {
			t.Errorf("[D10] %s 仍保留服务端已删除的创建订单", dev.label)
		}
	}
	t.Logf("[D10] PASS 服务端删除传播到两台设备")

	t.Logf("[SUMMARY] project=%d title=%s dirA=%s dirB=%s", pid, title, dirA, dirB)
}

func envNamesOf(col *collection) []string {
	if col == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, name := range col.EnvOrder {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for name := range col.Envs {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// TestSyncE2EDualDeviceScaffold 不连服务端，只验证双设备脚手架本身：两台设备能
// 在同一进程里各自持有独立集合目录、独立 deviceID 与独立绑定文件，空集合能加载，
// 示例集合的 UID 已随机化（不会与服务端已有 UID 撞车）。这样双设备 E2E 的装置
// 问题不用等真服务端才能发现。
func TestSyncE2EDualDeviceScaffold(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	dirA := copyDemoCollection(t)
	randomizeCollectionUIDs(t, dirA)
	dirB := emptyCollectionDir(t, "设备B")

	devA := &dualDevice{t: t, label: "device-A", dir: dirA, deviceID: "scaffold-a", pat: "pat-a"}
	devB := &dualDevice{t: t, label: "device-B", dir: dirB, deviceID: "scaffold-b", pat: "pat-b"}

	if dirA == dirB {
		t.Fatalf("两台设备的集合目录不能相同：%s", dirA)
	}
	appA, colA := devA.fresh()
	appB, colB := devB.fresh()

	if appA.deviceID() != "scaffold-a" || appB.deviceID() != "scaffold-b" {
		t.Fatalf("设备 id 未隔离：A=%q B=%q", appA.deviceID(), appB.deviceID())
	}
	if len(allRequests(colA)) == 0 {
		t.Fatalf("设备 A 的示例集合没有接口")
	}
	if len(allRequests(colB)) != 0 || len(allDocs(colB)) != 0 {
		t.Fatalf("设备 B 的空集合应为空：apis=%d docs=%d", len(allRequests(colB)), len(allDocs(colB)))
	}

	// 两份绑定各自落在自己的目录里，互不覆盖。
	devA.bind("http://127.0.0.1:1", 11)
	devB.bind("http://127.0.0.1:1", 11)
	ba := loadSyncBinding(dirA)
	bb := loadSyncBinding(dirB)
	if !ba.IsBound() || !bb.IsBound() {
		t.Fatalf("绑定没有落到各自目录：A=%+v B=%+v", ba, bb)
	}
	if ba.DeviceID != "scaffold-a" || bb.DeviceID != "scaffold-b" {
		t.Fatalf("绑定里的设备 id 串了：A=%q B=%q", ba.DeviceID, bb.DeviceID)
	}
	if ba.TokenEnc == bb.TokenEnc {
		t.Fatalf("两台设备的 PAT 密封结果不应相同")
	}

	// 示例集合的 UID 已随机化：A 的每个接口都有一个唯一的 uid。
	seen := map[string]bool{}
	for _, r := range allRequests(colA) {
		if r.UID == "" {
			t.Errorf("设备 A 的接口 %q 没有 uid", r.Name)
		}
		if seen[r.UID] {
			t.Errorf("设备 A 的接口 uid 重复：%s", r.UID)
		}
		seen[r.UID] = true
	}
}
