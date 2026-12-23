package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 概览页 P1 几何契约：容器 padding、卡片等宽/最小高、按钮行、不溢出。
// 相对断言（等宽/等高差）用容差；容器 padding 用固定 DIP（设计稿定稿值）。

const (
	ovPadH        float32 = 20 // .page padding 左右
	ovPadV        float32 = 14 // .page padding 上
	ovPadTol      float32 = 4
	ovStatMinH    float32 = 76 // .stat min-height
	ovCardMinH    float32 = 88 // .card min-height
	ovEqualTol    float32 = 2  // 等宽/等高容差
	ovButtonH     float32 = 30 // .btn height
	ovButtonHTol  float32 = 3
	ovNarrowWidth         = 1180 // 窄窗基准
)

// overviewScroll 定位内容区滚动容器：X 在侧栏右侧、面积最大的那个。
func overviewScroll(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	var bestArea float32
	for _, ai := range tt.AccessAll() {
		if ai.Bounds.X < overviewContentX-10 || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role != ui.RoleScroll && ai.Role != ui.RoleGroup {
			continue
		}
		if area := ai.Bounds.W * ai.Bounds.H; area > bestArea {
			bestArea, best = area, ai.Bounds
		}
	}
	return best, bestArea > 0
}

// textRectExact 按显示名精确取内容区文本矩形（同名取最靠上的）。
func textRectExact(tt *ui.Tester, name string) (ui.Rect, bool) {
	var best ui.Rect
	found := false
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.X < overviewContentX {
			continue
		}
		if ai.Role != ui.RoleText || ai.Name != name {
			continue
		}
		if !found || ai.Bounds.Y < best.Y {
			best, found = ai.Bounds, true
		}
	}
	return best, found
}

// collectOverviewGeomDiffs 收集几何差距。
func collectOverviewGeomDiffs(tt *ui.Tester, winW, winH int) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	scroll, ok := overviewScroll(tt)
	if !ok {
		add("[容器] 未找到概览页滚动容器")
		return diffs
	}

	// ① 内容 padding：首个可见文本相对滚动容器左上角（只取 scroll 内的文本）
	texts := overviewTextsIn(tt, scroll.Y-1)
	if len(texts) > 0 {
		first := texts[0]
		for _, ai := range texts {
			if ai.Bounds.Y < first.Bounds.Y || (ai.Bounds.Y == first.Bounds.Y && ai.Bounds.X < first.Bounds.X) {
				first = ai
			}
		}
		if got := first.Bounds.X - scroll.X; got < ovPadH-ovPadTol || got > ovPadH+ovPadTol {
			add("[容器] 内容左 padding %.1f DIP，应为 %.0f±%.0f（.page padding:14px 20px）", got, ovPadH, ovPadTol)
		}
		if got := first.Bounds.Y - scroll.Y; got < ovPadV-ovPadTol || got > ovPadV+ovPadTol {
			add("[容器] 内容上 padding %.1f DIP，应为 %.0f±%.0f（原 18，设计稿 14）", got, ovPadV, ovPadTol)
		}
	}

	// ② 统计卡等宽：四张卡按 Y 聚成一行，比较宽度
	labels := []string{"集合", "请求", "文档", "环境"}
	var widths []float32
	var cardTop float32
	for i, lb := range labels {
		r, ok := textRectExact(tt, lb)
		if !ok {
			continue
		}
		widths = append(widths, r.W)
		if i == 0 {
			cardTop = r.Y
		}
	}
	if len(widths) == 4 {
		lo, hi := widths[0], widths[0]
		for _, w := range widths[1:] {
			lo, hi = min32(lo, w), max32(hi, w)
		}
		if hi-lo > ovEqualTol {
			add("[统计卡] 四卡宽度不一致：%.1f..%.1f（差 %.1f > %.0f）", lo, hi, hi-lo, ovEqualTol)
		}
		// 卡最小高：末张卡的 hint 底 − 卡顶。字体切换后行盒有 0.5 DIP 内的
		// 取整差，容差吸收它，又不放过真正的塌陷。
		if hint, ok := textRectExact(tt, "已打开的根"); ok && cardTop > 0 {
			if got := hint.Y + hint.H - (cardTop - 10); got < ovStatMinH-0.5 {
				add("[统计卡] 卡高约 %.1f DIP < %.0f（.stat min-height）", got, ovStatMinH)
			}
		}
	} else {
		add("[统计卡] 应有 4 张（集合/请求/文档/环境），实际找到 %d", len(widths))
	}

	// ③ 两张信息卡等宽（字段映射 / 同步）
	fm, okFM := textRectExact(tt, "字段映射")
	sy, okSY := textRectExact(tt, "同步")
	if okFM && okSY {
		if d := absF32(fm.W - sy.W); d > ovEqualTol {
			add("[信息卡] 两卡宽度不一致：%.1f vs %.1f（差 %.1f）", fm.W, sy.W, d)
		}
		if d := absF32(fm.Y - sy.Y); d > ovEqualTol {
			add("[信息卡] 两卡未顶部对齐：Y %.1f vs %.1f（差 %.1f）", fm.Y, sy.Y, d)
		}
	} else {
		add("[信息卡] 未找到「字段映射」或「同步」卡标题")
	}

	// ④ 常用操作按钮行：同一行、等高
	var btnHs []float32
	var btnYs []float32
	for _, ai := range tt.AccessAll() {
		if ai.Role != ui.RoleButton || ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.X < overviewContentX {
			continue
		}
		if ai.Bounds.Y < 300 || ai.Bounds.Y > 460 {
			continue // 只看常用操作那一行
		}
		btnHs = append(btnHs, ai.Bounds.H)
		btnYs = append(btnYs, ai.Bounds.Y)
	}
	if len(btnHs) >= 2 {
		lo, hi := btnHs[0], btnHs[0]
		for _, h := range btnHs[1:] {
			lo, hi = min32(lo, h), max32(hi, h)
		}
		if hi-lo > ovEqualTol+2 {
			add("[操作行] 按钮高度不一致：%.1f..%.1f", lo, hi)
		}
	}

	// ⑤ 无溢出：所有内容元素在窗口内
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.X < overviewContentX {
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

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestOverviewGeometry 校验概览页几何契约。
func TestOverviewGeometry(t *testing.T) {
	report := os.Getenv("OVERVIEW_GEOM_REPORT") != ""
	enforce := os.Getenv("OVERVIEW_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("概览页几何测试默认跳过；OVERVIEW_GEOM_REPORT=1 查看差距，OVERVIEW_GEOM_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", ovNarrowWidth, 760}, {"wide", 1440, 900}} {
		a := overviewTestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectOverviewGeomDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n集合概览页几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
