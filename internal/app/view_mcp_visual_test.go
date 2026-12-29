package app

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// MCP 设置 P2 视觉契约：运行状态徽标有底色、分组卡片有边框。
// 三模式：MCPUI_VISUAL_REPORT=1 / MCPUI_VISUAL_ENFORCE=1 / 默认 skip。

const (
	// 审计表头底色 = t.Surface = #f4f4f5
	mcpHdR, mcpHdG, mcpHdB = 0xf4, 0xf4, 0xf5
	mcpHdTol               = 8
)

func mcpColorRatio(img *image.RGBA, r ui.Rect, tr, tg, tb, tol uint8) float64 {
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	hit, total := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cr, cg, cb := visColorAt(img, float32(x), float32(y))
			total++
			if visAbsU(cr, tr) <= tol && visAbsU(cg, tg) <= tol && visAbsU(cb, tb) <= tol {
				hit++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

func collectMCPVisualDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// 审计表在「历史」页签：先切页签，再取帧、再采样。顺序不能反——Image()
	// 给的是当前帧，切完不重新取帧就会采到切换前的位置。
	if err := tt.Click("MCP 标签：历史"); err != nil {
		add("[视觉] 无法切到历史页：%v", err)
		return diffs
	}
	tt.Frame()
	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// ① 审计表头要做成一条浅灰底带（与其它模块的表格一致）。
	//    现状审计是「过滤框 + 文本行」，没有表头；实现后表头 30 DIP + t.Surface 底。
	var hd ui.Rect
	hdFound := false
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if ai.Name == "时间" {
			hd, hdFound = ai.Bounds, true
			break
		}
	}
	if !hdFound {
		add("[视觉] 未找到审计表头「时间」，无法校验表头底色")
	} else {
		r := ui.Rect{X: hd.X - 6, Y: hd.Y - 5, W: 320, H: hd.H + 10}
		if ratio := mcpColorRatio(img, r, mcpHdR, mcpHdG, mcpHdB, mcpHdTol); ratio < 0.40 {
			add("[视觉] 审计表头没有浅灰底（占比 %.2f < 0.40）—— 表头应为 t.Surface 底带", ratio)
		}
	}

	return diffs
}

// TestMCPVisual 校验 MCP 设置面板的视觉契约（像素采样）。
func TestMCPVisual(t *testing.T) {
	report := os.Getenv("MCPUI_VISUAL_REPORT") != ""
	enforce := os.Getenv("MCPUI_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("MCP 设置视觉测试默认跳过；MCPUI_VISUAL_REPORT=1 查看差距，MCPUI_VISUAL_ENFORCE=1 启用门禁")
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
		for _, d := range collectMCPVisualDiffs(tt) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\nMCP 设置视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
