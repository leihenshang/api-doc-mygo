package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 几何契约：把设计稿里"看得见但说不出"的视觉规则变成可执行断言。
// 与 dialogs_settings_spec_test.go（字段语义）互补：
//   - spec 测试保证"该有的字段有、不该有的没有"
//   - 本文件保证"字段摆得对"：导航对齐、标题层级、两列网格、一屏可见、控件类型
//
// 所有阈值都是「相对关系」而非绝对像素：MyGo 用 DIP，字号/间距随缩放变化，
// 绝对 px 断言会在不同 scale 机器上误报。相对断言抓的是"结构塌了"，不是
// "差了 1px"。
//
// 三种模式与 spec 测试一致：
//   SETTINGS_GEOMETRY_REPORT=1  只打印差距不失败
//   SETTINGS_GEOMETRY_ENFORCE=1 任一差距即失败（CI 门禁）
//   默认跳过，不阻塞实现落地前的日常 go test

// settingsGeometryGroups 是设计稿每个分区的分组标题（逐字取自 settings-page.html）。
// 组标题必须是 RoleText 且视觉高度大于普通字段标签——这是定稿版
// "无底色 + 14px 放大字 + 蓝竖条"的核心特征。
var settingsGeometryGroups = map[string][]string{
	"外观": {"显示", "分栏与窗口", "文档与响应"},
	"网络": {"连接", "mTLS 与请求行为"},
	"本地": {"保存与集合", "Mock 服务"},
	"同步": {"仓库与集合", "绑定状态"},
	"MCP": {"服务", "令牌与访问"},
	"关于": {"api-doc-mygo v0.1.0", "信息"},
}

const (
	// 顶栏标题 18 DIP / 字段标签 11 DIP ≈ 1.6；1.35 是在当前 16/12 (≈1.33)
	// 与落地后之间取的线，确保"没放大"必被抓到。
	settingsTitleRatioMin = 1.35
	// 分组标题 14 DIP / 字段 11 DIP ≈ 1.27；当前同为 12 DIP (1.0) 会失败。
	settingsGroupRatioMin = 1.05
	// 两列网格左右列间距：内容区约 600 DIP，两列各半，间距远大于 60。
	settingsTwoColMinGap float32 = 60
	// 导航占窗口左侧，不超过 40%；底栏按钮在右侧 60% 之后。
	settingsNavRegionRatio    = 0.40
	settingsFooterRegionRatio = 0.60
	// 几何量化容差（DIP）：吸收布局引擎取整，不掩盖真实错位。
	settingsGeomEps float32 = 1.0
)

// accessRect 返回元素的可见矩形；隐藏、零尺寸、离屏元素视为不存在。
func accessRect(tt *ui.Tester, role ui.Role, name string) (ui.Rect, bool) {
	ai, ok := tt.AccessByRole(role, name)
	if !ok || ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
		return ui.Rect{}, false
	}
	return ai.Bounds, true
}

// insideWindow 判断矩形是否完整落在窗口内（半像素容差吸收取整）。
func insideWindow(r ui.Rect, w, h int) bool {
	return r.X >= -settingsGeomEps && r.Y >= -settingsGeomEps &&
		r.X+r.W <= float32(w)+settingsGeomEps && r.Y+r.H <= float32(h)+settingsGeomEps
}

func absF(a float32) float32 {
	if a < 0 {
		return -a
	}
	return a
}

// collectSettingsGeometryDiffs 在设置页已打开的状态下收集几何差距。
// 会逐个切换分区，函数返回时停留在最后的「关于」页（与 spec 测试行为一致）。
func collectSettingsGeometryDiffs(tt *ui.Tester, w, h int) []string {
	var diffs []string
	add := func(format string, args ...any) {
		diffs = append(diffs, fmt.Sprintf(format, args...))
	}

	// 从「关于」切回「外观」，保证本函数无论被谁调用都从同一状态开始。
	if err := tt.Click("设置分区：外观"); err != nil {
		add("[导航] 无法回到外观分区: %v", err)
		return diffs
	}
	tt.Frame()

	// ① 顶栏标题字号：用 RoleText「设置」的高度与字段标签比较。
	labelRect, okLabel := accessRect(tt, ui.RoleText, "语言")
	labelH := labelRect.H
	title, okTitle := accessRect(tt, ui.RoleText, "设置")
	if !okTitle {
		add("[顶栏] 未找到标题文本「设置」（应为 RoleText，18 DIP）")
	} else if okLabel && title.H < labelH*settingsTitleRatioMin {
		add("[顶栏] 标题高度 %.1f DIP 相对字段标签 %.1f DIP 偏小（设计稿 18px vs 11px，期望 ≥ %.1f）",
			title.H, labelH, labelH*settingsTitleRatioMin)
	}
	if okTitle && !insideWindow(title, w, h) {
		add("[顶栏] 标题越出窗口: %+v", title)
	}

	// ② 左侧导航：六项齐全、X 对齐、Y 等距、位于左侧区域、不越界。
	var navs []ui.Rect
	for _, section := range settingsSpecSections {
		r, ok := accessRect(tt, ui.RoleButton, "设置分区："+section)
		if !ok {
			add("[导航] 缺少按钮「设置分区：%s」", section)
			continue
		}
		navs = append(navs, r)
		if !insideWindow(r, w, h) {
			add("[导航] %s 越出窗口: %+v", section, r)
		}
		if r.X+r.W > float32(w)*settingsNavRegionRatio {
			add("[导航] %s 右边缘 %.1f 超过左侧 40%% 区域 %.1f", section, r.X+r.W, float32(w)*settingsNavRegionRatio)
		}
	}
	if len(navs) == len(settingsSpecSections) {
		baseX := navs[0].X
		for i, r := range navs {
			if absF(r.X-baseX) > settingsGeomEps {
				add("[导航] %s 的 X=%.1f 与首项 %.1f 未左对齐", settingsSpecSections[i], r.X, baseX)
			}
		}
		gaps := make([]float32, 0, len(navs)-1)
		for i := 1; i < len(navs); i++ {
			gaps = append(gaps, navs[i].Y-navs[i-1].Y)
		}
		lo, hi := gaps[0], gaps[0]
		for _, g := range gaps {
			if g < lo {
				lo = g
			}
			if g > hi {
				hi = g
			}
		}
		if hi-lo > settingsGeomEps*2 {
			add("[导航] 纵向间距不均匀: %.1f..%.1f DIP", lo, hi)
		}
	}

	// ③ 底栏：保存/完成靠右且在窗口内（无状态文字由 spec 的 forbidden 覆盖）。
	for _, name := range []string{"保存设置", "关闭设置"} {
		r, ok := accessRect(tt, ui.RoleButton, name)
		if !ok {
			add("[底栏] 未找到按钮 %q（RoleButton）", name)
			continue
		}
		if r.X < float32(w)*settingsFooterRegionRatio {
			add("[底栏] %q 未靠右: X=%.1f，期望 ≥ %.1f", name, r.X, float32(w)*settingsFooterRegionRatio)
		}
		if !insideWindow(r, w, h) {
			add("[底栏] %q 越出窗口: %+v", name, r)
		}
	}

	// ④ 逐分区：分组标题层级、两列网格、关键字段一屏可见、控件类型。
	for _, section := range settingsSpecSections {
		if err := tt.Click("设置分区：" + section); err != nil {
			add("[%s] 无法切换分区: %v", section, err)
			continue
		}
		tt.Frame()

		// 4a) 分组标题必须存在且比字段标签大（定稿视觉核心）。
		for _, group := range settingsGeometryGroups[section] {
			gr, ok := accessRect(tt, ui.RoleText, group)
			if !ok {
				add("[%s] 缺少分组标题 %q（RoleText、14 DIP、粗体）", section, group)
				continue
			}
			if okLabel && gr.H < labelH*settingsGroupRatioMin {
				add("[%s] 分组标题 %q 高度 %.1f DIP 未大于字段标签 %.1f DIP（设计稿 14px vs 11px）",
					section, group, gr.H, labelH)
			}
		}

		fields := settingsSpecFields[section]
		if len(fields) == 0 {
			continue
		}

		// 4b) 两列网格：把必现字段的 X 聚类，应出现至少两个相距 ≥60 DIP 的列。
		// 关于页是键值列表而非字段网格，跳过。
		if section != "关于" {
			var xs []float32
			for _, field := range fields {
				ai, ok := tt.Access(field)
				if !ok || ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
					continue // 缺失字段由 spec 测试报告，避免重复噪音
				}
				xs = append(xs, ai.Bounds.X)
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i] < xs[j] })
			cols := 0
			var prev float32
			for i, x := range xs {
				if i == 0 || x-prev >= settingsTwoColMinGap {
					cols++
				}
				prev = x
			}
			if cols < 2 {
				add("[%s] 字段未按两列网格排布：%d 个字段的 X 仅形成 %d 列（设计稿两列间距 ≥ %.0f DIP）",
					section, len(xs), cols, settingsTwoColMinGap)
			}
		}

		// 4c) 一屏可见：在常见桌面尺寸下，首末字段必须完整可见（等价于"无需滚动"）。
		// 800×520 是极限小窗，允许滚动，此处只查越界不查可见。
		if w >= 1100 {
			for _, field := range []string{fields[0], fields[len(fields)-1]} {
				ai, ok := tt.Access(field)
				if !ok {
					continue
				}
				if ai.Offscreen || !insideWindow(ai.Bounds, w, h) {
					add("[%s] 关键字段 %q 不可见或越出窗口: offscreen=%v %+v",
						section, field, ai.Offscreen, ai.Bounds)
				}
			}
		}

		// 4d) 控件类型契约：选中态导航是 Button、复选框/分段/下拉的 role 不能退化。
		if section == "外观" {
			for _, check := range []struct {
				role ui.Role
				name string
			}{
				{ui.RoleRadioGroup, "语言"},
				{ui.RoleCheckBox, "启动时窗口化"},
				{ui.RoleCheckBox, "关闭到托盘"},
				{ui.RoleCheckBox, "编辑器行号"},
				{ui.RolePopUpButton, "Markdown 默认模式"},
			} {
				if _, ok := accessRect(tt, check.role, check.name); !ok {
					add("[外观] 控件 %q 的 role 不是 %v（设计稿要求对应控件类型）", check.name, check.role)
				}
			}
		}
	}
	return diffs
}

// TestSettingsGeometry 校验设置页的几何契约。
func TestSettingsGeometry(t *testing.T) {
	report := os.Getenv("SETTINGS_GEOMETRY_REPORT") != ""
	enforce := os.Getenv("SETTINGS_GEOMETRY_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("几何测试默认跳过；用 SETTINGS_GEOMETRY_REPORT=1 查看差距，SETTINGS_GEOMETRY_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name  string
		w, h  int
	}{
		{name: "desktop", w: 1120, h: 760},
		{name: "wide", w: 1440, h: 900},
	} {
		a := testApp()
		tt := ui.NewTester(a.view, size.w, size.h)
		if err := tt.Click("设置"); err != nil {
			t.Fatalf("open settings at %s: %v", size.name, err)
		}
		tt.Frame()
		for _, d := range collectSettingsGeometryDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n设置页几何与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		t.Log("报告模式：只输出不失败。实现落地后用 SETTINGS_GEOMETRY_ENFORCE=1 启用 CI 门禁。")
		return
	}
	t.Error(b.String())
}

// TestSettingsGeometryCompact 在 800×520 极限小窗只查"元素不越界"，不要求一屏可见。
// 独立测试便于把"允许滚动"与"不允许滚动"两种语义分开，避免一条断言兼顾两者而失焦。
func TestSettingsGeometryCompact(t *testing.T) {
	report := os.Getenv("SETTINGS_GEOMETRY_REPORT") != ""
	enforce := os.Getenv("SETTINGS_GEOMETRY_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("小窗几何测试默认跳过")
	}

	const w, h = 800, 520
	a := testApp()
	tt := ui.NewTester(a.view, w, h)
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()

	var diffs []string
	for _, section := range settingsSpecSections {
		if err := tt.Click("设置分区：" + section); err != nil {
			diffs = append(diffs, fmt.Sprintf("[%s] 无法切换: %v", section, err))
			continue
		}
		tt.Frame()
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
				continue
			}
			if !insideWindow(ai.Bounds, w, h) {
				diffs = append(diffs, fmt.Sprintf("[%s] 元素 %q 越出窗口: %+v", section, ai.Name, ai.Bounds))
			}
		}
	}
	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n800x520 小窗几何问题，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}

// TestSettingsGeometryBilingual 切换到英文后检查导航结构不塌。
// 项目的 T() 由包变量 uiLang 驱动（不是 MyGo 的 locale），因此直接切换 uiLang。
func TestSettingsGeometryBilingual(t *testing.T) {
	report := os.Getenv("SETTINGS_GEOMETRY_REPORT") != ""
	enforce := os.Getenv("SETTINGS_GEOMETRY_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("双语几何测试默认跳过")
	}

	old := uiLang
	setUILang(langEN)
	defer setUILang(old)

	const w, h = 1120, 760
	a := testApp()
	a.settingsOpen = true // 英文下触发文案已变，不依赖 Click("设置") 找中文按钮
	tt := ui.NewTester(a.view, w, h)
	tt.Frame()

	// 英文文案由实现方补全，名称不可预测；只断言"左侧仍有 6 个对齐的按钮"。
	var navs []ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && !ai.Offscreen && ai.Bounds.W > 0 &&
			ai.Bounds.X+ai.Bounds.W <= float32(w)*settingsNavRegionRatio {
			navs = append(navs, ai.Bounds)
		}
	}
	var diffs []string
	if len(navs) != len(settingsSpecSections) {
		diffs = append(diffs, fmt.Sprintf("英文模式下左侧导航按钮 %d 个，期望 %d 个", len(navs), len(settingsSpecSections)))
	}
	if len(navs) > 1 {
		baseX := navs[0].X
		for i, r := range navs {
			if absF(r.X-baseX) > settingsGeomEps {
				diffs = append(diffs, fmt.Sprintf("英文模式导航第 %d 项 X=%.1f 未与首项 %.1f 对齐", i+1, r.X, baseX))
			}
		}
	}
	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n英文模式几何问题，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
