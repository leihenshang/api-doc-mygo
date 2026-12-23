package app

// 响应区 P2 视觉契约：选中分段的下划线、表头底色、斑马纹、状态 pill 的底色。
// 只验证「有区分」而不钉死具体色值 —— 颜色由主题决定，深浅两套都要成立。
// 三模式：RESP_VISUAL_REPORT=1 / RESP_VISUAL_ENFORCE=1 / 默认 skip。

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func respPixel(img *image.RGBA, x, y float32) (uint8, uint8, uint8) {
	return visColorAt(img, x, y)
}

// respBandRatio counts the share of pixels in r (a horizontal band) that pass
// pred; used for the 2 DIP underline under a selected tab.
func respBandRatio(img *image.RGBA, r ui.Rect, pred func(uint8, uint8, uint8) bool) float64 {
	if r.W <= 0 {
		return 0
	}
	hit, total := 0, 0
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			cr, cg, cb := respPixel(img, float32(x), float32(y))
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

func respAccentish(r8, g8, b8 uint8) bool {
	return int(b8)-int(r8) >= 40 && b8 > 120
}

// respColorDiff reports the largest channel difference between two samples.
func respColorDiff(a1, a2, a3, b1, b2, b3 uint8) int {
	f := func(x, y uint8) int {
		if x > y {
			return int(x) - int(y)
		}
		return int(y) - int(x)
	}
	return max(f(a1, b1), f(a2, b2), f(a3, b3))
}

func collectRespVisualDiffs(t *testing.T, tt *ui.Tester, img *image.RGBA, a *app) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }
	left := respPaneLeft(tt)

	// ① 选中的分段有 2 DIP 强调色下划线，其余分段没有。选中项从 a11y 顺序取，
	// 不写死名字 —— 夹具默认停在「正文」。
	names := respTabNames(tt)
	sel := -1
	if tb := a.activeTab(); tb != nil {
		sel = tb.RespSection
	}
	if sel < 0 || sel >= len(names) {
		add("[分段] 选中索引 %d 超出分段数 %d", sel, len(names))
	} else {
		if tab, ok := respBoxIn(tt, "响应分段："+names[sel], left); ok {
			band := ui.Rect{X: tab.X + 2, Y: tab.Y + tab.H - 2, W: tab.W - 4, H: 2}
			if got := respBandRatio(img, band, respAccentish); got < 0.5 {
				add("[分段] 选中 %q 的下划线强调色占比 %.2f < 0.50", names[sel], got)
			}
		} else {
			add("[分段] 找不到选中的 %q", names[sel])
		}
		for i, n := range names {
			if i == sel {
				continue
			}
			if tab, ok := respBoxIn(tt, "响应分段："+n, left); ok {
				band := ui.Rect{X: tab.X + 2, Y: tab.Y + tab.H - 2, W: tab.W - 4, H: 2}
				if got := respBandRatio(img, band, respAccentish); got > 0.4 {
					add("[分段] 未选中的 %q 也有强调色下划线（%.2f）", n, got)
				}
			}
		}
	}

	// ② 响应头：表头底色与首行不同，且相邻行有斑马差异。
	a.activeTab().setRespSection(1)
	tt.Frame()
	img = tt.Image()
	hName, okH := respBoxIn(tt, T("名称"), left)
	r1, ok1 := respBoxIn(tt, "Content-Type", left)
	r2, ok2 := respBoxIn(tt, "Content-Length", left)
	if !okH || !ok1 || !ok2 {
		add("[响应头] 取样点缺失（表头 %v / 行1 %v / 行2 %v）", okH, ok1, ok2)
		return diffs
	}
	// 取每行文字右侧 20 DIP 的空白处，避免文字笔画干扰。
	sx := hName.X + hName.W + 20
	hr, hg, hb := respPixel(img, sx, hName.Y+hName.H/2)
	r1r, r1g, r1b := respPixel(img, sx, r1.Y+r1.H/2)
	r2r, r2g, r2b := respPixel(img, sx, r2.Y+r2.H/2)
	if respColorDiff(hr, hg, hb, r1r, r1g, r1b) < 4 {
		add("[响应头] 表头底色与首行相同（%d,%d,%d vs %d,%d,%d）", hr, hg, hb, r1r, r1g, r1b)
	}
	if respColorDiff(r1r, r1g, r1b, r2r, r2g, r2b) < 3 {
		add("[响应头] 相邻两行无斑马差异（%d,%d,%d vs %d,%d,%d）", r1r, r1g, r1b, r2r, r2g, r2b)
	}

	// ③ 状态 pill：文字两侧的底色与面板底色不同（有胶囊底），且位于同一行。
	a.activeTab().setRespSection(0)
	tt.Frame()
	img = tt.Image()
	if pill, ok := respBoxIn(tt, "200 OK", left); ok {
		inR, inG, inB := respPixel(img, pill.X-4, pill.Y+pill.H/2)
		outR, outG, outB := respPixel(img, pill.X-22, pill.Y+pill.H/2)
		if respColorDiff(inR, inG, inB, outR, outG, outB) < 4 {
			add("[状态行] pill 内外的底色相同（%d,%d,%d vs %d,%d,%d），胶囊底色缺失",
				inR, inG, inB, outR, outG, outB)
		}
	} else {
		add("[状态行] 找不到 200 OK 文本")
	}
	return diffs
}

// TestResponseVisual 校验响应区的视觉契约。
func TestResponseVisual(t *testing.T) {
	report := os.Getenv("RESP_VISUAL_REPORT") != ""
	enforce := os.Getenv("RESP_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("响应区视觉测试默认跳过；RESP_VISUAL_REPORT=1 查看差距，RESP_VISUAL_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		for _, dark := range []bool{false, true} {
			a, tt := respTestAppDark(t, 0, size.w, size.h, dark)
			mode := "light"
			if dark {
				mode = "dark"
			}
			for _, d := range collectRespVisualDiffs(t, tt, tt.Image(), a) {
				diffs = append(diffs, fmt.Sprintf("[%s/%s] %s", size.name, mode, d))
			}
		}
	}
	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n响应区视觉差距，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
