package app

// 集合树的功能测试：排序、筛选、展开状态，以及界面上的搜索、排序按钮、
// 新建文档、重命名、删除到回收站。
//
// 模型层（treeEntries / visibleEntries / branchOpen）与界面层各测一遍：
// 模型错了界面再好也没用，界面没接上模型则用户根本点不到。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// treeFixture builds a small disk collection: two folders, three requests and
// a doc, with deliberately mixed names for sort/filter assertions.
func treeFixture(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	c := testDiskCollection(t)
	for _, name := range []string{"Beta 组", "alpha 组"} {
		if _, err := createFolder(c, "", name); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mk := func(folder, name, method, url string) {
		if _, err := createRequest(c, folder, name); err != nil {
			t.Fatal(err)
		}
		c, err = loadCollection(c.Dir)
		if err != nil {
			t.Fatal(err)
		}
		id := name + ".yml"
		if folder != "" {
			id = folder + "/" + name + ".yml"
		}
		r := findRequest(c, id)
		if r != nil {
			r.Method, r.URL = method, url
			_ = saveRequest(c, r)
		}
	}
	mk("", "创建用户", "POST", "http://example.test/users")
	mk("", "用户列表", "GET", "http://example.test/users")
	mk("Beta 组", "删除用户", "DELETE", "http://example.test/users/{id}")
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	// 启动时所有分组都是折叠的（collapseAtStartup 有意为之），界面断言前先展开。
	expandAllBranches(a)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

// expandAllBranches 展开每个集合与分组，让树行可见。
func expandAllBranches(a *app) {
	for _, col := range a.collections {
		a.setBranchOpen(collectionKey(col), true)
		var walk func([]*folder)
		walk = func(folders []*folder) {
			for _, f := range folders {
				a.setBranchOpen(folderKey(col, f), true)
				walk(f.Children)
			}
		}
		walk(col.Folders)
	}
}

// ---- 模型层：排序 ----

func TestTreeEntriesSortModes(t *testing.T) {
	a, _ := treeFixture(t)
	col := a.collections[0]

	names := func() []string {
		var out []string
		for _, e := range a.visibleEntries(col, nil) {
			out = append(out, e.name)
		}
		return out
	}

	// 0 = 顺序（按 seq，同 seq 再按名字）
	col.SortMode = 0
	if got := names(); len(got) == 0 {
		t.Fatal("树是空的")
	}
	// 1 = A→Z，不区分大小写
	col.SortMode = 1
	az := names()
	for i := 1; i < len(az); i++ {
		if strings.ToLower(az[i-1]) > strings.ToLower(az[i]) {
			t.Fatalf("A→Z 顺序不对：%v", az)
		}
	}
	// 2 = Z→A
	col.SortMode = 2
	za := names()
	for i := 1; i < len(za); i++ {
		if strings.ToLower(za[i-1]) < strings.ToLower(za[i]) {
			t.Fatalf("Z→A 顺序不对：%v", za)
		}
	}
	if strings.Join(az, ",") == strings.Join(za, ",") {
		t.Errorf("A→Z 与 Z→A 结果相同，排序没生效：%v", az)
	}
	// 小写 alpha 组 应排在 Beta 之前（大小写不敏感），而不是按字节序。
	col.SortMode = 1
	first := names()[0]
	if !strings.HasPrefix(strings.ToLower(first), "alpha") {
		t.Errorf("A→Z 首项 = %q，应是小写 alpha 开头（大小写不敏感）", first)
	}
}

// ---- 模型层：筛选 ----

func TestTreeFilterMatches(t *testing.T) {
	a, _ := treeFixture(t)
	col := a.collections[0]

	// 递归统计整棵可见树：子项在文件夹里，只数根层会漏。
	count := func(filter string) (folders, requests, docs int) {
		a.setFilter(filter)
		var walk func(f *folder)
		walk = func(f *folder) {
			for _, e := range a.visibleEntries(col, f) {
				switch e.kind {
				case entryFolder:
					folders++
					walk(e.folder)
				case entryRequest:
					requests++
				case entryDoc:
					docs++
				}
			}
		}
		walk(nil)
		return
	}

	if f, r, _ := count(""); f == 0 || r == 0 {
		t.Fatalf("不过滤时应有文件夹与请求：%d/%d", f, r)
	}
	// 按名字
	if _, r, _ := count("用户"); r != 3 {
		t.Errorf("按名字「用户」应命中 3 条请求，实际 %d", r)
	}
	// 按方法（小写输入也命中大写方法）
	if _, r, _ := count("delete"); r != 1 {
		t.Errorf("按方法 delete 应命中 1 条，实际 %d", r)
	}
	// 按 URL：三条请求都含 example.test
	if _, r, _ := count("example.test"); r != 3 {
		t.Errorf("按 URL 应命中 3 条，实际 %d", r)
	}
	// 命中子项时，父文件夹要保留（否则结果看不到）
	f, r, _ := count("删除用户")
	if r != 1 || f == 0 {
		t.Errorf("命中子项时父文件夹应保留：folders=%d requests=%d", f, r)
	}
	// 完全没有匹配
	if f, r, _ := count("绝对不存在的关键字"); f+r != 0 {
		t.Errorf("无匹配时应为空：folders=%d requests=%d", f, r)
	}
	a.setFilter("")
}

// ---- 模型层：展开状态 ----

func TestTreeBranchOpenState(t *testing.T) {
	a, _ := treeFixture(t)
	col := a.collections[0]
	key := folderKey(col, findFolder(col, "Beta 组"))

	// 启动时有意折叠（collapseAtStartup 的注释说明了原因），这里把默认行为钉住。
	a.collapseAtStartup()
	if a.branchOpen(key) {
		t.Fatal("启动折叠后分组仍是展开的")
	}
	a.setBranchOpen(key, true)
	a.setBranchOpen(key, false)
	if a.branchOpen(key) {
		t.Error("折叠后 branchOpen 仍为真")
	}
	a.setBranchOpen(key, true)
	if !a.branchOpen(key) {
		t.Error("展开后 branchOpen 为假")
	}

	// 折叠全部：所有分组都不再展开，但下次仍能单独打开。
	a.collapseAll()
	if a.branchOpen(key) {
		t.Error("折叠全部后仍有展开的分组")
	}
	a.setBranchOpen(key, true)
	if !a.branchOpen(key) {
		t.Error("折叠全部后无法单独展开")
	}
}

// ---- 界面：搜索与清空 ----

func TestTreeSearchUI(t *testing.T) {
	a, tt := treeFixture(t)

	if !tt.HasText("用户列表") {
		t.Fatalf("树里没有请求：%q", tt.Texts())
	}
	if err := tt.Click("过滤请求"); err != nil {
		t.Fatalf("点搜索框：%v", err)
	}
	tt.Type("删除用户")
	tt.Frame()

	if a.filter != "删除用户" {
		t.Fatalf("过滤词没进模型：%q", a.filter)
	}
	if !tt.HasText("删除用户") {
		t.Errorf("命中的请求没有显示：%q", tt.Texts())
	}
	if tt.HasText("创建用户") {
		t.Errorf("未命中的请求仍在树上：%q", tt.Texts())
	}

	// 清空过滤后全部回来
	if err := tt.Click("Clear"); err != nil {
		t.Fatalf("点清空过滤：%v", err)
	}
	tt.Frame()
	if a.filter != "" {
		t.Errorf("清空后模型里还有过滤词：%q", a.filter)
	}
	if !tt.HasText("创建用户") {
		t.Errorf("清空后未命中的请求没回来：%q", tt.Texts())
	}
}

// ---- 界面：排序按钮三态 ----

func TestTreeSortButtonCycles(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	col.SortMode = 0
	tt.Frame()

	seen := []int{col.SortMode}
	for i := 0; i < 3; i++ {
		found := false
		for _, label := range []string{"排序：顺序", "排序：A→Z", "排序：Z→A"} {
			if tt.HasText(label) {
				if err := tt.Click(label); err == nil {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("找不到排序按钮（文本：%q）", tt.Texts())
		}
		tt.Frame()
		seen = append(seen, col.SortMode)
	}
	// 0 → 1 → 2 → 0
	want := []int{0, 1, 2, 0}
	for i, w := range want {
		if seen[i] != w {
			t.Fatalf("排序模式序列 = %v，应为 %v", seen, want)
		}
	}
}

// ---- 界面：新建文档 ----

func TestTreeNewDocFromToolbar(t *testing.T) {
	a, tt := treeFixture(t)
	before := len(allDocs(a.collections[0]))

	if err := tt.Click("新建文档"); err != nil {
		t.Fatalf("点新建文档：%v", err)
	}
	tt.Frame()
	if !a.newDocOpen.Get() {
		t.Fatal("弹窗没打开")
	}
	clickInput(t, tt, "文档名称")
	tt.Type("集合说明")
	tt.Frame()
	if err := tt.Click("创建并打开"); err != nil {
		t.Fatalf("点创建：%v", err)
	}
	tt.Frame()

	col := a.collections[0]
	if len(allDocs(col)) != before+1 {
		t.Fatalf("文档数 %d，应为 %d", len(allDocs(col)), before+1)
	}
	found := false
	for _, d := range allDocs(col) {
		if d.Name == "集合说明" {
			found = true
			path := filepath.Join(col.Dir, filepath.FromSlash(d.Path))
			if _, err := os.Stat(path); err != nil {
				t.Errorf("文档文件没落盘：%v", err)
			}
		}
	}
	if !found {
		t.Errorf("新建的文档不在集合里：%+v", allDocs(col))
	}
	if !tt.HasText("集合说明") {
		t.Errorf("树上没有新文档：%q", tt.Texts())
	}
}

// ---- 界面：重命名请求 ----

func TestTreeRenameRequestUI(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]

	if err := tt.RightClick("创建用户"); err != nil {
		t.Fatalf("右键请求：%v", err)
	}
	if err := chooseMenuItem(tt, "重命名…"); err != nil {
		t.Fatalf("选重命名：%v", err)
	}
	tt.Frame()
	if !a.renameOpen.Get() {
		t.Fatal("重命名弹窗没打开")
	}
	clickInput(t, tt, "新名称")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("新建用户")
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatalf("点确认重命名：%v", err)
	}
	tt.Frame()

	col, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(col, "新建用户.yml") == nil {
		t.Errorf("重命名后的文件不存在：%+v", allRequests(col))
	}
	if findRequest(col, "创建用户.yml") != nil {
		t.Error("旧文件还在")
	}
}

// ---- 界面：删除到回收站 ----

func TestTreeDeleteRequestToTrash(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	before := len(allRequests(col))

	if err := tt.RightClick("用户列表"); err != nil {
		t.Fatalf("右键请求：%v", err)
	}
	if err := chooseMenuItem(tt, "删除…"); err != nil {
		t.Fatalf("选删除：%v", err)
	}
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("确认删除：%v", err)
	}
	tt.Frame()

	col, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(allRequests(col)); got != before-1 {
		t.Errorf("请求数 %d，应为 %d", got, before-1)
	}
	if findRequest(col, "用户列表.yml") != nil {
		t.Error("请求没被删掉")
	}
	if len(trashEntries(col)) == 0 {
		t.Error("删除没有进回收站")
	}
}

// ---- 界面：折叠分组隐藏子项 ----

func TestTreeCollapseHidesChildren(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	key := folderKey(col, findFolder(col, "Beta 组"))

	if !tt.HasText("删除用户") {
		t.Fatalf("展开时子项应可见：%q", tt.Texts())
	}
	a.setBranchOpen(key, false)
	tt.Frame()
	if tt.HasText("删除用户") {
		t.Errorf("折叠后子项仍可见：%q", tt.Texts())
	}
	if !tt.HasText("Beta 组") {
		t.Errorf("折叠后分组本身应留下：%q", tt.Texts())
	}
	a.setBranchOpen(key, true)
	tt.Frame()
	if !tt.HasText("删除用户") {
		t.Errorf("再展开后子项没回来：%q", tt.Texts())
	}
}

// TestTreeSearchExpandsFoldedBranches 折叠状态下搜索命中的子项要能看见。
//
// 启动时所有分支都是折叠的；早先搜索只按过滤结果渲染，命中的请求藏在折叠的
// 文件夹里，用户看到的是一棵空树，以为没搜到。现在有命中的分支在搜索期间
// 自动展开，且不写回 treeOpen —— 清空搜索要回到原来的折叠状态。
func TestTreeSearchExpandsFoldedBranches(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]
	key := folderKey(col, findFolder(col, "Beta 组"))
	a.collapseAtStartup()
	tt.Frame()

	if tt.HasText("删除用户") {
		t.Fatal("折叠时不该显示子项")
	}
	if err := tt.Click("过滤请求"); err != nil {
		t.Fatalf("点搜索框：%v", err)
	}
	tt.Type("删除用户")
	tt.Frame()
	if !tt.HasText("Beta 组") || !tt.HasText("删除用户") {
		t.Fatalf("搜索命中后应展开并显示：%q", tt.Texts())
	}
	// 只展开命中的那条路径，别把无关分组也打开。
	if tt.HasText("创建用户") || tt.HasText("用户列表") {
		t.Errorf("未命中的请求不该显示：%q", tt.Texts())
	}
	// 展开状态没有被写进 treeOpen：清空后回到折叠。
	if a.branchOpen(collectionKey(col)) || a.branchOpen(key) {
		t.Error("搜索不该改写用户的折叠状态")
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatalf("清空过滤：%v", err)
	}
	tt.Frame()
	if tt.HasText("删除用户") {
		t.Errorf("清空搜索后应回到折叠状态：%q", tt.Texts())
	}
}

// TestTreeRenameCollisionKeepsBoth 重命名撞上已有名字时必须报错并保留两份，
// 不能默默覆盖 —— 那是数据丢失。
func TestTreeRenameCollisionKeepsBoth(t *testing.T) {
	a, _ := treeFixture(t)
	col := a.collections[0]
	if err := renameRequestFile(col, findRequest(col, "创建用户.yml"), "用户列表"); err == nil {
		t.Fatal("撞名应报错")
	} else if !strings.Contains(err.Error(), "已存在") {
		t.Errorf("错误信息应说明已存在：%v", err)
	}
	col, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(col, "创建用户.yml") == nil {
		t.Error("原文件被弄丢了")
	}
	if findRequest(col, "用户列表.yml") == nil {
		t.Error("目标文件被覆盖了")
	}
}

// TestTreeMultiSelectViaCtrlClick 界面上按住 Ctrl 点两行应进入多选，
// 工具栏出现「删除所选」，确认后两条都进回收站、选中态清空。
func TestTreeMultiSelectViaCtrlClick(t *testing.T) {
	a, tt := treeFixture(t)
	col := a.collections[0]

	if err := clickWith(tt, ui.Ctrl, "请求行 创建用户"); err != nil {
		t.Fatalf("ctrl 点第一行：%v", err)
	}
	tt.Frame()
	if err := clickWith(tt, ui.Ctrl, "请求行 用户列表"); err != nil {
		t.Fatalf("ctrl 点第二行：%v", err)
	}
	tt.Frame()
	if len(a.selectedIDs) != 2 {
		t.Fatalf("选中 %d 项，应为 2：%v", len(a.selectedIDs), a.selectedIDs)
	}
	if !tt.HasText("删除所选") {
		t.Errorf("工具栏没有出现「删除所选」：%q", tt.Texts())
	}
	if err := tt.Click("删除所选"); err != nil {
		t.Fatalf("点删除所选：%v", err)
	}
	tt.Frame()
	// 弹窗里的确认按钮有独立的可访问名（确认+动作），避免和工具栏按钮同名。
	if err := tt.Click("确认删除所选"); err != nil {
		t.Fatalf("确认删除：%v", err)
	}
	tt.Frame()

	col, err := loadCollection(col.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if findRequest(col, "创建用户.yml") != nil || findRequest(col, "用户列表.yml") != nil {
		t.Errorf("所选没被删除：%+v", allRequests(col))
	}
	if len(trashEntries(col)) < 2 {
		t.Errorf("回收站只有 %d 条，应至少 2 条", len(trashEntries(col)))
	}
	if len(a.selectedIDs) != 0 {
		t.Errorf("删除后选中态没清空：%v", a.selectedIDs)
	}
}
