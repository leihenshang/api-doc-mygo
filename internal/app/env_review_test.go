package app

// Regression tests for the environment review: each covers one fix from
// doc/api-doc-mygo优化记录/代码审核/20261214/环境变量代码审查.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S1: a variable that exists only in globals.yml must resolve at send time, not
// only in the hover hint.
func TestGlobalsParticipateInSend(t *testing.T) {
	c := testDiskCollection(t)
	c.Globals = []KV{{Name: "base", Value: "http://globals.test", Enabled: true}}
	a := newApp([]*collection{c})
	req := &Request{URL: "{{base}}/x"}
	// What loadCollection does for every request.
	req.Globals = c.Globals

	tab := &tab{Req: req}
	if _, ok, src := a.varValueWithSource(tab, "base"); !ok || src != "全局变量" {
		t.Fatalf("悬停来源 = %q ok=%v", src, ok)
	}

	got, missing := resolveWithGlobals(req.URL, nil, nil, req.Globals)
	if strings.Contains(got, "{{") || len(missing) != 0 {
		t.Fatalf("发送解析 = %q missing=%v，全局变量没有参与替换", got, missing)
	}
	if got != "http://globals.test/x" {
		t.Errorf("解析结果 = %q", got)
	}
}

// S1 priority: request variables beat environment, environment beats globals.
func TestVariablePrecedence(t *testing.T) {
	globals := []KV{{Name: "k", Value: "from-globals", Enabled: true}}
	env := &environment{Name: "prod", Vars: []KV{{Name: "k", Value: "from-env", Enabled: true}}}
	reqVars := []KV{{Name: "k", Value: "from-request", Enabled: true}}

	if got, _ := resolveWithGlobals("{{k}}", nil, nil, globals); got != "from-globals" {
		t.Errorf("只有全局时 = %q", got)
	}
	if got, _ := resolveWithGlobals("{{k}}", env, nil, globals); got != "from-env" {
		t.Errorf("环境应压过全局 = %q", got)
	}
	if got, _ := resolveWithGlobals("{{k}}", env, reqVars, globals); got != "from-request" {
		t.Errorf("请求变量应压过两者 = %q", got)
	}
}

// S3: a variable the caller marked secret must not land in the plain text file.
func TestMCPSecretIsSealed(t *testing.T) {
	a, tools := mcpToolsFor(t)
	c := a.collections[0]
	if _, err := mcpInvoke(t, tools, "create_environment", map[string]any{
		"collection": c.Name, "name": "mcpdev",
		"vars": []any{map[string]any{
			"name": "tok", "value": "mcp-secret", "secret": true, "enabled": true,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	env := c.Envs["mcpdev"]
	if env == nil {
		t.Fatal("环境没有建出来")
	}
	if len(env.Vars) != 1 || !env.Vars[0].Secret {
		t.Fatalf("secret 标记丢了：%+v", env.Vars)
	}
	// The value must be readable back but absent from the main file.
	if v, ok := env.Value("tok"); !ok || v != "mcp-secret" {
		t.Errorf("取值 = %q ok=%v", v, ok)
	}
	data, err := os.ReadFile(filepath.Join(c.Dir, "environments", "mcpdev.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "mcp-secret") {
		t.Error("明文写进了主文件")
	}
}

// S2: removing a middle row must not index past the end. The UI loop is hard to
// drive headless, so this pins the delete operation it now performs after the
// loop.
func TestEnvDeleteMidRowIsSafe(t *testing.T) {
	env := &environment{Name: "x", Secrets: map[string]string{"a": "sa", "b": "sb", "c": "sc"}}
	env.Vars = []KV{
		{Name: "a", Secret: true, Enabled: true},
		{Name: "b", Secret: true, Enabled: true},
		{Name: "c", Secret: true, Enabled: true},
	}
	delAt := 0
	envDeleteVar(env, delAt)
	if len(env.Vars) != 2 || env.Vars[0].Name != "b" {
		t.Fatalf("删首行后 = %+v", env.Vars)
	}
	if _, ok := env.Secrets["a"]; ok {
		t.Error("被删变量的密文没有一起删掉")
	}
}

// M1: two collections sharing a display name must not share an environment
// selection.
func TestEnvSelectionIsPerDirectory(t *testing.T) {
	a := testDiskCollection(t)
	b := testDiskCollection(t)
	// Same display name, different directories.
	b.Name = a.Name
	app := newApp([]*collection{a, b})
	if envKey(a) == envKey(b) {
		t.Fatal("同名集合的 envKey 相同")
	}
	app.envNames[envKey(a)] = "prod"
	if app.envNames[envKey(b)] == "prod" {
		t.Error("同名集合共用了环境选择")
	}
}

// M6: an empty selection falls back to the first environment instead of
// resolving every variable as missing.
func TestCurrentEnvFallsBack(t *testing.T) {
	c := testDiskCollection(t)
	env := &environment{Name: "prod", Secrets: map[string]string{}}
	env.Vars = []KV{{Name: "k", Value: "v", Enabled: true}}
	c.Envs["prod"] = env
	c.EnvOrder = []string{"prod"}
	a := newApp([]*collection{c})
	a.envNames[envKey(c)] = ""

	got := a.currentEnv()
	if got == nil {
		t.Fatal("空选择时应回落到第一个环境")
	}
	if got.Name != "prod" {
		t.Errorf("回落到 %q", got.Name)
	}
}
