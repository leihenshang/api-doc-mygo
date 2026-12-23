package app

// 环境删除要先确认：行尾垃圾桶一按就删掉整个环境，连它里面的变量和敏感值
// 一起走，绑定了同步的集合还会把删除推到服务器，误触没有回头路。只剩一个
// 环境时删不掉，按钮直接不可用并说明原因 —— 状态栏被这个模态弹窗挡在后面，
// 原来那句「至少保留一个环境」用户根本看不见。

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// envDeleteTestApp 在磁盘上建一个有两个环境的集合，并打开环境弹窗。
func envDeleteTestApp(t *testing.T) (*app, *collection) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	dev := &environment{Name: "dev", Vars: []KV{
		{Name: "host", Value: "http://127.0.0.1", Enabled: true},
		{Name: "token", Value: "s3cret", Enabled: true, Secret: true},
	}}
	staging := &environment{Name: "staging", Vars: []KV{
		{Name: "host", Value: "https://staging.example.com", Enabled: true},
	}}
	c.Envs = map[string]*environment{"dev": dev, "staging": staging}
	c.EnvOrder = []string{"dev", "staging"}
	for _, env := range []*environment{dev, staging} {
		if err := saveEnvironment(c, env); err != nil {
			t.Fatal(err)
		}
	}
	a := newAppForTest(t, c)
	a.setEnvSelected(c, "dev")
	a.envOpen.Set(true)
	return a, c
}

// envHasTextContaining 找一个含 sub 的可见文本。
func envHasTextContaining(tt *ui.Tester, sub string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, sub) {
			return true
		}
	}
	return false
}

// envMainFileExists 报环境的主文件还在不在磁盘上。
func envMainFileExists(t *testing.T, c *collection, name string) bool {
	t.Helper()
	main, _ := envPaths(c, name)
	_, err := os.Stat(main)
	return err == nil
}

// 点行尾垃圾桶先出确认弹窗：取消什么都不变，确认才真的删。
func TestEnvDeleteAsksBeforeDeleting(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatalf("点行尾的删除环境按钮：%v", err)
	}
	tt.Frame()
	if !envHasButtonNamed(tt, "确认删除") || !envHasButtonNamed(tt, "取消删除") {
		t.Fatalf("点删除后没有出现确认弹窗；当前按钮：%v", buttonNames(tt))
	}
	if !envHasTextContaining(tt, "无法撤销") {
		t.Errorf("确认正文没有说明删除无法撤销")
	}
	if !envHasTextContaining(tt, "2 个变量") {
		t.Errorf("确认正文没有说明会删掉几个变量")
	}
	if !envMainFileExists(t, c, "dev") || len(c.EnvOrder) != 2 {
		t.Fatalf("确认之前环境就已经被删了：%v", c.EnvOrder)
	}

	if err := tt.Click("取消删除"); err != nil {
		t.Fatalf("点取消：%v", err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 2 || !envMainFileExists(t, c, "dev") {
		t.Fatalf("取消之后环境没了：%v", c.EnvOrder)
	}
	if !a.envOpen.Get() {
		t.Errorf("取消之后环境弹窗也关了")
	}
	if envHasButtonNamed(tt, "确认删除") {
		t.Errorf("取消之后确认弹窗还开着")
	}

	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatalf("再点一次删除环境：%v", err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("点确认删除：%v", err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 1 || c.EnvOrder[0] != "staging" {
		t.Fatalf("确认之后环境列表是 %v，应只剩 staging", c.EnvOrder)
	}
	if envMainFileExists(t, c, "dev") {
		t.Errorf("确认之后环境文件还在磁盘上")
	}
	if got, want := a.status, T("已删除环境 ")+"dev"; got != want {
		t.Errorf("状态栏是 %q，应为 %q", got, want)
	}
	if got := envCountButtonsPrefixed(tt, "删除环境 "); got != 1 {
		t.Errorf("删完之后左栏还有 %d 个删除按钮，应为 1 个", got)
	}
	assertTesterClean(t, tt)
}

// 删的是没选中的那一行：选中项不动，被删的只有它自己的文件。
func TestEnvDeleteNonSelectedKeepsSelection(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	if err := tt.Click("删除环境 staging"); err != nil {
		t.Fatalf("点 staging 的删除按钮：%v", err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("点确认删除：%v", err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 1 || c.EnvOrder[0] != "dev" {
		t.Fatalf("环境列表是 %v，应只剩 dev", c.EnvOrder)
	}
	if got := a.envNames[envKey(c)]; got != "dev" {
		t.Errorf("删掉没选中的环境后选中项变成 %q，应仍是 dev", got)
	}
	if envMainFileExists(t, c, "staging") {
		t.Errorf("被删的 staging 文件还在磁盘上")
	}
	if !envMainFileExists(t, c, "dev") {
		t.Errorf("没被删的 dev 文件没了")
	}
	// 剩下的唯一一行：删除按钮禁用，说明照旧。
	del, ok := envAccessNamed(tt, ui.RoleButton, "删除环境 dev")
	if !ok {
		t.Fatalf("找不到 dev 的删除按钮；当前按钮：%v", buttonNames(tt))
	}
	if !del.Disabled {
		t.Errorf("只剩 dev 一个环境，它的删除按钮仍可用")
	}
	if want := T("至少保留一个环境"); del.Description != want {
		t.Errorf("dev 删除按钮的说明是 %q，应为 %q", del.Description, want)
	}
	assertTesterClean(t, tt)
}

// 取消确认之后再按保存：两个环境和文件都该原封不动地留着。
func TestEnvDeleteCancelThenSave(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatalf("点删除环境 dev：%v", err)
	}
	tt.Frame()
	if err := tt.Click("取消删除"); err != nil {
		t.Fatalf("点取消删除：%v", err)
	}
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("取消后点保存：%v", err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 2 {
		t.Errorf("取消后保存把环境删了：%v", c.EnvOrder)
	}
	if !envMainFileExists(t, c, "dev") || !envMainFileExists(t, c, "staging") {
		t.Errorf("取消后保存丢了环境文件")
	}
	if a.envOpen.Get() {
		t.Errorf("保存之后环境弹窗还开着")
	}
	if got, want := a.status, T("已保存环境 ")+"dev"; got != want {
		t.Errorf("状态栏是 %q，应为 %q", got, want)
	}
	assertTesterClean(t, tt)
}

// 绑定了同步的集合，确认正文要说清下次同步会把删除推到服务器。
func TestEnvDeleteConfirmMentionsSync(t *testing.T) {
	a, c := envDeleteTestApp(t)
	bindTestRoot(t, a, c, "http://127.0.0.1:1")
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatalf("点行尾的删除环境按钮：%v", err)
	}
	tt.Frame()
	if !envHasTextContaining(tt, "下次同步会从服务器删除它") {
		t.Errorf("已绑定的集合没有提示下次同步会删除服务器上的环境")
	}
}

// 只剩一个环境时删除按钮不可用，说明看得见，点了也不会删。第二个环境是在
// 弹窗里删掉的：留下的那一行元素不会重建，禁用态必须跟着环境数变。
func TestEnvDeleteUnavailableWithOneEnvironment(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	// 先删掉 staging，只剩 dev。
	if err := tt.Click("删除环境 staging"); err != nil {
		t.Fatalf("点删除环境 staging：%v", err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("点确认删除：%v", err)
	}
	tt.Frame()
	if len(c.EnvOrder) != 1 || c.EnvOrder[0] != "dev" {
		t.Fatalf("删完 staging 之后环境列表是 %v，应只剩 dev", c.EnvOrder)
	}

	del, ok := envAccessNamed(tt, ui.RoleButton, "删除环境 dev")
	if !ok {
		t.Fatalf("只剩一个环境时找不到删除按钮；当前按钮：%v", buttonNames(tt))
	}
	if !del.Disabled {
		t.Errorf("只剩一个环境时删除按钮仍可用")
	}
	if want := T("至少保留一个环境"); del.Description != want {
		t.Errorf("删除按钮的说明是 %q，应为 %q", del.Description, want)
	}
	if want := envDeleteBox * a.zoom; del.Bounds.W < want-1 || del.Bounds.H < want-1 {
		t.Errorf("删除按钮 %.1fx%.1f DIP，太小了，应约 %.1f 见方", del.Bounds.W, del.Bounds.H, want)
	}

	// 禁用的按钮收不到点击：确认弹窗不该弹出来，环境也不该没。
	_ = tt.Click("删除环境 dev")
	tt.Frame()
	if len(c.EnvOrder) != 1 || c.EnvOrder[0] != "dev" {
		t.Errorf("点禁用的删除按钮之后环境列表变成 %v", c.EnvOrder)
	}
	if a.confirmOpen.Get() {
		t.Errorf("点禁用的删除按钮仍然弹出了确认弹窗")
	}
	assertTesterClean(t, tt)
}

// buttonNames 是测试报错时列出的按钮名，方便看清弹窗里都有什么。
func buttonNames(tt *ui.Tester) []string {
	var out []string
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleButton {
			continue
		}
		out = append(out, ai.Name)
	}
	return out
}

// confirmOK 是确认弹窗的按钮文案，关掉弹窗的清理只挂在它的关闭叉上：Esc 或点
// 遮罩关掉的上一次确认会把文案留下，环境删除的确认必须自己说回「删除」。
func TestEnvDeleteConfirmButtonsAfterEscapedConfirm(t *testing.T) {
	a, _ := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	// 一个会设 confirmOK 的确认（初始化集合），再用 Esc 关掉它。
	a.confirmInitCollection(t.TempDir())
	tt.Frame()
	if !envHasButtonNamed(tt, "确认初始化") {
		t.Fatalf("初始化集合的确认没弹出来；当前按钮：%v", buttonNames(tt))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.confirmOpen.Get() {
		t.Fatalf("Esc 没关掉确认弹窗")
	}

	if err := tt.Click("删除环境 dev"); err != nil {
		t.Fatalf("点行尾的删除环境按钮：%v", err)
	}
	tt.Frame()
	if envHasButtonNamed(tt, "确认初始化") || envHasButtonNamed(tt, "取消初始化") {
		t.Errorf("环境删除的确认按钮沿用了上一次确认的文案：%v", buttonNames(tt))
	}
	if !envHasButtonNamed(tt, "确认删除") || !envHasButtonNamed(tt, "取消删除") {
		t.Errorf("环境删除的确认按钮应是 取消删除/确认删除；当前按钮：%v", buttonNames(tt))
	}
	assertTesterClean(t, tt)
}

// 环境已经不在集合里（左栏陈旧、外部重新加载过）时点删除不该崩，也不该弹一个
// 说不清删什么的确认。
func TestEnvDeleteConfirmIgnoresMissingEnvironment(t *testing.T) {
	a, c := envDeleteTestApp(t)
	delete(c.Envs, "staging")

	a.envDeleteConfirm(c, "staging")
	if a.confirmOpen.Get() {
		t.Errorf("环境已经不存在，仍弹出了删除确认")
	}
}
