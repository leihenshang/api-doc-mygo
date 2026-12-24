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
	"sync/atomic"
	"testing"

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
	// failPushes makes the next N push calls answer 500 once failPushAfter
	// successful pushes have landed; the client's retries count against it, so
	// 3 means "fail all attempts of this batch".
	failPushes    int
	failPushAfter int
	// rejectDeletes makes the stub answer "rejected" for delete ops, which is
	// how a project without the delete permission behaves.
	rejectDeletes bool
	// conflictDeletes makes the stub answer "conflict" for delete ops with a
	// stale base_rev, the way the server reports an item edited after a delete.
	conflictDeletes bool
	// conflictUpserts makes the stub answer "conflict" for upsert ops with a
	// stale base_rev, the way the server reports an item edited elsewhere.
	conflictUpserts bool
	// serverPayload is the server version returned with an upsert conflict.
	serverPayload json.RawMessage
	// projects is what GET /api/project returns (the binding form's picker).
	projects []syncing.Project
	// resultUID, when set, is echoed as OpResult.UID for variable upserts:
	// simulates the server reusing an existing row with a different ext_uid.
	resultUID string
}

func (s *syncServer) writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": data})
}

func (s *syncServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/meta", func(w http.ResponseWriter, r *http.Request) {
		s.writeJSON(w, map[string]any{"server_version": "test", "sync_proto": 2, "features": []string{"sync"}})
	})
	mux.HandleFunc("/api/project", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		projects := s.projects
		s.mu.Unlock()
		s.writeJSON(w, map[string]any{"items": projects, "total": len(projects)})
	})
	mux.HandleFunc("/api/sync/state", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		resp := map[string]any{"cursor": s.cursor}
		if r.URL.Query().Get("since") != "" {
			since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
			n := 0
			for _, it := range s.items {
				if it.ItemRev > since {
					n++
				}
			}
			resp["pending_count"] = n
			resp["pending_global_count"] = 0
		}
		s.writeJSON(w, resp)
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
		if s.fail || (s.failPushes > 0 && len(s.pushes) >= s.failPushAfter) {
			if s.failPushes > 0 {
				s.failPushes--
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 500, "msg": "boom"})
			return
		}
		s.pushes = append(s.pushes, req)
		results := make([]syncing.OpResult, 0, len(req.Ops))
		for i, op := range req.Ops {
			if s.rejectDeletes && op.Op == "delete" {
				results = append(results, syncing.OpResult{OpID: op.OpID, Status: "rejected", Reason: "forbidden"})
				continue
			}
			if s.conflictDeletes && op.Op == "delete" && op.BaseRev > 0 {
				results = append(results, syncing.OpResult{OpID: op.OpID, Status: "conflict", ItemRev: op.BaseRev + 5, Reason: "rev changed"})
				continue
			}
			if s.conflictUpserts && op.Op == "upsert" && op.BaseRev > 0 {
				results = append(results, syncing.OpResult{OpID: op.OpID, Status: "conflict", ItemRev: op.BaseRev + 5, Reason: "rev changed", Server: s.serverPayload})
				continue
			}
			out := syncing.OpResult{OpID: op.OpID, Status: "ok", ItemRev: s.cursor + int64(i) + 1}
			if s.resultUID != "" && op.Type == syncing.TypeVariable && op.Op == syncing.OpUpsert {
				out.UID = s.resultUID
			}
			results = append(results, out)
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
	b := syncBinding{Linked: true, ServerURL: srvURL, ProjectID: 7, Mode: syncModeManual, TokenEnc: sealed}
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
			Extra: `{"desc":"## 说明\n\n来自服务端","summary":"查询用户","headers":"[{\"name\":\"Accept\",\"value\":\"application/json\"}]","params":"[{\"fieldName\":\"page\",\"type\":\"string\",\"required\":true,\"example\":\"1\"}]","retType":"object","retSample":"{\"code\":0}","retContentType":"json"}`,
		})},
		{Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 3, Payload: payloadJSON(t, syncing.Payload{Title: "快速开始", Content: "# 快速开始\n", DocSeq: 1})},
		{Type: "variable_env", UID: "env-1", Op: "upsert", ItemRev: 4, Payload: payloadJSON(t, syncing.Payload{Name: "dev"})},
		{Type: "variable", UID: "var-1", Op: "upsert", ItemRev: 5, Payload: payloadJSON(t, syncing.Payload{Scope: syncing.VarScopeProject, EnvUID: "env-1", Name: "host", Value: "https://api.example.com"})},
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

// A read-only binding refuses to push even when asked.
func TestReadOnlyBindingNeverPushes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 1}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	sealed, _ := syncing.SealPAT("tok", "")
	if err := a.setSyncBinding(c, syncBinding{Linked: true, ServerURL: ts.URL, ProjectID: 7, Mode: syncModeManual, ReadOnly: true, TokenEnc: sealed}); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "本地请求"); err != nil {
		t.Fatal(err)
	}
	rep := a.runSync(c, true, true)
	if len(srv.pushes) != 0 {
		t.Errorf("read-only binding pushed %d times", len(srv.pushes))
	}
	if !strings.Contains(strings.Join(rep.Errors, "；"), "只读模式") {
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
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("super-secret-pat")
	a.setSyncProjectDraft("7")
	a.bindSync(c)

	if !c.Binding.IsBound() {
		t.Fatalf("binding = %+v", c.Binding)
	}
	if c.Binding.Mode != syncModeManual {
		t.Errorf("binding mode = %q, want manual", c.Binding.Mode)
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
		Mode: syncModeManual, TokenEnc: sealed, Cursor: 42,
	}); err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Binding.IsBound() || back.Binding.Cursor != 42 || back.Binding.Mode != syncModeManual {
		t.Fatalf("binding = %+v", back.Binding)
	}
	if label, ro := syncBadge(back); label != "云端" || ro {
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
		{Type: "variable", UID: "var-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{Scope: syncing.VarScopeProject, EnvUID: "env-1", Name: "token", Value: sealed, Secret: true})},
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
	if !strings.Contains(strings.Join(rep.Errors, "；"), "无法解密") {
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
	for _, want := range []string{"同步服务器", "同步令牌", "同步项目", "绑定同步", "保存同步口令"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("panel missing %q: %q", want, tt.Texts())
		}
	}
	// Plain http is allowed; the form shows a warning so the user knows the
	// token travels unencrypted on the network.
	a.setSyncServerDraft("http://remote.example.com")
	tt.Frame()
	if !tt.HasText("当前服务器地址使用 http（明文传输）") {
		t.Errorf("http warning missing: %q", tt.Texts())
	}
	a.setSyncServerDraft("https://api-doc.example.com")
	tt.Frame()
	for _, line := range tt.Texts() {
		if strings.Contains(line, "当前服务器地址使用 http") {
			t.Errorf("http warning shown for https: %q", line)
		}
	}
	if _, err := syncing.ValidateServerURL("http://remote.example.com"); err != nil {
		t.Errorf("plain http to a remote host should be accepted: %v", err)
	}
	if _, err := syncing.ValidateServerURL("ftp://remote.example.com"); err == nil {
		t.Error("unsupported scheme must still be rejected")
	}
}

// A bound collection on an http server keeps working and shows the plaintext
// warning in the bound panel; https shows no warning.
func TestSyncBoundPanelHTTPWarning(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	sealed, err := syncing.SealPAT("tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSyncBinding(c, syncBinding{
		Linked: true, ServerURL: "http://sync.example.com", ProjectID: 7,
		Mode: syncModeManual, TokenEnc: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("当前服务器地址使用 http（明文传输）") {
		t.Errorf("bound panel missing http warning: %q", tt.Texts())
	}

	c.Binding = syncBinding{}
	if err := a.setSyncBinding(c, syncBinding{
		Linked: true, ServerURL: "https://sync.example.com", ProjectID: 7,
		Mode: syncModeManual, TokenEnc: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, line := range tt.Texts() {
		if strings.Contains(line, "当前服务器地址使用 http") {
			t.Errorf("http warning shown for https: %q", line)
		}
	}
}

// Defaults land from a pull and are not pushed back; a legacy scope-3 global
// item is skipped rather than written to globals.yml.
func TestSyncPullsDefaultsAndSkipsLegacyGlobals(t *testing.T) {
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
		{Type: "variable", UID: "gv-1", Op: "upsert", ItemRev: 2, Payload: payloadJSON(t, syncing.Payload{
			Name: "region", Value: "cn-north", Scope: 3,
		})},
	}
	srv.cursor = 2

	rep := a.runSync(c, true, false)
	if rep.hasErrors() {
		t.Fatalf("pull errors: %v", rep.Errors)
	}
	if rep.Applied != 1 || rep.Skipped != 1 {
		t.Errorf("applied=%d skipped=%d, want 1/1 (%+v)", rep.Applied, rep.Skipped, rep)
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

	// A scope-3 variable is a removed global, not an environment variable and
	// not a file on disk.
	if _, err := os.Stat(filepath.Join(c.Dir, "globals.yml")); !os.IsNotExist(err) {
		t.Errorf("legacy globals.yml must not be written: %v", err)
	}

	// Pushing sends no defaults/global ops: only request/doc builders run.
	before := len(srv.pushes)
	_ = a.runSync(reloaded, false, true)
	for _, push := range srv.pushes[before:] {
		for _, op := range push.Ops {
			if op.Type == "defaults" || (op.Type == "variable" && strings.Contains(string(op.Payload), `"scope":3`)) {
				t.Errorf("read-only binding was pushed back: %+v", op)
			}
		}
	}
}

// A push carries document order (doc_seq), so a teammate pulling afterwards
// sees the same chapter order.
func TestSyncPushesDocSeq(t *testing.T) {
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

	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}

	var docOp bool
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "doc" && op.UID == d.ID {
				docOp = true
				if !strings.Contains(string(op.Payload), `"doc_seq":7`) {
					t.Errorf("doc payload lost doc_seq: %s", op.Payload)
				}
			}
		}
	}
	if !docOp {
		t.Errorf("missing doc op: %+v", srv.pushes)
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

// The binding form lists the server's projects instead of asking for an ID:
// once the server and token are filled in, the project row becomes a dropdown
// of "标题（#ID）" options and choosing one sets the project draft. The list is
// fetched with ui.NewAsync, so the answer lands on the window's main thread
// and the test pumps frames for it instead of sleeping.
func TestSyncBindFormListsProjects(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, projects: []syncing.Project{
		{ID: 7, Title: "用户中心"},
		{ID: 9, Title: "订单系统"},
	}}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("test-token")
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)

	pumpFrames(t, tt, "the project list from /api/project", func() bool {
		return tt.HasText("用户中心（#7）")
	})
	if tt.HasText("读取项目列表失败：") {
		t.Fatalf("project list failed: %q", tt.Texts())
	}
	// Picking the second project updates the draft the bind button reads.
	clickSelect(t, tt, "同步项目")
	tt.Frame()
	if !tt.HasText("订单系统（#9）") {
		t.Fatalf("both projects should be in the opened dropdown: %q", tt.Texts())
	}
	if err := tt.Click("订单系统（#9）"); err != nil {
		t.Fatalf("pick project: %v", err)
	}
	tt.Frame()
	if a.syncProjectDraft != "9" {
		t.Errorf("syncProjectDraft = %q, want 9", a.syncProjectDraft)
	}
	if got := a.syncProjectSignal().Peek(); got != "9" {
		t.Errorf("syncProjectSignal = %q, want 9", got)
	}
}

// A failing project list does not block binding: the error is shown and the
// manual ID field plus a retry button stay available, and the retry asks the
// server again.
func TestSyncBindFormProjectListFailureFallsBackToID(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, fail: true}
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/project" {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":34,"msg":"没有找到用户信息或登陆超时，请重新登陆试试"}`))
			return
		}
		srv.handler().ServeHTTP(w, r)
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	a.setSyncServerDraft(ts.URL)
	a.setSyncTokenDraft("bad-token")
	a.syncOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)

	pumpFrames(t, tt, "the project list's error", func() bool {
		return tt.HasText("读取项目列表失败：")
	})
	if _, ok := tt.Find("同步项目"); !ok {
		t.Fatalf("manual project ID field missing: %q", tt.Texts())
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("project list asked %d times before the retry, want 1", got)
	}
	if err := tt.Click("加载项目列表"); err != nil {
		t.Fatalf("retry button: %v", err)
	}
	// The retry asks the server again and fails again: the error lands back on
	// the main thread for the next frame.
	pumpFrames(t, tt, "the retry's error", func() bool {
		return calls.Load() >= 2 && tt.HasText("读取项目列表失败：")
	})
}

// docs is an ordinary folder: a document under docs/ is pushed with that
// folder's group_uid, and a docs directory that came without a folder.yml gets
// one written on push so the group and its documents sync together.
func TestSyncPushesDocsFolderAsGroup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t, cursor: 0}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	if _, err := createFolder(c, "", "docs"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d, err := createDoc(c, "docs", "说明")
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}

	docsFolder := findFolder(c, "docs")
	if docsFolder == nil || docsFolder.UID == "" {
		t.Fatalf("docs folder has no uid: %+v", docsFolder)
	}
	var groupPushed, docGroupUID string
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "group" && op.UID == docsFolder.UID {
				groupPushed = op.UID
			}
			if op.Type == "doc" && op.UID == d.ID {
				var p syncing.Payload
				if err := json.Unmarshal(op.Payload, &p); err == nil {
					docGroupUID = p.GroupUID
				}
			}
		}
	}
	if groupPushed == "" {
		t.Errorf("docs group not pushed: %+v", srv.pushes)
	}
	if docGroupUID != docsFolder.UID {
		t.Errorf("doc group_uid = %q, want %q", docGroupUID, docsFolder.UID)
	}
}

// A plain docs directory without folder.yml (the old layout) gets a folder.yml
// on push, so its documents land under a group on the server instead of 未分组.
func TestSyncAddsFolderYMLForPlainDocsDir(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:/n  name: 旧集合\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "说明.md"), []byte("---\nuid: doc-old\nname: 说明\nseq: 1\n---\n# 说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f := findFolder(c, "docs"); f == nil || f.UID != "" {
		t.Fatalf("fixture docs should have no uid: %+v", f)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	rep := a.runSync(c, false, true)
	if rep.hasErrors() {
		t.Fatalf("push errors: %v", rep.Errors)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs", "folder.yml")); err != nil {
		t.Fatalf("folder.yml not written for docs: %v", err)
	}
	uid := findFolder(c, "docs").UID
	if uid == "" {
		t.Fatal("docs folder still has no uid after push")
	}
	var groupUID, docGroupUID string
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "group" && op.UID == uid {
				groupUID = uid
			}
			if op.Type == "doc" && op.UID == "doc-old" {
				var p syncing.Payload
				if err := json.Unmarshal(op.Payload, &p); err == nil {
					docGroupUID = p.GroupUID
				}
			}
		}
	}
	if groupUID == "" || docGroupUID != uid {
		t.Errorf("group=%q doc.group_uid=%q, want both %q", groupUID, docGroupUID, uid)
	}
}
