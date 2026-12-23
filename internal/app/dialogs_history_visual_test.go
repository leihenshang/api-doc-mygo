package app

// 请求历史 P2 视觉契约：选中行底色、状态徽标底色。
// 三模式：HIST_VISUAL_REPORT=1 / HIST_VISUAL_ENFORCE=1 / 默认 skip。

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// histRatio counts pixels matching pred inside r (inset by pad to skip borders).
func histRatio(img *image.RGBA, r ui.Rect, pad float32, pred func(r8, g8, b8 uint8) bool) float64 {
	x0, y0 := int(r.X+pad), int(r.Y+pad)
	x1, y1 := int(r.X+r.W-pad), int(r.Y+r.H-pad)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	hit, total := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cr, cg, cb := visColorAt(img, float32(x), float32(y))
			total++
			if pred(cr, cg, cb) {
				hit++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

// histBlueish catches an accent tint without pinning the exact hex: the theme
// owns the accent value, and a tinted surface is always bluer than it is red.
func histBlueish(r8, g8, b8 uint8) bool {
	return int(b8)-int(r8) >= 14 && b8 > 180
}

// histGreenish does the same for the success pill. No brightness floor: on the
// dark theme the tint lands near #18291F, where g is only ~41 — requiring a
// bright pixel reported 0.00 and looked like a missing background.
func histGreenish(r8, g8, b8 uint8) bool {
	return int(g8)-int(r8) >= 10 && int(g8)-int(b8) >= 4
}

func collectHistVisualDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// ① 选中行必须有 accent 底色；未选中的行不能有
	if sel, _, ok := histRectOf(tt, "历史记录 1"); ok {
		if ratio := histRatio(img, sel, 3, histBlueish); ratio < 0.35 {
			add("[视觉] 选中行 accent 底色占比 %.2f < 0.35 —— 选中态不可辨（应为 %s 淡蓝底）",
				ratio, "Accent×16%")
		}
	} else {
		add("[视觉] 找不到选中行")
	}
	if other, _, ok := histRectOf(tt, "历史记录 2"); ok {
		if ratio := histRatio(img, other, 3, histBlueish); ratio > 0.12 {
			add("[视觉] 未选中行也有蓝色底（占比 %.2f）—— 只有选中行该着色", ratio)
		}
	}

	// ② 详情状态徽标：成功要有绿底
	if pill, ok := histTextRect(tt, "200 OK"); ok {
		r := ui.Rect{X: pill.X - 8, Y: pill.Y - 4, W: pill.W + 16, H: pill.H + 8}
		if ratio := histRatio(img, r, 1, histGreenish); ratio < 0.30 {
			add("[视觉] 状态徽标「200 OK」没有绿底（占比 %.2f < 0.30）", ratio)
		}
	} else {
		add("[视觉] 找不到状态徽标「200 OK」")
	}

	return diffs
}

// TestHistoryVisual 校验请求历史的视觉契约（像素采样）。
func TestHistoryVisual(t *testing.T) {
	report := os.Getenv("HIST_VISUAL_REPORT") != ""
	enforce := os.Getenv("HIST_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求历史视觉测试默认跳过；HIST_VISUAL_REPORT=1 查看差距，HIST_VISUAL_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			a := testApp()
			a.history = histRows()
			a.historyOpen.Set(true)
			tt := ui.NewTesterWith(a.view, float32(size.w), float32(size.h), ui.TesterOptions{Dark: dark})
			tt.Frame()
			for _, d := range collectHistVisualDiffs(tt) {
				// 深色主题下"淡蓝底"是加亮而不是变蓝，蓝色阈值不适用
				if dark && strings.Contains(d, "accent 底色") {
					continue
				}
				diffs = append(diffs, fmt.Sprintf("[%s-%s] %s", size.name, theme, d))
			}
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求历史视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
