package app

// 响应区 P0 语义契约：四分段、状态行、工具行、三张表的列与计数。
// 三模式：RESP_SPEC_REPORT=1 / RESP_SPEC_ENFORCE=1 / 默认 skip。

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// respSample is the response every assertion below is written against: five
// headers (one long enough to wrap), two cookies and four assertions of which
// one fails.
type respSample struct {
	rows []*result
}

func respRows() *result {
	return &result{
		Method: "GET", URL: "http://127.0.0.1:2027/api/v1/users?page=1",
		Status: 200, StatusText: "OK", Duration: 12 * 1000000, Size: 203,
		Body:        `{"code":0,"msg":"ok","data":{"total":128}}`,
		ContentType: "application/json; charset=utf-8",
		Headers: []KV{
			{Name: "Content-Type", Value: "application/json; charset=utf-8"},
			{Name: "Content-Length", Value: "203"},
			{Name: "Cache-Control", Value: "no-store"},
			{Name: "X-Request-Id", Value: "6f1c2a90-4f7b-4d1e-9a2b-3c8d5e7f1a20"},
			{Name: "Set-Cookie", Value: "session=abc; Path=/; HttpOnly; Expires=Thu, 04 Dec 2026 15:16:08 GMT"},
		},
		Passed: 3, Failed: 1,
		Assertions: []AssertionOutcome{
			{Name: "状态码 200", Expr: "response.status === 200", Pass: true},
			{Name: "响应耗时", Expr: "response.status < 800", Pass: true},
			{Name: "正文包含 code", Expr: `response.body contains "code"`, Pass: true},
			{Name: "JSON 路径 id", Expr: "response.json.data.id", Detail: "期望 2，实际 1"},
		},
	}
}

func respTestApp(t *testing.T, section, w, h int) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.openRequest(ctrlFirstRequest(a))
	u, _ := http.NewRequest("GET", "http://127.0.0.1:2027/api/v1/users", nil)
	a.cookies.SetCookies(u.URL, []*http.Cookie{
		{Name: "session", Value: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0", Domain: "127.0.0.1", Path: "/"},
		{Name: "csrf_token", Value: "abc123", Domain: "127.0.0.1", Path: "/api"},
	})
	if tb := a.activeTab(); tb != nil {
		tb.Res = respRows()
		tb.setRespSection(section)
	}
	tt := ui.NewTester(a.view, float32(w), float32(h))
	tt.Frame()
	return a, tt
}

func respHasText(tt *ui.Tester, want string) bool {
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

func respHasControl(tt *ui.Tester, want string) bool {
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

// respTabNames returns the section labels in paint order.
func respTabNames(tt *ui.Tester) []string {
	var out []string
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if strings.HasPrefix(ai.Name, "响应分段：") {
			out = append(out, strings.TrimPrefix(ai.Name, "响应分段："))
		}
	}
	return out
}

func collectRespSpecDiffs(t *testing.T, tt *ui.Tester, a *app) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 四个分段，顺序固定：Cookie 插在响应头之后，断言在最后。
	want := []string{T("正文"), T("响应头"), T("Cookie"), T("断言")}
	got := respTabNames(tt)
	if len(got) != len(want) {
		add("[分段] 得到 %d 个：%v，应为 %d 个", len(got), got, len(want))
	} else {
		for i := range want {
			if got[i] != want[i] {
				add("[分段] 第 %d 个是 %q，应为 %q", i+1, got[i], want[i])
			}
		}
	}

	// ② 状态行只放结果：pill + 耗时 + 四个图标动作。
	if !respHasControl(tt, "复制响应正文") {
		add("[状态行] 缺「复制响应正文」图标")
	}
	if !respHasControl(tt, "查找响应") {
		add("[状态行] 缺「查找响应」图标")
	}
	if !respHasControl(tt, "格式化响应正文") {
		add("[状态行] 缺「格式化响应正文」图标")
	}
	if !respHasControl(tt, "响应更多") {
		add("[状态行] 缺「响应更多」菜单")
	}
	if !respHasText(tt, "200 OK") {
		add("[状态行] 缺状态 pill 文本 200 OK")
	}
	if !respHasText(tt, "12 ms") && !respHasText(tt, "12ms") {
		add("[状态行] 缺耗时文本")
	}

	// ③ 工具行只有三个控件：旧复选框「原始正文」必须消失。
	if respHasControl(tt, "原始正文") {
		add("[工具行] 仍有「原始正文」复选框 —— 已改为「原文」开关")
	}
	if !respHasControl(tt, "原文") {
		add("[工具行] 缺「原文」开关")
	}
	if !respHasControl(tt, "内容折叠") {
		add("[工具行] 缺「内容折叠」下拉")
	}
	if !respHasControl(tt, "响应示例菜单") {
		add("[工具行] 缺「响应示例菜单」")
	}
	for _, gone := range []string{"存为示例", "生成字段", "存为文档样例"} {
		if respHasControl(tt, gone) {
			add("[工具行] %q 仍是独立按钮 —— 应收进示例菜单", gone)
		}
	}

	// ④ 分段计数：响应头 5、Cookie 2、断言 3/4。
	if n := a.respSectionCount(a.activeTab(), 1); n != "5" {
		add("[计数] 响应头为 %q，应为 5（5 个 header）", n)
	}
	if n := a.respSectionCount(a.activeTab(), 2); n != "2" {
		add("[计数] Cookie 为 %q，应为 2", n)
	}
	if n := a.respSectionCount(a.activeTab(), 3); n != "3/4" {
		add("[计数] 断言为 %q，应为 3/4", n)
	}

	// ⑤ 响应头表：表头 + 复制全部（切到该分段后查）。
	a.activeTab().setRespSection(1)
	tt.Frame()
	if !respHasText(tt, T("名称")) || !respHasText(tt, T("值")) {
		add("[响应头] 缺表头（名称 / 值）")
	}
	if !respHasControl(tt, "复制全部响应头") {
		add("[响应头] 缺「复制全部」")
	}

	// ⑥ Cookie 分页：四列表头 + 底部说明。
	a.activeTab().setRespSection(2)
	tt.Frame()
	for _, col := range []string{T("名称"), T("值"), T("域"), T("路径")} {
		if !respHasText(tt, col) {
			add("[Cookie] 缺列头 %q", col)
		}
	}
	if !respHasText(tt, "持久化到 cookies.json") && !respHasText(tt, "不持久化 Cookie") {
		add("[Cookie] 缺持久化说明行")
	}

	// ⑦ 断言分页：三列表头 + 通过与失败 pill。
	a.activeTab().setRespSection(3)
	tt.Frame()
	for _, col := range []string{T("结果"), T("断言"), T("详情")} {
		if !respHasText(tt, col) {
			add("[断言] 缺列头 %q", col)
		}
	}
	if !respHasText(tt, T("通过")) || !respHasText(tt, T("失败")) {
		add("[断言] 缺通过 / 失败的 pill 文本")
	}
	if !respHasText(tt, "期望 2，实际 1") {
		add("[断言] 失败详情未显示")
	}
	return diffs
}

// TestResponseSpec 校验响应区的语义契约。
func TestResponseSpec(t *testing.T) {
	report := os.Getenv("RESP_SPEC_REPORT") != ""
	enforce := os.Getenv("RESP_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("响应区语义测试默认跳过；RESP_SPEC_REPORT=1 查看差距，RESP_SPEC_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a, tt := respTestApp(t, 0, size.w, size.h)
		for _, d := range collectRespSpecDiffs(t, tt, a) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}

	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n响应区语义差距，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}

// respTestAppDark is respTestApp with an explicit theme, for the visual layer.
func respTestAppDark(t *testing.T, section, w, h int, dark bool) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.openRequest(ctrlFirstRequest(a))
	u, _ := http.NewRequest("GET", "http://127.0.0.1:2027/api/v1/users", nil)
	a.cookies.SetCookies(u.URL, []*http.Cookie{
		{Name: "session", Value: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0", Domain: "127.0.0.1", Path: "/"},
		{Name: "csrf_token", Value: "abc123", Domain: "127.0.0.1", Path: "/api"},
	})
	if tb := a.activeTab(); tb != nil {
		tb.Res = respRows()
		tb.setRespSection(section)
	}
	tt := ui.NewTesterWith(a.view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	tt.Frame()
	return a, tt
}
