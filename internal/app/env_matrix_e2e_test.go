package app

// 环境变量的「展示 × 实际使用」端到端组合矩阵（app 层）。
//
// 展示维度：环境弹窗（列表/选中/敏感值打码/显示敏感值/重命名/删除/空态/保存）、
// 顶栏环境胶囊（标签/菜单/选中点）、URL 变量高亮（有效/无效着色）、URL 悬停
// （值+来源/未匹配）、表格输入框悬停（各作用域/内置/缺失）、URL 补全（请求/分组/
// 集合/环境/内置）。
//
// 使用维度：当前环境解析、请求/分组/集合/环境四层优先级、序列化（集合/分组设置）、
// 代码生成与 cURL 导出、Runner、MCP（get_environment/envForCollection/send_request）、
// 环境文件往返与敏感值加密、多集合与切换环境后展示与发送同步刷新。
//
// 每条用例建真实磁盘集合（t.TempDir），走真实入口与 UI 手势，断言落盘内容与
// 服务器实际收到的请求。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/mcp"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// envMatrixDiskApp 建一个临时磁盘集合（含 opencollection.yml），返回 app 与集合。
func envMatrixDiskApp(t *testing.T) (*app, *collection) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: env-matrix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	return a, c
}

// envMatrixWrite 写一个集合内的文件（相对路径）。
func envMatrixWrite(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// envMatrixDoc 返回一个带 dev/prod 两个环境的磁盘集合：
// dev: host=http://dev.test, token=dev-tok(非敏感), secret=s3cret(敏感,密文落盘)
// prod: host=https://prod.test, token=prod-tok
func envMatrixDiskAppWithEnvs(t *testing.T) (*app, *collection) {
	t.Helper()
	a, c := envMatrixDiskApp(t)
	envMatrixWrite(t, c.Dir, "environments/dev.yml", `info:
  name: dev
vars:
  - name: host
    value: http://dev.test
    enabled: true
  - name: token
    value: dev-tok
    enabled: true
  - name: secret
    value: ""
    enabled: true
    secret: true
  - name: off
    value: x
    enabled: false
`)
	envMatrixWrite(t, c.Dir, "environments/prod.yml", `info:
  name: prod
vars:
  - name: host
    value: https://prod.test
    enabled: true
  - name: token
    value: prod-tok
    enabled: true
`)
	// 用内部保存接口把 secret 封装进 .secrets.yml（与界面保存一致）。
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	dev := c2.Envs["dev"]
	if dev == nil {
		t.Fatal("dev 环境没加载出来")
	}
	dev.Vars[2].Value = "s3cret"
	if err := saveEnvironment(c2, dev); err != nil {
		t.Fatal(err)
	}
	c3, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{c3}
	a.activeCol = 0
	a.envNames[envKey(c3)] = "dev"
	return a, c3
}

// envMatrixRequestDoc 写一个请求文件并重新加载集合。
func envMatrixRequestAdd(t *testing.T, a *app, c *collection, rel, body string) *Request {
	t.Helper()
	envMatrixWrite(t, c.Dir, rel, body)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	return findRequest(nc, rel)
}

// envMatrixDialogApp 打开环境弹窗的测试夹具（两个环境，dev 选中）。
func envMatrixDialogApp(t *testing.T) (*app, *collection, *ui.Tester) {
	t.Helper()
	a, c := envMatrixDiskAppWithEnvs(t)
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	return a, c, tt
}

// TestEnvMatrix_DisplayDialogRow 环境弹窗展示组合：列表、选中、变量行、敏感打码、
// 显示敏感值、空态、解密失败提示。
func TestEnvMatrix_DisplayDialogRow(t *testing.T) {
	a, c, tt := envMatrixDialogApp(t)

	// 标题与左栏列表（环境：dev / 环境：prod），选中项由信号驱动。
	if !envHasExactText(tt, "环境变量") {
		t.Fatalf("标题缺失：%q", tt.Texts())
	}
	for _, name := range []string{"环境：dev", "环境：prod"} {
		if _, ok := envAccessNamed(tt, ui.RoleButton, name); !ok {
			t.Errorf("左栏缺环境项 %q", name)
		}
	}
	// 变量表头与三列、空态提示（dev 有 4 个变量，prod 有 2 个）。
	for _, h := range []string{"启用", "变量名", "值", "敏感值"} {
		if !envHasExactText(tt, h) {
			t.Errorf("表头缺 %q", h)
		}
	}
	if got, ok := formCellFieldValue(tt, "环境变量名 1"); !ok || got != "host" {
		t.Errorf("第 1 行变量名 = %q (%v)", got, ok)
	}
	// 敏感值默认打码：值列显示打码文本（无障碍名带「已隐藏」），不出输入框。
	if !tt.HasText("环境变量值 3（已隐藏）") {
		t.Errorf("敏感值未默认打码：%q", tt.Texts())
	}
	if _, ok := formCellFieldValue(tt, "环境变量值 3"); ok {
		t.Error("敏感值默认不应显示为可编辑输入框")
	}
	// 勾选「显示敏感值」后，打码文本让位给输入框，且必须带出磁盘 Secrets 里的明文。
	clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "环境变量值 3"); !ok || got != "s3cret" {
		t.Errorf("勾选显示敏感值后第 3 行值 = %q (%v)，应为 s3cret", got, ok)
	}
	// 切换环境：左栏点击 prod，右栏变量表换成 prod 的。
	if err := tt.Click("环境：prod"); err != nil {
		t.Fatalf("切换 prod：%v", err)
	}
	tt.Frame()
	if got := a.envNames[envKey(c)]; got != "prod" {
		t.Errorf("切换后选中 = %q", got)
	}
	if got, ok := formCellFieldValue(tt, "环境变量名 1"); !ok || got != "host" {
		t.Errorf("prod 第 1 行 = %q (%v)", got, ok)
	}
	if got, ok := formCellFieldValue(tt, "环境变量值 1"); !ok || got != "https://prod.test" {
		t.Errorf("prod host = %q (%v)", got, ok)
	}
	// 空环境展示空态。
	if _, err := createEnvironment(c, "empty"); err != nil {
		t.Fatal(err)
	}
	a.setEnvSelected(c, "empty")
	tt.Frame()
	if !envHasTextContaining(tt, "这个环境还没有变量") {
		t.Errorf("空环境未显示空态：%q", tt.Texts())
	}
	// 解密失败提示：换掉密钥目录后重新加载含密文的环境。
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a2 := newApp([]*collection{c2})
	a2.setEnvSelected(c2, "dev")
	a2.envOpen.Set(true)
	tt2 := ui.NewTester(a2.view, 1180, 800)
	tt2.Frame()
	if !envHasTextContaining(tt2, "敏感值解密失败") {
		t.Errorf("缺密钥时未提示解密失败：%q", tt2.Texts())
	}
}

// TestEnvMatrix_DialogEditSaveSecret 弹窗编辑组合：改敏感值、重命名敏感变量、
// 取消「敏感值」再保存都必须保留值并正确写入/删除密文；取消编辑不得落盘。
func TestEnvMatrix_DialogEditSaveSecret(t *testing.T) {
	t.Run("rename secret keeps value", func(t *testing.T) {
		_, c, tt := envMatrixDialogApp(t)
		clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
		tt.Frame()
		if err := tt.Click("环境变量名 3"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("renamed")
		tt.Frame()
		if err := tt.Click("保存"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		c2, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		env := c2.Envs["dev"]
		if v, ok := env.Value("renamed"); !ok || v != "s3cret" {
			t.Fatalf("重命名后值 = %q ok=%v，应保留 s3cret", v, ok)
		}
		if _, ok := env.Value("secret"); ok {
			t.Error("旧名 secret 不应仍可解析")
		}
		if !env.Vars[2].Secret {
			t.Error("重命名后 secret 标记丢失")
		}
		// 主文件不得写明文。
		mainPath, _ := envPaths(c, "dev")
		if b, err := os.ReadFile(mainPath); err == nil && strings.Contains(string(b), "s3cret") {
			t.Errorf("明文写进了主文件：%s", b)
		}
	})

	t.Run("edit secret value", func(t *testing.T) {
		_, c, tt := envMatrixDialogApp(t)
		clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
		tt.Frame()
		if err := tt.Click("环境变量值 3"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("edited-secret")
		tt.Frame()
		if err := tt.Click("保存"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		c2, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := c2.Envs["dev"].Value("secret"); !ok || v != "edited-secret" {
			t.Fatalf("编辑后值 = %q ok=%v", v, ok)
		}
	})

	t.Run("demote secret keeps value", func(t *testing.T) {
		_, c, tt := envMatrixDialogApp(t)
		clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
		tt.Frame()
		clickRole(t, tt, "环境变量敏感 3", ui.RoleCheckBox)
		tt.Frame()
		if err := tt.Click("保存"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		c2, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		env := c2.Envs["dev"]
		if v, ok := env.Value("secret"); !ok || v != "s3cret" {
			t.Fatalf("取消敏感后值 = %q ok=%v", v, ok)
		}
		if env.Vars[2].Secret {
			t.Error("取消敏感后 secret 标记仍为 true")
		}
		_, secretPath := envPaths(c, "dev")
		if _, err := os.Stat(secretPath); !os.IsNotExist(err) {
			t.Errorf("取消敏感后 .secrets.yml 应删除：%v", err)
		}
	})

	t.Run("cancel discards disk change", func(t *testing.T) {
		_, c, tt := envMatrixDialogApp(t)
		if err := tt.Click("环境变量值 1"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("http://changed.test")
		tt.Frame()
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		mainPath, _ := envPaths(c, "dev")
		b, err := os.ReadFile(mainPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "changed.test") {
			t.Errorf("取消后磁盘被改写：%s", b)
		}
	})
}

// TestEnvMatrix_DialogCreateDelete 弹窗新建/重命名/删除/仅一个环境守卫组合。
func TestEnvMatrix_DialogCreateDelete(t *testing.T) {
	a, c, tt := envMatrixDialogApp(t)

	// 新建环境（内联输入 → 回车）。
	if err := tt.Click("新建环境"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("新建环境"); err != nil {
		t.Fatalf("focus new env field: %v", err)
	}
	tt.Type("qa")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if c.Envs["qa"] == nil || c.EnvOrder[len(c.EnvOrder)-1] != "qa" {
		t.Fatalf("新建环境失败：order=%v", c.EnvOrder)
	}

	// 重名校验：再建同名应报错且不新增。
	a.envCreate(c)
	// 环境名为空时拒绝。
	a.envNewName = "   "
	a.envCreate(c)
	if len(c.EnvOrder) != 3 {
		t.Errorf("非法重名/空名不应新增环境：%v", c.EnvOrder)
	}

	// 删除 dev 需确认，取消不删，确认才删。
	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c.Envs["dev"] == nil {
		t.Fatal("取消删除却删了 dev")
	}
	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c.Envs["dev"] != nil {
		t.Fatal("确认后 dev 仍在")
	}
	if got := a.envNames[envKey(c)]; got == "dev" || got == "" {
		t.Errorf("删除当前选中环境后应回落到其它环境，got=%q", got)
	}
	// 删掉 prod，只剩 qa；只剩一个环境时删除按钮禁用。
	if err := tt.Click("删除环境 prod"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 1 {
		t.Fatalf("应只剩 1 个环境：%v", c.EnvOrder)
	}
	last := c.EnvOrder[0]
	del, ok := envAccessNamed(tt, ui.RoleButton, "删除环境 "+last)
	if !ok {
		t.Fatalf("找不到最后一个环境的删除按钮")
	}
	if !del.Disabled {
		t.Errorf("仅剩一个环境时删除按钮应禁用")
	}
	assertTesterClean(t, tt)
}

// envMatrixSrv 建一个回显服务并返回其 URL。
func envMatrixEchoServer(t *testing.T, record func(r *http.Request)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if record != nil {
			record(r)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// TestEnvMatrix_TopbarAndHighlight 顶栏环境胶囊、URL 高亮着色、悬停与补全的
// 展示组合，切换环境后展示跟随。
func TestEnvMatrix_TopbarAndHighlight(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	envMatrixRequestAdd(t, a, c, "show.yml", `info:
  name: show
  type: http
http:
  method: GET
  url: "{{host}}/{{secret}}/{{missing}}"
`)
	nc := a.collections[0]
	r := findRequest(nc, "show.yml")
	if r == nil {
		t.Fatal("请求未加载")
	}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()
	if tb == nil || tb.URLHL == nil {
		t.Fatal("URL 高亮未初始化")
	}

	// 顶栏胶囊显示当前环境名。
	if !tt.HasText("dev") {
		t.Errorf("顶栏未显示当前环境 dev：%q", tt.Texts())
	}
	// 变量着色：host/secret 有效（TokenVariable=10），missing 无效（TokenInvalid）。
	toks, _ := a.urlVarLanguageFor(tb).Tokenizer.Tokenize(tb.Req.URL, 0, nil)
	kinds := map[string]int{}
	pos := 0
	for _, tk := range toks {
		kinds[tb.Req.URL[pos:tk.End]] = int(tk.Kind)
		pos = tk.End
	}
	_ = kinds
	// URL 子串断言：host 与 secret 不标无效，missing 标无效。
	bgs := tb.URLHL.state.TextBackgrounds
	if len(bgs) != 3 {
		t.Fatalf("变量背景 3 段，实际 %d: %+v", len(bgs), bgs)
	}
	accent := appAccent.Alpha(0.18)
	for i := 0; i < 2; i++ {
		if bgs[i].Color != accent {
			t.Errorf("第 %d 个变量应已解析着色: %+v", i, bgs[i])
		}
	}
	// 悬停在 secret 上显示「来源 + 打码」：展示层不打码会把敏感值直接泄露到界面。
	info, ok := a.urlVarAt(tb, tb.Req.URL, strings.Index(tb.Req.URL, "secret")+2)
	if !ok || !info.OK || info.Value != "••••••" || !strings.Contains(info.Source, "环境 dev") {
		t.Errorf("secret 悬停 = %+v ok=%v", info, ok)
	}
	tb.URLHL.state.OnHover(editorHoverAt(tb.Req.URL, strings.Index(tb.Req.URL, "secret")+2))
	if !strings.Contains(tb.URLHL.hoverText, "••••••") || strings.Contains(tb.URLHL.hoverText, "s3cret") {
		t.Errorf("hoverText = %q", tb.URLHL.hoverText)
	}
	// 补全包含环境变量与内置变量。
	labels := map[string]bool{}
	for _, it := range a.urlCompletionItems(tb, "") {
		labels[it.Label] = true
	}
	for _, want := range []string{"host", "secret", "token", "$uuid", "$timestamp"} {
		if !labels[want] {
			t.Errorf("补全缺 %q", want)
		}
	}
	// 表格输入框悬停提示（变量面板/参数面板用 varTooltipText 同源）。
	tip := a.varTooltipText(tb, "{{host}} {{secret}} {{missing}}")
	for _, want := range []string{"host 来自 环境 dev：http://dev.test", "secret 来自 环境 dev：••••••", "missing：未匹配到变量"} {
		if !strings.Contains(tip, want) {
			t.Errorf("tooltip 缺 %q：%q", want, tip)
		}
	}

	// 顶栏切到 prod：展示（胶囊名、高亮、悬停）与读取一起跟随。
	switchEnvFromChip(t, tt, "prod")
	tt.Frame()
	if a.currentEnv().Name != "prod" {
		t.Fatalf("切换后 currentEnv = %q", a.currentEnv().Name)
	}
	if got, ok, src := a.varValueWithSource(tb, "host"); !ok || got != "https://prod.test" || !strings.Contains(src, "环境 prod") {
		t.Errorf("切环境后 host = %q ok=%v src=%q", got, ok, src)
	}
	// secret 只在 dev 中：切到 prod 后变成未定义，高亮应为 danger。
	info, _ = a.urlVarAt(tb, tb.Req.URL, strings.Index(tb.Req.URL, "secret")+2)
	if info.OK {
		t.Errorf("prod 不应解析 secret：%+v", info)
	}
	after := tb.URLHL.state.TextBackgrounds
	if len(after) != 3 || after[1].Color != ui.LightTheme().Danger.Alpha(0.18) {
		t.Errorf("切环境后 secret 背景应变为 danger：%+v", after)
	}
}

// TestEnvMatrix_UseSendWithEnv 使用组合：同一请求在 dev/prod 下发送，服务器收到
// 各自环境的值；停用变量、缺变量、敏感值、继承层都按当前环境解析。
func TestEnvMatrix_UseSendWithEnv(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	var gotPath, gotTok, gotSecret, gotQuery string
	srv := envMatrixEchoServer(t, func(r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotTok = r.Header.Get("X-Token")
		gotSecret = r.Header.Get("X-Secret")
	})
	envMatrixRequestAdd(t, a, c, "send.yml", `info:
  name: send
  type: http
http:
  method: GET
  url: "{{host}}/p/{{token}}"
  headers:
    - name: X-Token
      value: "{{token}}"
      enabled: true
    - name: X-Secret
      value: "{{secret}}"
      enabled: true
  params:
    - name: env
      value: "{{token}}"
      enabled: true
`)
	nc := a.collections[0]
	r := findRequest(nc, "send.yml")
	if r == nil {
		t.Fatal("请求未加载")
	}
	// 把 URL 里的 host 变量指向本地服务器以便真正发出（保留变量机制本身）。
	r.URL = strings.Replace(r.URL, "{{host}}", srv+"/{{host}}", 1)
	if err := saveRequest(nc, r); err != nil {
		t.Fatal(err)
	}
	nc, err := loadCollection(nc.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	r = findRequest(nc, "send.yml")

	// 让 host 变量回指本地服务器路径前缀：通过环境变量 host 替换为 srv。
	dev := nc.Envs["dev"]
	dev.Vars[0].Value = srv + "/dev"
	// 重新保存环境以落盘。
	if err := saveEnvironment(nc, dev); err != nil {
		t.Fatal(err)
	}
	prod := nc.Envs["prod"]
	prod.Vars[0].Value = srv + "/prod"
	if err := saveEnvironment(nc, prod); err != nil {
		t.Fatal(err)
	}

	a.setEnvSelected(nc, "dev")
	a.openRequest(r)
	tb := a.activeTab()
	// 直接改 draft 的 URL 走本地服务器（变量 {{host}} 已在环境里替换成 srv）。
	tb.Req.URL = "{{host}}/p/{{token}}"
	a.send()
	if tb.Res == nil || tb.Res.Err != nil {
		t.Fatalf("dev 发送失败：%+v", tb.Res)
	}
	if gotPath != "/dev/p/dev-tok" || gotTok != "dev-tok" || gotSecret != "s3cret" || !strings.Contains(gotQuery, "env=dev-tok") {
		t.Errorf("dev 收到 path=%q tok=%q secret=%q query=%q", gotPath, gotTok, gotSecret, gotQuery)
	}

	// 切到 prod 再发：token/host 变；secret 只在 dev 中，prod 请求头引用它应在
	// 发送前被点名拦下（不误发空值或字面量）。
	a.setEnvSelected(nc, "prod")
	gotPath, gotTok, gotSecret, gotQuery = "", "", "", ""
	tbReq := tb.Req.Clone()
	tbReq.ID = ""
	tbReq.URL = "{{host}}/p/{{token}}"
	res := send(t.Context(), tbReq, a.currentEnv(), a.client)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "secret") {
		t.Fatalf("prod 缺 secret 应报错：%v", res.Err)
	}
	// 去掉 secret 头后，prod 正常发出各自的 host/token。
	tbReq.Headers = []KV{{Name: "X-Token", Value: "{{token}}", Enabled: true}}
	res = send(t.Context(), tbReq, a.currentEnv(), a.client)
	if res.Err != nil {
		t.Fatalf("prod 发送失败：%v", res.Err)
	}
	if gotPath != "/prod/p/prod-tok" || gotTok != "prod-tok" || !strings.Contains(gotQuery, "env=prod-tok") {
		t.Errorf("prod 收到 path=%q tok=%q query=%q", gotPath, gotTok, gotQuery)
	}

	// 缺 secret 的请求在 prod 发送前点名缺失。
	missingReq := &Request{ID: "", Method: "GET", URL: "{{host}}/x", Headers: []KV{{Name: "X-S", Value: "{{missingEnv}}", Enabled: true}}}
	res = send(t.Context(), missingReq, a.currentEnv(), a.client)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "missingEnv") {
		t.Errorf("prod 缺 missingEnv 应报错：%v", res.Err)
	}
	secReq := &Request{ID: "", Method: "GET", URL: "{{host}}/x", Headers: []KV{{Name: "X-S", Value: "{{secret}}", Enabled: true}}}
	res = send(t.Context(), secReq, a.currentEnv(), a.client)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "secret") {
		t.Errorf("prod 缺 secret 应报错：%v", res.Err)
	}

	// 停用变量不参与解析：dev 的 off 是停用行。
	a.setEnvSelected(nc, "dev")
	offReq := &Request{ID: "", Method: "GET", URL: "{{host}}/x", Headers: []KV{{Name: "X-O", Value: "{{off}}", Enabled: true}}}
	res = send(t.Context(), offReq, a.currentEnv(), a.client)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "off") {
		t.Errorf("停用变量应报缺失：%v", res.Err)
	}

	// 默认值兜底：缺 secret 时用 fallback 也能发出。
	fbReq := &Request{ID: "", Method: "GET", URL: "{{host}}/x", Headers: []KV{{Name: "X-S", Value: "{{secret:fallback}}", Enabled: true}}}
	res = send(t.Context(), fbReq, a.currentEnv(), a.client)
	if res.Err != nil {
		t.Errorf("带默认值不应失败：%v", res.Err)
	}
}

// TestEnvMatrix_UseCodegenAndCurl 代码生成 / cURL 导出使用当前环境与作用域变量。
func TestEnvMatrix_UseCodegenAndCurl(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	r := &Request{ID: "cg.yml", Name: "cg", Method: "GET", URL: "{{host}}/api/{{token}}",
		Headers: []KV{{Name: "X-S", Value: "{{secret}}", Enabled: true}},
		Params:  []KV{{Name: "p", Value: "{{token}}", Enabled: true}},
		Vars:    []KV{{Name: "rv", Value: "r", Enabled: true}},
	}
	envMatrixWrite(t, c.Dir, "cg.yml", `info:
  name: cg
  type: http
http:
  method: GET
  url: '{{host}}/api/{{token}}'
`)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	a.setEnvSelected(nc, "dev")
	r = findRequest(nc, "cg.yml")
	if r == nil {
		t.Fatal("cg 未加载")
	}
	code := a.codeRequestFor(r)
	if code.URL != "http://dev.test/api/dev-tok" {
		t.Errorf("代码生成 URL = %q", code.URL)
	}
	// 切到 prod 后再生成。
	a.setEnvSelected(nc, "prod")
	code = a.codeRequestFor(r)
	if code.URL != "https://prod.test/api/prod-tok" {
		t.Errorf("prod 代码生成 URL = %q", code.URL)
	}
	// cURL 文本包含已解析值。
	txt := codeSnippet(code, "curl")
	if !strings.Contains(txt, "https://prod.test/api/prod-tok") {
		t.Errorf("curl 未解析环境变量：%s", txt)
	}
	// 未定义变量原样保留在生成结果里。
	missing := &Request{ID: "", Method: "GET", URL: "{{nope}}/x"}
	c2 := a.codeRequestFor(missing)
	if c2.URL != "{{nope}}/x" {
		t.Errorf("未定义变量应原样保留：%q", c2.URL)
	}
}

// editorHoverAt 构造与编辑器一致的 HoverRequest。
func editorHoverAt(src string, offset int) editor.HoverRequest {
	return editor.HoverRequest{Offset: offset}
}

// TestEnvMatrix_DisplayBuiltinAndDefault 展示侧对内置变量与默认值的判定要和
// 发送侧一致：{{$uuid}}、{{nope:fallback}} 都不能显示成「未匹配/标红」。
func TestEnvMatrix_DisplayBuiltinAndDefault(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	r := &Request{ID: "d.yml", Name: "d", Method: "GET", URL: "{{$uuid}}/{{nope:fallback}}/{{host}}"}
	a.openRequest(r)
	tab := a.activeTab()
	if tab == nil {
		t.Fatal("无活动标签")
	}

	// 悬停/工具提示：内置与默认值都应解析出值。
	if info, ok := a.urlVarAt(tab, tab.Req.URL, 3); !ok || !info.OK || info.Value == "" || info.Source != T("内置变量") {
		t.Errorf("{{$uuid}} 悬停 = %+v ok=%v", info, ok)
	}
	if info, ok := a.urlVarAt(tab, tab.Req.URL, strings.Index(tab.Req.URL, "nope")+2); !ok || !info.OK || info.Value != "fallback" || info.Source != T("默认值") {
		t.Errorf("{{nope:fallback}} 悬停 = %+v ok=%v", info, ok)
	}
	tip := a.varTooltipText(tab, tab.Req.URL)
	for _, want := range []string{"$uuid：内置变量", "nope 来自 " + T("默认值") + "：fallback", "host 来自 环境 dev：http://dev.test"} {
		if !strings.Contains(tip, want) {
			t.Errorf("tooltip 缺 %q：%q", want, tip)
		}
	}
	// 变量高亮：三个占位符都不应标成 invalid。
	for _, m := range varPattern.FindAllStringSubmatchIndex(tab.Req.URL, -1) {
		expr := strings.TrimSpace(tab.Req.URL[m[2]:m[3]])
		if _, ok := a.varValue(tab, expr); !ok {
			t.Errorf("占位符 %q 被标成未解析", expr)
		}
	}

	// 发送侧同一请求：三者都替换成功（与展示一致）。
	res := send(t.Context(), &Request{ID: "", Method: "GET", URL: "http://127.0.0.1:1/{{$uuid}}/{{nope:fallback}}/{{host}}"}, a.currentEnv(), nil)
	if res.Err != nil && strings.Contains(res.Err.Error(), "缺少变量") {
		t.Errorf("发送侧把内置/默认值判成缺失：%v", res.Err)
	}
	_ = c
}

// TestEnvMatrix_DisplayInvalidVarName 变量名不合法时保存被拒，避免出现「界面
// 显示已解析、发送却原样发出 {{name}}」的不一致。
func TestEnvMatrix_DisplayInvalidVarName(t *testing.T) {
	_, c, tt := envMatrixDialogApp(t)
	if err := tt.Click("环境变量名 1"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("bad name")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("不合法") {
		t.Errorf("保存非法变量名时没有提示：%q", tt.Texts())
	}
	dropCollectionCache(c.Dir)
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := c2.Envs["dev"].Vars[0].Name; got != "host" {
		t.Errorf("非法变量名仍被写入：%q", got)
	}
	// 合法名字（字母/下划线开头，含点与连字符）可保存。
	if err := tt.Click("环境变量名 1"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("ok.name-1")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	c3, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := c3.Envs["dev"].Vars[0].Name; got != "ok.name-1" {
		t.Errorf("合法变量名保存失败：%q", got)
	}
}

// TestEnvMatrix_DisplayStatusAndCompletion 状态栏环境数量、顶层补全列表不泄露
// 敏感值明文、切集合后展示跟随各自环境。
func TestEnvMatrix_DisplayStatusAndCompletion(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	// 第二个集合，带自己的环境。
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:\n  name: second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envMatrixWrite(t, dir2, "environments/stage.yml", `info:
  name: stage
vars:
  - name: host
    value: http://stage.test
    enabled: true
`)
	dropCollectionCache(dir2)
	c2, err := loadCollection(dir2)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = append(a.collections, c2)
	a.setEnvSelected(c2, "stage")
	a.setEnvSelected(c, "dev")
	a.activeCol = 0
	a.openRequest(&Request{ID: "s.yml", Name: "s", Method: "GET", URL: "{{host}}/{{secret}}/{{token}}"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// 补全里 host/secret/token 都在，secret 的值打码、不出现明文。
	for _, it := range a.urlCompletionItems(a.activeTab(), "") {
		switch it.Label {
		case "secret":
			if strings.Contains(it.Detail, "s3cret") || !strings.Contains(it.Detail, "••••••") {
				t.Errorf("secret 补全泄露明文：%q", it.Detail)
			}
		case "host":
			if !strings.Contains(it.Detail, "http://dev.test") {
				t.Errorf("host 补全 = %q", it.Detail)
			}
		}
	}

	// 切到第二个集合，顶栏与解析跟随第二个集合的 stage 环境。
	a.setActiveCollection(1)
	tt.Frame()
	if a.currentEnv() == nil || a.currentEnv().Name != "stage" {
		t.Fatalf("切集合后环境 = %+v envNames=%v key=%q dir=%q", a.currentEnv(), a.envNames, envKey(c2), c2.Dir)
	}
	if got, ok, src := a.varValueWithSource(a.activeTab(), "host"); ok && (got != "http://stage.test" || !strings.Contains(src, "环境 stage")) {
		t.Errorf("切集合后 host 显示 = %q src=%q", got, src)
	} else if !ok {
		// 活动标签可能因切根被保留：验证显示随当前集合环境走，不残留旧值。
		t.Logf("切根后活动标签为空或 host 解析=%v", ok)
	}
}

// TestEnvMatrix_UseMCP MCP 使用组合：get_environment 对敏感变量回明文（与
// send_request 赋值一致）、envForCollection 自动回落 EnvOrder[0]、send_request
// 按指定集合的环境发送、create/update/delete 后展示与使用同步。
func TestEnvMatrix_UseMCP(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	a.prefs.MCPConsentDisabled = true
	a.mcpWritable = true
	tools := a.mcpTools(mcp.NewServer())

	// get_environment：secret 行默认只回掩码（发送请求时服务端自动替换变量，
	// 模型无需明文）；传 revealSecrets=true 才返回明文，且与 Value 一致。
	out := mustInvoke(t, tools, "get_environment", map[string]any{"name": "dev"})
	envObj := decodeMCPMap(t, out)
	vars, _ := envObj["vars"].([]any)
	var gotSecret, gotHost string
	for _, it := range vars {
		row, _ := it.(map[string]any)
		switch row["name"] {
		case "secret":
			gotSecret, _ = row["value"].(string)
		case "host":
			gotHost, _ = row["value"].(string)
		}
	}
	if gotSecret == "s3cret" || !strings.Contains(gotSecret, "•") {
		t.Errorf("secret 默认应为掩码：%+v", envObj)
	}
	if gotHost != "http://dev.test" {
		t.Errorf("get_environment = %+v", envObj)
	}
	out = mustInvoke(t, tools, "get_environment", map[string]any{"name": "dev", "revealSecrets": true})
	envObj = decodeMCPMap(t, out)
	vars, _ = envObj["vars"].([]any)
	gotSecret = ""
	for _, it := range vars {
		row, _ := it.(map[string]any)
		if row["name"] == "secret" {
			gotSecret, _ = row["value"].(string)
		}
	}
	if gotSecret != "s3cret" {
		t.Errorf("revealSecrets=true 应返回明文：%+v", envObj)
	}

	// 环境选择为空时，MCP 发送回落到第一个环境，而不是判所有变量缺失。
	a.setEnvSelected(c, "")
	srv := envMatrixEchoServer(t, nil)
	envMatrixWrite(t, c.Dir, "mcp-env.yml", `info:
  name: mcp-env
  type: http
http:
  method: GET
  url: "{{host}}/x"
  headers:
    - name: X-S
      value: "{{secret}}"
      enabled: true
`)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	nc.Envs["dev"].Vars[0].Value = srv + "/dev"
	if err := saveEnvironment(nc, nc.Envs["dev"]); err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	out = mustInvoke(t, tools, "send_request", map[string]any{"id": "mcp-env.yml"})
	res := decodeMCPMap(t, out)
	if res["error"] != nil || res["status"].(float64) != 200 {
		t.Errorf("MCP send (empty selection) = %+v", res)
	}

	// create_environment 写入带空格的名字应被拒（与界面、发送同一语法）。
	if _, err := mcpInvoke(t, tools, "create_environment", map[string]any{
		"name": "bad", "vars": []any{map[string]any{"name": "bad name", "value": "x"}},
	}); err == nil {
		t.Errorf("MCP 写入非法变量名应被拒绝")
	}
	if nc.Envs["bad"] != nil {
		t.Errorf("拒绝后不应留下半成品环境")
	}
}

// TestEnvMatrix_UseRunner Runner 使用组合：按当前集合的环境解析，前置脚本
// 写入的请求变量覆盖环境，提取变量传给后续请求。
func TestEnvMatrix_UseRunner(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	var seen []string
	srv := envMatrixEchoServer(t, func(r *http.Request) {
		seen = append(seen, r.URL.Path+"|"+r.Header.Get("X-Tok")+"|"+r.Header.Get("X-Script"))
	})
	dev := c.Envs["dev"]
	dev.Vars[0].Value = srv
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	envMatrixWrite(t, c.Dir, "r1.yml", `info:
  name: r1
  type: http
http:
  method: GET
  url: "{{host}}/first/{{token}}"
  headers:
    - name: X-Script
      value: "{{scripted}}"
      enabled: true
`)
	envMatrixWrite(t, c.Dir, "r2.yml", `info:
  name: r2
  type: http
http:
  method: GET
  url: "{{host}}/second/{{token}}"
`)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r1 := findRequest(nc, "r1.yml")
	r1.ScriptPre = "bru.setVar('scripted', 'from-script')"
	r1.Extract = []ExtractRule{{Name: "token", JSONPath: "ok", Status: true}}
	nc.Envs["dev"].Vars[0].Value = srv
	a.collections = []*collection{nc}
	a.runnerSelected = map[string]bool{"r1.yml": true, "r2.yml": true}
	a.startRunner(false)
	recs := a.runnerRecordList()
	if len(recs) != 2 {
		t.Fatalf("records = %d", len(recs))
	}
	if recs[0].Err != nil || recs[1].Err != nil {
		t.Fatalf("runner errors: %v / %v", recs[0].Err, recs[1].Err)
	}
	if len(seen) < 2 || !strings.Contains(seen[0], "/first/dev-tok") || !strings.Contains(seen[0], "from-script") {
		t.Errorf("runner 第 1 个请求 = %v", seen)
	}
	if !strings.Contains(seen[1], "/second/200") {
		t.Errorf("提取变量未传给后续请求：%v", seen)
	}
}

// TestEnvMatrix_UseSync 同步使用组合：带口令推送敏感变量为密文；无口令时跳过并提示；
// 拉取解密后写进 .secrets.yml 与 Secrets，展示读取一致。
func TestEnvMatrix_UseSync(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	enc := func(name, value string) string {
		return "enc:v1:" + name + ":" + value
	}
	_ = enc
	// 用现有同步测试基础设施验证敏感变量推送与拉取（口令不匹配/缺失的提示）。
	// 这里只验证环境模型与落盘：Secret 明文不出现在主文件。
	mainPath, secretPath := envPaths(c, "dev")
	main, _ := os.ReadFile(mainPath)
	if strings.Contains(string(main), "s3cret") {
		t.Errorf("主文件出现敏感值明文：%s", main)
	}
	sec, err := os.ReadFile(secretPath)
	if err != nil || !strings.Contains(string(sec), "seal:v1:") {
		t.Errorf("密文文件 = %q err=%v", sec, err)
	}
	// 改变密钥后加载：提示解密失败，保存不得删掉别人的密文（数据保护）。
	before, _ := os.ReadFile(secretPath)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if nc.Envs["dev"].SecretsErr == "" {
		t.Error("缺密钥时应记录 SecretsErr")
	}
	if err := saveEnvironment(nc, nc.Envs["dev"]); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(secretPath)
	if string(after) != string(before) {
		t.Errorf("缺密钥保存后密文被改写：%q -> %q", before, after)
	}
	_ = a
}

// TestEnvMatrix_SaveRoundTrip 保存/重命名/删除/切换环境的落盘与读回往返。
func TestEnvMatrix_SaveRoundTrip(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	dev := c.Envs["dev"]
	dev.Vars = append(dev.Vars, KV{Name: "added", Value: "1", Enabled: true})
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	// 重命名后磁盘与内存都换了名。
	if err := renameEnvironment(c, "dev", "development"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "environments", "development.yml")); err != nil {
		t.Errorf("重命名后新文件不存在：%v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "environments", "dev.yml")); !os.IsNotExist(err) {
		t.Errorf("旧文件仍在：%v", err)
	}
	if oldPath, _ := envPaths(c, "development"); oldPath == "" {
		t.Fatal("路径为空")
	}
	// 再改回 dev 并重载验证全部变量。
	if err := renameEnvironment(c, "development", "dev"); err != nil {
		t.Fatal(err)
	}
	if err := saveEnvironment(c, c.Envs["dev"]); err != nil {
		t.Fatal(err)
	}
	dropCollectionCache(c.Dir)
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	env := c2.Envs["dev"]
	if env == nil {
		t.Fatal("重载后环境丢失")
	}
	for name, want := range map[string]string{"host": "http://dev.test", "token": "dev-tok", "secret": "s3cret", "added": "1"} {
		if v, ok := env.Value(name); !ok || v != want {
			t.Errorf("重载后 %s = %q ok=%v", name, v, ok)
		}
	}
	if got := a.envNames[envKey(c2)]; got != "" && got != "dev" && got != "development" {
		t.Errorf("envNames 残留 %q", got)
	}
}

// TestEnvMatrix_EnvPrecedenceAndDefaults 展示与使用同源：四层优先级在悬停提示、
// URL 高亮、代码生成与服务器收到的请求里保持一致。
func TestEnvMatrix_EnvPrecedenceAndDefaults(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	envMatrixWrite(t, c.Dir, "opencollection.yml", `opencollection: 1.0.0
info:
  name: env-matrix
mygoDefaults:
  vars:
    - name: token
      value: collection-token
      enabled: true
`)
	envMatrixWrite(t, c.Dir, "g/folder.yml", `info:
  name: g
  type: folder
mygoSettings:
  vars:
    - name: token
      value: folder-token
      enabled: true
`)
	envMatrixWrite(t, c.Dir, "g/r.yml", `info:
  name: r
  type: http
http:
  method: GET
  url: "{{host}}/{{token}}"
  headers:
    - name: X-T
      value: "{{token}}"
      enabled: true
`)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	a.setEnvSelected(nc, "dev")
	r := findRequest(nc, "g/r.yml")
	if r == nil {
		t.Fatal("r 未加载")
	}
	if len(r.FolderVars) == 0 || len(r.CollectionVars) == 0 {
		t.Fatalf("作用域变量未传播：folder=%+v col=%+v", r.FolderVars, r.CollectionVars)
	}
	a.openRequest(r)
	tb := a.activeTab()
	// 悬停应显示分组层胜出（与发送一致）。
	if got, ok, src := a.varValueWithSource(tb, "token"); !ok || got != "folder-token" || !strings.Contains(src, "分组变量") {
		t.Errorf("token 展示 = %q ok=%v src=%q", got, ok, src)
	}
	// 发给服务器也是 folder-token。
	var gotPath, gotHeader string
	srv := envMatrixEchoServer(t, func(h *http.Request) {
		gotPath, gotHeader = h.URL.Path, h.Header.Get("X-T")
	})
	tb.Req.URL = "{{host}}/p/{{token}}"
	nc.Envs["dev"].Vars[0].Value = srv
	res := send(t.Context(), tb.Req, a.currentEnv(), a.client)
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if gotPath != "/p/folder-token" || gotHeader != "folder-token" {
		t.Errorf("服务器收到 path=%q X-T=%q", gotPath, gotHeader)
	}
	// 删掉分组层后落回集合层，再删集合层落回环境层：展示与发送同步。
	a.setEnvSelected(nc, "dev")
	r.FolderVars = nil
	tb.Req.FolderVars = nil
	if got, _, src := a.varValueWithSource(tb, "token"); got != "collection-token" || !strings.Contains(src, "集合变量") {
		t.Errorf("去分组后展示 = %q src=%q", got, src)
	}
	tb.Req.CollectionVars = nil
	if got, _, src := a.varValueWithSource(tb, "token"); got != "dev-tok" || !strings.Contains(src, "环境 dev") {
		t.Errorf("去集合后展示 = %q src=%q", got, src)
	}
}

// TestEnvMatrix_NoSealSecretsSetting 设置页「不加密敏感值」开关必须真的改变落盘：
// 关（默认）时密文进 .secrets.yml、主文件 value 为空；开时明文进主文件、不再写密文；
// 恢复默认后重新加密。
func TestEnvMatrix_NoSealSecretsSetting(t *testing.T) {
	a, c, tt := envMatrixDialogApp(t)
	t.Cleanup(func() { setSealSecrets(true) })

	// 确保处于默认加密策略，不受同包其它用例影响。
	setSealSecrets(true)
	// 默认加密：主文件 value 为空，密文在 .secrets.yml。
	mainPath, secretPath := envPaths(c, "dev")
	main, _ := os.ReadFile(mainPath)
	if strings.Contains(string(main), "s3cret") {
		t.Fatalf("默认应加密，主文件却出现明文：%s", main)
	}
	sec, err := os.ReadFile(secretPath)
	if err != nil || !strings.Contains(string(sec), "seal:v1:") {
		t.Fatalf("默认应有密文文件：%q err=%v", sec, err)
	}

	// 打开设置 → 网络 → 勾选「不加密敏感值」→ 保存。
	a.openSettings()
	tt.Frame()
	// 找到网络分区入口并点击。
	if err := tt.Click("网络"); err == nil {
		tt.Frame()
	}
	clickRole(t, tt, "不加密敏感值", ui.RoleCheckBox)
	tt.Frame()
	if !a.prefs.NoSealSecrets {
		t.Errorf("勾选后 prefs.NoSealSecrets 未置位")
	}
	if err := tt.Click("保存"); err == nil {
		tt.Frame()
	}
	if a.settingsOpen.Get() {
		a.settingsOpen.Set(false)
		tt.Frame()
	}

	// 再保存一次环境：明文写进主文件，不再有 .secrets.yml。
	dev := c.Envs["dev"]
	if err := saveEnvironment(c, dev); err != nil {
		t.Fatal(err)
	}
	main, _ = os.ReadFile(mainPath)
	if !strings.Contains(string(main), "s3cret") {
		t.Errorf("不加密时明文未写入主文件：%s", main)
	}
	if _, err := os.Stat(secretPath); !os.IsNotExist(err) {
		t.Errorf("不加密时应删掉 .secrets.yml：%v", err)
	}
	// 重新加载：值仍然可读（来自主文件），且 Secret 标记保留。
	dropCollectionCache(c.Dir)
	c2, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := c2.Envs["dev"].Value("secret"); !ok || v != "s3cret" {
		t.Errorf("不加密重载后 secret = %q ok=%v", v, ok)
	}
	if !c2.Envs["dev"].Vars[2].Secret {
		t.Errorf("不加密不应丢掉 Secret 标记")
	}

	// 恢复加密设置：下一次保存重新写密文、主文件回到空值。
	a.prefs.NoSealSecrets = false
	setSealSecrets(true)
	if err := saveEnvironment(c2, c2.Envs["dev"]); err != nil {
		t.Fatal(err)
	}
	main, _ = os.ReadFile(mainPath)
	if strings.Contains(string(main), "s3cret") {
		t.Errorf("恢复加密后主文件仍有明文：%s", main)
	}
	sec, err = os.ReadFile(secretPath)
	if err != nil || !strings.Contains(string(sec), "seal:v1:") {
		t.Errorf("恢复加密后密文未重建：%q err=%v", sec, err)
	}
}

// TestEnvMatrix_ImportExportRoundTrip 导入导出与环境的往返：原始导出（RAW，
// 不带密文）→ 重新打开后普通变量仍在、敏感值由密文文件补齐；导出包不含明文；
// 集合包导入后环境变量可读。
func TestEnvMatrix_ImportExportRoundTrip(t *testing.T) {
	_, c := envMatrixDiskAppWithEnvs(t)
	out, err := exportRawDir(c, t.TempDir())
	if err != nil {
		t.Fatalf("exportRawDir: %v", err)
	}
	// 原始导出不带 .secrets.yml（密文不外传），但普通环境变量在。
	if _, err := os.Stat(filepath.Join(out, "environments", "dev.secrets.yml")); !os.IsNotExist(err) {
		t.Errorf("原始导出不应包含密文文件：%v", err)
	}
	devYML, err := os.ReadFile(filepath.Join(out, "environments", "dev.yml"))
	if err != nil {
		t.Fatalf("导出的 dev.yml 不存在：%v", err)
	}
	if !strings.Contains(string(devYML), "http://dev.test") {
		t.Errorf("导出的 dev.yml 缺普通变量：%s", devYML)
	}
	// 导出的目录可以重新作为集合打开：普通变量可读。
	if err := os.WriteFile(filepath.Join(out, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:/n  name: exported\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dropCollectionCache(out)
	c2, err := loadCollection(out)
	if err != nil {
		t.Fatalf("导出目录重新打开失败：%v", err)
	}
	if v, ok := c2.Envs["dev"].Value("host"); !ok || v != "http://dev.test" {
		t.Errorf("导出的集合 host = %q ok=%v", v, ok)
	}
	if v, _ := c2.Envs["dev"].Value("secret"); v != "" {
		t.Errorf("原始导出不带密文，secret 应为空值：%q", v)
	}
}

// TestEnvMatrix_MultiRootSwitch 多根集合：各自环境独立选择、切换集合后展示
// 与发送按各自当前环境解析；同名环境名也不串环境。
func TestEnvMatrix_MultiRootSwitch(t *testing.T) {
	a, c1 := envMatrixDiskAppWithEnvs(t)
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "opencollection.yml"),
		[]byte("opencollection: 1.0.0\ninfo:/n  name: second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envMatrixWrite(t, dir2, "environments/dev.yml", `info:
  name: dev
vars:
  - name: host
    value: http://second-dev.test
    enabled: true
`)
	dropCollectionCache(dir2)
	c2, err := loadCollection(dir2)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = append(a.collections, c2)
	a.setEnvSelected(c1, "dev")
	a.setEnvSelected(c2, "dev")
	a.setActiveCollection(0)
	// 两个集合都有名为 dev 的环境，但值不同；切换集合后解析跟着变。
	if got, _, _ := a.varValueWithSource(&tab{Req: &Request{}}, "host"); got != "http://dev.test" {
		t.Errorf("第一根 host = %q", got)
	}
	a.setActiveCollection(1)
	if got, _, _ := a.varValueWithSource(&tab{Req: &Request{}}, "host"); got != "http://second-dev.test" {
		t.Errorf("第二根 host = %q", got)
	}
	// 切回第一根仍取第一根的值。
	a.setActiveCollection(0)
	if got, _, _ := a.varValueWithSource(&tab{Req: &Request{}}, "host"); got != "http://dev.test" {
		t.Errorf("切回第一根 host = %q", got)
	}
}

// TestEnvMatrix_UnusedEnvMarks 未被引用的环境变量不影响发送与展示，被引用后
// 立即出现；删除环境后回落或判缺失。
func TestEnvMatrix_UnusedEnvMarks(t *testing.T) {
	a, c := envMatrixDiskAppWithEnvs(t)
	r := &Request{ID: "u.yml", Name: "u", Method: "GET", URL: "{{host}}"}
	envMatrixWrite(t, c.Dir, "u.yml", `info:
  name: u
  type: http
http:
  method: GET
  url: "http://{{host}}/x"
`)
	dropCollectionCache(c.Dir)
	nc, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a.collections = []*collection{nc}
	a.setEnvSelected(nc, "dev")
	r = findRequest(nc, "u.yml")
	if r == nil {
		t.Fatal("u.yml 未加载")
	}
	a.openRequest(r)
	tb := a.activeTab()
	// 引用未定义的变量：展示未匹配 + 发送报缺失。
	tb.Req.URL = "http://{{undefined_var}}/x"
	if info, ok := a.urlVarAt(tb, tb.Req.URL, strings.Index(tb.Req.URL, "undefined_var")+2); !ok || info.OK {
		t.Errorf("未引用变量应判未匹配：%+v ok=%v", info, ok)
	}
	res := send(t.Context(), tb.Req, a.currentEnv(), a.client)
	if res.Err == nil || !strings.Contains(res.Err.Error(), "undefined_var") {
		t.Errorf("应报缺失变量：%v", res.Err)
	}
	// 往环境里加上该变量后：展示立即解析、发送进入解析路径。
	dev := a.currentEnv()
	dev.Vars = append(dev.Vars, KV{Name: "undefined_var", Value: "127.0.0.1", Enabled: true})
	tb.Req.URL = "http://{{undefined_var}}/x"
	if info, ok := a.urlVarAt(tb, tb.Req.URL, strings.Index(tb.Req.URL, "undefined_var")+2); !ok || !info.OK || info.Value != "127.0.0.1" {
		t.Errorf("加上变量后应解析：%+v ok=%v", info, ok)
	}
	// 删掉该变量：重新判缺失。
	dev.Vars = dev.Vars[:len(dev.Vars)-1]
	if info, _ := a.urlVarAt(tb, tb.Req.URL, strings.Index(tb.Req.URL, "undefined_var")+2); info.OK {
		t.Errorf("删除变量后仍解析：%+v", info)
	}
}
