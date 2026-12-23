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

// 视觉契约：把「分组标题底色 / 录入控件白底 / 输入与勾选换行」这三类
// 几何测试抓不到、只能靠肉眼看图的差异，变成可执行的像素 + 布局断言。
//
// 为什么需要这一层：前几轮语义(spec)与几何(geometry)门禁全绿，但截图明显不对——
// 分组底色被实现成「无底色」、输入框是 MyGo 默认灰底 t.Surface(#f4f4f5)、
// 「分栏与窗口」把输入框与 3 个勾选并排成「1 输入框对 2 勾选」。
// AccessInfo 无颜色字段，颜色只能靠 tt.Image() 像素采样；
// Image 尺寸等于窗口 DIP，与 Access() 的 Bounds 同坐标系（探针已实测确认）。
//
// 三模式与前两层一致：
//   SETTINGS_VISUAL_REPORT=1   只打印差距不失败
//   SETTINGS_VISUAL_ENFORCE=1  任一差距即失败（CI 门禁）
//   默认跳过，不阻塞实现落地前的日常 go test
//
// 注意：本测试只在浅色主题下采样（testApp 默认主题），底色目标 #eef2f8、
// 控件白底目标 #ffffff 均为浅色主题 token；深色主题由 golden 基线另行覆盖。

const (
	// 分组标题底色：规格 §3.2 定稿 #eef2f8，±14 吸收布局取整与色值微调。
	visGroupBGR, visGroupBGg, visGroupBGb = 0xee, 0xf2, 0xf8
	visGroupTol                           = 14
	// 标题区域接近底色的像素占比阈值。实测：模拟改后 0.73、当前无底色 0.01。
	visGroupRatioMin = 0.40

	// 录入控件白底：t.Background 浅色主题 = #ffffff，±6 可区分 MyGo 默认灰底 #f4f4f5。
	visWhiteTol      = 6
	visWhiteRatioMin = 0.50 // 控件内部白色像素占比阈值
	visSampleInset   = 4    // 采样区内缩，避开边框
	visSampleStep    = 2    // 采样步长
	visOverlapTol    = 2.0  // 垂直带重叠容差，吸收取整

	// 分段控件（Segmented）是「选择器」不是录入框：MyGo 原生选中态 =
	// 灰轨道 t.Surface(#f4f4f5) + 白色选中块 + 阴影。若整条被改成 t.Background(白)，
	// 选中块与轨道对比度归零 → 看不出选了哪个。实测原生轨道灰占比约 0.5、白底后 0.0。
	visSegTrackR, visSegTrackG, visSegTrackB = 0xf4, 0xf4, 0xf5
	visSegTrackTol                           = 8
	visSegTrackRatioMin                      = 0.15
)

// visColorAt 读取图像在 window DIP 坐标 (x,y) 的 RGB。
// Image 与 Access() 的 Bounds 同处 window DIP 坐标系（探针实测）。
func visColorAt(img *image.RGBA, x, y float32) (uint8, uint8, uint8) {
	b := img.Bounds()
	ix, iy := int(x), int(y)
	if ix < b.Min.X || ix >= b.Max.X || iy < b.Min.Y || iy >= b.Max.Y {
		return 0, 0, 0
	}
	r, g, bl, _ := img.At(ix, iy).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)
}

func visNearColor(r, g, b, tr, tg, tb, tol uint8) bool {
	return visAbsU(r, tr) <= tol && visAbsU(g, tg) <= tol && visAbsU(b, tb) <= tol
}

func visAbsU(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// visRegionColorRatio 统计 rect 外扩 pad 的区域内接近目标色的像素占比。
// 用于分组标题底色：标题 Row 有 padding，底色会溢出文字矩形一圈。
func visRegionColorRatio(img *image.RGBA, r ui.Rect, pad float32, tr, tg, tb, tol uint8) float64 {
	x0, y0 := int(r.X-pad), int(r.Y-pad)
	x1, y1 := int(r.X+r.W+pad), int(r.Y+r.H+pad)
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	hit, total := 0, 0
	for y := y0; y < y1; y += visSampleStep {
		for x := x0; x < x1; x += visSampleStep {
			rr, gg, bb := visColorAt(img, float32(x), float32(y))
			total++
			if visNearColor(rr, gg, bb, tr, tg, tb, tol) {
				hit++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

// visWhiteRatio 统计控件内部（内缩 visSampleInset）接近白色的像素占比。
// 用于录入控件：MyGo 默认灰底 t.Surface(#f4f4f5) 占比≈0，改白底后占比高。
func visWhiteRatio(img *image.RGBA, r ui.Rect) float64 {
	return visRegionColorRatio(img,
		ui.Rect{X: r.X + visSampleInset, Y: r.Y + visSampleInset,
			W: r.W - 2*visSampleInset, H: r.H - 2*visSampleInset},
		0, 0xff, 0xff, 0xff, visWhiteTol)
}

// visVerticalOverlap 判断两个垂直带是否重叠（DIP）。
func visVerticalOverlap(aY, aH, bY, bH float32) bool {
	return bY < aY+aH-visOverlapTol && bY+bH > aY+visOverlapTol
}

// collectSettingsVisualDiffs 在设置页已打开状态下收集视觉差距。
// 会逐个切换分区，函数返回时停留在最后的「关于」页（与几何测试一致）。
func collectSettingsVisualDiffs(tt *ui.Tester, w, h int) []string {
	var diffs []string
	add := func(format string, args ...any) {
		diffs = append(diffs, fmt.Sprintf(format, args...))
	}

	// 从「关于」切回「外观」，保证无论被谁调用都从同一状态开始。
	if err := tt.Click("设置分区：外观"); err != nil {
		add("[视觉] 无法回到外观分区: %v", err)
		return diffs
	}
	tt.Frame()
	img := tt.Image()
	if img == nil {
		add("[视觉] 无图像帧，无法采样")
		return diffs
	}

	// ① 分组标题底色：外观页 3 个分组标题（共用 settingsGroup helper）。
	// 区域 #eef2f8 占比 < 0.4 视为「无底色」——正是当前实现的症状。
	for _, group := range settingsGeometryGroups["外观"] {
		gr, ok := accessRect(tt, ui.RoleText, group)
		if !ok {
			add("[底色] 未找到分组标题 %q，无法校验底色", group)
			continue
		}
		if ratio := visRegionColorRatio(img, gr, 8, visGroupBGR, visGroupBGg, visGroupBGb, visGroupTol); ratio < visGroupRatioMin {
			add("[底色] 分组标题 %q 区域 #eef2f8 占比 %.2f < %.2f —— 仍是无底色的裸标题（规格 §3.2 要求浅灰蓝底条 + 蓝竖条）",
				group, ratio, visGroupRatioMin)
		}
	}

	// ② 录入控件白底：只查 Select「界面缩放」。
	// 用 (role, name) 定位真正的控件节点：每个控件有两个可访问节点——
	// RoleText(3) 标签（H≈18.7，采样会落在标签外的白底，假阳性）与控件本体
	// （Select=RolePopUpButton(18)、TextInput=RoleTextField(11)，H≈30.8）。
	// MyGo 默认 t.Surface(#f4f4f5) 灰底会让白色占比≈0，链 .Background(t.Background) 后 > 0.5。
	// 排除项：NumberInput 内部 TextField 强画 t.Surface（框架限制）、TextInput 加 Background 后
	// accessible 树会重排偶发找不到、Segmented 白底会抹掉选中态（见 ②b）——都不纳入门禁，
	// 避免写出"改对了仍然红"的死断言。
	for _, ctl := range []struct {
		name string
		role ui.AccessRole
	}{
		{"界面缩放", ui.RolePopUpButton},
	} {
		r, ok := accessRect(tt, ctl.role, ctl.name)
		if !ok {
			add("[白底] 未找到控件本体 %q（role=%v）", ctl.name, ctl.role)
			continue
		}
		if ratio := visWhiteRatio(img, r); ratio < visWhiteRatioMin {
			add("[白底] 控件 %q 内部白色占比 %.2f < %.2f —— 仍是默认灰底 t.Surface(#f4f4f5)，需链 .Background(t.Background)",
				ctl.name, ratio, visWhiteRatioMin)
		}
	}

	// ②b 分段控件选中态：Segmented 必须保留灰轨道 + 白选中块。
	// 血泪教训：给 Segmented 容器加 .Background(t.Background) 后，轨道与选中块都变纯白，
	// 用户完全看不出「中文/浅色」被选中（实测截图与像素均证实）。
	// 判据：控件内部应存在可辨比例的灰轨道像素（t.Surface #f4f4f5）。
	for _, name := range []string{"语言", "外观"} {
		r, ok := accessRect(tt, ui.RoleRadioGroup, name)
		if !ok {
			add("[选中态] 未找到分段控件 %q（role=RadioGroup）", name)
			continue
		}
		if ratio := visRegionColorRatio(img,
			ui.Rect{X: r.X + visSampleInset, Y: r.Y + visSampleInset,
				W: r.W - 2*visSampleInset, H: r.H - 2*visSampleInset},
			0, visSegTrackR, visSegTrackG, visSegTrackB, visSegTrackTol); ratio < visSegTrackRatioMin {
			add("[选中态] 分段控件 %q 灰轨道占比 %.2f < %.2f —— 整条被改成白底，选中块与轨道对比度归零，看不出选中项；Segmented 不要加 .Background(t.Background)",
				name, ratio, visSegTrackRatioMin)
		}
	}

	// ③ 输入与勾选换行：「分栏与窗口」的输入框不得与任一勾选框同一水平带。
	// 当前实现左右并排 → 1 输入框对 2 勾选。只判"垂直带不重叠"——这是换行的
	// 本质判据；不查输入框宽度（FillWidth 是否占满依赖外层 Grow，属实现细节，
	// 换成上下两块布局即可换行，不必强制占满整行）。
	var numberBox ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Value == "50" && !ai.Offscreen && ai.Bounds.H > 0 {
			numberBox = ai.Bounds
			break
		}
	}
	if numberBox.H <= 0 {
		add("[换行] 无数字框，无法校验与勾选的分行")
	} else {
		for _, name := range []string{"启动时窗口化", "关闭到托盘", "编辑器行号"} {
			cr, ok := accessRect(tt, ui.RoleCheckBox, name)
			if !ok {
				continue
			}
			if visVerticalOverlap(numberBox.Y, numberBox.H, cr.Y, cr.H) {
				add("[换行] 勾选框 %q 与输入框垂直重叠（输入 Y=%.1f..%.1f，勾选 Y=%.1f..%.1f）—— 应另起一行",
					name, numberBox.Y, numberBox.Y+numberBox.H, cr.Y, cr.Y+cr.H)
			}
		}
	}

	// ③b 数字框与下拉框分行：MyGo NumberInput 是 3 个独立带边框子控件，比 Select
	// 高 ~3 DIP 且调 Height/FontSize 都压不齐（规格 §3.6 实测）。把它与白底录入框
	// 放同一水平带会产生"矮一截"的视觉冲突，因此「响应读取上限」数字框不得与
	// 「Markdown 默认模式」下拉框同行；同行右侧只允许放灰色说明文字。
	var respNumber ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Value == "10" && !ai.Offscreen && ai.Bounds.H > 0 {
			respNumber = ai.Bounds
			break
		}
	}
	if mdSel, ok := accessRect(tt, ui.RolePopUpButton, "Markdown 默认模式"); ok && respNumber.H > 0 {
		if visVerticalOverlap(mdSel.Y, mdSel.H, respNumber.Y, respNumber.H) {
			add("[等高布局] 响应读取上限数字框与 Markdown 下拉框同一水平带（下拉 Y=%.1f..%.1f，数字框 Y=%.1f..%.1f）—— NumberInput 比下拉高约 3 DIP，须移到下一行且同行右侧只放说明文字（规格 §3.6 方案 A）",
				mdSel.Y, mdSel.Y+mdSel.H, respNumber.Y, respNumber.Y+respNumber.H)
		}
	}

	return diffs
}

// TestSettingsVisual 校验设置页的视觉契约（底色 / 白底 / 换行）。
func TestSettingsVisual(t *testing.T) {
	report := os.Getenv("SETTINGS_VISUAL_REPORT") != ""
	enforce := os.Getenv("SETTINGS_VISUAL_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("视觉测试默认跳过；用 SETTINGS_VISUAL_REPORT=1 查看差距，SETTINGS_VISUAL_ENFORCE=1 启用门禁")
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
		for _, d := range collectSettingsVisualDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n设置页视觉与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		t.Log("报告模式：只输出不失败。实现落地后用 SETTINGS_VISUAL_ENFORCE=1 启用 CI 门禁。")
		return
	}
	t.Error(b.String())
}
