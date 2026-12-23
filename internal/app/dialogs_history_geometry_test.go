package app

// 请求历史 P1 几何契约：弹窗宽、列表列宽、行高、操作行贴底、不溢出。
// 三模式：HIST_GEOM_REPORT=1 / HIST_GEOM_ENFORCE=1 / 默认 skip。

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const (
	histListW    float32 = 392 // 设计稿列表列宽
	histListWTol float32 = 8
	histRowH     float32 = 72 // 行高
	histRowHTol  float32 = 4
	histMinWinW  float32 = 880 // 720 的旧弹窗放不下 392 + 详情
)

// histRectOf finds the first non-text node whose label contains want.
// Contains (not prefix) because a11y names carry context: the primary button is
// "从历史回到请求" while the design calls it "回到请求".
func histRectOf(tt *ui.Tester, want string) (ui.Rect, string, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role == ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return ai.Bounds, ai.Name, true
		}
	}
	return ui.Rect{}, "", false
}

// histTextRect finds an exact text node.
func histTextRect(tt *ui.Tester, name string) (ui.Rect, bool) {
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

func collectHistGeomDiffs(tt *ui.Tester, winW, winH int, zoom float32) []string {
	if zoom <= 0 {
		zoom = 1
	}
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 列表列宽：行的宽度就是列宽（行 FillWidth）
	row, _, ok := histRectOf(tt, "历史记录 ")
	if !ok {
		add("[列表] 找不到列表行，无法测量列宽")
		return diffs
	}
	// 断言用 DIP：应用 zoom 会把所有尺寸按比例放大，直接比像素会让 1.1 的默认
	// 缩放变成"列宽错了 39 DIP"。
	if d := row.W/zoom - histListW; d > histListWTol || d < -histListWTol {
		add("[列表] 行宽 %.1f DIP（实测 %.1f / zoom %.2f），应约 %.0f —— 弹窗仍可能是旧的 720 宽",
			row.W/zoom, row.W, zoom, histListW)
	}
	// ② 行高
	if d := row.H/zoom - histRowH; d > histRowHTol || d < -histRowHTol {
		add("[列表] 行高 %.1f DIP，应约 %.0f", row.H/zoom, histRowH)
	}

	// ③ 详情列要有空间：URL 文本宽应大于「弹窗宽 - 列表宽 - padding」的一半
	if url, ok := histTextRect(tt, "http://127.0.0.1:2027/echo?a=1"); ok {
		want := float32(winW)/zoom - histListW - 120 // 详情列应有的宽度
		if url.W < want*0.5 {
			add("[详情] URL 文本宽 %.1f 过窄（详情列应约 %.0f 宽）—— 两栏比例失衡", url.W, want)
		}
		if url.X/zoom < histListW {
			add("[详情] URL 起点 %.1f DIP < 列表宽 %.0f —— 详情被压到列表下面", url.X/zoom, histListW)
		}
	} else {
		add("[详情] 找不到 URL 文本")
	}

	// ④ 操作行贴底：主按钮必须完整可见，且靠近弹窗底部
	btn, name, ok := histRectOf(tt, "回到请求")
	if !ok {
		add("[操作行] 找不到「回到请求」")
	} else {
		if btn.Y+btn.H > float32(winH)-8 {
			add("[操作行] %q 底边 %.1f 越出窗口（high %.0f）", name, btn.Y+btn.H, float32(winH))
		}
		if btn.X+btn.W > float32(winW)-8 {
			add("[操作行] %q 右边 %.1f 越出窗口（宽 %.0f）", name, btn.X+btn.W, float32(winW))
		}
	}

	// ⑤ 任何可见节点都不该越界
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

// TestHistoryGeometry 校验请求历史的几何契约。
func TestHistoryGeometry(t *testing.T) {
	report := os.Getenv("HIST_GEOM_REPORT") != ""
	enforce := os.Getenv("HIST_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求历史几何测试默认跳过；HIST_GEOM_REPORT=1 查看差距，HIST_GEOM_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := testApp()
		a.history = histRows()
		a.historyOpen.Set(true)
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectHistGeomDiffs(tt, size.w, size.h, a.zoom) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求历史几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
