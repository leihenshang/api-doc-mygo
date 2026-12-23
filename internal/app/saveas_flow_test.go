package app

// 另存为：临时请求与示例集合里的请求都必须真的能存下来——弹窗要能选集合和分组，
// 不能只弹一句「只能另存为」。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 示例集合（Dir==""）里的请求 ID 非空，Ctrl+S 以前直接报「只能另存为」且不弹窗。
func TestSaveShortcutOnDemoRequestOpensSaveAs(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !a.saveAsOpen.Get() {
		t.Fatalf("另存为没有打开：status=%q", a.status)
	}
	if !tt.HasText("另存为请求") {
		t.Fatalf("弹窗没画出来：%v", tt.Texts())
	}
	// 没有磁盘集合时不能只留一个死按钮，要给出下一步。
	if !tt.HasText("当前没有可写入的磁盘集合。先打开一个集合目录，再另存为。") {
		t.Error("缺少「没有磁盘集合」的说明")
	}
	if !tt.HasText("打开集合目录") {
		t.Error("缺少「打开集合目录」入口")
	}
}

// 弹窗默认指向磁盘集合，选好集合 + 分组 + 名称后真的写盘。
func TestSaveAsDialogPicksCollectionAndFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 磁盘集合\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "用户", "子组"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "用户", "子组", "folder.yml"), []byte("info:\n  name: 子组\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 示例集合在前：currentCollection() 默认是它，没有目录。
	a := newApp([]*collection{demoCollection(), c})
	a.newScratch()
	a.activeTab().Req.URL = "https://example.test/saved"
	a.saveActive()

	if !a.saveAsOpen.Get() {
		t.Fatalf("另存为没有打开：status=%q", a.status)
	}
	if a.saveAsCol != c.Dir {
		t.Fatalf("默认目标集合 = %q, want %q（应跳过没有目录的示例集合）", a.saveAsCol, c.Dir)
	}
	if a.saveAsFolder != "" {
		t.Errorf("默认分组 = %q, want 集合根", a.saveAsFolder)
	}

	a.saveAsFolder = "用户/子组"
	a.saveAsName = "存下来的"
	a.saveAs(a.saveAsName)
	if a.saveAsOpen.Get() {
		t.Errorf("保存成功但弹窗还开着：err=%q status=%q", a.saveAsErr, a.status)
	}
	path := filepath.Join(dir, "用户", "子组", "存下来的.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("文件没写到 %s：%v（status=%q err=%q）", path, err, a.status, a.saveAsErr)
	}
	if !strings.Contains(string(data), "https://example.test/saved") {
		t.Errorf("落盘内容不对：\n%s", data)
	}
	// 目标集合要成为当前集合，否则用户看不到新文件。
	if got := a.currentCollection(); got == nil || got.Dir != c.Dir {
		t.Errorf("保存后当前集合 = %+v，应切到目标集合", got)
	}
	// 树里要能立刻找到它。
	if !requestInTree(a.currentCollection(), "用户/子组/存下来的.yml") {
		t.Errorf("树里没有新请求：%v", requestIDs(a.currentCollection()))
	}
	// 弹窗的 ID 必须是相对集合根的完整路径，不能只留最后一段。
	if got := a.activeTab().Req.ID; got != "用户/子组/存下来的.yml" {
		t.Errorf("请求 ID = %q", got)
	}
}

// 同名不覆盖：第二次另存为要加序号。
func TestSaveAsKeepsBothOnDuplicateName(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newScratch()
	a.saveActive()
	a.saveAsName = "同名"
	a.saveAs("同名")
	if a.saveAsErr != "" {
		t.Fatalf("第一次另存为失败：%s", a.saveAsErr)
	}
	a.newScratch()
	a.saveActive()
	a.saveAsName = "同名"
	a.saveAs("同名")
	if a.saveAsErr != "" {
		t.Fatalf("第二次另存为失败：%s", a.saveAsErr)
	}
	names, _ := filepath.Glob(filepath.Join(c.Dir, "同名*.yml"))
	if len(names) != 2 {
		t.Fatalf("同名文件 = %v，应为两份", names)
	}
	// 第二个请求的 ID 要带序号，不能指回第一份文件。
	if got := a.activeTab().Req.ID; got != "同名-2.yml" {
		t.Errorf("第二次另存为的 ID = %q, want 同名-2.yml", got)
	}
	for _, name := range []string{"同名.yml", "同名-2.yml"} {
		if _, err := os.Stat(filepath.Join(c.Dir, name)); err != nil {
			t.Errorf("%s 不存在：%v", name, err)
		}
	}
}

// 空名称不发车，错误留在弹窗里而不是只闪一下状态栏。
func TestSaveAsEmptyNameStaysOpen(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.newScratch()
	a.saveActive()
	a.saveAsName = "   "
	a.saveAs(a.saveAsName)
	if !a.saveAsOpen.Get() {
		t.Error("空名称把弹窗关掉了")
	}
	if a.saveAsErr == "" {
		t.Error("空名称没有给出弹窗内提示")
	}
	// 只有集合清单，没有写出请求文件。
	names, _ := filepath.Glob(filepath.Join(c.Dir, "*.yml"))
	if len(names) != 1 || filepath.Base(names[0]) != "opencollection.yml" {
		t.Errorf("空名称写出了文件：%v", names)
	}
}

func requestInTree(c *collection, id string) bool {
	for _, r := range allRequests(c) {
		if r.ID == id {
			return true
		}
	}
	return false
}

func requestIDs(c *collection) []string {
	var out []string
	for _, r := range allRequests(c) {
		out = append(out, r.ID)
	}
	return out
}

// 走真实界面：Ctrl+S → 弹窗 → 输入名称 → 点保存 → 文件落盘、弹窗关闭、标签还在。
func TestSaveAsDialogSavesThroughUI(t *testing.T) {
	c := testDiskCollection(t)
	a := newApp([]*collection{demoCollection(), c})
	a.newScratch()
	a.activeTab().Req.URL = "https://example.test/ui"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !a.saveAsOpen.Get() {
		t.Fatalf("另存为没有打开：status=%q", a.status)
	}
	if err := tt.Click("另存为名称"); err != nil {
		t.Fatalf("名称输入框：%v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("界面保存")
	if err := tt.Click("确认另存为"); err != nil {
		t.Fatalf("保存按钮：%v", err)
	}
	tt.Frame()
	if a.saveAsOpen.Get() {
		t.Fatalf("保存后弹窗还开着：err=%q status=%q", a.saveAsErr, a.status)
	}
	if got := a.activeTab(); got == nil || got.Req == nil || got.Req.ID != "界面保存.yml" {
		t.Fatalf("活动标签 = %+v", got)
	}
	data, err := os.ReadFile(filepath.Join(c.Dir, "界面保存.yml"))
	if err != nil {
		t.Fatalf("文件没落盘：%v", err)
	}
	if !strings.Contains(string(data), "https://example.test/ui") {
		t.Errorf("内容不对：\n%s", data)
	}
	if !tt.HasText("界面保存") {
		t.Error("标签/树里看不到新名字")
	}
}
