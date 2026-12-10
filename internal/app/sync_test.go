package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// syncServer is a protocol-level stand-in for the real sync service: it serves
// the same envelopes and cursor semantics, so the client and engine are tested
// against the contract rather than against a mock of our own functions.
type syncServer struct {
	t      *testing.T
	mu     sync.Mutex
	items  []syncing.Item
	cursor int64
	pushes []syncing.PushReq
	fail   bool
}

func (s *syncServer) writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": data})
}

func (s *syncServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/meta", func(w http.ResponseWriter, r *http.Request) {
		s.writeJSON(w, map[string]any{"server_version": "test", "sync_proto": 1, "features": []string{"sync"}})
	})
	mux.HandleFunc("/api/sync/state", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.writeJSON(w, map[string]any{"cursor": s.cursor})
	})
	mux.HandleFunc("/api/sync/changes", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		var out []syncing.Item
		for _, it := range s.items {
			if it.ItemRev > since {
				out = append(out, it)
			}
		}
		s.writeJSON(w, map[string]any{"cursor": s.cursor, "items": out, "has_more": false, "gap": false})
	})
	mux.HandleFunc("/api/sync/snapshot", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.writeJSON(w, map[string]any{"cursor": s.cursor, "items": s.items, "has_more": false, "offset": 0})
	})
	mux.HandleFunc("/api/sync/push", func(w http.ResponseWriter, r *http.Request) {
		var req syncing.PushReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			s.t.Errorf("push body: %v", err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fail {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 500, "msg": "boom"})
			return
		}
		s.pushes = append(s.pushes, req)
		results := make([]syncing.OpResult, 0, len(req.Ops))
		for i, op := range req.Ops {
			results = append(results, syncing.OpResult{OpID: op.OpID, Status: "ok", ItemRev: s.cursor + int64(i) + 1})
		}
		s.cursor += int64(len(req.Ops))
		s.writeJSON(w, map[string]any{"results": results, "cursor": s.cursor})
	})
	return mux
}

// syncTestCollection writes a minimal collection and loads it.
func syncTestCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: 同步集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// bindTestRoot binds a collection to the mock server without going through the
// form, for tests that focus on the engine.
func bindTestRoot(t *testing.T, a *app, c *collection, srvURL string) {
	t.Helper()
	sealed, err := syncing.SealPAT("test-token", "")
	if err != nil {
		t.Fatal(err)
	}
	b := syncBinding{Linked: true, ServerURL: srvURL, ProjectID: 7, Mode: syncModeAuto, TokenEnc: sealed}
	if err := a.setSyncBinding(c, b); err != nil {
		t.Fatal(err)
	}
}

func payloadJSON(t *testing.T, p syncing.Payload) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// One pull lands group/api/doc/variables on disk, and one push sends only the
// requests that changed.
func TestSyncPullAndPush(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{
		{Type: "group", UID: "g-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Title: "团队"})},
		{Type: "api", UID: "api-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Name: "用户列表", Method: "GET", URL: "https://api.example.com/users", GroupUID: "g-1",
			Extra: `{"desc":"## 说明\n\n来自服务端","summary":"查询用户","headers":"[{\"name\":\"Accept\",\"value\":\"application/json\"}]","params":"[{\"fieldName\":\"page\",\"type\":\"number\",\"required\":true}]","retType":"object","retSample":"{\"code\":0}","retContentType":"json"}`,
		})},
		{Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 快速开始\n", DocSeq: 1})},
		{Type: "variable_env", UID: "env-1", Op: "upsert", ItemRev: 4, Payload: payloadJSON(t, syncing.Payload{Name: "dev"})},
		{Type: "variable", UID: "var-1", Op: "upsert", ItemRev: 5, Payload: payloadJSON(t, syncing.Payload{EnvUID: "env-1", Name: "host", Value: "https://api.example.com"})},
	}
	srv.cursor = 5

	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	if rep.Pulled != 5 || rep.Applied < 3 {
		t.Errorf("pull report = %+v", rep)
	}
	// The tree now has the server's group, request and document.
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	f := findFolder(c, "团队")
	if f == nil {
		t.Fatalf("group not created: %+v", c.Folders)
	}
	r := findRequestByUID(c, "api-1")
	if r == nil {
		t.Fatalf("request not created: %+v", f.Requests)
	}
	if r.Name != "用户列表" || r.Method != "GET" || !strings.Contains(r.URL, "/users") {
		t.Errorf("request = %+v", r)
	}
	if !strings.Contains(r.Docs, "来自服务端") || r.Summary != "查询用户" {
		t.Errorf("extra not applied: docs=%q summary=%q", r.Docs, r.Summary)
	}
	if len(r.Headers) != 1 || r.Headers[0].Name != "Accept" {
		t.Errorf("headers = %+v", r.Headers)
	}
	if len(r.Params) != 1 || r.Params[0].Name != "page" || !r.Params[0].Enabled {
		t.Errorf("params = %+v", r.Params)
	}
	if r.RespDoc == nil || r.RespDoc.ContentType != "json" || r.RespDoc.Sample != `{"code":0}` {
		t.Errorf("respdoc = %+v", r.RespDoc)
	}
	if d := findDocByUID(c, "doc-1"); d == nil || !strings.Contains(d.Content, "快速开始") {
		t.Errorf("doc = %+v", d)
	}
	env := c.Envs["dev"]
	if env == nil {
		t.Fatalf("env missing: %+v", c.EnvOrder)
	}
	found := false
	for _, v := range env.Vars {
		if v.Name == "host" && v.Value == "https://api.example.com" {
			found = true
		}
	}
	if !found {
		t.Errorf("variable missing: %+v", env.Vars)
	}

	// The binding advanced its cursor and recorded the run.
	if c.Binding.Cursor != 5 || c.Binding.LastSync.IsZero() {
		t.Errorf("binding = %+v", c.Binding)
	}
	if len(a.syncLog) == 0 {
		t.Error("sync log empty")
	}

	// Second pull with the same cursor is a no-op.
	rep2 := a.runSync(c, true, false)
	if rep2.Pulled != 0 {
		t.Errorf("second pull = %+v", rep2)
	}

	// Push: one local edit, one changed request goes out.
	r.URL = "https://api.example.com/users?page=2"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	rep3 := a.runSync(c, false, true)
	if rep3.hasErrors() {
		t.Fatalf("push errors: %v", rep3.Errors)
	}
	if rep3.Pushed == 0 || len(srv.pushes) == 0 {
		t.Fatalf("push report = %+v, server pushes %d", rep3, len(srv.pushes))
	}
	var sent bool
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.UID == "api-1" && op.Type == "api" && strings.Contains(string(op.Payload), "page=2") {
				sent = true
			}
		}
	}
	if !sent {
		t.Errorf("push did not carry the edit: %+v", srv.pushes)
	}
	// A second push without edits sends nothing.
	before := len(srv.pushes)
	_ = a.runSync(c, false, true)
	if len(srv.pushes) != before {
		t.Errorf("unchanged collection pushed again: %d -> %d", before, len(srv.pushes))
	}
}

// A mirror refuses to push even when asked.
func TestSyncMirrorNeverPushes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	sealed, _ := syncing.SealPAT("tok", "")
	if err := a.setSyncBinding(c, syncBinding{Linked: true, ServerURL: ts.URL, ProjectID: 7, Mode: syncModeMirror, TokenEnc: sealed}); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "本地请求"); err != nil {
		t.Fatal(err)
	}
	rep := a.runSync(c, true, true)
	if len(srv.pushes) != 0 {
		t.Errorf("mirror pushed %d times", len(srv.pushes))
	}
	if !strings.Contains(strings.Join(rep.Errors, "；"), "镜像模式") {
		t.Errorf("report = %+v", rep)
	}
}

// Binding through the form seals the token and pulls immediately.
func TestSyncBindSealsTokenAndPulls(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: "api", UID: "api-9", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{Name: "健康检查", Method: "GET", URL: "https://api.example.com/health"})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.syncServerDraft = ts.URL
	a.syncTokenDraft = "super-secret-pat"
	a.syncProjectDraft = "7"
	a.syncModeDraft = syncModeName(syncModeAuto)
	a.bindSync(c)

	if !c.Binding.IsBound() {
		t.Fatalf("binding = %+v", c.Binding)
	}
	raw, err := os.ReadFile(filepath.Join(c.Dir, syncBindingFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "super-secret-pat") {
		t.Errorf("token stored in plaintext:\n%s", raw)
	}
	if !strings.Contains(string(raw), "pat:v1:") {
		t.Errorf("token not sealed:\n%s", raw)
	}
	if got, err := syncing.OpenPAT(c.Binding.TokenEnc, ""); err != nil || got != "super-secret-pat" {
		t.Errorf("open token = %q, %v", got, err)
	}
	if a.syncTokenDraft != "" {
		t.Error("form should clear the token after binding")
	}
	// The immediate pull created the server request.
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequestByUID(c2, "api-9") == nil {
		t.Errorf("bind did not pull: %+v", c2.Requests)
	}
}

// Binding survives a reload: the badge and cursors come from .sync.json.
func TestSyncBindingReloads(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	sealed, _ := syncing.SealPAT("tok", "")
	if err := saveSyncBinding(c.Dir, syncBinding{
		Linked: true, ServerURL: "https://sync.example.com", ProjectID: 3,
		Mode: syncModeMirror, TokenEnc: sealed, Cursor: 42,
	}); err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Binding.IsBound() || back.Binding.Cursor != 42 || back.Binding.Mode != syncModeMirror {
		t.Fatalf("binding = %+v", back.Binding)
	}
	if label, ro := syncBadge(back); label != "镜像 · 只读" || !ro {
		t.Errorf("badge = %q ro=%v", label, ro)
	}
	if err := clearSyncBinding(c.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, syncBindingFile)); !os.IsNotExist(err) {
		t.Error(".sync.json not removed")
	}
}

// Secret variable values travel as ciphertext and are decrypted only with the
// passphrase; a wrong passphrase is reported, not written.
func TestSyncSecretVariable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	vault := syncing.NewVault("correct horse battery")
	sealed, err := vault.Encrypt("s3cr3t")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sealed, "enc:v1:") {
		t.Fatalf("sealed = %q", sealed)
	}
	if got, err := vault.Decrypt(sealed); err != nil || got != "s3cr3t" {
		t.Fatalf("decrypt = %q err=%v", got, err)
	}
	if _, err := syncing.NewVault("wrong passphrase").Decrypt(sealed); err == nil {
		t.Error("wrong passphrase decrypted")
	}
	if got, _ := vault.Decrypt("plain"); got != "plain" {
		t.Error("plaintext should pass through")
	}

	srv := &syncServer{t: t, cursor: 2}
	srv.items = []syncing.Item{
		{Type: "variable_env", UID: "env-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{Name: "prod"})},
		{Type: "variable", UID: "var-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{EnvUID: "env-1", Name: "token", Value: sealed, Secret: true})},
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.syncPassphrase = "correct horse battery"

	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("errors: %v", rep.Errors)
	}
	c, _ = loadCollection(c.Dir)
	env := c.Envs["prod"]
	if env == nil {
		t.Fatal("env missing")
	}
	found := false
	for _, v := range env.Vars {
		if v.Name == "token" {
			found = true
			if !v.Secret {
				t.Errorf("secret flag lost: %+v", v)
			}
		}
	}
	if !found {
		t.Errorf("secret variable missing: %+v", env.Vars)
	}
	if got := env.Secrets["token"]; got != "s3cr3t" {
		t.Errorf("secret plaintext = %q, want s3cr3t", got)
	}

	// Without the passphrase the pull must report, not store ciphertext.
	a.syncPassphrase = ""
	c.Binding.Cursor = 0
	_ = a.setSyncBinding(c, c.Binding)
	rep = a.runSync(c, true, false)
	if !strings.Contains(strings.Join(rep.Errors, "；"), "解密失败") {
		t.Errorf("missing passphrase should report: %+v", rep)
	}
}

// The index rebuilds from the tree and resolves uids to paths.
func TestSyncIndexRebuild(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	for i := 0; i < 20; i++ {
		r, err := createRequest(c, "", fmt.Sprintf("请求 %d", i))
		if err != nil {
			t.Fatal(err)
		}
		if r.UID == "" {
			t.Errorf("request %d has no uid", i)
		}
	}
	c, _ = loadCollection(c.Dir)
	a.refreshIndex(c)
	idx, err := a.indexFor(c)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := idx.Count()
	if n != 20 {
		t.Errorf("indexed %d, want 20", n)
	}
	for _, r := range allRequests(c) {
		e, ok, err := idx.Get(r.UID)
		if err != nil || !ok || e.Path != r.ID {
			t.Errorf("lookup %s: %+v ok=%v err=%v", r.UID, e, ok, err)
		}
	}
	a.rebuildIndex(c)
	if !strings.Contains(a.status, "已重建索引") {
		t.Errorf("status = %q", a.status)
	}
}

// The panel shows the binding form and, once bound, the run buttons.
func TestSyncPanelUI(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("绑定同步"); err != nil {
		t.Fatalf("open sync panel: %v", err)
	}
	for _, want := range []string{"同步服务器", "同步令牌", "同步项目", "同步模式", "绑定同步", "保存同步口令"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("panel missing %q: %q", want, tt.Texts())
		}
	}
	// A bad URL is rejected without touching the binding.
	a.syncServerDraft = "http://remote.example.com"
	a.syncTokenDraft = "tok"
	a.syncProjectDraft = "1"
	a.bindSync(c)
	if c.Binding.IsBound() {
		t.Error("plain http to a remote host must be refused")
	}
	if !strings.Contains(a.syncBindMsg, "明文 http") {
		t.Errorf("bind message = %q", a.syncBindMsg)
	}
}

// Auto mode schedules a run on its interval; manual mode never does.
func TestAutoSyncRespectsMode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	now := time.Now()

	if !autoSyncDue(c, false, time.Time{}, now) {
		t.Error("auto mode should be due when never run")
	}
	if autoSyncDue(c, true, time.Time{}, now) {
		t.Error("a busy app is never due")
	}
	if autoSyncDue(c, false, now.Add(time.Minute), now) {
		t.Error("the interval must gate the run")
	}
	c.Binding.Mode = syncModeManual
	if autoSyncDue(c, false, time.Time{}, now) {
		t.Error("manual mode never auto-pulls")
	}
	c.Binding.Mode = syncModeMirror
	if !autoSyncDue(c, false, time.Time{}, now) {
		t.Error("mirror mode should auto-pull")
	}
	c.Binding = syncBinding{}
	if autoSyncDue(c, false, time.Time{}, now) {
		t.Error("an unbound root is never due")
	}
}

// Defaults, the field dictionary and global variables land from a pull: the
// first two in their shared files, the third in globals.yml, and none of them
// is pushed back (the server is authoritative for all three).
func TestSyncPullsDefaultsDictionaryAndGlobals(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)

	srv.items = []syncing.Item{
		{Type: "defaults", UID: "defaults-1", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{
			Defaults: `{"headers":[{"name":"X-Team","value":"core","enabled":true}],"auth":{"type":"bearer","token":"t"}}`,
		})},
		{Type: "field_mapping", UID: "fm-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Field: "data.list[].id", FieldType: "int64", Description: "主键",
		})},
		{Type: "variable", UID: "gv-1", Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{
			Name: "region", Value: "cn-north", Scope: 3,
		})},
	}
	srv.cursor = 3

	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	if rep.Applied != 3 {
		t.Errorf("applied = %d, want 3 (%+v)", rep.Applied, rep)
	}

	// Defaults are mirrored into the manifest and into memory.
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.DefaultHeaders) != 1 || reloaded.DefaultHeaders[0].Name != "X-Team" {
		t.Errorf("default headers = %+v", reloaded.DefaultHeaders)
	}
	if reloaded.DefaultAuth == nil || reloaded.DefaultAuth.Token != "t" {
		t.Errorf("default auth = %+v", reloaded.DefaultAuth)
	}

	// The dictionary is a shared file, not app state.
	items, err := loadFieldMappings(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Field != "data.list[].id" || items[0].Type != "int64" || items[0].UID != "fm-1" {
		t.Errorf("field mappings = %+v", items)
	}

	// A scope-3 variable is a global, not an environment variable.
	if v, ok := a.globalValue(reloaded, "region"); !ok || v != "cn-north" {
		t.Errorf("global = %q, %v", v, ok)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "globals.yml")); err != nil {
		t.Errorf("globals.yml not written: %v", err)
	}

	// Pushing sends no defaults/global ops: only the request/doc/fm builders run.
	before := len(srv.pushes)
	_ = a.runSync(reloaded, false, true)
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == "defaults" || (op.Type == "variable" && strings.Contains(string(op.Payload), `"scope":3`)) {
				t.Errorf("read-only mirror was pushed back: %+v", op)
			}
		}
	}
}

// A push carries document order (doc_seq) and the dictionary rows, so a
// teammate pulling afterwards sees the same chapter order and field notes.
func TestSyncPushesDocSeqAndDictionary(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	d, err := createDoc(c, "", "第三章")
	if err != nil {
		t.Fatal(err)
	}
	d.Seq = 7
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	if err := saveFieldMappings(c.Dir, []fieldMapping{{UID: "fm-9", Field: "a.b", Type: "string", Description: "说明"}}); err != nil {
		t.Fatal(err)
	}

	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}

	var docOp, fmOp bool
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			switch {
			case op.Type == "doc" && op.UID == d.ID:
				docOp = true
				if !strings.Contains(string(op.Payload), `"doc_seq":7`) {
					t.Errorf("doc payload lost doc_seq: %s", op.Payload)
				}
			case op.Type == "field_mapping" && op.UID == "fm-9":
				fmOp = true
				if !strings.Contains(string(op.Payload), `"field_type":"string"`) {
					t.Errorf("field mapping payload: %s", op.Payload)
				}
			}
		}
	}
	if !docOp || !fmOp {
		t.Errorf("missing ops: doc=%v fm=%v pushes=%+v", docOp, fmOp, srv.pushes)
	}
}

// Lifecycle metadata is server-owned: a pull applies it, and a push never
// sends it back, so a Web-side deprecation survives a desktop save.
func TestSyncLifecycleIsPullOnly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{
		{Type: "api", UID: "api-life", Op: "upsert", ItemRev: 1, Payload: payloadJSON(t, syncing.Payload{
			Name: "老接口", Method: "GET", URL: "https://example.com/old",
			ApiStatus: 3, Version: "v2.0.0", DeprecatedAt: "2026-02-01T00:00:00Z",
		})},
	}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByUID(c, "api-life")
	if r == nil || r.LifecycleStatus != lifecycleDeprecated || r.Version != "v2.0.0" {
		t.Fatalf("lifecycle not applied: %+v", r)
	}
	// The badge is visible in the tree.
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("已废弃") {
		t.Errorf("badge missing after pull: %q", tt.Texts())
	}

	r.Name = "老接口（本地改名）"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	before := len(srv.pushes)
	_ = a.runSync(c, false, true)
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if strings.Contains(string(op.Payload), "api_status") || strings.Contains(string(op.Payload), "deprecated_at") {
				t.Errorf("lifecycle pushed back: %s", op.Payload)
			}
		}
	}
}

// Removing a dictionary row locally deletes it on the server, otherwise the
// next pull would restore it.
func TestSyncDeletesRemovedFieldMapping(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	if err := saveFieldMappings(c.Dir, []fieldMapping{{UID: "fm-x", Field: "a.b", Type: "string"}}); err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("first push: %v", rep.Errors)
	}

	if err := saveFieldMappings(c.Dir, nil); err != nil {
		t.Fatal(err)
	}
	before := len(srv.pushes)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("second push: %v", rep.Errors)
	}
	var deleted bool
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == "field_mapping" && op.UID == "fm-x" && op.Op == "delete" {
				deleted = true
			}
		}
	}
	if !deleted {
		t.Errorf("no delete op: %+v", srv.pushes[before:])
	}
}

// newAppForTest builds an app and closes its sqlite indexes when the test ends.
// The index keeps the .db file open; Windows refuses to delete a directory with
// an open handle, so without this t.TempDir cleanup fails there. Linux unlinks
// the file regardless, which is why the leak went unnoticed until XDG_CONFIG_HOME
// started being honoured on Windows.
func newAppForTest(t *testing.T, cols ...*collection) *app {
	t.Helper()
	a := newApp(cols)
	t.Cleanup(func() { a.closeSyncIndexes() })
	return a
}
