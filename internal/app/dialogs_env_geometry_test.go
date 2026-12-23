package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 环境管理 P1 几何契约：弹窗宽度、左栏宽度、表格行高、不溢出。
// 容器级尺寸用固定 DIP（设计稿定稿值），相对断言用容差。

const (
	// Modal.Width() 是外框，内容宽会多出约 28（内 padding）。这里用「内容宽」判断：
	// 两栏结构至少要 880 才放得下 196 左栏 + 变量表格 5 列。
	envContentMinW float32 = 880
	envRowH        float32 = 34 // 环境项 / 变量行高
	envRowHTol     float32 = 4
	// 左栏项宽区间：196 左栏减两侧 padding 约 176，留足容差避免锁死实现细节。
	envItemMinW float32 = 150
	envItemMaxW float32 = 210
)

// envListItem 找第一个名字以「环境：」开头的按钮（左栏环境项）。
func envListItem(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleButton && strings.HasPrefix(ai.Name, "环境：") {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

// envVarRowField 找第 1 个变量行的名称输入框。
func envVarRowField(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleTextField && ai.Name == "环境变量名 1" {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

func collectEnvGeomDiffs(tt *ui.Tester, winW, winH int) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// 用标题文本宽代理内容区宽度：标题是撑满内容区的单行 Text，
	// 比"面积最大的矩形"稳定（后者会随结构变化取到不同容器）。
	var contentW float32
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Role != ui.RoleText {
			continue
		}
		if ai.Name == "环境变量" || ai.Name == "环境与变量" {
			contentW = ai.Bounds.W
			break
		}
	}
	if contentW <= 0 {
		add("[容器] 未找到标题文本，无法测量内容区宽度")
		return diffs
	}

	// ① 内容宽：appModal 的 720（内容约 748）放不下左列表 + 变量表格
	if contentW < envContentMinW {
		add("[容器] 内容区宽 %.1f DIP < %.0f —— 两栏结构放不下（左栏 196 + 5 列变量表格），需为环境管理单独设宽（不要改共享的 appModal）", contentW, envContentMinW)
	}

	// ② 左栏：环境项位置与宽度
	item, hasItem := envListItem(tt)
	if !hasItem {
		add("[左栏] 未找到环境列表项（Label 应为「环境：<名称>」），无法校验左栏布局")
	} else {
		if w := item.Bounds.W; w < envItemMinW || w > envItemMaxW {
			add("[左栏] 环境项宽 %.1f DIP，应在 %.0f..%.0f（左栏 196 减两侧 padding 约 176）", w, envItemMinW, envItemMaxW)
		}
		if h := item.Bounds.H; h < envRowH-envRowHTol || h > envRowH+envRowHTol {
			add("[左栏] 环境项高 %.1f DIP，应为 %.0f±%.0f", h, envRowH, envRowHTol)
		}
		// 左栏必须明显窄于内容区，否则仍是单列纵向流
		if item.Bounds.W > contentW*0.45 {
			add("[左栏] 环境项宽 %.1f 超过内容区宽 %.1f 的 45%%，两栏比例失衡", item.Bounds.W, contentW)
		}
	}

	// ③ 变量表行高：设计稿 34，比输入框默认 37.4 紧
	if f, ok := envVarRowField(tt); ok {
		if h := f.Bounds.H; h < envRowH-envRowHTol || h > envRowH+envRowHTol {
			add("[表格] 变量行输入框高 %.1f DIP，应约 %.0f±%.0f（表格行高 34）", h, envRowH, envRowHTol)
		}
	}

	// ④ 不溢出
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

// TestEnvGeometry 校验环境管理弹窗的几何契约。
func TestEnvGeometry(t *testing.T) {
	report := os.Getenv("ENVUI_GEOM_REPORT") != ""
	enforce := os.Getenv("ENVUI_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("环境管理几何测试默认跳过；ENVUI_GEOM_REPORT=1 查看差距，ENVUI_GEOM_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := envUITestApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectEnvGeomDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n环境管理几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
