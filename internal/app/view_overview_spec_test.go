package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 概览页 P0 语义契约：把「集合概览页-MyGo原生UI实现规格.md」§0 那张差异表
// 变成可执行断言。测的是"页面该有什么文案/入口"，不含像素与坐标。
//
// 三模式与设置页一致：
//   OVERVIEW_SPEC_REPORT=1   只打印差距
//   OVERVIEW_SPEC_ENFORCE=1  任一差距即失败
//   默认跳过，不阻塞实现落地前的日常 go test

// overviewContentX 之后的元素才算概览页内容：左侧是集合树（宽 260），
// 顶栏/标签栏在最上方。用 X 阈值把"页面正文"与"外壳"分开。
const overviewContentX float32 = 290

// overviewTestApp 给概览页一个真实 Dir，让「路径行 / 刷新按钮」这类
// 依赖目录的块也进入渲染；demoCollection 的 Dir 是空的。
func overviewTestApp() *app {
	a := testApp()
	if col := a.currentCollection(); col != nil {
		col.Dir = "/home/zq-deepin/my-project/apidocgo1"
	}
	return a
}

// overviewTexts 返回内容区（X > overviewContentX）所有可见文本节点。
func overviewTexts(tt *ui.Tester) []ui.AccessInfo {
	return overviewTextsIn(tt, 0)
}

// overviewTextsIn 只取 Y >= minY 的文本，用来排除标签栏/顶栏文字。
func overviewTextsIn(tt *ui.Tester, minY float32) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.X < overviewContentX || ai.Bounds.Y < minY {
			continue
		}
		if ai.Role == ui.RoleText {
			out = append(out, ai)
		}
	}
	return out
}

// overviewButtonNamed 在内容区找名字包含 want 的按钮（显示名或 a11y 名都可能带前缀）。
func overviewButtonNamed(tt *ui.Tester, want string) (ui.AccessInfo, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.X < overviewContentX {
			continue
		}
		if ai.Role != ui.RoleButton {
			continue
		}
		if strings.Contains(ai.Name, want) || strings.Contains(ai.Value, want) {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

func collectOverviewSpecDiffs(tt *ui.Tester, wantTitle string) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	texts := overviewTexts(tt)
	hasText := func(s string) bool {
		for _, ai := range texts {
			if strings.Contains(ai.Name, s) {
				return true
			}
		}
		return false
	}
	// bigTitle 找内容区里最大的一行标题（H1）。
	var bigTitle string
	var bigH float32
	for _, ai := range texts {
		if ai.Bounds.Y < 200 && ai.Bounds.H > bigH {
			bigH = ai.Bounds.H
			bigTitle = ai.Name
		}
	}

	// ① H1 必须是集合名，不能与标签页「概览」重名（P1-4）
	if wantTitle != "" && bigTitle != wantTitle {
		add("[页头] H1 是 %q，应为集合名 %q（标签页已叫「概览」，H1 重名会让用户以为在顶层）", bigTitle, wantTitle)
	}

	// ② 面包屑「工作区」
	if !hasText("工作区") {
		add("[页头] 缺少面包屑「工作区 / 集合名」")
	}

	// ③ 页头重复计数应移除（P0-3）
	for _, ai := range texts {
		if strings.Contains(ai.Name, "个请求") && strings.Contains(ai.Name, "个文档") {
			add("[页头] 仍有重复计数 %q —— 与统计卡重复，应改为「刚刚刷新」按钮（P0-3）", ai.Name)
			break
		}
	}

	// ④ 刷新入口：设计稿放在页头右侧（P0-3）
	if !hasText("刚刚刷新") {
		add("[页头] 缺少「刚刚刷新」按钮（替代被删的重复计数）")
	}

	// ⑤ 「集合概览」tag（P1-4）
	if !hasText("集合概览") {
		add("[页头] 集合名旁缺少「集合概览」tag")
	}

	// ⑥ 小节标题：常用操作（不是「快捷动作」）+ 最近使用
	if !hasText("常用操作") {
		add("[小节] 缺少「常用操作」标题（现名「快捷动作」，本轮改名）")
	}
	if hasText("快捷动作") {
		add("[小节] 仍有旧标题「快捷动作」，应改为「常用操作」")
	}
	if !hasText("最近使用") {
		add("[小节] 缺少「最近使用」区块 —— 设计稿要求列出最近打开的请求/文档")
	}

	// ⑦ 常用操作按钮：顺序与成分（P1-9 删打开集合、R5 加两个）
	for _, name := range []string{"新建请求", "新建文档", "刷新", "Mock 设置", "同步设置"} {
		if _, ok := overviewButtonNamed(tt, name); !ok {
			add("[操作] 缺少按钮「%s」", name)
		}
	}
	if _, ok := overviewButtonNamed(tt, "打开集合"); ok {
		add("[操作] 仍有「打开集合」按钮 —— P1-9 已定稿移除（切换集合走顶栏 chip 下拉）")
	}

	// ⑧ 字段映射卡内的「查看文件格式」link（P2-11）
	if !hasText("查看文件格式") {
		add("[信息卡] 字段映射卡缺少「查看文件格式」链接（P2-11）")
	}

	// ⑨ 同步卡状态 tag（P2-10：卡内应有状态标签，不再把 lifecycle 混在卡下）
	if !hasText("同步正常") && !hasText("未绑定") {
		add("[信息卡] 同步卡缺少状态文案（应为「同步正常」或「未绑定…」）")
	}

	return diffs
}

// TestOverviewSpec 校验集合概览页的语义契约。
func TestOverviewSpec(t *testing.T) {
	report := os.Getenv("OVERVIEW_SPEC_REPORT") != ""
	enforce := os.Getenv("OVERVIEW_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("概览页语义测试默认跳过；OVERVIEW_SPEC_REPORT=1 查看差距，OVERVIEW_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 760}, {"wide", 1440, 900}} {
		a := overviewTestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectOverviewSpecDiffs(tt, a.currentCollection().Name) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n集合概览页语义与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
