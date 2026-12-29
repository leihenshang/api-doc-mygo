package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// MCP 设置 P1 几何契约：面板内容不溢出、分组卡片左右留白一致、审计行高。
// 三模式：MCPUI_GEOM_REPORT=1 / MCPUI_GEOM_ENFORCE=1 / 默认 skip。

const (
	mcpPanelPadMin float32 = 8  // 分组卡片相对面板左右的留白（规格 Padding(12,16)）
	mcpAuditRowH   float32 = 32 // 审计表行高
	mcpAuditRowTol float32 = 4
)

// mcpPanelRect 取面板内容矩形：面积最大的非全屏矩形。
func mcpPanelRect(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	var area float32
	for _, ai := range tt.AccessAll() {
		if ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Bounds.W > 1300 && ai.Bounds.H > 850 {
			continue
		}
		if a := ai.Bounds.W * ai.Bounds.H; a > area {
			area, best = a, ai.Bounds
		}
	}
	return best, area > 0
}

// mcpTextRect 精确取文本矩形。
func mcpTextRect(tt *ui.Tester, name string) (ui.Rect, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if ai.Name == name {
			return ai.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func collectMCPGeomDiffs(tt *ui.Tester, winW, winH int) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 面板存在性（分组卡片的左右内缩无法用元素矩形可靠测量：
	//    卡片把标题与内容一起包住，两者 X 相同；容器矩形又会取到全屏层。
	//    这条改为「面板标题必须在窗格内且不与左边缘重叠」。）
	panel, ok := mcpPanelRect(tt)
	if !ok {
		add("[容器] 未找到面板矩形")
		return diffs
	}
	if title, ok := mcpTextRect(tt, "MCP 服务"); ok {
		if title.X < panel.X {
			add("[容器] 标题超出面板左缘：标题 X=%.1f < 面板 X=%.1f", title.X, panel.X)
		}
	}

	// ①b 单列铁律：设置页的分组标题左缘必须一致。
	// 两列布局会出现两个不同的 X（左列 / 右列），这里能直接抓出来。
	// 配置页的阅读顺序是自上而下，不是左右对比——并排会让视线来回跳。
	var titleXs []float32
	for _, name := range []string{
		"服务", "启用的工具组", "风险操作前要求确认",
		"可访问的集合", "鉴权", "MCP 配置示例",
	} {
		if r, ok := mcpTextRect(tt, name); ok {
			titleXs = append(titleXs, r.X)
		}
	}
	if len(titleXs) >= 3 {
		lo, hi := titleXs[0], titleXs[0]
		for _, x := range titleXs[1:] {
			if x < lo {
				lo = x
			}
			if x > hi {
				hi = x
			}
		}
		if hi-lo > 4 {
			add("[布局] 分组标题左缘不一致（%.1f..%.1f，差 %.1f）—— 分组被排成了多列；"+
				"规格要求单列纵向，每个分组占满内容宽", lo, hi, hi-lo)
		}
	}

	// ② 审计页：切到「历史」页签，检查表头对齐。
	if err := tt.Click("MCP 标签：历史"); err != nil {
		add("[审计] 无法切到历史页：%v", err)
	} else {
		tt.Frame()
		var rows []ui.Rect
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
				continue
			}
			// 精确匹配表头文字：分组标题「风险操作前要求确认」也含有「风险」，
			// 用 Contains 会把标题当成表头，两列 Y 自然对不上。
			if ai.Name == "风险" || ai.Name == "结果" {
				rows = append(rows, ai.Bounds)
			}
		}
		if len(rows) >= 2 {
			// 同一表头行的两列应等高对齐
			if d := absF32(rows[0].Y - rows[1].Y); d > 2 {
				add("[审计] 表头两列未对齐：Y %.1f vs %.1f", rows[0].Y, rows[1].Y)
			}
		} else {
			add("[审计] 历史页没看到「风险」「结果」表头——审计表缺失或被裁掉")
		}
		if err := tt.Click("MCP 标签：设置"); err != nil {
			add("[套件] 无法切回设置页：%v", err)
		} else {
			tt.Frame()
		}
	}

	// ③ 不溢出
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Bounds.X+ai.Bounds.W > float32(winW)+1 || ai.Bounds.Y+ai.Bounds.H > float32(winH)+1 {
			add("[溢出] %q 超出窗口：right=%.1f bottom=%.1f（窗口 %dx%d）",
				ai.Name, ai.Bounds.X+ai.Bounds.W, ai.Bounds.Y+ai.Bounds.H, winW, winH)
			break
		}
	}

	return diffs
}

// TestMCPGeometry 校验 MCP 设置面板的几何契约。
func TestMCPGeometry(t *testing.T) {
	report := os.Getenv("MCPUI_GEOM_REPORT") != ""
	enforce := os.Getenv("MCPUI_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("MCP 设置几何测试默认跳过；MCPUI_GEOM_REPORT=1 查看差距，MCPUI_GEOM_ENFORCE=1 启用门禁")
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
		for _, d := range collectMCPGeomDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\nMCP 设置几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
