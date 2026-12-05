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
	// 概览是固定的第一个标签，不需要先打开请求。
	a.setActiveCollection(0)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("标签：概览"); err != nil {
		t.Fatalf("打开概览：%v", err)
	}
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
	if !a.mockColOpen {
		t.Fatal("没有打开集合 Mock 设置")
	}
	if a.mockPanelOpen {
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
	a.mockPanelOpen = true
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
