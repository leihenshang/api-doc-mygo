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
	a, tt, c := editHistoryTestApp(t)
	// 编辑记录只从请求/文档详情的「历史记录」按钮进入：底栏不再有全局入口。
	for _, ai := range tt.AccessAll() {
		if ai.Name == T("编辑记录") && ai.Role == ui.RoleButton {
			t.Errorf("底栏不应再有全局编辑记录入口：%+v", ai)
		}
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
	if _, ok := tt.Find("编辑记录"); ok {
		t.Error("命令面板不应再有全局编辑记录入口")
	}
	if err := tt.Click("关闭命令面板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	a.openRequest(findRequest(c, "登录.yml"))
	tt.Frame()
	// 请求详情的历史入口收进了发送按钮前的 ⋯ 菜单，作为第一项。
	if err := tt.Click("请求更多"); err != nil {
		t.Fatalf("请求更多：%v", err)
	}
	tt.Frame()
	if err := chooseMenuItem(tt, T("编辑记录")); err != nil {
		t.Fatalf("菜单里的编辑记录：%v", err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() {
		t.Fatal("菜单里的编辑记录没有打开编辑记录")
	}
	if !tt.HasText("编辑记录文件 登录") {
		t.Errorf("文件列表没有出现：%q", tt.Texts())
	}
	// 「完成」在弹窗底部。
	done, ok := tt.Find("关闭编辑记录")
	if !ok {
		t.Fatal("底部没有「完成」按钮")
	}
	if done.Y < 500 {
		t.Errorf("「完成」不在弹窗底部：y=%.1f", done.Y)
	}
	if err := tt.Click("关闭编辑记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.editHistoryOpen.Get() {
		t.Error("弹窗没有关闭")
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
	quietThemeSource(t)
	a, tt, c := editHistoryTestApp(t)
	for _, u := range []string{"http://example.test/v2", "http://example.test/v3", "http://example.test/v4"} {
		editHistorySaveURL(t, a, c, u)
	}
	if got := len(listEditHistory(c)[0].Versions); got < 3 {
		t.Fatalf("precondition: only %d versions", got)
	}
	// 清理设置在全局设置里：本地 → 编辑记录。
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("自动清理旧版本") || !tt.HasText("保存期限（天）") {
		t.Errorf("全局设置里没有编辑记录清理设置：%q", tt.Texts())
	}
	clickStepperPlus(t, tt, "保存期限（天）")
	tt.Frame()
	if got := a.prefs.EditHistoryDays; got != 31 {
		t.Errorf("保存期限没有被修改：%d", got)
	}
	clickRole(t, tt, "自动清理旧版本", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoEditHistoryCleanup {
		t.Error("关闭自动清理没有写入 prefs")
	}
	clickRole(t, tt, "自动清理旧版本", ui.RoleSwitch)
	tt.Frame()
	if a.prefs.NoEditHistoryCleanup {
		t.Error("重新开启自动清理没有写入 prefs")
	}
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	a.openEditHistory()
	tt.Frame()
	if _, ok := tt.Find("清理设置"); ok {
		t.Error("编辑记录弹窗里不应再有清理设置入口")
	}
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

// 历史很长（很多版本、很多文件）时，内容区在弹窗内滚动，底部「完成」仍在窗口内。
func TestEditHistoryLongListKeepsDoneVisible(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	for i := 0; i < 10; i++ {
		editHistorySaveURL(t, a, c, "http://example.test/v"+itoa(i))
	}
	for i := 0; i < 8; i++ {
		name := "请求" + itoa(i)
		if _, err := createRequest(c, "", name); err != nil {
			t.Fatal(err)
		}
		if nc, err := loadCollection(c.Dir); err == nil {
			*c = *nc
		}
		r := findRequest(c, name+".yml")
		r.URL = "http://example.test/f" + itoa(i)
		if err := saveRequest(c, r); err != nil {
			t.Fatal(err)
		}
		if nc, err := loadCollection(c.Dir); err == nil {
			*c = *nc
		}
	}
	a.openEditHistory()
	tt.Frame()
	done, ok := tt.Find("关闭编辑记录")
	if !ok {
		t.Fatal("底部没有「完成」按钮")
	}
	if done.Y+done.H > 900 {
		t.Errorf("「完成」被挤出窗口：y=%.1f h=%.1f", done.Y, done.H)
	}
	if done.Y < 600 {
		t.Errorf("「完成」不在弹窗底部：y=%.1f", done.Y)
	}
	if err := tt.Click("关闭编辑记录"); err != nil {
		t.Fatalf("长列表时点不到「完成」：%v", err)
	}
	tt.Frame()
	if a.editHistoryOpen.Get() {
		t.Error("弹窗没有关闭")
	}
}

// 请求详情上的编辑记录入口在发送前的 ⋯ 菜单里，直接打开并定位到该请求的编辑记录。
func TestEditHistoryButtonOnRequestDetail(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	editHistorySaveURL(t, a, c, "http://10.0.0.70/v2")
	wantKey := listEditHistory(c)[0].Key
	a.openRequest(findRequest(c, "登录.yml"))
	tt.Frame()
	if _, ok := tt.Find("历史记录"); ok {
		t.Error("标题行不应再有时钟历史按钮，它已收进 ⋯ 菜单")
	}
	if err := tt.Click("请求更多"); err != nil {
		t.Fatalf("请求更多：%v", err)
	}
	tt.Frame()
	labels := menuLabels(tt)
	if len(labels) == 0 || labels[0] != T("编辑记录") {
		t.Fatalf("⋯ 菜单第一项应为编辑记录，实际=%q", labels)
	}
	if err := chooseMenuItem(tt, T("编辑记录")); err != nil {
		t.Fatalf("菜单里的编辑记录：%v", err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() {
		t.Fatal("菜单里的编辑记录没有打开编辑记录弹窗")
	}
	if a.editHistoryKey != wantKey {
		t.Errorf("没有定位到当前请求：key=%q want=%q", a.editHistoryKey, wantKey)
	}
	if !tt.HasText("编辑记录版本 ") || !tt.HasText("清理此文件旧版本") {
		t.Errorf("弹窗里没有版本详情与清理入口：%q", tt.Texts())
	}
}

// 文档详情上的时钟按钮同样定位到该文档，可看详情、可清理。
func TestEditHistoryButtonOnDocDetail(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	if _, err := createDoc(c, "", "说明"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d := allDocs(c)[0]
	d.Content = "# 第一版\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d = allDocs(c)[0]
	d.Content = "# 第二版\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var docItem *editHistoryItem
	for _, it := range listEditHistory(c) {
		if it.Kind == "doc" {
			copy := it
			docItem = &copy
		}
	}
	if docItem == nil || len(docItem.Versions) < 2 {
		t.Fatalf("precondition: doc history = %+v", docItem)
	}
	a.openDoc(allDocs(c)[0])
	tt.Frame()
	if err := tt.Click("历史记录"); err != nil {
		t.Fatalf("文档详情历史按钮：%v", err)
	}
	tt.Frame()
	if !a.editHistoryOpen.Get() || a.editHistoryKey != docItem.Key {
		t.Fatalf("没有定位到当前文档：open=%v key=%q want=%q", a.editHistoryOpen.Get(), a.editHistoryKey, docItem.Key)
	}
	oldest := docItem.Versions[len(docItem.Versions)-1]
	want, err := readEditHistorySnapshot(c, docItem.Key, oldest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("编辑记录版本 " + editHistoryTimeLabel(oldest.At) + " #" + itoa(len(docItem.Versions))); err != nil {
		t.Fatalf("选版本：%v", err)
	}
	tt.Frame()
	if a.editHistoryView != "detail" || a.editHistoryText != string(want) {
		t.Errorf("详情内容不对：view=%q text=%q want=%q", a.editHistoryView, a.editHistoryText, want)
	}
	if err := tt.Click("返回列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("清理此文件旧版本"); err != nil {
		t.Fatalf("清理此文件旧版本：%v", err)
	}
	tt.Frame()
	if !a.confirmOpen.Get() {
		t.Fatal("清理没有二次确认")
	}
	if err := tt.Click(a.confirmOK); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, it := range listEditHistory(c) {
		if it.Key == docItem.Key && len(it.Versions) != 1 {
			t.Errorf("清理后该文档应只留 1 条，实际 %d", len(it.Versions))
		}
	}
}
