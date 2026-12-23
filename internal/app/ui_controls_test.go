package app

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Control-height contract: every single-line input on a given screen has to sit
// on the same line as its neighbours.
//
// MyGo derives those heights three different ways (see ui_metrics.go):
//
//	TextInput  padding-driven, 34.1 by default
//	Select     Button frame + chevron, 39.6 by default
//	Button     Height() = content height, frame grows around it
//
// so a form row built from the raw widgets is visibly ragged. singleLineInput
// and Height(appControlHeight) flatten all three onto appControlFrame. This test
// fails when someone reintroduces a raw widget or a stray Height() literal.
//
// Three modes: CTRLUI_GEOM_REPORT=1 / CTRLUI_GEOM_ENFORCE=1 / default skip.

const (
	ctrlHeightTol float32 = 2.5
	// 文字墨迹中心相对外框中心的允许偏移。Height() 写法高度常常凑巧对
	// （28 + 边框 ≈ 30.8），但文字从 padding-top 起排、剩余空间全落在下方，
	// 实测偏 +4.2 DIP；对称 padding 的写法是 ±1.3。
	ctrlInkTol float32 = 2.5
)

type ctrlBox struct {
	name string
	role ui.AccessRole
	y, h float32
}

// ctrlRowCtrls collects one-line entry controls inside a vertical band, skipping
// the deliberately compact rows (request table cells, the summary field).
func ctrlRowCtrls(tt *ui.Tester, lo, hi float32, sc ctrlScene) []ctrlBox {
	var out []ctrlBox
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Bounds.Y < lo || ai.Bounds.Y > hi {
			continue
		}
		if sc.skipped(ai.Name) {
			continue
		}
		switch ai.Role {
		case ui.RoleTextField, ui.RolePopUpButton:
			out = append(out, ctrlBox{ai.Name, ai.Role, ai.Bounds.Y, ai.Bounds.H})
		case ui.RoleButton:
			if sc.withButtons {
				out = append(out, ctrlBox{ai.Name, ai.Role, ai.Bounds.Y, ai.Bounds.H})
			}
		}
	}
	return out
}

// ctrlInkOffset returns how far the glyphs inside a field sit from the frame
// centre (positive = sitting low). Guards the failure mode where Height() gives
// the right frame but piles all the leftover space under the text.
func ctrlInkOffset(img *image.RGBA, r ui.Rect) (float32, bool) {
	top, bot := -1, -1
	for y := int(r.Y) + 3; y < int(r.Y+r.H)-2; y++ {
		dark := 0
		for x := int(r.X) + 4; x < int(r.X+r.W)-4; x++ {
			cr, cg, cb := visColorAt(img, float32(x), float32(y))
			if int(cr)+int(cg)+int(cb) < 480 {
				dark++
			}
		}
		if dark >= 2 {
			if top < 0 {
				top = y
			}
			bot = y
		}
	}
	if top < 0 {
		return 0, false // 空输入框，没有墨迹可比
	}
	return float32(top+bot)/2 - (r.Y + r.H/2), true
}

// ctrlScene is one screen plus the vertical band that holds its form row.
type ctrlScene struct {
	name  string
	build func() *app
	// 扫描带以锚点控件的 Y 计算，不写死绝对坐标：标题行高度一变（比如请求名
	// 和概要拆成两行），写死的 150..215 就会把控件排除在外，产生假红。
	anchor string
	above  float32
	below  float32
	bandOf string // 说明用：这一段是什么区域
	// skip 列出本场景里不适用的控件：高亮 URL 编辑器由 editor 自己排版，
	// 它的 a11y 矩形是内部文本区（21 DIP），不能拿统一控件高度要求它。
	skip []string
	// withButtons 把 Button 也纳入比较：URL 行里保存/发送和输入框挨着排，
	// 高度必须一致；别的场景按钮是段落级操作，不参与行高。
	withButtons bool
	// withTabs 额外检查分段标签。请求页与响应面板曾用两套控件画出同一种
	// 下划线标签（37.4 与 41.8），统一后要防止哪一边又漂回去。
	withTabs bool
}

// band 以锚点控件的 Y 为基准解算扫描带。
func (sc ctrlScene) band(tt *ui.Tester) (lo, hi float32, ok bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Name == sc.anchor {
			return ai.Bounds.Y - sc.above, ai.Bounds.Y + sc.below, true
		}
	}
	return 0, 0, false
}

func (sc ctrlScene) skipped(name string) bool {
	for _, s := range sc.skip {
		if s == name {
			return true
		}
	}
	return false
}

func ctrlScenes() []ctrlScene {
	return []ctrlScene{
		{
			name: "设置·本地", bandOf: "自动保存间隔 / 集合排序模式 / Mock 地址",
			build: func() *app {
				a := testApp()
				a.settingsOpen.Set(true)
				return a
			},
			anchor: "默认集合根", above: 60, below: 200,
		},
		{
			name: "请求·URL 行", bandOf: "方法下拉 + 地址输入 + 保存 + 发送",
			build: func() *app {
				a := testApp()
				if r := ctrlFirstRequest(a); r != nil {
					a.openRequest(r)
				}
				return a
			},
			anchor: "请求方法", above: 20, below: 60,
			skip:        []string{"请求地址"},
			withButtons: true,
		},
		{
			name: "请求·认证", bandOf: "认证方式下拉 + 令牌输入",
			build: func() *app {
				a := testApp()
				r := ctrlFirstRequest(a)
				if r == nil {
					return a
				}
				r.AuthType = "bearer"
				a.openRequest(r)
				if tb := a.activeTab(); tb != nil {
					tb.setSection(3)
				}
				return a
			},
			anchor: "认证方式", above: 10, below: 100,
		},
		{
			name: "弹窗·另存为", bandOf: "取消 + 确认并排的 footer",
			build: func() *app {
				a := testApp()
				a.saveAsOpen.Set(true)
				return a
			},
			anchor: "确认另存为", above: 8, below: 8, withButtons: true,
		},
		{
			name: "弹窗·新建分组", bandOf: "取消 + 确认并排的 footer",
			build: func() *app {
				a := testApp()
				a.newFolderOpen.Set(true)
				return a
			},
			anchor: "确认新建分组", above: 8, below: 8, withButtons: true,
		},
		{
			name: "弹窗·分享", bandOf: "取消 + 打开并排的 footer",
			build: func() *app {
				a := testApp()
				a.shareOpen.Set(true)
				return a
			},
			anchor: "打开分享", above: 8, below: 8, withButtons: true,
		},
		{
			name: "响应·工具栏与分段", bandOf: "复制/查找/格式化 + 正文/响应头/断言",
			build: func() *app {
				a := testApp()
				r := ctrlFirstRequest(a)
				if r == nil {
					return a
				}
				r.URL = "http://127.0.0.1:1/users?page=1"
				a.openRequest(r)
				if tb := a.activeTab(); tb != nil {
					tb.Res = &result{
						Status: 200, StatusText: "OK",
						Duration: 12 * time.Millisecond, Size: 128,
						Body: `{"code":0,"data":{"total":3}}`,
					}
				}
				return a
			},
			anchor: "复制响应正文", above: 4, below: 90,
			skip:        []string{"请求地址", "请求名称", "请求概述"},
			withButtons: true, withTabs: true,
		},
	}
}

func ctrlFirstRequest(a *app) *Request {
	for _, f := range a.collections[0].Folders {
		if len(f.Requests) > 0 {
			return f.Requests[0]
		}
	}
	if len(a.collections[0].Requests) > 0 {
		return a.collections[0].Requests[0]
	}
	return nil
}

func collectCtrlHeightDiffs(tt *ui.Tester, sc ctrlScene) []string {
	var diffs []string
	add := func(format string, args ...any) {
		diffs = append(diffs, fmt.Sprintf("%s: %s", sc.name, fmt.Sprintf(format, args...)))
	}

	lo, hi, ok := sc.band(tt)
	if !ok {
		add("[%s] 找不到锚点 %q，无法定位这一段", sc.bandOf, sc.anchor)
		return diffs
	}
	ctrls := ctrlRowCtrls(tt, lo, hi, sc)
	if len(ctrls) < 2 {
		add("[%s] 区域 Y=%.0f..%.0f 只找到 %d 个单行控件，无法比较高度", sc.bandOf, lo, hi, len(ctrls))
		return diffs
	}
	// 高度必须落在 appControlFrame 附近
	for _, c := range ctrls {
		if d := c.h - appControlFrame; d > ctrlHeightTol || d < -ctrlHeightTol {
			add("[%s] %q 高 %.1f DIP，应约 %.1f±%.1f —— 该类控件没走 singleLineInput / Height(appControlHeight)",
				sc.bandOf, c.name, c.h, appControlFrame, ctrlHeightTol)
		}
	}
	// 文字要真的居中：只查 TextField（Select 的字形由框架自己排）
	img := tt.Image()
	if img != nil {
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleTextField {
				continue
			}
			if ai.Bounds.Y < lo || ai.Bounds.Y > hi || sc.skipped(ai.Name) {
				continue
			}
			if off, ok := ctrlInkOffset(img, ai.Bounds); ok {
				if off > ctrlInkTol || off < -ctrlInkTol {
					add("[%s] %q 的文字没垂直居中（墨迹中心偏移 %+.1f DIP，上限 ±%.1f）—— "+
						"多是用 Height() 硬压高度、没配对称 padding",
						sc.bandOf, ai.Name, off, ctrlInkTol)
				}
			}
		}
	}

	// 分段标签：高度必须落在 appTabHeight 附近，且同一行顶边齐平
	if sc.withTabs {
		var tabs []ctrlBox
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleTab {
				continue
			}
			if ai.Bounds.Y < lo || ai.Bounds.Y > hi {
				continue
			}
			tabs = append(tabs, ctrlBox{ai.Name, ai.Role, ai.Bounds.Y, ai.Bounds.H})
		}
		if len(tabs) == 0 {
			add("[%s] Y=%.0f..%.0f 内没有分段标签（工具行换行时标签会整体下移）", sc.bandOf, lo, hi)
		}
		for _, c := range tabs {
			if d := c.h - appTabFrame; d > ctrlHeightTol || d < -ctrlHeightTol {
				add("[%s] 分段 %q 高 %.1f DIP，应约 %.1f±%.1f —— 又用回了 ui.Tabs 或别的控件",
					sc.bandOf, c.name, c.h, appTabFrame, ctrlHeightTol)
			}
		}
		for i := 1; i < len(tabs); i++ {
			if d := tabs[i].y - tabs[0].y; d > 0.7 || d < -0.7 {
				add("[%s] 分段 %q 与 %q 顶边不齐（%.1f vs %.1f）", sc.bandOf, tabs[i].name, tabs[0].name, tabs[i].y, tabs[0].y)
				break
			}
		}
	}

	// 同一行内基线必须齐平。注意一行里可能只有一两个控件、不同表单行 Y 本来就不同，
	// 所以先按 Y 聚类，只比较"确实挨在一起"（Y 差 ≤ 容差）的那组。
	sort.Slice(ctrls, func(i, j int) bool { return ctrls[i].y < ctrls[j].y })
	start := 0
	for i := 1; i <= len(ctrls); i++ {
		if i < len(ctrls) && ctrls[i].y-ctrls[start].y <= ctrlHeightTol {
			continue
		}
		if i-start > 1 {
			lo, hi := ctrls[start].y, ctrls[start].y
			var detail []string
			for _, c := range ctrls[start:i] {
				if c.y < lo {
					lo = c.y
				}
				if c.y > hi {
					hi = c.y
				}
				detail = append(detail, fmt.Sprintf("%s@%.1f", c.name, c.y))
			}
			if hi-lo > 0.7 {
				add("[%s] 同一行控件顶边不齐（%.1f..%.1f）：%s", sc.bandOf, lo, hi, strings.Join(detail, ", "))
			}
		}
		start = i
	}
	return diffs
}

// TestControlHeights 校验单行录入控件的高度一致性。
func TestControlHeights(t *testing.T) {
	report := os.Getenv("CTRLUI_GEOM_REPORT") != ""
	enforce := os.Getenv("CTRLUI_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("控件高度一致性测试默认跳过；CTRLUI_GEOM_REPORT=1 查看差距，CTRLUI_GEOM_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, sc := range ctrlScenes() {
		for _, size := range []struct {
			name string
			w, h int
		}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
			a := sc.build()
			// 设置页要切到「本地」分区，那里输入框最密
			if sc.name == "设置·本地" {
				tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
				tt.Frame()
				if err := tt.Click("设置分区：本地"); err == nil {
					tt.Frame()
				}
				for _, d := range collectCtrlHeightDiffs(tt, sc) {
					diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
				}
				continue
			}
			tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
			tt.Frame()
			for _, d := range collectCtrlHeightDiffs(tt, sc) {
				diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
			}
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n单行控件高度与统一规格不一致，共 %d 项（目标 %.1f DIP）：\n", len(diffs), appControlFrame))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	b.WriteString("  多为直接用了 ui.TextInput / ui.Select 或写了 Height(30) 之类的字面量；\n")
	b.WriteString("  单行输入框请用 singleLineInput(c, &v)，下拉与按钮请用 Height(appControlHeight)。\n")
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}

// TestTabStripAlignment covers the window's tab strip: its tabs asked for the
// strip height (38) and drew 41.8, so they spilled past the row they sit in and
// the active one started 1.1 DIP above its neighbours. Both now use appTabFrame.
func TestTabStripAlignment(t *testing.T) {
	report := os.Getenv("CTRLUI_GEOM_REPORT") != ""
	enforce := os.Getenv("CTRLUI_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("标签条对齐测试默认跳过；CTRLUI_GEOM_REPORT=1 查看，CTRLUI_GEOM_ENFORCE=1 启用门禁")
	}

	cases := []struct {
		name  string
		build func() *app
	}{
		{"概览", func() *app { return testApp() }},
		{"请求", func() *app {
			a := testApp()
			if r := ctrlFirstRequest(a); r != nil {
				a.openRequest(r)
			}
			return a
		}},
	}
	var diffs []string
	for _, c := range cases {
		tt := ui.NewTester(c.build().view, 1440, 900)
		tt.Frame()
		var tabs []ctrlBox
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 {
				continue
			}
			// The strip's tabs are ButtonBase without an explicit Role, so they
			// reach us as buttons; the name prefix is what marks them.
			if !strings.HasPrefix(ai.Name, "标签：") {
				continue
			}
			tabs = append(tabs, ctrlBox{ai.Name, ai.Role, ai.Bounds.Y, ai.Bounds.H})
		}
		// 概览页只有一个标签，请求页有两个：有一两个就能比高度与基线。
		if len(tabs) == 0 {
			diffs = append(diffs, fmt.Sprintf("[%s] 标签条上一个标签都没找到", c.name))
			continue
		}
		for _, tb := range tabs {
			if d := tb.h - appTabFrame; d > ctrlHeightTol || d < -ctrlHeightTol {
				diffs = append(diffs, fmt.Sprintf("[%s] %q 高 %.1f DIP，应约 %.1f —— 标签条又用了 38 之类的请求值",
					c.name, tb.name, tb.h, appTabFrame))
			}
			if d := tb.y - tabs[0].y; d > 0.7 || d < -0.7 {
				diffs = append(diffs, fmt.Sprintf("[%s] %q 与 %q 顶边不齐（%.1f vs %.1f）—— 选中态的下划线不该画在外层行上",
					c.name, tb.name, tabs[0].name, tb.y, tabs[0].y))
			}
		}
	}
	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n标签条对齐不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
