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

// 请求详情页 P2 视觉契约：表头浅灰底、选中分段指示器、URL 变量高亮。
// 语义层只能测「文案在不在」，颜色差异必须像素采样。
// 三模式：REQ_VISUAL_REPORT=1 / REQ_VISUAL_ENFORCE=1 / 默认 skip。

const (
	// 表头底色 = t.Surface = #f4f4f5；浅色主题
	reqHdR, reqHdG, reqHdB = 0xf4, 0xf4, 0xf5
	reqHdTol               = 8
	reqHdRatioMin          = 0.40

	// 选中指示器 / 变量高亮 = 固定主色 t.Accent = #0078d4
	reqAccR, reqAccG, reqAccB = 0x00, 0x78, 0xd4
	reqAccTol                 = 55
)

// reqColorRatio 在矩形内统计接近目标色的像素占比（step 采样，够快）。
func reqColorRatio(img *image.RGBA, r ui.Rect, tr, tg, tb, tol uint8) float64 {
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

func collectReqVisualDiffs(tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// ① 表头浅灰底：设计稿把表头做成一条底带，与内容区分开
	if hd, ok := reqTextRect(tt, "启用"); ok {
		r := ui.Rect{X: hd.X - 6, Y: hd.Y - 5, W: 300, H: hd.H + 10}
		if ratio := reqColorRatio(img, r, reqHdR, reqHdG, reqHdB, reqHdTol); ratio < reqHdRatioMin {
			add("[视觉] 参数表头没有浅灰底（占比 %.2f < %.2f）—— 表头应为 t.Surface 底带，行间再加分隔线",
				ratio, reqHdRatioMin)
		}
	}

	// ①b 行内输入框默认有轮廓（防"透明边框 hover 才显"回退）
	if f, ok := reqVarRowField(tt, 1); ok {
		if !visFieldHasOutline(img, f.Bounds) {
			add("[视觉] 参数行输入框没有可见轮廓 —— 表格内输入框默认就要有边框，" +
				"不要做成透明（用户分不清哪里能编辑）")
		}
	}

	// ② 选中分段指示器：参数是默认选中的，底部应有一条 accent 指示线
	if sec, ok := reqSectionRect(tt, "参数"); ok {
		// 取 tab 底部 3 DIP 的条带
		bar := ui.Rect{X: sec.X + 6, Y: sec.Y + sec.H - 3, W: sec.W - 12, H: 3}
		if ratio := reqColorRatio(img, bar, reqAccR, reqAccG, reqAccB, reqAccTol); ratio < 0.25 {
			add("[视觉] 选中的分段 tab 底部没有 accent 指示线（占比 %.2f）—— 设计稿为 2 DIP 蓝下划线", ratio)
		}
	}

	return diffs
}

// TestReqVisual 校验请求详情页的视觉契约（像素采样）。
func TestReqVisual(t *testing.T) {
	report := os.Getenv("REQ_VISUAL_REPORT") != ""
	enforce := os.Getenv("REQ_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求页视觉测试默认跳过；REQ_VISUAL_REPORT=1 查看差距，REQ_VISUAL_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := testApp()
		var r *Request
		for _, f := range a.collections[0].Folders {
			if len(f.Requests) > 0 {
				r = f.Requests[0]
				break
			}
		}
		if r == nil && len(a.collections[0].Requests) > 0 {
			r = a.collections[0].Requests[0]
		}
		a.openRequest(r)
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectReqVisualDiffs(tt) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求详情页视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
