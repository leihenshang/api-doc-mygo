package app

// 直接把表单控件绑定到信号的用例：查找选项、响应原文/示例树形开关、编辑器行号。
// 这些控件不再经 ui_compat 的 checkboxField/selectField/switchField 写回普通字段。

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// 响应字段里的「响应数据 / 响应头 / 字段表格」分段切完，模型字段、分段选中态
// 和下方内容区都要一起跟着变。
func TestResponseFieldsSegmentSwitchRebuildsContent(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	doc := tab.Req.EnsureRespDoc()
	doc.Sample = `{"id":1}`
	tab.setSection(4)

	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if tab.RespFieldsMode != 0 || tt.HasText("启用") || tt.HasText("必填") {
		t.Fatalf("initial response-fields pane should be sample editor: mode=%d", tab.RespFieldsMode)
	}

	clickRole(t, tt, "响应头", ui.RoleRadio)
	tt.Frame()
	if tab.RespFieldsMode != 1 || !tt.HasText("启用") {
		t.Fatalf("响应头 click did not show header table: mode=%d", tab.RespFieldsMode)
	}

	clickRole(t, tt, "字段表格", ui.RoleRadio)
	tt.Frame()
	if tab.RespFieldsMode != 2 || !tt.HasText("必填") || tt.HasText("启用") {
		t.Fatalf("字段表格 click did not show field table: mode=%d", tab.RespFieldsMode)
	}

	clickRole(t, tt, "响应数据", ui.RoleRadio)
	tt.Frame()
	if tab.RespFieldsMode != 0 || tt.HasText("必填") || tt.HasText("启用") {
		t.Fatalf("响应数据 click did not return to sample editor: mode=%d", tab.RespFieldsMode)
	}

	if err := tt.Click("生成数据表格"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.RespFieldsMode != 2 || !tt.HasText("必填") ||
		tab.ensureForms().ints.get("resp-fields-mode", 2).Peek() != 2 {
		t.Fatalf("生成数据表格 did not switch both model and segment signal: mode=%d", tab.RespFieldsMode)
	}
}

// The find strip's options are the signals the matches read: ticking 正则 and
// 区分大小写 marks and counts the hits again, and switching the scope moves
// the response to the segment the search looks at.
func TestFindOptionsDriveMatches(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{
		Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body: "Alpha alpha ALPHA needle", ContentType: "text/plain",
		Headers: []KV{{Name: "X-Tag", Value: "needle header", Enabled: true}},
	}
	// A wide window: the strip's second row holds the scope picker and both
	// check boxes beside the nav buttons, and at 1120 the pane clips the last.
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()

	a.setFindOpen(true)
	a.setFindText(`\bALPHA\b`)
	tt.Frame()
	if !tt.HasText("0 / 0") {
		t.Fatalf("literal backslashes should not match: %q", tt.Texts())
	}

	// 正则: the pattern matches all three spellings while case is ignored.
	clickRole(t, tt, "查找使用正则", ui.RoleCheckBox)
	tt.Frame()
	if !a.findRegex.Peek() {
		t.Fatal("the 正则 check box did not write findRegex")
	}
	if !tt.HasText("1 / 3") {
		t.Fatalf("case-insensitive regex should find 3 hits: %q", tt.Texts())
	}

	// 区分大小写: only the upper-case spelling stays.
	clickRole(t, tt, "查找区分大小写", ui.RoleCheckBox)
	tt.Frame()
	if !a.findCase.Peek() {
		t.Fatal("the 区分大小写 check box did not write findCase")
	}
	if !tt.HasText("1 / 1") {
		t.Fatalf("case-sensitive regex should find 1 hit: %q", tt.Texts())
	}

	// Unticking both goes back to a plain, case-insensitive search.
	clickRole(t, tt, "查找使用正则", ui.RoleCheckBox)
	clickRole(t, tt, "查找区分大小写", ui.RoleCheckBox)
	a.setFindText("needle")
	tt.Frame()
	if a.findRegex.Peek() || a.findCase.Peek() {
		t.Fatalf("options did not turn off: case=%v regex=%v", a.findCase.Peek(), a.findRegex.Peek())
	}
	if !tt.HasText("1 / 1") {
		t.Fatalf("body scope should find the body's needle only: %q", tt.Texts())
	}

	// 全部: the header's needle joins the count.
	clickSelect(t, tt, "搜索范围")
	tt.Frame()
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("pick 全部: %v", err)
	}
	tt.Frame()
	if got := a.findScope.Peek(); got != findScopeAll {
		t.Fatalf("findScope = %q, want %q", got, findScopeAll)
	}
	if !tt.HasText("1 / 2") {
		t.Fatalf("all scope should count the header's needle too: %q", tt.Texts())
	}

	// 响应头: only the header matches, and the response moves to the headers
	// segment the matches sit in.
	clickSelect(t, tt, "搜索范围")
	tt.Frame()
	if err := tt.Click("响应头"); err != nil {
		t.Fatalf("pick 响应头: %v", err)
	}
	tt.Frame()
	if got := a.findScope.Peek(); got != findScopeHeaders {
		t.Fatalf("findScope = %q, want %q", got, findScopeHeaders)
	}
	if got := tab.respSectionSignal().Peek(); got != 1 {
		t.Errorf("headers scope should show the headers segment: RespSection=%d", got)
	}
	if !tt.HasText("1 / 1") {
		t.Fatalf("headers scope should find the header's needle only: %q", tt.Texts())
	}

	// Back to 正文: the response returns to the body segment.
	clickSelect(t, tt, "搜索范围")
	tt.Frame()
	if err := tt.Click("正文"); err != nil {
		t.Fatalf("pick 正文: %v", err)
	}
	tt.Frame()
	if got := tab.respSectionSignal().Peek(); got != 0 {
		t.Errorf("body scope should show the body segment again: RespSection=%d", got)
	}
}

// The 原文 switch holds the response body's raw signal: ticking it draws the
// unformatted body and keeps the tab's field in step.
func TestResponseRawSwitchBindsSignal(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, StatusText: "OK", Method: "GET", URL: "http://example.test/api",
		Body: `{"a":1}`, ContentType: "application/json"}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if tab.rawSignal().Peek() || tab.Raw {
		t.Fatal("raw body should start off")
	}
	clickRole(t, tt, "原文", ui.RoleSwitch)
	tt.Frame()
	if !tab.rawSignal().Peek() || !tab.Raw {
		t.Fatalf("原文 switch did not write the raw option: signal=%v field=%v", tab.rawSignal().Peek(), tab.Raw)
	}
	if !tt.HasText(`{"a":1}`) {
		t.Errorf("raw body not shown unformatted: %q", tt.Texts())
	}

	clickRole(t, tt, "原文", ui.RoleSwitch)
	tt.Frame()
	if tab.rawSignal().Peek() || tab.Raw {
		t.Fatalf("原文 switch did not turn back off: signal=%v field=%v", tab.rawSignal().Peek(), tab.Raw)
	}
}

// The 树形 switch in the response sample segment holds the sample tree's
// signal: ticking it swaps the source editor for the JSON tree and ticks the
// field the rest of the app reads.
func TestRespSampleTreeSwitchBindsSignal(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.setSection(4)
	tab.Req.EnsureRespDoc().ContentType = respTypeJSON
	tab.Req.EnsureRespDoc().Sample = `{"code":0,"data":[{"id":7}]}`
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if tab.respSampleTreeOnSignal().Peek() || tab.RespSampleTreeOn {
		t.Fatal("sample tree should start off")
	}
	if tab.RespSampleHL == nil {
		t.Fatal("sample source editor was not built")
	}

	clickRole(t, tt, "树形", ui.RoleSwitch)
	tt.Frame()
	if !tab.respSampleTreeOnSignal().Peek() || !tab.RespSampleTreeOn {
		t.Fatalf("树形 switch did not write the sample tree option: signal=%v field=%v",
			tab.respSampleTreeOnSignal().Peek(), tab.RespSampleTreeOn)
	}
	if tab.respSampleTree.root == nil || len(tab.respSampleTree.rowsFor()) == 0 {
		t.Fatal("sample tree was not built by the switch")
	}
	if !tt.HasText(`"code": 0`) {
		t.Errorf("sample tree rows missing: %q", tt.Texts())
	}

	clickRole(t, tt, "树形", ui.RoleSwitch)
	tt.Frame()
	if tab.respSampleTreeOnSignal().Peek() || tab.RespSampleTreeOn {
		t.Fatalf("树形 switch did not turn back off: signal=%v field=%v",
			tab.respSampleTreeOnSignal().Peek(), tab.RespSampleTreeOn)
	}
}

// The settings dialog's 编辑器行号 check box binds the same signal the
// editors read: ticking it numbers the lines of the source editor behind the
// dialog, and unticking it removes them.
func TestLineNumbersSettingBindsEditors(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.BodyType = "json"
	tab.Req.BodyRaw = `{"a":1,"b":2}`
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tab.setSection(1)
	tt.Frame()

	if tab.BodyHL == nil {
		t.Fatal("request body editor was not built")
	}
	if tab.BodyHL.state.LineNumbers == editor.LineNumbersOn {
		t.Fatal("line numbers should start off")
	}

	a.openSettings()
	tt.Frame()
	clickRole(t, tt, "编辑器行号", ui.RoleCheckBox)
	tt.Frame()
	if !a.lineNumbers.Peek() {
		t.Fatal("编辑器行号 check box did not write the line numbers signal")
	}
	if got := tab.BodyHL.state.LineNumbers; got != editor.LineNumbersOn {
		t.Errorf("editor line numbers = %v, want on", got)
	}

	clickRole(t, tt, "编辑器行号", ui.RoleCheckBox)
	tt.Frame()
	if a.lineNumbers.Peek() {
		t.Fatal("编辑器行号 check box did not clear the line numbers signal")
	}
	if got := tab.BodyHL.state.LineNumbers; got != editor.LineNumbersOff {
		t.Errorf("editor line numbers = %v, want off", got)
	}
}

// The settings dialog's line-number check box shows the value the signal
// holds, so a dialog opened after the toggle draws the current state.
func TestLineNumbersSettingShowsSignalState(t *testing.T) {
	a := testApp()
	a.lineNumbers.Set(true)
	a.openSettings()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	found := false
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleCheckBox && ai.Name == "编辑器行号" {
			found = true
			if !ai.Checked {
				t.Error("编辑器行号 check box does not show the signal's on state")
			}
		}
	}
	if !found {
		t.Fatalf("编辑器行号 check box missing: %q", tt.Texts())
	}
}
