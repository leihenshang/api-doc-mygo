package app

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The active underline covers the close button, the dirty dot sits after the
// name, and selecting the overview clears the tab underline.
func TestTabUnderlineAndDirtyMarkerGeometry(t *testing.T) {
	a := testApp()
	a.openOverview()
	a.openRequest(a.collections[0].Requests[0])
	tb := a.activeTab()
	tb.Dirty = true
	title := a.tabDisplayTitle(tb, a.active)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	body, ok := tt.Find("标签：" + title)
	if !ok {
		t.Fatalf("tab body missing: %q", tt.Texts())
	}
	closeRect, ok := tt.Find("关闭 " + title)
	if !ok {
		t.Fatal("close button missing")
	}
	underline, ok := tt.Find("选中标签下划线")
	if !ok {
		t.Fatal("active underline missing")
	}
	if underline.X > body.X+1 {
		t.Errorf("underline starts %.1f, tab starts %.1f", underline.X, body.X)
	}
	if right := underline.X + underline.W; right < closeRect.X+closeRect.W-1 {
		t.Errorf("underline ends at %.1f, close ends at %.1f", right, closeRect.X+closeRect.W)
	}

	dot, ok := tt.Find("未保存")
	if !ok {
		t.Fatal("dirty dot missing")
	}
	if dot.X < body.X+body.W*0.55 {
		t.Errorf("dirty dot at %.1f inside tab [%.1f, %.1f]; want it after the name",
			dot.X, body.X, body.X+body.W)
	}
	if dot.X > closeRect.X {
		t.Errorf("dirty dot at %.1f is not before the close button at %.1f", dot.X, closeRect.X)
	}

	// Rectangles centre on the line box; the glyphs inside them do not. Check
	// the ink itself so a dot/close that sits low against CJK text fails.
	img := tt.Image()
	titleY, titleN := inkCenterY(img, int(body.X)+30, int(body.Y), int(dot.X)-2, int(body.Y+body.H), grayInk)
	dotY, dotN := inkCenterY(img, int(dot.X), int(dot.Y), int(dot.X+dot.W)+1, int(dot.Y+dot.H)+1, blueInk)
	closeY, closeN := inkCenterY(img, int(closeRect.X), int(closeRect.Y), int(closeRect.X+closeRect.W), int(maxf(closeRect.Y+closeRect.H, body.Y+body.H)), grayInk)
	if titleN < 5 || dotN < 3 || closeN < 3 {
		t.Fatalf("ink samples title/dot/close = %d/%d/%d", titleN, dotN, closeN)
	}
	if math.Abs(titleY-dotY) > 1.2 || math.Abs(titleY-closeY) > 1.2 {
		t.Errorf("ink centres title/dot/close = %.1f/%.1f/%.1f", titleY, dotY, closeY)
	}

	if err := tt.Click("标签：概览"); err != nil {
		t.Fatalf("select overview: %v", err)
	}
	tt.Frame()
	if !a.overview {
		t.Fatal("overview click did not select the overview")
	}
	// The overview is a normal tab now: selecting it draws the same accent
	// underline on its own tab.
	if _, ok := tt.Find("选中标签下划线"); !ok {
		t.Error("selected overview tab has no accent underline")
	}
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func grayInk(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	r, g, b = r>>8, g>>8, b>>8
	return r < 185 && absDiff(r, g) < 14 && absDiff(g, b) < 14
}

func blueInk(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	r, g, b = r>>8, g>>8, b>>8
	return b > r+25 && b > g+15
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func inkCenterY(img image.Image, x0, y0, x1, y1 int, keep func(color.Color) bool) (float64, int) {
	sum, n := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if keep(img.At(x, y)) {
				sum += y
				n++
			}
		}
	}
	if n == 0 {
		return 0, 0
	}
	return float64(sum) / float64(n), n
}

// 请求编辑后标签上的未保存提示点要立刻出现，保存后消失，再次编辑又出现。
// 标签条只构建一次，靠 dirtySignal 重画提示点；任何直接写 tab.Dirty 的
// 编辑路径漏掉 setDirty，都会让提示点永远不亮。
func TestRequestEditShowsUnsavedDot(t *testing.T) {
	a, tt, c := editHistoryTestApp(t)
	a.openRequest(findRequest(c, "登录.yml"))
	tt.Frame()
	tb := a.activeTab()
	if tt.HasText("未保存") {
		t.Fatal("刚打开的请求不应显示未保存点")
	}

	clickInput(t, tt, "请求名称")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("改名")
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Fatalf("改请求名称后提示点没有出现：Dirty=%v texts=%q", tb.Dirty, tt.Texts())
	}

	if _, err := a.saveTab(tb); err != nil {
		t.Fatalf("保存：%v", err)
	}
	tt.Frame()
	if tb.Dirty || tt.HasText("未保存") {
		t.Fatalf("保存后提示点没有消失：Dirty=%v texts=%q", tb.Dirty, tt.Texts())
	}

	clickInput(t, tt, "请求地址")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("http://example.test/again")
	tt.Frame()
	if !tb.Dirty || !tt.HasText("未保存") {
		t.Fatalf("再次编辑后提示点没有重新出现：Dirty=%v texts=%q", tb.Dirty, tt.Texts())
	}
}
