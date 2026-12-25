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

// 概览页 P2 视觉契约：语义层能测「标题文字在不在」，但测不出「标题左侧那条
// 3 DIP 蓝色竖条在不在」——`.sec h2::before` 是设计稿的层级信号，纯颜色差异
// 只能靠像素采样。AccessInfo 无颜色字段，用 tt.Image()。
//
// 三模式：
//   OVERVIEW_VISUAL_REPORT=1  只打印
//   OVERVIEW_VISUAL_ENFORCE=1 门禁
//   默认跳过

const (
	// 固定主色 t.Accent = #0078d4
	ovAccentR, ovAccentG, ovAccentB = 0x00, 0x78, 0xd4
	ovAccentTol                     = 60 // 抗锯齿会让竖条边缘变淡，容差放宽
)

// ovHasAccentBar 在标题文字左侧 2..16 DIP、垂直中心附近扫一列像素，
// 找是否有一条接近 accent 的竖条。
func ovHasAccentBar(img *image.RGBA, r ui.Rect) bool {
	y0 := int(r.Y + r.H*0.25)
	y1 := int(r.Y + r.H*0.75)
	for x := int(r.X - 16); x <= int(r.X-2); x++ {
		for y := y0; y <= y1; y++ {
			cr, cg, cb := visColorAt(img, float32(x), float32(y))
			if visAbsU(cr, ovAccentR) <= ovAccentTol &&
				visAbsU(cg, ovAccentG) <= ovAccentTol &&
				visAbsU(cb, ovAccentB) <= ovAccentTol {
				return true
			}
		}
	}
	return false
}

func collectOverviewVisualDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// 小节标题：常用操作 / 最近使用 —— 设计稿每个 h2 前都有 3 DIP 蓝竖条
	for _, title := range []string{"常用操作", "最近使用"} {
		r, ok := textRectExact(tt, title)
		if !ok {
			add("[视觉] 未找到小节标题 %q，无法校验其左侧蓝竖条", title)
			continue
		}
		if !ovHasAccentBar(img, r) {
			add("[视觉] 小节标题 %q 左侧缺少 3 DIP 蓝竖条（设计稿 .sec h2::before，是分组层级信号）", title)
		}
	}

	// 同步卡的状态 tag：设计稿「同步正常」用绿色淡底，不能只是普通文字
	if tag, ok := textRectExact(tt, "同步正常"); ok {
		if !ovHasTint(img, tag, 8, 0x0f, 0x9d, 0x6e, 40) {
			add("[视觉] 「同步正常」缺少绿色淡底 tag 背景（设计稿 .tag.ok）")
		}
	}

	return diffs
}

// ovHasTint 在文字矩形外扩 pad 的区域内，统计接近目标色（可含 alpha 混合后）的像素占比。
func ovHasTint(img *image.RGBA, r ui.Rect, pad float32, tr, tg, tb, tol uint8) bool {
	x0, y0 := int(r.X-pad), int(r.Y-pad)
	x1, y1 := int(r.X+r.W+pad), int(r.Y+r.H+pad)
	hit, total := 0, 0
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			cr, cg, cb := visColorAt(img, float32(x), float32(y))
			total++
			// 绿底带 alpha(0.1) 混合在白/灰上，主色偏移大，这里只判"绿通道显著高于红蓝"
			if cg > cr+18 && cg > cb+18 && visAbsU(cg, tg) < 90 {
				hit++
			}
		}
	}
	return total > 0 && float64(hit)/float64(total) > 0.10
}

// TestOverviewVisual 校验概览页视觉契约（像素采样）。
func TestOverviewVisual(t *testing.T) {
	report := os.Getenv("OVERVIEW_VISUAL_REPORT") != ""
	enforce := os.Getenv("OVERVIEW_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("概览页视觉测试默认跳过；OVERVIEW_VISUAL_REPORT=1 查看差距，OVERVIEW_VISUAL_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", ovNarrowWidth, 760}, {"wide", 1440, 900}} {
		a := overviewTestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectOverviewVisualDiffs(tt) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n集合概览页视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
