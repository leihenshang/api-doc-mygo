package app

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 请求详情页 P0 语义契约：把「请求详情页-MyGo原生UI实现清单.md」§0 差异表变成断言。
// 三模式：REQ_SPEC_REPORT=1 / REQ_SPEC_ENFORCE=1 / 默认 skip。

// reqTestApp 打开 demo 集合的第一个请求，停在「参数」分段。
func reqTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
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
	if r == nil {
		t.Fatal("demo 集合里没有请求")
	}
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

// reqWantTabs 是设计稿要求的 10 个分段（顺序即渲染顺序）。
var reqWantTabs = []string{"参数", "请求体", "请求头部", "认证", "响应字段", "变量", "脚本", "断言", "文档", "设置"}

func reqIsWantTab(name string) bool {
	for _, w := range reqWantTabs {
		if name == w {
			return true
		}
	}
	return false
}

// reqSectionTabs 收集分段 tab 的名字。兼容两种实现：
//   - 现状：ui.Tabs → RoleTab，name 就是「参数」
//   - 目标：自绘 ButtonBase → RoleButton，name 前缀「请求分段：」
//
// 有前缀实现时只认前缀项：顶栏自己的「设置」按钮也叫「设置」，按名字匹配会把
// 它算作第 10 个分段（旧实现只有 9 个 tab，正是靠这次误命中才凑到 10）。
func reqSectionTabs(tt *ui.Tester) []string {
	var prefixed, plain []string
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if strings.HasPrefix(ai.Name, "请求分段：") &&
			(ai.Role == ui.RoleButton || ai.Role == ui.RoleTab) {
			prefixed = append(prefixed, strings.TrimPrefix(ai.Name, "请求分段："))
			continue
		}
		switch ai.Role {
		case ui.RoleTab:
			if reqIsWantTab(ai.Name) {
				plain = append(plain, ai.Name)
			}
		case ui.RoleButton:
			if reqIsWantTab(ai.Name) {
				plain = append(plain, ai.Name)
			}
		}
	}
	if len(prefixed) > 0 {
		return prefixed
	}
	return plain
}

// reqHasButton 找任意可点元素（RoleButton / PopUpButton / MenuButton 等）。
// 注意不要只查 RoleButton：MyGo 的「更多」是 role 30（弹出按钮），不是 RoleButton。
func reqHasButton(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Role == ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return true
		}
	}
	return false
}

func reqHasText(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return true
		}
	}
	return false
}

// reqRespPanelX 返回右侧响应面板标题「响应」的 X（用于判断某个控件是否在响应面板里）。
func reqRespPanelX(tt *ui.Tester) (float32, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleText {
			continue
		}
		if ai.Name == "响应" {
			return ai.Bounds.X, true
		}
	}
	return 0, false
}

// reqSwitchSection 点分段 tab 切到指定名字。
//
// 先找带「请求分段：」前缀的 tab，再退回裸名：顶栏自己的「设置」按钮也叫
// 「设置」，裸名会点到它并弹出设置窗，后面的断言就全在弹窗下面跑了。
func reqSwitchSection(t *testing.T, tt *ui.Tester, name string) bool {
	t.Helper()
	for _, want := range []string{"请求分段：" + name, name} {
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.H <= 0 {
				continue
			}
			if ai.Role != ui.RoleTab && ai.Role != ui.RoleButton {
				continue
			}
			if ai.Name != want {
				continue
			}
			if err := tt.Click(ai.Name); err != nil {
				return false
			}
			tt.Frame()
			return true
		}
	}
	return false
}

func collectReqSpecDiffs(t *testing.T, tt *ui.Tester) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 分段：设计稿 10 个（原 9 个 + 设置）
	tabs := reqSectionTabs(tt)
	if len(tabs) != len(reqWantTabs) {
		add("[分段] 分段数 %d，应为 %d（缺少「设置」——原弹窗已改为内联分段）；实际=%v", len(tabs), len(reqWantTabs), tabs)
	}

	// ①b 标题区：名称与概要同行、紧凑排布（间距约为名称宽度的 10%）；路径（.yml）不再展示
	var nameBox, sumBox ui.Rect
	var nameOk, sumOk bool
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != ui.RoleTextField {
			continue
		}
		switch ai.Name {
		case "请求名称":
			nameBox, nameOk = ai.Bounds, true
		case "请求概述":
			sumBox, sumOk = ai.Bounds, true
		}
	}
	switch {
	case !nameOk:
		add("[标题区] 找不到「请求名称」输入框")
	case !sumOk:
		add("[标题区] 找不到「请求概述」输入框")
	default:
		if d := sumBox.Y - nameBox.Y; d > 0.7 || d < -0.7 {
			add("[标题区] 名称与概要不同行（Y 差 %.1f）—— 名称与概要应并排在同一行", d)
		}
		if sumBox.X <= nameBox.X {
			add("[标题区] 概述不在名称右侧（名称 X=%.1f，概述 X=%.1f）", nameBox.X, sumBox.X)
		}
		// 概述紧跟标题：间距应约为名称宽度的 10%（6~24 DIP 之间）。
		gap := sumBox.X - (nameBox.X + nameBox.W)
		if gap < 4 || gap > 26 {
			add("[标题区] 名称与概述间距 %.1f，应约为名称宽度的 10%%（6~24）—— 两者应紧凑排布", gap)
		}
	}
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Role != ui.RoleText {
			continue
		}
		if strings.HasSuffix(strings.TrimSpace(ai.Name), ".yml") {
			add("[标题区] 仍在展示文件路径 %q —— 已改为挂到名称的 Tooltip", ai.Name)
			break
		}
	}

	// ② URL 行：保存为图标按钮、另存为挪走、⋯ 菜单带编辑记录（6 项）
	if !reqHasButton(tt, "保存") {
		add("[URL 行] 缺少「保存」入口")
	}
	if reqHasButton(tt, "另存为") {
		add("[URL 行] 仍有「另存为」按钮 —— 设计稿 URL 行只保留 保存 + ⋯ + 发送")
	}

	// ③ ⋯ 菜单（点开才能看到项）
	//
	// 菜单项是平台菜单（platform.Menu），不在 a11y 树里，读不到 RoleText：
	// 要用 Tester.Menu() 取当前菜单的标签。也不能靠点某一项来关菜单 ——
	// 菜单是模态的，留着它后面的点击会被它吞掉。
	moreFound := false
	for _, nm := range []string{"请求更多", "更多操作", "更多"} {
		if reqHasButton(tt, nm) {
			if err := tt.Click(nm); err == nil {
				tt.Frame()
				moreFound = true
				break
			}
		}
	}
	if !moreFound {
		add("[⋯ 菜单] 未找到「更多」按钮，菜单无法校验")
	} else {
		items := menuLabels(tt)
		closeMenu(tt)
		tt.Frame()
		wantItems := []string{"编辑记录", "导入 CURL", "导出 CURL", "代码生成", "格式化 URL", "压力测试"}
		if len(items) != len(wantItems) {
			add("[⋯ 菜单] 共 %d 项，应为 %d 项（编辑记录、导入/导出 CURL、代码生成、格式化 URL、压力测试）；实际=%v",
				len(items), len(wantItems), items)
		} else {
			for i, it := range wantItems {
				if items[i] != it {
					add("[⋯ 菜单] 第 %d 项是「%s」，应为「%s」", i+1, items[i], it)
				}
			}
		}
		for _, gone := range []string{"请求设置", "撤销", "重做", "生成接口文档", "从 cURL 导入", "复制 cURL"} {
			for _, it := range items {
				if it == gone {
					add("[⋯ 菜单] 仍有「%s」—— 按清单 §2 应丢弃（请求设置已移入分段，撤销靠快捷键）", gone)
				}
			}
		}
	}

	// ④ 参数分段：批量编辑 + 「添加一行」（不是「+ 添加一行」）
	if !reqSwitchSection(t, tt, "参数") {
		add("[参数] 无法切到「参数」分段")
	} else {
		if !reqHasButton(tt, "批量编辑") {
			add("[参数] 缺少「批量编辑」")
		}
		if !reqHasButton(tt, "添加一行") {
			add("[参数] 缺少「添加一行」")
		}
		if reqHasButton(tt, "+ 添加一行") || reqHasButton(tt, "添加query") {
			add("[参数] 仍是「+ 添加一行」旧文案，应改为「添加一行」")
		}
	}

	// ⑤ 请求体：原文 / 字段表格 分段 + 生成数据表格（原来是文本域下方固定挂表格）
	if reqSwitchSection(t, tt, "请求体") {
		for _, it := range []string{"原文", "字段表格", "生成数据表格"} {
			if !reqHasText(tt, it) && !reqHasButton(tt, it) {
				add("[请求体] 缺少「%s」（设计稿用分段切换，不再上下堆叠）", it)
			}
		}
	}

	// ⑥ 响应字段：三个子视图 + 响应类型（且必须在分段内，不能留在右侧响应面板）
	if reqSwitchSection(t, tt, "响应字段") {
		for _, it := range []string{"响应数据", "响应头", "响应类型"} {
			if !reqHasText(tt, it) && !reqHasButton(tt, it) {
				add("[响应字段] 缺少「%s」", it)
			}
		}
		// contentType 的编辑入口只允许出现一次，且位于请求区（分段内）
		if panelX, ok := reqRespPanelX(tt); ok {
			var typeX float32
			found := false
			for _, ai := range tt.AccessAll() {
				if ai.Offscreen || ai.Bounds.H <= 0 {
					continue
				}
				if ai.Role == ui.RoleText {
					continue
				}
				if strings.Contains(ai.Name, "响应类型") {
					typeX, found = ai.Bounds.X, true
					break
				}
			}
			if found && typeX >= panelX {
				add("[响应字段] 「响应类型」控件仍在右侧响应面板（X=%.1f ≥ 面板 X=%.1f）—— "+
					"contentType 编辑应只留在分段内，响应面板只读显示内容类型 chip", typeX, panelX)
			}
		}
	}

	// ⑦ 设置分段：5 个字段
	if reqSwitchSection(t, tt, "设置") {
		for _, it := range []string{"超时", "跟随重定向", "最大重定向次数", "URL 编码", "证书校验"} {
			if !reqHasText(tt, it) {
				add("[设置] 缺少字段「%s」", it)
			}
		}
	}

	// ⑧ 文档：编辑 / 生成接口文档 / 下载
	if reqSwitchSection(t, tt, "文档") {
		for _, it := range []string{"编辑", "生成接口文档", "下载"} {
			if !reqHasButton(tt, it) {
				add("[文档] 缺少「%s」按钮", it)
			}
		}
	}

	return diffs
}

// TestReqSpec 校验请求详情页的语义契约。
func TestReqSpec(t *testing.T) {
	report := os.Getenv("REQ_SPEC_REPORT") != ""
	enforce := os.Getenv("REQ_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求页语义测试默认跳过；REQ_SPEC_REPORT=1 查看差距，REQ_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		t.Run(size.name, func(t *testing.T) {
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
			for _, d := range collectReqSpecDiffs(t, tt) {
				diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
			}
		})
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求详情页语义与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
