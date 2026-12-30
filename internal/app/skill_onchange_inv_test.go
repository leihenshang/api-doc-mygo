package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The settings form's controls write signals and a Watch moves a real edit
// into the model; the checks below cover the effects that used to sit in
// OnChange callbacks (zoom, language, theme, PDF font, Mock switch) and that
// an edit mirrored from elsewhere does not run them twice.
func TestSettingsWatchEffectsAndNoDoubleApply(t *testing.T) {
	// Theme switches go through the app's setter; count how often it runs so
	// a mirrored form write can be seen to skip the effect.
	prevTheme := setThemeSource
	themeCalls := 0
	setThemeSource = func(mygo.ThemeSource) { themeCalls++ }
	t.Cleanup(func() { setThemeSource = prevTheme })

	setUILang(langZH)
	t.Cleanup(func() { setUILang(langZH) })

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()

	// Zoom: picking 125% writes a.zoom through the Watch (the picker only
	// writes the form's signal).
	clickSelect(t, tt, "界面缩放")
	tt.Frame()
	if err := tt.Click("125%"); err != nil {
		t.Fatalf("pick zoom: %v", err)
	}
	tt.Frame()
	if a.zoom != 1.25 {
		t.Errorf("zoom after pick = %v, want 1.25", a.zoom)
	}

	// An external theme toggle (the toolbar's) writes the form signal itself;
	// the Watch must not apply the theme a second time.
	themeCalls = 0
	a.toggleTheme()
	tt.Frame()
	tt.Frame()
	if themeCalls != 1 {
		t.Errorf("external toggleTheme applied %d times, want 1", themeCalls)
	}

	// An external language switch (setUILang) writes f.lang through the
	// language hook; it must not call setLanguage (which would persist the
	// language and post "语言已切换").
	langBefore := a.prefs.Language
	statusBefore, _, _ := a.statusSnapshot()
	setUILang(langEN)
	tt.Frame()
	tt.Frame()
	if a.prefs.Language != langBefore {
		t.Errorf("external language switch wrote prefs.Language = %q, want %q", a.prefs.Language, langBefore)
	}
	if status, _, _ := a.statusSnapshot(); status != statusBefore {
		t.Errorf("external language switch changed the status line to %q", status)
	}
	setUILang(langZH)
	tt.Frame()

	// PDF font: writing the field's signal writes the pref and refreshes the
	// status line (the lookup runs for a real change only).
	missing := "/no/such/dir/missing.ttf"
	a.form.pdfFont.Set(missing)
	tt.Frame()
	tt.Frame()
	if a.prefs.PDFFont != missing {
		t.Errorf("prefs.PDFFont = %q, want %q", a.prefs.PDFFont, missing)
	}
	// The status line was recomputed for the new path (the system's fallback
	// font may still satisfy it, so compare with what the lookup answers now).
	if st, want := a.form.pdfStatus.Peek(), pdfFontStatusFor(missing); st != want {
		t.Errorf("pdf status after the edit = %+v, want %+v", st, want)
	}

	// Network section: the 忽略证书校验 box writes the pref and the global
	// signal through setInsecureSSL.
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatalf("open network section: %v", err)
	}
	tt.Frame()
	beforeSSL := a.prefs.InsecureSSL
	clickRole(t, tt, "忽略证书校验", ui.RoleCheckBox)
	tt.Frame()
	if a.prefs.InsecureSSL == beforeSSL {
		t.Error("忽略证书校验 did not reach prefs")
	}
	if got := a.insecureSignal().Peek(); got != a.prefs.InsecureSSL {
		t.Errorf("insecure signal = %v, prefs %v", got, a.prefs.InsecureSSL)
	}

	// Local section: the Mock switch writes prefs.MockEnabled only (it does
	// not start the service), and closing without saving rolls it back.
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatalf("open local section: %v", err)
	}
	tt.Frame()
	mockBefore := a.prefs.MockEnabled
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	if a.prefs.MockEnabled == mockBefore {
		t.Error("启动 Mock switch did not reach prefs")
	}
	if a.mockOn {
		t.Error("the settings switch should not start the Mock service")
	}
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("close settings: %v", err)
	}
	tt.Frame()
	if a.prefs.MockEnabled != mockBefore {
		t.Errorf("unsaved Mock switch survived the close: %v", a.prefs.MockEnabled)
	}
}

// The environment dialog's name field, show-secrets box and per-row cells
// write the model through Watches; a value synced from the model (an external
// rename + envTouch rebuild) must not be written back or clobbered.
func TestEnvWatchBindingsAndExternalSync(t *testing.T) {
	a := testApp()
	a.envOpen.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	env := a.currentEnv()
	if env == nil {
		t.Fatal("no selected environment")
	}
	env.Vars = []KV{{Name: "host", Value: "1", Enabled: true}, {Name: "port", Value: "2", Enabled: true}}
	a.envTouch()
	tt.Frame()

	// Rename through the field: the Watch writes env.Name and the snapshot.
	if err := tt.Click("环境名"); err != nil {
		t.Fatalf("click env name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("prod")
	tt.Frame()
	if env.Name != "prod" {
		t.Fatalf("env name after typing = %q, want prod", env.Name)
	}

	// A rename from outside + rebuild: the field shows the model's value and
	// the new cell's Watch (first run skipped) must not write the old value.
	env.Name = "external"
	a.envTouch()
	tt.Frame()
	tt.Frame()
	if env.Name != "external" {
		t.Errorf("env name after external sync = %q, want external", env.Name)
	}
	if got, ok := formCellFieldValue(tt, "环境名"); !ok || got != "external" {
		t.Errorf("env name field shows %q (found=%v), want external", got, ok)
	}

	// The per-row enabled box writes the variable's model field.
	clickRole(t, tt, fmt.Sprintf(T("环境变量启用 %d"), 1), ui.RoleCheckBox)
	tt.Frame()
	if env.Vars[0].Enabled {
		t.Error("env row enabled tick did not reach the model")
	}

	// The show-secrets box writes its field.
	clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
	tt.Frame()
	if !a.envShowSecret {
		t.Error("显示敏感值 did not write a.envShowSecret")
	}
	clickRole(t, tt, "显示敏感值", ui.RoleCheckBox)
	tt.Frame()
	if a.envShowSecret {
		t.Error("显示敏感值 did not clear a.envShowSecret")
	}
}

// The markdown editor's mode segment, 显示提示 box and 同步滚动 box write the
// editor's fields through Watches; switching mode rebuilds the body with the
// picked mode.
func TestMDEditorWatchBindings(t *testing.T) {
	e := newMDEditor(mdDemoSource)
	tt := ui.NewTester(e.view, 1200, 820)
	tt.Frame()
	joined := func() string { return strings.Join(tt.Texts(), "\n") }
	if !strings.Contains(joined(), "（改左边，右边同帧重排）") {
		t.Fatalf("hint line missing by default: %s", joined())
	}

	// 显示提示 writes showHints and the heading binding drops the hint text.
	clickRole(t, tt, "显示提示", ui.RoleCheckBox)
	tt.Frame()
	if e.showHints {
		t.Error("显示提示 did not clear showHints")
	}
	if strings.Contains(joined(), "（改左边，右边同帧重排）") {
		t.Errorf("hint text still shown after unchecking: %s", joined())
	}
	clickRole(t, tt, "显示提示", ui.RoleCheckBox)
	tt.Frame()
	if !e.showHints {
		t.Error("显示提示 did not restore showHints")
	}

	// Mode picks: the Watch writes e.mode before the DynamicOn body rebuilds.
	if err := tt.Click("分屏"); err != nil {
		t.Fatalf("pick split: %v", err)
	}
	tt.Frame()
	if e.mode != modeSplit {
		t.Errorf("mode after picking 分屏 = %d, want split", e.mode)
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("pick preview: %v", err)
	}
	tt.Frame()
	if e.mode != modePreview {
		t.Errorf("mode after picking 预览 = %d, want preview", e.mode)
	}
	if err := tt.Click("源码"); err != nil {
		t.Fatalf("pick source: %v", err)
	}
	tt.Frame()
	if e.mode != modeSource {
		t.Errorf("mode after picking 源码 = %d, want source", e.mode)
	}
}

// The MCP panel's address field applies its value: editing it runs mcpApply,
// which saves the settings file (the listener would be rebuilt for it).
func TestMCPAddrFieldAppliesOnEdit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.prefs.MCPEnabled = false
	a.prefs.MCPAddr = "127.0.0.1:3010"
	a.panel = "mcp"
	a.panelOpen.Set(true)
	a.persist = true
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	clickInput(t, tt, "MCP 地址")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("127.0.0.1:34567")
	tt.Frame()
	tt.Frame()
	if a.prefs.MCPAddr != "127.0.0.1:34567" {
		t.Fatalf("MCPAddr = %q, want 127.0.0.1:34567", a.prefs.MCPAddr)
	}
	prefs, ok := loadAppSettings()
	if !ok {
		t.Fatal("settings.json was not saved by mcpApply")
	}
	if prefs.MCPAddr != "127.0.0.1:34567" {
		t.Errorf("saved MCPAddr = %q, want 127.0.0.1:34567", prefs.MCPAddr)
	}
}

// The signal stepper parses text typed into its input: a number commits to
// the model, a non-number leaves it alone.
func TestStepperInputParsesThroughWatch(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	r.TimeoutSec = 0
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tb := a.activeTab()
	tb.setSection(9) // 设置
	tt.Frame()

	clickInput(t, tt, "req-settings-timeout")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("42")
	tt.Frame()
	if tb.Req.TimeoutSec != 42 {
		t.Errorf("TimeoutSec after typing 42 = %d, want 42", tb.Req.TimeoutSec)
	}
	if got, ok := formCellFieldValue(tt, "req-settings-timeout"); !ok || got != "42" {
		t.Errorf("stepper field shows %q (found=%v), want 42", got, ok)
	}

	clickInput(t, tt, "req-settings-timeout")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("abc")
	tt.Frame()
	if tb.Req.TimeoutSec != 42 {
		t.Errorf("TimeoutSec after typing abc = %d, want 42", tb.Req.TimeoutSec)
	}

	// Stepping with the buttons still writes the model too.
	clickStepperButton(t, tt, "超时", T("增加"))
	tt.Frame()
	if tb.Req.TimeoutSec != 43 {
		t.Errorf("TimeoutSec after stepping + = %d, want 43", tb.Req.TimeoutSec)
	}
}

// The MCP browser-origins field applies its value the same way: a real edit
// publishes the origins list and runs mcpApply (saving settings); a mirrored
// sync of the input does not call the setter.
func TestMCPOriginsFieldAppliesOnEdit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.prefs.MCPEnabled = false
	a.prefs.MCPAllowOrigins = nil
	a.panel = "mcp"
	a.panelOpen.Set(true)
	a.persist = true
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if !mcpReveal(tt, "浏览器来源") {
		t.Fatal("找不到控件 \"浏览器来源\"（角色 9）")
	}
	clickInput(t, tt, "浏览器来源")
	tt.Type("http://a.test, http://b.test")
	tt.Frame()
	tt.Frame()
	want := []string{"http://a.test", "http://b.test"}
	if got := a.prefs.MCPAllowOrigins; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("MCPAllowOrigins = %v, want %v", got, want)
	}
	prefs, ok := loadAppSettings()
	if !ok {
		t.Fatal("settings.json was not saved by mcpApply")
	}
	if len(prefs.MCPAllowOrigins) != 2 || prefs.MCPAllowOrigins[0] != want[0] || prefs.MCPAllowOrigins[1] != want[1] {
		t.Errorf("saved MCPAllowOrigins = %v, want %v", prefs.MCPAllowOrigins, want)
	}
}
