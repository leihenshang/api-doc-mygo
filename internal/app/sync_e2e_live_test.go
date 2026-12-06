package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// TestSyncE2ELiveServer drives the real MyGo sync engine against a locally
// started api-doc-go server. It is opt-in because it writes to a live database:
//
//	SYNC_E2E=1 go test ./internal/app -run TestSyncE2ELiveServer -v
//
// The server's own config (PORT/DB_DSN/ADMIN_PASSWORD/JWT_SECRET) is read from
// the environment of the test process.
func TestSyncE2ELiveServer(t *testing.T) {
	if os.Getenv("SYNC_E2E") == "" {
		t.Skip("set SYNC_E2E=1 with a local api-doc-go server on :9090")
	}
	base := strings.TrimRight(getenvDefault("SYNC_E2E_SERVER", "http://127.0.0.1:9090"), "/")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // isolate the PAT key sealed below

	admin := &e2eAPI{t: t, base: base}
	health := admin.call("GET", "/api/health", nil).(map[string]any)
	if health["status"] != "ok" {
		t.Fatalf("[S00] health = %v", health)
	}
	login := admin.call("POST", "/api/v1/user/login", map[string]any{
		"name": getenvDefault("SYNC_E2E_ADMIN", "admin"),
		"pwd":  getenvDefault("SYNC_E2E_PASSWORD", "admin123"),
	}).(map[string]any)
	admin.token = login["token"].(string)

	title := fmt.Sprintf("sync-e2e-%d", time.Now().UnixNano())
	project := admin.call("POST", "/api/v1/project", map[string]any{"title": title, "type": ""}).(map[string]any)
	pid := uint64(project["id"].(float64))
	pat := admin.call("POST", "/api/v1/user/token", map[string]any{"name": "sync-e2e", "days": 1}).(map[string]any)["token"].(string)

	dir := copyDemoCollection(t)
	randomizeCollectionUIDs(t, dir)
	col, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("load collection: %v", err)
	}
	// One secret variable so S11 exercises encryption, not just a flag.
	if env := col.Envs["dev"]; env != nil {
		for i := range env.Vars {
			if env.Vars[i].Name == "token" {
				env.Vars[i].Value = "s3cret-e2e"
			}
		}
		env.Secrets["token"] = "s3cret-e2e"
		if err := saveEnvironment(col, env); err != nil {
			t.Fatalf("save environment: %v", err)
		}
	}
	if err := saveFieldMappings(dir, []fieldMapping{{UID: newPackageUID("fm"), Field: "data.id", Type: "string", Description: "主键"}}); err != nil {
		t.Fatalf("save field mappings: %v", err)
	}

	a := newApp([]*collection{col})
	a.syncPassphrase = "e2e-passphrase"
	enc, err := syncing.SealPAT(pat, "")
	if err != nil {
		t.Fatalf("seal PAT: %v", err)
	}
	binding := syncBinding{
		Linked: true, ServerURL: base, ProjectID: pid, Mode: syncModeAuto,
		TokenEnc: enc, DeviceID: "sync-e2e-device", BoundAt: time.Now(),
	}
	binding.ID = syncSourceID(binding)
	if err := a.setSyncBinding(col, binding); err != nil {
		t.Fatalf("bind: %v", err)
	}
	client, err := syncing.NewClient(base, pat, "sync-e2e-device", "sync-e2e")
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	// S01 协议协商
	meta, err := client.Meta()
	if err != nil {
		t.Fatalf("[S01] meta: %v", err)
	}
	if err := syncing.CheckProtocol(meta); err != nil {
		t.Fatalf("[S01] %v", err)
	}
	t.Logf("[S01] PASS proto=%d", meta.SyncProto)

	// S02 空项目首次拉取
	first := a.runSync(col, true, false)
	if first.hasErrors() || first.Pulled != 0 {
		t.Fatalf("[S02] pull empty project: errors=%v pulled=%d", first.Errors, first.Pulled)
	}
	t.Logf("[S02] PASS pulled=0 applied=0")

	// S03 首次推送 + 服务端数据校验
	push1 := a.runSync(col, false, true)
	t.Logf("[S03] project=%d binding=%d pushed=%d errors=%v", pid, col.Binding.ProjectID, push1.Pushed, push1.Errors)
	if push1.hasErrors() || push1.Pushed == 0 {
		t.Fatalf("[S03] push: errors=%v pushed=%d", push1.Errors, push1.Pushed)
	}
	wantReqs := allRequests(col)
	items := admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	if len(items) != len(wantReqs) {
		t.Fatalf("[S03] server has %d api items, local has %d", len(items), len(wantReqs))
	}
	for _, r := range wantReqs {
		srv := findByName(items, "api_name", r.Name)
		if srv == nil {
			t.Errorf("[S03] server missing request %q", r.Name)
			continue
		}
		if got := fmt.Sprint(srv["http_method_type"]); got != r.Method {
			t.Errorf("[S03] %q method server=%q local=%q", r.Name, got, r.Method)
		}
		if got := fmt.Sprint(srv["url"]); got != r.URL {
			t.Errorf("[S03] %q url server=%q local=%q", r.Name, got, r.URL)
		}
	}
	docs := admin.list("/api/v1/doc?project_id=%d&page_num=1&page_size=200", pid)
	if len(docs) != len(allDocs(col)) {
		t.Errorf("[S03] server docs=%d local=%d", len(docs), len(allDocs(col)))
	}
	vars := admin.list("/api/v1/variable?project_id=%d&scope=2", pid)
	names := map[string]bool{}
	for _, v := range vars {
		names[fmt.Sprint(v["name"])] = true
	}
	for _, want := range []string{"host", "token"} {
		if !names[want] {
			t.Errorf("[S03] server variable %q missing (got %v)", want, names)
		}
	}
	fms := admin.list("/api/v1/field-mapping?project_id=%d", pid)
	if findByName(fms, "field", "data.id") == nil {
		t.Errorf("[S03] field mapping data.id missing on server (got %v)", fms)
	}
	t.Logf("[S03] PASS pushed=%d apis=%d docs=%d vars=%d", push1.Pushed, len(items), len(docs), len(vars))

	// S04 推送幂等
	again := a.runSync(col, false, true)
	if again.hasErrors() || again.Pushed != 0 {
		t.Errorf("[S04] second push should be a no-op: errors=%v pushed=%d", again.Errors, again.Pushed)
	} else {
		t.Logf("[S04] PASS pushed=0")
	}

	// S05 服务端新建 → 本地新增
	newItem := admin.call("POST", "/api/v1/item", map[string]any{
		"project_id": pid, "api_name": "服务端新接口E2E", "http_method_type": "GET",
		"url": "/e2e/from-server", "description": "server side",
	}).(map[string]any)
	pullNew := a.runSync(col, true, false)
	if pullNew.hasErrors() || pullNew.Pulled == 0 {
		t.Fatalf("[S05] pull new item: errors=%v pulled=%d", pullNew.Errors, pullNew.Pulled)
	}
	col = reload(t, dir)
	if e2eFindRequest(col, "服务端新接口E2E") == nil {
		t.Errorf("[S05] server-created request not written locally")
	} else {
		t.Logf("[S05] PASS pulled=%d", pullNew.Pulled)
	}

	// S06 服务端修改 → 本地更新
	itemID := uint64(newItem["id"].(float64))
	admin.call("PUT", "/api/v1/item", map[string]any{
		"id": itemID, "project_id": pid, "api_name": "服务端新接口E2E",
		"http_method_type": "GET", "url": "/e2e/from-server-updated", "protocol_type": "http",
	})
	a.runSync(col, true, false)
	col = reload(t, dir)
	if r := e2eFindRequest(col, "服务端新接口E2E"); r == nil || r.URL != "/e2e/from-server-updated" {
		t.Errorf("[S06] server edit not pulled: %+v", r)
	} else {
		t.Logf("[S06] PASS url=%s", r.URL)
	}

	// S07 本地修改 → 服务端更新
	localEdit := e2eFindRequest(col, "服务端新接口E2E")
	localEdit.URL = "/e2e/from-local"
	if err := saveRequest(col, localEdit); err != nil {
		t.Fatalf("[S07] save: %v", err)
	}
	a.runSync(col, false, true)
	items = admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	if got := fmt.Sprint(findByName(items, "api_name", "服务端新接口E2E")["url"]); got != "/e2e/from-local" {
		t.Errorf("[S07] server url=%q", got)
	} else {
		t.Logf("[S07] PASS server url=/e2e/from-local")
	}

	// S08 双方冲突：服务端先改，本地再改，仅 push（保留本地副本）
	target := e2eFindRequest(col, "健康检查")
	if target == nil {
		t.Fatalf("[S08] demo request 健康检查 missing")
	}
	items = admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	srvTarget := findByName(items, "api_name", "健康检查")
	if srvTarget == nil {
		t.Fatalf("[S08] server item 健康检查 missing")
	}
	admin.call("PUT", "/api/v1/item", map[string]any{
		"id": uint64(srvTarget["id"].(float64)), "project_id": pid, "api_name": "健康检查-服务端改",
		"http_method_type": "GET", "url": "{{host}}/e2e/server", "protocol_type": "http",
	})
	target.URL = "{{host}}/e2e/local"
	if err := saveRequest(col, target); err != nil {
		t.Fatalf("[S08] save: %v", err)
	}
	conflict := a.runSync(col, false, true)
	if conflict.Conflicts == 0 {
		t.Errorf("[S08] expected a conflict, got %+v", conflict)
	}
	if copies, _ := filepath.Glob(filepath.Join(dir, ".conflicts", "*", "*")); len(copies) == 0 {
		t.Errorf("[S08] no conflict copy under .conflicts")
	}
	a.runSync(col, true, false)
	col = reload(t, dir)
	if r := e2eFindRequest(col, "健康检查-服务端改"); r == nil || r.URL != "{{host}}/e2e/server" {
		t.Errorf("[S08] local did not converge to server: %+v", r)
	} else {
		t.Logf("[S08] PASS conflicts=%d converged", conflict.Conflicts)
	}

	// S09 服务端删除文档 → 本地文件消失
	docs = admin.list("/api/v1/doc?project_id=%d&page_num=1&page_size=200", pid)
	var docID uint64
	for _, d := range docs {
		if fmt.Sprint(d["title"]) == "鉴权说明" {
			docID = uint64(d["id"].(float64))
		}
	}
	if docID == 0 {
		t.Errorf("[S09] server doc 鉴权说明 missing")
	} else {
		admin.call("DELETE", fmt.Sprintf("/api/v1/doc?id=%d", docID), nil)
		a.runSync(col, true, false)
		col = reload(t, dir)
		if e2eFindDoc(col, "鉴权说明") != nil {
			t.Errorf("[S09] deleted doc still on disk")
		} else {
			t.Logf("[S09] PASS")
		}
	}

	// S10 本地删除不推断 tombstone（已知限制）：删文件后 push，服务端仍保留
	victim := e2eFindRequest(col, "申请退款")
	if victim != nil {
		_ = os.Remove(filepath.Join(dir, filepath.FromSlash(victim.ID)))
		col = reload(t, dir)
		if err := a.setSyncBinding(col, col.Binding); err != nil {
			t.Fatalf("[S10] rebind: %v", err)
		}
		a = newApp([]*collection{col})
		a.syncPassphrase = "e2e-passphrase"
		a.runSync(col, false, true)
		items = admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
		if findByName(items, "api_name", "申请退款") == nil {
			t.Errorf("[S10] server lost a locally deleted request; if tombstones were added, update the case")
		} else {
			t.Logf("[S10] PASS (known limitation: server keeps it)")
		}
	}

	// S11 secret 变量密文入库
	snap, err := client.Snapshot(pid, 0, 200)
	if err != nil {
		t.Errorf("[S11] snapshot: %v", err)
	} else {
		found := false
		for _, it := range snap.Items {
			if it.Type != "variable" {
				continue
			}
			var p syncing.Payload
			if json.Unmarshal(it.Payload, &p) == nil && p.Name == "token" {
				found = true
				if p.Value == "s3cret-e2e" {
					t.Error("[S11] secret value stored in plaintext")
				}
			}
		}
		if !found {
			t.Error("[S11] secret variable token missing from snapshot")
		} else {
			t.Logf("[S11] PASS secret ciphertext")
		}
	}

	// S13 mirror 只拉不推
	rb := col.Binding
	rb.Mode = syncModeMirror
	if err := a.setSyncBinding(col, rb); err != nil {
		t.Fatalf("[S13] mode: %v", err)
	}
	mirrorEdit := e2eFindRequest(col, "用户列表")
	before := fmt.Sprint(findByName(items, "api_name", "用户列表")["url"])
	if mirrorEdit != nil {
		mirrorEdit.URL = "{{host}}/e2e/mirror-local"
		_ = saveRequest(col, mirrorEdit)
	}
	mirror := a.runSync(col, true, true)
	items = admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	after := fmt.Sprint(findByName(items, "api_name", "用户列表")["url"])
	if before != after {
		t.Errorf("[S13] mirror pushed a change: %q -> %q", before, after)
	}
	if !strings.Contains(strings.Join(mirror.Errors, "；"), "镜像模式") {
		t.Errorf("[S13] expected mirror skip message, got %v", mirror.Errors)
	} else {
		t.Logf("[S13] PASS push skipped")
	}
	rb.Mode = syncModeAuto
	_ = a.setSyncBinding(col, rb)

	// S14 服务端关闭客户端写入
	admin.call("PUT", "/api/v1/project", map[string]any{"id": pid, "client_write_enabled": false})

	defer admin.call("PUT", "/api/v1/project", map[string]any{"id": pid, "client_write_enabled": true})
	blocked := e2eFindRequest(col, "用户详情")
	if blocked != nil {
		blocked.URL = "{{host}}/e2e/blocked"
		_ = saveRequest(col, blocked)
	}
	writeBlocked := a.runSync(col, false, true)
	if writeBlocked.Rejected == 0 {
		t.Errorf("[S14] expected rejected ops, got %+v", writeBlocked)
	} else {
		t.Logf("[S14] PASS rejected=%d", writeBlocked.Rejected)
	}
	admin.call("PUT", "/api/v1/project", map[string]any{"id": pid, "client_write_enabled": true})

	// S15 错误 PAT 报错，恢复后仍可同步
	good := col.Binding.TokenEnc
	badEnc, _ := syncing.SealPAT("invalid-pat", "")
	bad := col.Binding
	bad.TokenEnc = badEnc
	_ = a.setSyncBinding(col, bad)
	badRun := a.runSync(col, true, false)
	if !badRun.hasErrors() {
		t.Errorf("[S15] invalid PAT did not fail: %+v", badRun)
	} else {
		t.Logf("[S15] PASS error=%v", badRun.Errors)
	}
	goodBinding := col.Binding
	goodBinding.TokenEnc = good
	_ = a.setSyncBinding(col, goodBinding)
	if rep := a.runSync(col, true, false); rep.hasErrors() {
		t.Errorf("[S15] recovery failed: %v", rep.Errors)
	}

	// S16 响应示例：多命名示例推送、服务端可见、删除后同步
	exampleReq := e2eFindRequest(col, "登录")
	if exampleReq == nil {
		t.Fatalf("[S17] example request missing")
	}
	if _, err := saveResponseExample(col, exampleReq, "E2E 成功", "命名示例", &result{
		Status: 200, StatusText: "OK", Body: `{"ok":true,"from":"example"}`, ContentType: "application/json",
	}); err != nil {
		t.Fatalf("[S17] save example: %v", err)
	}
	exPush := syncReport{}
	if err := a.pushExamples(col, client, &col.Binding, &exPush); err != nil || exPush.hasErrors() {
		t.Errorf("[S17] push example: %v %+v", err, exPush.Errors)
	}
	items = admin.list("/api/v1/item?project_id=%d&page_num=1&page_size=200", pid)
	srvExampleAPI := findByName(items, "api_name", "登录")
	if srvExampleAPI == nil {
		t.Fatalf("[S17] server api for example missing")
	}
	apiID := uint64(srvExampleAPI["id"].(float64))
	samples := admin.call("GET", fmt.Sprintf("/api/v1/item/samples?api_id=%d", apiID), nil).([]any)
	if len(samples) != 1 || samples[0].(map[string]any)["name"] != "E2E 成功" {
		t.Errorf("[S17] server samples = %+v", samples)
	}
	ex := findResponseExample(col, exampleReq, "E2E 成功")
	if ex == nil {
		t.Fatalf("[S17] local example missing")
	}
	if err := deleteResponseExample(col, exampleReq, ex.UID); err != nil {
		t.Fatalf("[S17] delete example: %v", err)
	}
	exDel := syncReport{}
	if err := a.pushExamples(col, client, &col.Binding, &exDel); err != nil || exDel.hasErrors() {
		t.Errorf("[S17] push example delete: %v %+v", err, exDel.Errors)
	}
	samples = admin.call("GET", fmt.Sprintf("/api/v1/item/samples?api_id=%d", apiID), nil).([]any)
	if len(samples) != 0 {
		t.Errorf("[S17] server samples after delete = %+v", samples)
	}
	remote := admin.call("POST", "/api/v1/item/sample", map[string]any{
		"api_id": apiID, "name": "服务端示例", "sample_text": `{"from":"server"}`, "status": 202, "content_type": "application/json",
	}).(map[string]any)
	if uid, _ := remote["ext_uid"].(string); uid == "" {
		t.Fatalf("[S17] server sample = %+v", remote)
	}
	if rep := a.runSync(col, true, false); rep.hasErrors() {
		t.Errorf("[S17] pull server example: %v", rep.Errors)
	}
	pulled := findResponseExample(col, exampleReq, "服务端示例")
	if pulled == nil || pulled.Status != 202 || pulled.Body != `{"from":"server"}` {
		t.Errorf("[S17] pulled example = %+v", pulled)
	}
	t.Logf("[S17] PASS examples push/delete/pull")

	t.Logf("[SUMMARY] project=%d title=%s local=%s", pid, title, dir)
}

type e2eAPI struct {
	t     *testing.T
	base  string
	token string
}

func (c *e2eAPI) call(method, path string, body any) any {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("%s %s: encode: %v", method, path, err)
		}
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
	if resp.StatusCode != http.StatusOK {
		c.t.Fatalf("%s %s: HTTP %d %s", method, path, resp.StatusCode, e2eTruncate(string(raw), 300))
	}
	var env struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		c.t.Fatalf("%s %s: parse %v (%s)", method, path, err, e2eTruncate(string(raw), 300))
	}
	if env.Code != 200 {
		c.t.Fatalf("%s %s: code=%d msg=%s", method, path, env.Code, env.Msg)
	}
	if len(env.Data) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(env.Data, &out); err != nil {
		c.t.Fatalf("%s %s: data parse %v", method, path, err)
	}
	return out
}

// list wraps a paginated endpoint and returns its rows.
func (c *e2eAPI) list(pathFormat string, pid uint64) []map[string]any {
	c.t.Helper()
	path := fmt.Sprintf(pathFormat, pid)
	data := c.call("GET", path, nil)
	if data == nil {
		return nil
	}
	m, ok := data.(map[string]any)
	if !ok {
		if arr, ok := data.([]any); ok {
			return anyRows(arr)
		}
		c.t.Fatalf("GET %s: unexpected data %T", path, data)
	}
	rows, _ := m["items"].([]any)
	if rows == nil {
		rows, _ = m["list"].([]any)
	}
	return anyRows(rows)
}

func anyRows(rows []any) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if m, ok := row.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func findByName(rows []map[string]any, key, value string) map[string]any {
	for _, row := range rows {
		if fmt.Sprint(row[key]) == value {
			return row
		}
	}
	return nil
}

func copyDemoCollection(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", ".doc", "ui_reference", "demo-collection")
	dst := filepath.Join(t.TempDir(), "collection")
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if info.Name() == ".gitignore" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, info.Mode())
	})
	if err != nil {
		t.Fatalf("copy demo collection: %v", err)
	}
	return dst
}

// randomizeCollectionUIDs gives every folder/request/document a fresh UID.
// The server still has global unique indexes on ext_uid (not project-scoped),
// so reusing the demo's UIDs in another project would be rejected; each E2E run
// needs its own identities until those indexes are scoped too.
func randomizeCollectionUIDs(t *testing.T, dir string) {
	t.Helper()
	uidRE := regexp.MustCompile(`(?m)^(\s*uid:\s*)(\S+)\s*$`)
	seen := map[string]string{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".yml") && !strings.HasSuffix(path, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out := uidRE.ReplaceAllStringFunc(string(data), func(line string) string {
			sub := uidRE.FindStringSubmatch(line)
			old := sub[2]
			uid, ok := seen[old]
			if !ok {
				uid = newPackageUID("uid")
				seen[old] = uid
			}
			return sub[1] + uid
		})
		if out == string(data) {
			return nil
		}
		return os.WriteFile(path, []byte(out), info.Mode())
	})
	if err != nil {
		t.Fatalf("randomize UIDs: %v", err)
	}
}

func reload(t *testing.T, dir string) *collection {
	t.Helper()
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatalf("reload %s: %v", dir, err)
	}
	return c
}

func e2eFindRequest(c *collection, name string) *Request {
	for _, r := range allRequests(c) {
		if r.Name == name {
			return r
		}
	}
	return nil
}

func e2eFindDoc(c *collection, name string) *mdDoc {
	for _, d := range allDocs(c) {
		if d.Name == name {
			return d
		}
	}
	return nil
}

func e2eTruncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func getenvDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
