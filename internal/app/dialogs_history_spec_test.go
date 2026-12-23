package app

// 请求历史 P0 语义契约：把「请求历史-MyGo原生UI实现规格.md」§0 差异表变成断言。
// 三模式：HIST_SPEC_REPORT=1 / HIST_SPEC_ENFORCE=1 / 默认 skip。

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// histRows builds three rows covering both themes the list has to survive:
// today with a saved request, today from another collection, and a failed call
// two days ago.
func histRows() []*result {
	now := time.Now()
	return []*result{
		{
			Method: "GET", URL: "http://127.0.0.1:2027/echo?a=1", Status: 200, StatusText: "OK",
			Duration: 12 * time.Millisecond, Size: 212, At: now,
			Root: "/roots/a", RootName: "集合A",
			ContentType: "application/json", Proto: "HTTP/1.1",
			Body:    `{"a":1,"nested":{"k":true}}`,
			Headers: []KV{{Name: "Content-Type", Value: "application/json"}, {Name: "X-Trace", Value: "t-1"}},
		},
		{
			Method: "POST", URL: "http://127.0.0.1:3010/api/x", Status: 201, StatusText: "Created",
			Duration: 128 * time.Millisecond, Size: 1200, At: now.Add(-time.Hour),
			Root: "/roots/b", RootName: "集合B",
			ReqID: "x.yml", ReqName: "创建资源",
			Body:    `{"b":2}`,
			Headers: []KV{{Name: "Content-Type", Value: "application/json"}},
		},
		{
			Method: "GET", URL: "http://127.0.0.1:2027/fail", Status: 500, StatusText: "Internal Server Error",
			Duration: 3200 * time.Millisecond, At: now.AddDate(0, 0, -2),
			Root: "/roots/a", RootName: "集合A",
			Err: errors.New("boom"),
		},
	}
}

func histTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.history = histRows()
	a.historyOpen.Set(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return a, tt
}

func histHasText(tt *ui.Tester, want string) bool {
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

// histHasControl matches any clickable node: MyGo's Select is PopUpButton while
// a plain button is RoleButton, and matching only the latter hides half the UI.
func histHasControl(tt *ui.Tester, want string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role == ui.RoleText {
			continue
		}
		if strings.Contains(ai.Name, want) {
			return true
		}
	}
	return false
}

func histCountRole(tt *ui.Tester, role ui.AccessRole, prefix string) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Role != role {
			continue
		}
		if prefix == "" || strings.HasPrefix(ai.Name, prefix) {
			n++
		}
	}
	return n
}

func collectHistSpecDiffs(t *testing.T, tt *ui.Tester, a *app) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 旧的「显示全部根」开关必须消失
	if histHasControl(tt, "显示全部根") || histHasText(tt, "显示全部根") {
		add("[筛选] 仍有「显示全部根」—— 已改为集合下拉")
	}

	// ② 集合下拉存在，且选项覆盖「全部集合」+ 每个集合
	if !histHasControl(tt, "集合范围") {
		add("[筛选] 找不到集合下拉（Label 应为「集合范围」）")
	}
	scopes := a.historyScopes()
	if len(scopes) != 3 { // 全部 + A + B
		add("[筛选] 下拉选项 %d 个，应为 3（全部集合 + 集合A + 集合B）：%+v", len(scopes), scopes)
	}
	if len(scopes) > 0 && scopes[0].Root != "" {
		add("[筛选] 首项应是「全部集合」（Root 为空），实际 %+v", scopes[0])
	}

	// ③ 旧的说明行必须消失（技术细节不该占一整行）
	if histHasText(tt, "最多保留") || histHasText(tt, "JSONL") {
		add("[标题栏] 仍有「共 N 条，最多保留…」说明行 —— 应只保留条数徽标")
	}
	if !histHasText(tt, "3 条") {
		add("[标题栏] 缺少条数徽标「3 条」")
	}
	if !histHasControl(tt, "清空请求历史") {
		add("[标题栏] 缺少「清空历史」")
	}

	// ④ 列表：每条一个 button，且首条选中
	if n := histCountRole(tt, ui.RoleButton, "历史记录 "); n != len(a.history) {
		add("[列表] 行数 %d，应为 %d", n, len(a.history))
	}
	if !histHasText(tt, "今天") {
		add("[列表] 缺少「今天」分组头")
	}

	// ⑤ 详情分区
	for _, sec := range []string{"请求信息", "请求名称", "所属集合", "内容类型", "请求来源"} {
		if !histHasText(tt, sec) {
			add("[详情] 缺少「%s」", sec)
		}
	}
	if !histHasControl(tt, "回到请求") {
		add("[详情] 缺少主操作「回到请求」")
	}

	// ⑥ 选中第二条（有 ReqID）后应出现「请求体」「响应头」「定位原请求」
	first := -1
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && ai.Name == "历史记录 2" {
			first = 1
		}
	}
	if first == 1 {
		if err := tt.Click("历史记录 2"); err != nil {
			add("[详情] 点第二条失败：%v", err)
		} else {
			tt.Frame()
			for _, sec := range []string{"请求体", "响应头", "已保存的请求"} {
				if !histHasText(tt, sec) {
					add("[详情] 选中已保存请求后缺少「%s」", sec)
				}
			}
			if !histHasControl(tt, "定位原请求") {
				add("[详情] 有 ReqID 时缺少「定位原请求」")
			}
			if histHasText(tt, "响应头快照") {
				add("[详情] 仍是旧的「响应头快照」文案 —— 应为「响应头」两列")
			}
		}
	} else {
		add("[列表] 找不到「历史记录 2」")
	}

	// ⑦ 第三条是错误行：错误块替代请求体
	if err := tt.Click("历史记录 3"); err == nil {
		tt.Frame()
		if !histHasText(tt, "boom") {
			add("[详情] 失败记录没有展示错误信息")
		}
	}

	return diffs
}

// TestHistorySpec 校验请求历史的语义契约。
func TestHistorySpec(t *testing.T) {
	report := os.Getenv("HIST_SPEC_REPORT") != ""
	enforce := os.Getenv("HIST_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("请求历史语义测试默认跳过；HIST_SPEC_REPORT=1 查看差距，HIST_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a := testApp()
		a.history = histRows()
		a.historyOpen.Set(true)
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.Frame()
		for _, d := range collectHistSpecDiffs(t, tt, a) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n请求历史语义与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
