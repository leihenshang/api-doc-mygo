package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The full scope chain is request > folder > collection > environment > global,
// both at send time and in the hover hint. This test loads a disk collection
// whose folder.yml carries a var and whose manifest carries a collection var,
// then resolves URL and headers through the send path against a local server.
func TestScopeVariablesPrecedenceAndSend(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("opencollection.yml", `opencollection: 1.0.0
info:
  name: scoped
mygoDefaults:
  vars:
    - name: token
      value: collection-token
      enabled: true
    - name: onlyCollection
      value: from-collection
      enabled: true
`)
	write("group/folder.yml", `info:
  name: group
  type: folder
mygoSettings:
  vars:
    - name: token
      value: folder-token
      enabled: true
    - name: onlyFolder
      value: from-folder
      enabled: true
`)
	write("group/req.yml", `info:
  name: scoped request
  type: http
http:
  method: GET
  url: "http://127.0.0.1:0/{{onlyCollection}}/{{onlyFolder}}"
  headers:
    - name: X-Token
      value: "{{token}}"
      enabled: true
`)
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	c.Globals = []KV{{Name: "token", Value: "global-token", Enabled: true}, {Name: "onlyGlobal", Value: "from-global", Enabled: true}}
	env := &environment{Name: "dev", Vars: []KV{
		{Name: "token", Value: "env-token", Enabled: true},
		{Name: "onlyEnv", Value: "from-env", Enabled: true},
	}}
	r := c.Folders[0].Requests[0]
	r.Vars = []KV{{Name: "token", Value: "request-token", Enabled: true}}
	r.Globals = c.Globals
	if len(r.CollectionVars) == 0 || len(r.FolderVars) == 0 {
		t.Fatalf("scope vars not propagated to request: collection=%+v folder=%+v", r.CollectionVars, r.FolderVars)
	}

	envNoToken := &environment{Name: "dev"}
	cases := []struct {
		name       string
		env        *environment
		reqVars    []KV
		folderVars []KV
		colVars    []KV
		want       string
	}{
		{"request wins", env, r.Vars, r.FolderVars, r.CollectionVars, "request-token"},
		{"folder beats collection and env", env, nil, r.FolderVars, r.CollectionVars, "folder-token"},
		{"collection beats env", env, nil, nil, r.CollectionVars, "collection-token"},
		{"env beats global", env, nil, nil, nil, "env-token"},
		{"global last", envNoToken, nil, nil, nil, "global-token"},
	}
	for _, tc := range cases {
		got, missing := resolveWithScopes("{{token}}", tc.env, tc.reqVars, tc.folderVars, tc.colVars, r.Globals)
		if len(missing) > 0 || got != tc.want {
			t.Errorf("%s: got %q missing=%v, want %q", tc.name, got, missing, tc.want)
		}
	}

	// Send path against a local server: the folder and collection layers reach
	// the URL, and a request var beats them for the header.
	var gotURL, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL, gotToken = r.URL.Path, r.Header.Get("X-Token")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	r.URL = srv.URL + "/{{onlyCollection}}/{{onlyFolder}}"
	res := send(t.Context(), r, env, srv.Client())
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if gotURL != "/from-collection/from-folder" || gotToken != "request-token" {
		t.Fatalf("send used URL=%q token=%q", gotURL, gotToken)
	}
	// Without a request var, the folder var wins on the wire.
	r.Vars = nil
	got, missing := resolveForRequestTest(r, env, "{{token}}")
	if len(missing) > 0 || got != "folder-token" {
		t.Fatalf("folder should win when request var is gone: %q missing=%v", got, missing)
	}
}

func resolveForRequestTest(r *Request, env *environment, s string) (string, []string) {
	return resolveWithScopes(s, env, r.Vars, r.FolderVars, r.CollectionVars, r.Globals)
}

// The hover hint on table inputs reports each {{var}} with its winning scope.
func TestTableVariableTooltipShowsScope(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	tb := a.activeTab()
	tb.Req.FolderVars = []KV{{Name: "groupVar", Value: "gv", Enabled: true}}
	tb.Req.CollectionVars = []KV{{Name: "collVar", Value: "cv", Enabled: true}}
	tb.Req.Vars = []KV{{Name: "reqVar", Value: "rv", Enabled: true}}
	tt.Frame()

	tip := a.varTooltipText(tb, "{{reqVar}} {{groupVar}} {{collVar}} {{host}} {{missingVar}}")
	for _, want := range []string{
		"reqVar 来自 请求变量：rv",
		"groupVar 来自 分组变量：gv",
		"collVar 来自 集合变量：cv",
		"host 来自 环境 dev：",
		"missingVar：未匹配到变量",
	} {
		if !strings.Contains(tip, want) {
			t.Errorf("tooltip missing %q\nfull: %s", want, tip)
		}
	}
	if got := a.varTooltipText(tb, "no vars here"); got != "" {
		t.Errorf("plain text got tooltip %q", got)
	}
}
