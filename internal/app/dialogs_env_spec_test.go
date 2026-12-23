package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 环境管理 P0 语义契约：把「环境管理-MyGo原生UI实现规格.md」§0 差异表变成断言。
// 测的是"该有哪些控件/文案、不该有哪些"，不含像素与坐标。
//
// 三模式：ENVUI_SPEC_REPORT=1 / ENVUI_SPEC_ENFORCE=1 / 默认 skip。

// envUITestApp 给环境管理两个环境，让左侧列表有多项、能验证选中项。
func envUITestApp() *app {
	a := testApp()
	col := a.currentCollection()
	if col == nil {
		return a
	}
	st := &environment{Name: "staging", Vars: []KV{{Name: "host", Value: "https://staging.example.com", Enabled: true}}}
	col.Envs["staging"] = st
	col.EnvOrder = append(col.EnvOrder, "staging")
	a.setEnvSelected(col, "dev")
	a.envOpen.Set(true)
	return a
}

// envDialogTexts 返回弹窗内所有可见文本（RoleText）。
func envDialogTexts(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleText {
			out = append(out, ai)
		}
	}
	return out
}

// envHasExactText 精确匹配文本（避免"变量名"误命中"环境变量名 1"）。
func envHasExactText(tt *ui.Tester, s string) bool {
	for _, ai := range envDialogTexts(tt) {
		if ai.Name == s {
			return true
		}
	}
	return false
}

// envHasButtonNamed 按钮名包含 want。
func envHasButtonNamed(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleButton && (strings.Contains(ai.Name, want) || strings.Contains(ai.Value, want)) {
			return true
		}
	}
	return false
}

// envCountButtonsPrefixed 统计名字以 prefix 开头的按钮（左栏环境项/删除按钮）。
func envCountButtonsPrefixed(tt *ui.Tester, prefix string) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleButton && strings.HasPrefix(ai.Name, prefix) {
			n++
		}
	}
	return n
}

func collectEnvSpecDiffs(tt *ui.Tester, envCount int) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 标题
	if !envHasExactText(tt, "环境变量") {
		add("[标题] 缺少「环境变量」标题（现为「环境与变量」，按设计稿改名）")
	}
	if envHasExactText(tt, "环境与变量") {
		add("[标题] 仍是旧标题「环境与变量」，应改为「环境变量」")
	}

	// ② 左栏环境列表（设计稿核心结构）
	if got := envCountButtonsPrefixed(tt, "环境："); got != envCount {
		add("[左栏] 环境列表项 %d 个，应为 %d 个（每项 Label 须为「环境：<名称>」）；当前仍是顶部下拉切换", got, envCount)
	}
	if envHasExactText(tt, "当前环境") {
		add("[左栏] 仍有「当前环境」标签 —— 设计稿把它换成左侧列表，应删除")
	}
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RolePopUpButton && ai.Name == "选择环境" {
			add("[左栏] 仍有「选择环境」下拉 —— 由左侧列表取代，应删除")
			break
		}
	}

	// ③ 新建环境：入口必须在左栏底部
	if !envHasButtonNamed(tt, "新建环境") {
		add("[左栏] 缺少「新建环境」入口（应在左栏底部，虚线按钮）")
	}
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Name == "新环境名" {
			add("[左栏] 仍有「新环境名」输入框 —— 应改为左栏内联输入，不要常驻在顶部")
			break
		}
	}

	// ④ 就地改名：删掉「重命名环境」的独立区域
	if envHasButtonNamed(tt, "重命名当前环境") || envHasButtonNamed(tt, "重命名环境") {
		add("[右栏] 仍有「重命名环境」按钮 —— 改为「环境名」输入框就地改名")
	}
	if !envHasExactText(tt, "环境名") {
		add("[右栏] 缺少「环境名」标签（就地改名入口）")
	}
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Name == "环境新名称" {
			add("[右栏] 仍有「环境新名称」输入框 —— 应合并为「环境名」")
			break
		}
	}

	// ⑤ 删除环境：移到行内
	if envHasButtonNamed(tt, "删除当前环境") {
		add("[左栏] 仍有独立的「删除环境」按钮 —— 应移到每个环境行尾")
	}
	if got := envCountButtonsPrefixed(tt, "删除环境 "); got != envCount {
		add("[左栏] 行内删除按钮 %d 个，应为 %d 个（Label 须为「删除环境 <名称>」）", got, envCount)
	}

	// ⑥ 变量表头
	for _, h := range []string{"启用", "变量名", "值", "敏感值"} {
		if !envHasExactText(tt, h) {
			add("[表格] 表头缺少「%s」", h)
		}
	}
	for _, old := range []string{"名称", "敏感"} {
		if envHasExactText(tt, old) {
			add("[表格] 表头仍是旧文案「%s」（应为「变量名」/「敏感值」）", old)
		}
	}

	// ⑦ 添加变量：删三件套，改成表格下方文字按钮
	if envHasButtonNamed(tt, "添加环境变量") {
		add("[表格] 仍有「添加环境变量」按钮 —— 应删除，改用表格下方「添加变量」")
	}
	for _, na := range []string{"新变量名", "新变量值"} {
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleTextField && ai.Name == na {
				add("[表格] 仍有「%s」输入框 —— 三件套应删除", na)
				break
			}
		}
	}
	if !envHasButtonNamed(tt, "添加变量") {
		add("[表格] 缺少「添加变量」入口")
	}

	// ⑧ 底栏
	if !envHasButtonNamed(tt, "取消") {
		add("[底栏] 缺少「取消」按钮")
	}
	if !envHasButtonNamed(tt, "保存") {
		add("[底栏] 缺少「保存」按钮")
	}
	if envHasButtonNamed(tt, "完成") {
		add("[底栏] 仍有「完成」按钮 —— 应改为「取消 + 保存」")
	}
	if envHasButtonNamed(tt, "保存环境") {
		add("[底栏] 仍有「保存环境」按钮 —— 统一为「保存」")
	}

	// ⑨ 界面不再显示文件说明（.secrets.yml / .gitignore 等只留在设置里）。
	for _, ai := range envDialogTexts(tt) {
		for _, leak := range []string{"secrets.yml", ".gitignore", "globals.yml", "environments/"} {
			if strings.Contains(ai.Name, leak) {
				add("[说明] 界面出现了文件说明「%s」：%s", leak, ai.Name)
			}
		}
	}

	return diffs
}

// TestEnvSpec 校验环境管理弹窗的语义契约。
func TestEnvSpec(t *testing.T) {
	report := os.Getenv("ENVUI_SPEC_REPORT") != ""
	enforce := os.Getenv("ENVUI_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("环境管理语义测试默认跳过；ENVUI_SPEC_REPORT=1 查看差距，ENVUI_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := envUITestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectEnvSpecDiffs(tt, len(a.currentCollection().EnvOrder)) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n环境管理语义与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
