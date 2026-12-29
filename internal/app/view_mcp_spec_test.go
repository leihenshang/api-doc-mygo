package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// MCP 设置 P0 语义契约：把「MCP设置-MyGo原生UI实现规格.md」§0 差异表变成断言。
// 三模式：MCPUI_SPEC_REPORT=1 / MCPUI_SPEC_ENFORCE=1 / 默认 skip。

// mcpTestApp 打开 MCP 面板。
func mcpTestApp() (*app, *ui.Tester) {
	a := testApp()
	a.panel = "mcp"
	a.panelOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

// 面板是**单列纵向**，八张卡片加起来比任何窗口都高，所以「此刻在屏上」
// 不等于「页面上有」。下面三个函数先用当前帧快路径，找不到就把面板从头滚到
// 底再找一遍；mcpReveal 把某个元素滚进可视区并**留在那里**（视觉/几何契约要
// 采样它的像素与矩形）。
func mcpBodyRect(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role != ui.RoleScroll || ai.Bounds.W < 300 || ai.Bounds.H < 100 {
			continue
		}
		if ai.Bounds.W*ai.Bounds.H > best.W*best.H {
			best = ai.Bounds
		}
	}
	return best, best.W > 0
}

// mcpScrollPanel moves the panel body by dy DIPs (positive scrolls down).
func mcpScrollPanel(tt *ui.Tester, dy float32) {
	body, ok := mcpBodyRect(tt)
	if !ok {
		return
	}
	tt.Scroll(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2}, 0, dy)
	tt.Frame()
}

// mcpScrollToBottom / mcpScrollToTop walk the panel to one end. The steps are
// fixed rather than "until nothing moves": a step that lands on the same frame
// is not proof of the end, and the panel is at most eight cards tall.
func mcpScrollToBottom(tt *ui.Tester) {
	for i := 0; i < 16; i++ {
		mcpScrollPanel(tt, 400)
	}
}

func mcpScrollToTop(tt *ui.Tester) {
	for i := 0; i < 16; i++ {
		mcpScrollPanel(tt, -400)
	}
}

// mcpPageNames 是滚过整页后出现过的元素名（按 tester 缓存，避免每次断言
// 都重走一遍）。
var mcpPageNames = map[*ui.Tester]map[string]bool{}

func mcpPage(tt *ui.Tester) map[string]bool {
	if names, ok := mcpPageNames[tt]; ok {
		return names
	}
	names := map[string]bool{}
	collect := func() {
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 || ai.Name == "" {
				continue
			}
			names[ai.Name] = true
		}
	}
	collect()
	mcpScrollToBottom(tt)
	collect()
	mcpScrollToTop(tt)
	mcpPageNames[tt] = names
	return names
}

// mcpHasText / mcpHasButton：面板内任意元素按名字找。
func mcpHasText(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return true
		}
	}
	for name := range mcpPage(tt) {
		if strings.Contains(name, want) {
			for _, ai := range tt.AccessAll() {
				if ai.Name == name && ai.Role == ui.RoleText {
					return true
				}
			}
		}
	}
	return false
}

func mcpHasClickable(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role == ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return true
		}
	}
	for name := range mcpPage(tt) {
		if strings.Contains(name, want) {
			for _, ai := range tt.AccessAll() {
				if ai.Name == name && ai.Role != ui.RoleText {
					return true
				}
			}
		}
	}
	return false
}

// mcpReveal scrolls the panel until name is on screen and leaves it there.
func mcpReveal(tt *ui.Tester, name string) bool {
	visible := func() bool {
		for _, ai := range tt.AccessAll() {
			if ai.Name == name && !ai.Offscreen && ai.Bounds.H > 0 {
				return true
			}
		}
		return false
	}
	if visible() {
		return true
	}
	for i := 0; i < 16; i++ {
		mcpScrollPanel(tt, 300)
		if visible() {
			return true
		}
	}
	return false
}

// mcpCheckboxes 返回面板内所有复选框的 a11y 名。
func mcpCheckboxes(tt *ui.Tester) []string {
	var out []string
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleCheckBox {
			continue
		}
		out = append(out, ai.Name)
	}
	return out
}

func collectMCPSpecDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 页面用「设置 / 历史」两个页签切换
	for _, tab := range []string{"MCP 标签：设置", "MCP 标签：历史"} {
		if !mcpHasClickable(tt, tab) {
			add("[结构] 缺少页签「%s」", tab)
		}
	}

	// ② 设置页的分组标题
	for _, sec := range []string{
		"服务", "启用的工具组", "风险操作前要求确认",
		"可访问的集合", "鉴权", "MCP 配置示例",
	} {
		if !mcpHasText(tt, sec) {
			add("[分组] 缺少分组标题「%s」", sec)
		}
	}
	// 永久信任只在未关闭确认时出现，单独判断
	if !mcpHasText(tt, "永久信任的工具组") && !mcpHasText(tt, "风险操作前要求确认") {
		add("[分组] 缺少「永久信任的工具组」或其前置「风险操作前要求确认」")
	}

	// ③ 工具组：3 个复选框（read/write/send），不再是逗号文本框
	//
	// The design draft drew four boxes (读取 / 写入 / 发送请求 / 文档), but the
	// server registers tools under three groups and the 文档 group never
	// existed. Adding it now would change the meaning of a saved MCPGroups list
	// — a user with ["read","write"] would silently lose the doc tools — so the
	// panel follows what is registered.
	for _, g := range []string{"读取", "写入", "发送请求"} {
		if !mcpHasClickable(tt, g) {
			add("[工具组] 缺少复选框「%s」", g)
		}
	}
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && strings.Contains(ai.Name, "MCP 工具组") {
			add("[工具组] 仍是「MCP 工具组」逗号文本框 —— 应改为 3 个复选框")
			break
		}
	}

	// ④ 集合：勾选列表，不再是白名单文本框
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && strings.Contains(ai.Name, "MCP 集合白名单") {
			add("[集合] 仍是「集合白名单」逗号文本框 —— 应改为已打开集合勾选列表")
			break
		}
	}
	if !mcpHasClickable(tt, "允许写集合") {
		add("[集合] 缺少「允许写集合」")
	}

	// ⑤ 鉴权：重新生成令牌
	if !mcpHasClickable(tt, "重新生成") {
		add("[鉴权] 缺少「重新生成」令牌入口")
	}

	// ⑥ 永久信任：清空全部
	if mcpHasText(tt, "永久信任的工具组") && !mcpHasClickable(tt, "清空全部") {
		add("[永久信任] 缺少「清空全部」")
	}

	// ⑦ 历史页：审计表要有表头列
	if err := tt.Click("MCP 标签：历史"); err != nil {
		add("[结构] 无法切换到历史页：%v", err)
	} else {
		tt.Frame()
		if !mcpHasText(tt, "调用审计") {
			add("[分组] 历史页缺少「调用审计」")
		}
		for _, h := range []string{"时间", "工具", "风险", "结果"} {
			if !mcpHasText(tt, h) {
				add("[审计] 缺少表头「%s」（应改为表格）", h)
			}
		}
		if err := tt.Click("MCP 标签：设置"); err != nil {
			add("[结构] 无法切回设置页：%v", err)
		} else {
			tt.Frame()
		}
	}

	return diffs
}

// TestMCPSpec 校验 MCP 设置面板的语义契约。
func TestMCPSpec(t *testing.T) {
	report := os.Getenv("MCPUI_SPEC_REPORT") != ""
	enforce := os.Getenv("MCPUI_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("MCP 设置语义测试默认跳过；MCPUI_SPEC_REPORT=1 查看差距，MCPUI_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := testApp()
		a.panel = "mcp"
		a.panelOpen.Set(true)
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectMCPSpecDiffs(tt) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\nMCP 设置语义与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
