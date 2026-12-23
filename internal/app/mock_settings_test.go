package app

// 集合级 Mock 设置：概览的入口打开的是「这个集合」的设置，底栏面板只负责开关，
// 规则编辑写回请求 YAML 并即时反映到服务端路由。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// mockSettingsApp 造一个磁盘集合：两个请求，其中一个带 mock 规则。
func mockSettingsApp(t *testing.T) (*app, *ui.Tester, *collection) {
	t.Helper()
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "用户列表"); err != nil {
		t.Fatal(err)
	}
	if _, err := createRequest(c, "", "创建用户"); err != nil {
		t.Fatal(err)
	}
	var err error
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	get := findRequest(c, "用户列表.yml")
	get.Method, get.URL = "GET", "http://example.test/users"
	if err := saveRequest(c, get); err != nil {
		t.Fatal(err)
	}
	post := findRequest(c, "创建用户.yml")
	post.Method, post.URL = "POST", "http://example.test/users"
	post.Mock = &mockRule{Status: 201, DelayMs: 30}
	if err := saveRequest(c, post); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}

	a := newApp([]*collection{c})
	// 概览现在是普通页签，先打开它（真实启动时 main 也会这么做）。
	a.setActiveCollection(0)
	a.openOverview()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt, c
}

// TestMockSettingsFromOverview 概览的「Mock 设置」进的是本集合的设置，不是全局面板。
func TestMockSettingsFromOverview(t *testing.T) {
	a, tt, col := mockSettingsApp(t)

	if err := tt.Click("概览 Mock 设置"); err != nil {
		t.Fatalf("点概览 Mock 设置：%v", err)
	}
	tt.Frame()
	if !a.mockColOpen.Get() {
		t.Fatal("没有打开集合 Mock 设置")
	}
	if a.mockPanelOpen.Get() {
		t.Error("概览按钮不该打开全局服务面板")
	}
	if a.mockCol != col {
		t.Errorf("打开的集合不对：%v", a.mockCol)
	}
	if !tt.HasText("Mock · " + col.Name) {
		t.Errorf("标题应带集合名：%q", tt.Texts())
	}
	// 路由预览应把两条路由都列出来。
	if !tt.HasText("路由预览（2 条）") {
		t.Errorf("路由预览数量不对：%q", tt.Texts())
	}
	if !tt.HasText("GET") || !tt.HasText("POST") {
		t.Errorf("路由表没有方法列：%q", tt.Texts())
	}
	// 带规则的请求，来源应显示「请求规则」，状态 201。
	if !tt.HasText("请求规则") {
		t.Errorf("来源列没有标出请求规则：%q", tt.Texts())
	}
	if !tt.HasText("查看 201") && !tt.HasText("201") {
		t.Errorf("规则的状态码没显示：%q", tt.Texts())
	}
}

// TestMockCollectionSwitchInDialog 弹窗里的开关与底栏共享同一状态。
func TestMockCollectionSwitchInDialog(t *testing.T) {
	a, tt, col := mockSettingsApp(t)
	a.openMockSettings(col)
	tt.Frame()
	key := mockRootKey(col)
	if !a.mockRootEnabled(col) {
		t.Fatal("默认应启用")
	}
	clickRole(t, tt, "集合 Mock 开关", ui.RoleCheckBox)
	tt.Frame()
	if a.mockRootEnabled(col) {
		t.Error("取消勾选后集合仍是启用的")
	}
	if len(a.mockEnabledCollections()) != 0 {
		t.Errorf("停用后仍有 %d 个集合在服务", len(a.mockEnabledCollections()))
	}
	// 再打开
	clickRole(t, tt, "集合 Mock 开关", ui.RoleCheckBox)
	tt.Frame()
	if !a.mockRoots[key] {
		t.Error("重新启用没有写回开关状态")
	}
}

// TestMockRuleEditorSavesToRequest 选中路由 → 改状态码/延迟/响应体 → 保存：
// 写回请求 YAML，并出现在服务端路由里。
func TestMockRuleEditorSavesToRequest(t *testing.T) {
	a, tt, col := mockSettingsApp(t)
	a.openMockSettings(col)
	tt.Frame()

	// 选中 GET 那条（没有规则）。
	if err := tt.Click("Mock 路由 GET /users"); err != nil {
		t.Fatalf("选中路由：%v", err)
	}
	tt.Frame()
	if a.mockSelID == "" {
		t.Fatal("没有选中行")
	}

	clickInput(t, tt, "Mock 状态码")
	tt.Type("418")
	clickInput(t, tt, "Mock 延迟")
	tt.Type("25")
	clickInput(t, tt, "Mock 响应体")
	tt.Type(`{"teapot":true}`)
	tt.Frame()
	if err := tt.Click("保存规则"); err != nil {
		t.Fatalf("保存规则：%v", err)
	}
	tt.Frame()

	// 落盘
	reloaded, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	req := findRequest(reloaded, "用户列表.yml")
	if req == nil || req.Mock == nil {
		t.Fatalf("请求的 Mock 规则没写进文件：%+v", req)
	}
	if req.Mock.Status != 418 || req.Mock.DelayMs != 25 || !strings.Contains(req.Mock.Body, "teapot") {
		t.Errorf("规则内容不对：%+v", req.Mock)
	}
	// 路由里也应生效
	var found bool
	for _, r := range mockRoutesFromCollections([]*collection{reloaded}) {
		if r.Method == "GET" && r.Rule != nil && r.Rule.Status == 418 {
			found = true
		}
	}
	if !found {
		t.Errorf("路由没有用上新规则：%+v", mockRoutesFromCollections([]*collection{reloaded}))
	}
}

// TestMockRuleEditorValidates 状态码/延迟的非法输入要拦下来，不改文件。
func TestMockRuleEditorValidates(t *testing.T) {
	a, tt, col := mockSettingsApp(t)
	a.openMockSettings(col)
	tt.Frame()
	if err := tt.Click("Mock 路由 GET /users"); err != nil {
		t.Fatalf("选中路由：%v", err)
	}
	tt.Frame()

	clickInput(t, tt, "Mock 状态码")
	tt.Type("99")
	if err := tt.Click("保存规则"); err != nil {
		t.Fatalf("保存规则：%v", err)
	}
	tt.Frame()
	reloaded, _ := loadCollection(col.Dir)
	if req := findRequest(reloaded, "用户列表.yml"); req != nil && req.Mock != nil {
		t.Errorf("非法状态码不该写进文件：%+v", req.Mock)
	}
	if !tt.HasText("状态码必须是 100–599 的整数") {
		t.Errorf("没有提示状态码非法：%q", tt.Texts())
	}

	// 清空状态码再填延迟 70000：同样拦下
	a.mockEditCode = ""
	clickInput(t, tt, "Mock 延迟")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("70000")
	if err := tt.Click("保存规则"); err != nil {
		t.Fatalf("保存规则：%v", err)
	}
	tt.Frame()
	if !tt.HasText("延迟必须是 0–60000 的整数毫秒") {
		t.Errorf("没有提示延迟非法：%q", tt.Texts())
	}
}

// TestMockRuleClear 清除规则后请求回到「示例/字段表/默认」的来源。
func TestMockRuleClear(t *testing.T) {
	a, tt, col := mockSettingsApp(t)
	a.openMockSettings(col)
	tt.Frame()
	if err := tt.Click("Mock 路由 POST /users"); err != nil {
		t.Fatalf("选中带规则的路由：%v", err)
	}
	tt.Frame()
	if err := tt.Click("清除 Mock 规则"); err != nil {
		t.Fatalf("清除规则：%v", err)
	}
	tt.Frame()
	// 磁盘上也要真的干净：Extra 是从旧文件继承的，只写不删会让规则重载后回来。
	if data, err := os.ReadFile(filepath.Join(col.Dir, "创建用户.yml")); err == nil {
		if strings.Contains(string(data), "mock:") {
			t.Errorf("文件里还留着 mock 块：\n%s", data)
		}
	}
	reloaded, _ := loadCollection(col.Dir)
	if req := findRequest(reloaded, "创建用户.yml"); req == nil {
		t.Fatal("请求不见了")
	} else if req.Mock != nil {
		t.Errorf("规则没被清掉：%+v", req.Mock)
	}
}

// TestMockPanelOnlyHasSwitches 底栏面板只管开关：固定端点清单与规则编辑都不在这里。
func TestMockPanelOnlyHasSwitches(t *testing.T) {
	a, tt, col := mockSettingsApp(t)
	a.mockPanelOpen.Set(true)
	tt.Frame()

	if !tt.HasText("Mock 启用 " + col.Name) {
		t.Errorf("面板里没有集合开关：%q", tt.Texts())
	}
	for _, gone := range []string{"GET /__mock/routes — 路由清单", "固定端点", "Mock 状态码"} {
		if tt.HasText(gone) {
			t.Errorf("底栏面板不该有 %q（细节在概览的 Mock 设置里）", gone)
		}
	}
	if !tt.HasText("每个集合的规则与路由在概览页的「Mock 设置」里编辑。") {
		t.Errorf("面板没有指向详细设置的说明：%q", tt.Texts())
	}
}

// TestSaveRequestClearsMockBlock 存储层：Mock 置空后必须把 YAML 里的 mock 块删掉。
// 写盘时 Extra 是从旧文件继承的，只写不删会让规则在重载后复活 —— 这正是
// 「清除规则」看起来生效、重开集合又回来的原因。
func TestSaveRequestClearsMockBlock(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "带规则"); err != nil {
		t.Fatal(err)
	}
	var err error
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(c, "带规则.yml")
	if r == nil {
		t.Fatal("请求没建出来")
	}
	r.Mock = &mockRule{Status: 201, DelayMs: 10, Body: `{"ok":true}`}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(c.Dir, "带规则.yml")
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "status: 201") {
		t.Fatalf("规则没写进文件：\n%s", data)
	}

	// 置空并保存
	r.Mock = nil
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "mock:") {
		t.Errorf("清空后文件里仍有 mock 块：\n%s", data)
	}
	reloaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := findRequest(reloaded, "带规则.yml"); got == nil {
		t.Fatal("请求不见了")
	} else if got.Mock != nil {
		t.Errorf("重载后规则又回来了：%+v", got.Mock)
	}
}

// mockPanelTwoCollections 造两个集合：甲有 2 个请求并启用，乙有 1 个请求且停用。
func mockPanelTwoCollections(t *testing.T) (*app, *ui.Tester, *collection, *collection) {
	t.Helper()
	mk := func(name string, reqs ...string) *collection {
		dir := t.TempDir()
		yml := "info:\n  name: " + name + "\nopencollection: 1.0.0\n"
		if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(yml), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := loadCollection(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, rn := range reqs {
			r, err := createRequest(c, "", rn)
			if err != nil {
				t.Fatal(err)
			}
			// A route needs a real path: an empty URL used to become "/" and
			// counted as a route, which was the bug — a request with no address
			// is not something the mock server can serve.
			r.URL = "https://example.test/" + rn
			if err := saveRequest(c, r); err != nil {
				t.Fatal(err)
			}
		}
		out, err := loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a1 := mk("甲集合", "a1", "a2")
	b1 := mk("乙集合", "b1")
	a := newApp([]*collection{a1, b1})
	a.mockRoots[mockRootKey(b1)] = false // 乙默认停用，覆盖「默认启用」
	a.mockPanelOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt, a.collections[0], a.collections[1]
}

// TestMockPanelListsEveryCollection 总览要把启用与未启用的集合都列出来，
// 每行只有开关与请求数。
func TestMockPanelListsEveryCollection(t *testing.T) {
	a, tt, on, off := mockPanelTwoCollections(t)

	// 两个分组标题 + 名称都在
	for _, want := range []string{"已启用", "未启用", on.Name, off.Name} {
		if !tt.HasText(want) {
			t.Errorf("总览缺少 %q：%q", want, tt.Texts())
		}
	}
	// 请求数量统计
	if !tt.HasText("2 个请求") {
		t.Errorf("甲集合的请求数没显示：%q", tt.Texts())
	}
	if !tt.HasText("1 个请求") {
		t.Errorf("乙集合的请求数没显示：%q", tt.Texts())
	}
	// 每行不再显示路由数（那属于集合详情）
	if tt.HasText("2 条路由") || tt.HasText("条路由") {
		t.Errorf("总览不该出现路由数：%q", tt.Texts())
	}
	// 开关状态与模型一致
	if !a.mockRootEnabled(on) || a.mockRootEnabled(off) {
		t.Errorf("开关状态不对：on=%v off=%v", a.mockRootEnabled(on), a.mockRootEnabled(off))
	}
}

// TestMockPanelToggleMovesGroup 在总览里拨开关：状态写回模型、汇总数字跟着变，
// 且行会换到另一组。
func TestMockPanelToggleMovesGroup(t *testing.T) {
	a, tt, on, off := mockPanelTwoCollections(t)
	if len(a.mockEnabledCollections()) != 1 {
		t.Fatalf("初始应只有 1 个集合启用，实际 %d", len(a.mockEnabledCollections()))
	}

	// 停用甲
	clickRole(t, tt, "Mock 启用 "+on.Name, ui.RoleCheckBox)
	tt.Frame()
	if a.mockRootEnabled(on) {
		t.Error("关掉甲的开关没生效")
	}
	if len(a.mockEnabledCollections()) != 0 {
		t.Errorf("关掉后应没有集合在服务，实际 %d", len(a.mockEnabledCollections()))
	}

	// 启用乙
	clickRole(t, tt, "Mock 启用 "+off.Name, ui.RoleCheckBox)
	tt.Frame()
	if !a.mockRootEnabled(off) {
		t.Error("打开乙的开关没生效")
	}
	if got := a.mockEnabledCollections(); len(got) != 1 || got[0] != off {
		t.Errorf("服务路由应只来自乙：%+v", got)
	}
	// 汇总句里的集合数与路由数要重算
	if !tt.HasText("当前启用 1 个集合，共 1 条动态路由") {
		t.Errorf("汇总数字没更新：%q", tt.Texts())
	}
}

// TestMockPanelDisambiguatesSameName 同名集合在总览里必须能区分，
// 否则用户（和测试）分不清自己拨的是哪一个。
func TestMockPanelDisambiguatesSameName(t *testing.T) {
	mk := func() *collection {
		dir := t.TempDir()
		yml := "info:\n  name: 同名集合\nopencollection: 1.0.0\n"
		if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(yml), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := loadCollection(dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	x, y := mk(), mk()
	a := newApp([]*collection{x, y})
	a.mockPanelOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	lx, ly := a.mockPanelLabel(a.collections[0]), a.mockPanelLabel(a.collections[1])
	if lx == ly {
		t.Fatalf("同名集合的标签相同：%q", lx)
	}
	if !strings.Contains(lx, "同名集合") || !strings.Contains(lx, "·") {
		t.Errorf("标签应带名称与目录提示：%q", lx)
	}
	// 两个开关都能被单独点到：只关掉第一个。
	clickRole(t, tt, "Mock 启用 "+lx, ui.RoleCheckBox)
	tt.Frame()
	if a.mockRootEnabled(a.collections[0]) {
		t.Error("第一个集合没被关掉")
	}
	if !a.mockRootEnabled(a.collections[1]) {
		t.Error("第二个集合被误关了")
	}
}

// TestMockStatusBarOpensOverview 底栏的 Mock 项要打开总览，而不是顺手启停服务。
// 早先它绑的是 toggleMock：「点一下以为自己要看设置，结果把服务关了」。
func TestMockStatusBarOpensOverview(t *testing.T) {
	a, tt, _, _ := mockPanelTwoCollections(t)
	a.mockPanelOpen.Set(false)
	// 让「没有顺手启停」这条断言有意义：服务标记为运行中，若按钮还是 toggle
	// 逻辑就会被切成 false。
	a.mockOn = true
	tt.Frame()
	if a.mockPanelOpen.Get() {
		t.Fatal("前提：面板应先关着")
	}
	wasOn := a.mockOn

	if err := tt.Click("Mock"); err != nil {
		t.Fatalf("点底栏 Mock：%v", err)
	}
	tt.Frame()
	if !a.mockPanelOpen.Get() {
		t.Fatal("点底栏 Mock 没有打开总览")
	}
	if a.mockOn != wasOn {
		t.Errorf("点击把服务状态改了：%v → %v", wasOn, a.mockOn)
	}
	if !tt.HasText("本地 Mock") || !tt.HasText("已启用") {
		t.Errorf("总览内容没出现：%q", tt.Texts())
	}

	// 关掉之后服务状态依旧不变。
	if err := tt.Click("关闭 Mock 面板"); err != nil {
		t.Fatalf("关闭面板：%v", err)
	}
	tt.Frame()
	if a.mockPanelOpen.Get() {
		t.Error("面板没关掉")
	}
	if a.mockOn != wasOn {
		t.Errorf("关闭面板改了服务状态：%v", a.mockOn)
	}
}
