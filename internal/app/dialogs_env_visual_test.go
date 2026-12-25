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

// 环境管理 P2 视觉契约：语义层能测「元素在不在」，但测不出
// 「选中的环境项有没有淡蓝底」「表头有没有浅灰底」——纯颜色差异只能像素采样。
//
// 三模式：ENVUI_VISUAL_REPORT=1 / ENVUI_VISUAL_ENFORCE=1 / 默认 skip。

const (
	// 选中项底色 = 固定主色 t.Accent(#0078d4) 以 alpha 0.12 混在白底上 ≈ #e0effa
	envSelR, envSelG, envSelB = 0xe0, 0xef, 0xfa
	envSelTol                 = 22
	envSelRatioMin            = 0.45

	// 表头底色 = t.Surface = #f4f4f5
	envHdR, envHdG, envHdB = 0xf4, 0xf4, 0xf5
	envHdTol               = 8
	envHdRatioMin          = 0.45
)

// envRegionRatio 在矩形内（可外扩 pad）统计接近目标色的像素占比。
func envRegionRatio(img *image.RGBA, r ui.Rect, pad float32, tr, tg, tb, tol uint8) float64 {
	x0, y0 := int(r.X+pad), int(r.Y+pad)
	x1, y1 := int(r.X+r.W-pad), int(r.Y+r.H-pad)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	hit, total := 0, 0
	for y := y0; y <= y1; y += 2 {
		for x := x0; x <= x1; x += 2 {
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

// visFieldHasOutline 判断输入框是否有可见轮廓：上边框应比内部明显更暗。
// 用于防止"表格内输入框做成透明、hover 才显"——那样用户看不出哪里能编辑。
func visFieldHasOutline(img *image.RGBA, r ui.Rect) bool {
	if r.W < 10 || r.H < 10 {
		return true // 太小不判，避免误报
	}
	x := int(r.X + r.W/2)
	er, eg, eb := visColorAt(img, float32(x), r.Y+1)     // 上边框
	ir, ig, ib := visColorAt(img, float32(x), r.Y+r.H/2) // 内部
	return int(ir)-int(er) >= 6 || int(ig)-int(eg) >= 6 || int(ib)-int(eb) >= 6
}

func collectEnvVisualDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// ① 选中的环境项：淡蓝底（设计稿用底色表达"当前在哪一个环境"）
	item, ok := envListItem(tt)
	if !ok {
		add("[视觉] 未找到环境列表项，无法校验选中态底色")
	} else {
		if ratio := envRegionRatio(img, item.Bounds, 3, envSelR, envSelG, envSelB, envSelTol); ratio < envSelRatioMin {
			add("[视觉] 环境项 %q 没有淡蓝选中底（占比 %.2f < %.2f）—— 应用 t.Accent.Alpha(0.12) 作背景",
				item.Name, ratio, envSelRatioMin)
		}
	}

	// ①b 行内输入框默认有轮廓（防"透明边框 hover 才显"回退）
	var varField ui.Rect
	varFieldFound := false
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleTextField {
			continue
		}
		if strings.Contains(ai.Name, "环境变量名 1") {
			varField, varFieldFound = ai.Bounds, true
			break
		}
	}
	if varFieldFound {
		if !visFieldHasOutline(img, varField) {
			add("[视觉] 变量行输入框没有可见轮廓 —— 表格内输入框默认就要有边框，" +
				"不要做成透明（用户分不清哪里能编辑）")
		}
	}

	// ② 表头浅灰底：让表格与内容区分开，靠底色而非边框
	var hd ui.Rect
	hdFound := false
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleText && ai.Name == "变量名" {
			hd, hdFound = ai.Bounds, true
			break
		}
	}
	if !hdFound {
		add("[视觉] 未找到表头「变量名」，无法校验表头底色")
	} else {
		// 表头底色在文字周围；外扩 6 采到整条表头带
		if ratio := envRegionRatio(img, hd, -6, envHdR, envHdG, envHdB, envHdTol); ratio < envHdRatioMin {
			add("[视觉] 变量表表头没有浅灰底（占比 %.2f < %.2f）—— 应用 t.Surface 作表头背景",
				ratio, envHdRatioMin)
		}
	}

	return diffs
}

// TestEnvVisual 校验环境管理弹窗的视觉契约（像素采样）。
func TestEnvVisual(t *testing.T) {
	report := os.Getenv("ENVUI_VISUAL_REPORT") != ""
	enforce := os.Getenv("ENVUI_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("环境管理视觉测试默认跳过；ENVUI_VISUAL_REPORT=1 查看差距，ENVUI_VISUAL_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := envUITestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectEnvVisualDiffs(tt) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n环境管理视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
