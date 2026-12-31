package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 请求详情页 P1 几何契约：表格行高、分段 tab 高度、URL 行按钮顺序、不溢出。
// 三模式：REQ_GEOM_REPORT=1 / REQ_GEOM_ENFORCE=1 / 默认 skip。

const (
	// MyGo 的 ButtonBase / TextInput 有内在最小高约 37.4 DIP，.Height(34) 压不住
	// （与 NumberInput 同一类限制，见 skill 规则 10）。所以分段高度容差给到 5：
	// 设计稿 34、自绘实现约 37.4 算达标；现状 ui.Tabs 的 41.8 仍会被抓出来。
	reqSectionH   float32 = 34
	reqSectionTol float32 = 5
	// 表头到首行的间距：设计稿 = 表头 30 + 间距 8 ≈ 38。用「≥ 下限」判断，
	// 因为绝对行高同样被输入框内在高度影响，区分度不足。
	reqHeaderGapMin float32 = 28
)

// reqVarRowField 取「参数」分段第 n 行的名称输入框。行高不能用输入框高度当代理：
// 设计稿里输入框 26、行 34，两者不等。要用相邻两行的 Y 差。
func reqVarRowField(tt *ui.Tester, n int) (ui.AccessInfo, bool) {
	want := fmt.Sprintf("名称 %d", n)
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleTextField {
			continue
		}
		// 现状 a11y 名是「query 名称 1」，目标是「参数 名称 1」
		if strings.HasSuffix(ai.Name, want) {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

// reqSectionRect 取某个分段 tab 的矩形。
func reqSectionRect(tt *ui.Tester, name string) (ui.Rect, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role != ui.RoleTab && ai.Role != ui.RoleButton {
			continue
		}
		if ai.Name == name || ai.Name == "请求分段："+name {
			return ai.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// reqClickableRect 按名字找任意可点元素（放宽 role，见 spec 测试注释）。
func reqClickableRect(tt *ui.Tester, want string) (ui.Rect, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role == ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return ai.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// reqTextRect 按名字找文本矩形（表头文字是 RoleText）。
func reqTextRect(tt *ui.Tester, name string) (ui.Rect, bool) {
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

func collectReqGeomDiffs(tt *ui.Tester, winW, winH int) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 表头到首行的间距：表头要做成一条 30 高的底带，因此这个间距必须够大。
	//    （不用绝对行高：输入框内在高度 37.4 压不住，绝对断言区分度不足。）
	hdText, okHd := reqTextRect(tt, "启用")
	r1, ok1 := reqVarRowField(tt, 1)
	if okHd && ok1 {
		if d := r1.Bounds.Y - hdText.Y; d < reqHeaderGapMin {
			add("[表格] 表头到首行间距 %.1f DIP < %.0f —— 表头应做成 30 DIP 底带（现状只是一行文字）",
				d, reqHeaderGapMin)
		}
	}

	// ② 分段 tab 高度：设计稿 34，现状 ui.Tabs 默认 41.8
	if r, ok := reqSectionRect(tt, "参数"); ok {
		if h := r.H; h < reqSectionH-reqSectionTol || h > reqSectionH+reqSectionTol {
			add("[分段] 分段 tab 高 %.1f DIP，应为 %.0f±%.0f", h, reqSectionH, reqSectionTol)
		}
	}

	// ③ 标题行：保存图标在 ⋯ 按钮左侧且对齐（历史时钟已移入 ⋯ 菜单）；URL 行：⋯ → 发送
	save, okSave := reqClickableRect(tt, "保存")
	more, okMore := reqClickableRect(tt, "请求更多")
	send, okSend := reqClickableRect(tt, "发送")
	if _, okHist := reqClickableRect(tt, "历史记录"); okHist {
		add("[标题行] 仍有历史记录时钟按钮 —— 它已收进 ⋯ 菜单")
	}
	switch {
	case !okSave:
		add("[标题行] 缺少 保存，无法校验位置")
	case !okMore:
		add("[URL 行] 缺少 更多，无法校验位置")
	default:
		// 保存留在标题行右端，⋯/发送在下一行：保存必须位于 ⋯ 上方。
		if save.Y >= more.Y {
			add("[标题行] 保存应在 ⋯ 按钮上方（标题行右端）：保存 Y=%.1f、更多 Y=%.1f", save.Y, more.Y)
		}
	}
	switch {
	case !okMore || !okSend:
		add("[URL 行] 缺少 更多/发送 之一，无法校验顺序")
	default:
		if more.X >= send.X {
			add("[URL 行] 顺序不对：更多 X=%.1f、发送 X=%.1f —— 应为 ⋯ → 发送", more.X, send.X)
		}
	}

	// ④ 表格应占满内容区（有外框时不缩进）：表头首列左缘贴近内容左边界
	//     用「启用」表头与内容区左边界比较，容差放宽（设计稿 padding 10）
	if hd, ok := reqTextRect(tt, "启用"); ok {
		if hd.X < 290 {
			add("[表格] 表头左缘 X=%.1f 落在侧栏内，异常", hd.X)
		}
	}

	// ⑤ 不溢出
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

// TestReqGeometry 校验请求详情页的几何契约。
func TestReqGeometry(t *testing.T) {
	report := os.Getenv("REQ_GEOM_REPORT") != ""
	enforce := os.Getenv("REQ_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求页几何测试默认跳过；REQ_GEOM_REPORT=1 查看差距，REQ_GEOM_ENFORCE=1 启用门禁")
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
		for _, d := range collectReqGeomDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求详情页几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
