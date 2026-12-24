package app

// 「新建环境」的内联输入框：输入框打开时，Esc 和输入框尾部的 x 只取消输入、
// 不关环境弹窗，输入框收起并变回「+ 新建环境」按钮；输入框未打开时 Esc 仍关
// 整个弹窗；输入框里回车创建环境照旧。
//
// 无障碍约定：输入框的 Label 是「新建环境」，尾部取消叉的 Label 是
// 「取消新建环境」。输入框打开时「新建环境」这个 Label 只属于输入框，按钮
// 不在；反之亦然 —— 两个分支是同一个信号的两面。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// envNewOrder 把环境列表拼成串，用来核对取消前后没有环境被建或被删。
func envNewOrder(c *collection) string {
	return strings.Join(c.EnvOrder, ",")
}

// envNewFieldShown 报内联输入框（Label「新建环境」的文本框）是否可见。
func envNewFieldShown(tt *ui.Tester) bool {
	_, ok := formCellFieldValue(tt, "新建环境")
	return ok
}

// envNewButtonShown 报「+ 新建环境」按钮是否在。用整名匹配：输入框打开时
// 尾部取消叉的 Label「取消新建环境」含「新建环境」，包含匹配会误判。
func envNewButtonShown(tt *ui.Tester) bool {
	_, ok := envAccessNamed(tt, ui.RoleButton, "新建环境")
	return ok
}

// envNewDialogShown 报环境弹窗还画着：标题「环境变量」可见。
func envNewDialogShown(tt *ui.Tester) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if ai.Name == "环境变量" {
			return true
		}
	}
	return false
}

// envNewOpenField 点「+ 新建环境」并等内联输入框出来，顺手核对弹窗仍在。
func envNewOpenField(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("新建环境"); err != nil {
		t.Fatalf("点「+ 新建环境」：%v", err)
	}
	tt.Frame()
	if !a.envNewOpen.Get() {
		t.Fatalf("点「+ 新建环境」后 envNewOpen 仍为 false；texts=%q", tt.Texts())
	}
	if !envNewFieldShown(tt) {
		t.Fatalf("点「+ 新建环境」后没有出现 Label 为「新建环境」的输入框；texts=%q", tt.Texts())
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Fatalf("点「+ 新建环境」后环境弹窗不见了：envOpen=%v", a.envOpen.Get())
	}
}

// 输入框打开时按 Esc：只收起输入框，「+ 新建环境」按钮回来，环境弹窗留着；
// 输入框收起后再按 Esc 才关弹窗。
func TestEnvNewEscCancelsFieldFirst(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := envNewOrder(c)

	envNewOpenField(t, a, tt)

	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if !a.envOpen.Get() {
		t.Errorf("输入框打开时按 Esc 把整个环境弹窗关了（envOpen=false）")
	}
	if a.envNewOpen.Get() {
		t.Errorf("输入框打开时按 Esc，输入框没收起：envNewOpen 仍为 true")
	}
	if envNewFieldShown(tt) {
		t.Errorf("按 Esc 之后还看得到「新建环境」输入框；texts=%q", tt.Texts())
	}
	if !envNewButtonShown(tt) {
		t.Errorf("按 Esc 之后「+ 新建环境」按钮没有回来；texts=%q", tt.Texts())
	}
	if !envNewDialogShown(tt) {
		t.Errorf("按 Esc 之后环境弹窗的「环境变量」标题不见了；texts=%q", tt.Texts())
	}
	if got := envNewOrder(c); got != before {
		t.Errorf("按 Esc 取消输入却改动了环境列表：%q -> %q", before, got)
	}

	// 输入框已收起，这时 Esc 回到原来的行为：关掉整个弹窗。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.envOpen.Get() {
		t.Errorf("输入框收起后按 Esc 没关掉环境弹窗")
	}
	if envNewDialogShown(tt) {
		t.Errorf("输入框收起后按 Esc，环境弹窗还在界面上")
	}
	assertTesterClean(t, tt)
}

// 输入框里打了字再按 Esc：只取消输入（文本丢掉、不创建环境），弹窗和列表
// 都不动。
func TestEnvNewEscDiscardsTypedText(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := envNewOrder(c)

	envNewOpenField(t, a, tt)
	if err := tt.Focus("新建环境"); err != nil {
		t.Fatalf("聚焦内联输入框：%v", err)
	}
	tt.Type("qa")
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "新建环境"); !ok || got != "qa" {
		t.Fatalf("输入框里是 %q（%v），应为 qa", got, ok)
	}
	if a.envNewName != "qa" {
		t.Fatalf("输入框打了 qa 之后 envNewName=%q，应为 qa", a.envNewName)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if a.envNewOpen.Get() {
		t.Errorf("输入框里打了字按 Esc 后输入框没收起：envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Errorf("输入框里打了字按 Esc 把环境弹窗关了：envOpen=%v", a.envOpen.Get())
	}
	if got := envNewOrder(c); got != before {
		t.Errorf("按 Esc 不应创建环境：列表 %q，应仍是 %q", got, before)
	}
	if _, exists := c.Envs["qa"]; exists {
		t.Errorf("按 Esc 之后集合里出现了 qa 环境")
	}
	if a.envNewName != "" {
		t.Errorf("取消输入后 envNewName=%q，应清空", a.envNewName)
	}

	// 再点开输入框：上次打的字不该留着。
	if err := tt.Click("新建环境"); err != nil {
		t.Fatalf("再次点「+ 新建环境」：%v", err)
	}
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "新建环境"); !ok || got != "" {
		t.Errorf("重新打开输入框时里面是 %q（%v），应已清空", got, ok)
	}
	assertTesterClean(t, tt)
}

// 输入框尾部的 x 取消按钮：点了同样收起输入框、不关弹窗、不创建环境。
func TestEnvNewCrossCancelsField(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := envNewOrder(c)

	envNewOpenField(t, a, tt)
	if err := tt.Focus("新建环境"); err != nil {
		t.Fatalf("聚焦内联输入框：%v", err)
	}
	tt.Type("qa")
	tt.Frame()

	cancel, ok := envAccessNamed(tt, ui.RoleButton, "取消新建环境")
	if !ok {
		t.Fatalf("输入框尾部的取消按钮（Label「取消新建环境」）没画出来；按钮：%v", buttonNames(tt))
	}
	field, ok := envAccessNamed(tt, ui.RoleTextField, "新建环境")
	if !ok {
		t.Fatalf("找不到「新建环境」输入框")
	}
	if cancel.Bounds.X < field.Bounds.X+field.Bounds.W-1 {
		t.Errorf("取消按钮在 x=%.1f，输入框右边缘 %.1f：它不在输入框右侧", cancel.Bounds.X, field.Bounds.X+field.Bounds.W)
	}

	if err := tt.Click("取消新建环境"); err != nil {
		t.Fatalf("点输入框尾部的取消按钮：%v", err)
	}
	tt.Frame()

	if a.envNewOpen.Get() {
		t.Errorf("点 x 取消后 envNewOpen 仍为 true")
	}
	if envNewFieldShown(tt) {
		t.Errorf("点 x 取消后还看得到「新建环境」输入框；texts=%q", tt.Texts())
	}
	if !envNewButtonShown(tt) {
		t.Errorf("点 x 取消后「+ 新建环境」按钮没有回来；texts=%q", tt.Texts())
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Errorf("点 x 取消把环境弹窗关了：envOpen=%v", a.envOpen.Get())
	}
	if got := envNewOrder(c); got != before {
		t.Errorf("点 x 取消却改动了环境列表：%q -> %q", before, got)
	}
	if _, exists := c.Envs["qa"]; exists {
		t.Errorf("点 x 取消之后集合里出现了 qa 环境")
	}
	if a.envNewName != "" {
		t.Errorf("点 x 取消后 envNewName=%q，应清空", a.envNewName)
	}
	assertTesterClean(t, tt)
}

// 输入框没打开时（只有「+ 新建环境」按钮），Esc 仍然关整个环境弹窗 —— 原来
// 的行为不变。
func TestEnvNewEscClosesDialogWhenFieldClosed(t *testing.T) {
	a, _ := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	if a.envNewOpen.Get() {
		t.Fatalf("刚打开弹窗时 envNewOpen 应为 false")
	}
	if !envNewButtonShown(tt) {
		t.Fatalf("没有「+ 新建环境」按钮；texts=%q", tt.Texts())
	}
	if envNewFieldShown(tt) {
		t.Fatalf("输入框没点开就画出来了")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if a.envOpen.Get() {
		t.Errorf("输入框没打开时按 Esc 没关掉环境弹窗（envOpen 仍为 true）")
	}
	if envNewDialogShown(tt) {
		t.Errorf("按 Esc 之后环境弹窗还在界面上")
	}
	if a.envNewOpen.Get() {
		t.Errorf("按 Esc 关弹窗之后 envNewOpen 成了 true")
	}
	assertTesterClean(t, tt)
}

// 输入框打开后把焦点移到别处（右侧「环境名」输入框）再按 Esc：仍然只取消
// 输入框，不关弹窗 —— 取消键不能只挂在焦点还在输入框时。
func TestEnvNewEscCancelsFieldWithFocusElsewhere(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := envNewOrder(c)

	envNewOpenField(t, a, tt)
	if err := tt.Click("环境名"); err != nil {
		t.Fatalf("点右侧的「环境名」输入框：%v", err)
	}
	tt.Frame()
	if !tt.Focused("环境名") {
		t.Fatalf("焦点没有移到「环境名」输入框上")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if a.envNewOpen.Get() {
		t.Errorf("焦点在「环境名」时按 Esc，输入框没收起：envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Errorf("焦点在别处按 Esc 把环境弹窗关了：envOpen=%v", a.envOpen.Get())
	}
	if envNewFieldShown(tt) {
		t.Errorf("焦点在别处按 Esc 之后还看得到「新建环境」输入框")
	}
	if !envNewButtonShown(tt) {
		t.Errorf("焦点在别处按 Esc 之后「+ 新建环境」按钮没有回来；texts=%q", tt.Texts())
	}
	if got := envNewOrder(c); got != before {
		t.Errorf("焦点在别处按 Esc 却改动了环境列表：%q -> %q", before, got)
	}
	assertTesterClean(t, tt)
}

// 回归：输入框打开并打了 qa 之后按回车，照旧创建 qa 环境，输入框收起、
// 弹窗留着。
func TestEnvNewEnterCreatesEnvironment(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := len(c.EnvOrder)

	envNewOpenField(t, a, tt)
	if err := tt.Focus("新建环境"); err != nil {
		t.Fatalf("聚焦内联输入框：%v", err)
	}
	tt.Type("qa")
	tt.Frame()
	if got, ok := formCellFieldValue(tt, "新建环境"); !ok || got != "qa" {
		t.Fatalf("输入框里是 %q（%v），应为 qa", got, ok)
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if got := envNewOrder(c); got != "dev,staging,qa" {
		t.Fatalf("回车之后环境列表是 %q，应为 dev,staging,qa（原 %d 个）", got, before)
	}
	if c.Envs["qa"] == nil {
		t.Fatalf("回车之后集合里没有 qa 环境")
	}
	if a.envNewOpen.Get() {
		t.Errorf("回车创建后输入框没收起：envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Errorf("回车创建后环境弹窗被关了：envOpen=%v", a.envOpen.Get())
	}
	if !envNewButtonShown(tt) {
		t.Errorf("回车创建后「+ 新建环境」按钮没有回来；texts=%q", tt.Texts())
	}
	if !envHasButtonNamed(tt, "环境：qa") {
		t.Errorf("回车创建后左栏没有 qa 行；按钮：%v", buttonNames(tt))
	}
	if got, want := a.status, T("已新建环境 ")+"qa"; got != want {
		t.Errorf("状态栏是 %q，应为 %q", got, want)
	}
	assertTesterClean(t, tt)
}

// 按住 Esc 不放：第一次按下收起输入框，之后的连发（ShortcutRepeated）不能
// 顺着把弹窗也关掉；松手后再按一次新的 Esc，才关弹窗。
func TestEnvNewEscRepeatDoesNotCloseDialog(t *testing.T) {
	a, c := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()
	before := envNewOrder(c)

	envNewOpenField(t, a, tt)
	if err := tt.Focus("新建环境"); err != nil {
		t.Fatalf("聚焦内联输入框：%v", err)
	}
	tt.Type("qa")
	tt.Frame()

	// 第一次按下：只收起输入框。
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if a.envNewOpen.Get() {
		t.Fatalf("按住 Esc 的第一次按下没收起输入框：envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Fatalf("按住 Esc 的第一次按下就把环境弹窗关了：envOpen=%v", a.envOpen.Get())
	}

	// 连发：按住不放，弹窗必须仍然开着。
	for i := 1; i <= 2; i++ {
		tt.KeyRepeat(0, ui.KeyEscape)
		tt.Frame()
		if !a.envOpen.Get() || !envNewDialogShown(tt) {
			t.Fatalf("第 %d 次 Esc 连发把环境弹窗关了（envOpen=%v）—— 按住不放不该继续关弹窗", i, a.envOpen.Get())
		}
		if a.envNewOpen.Get() {
			t.Fatalf("第 %d 次 Esc 连发又把输入框打开了", i)
		}
		if !envNewButtonShown(tt) {
			t.Fatalf("第 %d 次 Esc 连发后「+ 新建环境」按钮不见了；texts=%q", i, tt.Texts())
		}
	}
	if got := envNewOrder(c); got != before {
		t.Errorf("Esc 连发期间改动了环境列表：%q -> %q", before, got)
	}

	// 松手后再按一次新的 Esc：这次才关弹窗。
	tt.KeyRelease(0, ui.KeyEscape)
	tt.Frame()
	if !a.envOpen.Get() || !envNewDialogShown(tt) {
		t.Fatalf("松手（KeyRelease）就把环境弹窗关了：envOpen=%v", a.envOpen.Get())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.envOpen.Get() {
		t.Errorf("松手后再按一次 Esc 仍没关掉环境弹窗（envOpen 仍为 true）")
	}
	if envNewDialogShown(tt) {
		t.Errorf("松手后再按一次 Esc，环境弹窗还在界面上")
	}
	assertTesterClean(t, tt)
}

// 取消输入框之后焦点要回到变回来的「+ 新建环境」按钮：键盘不能没地方落。
// 打开时焦点在输入框（新元素，输入框 Label「新建环境」），Esc 或 x 取消后
// 焦点在按钮（同样是 Label「新建环境」，但 role 换成 RoleButton）。
func TestEnvNewCancelRestoresButtonFocus(t *testing.T) {
	a, _ := envDeleteTestApp(t)
	tt := ui.NewTester(a.view, 1180, 800)
	tt.Frame()

	// 打开输入框：焦点进输入框（RoleTextField）。
	if err := tt.Click("新建环境"); err != nil {
		t.Fatalf("点「+ 新建环境」：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.envNewOpen.Get() {
		t.Fatalf("点「+ 新建环境」后 envNewOpen 仍为 false")
	}
	if ai, ok := envAccessNamed(tt, ui.RoleTextField, "新建环境"); !ok {
		t.Fatalf("打开后找不到 RoleTextField 的「新建环境」输入框；texts=%q", tt.Texts())
	} else if ai.Name != "新建环境" {
		t.Fatalf("输入框的名字是 %q", ai.Name)
	}
	if !tt.Focused("新建环境") {
		t.Fatalf("点「+ 新建环境」打开输入框后，焦点没进输入框（tt.Focused(\"新建环境\")=false）")
	}

	// Esc 取消：焦点回到按钮（RoleButton）。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.envNewOpen.Get() {
		t.Fatalf("输入框打开时按 Esc 没收起输入框：envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() {
		t.Fatalf("按 Esc 取消输入把环境弹窗关了")
	}
	if _, ok := envAccessNamed(tt, ui.RoleTextField, "新建环境"); ok {
		t.Errorf("按 Esc 之后还看得到 RoleTextField 的「新建环境」")
	}
	if _, ok := envAccessNamed(tt, ui.RoleButton, "新建环境"); !ok {
		t.Fatalf("按 Esc 之后没有 RoleButton 的「+ 新建环境」按钮；texts=%q", tt.Texts())
	}
	if !tt.Focused("新建环境") {
		t.Errorf("按 Esc 取消输入后焦点没回到「+ 新建环境」按钮上")
	}
	// 焦点落在按钮上，不是别处：按 Space 应该和点按钮一样重新打开输入框。
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Frame()
	if !a.envNewOpen.Get() {
		t.Fatalf("焦点回到按钮后按 Space 没重新打开输入框（焦点不在按钮上？）")
	}

	// 用尾部的 x 取消：焦点同样回到按钮。
	if err := tt.Click("取消新建环境"); err != nil {
		t.Fatalf("点输入框尾部的 x：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.envNewOpen.Get() {
		t.Fatalf("点 x 取消后 envNewOpen 仍为 true")
	}
	if !a.envOpen.Get() {
		t.Fatalf("点 x 取消把环境弹窗关了")
	}
	if _, ok := envAccessNamed(tt, ui.RoleButton, "新建环境"); !ok {
		t.Fatalf("点 x 取消后没有 RoleButton 的「+ 新建环境」按钮；texts=%q", tt.Texts())
	}
	if !tt.Focused("新建环境") {
		t.Errorf("点 x 取消输入后焦点没回到「+ 新建环境」按钮上")
	}
	assertTesterClean(t, tt)
}
