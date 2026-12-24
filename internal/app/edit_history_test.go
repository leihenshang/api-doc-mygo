package app

// 编辑记录弹窗的界面测试：入口、列表、详情与复制、恢复、清理与保存期限。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func editHistoryTestApp(t *testing.T) (*app, *ui.Tester, *collection) {
	t.Helper()
	c := testDiskCollection(t)
	if _, err := createRequest(c, "", "登录"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequest(c, "登录.yml")
	r.Method, r.URL = "POST", "http://example.test/login"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.setActiveCollection(0)
	a.openOverview()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt, c
}

func editHistorySaveURL(t *testing.T, a *app, c *collection, url string) {
	t.Helper()
	if nc, err := loadCollection(c.Dir); err == nil {
		*c = *nc
	}
	r := findRequest(c, "登录.yml")
	if r == nil {
		t.Fatal("request missing")
	}
	r.URL = url
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
}

func TestEditHistoryDialogEntries(t *testing.T) {
	a, tt, _ := editHistoryTestApp(t)
	if err := tt.Click("编辑记录"); err != nil {
		t.Fatalf("底栏入口：%v", err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() {
		t.Fatal("底栏入口没有打开编辑记录")
	}
	if !tt.HasText("编辑记录文件 登录") {
		t.Errorf("文件列表没有出现：%q", tt.Texts())
	}
	if err := tt.Click("关闭编辑记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.editHistoryOpen.Get() {
		t.Error("弹窗没有关闭")
	}
	if err := tt.Click("打开命令面板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("命令搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("编辑记录")
	tt.Frame()
	if err := tt.Click("编辑记录"); err != nil {
		t.Fatalf("命令面板入口：%v", err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() {
		t.Error("命令面板没有打开编辑记录")
	}
}

func TestEditHistoryDetailCopyAndRestore(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	editHistorySaveURL(t, a, c, "http://example.test/v2")
	items := listEditHistory(c)
	if len(items) != 1 || len(items[0].Versions) < 2 {
		t.Fatalf("precondition: %+v", items)
	}
	oldest := items[0].Versions[len(items[0].Versions)-1]
	want, err := readEditHistorySnapshot(c, items[0].Key, oldest.ID)
	if err != nil {
		t.Fatal(err)
	}
	a.openEditHistory()
	tt.Frame()
	if err := tt.Click("编辑记录文件 登录"); err != nil {
		t.Fatalf("选文件：%v", err)
	}
	tt.Frame()
	if err := tt.Click("编辑记录版本 " + editHistoryTimeLabel(oldest.At) + " #" + itoa(len(items[0].Versions))); err != nil {
		t.Fatalf("选版本：%v", err)
	}
	tt.Frame()
	if a.editHistoryView != "detail" || a.editHistoryText != string(want) {
		t.Fatalf("详情内容不对：view=%q text=%q", a.editHistoryView, a.editHistoryText)
	}
	if err := tt.Click("复制编辑记录内容"); err != nil {
		t.Fatalf("复制内容：%v", err)
	}
	tt.Frame()
	if tt.Clipboard() != string(want) {
		t.Error("复制的内容与版本原文不一致")
	}
	if err := tt.Click("选中覆盖当前文件"); err != nil {
		t.Fatalf("恢复此版本：%v", err)
	}
	tt.Frame()
	got, err := os.ReadFile(filepath.Join(c.Dir, "登录.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("恢复后的文件与旧版本不一致：\n%s\nwant\n%s", got, want)
	}
	items = listEditHistory(c)
	if items[0].Versions[0].Source != "恢复" {
		t.Errorf("恢复动作没有记一条恢复版本：%+v", items[0].Versions[0])
	}
}

func TestEditHistoryDirtyTabConfirmRestore(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	editHistorySaveURL(t, a, c, "http://example.test/v2")
	items := listEditHistory(c)
	oldest := items[0].Versions[len(items[0].Versions)-1]
	want, _ := readEditHistorySnapshot(c, items[0].Key, oldest.ID)

	tb := a.activeTab()
	a.openRequest(findRequest(c, "登录.yml"))
	tb = a.activeTab()
	tb.Req.URL = "http://example.test/unsaved"
	tb.Dirty = true
	a.openEditHistory()
	tt.Frame()
	if err := tt.Click("编辑记录文件 登录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("编辑记录版本 " + editHistoryTimeLabel(oldest.At) + " #" + itoa(len(items[0].Versions))); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("选中覆盖当前文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.confirmOpen.Get() {
		t.Fatal("有未保存草稿时恢复没有先确认")
	}
	if err := tt.Click(a.confirmOK); err != nil {
		t.Fatalf("确认恢复：%v", err)
	}
	tt.Frame()
	got, _ := os.ReadFile(filepath.Join(c.Dir, "登录.yml"))
	if string(got) != string(want) {
		t.Errorf("确认后未恢复：%s", got)
	}
	if a.activeTab().Dirty {
		t.Error("恢复后标签仍是脏的")
	}
}

func TestEditHistoryUICleanupAndSettings(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	for i, u := range []string{"http://example.test/v2", "http://example.test/v3", "http://example.test/v4"} {
		editHistorySaveURL(t, a, c, u)
		if i == 0 {
			// 首个版本是夹具保存前的原文，之后每轮各加一条。
			_ = i
		}
	}
	if got := len(listEditHistory(c)[0].Versions); got < 3 {
		t.Fatalf("precondition: only %d versions", got)
	}
	a.openEditHistory()
	tt.Frame()
	if err := tt.Click("清理设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("保存期限（天）") || !tt.HasText("自动清理旧版本") {
		t.Errorf("清理设置没有出现：%q", tt.Texts())
	}
	clickRole(t, tt, "增加保存天数", ui.RoleButton)
	tt.Frame()
	if got := loadEditHistorySettings(c).Days; got != 31 {
		t.Errorf("保存期限没有被修改：%d", got)
	}
	if err := tt.Click("返回列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("清理整个集合的旧记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.confirmOpen.Get() || a.confirmOK != "清理" {
		t.Fatalf("清理旧记录没有确认：open=%v ok=%q", a.confirmOpen.Get(), a.confirmOK)
	}
	if err := tt.Click("清理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := len(listEditHistory(c)[0].Versions); got != 1 {
		t.Errorf("清理旧版本后应只留 1 条，实际 %d", got)
	}
	if err := tt.Click("清空整个集合的编辑记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("清空"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(listEditHistory(c)) != 0 || !strings.Contains(strings.Join(tt.Texts(), " "), "还没有编辑记录") {
		t.Errorf("清空后不是空态：%q", tt.Texts())
	}
}
