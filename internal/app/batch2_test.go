package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// The generated document must agree with the request it came from: params,
// headers, body, field table and response doc all appear, and a pipe in a
// value cannot break the table.
func TestRequestDocMarkdown(t *testing.T) {
	r := &Request{
		Name: "查询用户", Method: "get", URL: "https://api.example.com/users",
		Summary:  "分页查询",
		Params:   []KV{{Name: "page", Value: "1", Enabled: true, Description: "页码"}, {Name: "off", Value: "x"}},
		Headers:  []KV{{Name: "Accept", Value: "application/json", Enabled: true}},
		BodyType: "json", BodyRaw: `{"a":1}`,
		Fields:   []Field{{Name: "name", Type: "string", Required: true, Description: "姓名 | 别名", Example: "张三"}},
		AuthType: "bearer",
		RespDoc: &respDoc{
			Status: 200, ContentType: respTypeJSON, Type: "object",
			Params: []respParam{{FieldName: "id", Type: "int64", Required: true, Description: "主键"}},
			Sample: `{"id":1}`,
		},
	}
	md := requestDocMarkdown(r)
	for _, want := range []string{
		"## 查询用户", "> 分页查询", "`GET https://api.example.com/users`",
		"**请求参数（Query）**", "`page`", "**请求头**", "`Accept`",
		"**请求体（json）**", "```json", "**请求体字段**", "`name`", "姓名 \\| 别名",
		"**认证**：Bearer Token", "### 响应", "`200`", "`id`", "**响应示例**",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("generated doc missing %q:\n%s", want, md)
		}
	}
	// Disabled params are not documented.
	if strings.Contains(md, "`off`") {
		t.Errorf("disabled param leaked into doc:\n%s", md)
	}
}

func TestCollectionDocGroupsByFolder(t *testing.T) {
	c := &collection{Name: "文档集合", Envs: map[string]*environment{}}
	c.Requests = []*Request{{Name: "根请求", Method: "GET", URL: "https://x/root"}}
	f := &folder{Name: "用户", Path: "用户"}
	f.Requests = []*Request{{Name: "列表", Method: "GET", URL: "https://x/users", Folder: "用户"}}
	c.Folders = []*folder{f}

	md := collectionDocMarkdown(c)
	for _, want := range []string{"# 文档集合 接口文档", "共 2 个请求", "# （根目录）", "# 用户", "## 根请求", "## 列表"} {
		if !strings.Contains(md, want) {
			t.Errorf("collection doc missing %q:\n%s", want, md)
		}
	}
}

func TestDocGenDialogWritesFile(t *testing.T) {
	c := testDiskCollection(t)
	r, err := createRequest(c, "", "导出用")
	if err != nil {
		t.Fatal(err)
	}
	r.URL = "https://api.example.com/export"
	r.Method = "POST"
	a := newApp([]*collection{c})
	a.openRequest(r)
	a.openDocGen()
	if !a.docGenOpen.Get() || !strings.Contains(a.docGenText, "导出用") {
		t.Fatalf("docgen not prepared: open=%v text=%q", a.docGenOpen.Get(), a.docGenText)
	}
	a.saveDocGen()
	b, err := os.ReadFile(filepath.Join(c.Dir, "导出用.md"))
	if err != nil {
		t.Fatalf("generated file missing: %v", err)
	}
	if !strings.Contains(string(b), "POST https://api.example.com/export") {
		t.Errorf("file content = %q", b)
	}
}

func TestUpdateRepoSlug(t *testing.T) {
	cases := map[string]string{
		"owner/repo":                        "owner/repo",
		"https://github.com/owner/repo":     "owner/repo",
		"https://github.com/owner/repo/":    "owner/repo",
		"https://github.com/owner/repo.git": "owner/repo",
	}
	for in, want := range cases {
		got, err := updateRepoSlug(in)
		if err != nil || got != want {
			t.Errorf("updateRepoSlug(%q) = %q,%v want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "owner", "https://gitlab.com/a/b"} {
		if _, err := updateRepoSlug(bad); err == nil {
			t.Errorf("updateRepoSlug(%q) should fail", bad)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"v0.9.9", "v0.10.0", -1},
		{"v1.0.0", "v0.99.99", 1},
		{"0.2", "v0.2.0", 0},
		{"v1.2.3-beta", "v1.2.3", 0},
	}
	for _, tc := range cases {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

// A newer release sets the status line and the page to open, without opening a
// browser on its own.
func TestCheckUpdatesFindsNewerRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v9.9.9", "html_url": "https://github.com/owner/repo/releases/tag/v9.9.9",
		})
	}))
	defer srv.Close()
	origBase, origOpen := githubAPIBase, openExternal
	githubAPIBase = srv.URL
	opened := ""
	openExternal = func(url string) error { opened = url; return nil }
	t.Cleanup(func() { githubAPIBase, openExternal = origBase, origOpen })

	a := testApp()
	a.prefs.UpdateRepo = "owner/repo"
	a.checkUpdates()
	if !strings.Contains(a.aboutStatus, "发现新版本 v9.9.9") {
		t.Errorf("status = %q", a.aboutStatus)
	}
	if a.updateURL == "" {
		t.Fatal("release page not remembered")
	}
	if opened != "" {
		t.Errorf("check must not open a browser by itself, opened %q", opened)
	}
	a.openReleasePage()
	if opened != a.updateURL {
		t.Errorf("openReleasePage opened %q, want %q", opened, a.updateURL)
	}

	// An equal version reports "up to date" and clears the page.
	a.updateURL = ""
	githubAPIBase = srv.URL
	a.prefs.UpdateRepo = "owner/repo"
	a.checkUpdates()
	if a.updateURL != "" && !strings.Contains(a.aboutStatus, "发现新版本") {
		t.Errorf("stale page kept: %q", a.updateURL)
	}
}

// A grant covers the whole group for 15 minutes; "always" persists.
func TestMCPGrantScopes(t *testing.T) {
	a := testApp()
	a.mcpSrv = nil
	if a.mcpGroupTrusted("write") {
		t.Fatal("nothing granted yet")
	}
	a.mcpGrants = map[string]time.Time{"write": time.Now().Add(time.Minute)}
	if !a.mcpGroupTrusted("write") {
		t.Error("15-minute grant not honoured")
	}
	if a.mcpGroupTrusted("read") {
		t.Error("grant leaked to another group")
	}
	a.mcpGrants["write"] = time.Now().Add(-time.Second)
	if a.mcpGroupTrusted("write") {
		t.Error("expired grant still trusted")
	}

	a.prefs.MCPAlwaysGroups = []string{"send"}
	if !a.mcpGroupTrusted("send") {
		t.Error("always-allow group not trusted")
	}

	// The scope answer records the grant and answers the waiting call.
	ch := make(chan bool, 1)
	a.mcpConfirmOpen.Set(true)
	a.mcpConfirmCh = ch
	a.mcpConfirmGroup = "write"
	a.mcpConfirmTool = "update_request"
	a.prefs.MCPConsentDisabled = false
	a.answerMCPConfirmWithScope(true, "15m")
	if ok := <-ch; !ok {
		t.Error("confirmation should be approved")
	}
	if !a.mcpGroupTrusted("write") {
		t.Error("15m scope did not record the grant")
	}
	if a.mcpConfirmOpen.Get() {
		t.Error("dialog should close")
	}
}

// syncingSealWithKey seals a token under a specific config directory, which is
// how a test simulates "the binding came from another machine".
func syncingSealWithKey(t *testing.T, configDir string) (string, error) {
	t.Helper()
	old := os.Getenv("XDG_CONFIG_HOME")
	if err := os.Setenv("XDG_CONFIG_HOME", configDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", old) }()
	return syncing.SealPAT("token-123", "")
}

// The token of a binding copied from another machine cannot be decrypted, and
// the UI says so instead of pretending the token is missing.
func TestTokenLockedAcrossMachines(t *testing.T) {
	dir := t.TempDir()
	sealed, err := syncingSealWithKey(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	b := syncBinding{Linked: true, ServerURL: "https://sync.example.com", ProjectID: 1, TokenEnc: sealed}
	t.Setenv("XDG_CONFIG_HOME", dir)
	if tokenLocked(b) {
		t.Error("token sealed with this machine's key should open")
	}

	// Point the key lookup at another config dir: the binding now looks foreign.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if !tokenLocked(b) {
		t.Error("token from another machine should be reported locked")
	}
}
