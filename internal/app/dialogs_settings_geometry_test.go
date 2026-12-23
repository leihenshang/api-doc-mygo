package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// 几何契约：把设计稿里"看得见但说不出"的视觉规则变成可执行断言。
// 与 dialogs_settings_spec_test.go（字段语义）互补：
//   - spec 测试保证"该有的字段有、不该有的没有"
//   - 本文件保证"字段摆得对"：导航对齐、标题层级、两列网格、一屏可见、控件类型
//
// 阈值分两层：**元素之间用相对关系**（比例/聚类/对齐），**容器用固定 DIP**
// （弹窗外壳、内容 padding、控件高度）。MyGo 用 DIP，元素随 zoom 等比变化，
// 相对断言不会误报；但 720 宽和 960 宽同样满足相对断言，观感却完全不同，
// 所以容器尺寸必须另用绝对值锁死。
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
	"关于": {"api-doc-mygo v0.1.2", "信息"},
}

const (
	// 顶栏标题按设计方要求缩到 13.5 DIP（原 18 的 75%），对字段标签 11 DIP ≈ 1.23。
	// 门槛取 1.15：仍能抓到"标题退化成与标签同字号"，又容得下这次有意的缩小。
	settingsTitleRatioMin = 1.15
	// 分组标题 14 DIP / 字段 11 DIP ≈ 1.27；当前同为 12 DIP (1.0) 会失败。
	settingsGroupRatioMin = 1.05
	// 两列网格左右列间距：内容区约 600 DIP，两列各半，间距远大于 60。
	settingsTwoColMinGap float32 = 60
	// 导航占窗口左侧，不超过 40%；底栏按钮在右侧 60% 之后。
	settingsNavRegionRatio    = 0.40
	settingsFooterRegionRatio = 0.60
	// 几何量化容差（DIP）：吸收布局引擎取整，不掩盖真实错位。
	settingsGeomEps float32 = 1.0

	// —— 容器级尺寸（必须锁定，不能只靠相对关系）——
	// 教训：弹窗 720 宽与 960 宽都满足下面所有「相对关系」断言，但观感完全不同
	// （实测 792 DIP 竖长条 vs 设计稿 960×760 横宽，语义/几何门禁却全绿）。
	// 口径用固定 DIP：tester 窗口尺寸与弹窗尺寸同处 DIP 坐标系，不受系统缩放影响；
	// 设计稿弹窗是固定 960×760 窗口而非百分比宽，不能随 tester 窗口等比放大。
	settingsDialogWidthDIP = 960.0
	settingsDialogWidthTol = 34.0 // ≈3%，吸收 Modal padding 与布局取整
	// 内容区 padding：设计稿 .content{padding:16px 20px}，用 DIP 区间吸收取整。
	settingsContentPaddingMin = 16.0
	settingsContentPaddingMax = 24.0
	// 内容区距弹窗左缘 = 导航 148 + 内容左 padding 20。
	settingsContentOffsetNav = 148.0 + 20.0
	settingsContentOffsetTol = 10.0
	// 设计稿弹窗 960×760，宽高比 ≈1.26；竖长条（<1.10）或过扁（>1.45）都不对。
	settingsDialogAspectMin = 1.10
	settingsDialogAspectMax = 1.45

	// NumberInput 的内部 TextInput 与 ± 按钮在 MyGo 里由默认 14 DIP 字号撑出
	// ~34 DIP 最小高，.Height(28) 压不住，视觉上比同排 Select/TextInput 高 20%。
	// 设计稿输入框文字 12 DIP（settings-page.html .inp/.sel/.step input）。
	// 容差 4 DIP 吸收取整与 zoom，默认字号下实测差 6.6 DIP 会测红。
	settingsInputHeightTol float32 = 4.0
)

// accessRect 返回元素的可见矩形；隐藏、零尺寸、离屏元素视为不存在。
func accessRect(tt *ui.Tester, role ui.AccessRole, name string) (ui.Rect, bool) {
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

// largestRect 返回所有可见元素中面积最大的矩形，即设置弹窗外壳。
// 不依赖 role 数字：MyGo v0.11.1 未导出 Modal 的 Role 常量，且"包含一切的最大
// 矩形"在弹窗加 padding 或改宽度后依然成立，比魔法数字稳。
func largestRect(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	var bestArea float32
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
			continue
		}
		if area := ai.Bounds.W * ai.Bounds.H; area > bestArea {
			best, bestArea = ai.Bounds, area
		}
	}
	return best, bestArea > 0
}

// enclosingRect 返回能完整包住 target 的最小矩形，用于定位内容滚动容器。
// 例：字段标签「语言」被 Scroll 包住，Scroll 又被 Modal 包住 → 取 Scroll。
func enclosingRect(tt *ui.Tester, target ui.Rect) (ui.Rect, bool) {
	var best ui.Rect
	var bestArea float32
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
			continue
		}
		b := ai.Bounds
		if b.X > target.X+settingsGeomEps || b.Y > target.Y+settingsGeomEps ||
			b.X+b.W < target.X+target.W-settingsGeomEps || b.Y+b.H < target.Y+target.H-settingsGeomEps {
			continue
		}
		// 排除 target 自身与同尺寸兄弟：容器必须四边都严格更大，
		// 否则字段标签自己会被当成"最小包含矩形"，padding 恒为 0（假阳性）。
		if b.W <= target.W+settingsGeomEps || b.H <= target.H+settingsGeomEps {
			continue
		}
		if area := b.W * b.H; bestArea == 0 || area < bestArea {
			best, bestArea = b, area
		}
	}
	return best, bestArea > 0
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

	// ⓪ 容器级尺寸（必须先于所有相对断言锁死）：弹窗外壳 + 内容区 padding。
	// 这是上一轮门禁最大的漏网之鱼——720 宽与 960 宽都满足下面所有相对关系，
	// 但一个是竖长条、一个是横宽窗口。先锁容器，再谈内部对齐才有意义。
	modal, okModal := largestRect(tt)
	if !okModal {
		add("[容器] 未找到弹窗外壳矩形")
	} else if w >= 1000 {
		wantW := float32(settingsDialogWidthDIP)
		tol := float32(settingsDialogWidthTol)
		if absF(modal.W-wantW) > tol {
			add("[容器] 弹窗宽 %.1f DIP，设计稿 960 DIP（窗口 %d 时期望 %.1f±%.1f）—— appModal 仍用 Width(720)",
				modal.W, w, wantW, tol)
		}
		if ar := modal.W / modal.H; ar < settingsDialogAspectMin || ar > settingsDialogAspectMax {
			add("[容器] 弹窗宽高比 %.2f（设计稿 960×760≈1.26，允许 %.2f–%.2f）—— 竖长条布局",
				ar, settingsDialogAspectMin, settingsDialogAspectMax)
		}
		if !insideWindow(modal, w, h) {
			add("[容器] 弹窗越出窗口: %+v", modal)
		}
	}
	if labelForPad, ok := accessRect(tt, ui.RoleText, "语言"); !ok {
		add("[容器] 未找到字段「语言」，无法校验内容区 padding")
	} else if content, ok := enclosingRect(tt, labelForPad); !ok {
		add("[容器] 未找到内容区容器（应完整包住字段「语言」，即 Scroll）")
	} else {
		if padL := labelForPad.X - content.X; padL < settingsContentPaddingMin || padL > settingsContentPaddingMax {
			add("[容器] 内容区左内边距 %.1f DIP（设计稿 20，允许 %.0f–%.0f）—— Scroll 缺 .Padding(16,20)",
				padL, settingsContentPaddingMin, settingsContentPaddingMax)
		}
		if pageTitle, ok := accessRect(tt, ui.RoleText, "外观"); ok {
			if padT := pageTitle.Y - content.Y; padT < settingsContentPaddingMin || padT > settingsContentPaddingMax {
				add("[容器] 内容区上内边距 %.1f DIP（设计稿 16，允许 %.0f–%.0f）—— Scroll 缺 .Padding(16,20)",
					padT, settingsContentPaddingMin, settingsContentPaddingMax)
			}
		}
		if okModal {
			want := float32(settingsContentOffsetNav)
			if off := content.X - modal.X; absF(off-want) > settingsContentOffsetTol {
				add("[容器] 内容区距弹窗左缘 %.1f DIP（设计稿 导航148+padding20=%.0f±%.0f）—— 导航宽或内容 padding 错",
					off, want, settingsContentOffsetTol)
			}
		}
	}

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
				ai, ok := tt.AccessNamed(field)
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
				ai, ok := tt.AccessNamed(field)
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
				role ui.AccessRole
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

			// 4e) 输入框高度：NumberInput 的内部输入框必须和同排 Select/TextInput 一样高。
			// 只查 RoleTextField + Value="50"——步进器的输入框没有 accessible name，
			// 用字段标签会命中包裹行而不是真正的输入控件。
			var numberBox ui.Rect
			for _, ai := range tt.AccessAll() {
				if ai.Role == ui.RoleTextField && ai.Value == "50" && !ai.Offscreen && ai.Bounds.H > 0 {
					numberBox = ai.Bounds
					break
				}
			}
			sel, okSel := accessRect(tt, ui.RolePopUpButton, "界面缩放")
			if numberBox.H <= 0 || !okSel {
				add("[外观] 无法比较数字框与下拉框高度（number=%.1f select=%.1f）", numberBox.H, sel.H)
			} else if absF(numberBox.H-sel.H) > settingsInputHeightTol {
				add("[外观] 数字输入框高 %.1f DIP，同排下拉框 %.1f DIP（差 %.1f > 允许 %.1f）—— NumberInput 默认 14 DIP 字号撑高了 ± 按钮，需 .FontSize(12)",
					numberBox.H, sel.H, absF(numberBox.H-sel.H), settingsInputHeightTol)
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
		name string
		w, h int
	}{
		{name: "desktop", w: 1120, h: 760},
		{name: "wide", w: 1440, h: 900},
	} {
		a := testApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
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
	tt := ui.NewTester(a.view, float32(w), float32(h))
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

// TestSettingsGeometrySmallScreen 覆盖 1280×720（1080P@150% / 4K@300% 的 window DIP）。
// 这是弹窗被窗口高度压缩的场景：设计稿 760 高放不下，MyGo 会把面板压到 ~670，
// 此时"一屏可见"不再成立，但按钮/导航不得越界、末尾字段必须能滚动到。
func TestSettingsGeometrySmallScreen(t *testing.T) {
	report := os.Getenv("SETTINGS_GEOMETRY_REPORT") != ""
	enforce := os.Getenv("SETTINGS_GEOMETRY_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("高缩放小屏几何测试默认跳过")
	}

	var diffs []string
	add := func(format string, args ...any) {
		diffs = append(diffs, fmt.Sprintf(format, args...))
	}
	for _, tc := range []struct {
		name string
		w, h int
		zoom float32
	}{
		{name: "1280x720-z110", w: 1280, h: 720, zoom: 1.1},
		{name: "1280x720-z125", w: 1280, h: 720, zoom: 1.25},
	} {
		a := testApp()
		a.zoom = tc.zoom
		tt := ui.NewTester(a.view, float32(tc.w), float32(tc.h))
		if err := tt.Click("设置"); err != nil {
			add("[%s] 无法打开设置: %v", tc.name, err)
			continue
		}
		tt.Frame()

		modal, ok := largestRect(tt)
		if !ok {
			add("[%s] 未找到弹窗外壳", tc.name)
			continue
		}
		if absF(modal.W-settingsDialogWidthDIP) > settingsDialogWidthTol {
			add("[%s] 弹窗宽 %.1f DIP，期望 %.0f±%.0f", tc.name, modal.W,
				float32(settingsDialogWidthDIP), float32(settingsDialogWidthTol))
		}
		if !insideWindow(modal, tc.w, tc.h) {
			add("[%s] 弹窗越出窗口: %+v", tc.name, modal)
		}
		// 压缩后高度可小于 760，但不能小到让底栏压住内容区。
		if modal.H < 560 {
			add("[%s] 弹窗高 %.1f DIP 过小（窗口 %dx%d）", tc.name, modal.H, tc.w, tc.h)
		}

		for _, name := range []string{"保存设置", "关闭设置"} {
			r, ok := accessRect(tt, ui.RoleButton, name)
			if !ok {
				add("[%s] 缺少底栏按钮 %q", tc.name, name)
				continue
			}
			if !insideWindow(r, tc.w, tc.h) || r.Y+r.H > modal.Y+modal.H+settingsGeomEps {
				add("[%s] 底栏按钮 %q 越出窗口/弹窗: %+v", tc.name, name, r)
			}
		}

		navs := 0
		for _, section := range settingsSpecSections {
			r, ok := accessRect(tt, ui.RoleButton, "设置分区："+section)
			if !ok {
				add("[%s] 缺少导航项 %q", tc.name, section)
				continue
			}
			navs++
			if !insideWindow(r, tc.w, tc.h) {
				add("[%s] 导航 %q 越出窗口: %+v", tc.name, section, r)
			}
		}
		if navs > 0 && navs != len(settingsSpecSections) {
			add("[%s] 导航项 %d 个，期望 %d 个", tc.name, navs, len(settingsSpecSections))
		}

		// 末尾字段在压缩后的小窗会被裁掉；必须能滚到，而不是永远不可达。
		const lastField = "PDF 导出字体（.ttf）"
		field, ok := tt.AccessNamed(lastField)
		if !ok || (field.Offscreen || field.Bounds.H <= 0) {
			// MyGo 的 Scroll 正值 dy 把内容往上滚；确认可达性而非初始可见性。
			tt.Scroll(ui.Point{X: modal.X + modal.W*0.6, Y: modal.Y + modal.H*0.5}, 0, 400)
			tt.Frame()
			field, ok = tt.AccessNamed(lastField)
		}
		if !ok || field.Offscreen || field.Bounds.H <= 0 || !insideWindow(field.Bounds, tc.w, tc.h) {
			add("[%s] 末尾字段 %q 滚动后仍不可见: ok=%v offscreen=%v %+v",
				tc.name, lastField, ok, field.Offscreen, field.Bounds)
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n1280×720 高缩放小屏几何问题，共 %d 项：\n", len(diffs)))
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

	old := i18n.Current()
	setUILang(langEN)
	defer setUILang(old)

	const w, h = 1120, 760
	a := testApp()
	a.settingsOpen.Set(true) // 英文下触发文案已变，不依赖 Click("设置") 找中文按钮
	tt := ui.NewTester(a.view, float32(w), float32(h))
	tt.Frame()

	// 英文文案由实现方补全，名称不可预测；只断言"左侧仍有 6 个对齐的按钮"。
	// 取与最左按钮同 X 的那一列：容器改成 960 DIP 后内容区左列比旧 720 宽弹窗
	// 更靠左，步进按钮也会落进窗口左侧 40%，只按区域筛会把它们算成导航。
	leftmost := float32(-1)
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && !ai.Offscreen && ai.Bounds.W > 0 &&
			(leftmost < 0 || ai.Bounds.X < leftmost) {
			leftmost = ai.Bounds.X
		}
	}
	var navs []ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && !ai.Offscreen && ai.Bounds.W > 0 &&
			absF(ai.Bounds.X-leftmost) <= settingsGeomEps {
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
