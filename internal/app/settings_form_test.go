package app

import (
	"reflect"
	"strconv"
	"testing"

	"api-doc-mygo/internal/i18n"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// quietThemeSource keeps a test that closes the settings dialog from handing
// the theme back to mygo: the real setter waits for the main loop. The same
// stub the settings review tests use.
func quietThemeSource(t *testing.T) {
	t.Helper()
	prev := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() { setThemeSource = prev })
}

// accessRole finds the visible control of role r named name.
func accessRole(tt *ui.Tester, name string, role ui.AccessRole) (ui.AccessInfo, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == role && !ai.Offscreen && ai.Bounds.W > 1 && ai.Bounds.H > 1 {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

// hasTextFieldValue reports whether a visible text field shows value, which is
// how the steppers' inputs are found (they have no accessible name of their own).
func hasTextFieldValue(tt *ui.Tester, value string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Value == value && !ai.Offscreen && ai.Bounds.H > 0 {
			return true
		}
	}
	return false
}

// clickStepperPlus presses the 增加 button of the stepper under fieldLabel:
// among the buttons named 增加 (a page can hold several), the one just below
// and at or right of that field's label.
func clickStepperPlus(t *testing.T, tt *ui.Tester, fieldLabel string) {
	t.Helper()
	lab, ok := tt.AccessNamed(fieldLabel)
	if !ok {
		t.Fatalf("field label %q not found", fieldLabel)
	}
	var best ui.AccessInfo
	found := false
	bestDy, bestDx := float32(0), float32(0)
	for _, ai := range tt.AccessAll() {
		if ai.Name != T("增加") || ai.Role != ui.RoleButton || ai.Offscreen || ai.Bounds.W <= 1 {
			continue
		}
		dy := ai.Bounds.Y - lab.Bounds.Y
		dx := ai.Bounds.X - lab.Bounds.X
		if dy < 0 || dx < -20 {
			continue
		}
		if !found || dy < bestDy || (dy == bestDy && dx < bestDx) {
			best, found, bestDy, bestDx = ai, true, dy, dx
		}
	}
	if !found {
		t.Fatalf("no 增加 button under %q", fieldLabel)
	}
	tt.ClickAt(ui.Point{X: best.Bounds.X + best.Bounds.W/2, Y: best.Bounds.Y + best.Bounds.H/2})
}

// Every settings control binds the dialog's own form signal: a check box, a
// switch, a text field, a select, a segmented picker and a stepper each write
// what they show into a.prefs (and run that field's side effect).
func TestSettingsFormControlsWriteThrough(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()

	// 复选：启动时窗口化
	before := a.prefs.StartWindowed
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if a.prefs.StartWindowed == before {
		t.Errorf("启动时窗口化 did not reach prefs: %v", a.prefs.StartWindowed)
	}
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if a.prefs.StartWindowed != before {
		t.Errorf("a second click did not put 启动时窗口化 back: %v", a.prefs.StartWindowed)
	}

	// 步进器：文档分屏比例 +1，输入框显示新值
	split := a.prefs.DocSplit
	clickStepperPlus(t, tt, "文档分屏比例")
	tt.Frame()
	if a.prefs.DocSplit != split+1 {
		t.Errorf("文档分屏比例 = %v, want %v", a.prefs.DocSplit, split+1)
	}
	if want := strconv.FormatFloat(float64(split+1), 'f', -1, 64); !hasTextFieldValue(tt, want) {
		t.Errorf("stepper field does not show %q", want)
	}

	// 下拉：Markdown 默认模式 → split
	oldMD := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = oldMD })
	clickSelect(t, tt, "Markdown 默认模式")
	tt.Frame()
	if err := tt.Click("split"); err != nil {
		t.Fatalf("pick split: %v", err)
	}
	tt.Frame()
	if a.prefs.MdEditorMode != "split" || mdDefaultMode != modeSplit {
		t.Errorf("Markdown mode = prefs %q, default %d", a.prefs.MdEditorMode, mdDefaultMode)
	}

	// 分段：外观 → 深色
	var calls []mygo.ThemeSource
	prevTheme := setThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	t.Cleanup(func() { setThemeSource = prevTheme })
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("pick 深色: %v", err)
	}
	tt.Frame()
	if a.themeSource != mygo.ThemeDark {
		t.Errorf("theme = %v, want dark", a.themeSource)
	}
	if len(calls) == 0 || calls[len(calls)-1] != mygo.ThemeDark {
		t.Errorf("theme source calls = %v, want dark last", calls)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("pick 浅色: %v", err)
	}
	tt.Frame()
	if a.themeSource != mygo.ThemeLight {
		t.Errorf("theme = %v, want light", a.themeSource)
	}

	// 网络：复选 + 文本 + 步进器
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatalf("open network: %v", err)
	}
	tt.Frame()
	clickRole(t, tt, "不跟随重定向", ui.RoleCheckBox)
	tt.Frame()
	if !a.prefs.NoFollowRedirects {
		t.Error("不跟随重定向 did not reach prefs")
	}
	clickInput(t, tt, "代理")
	tt.Type("http://127.0.0.1:7890")
	tt.Frame()
	if a.prefs.Proxy != "http://127.0.0.1:7890" {
		t.Errorf("代理 = %q", a.prefs.Proxy)
	}
	timeout := a.prefs.TimeoutSec
	clickStepperPlus(t, tt, "默认超时")
	tt.Frame()
	if a.prefs.TimeoutSec != timeout+1 {
		t.Errorf("默认超时 = %d, want %d", a.prefs.TimeoutSec, timeout+1)
	}

	// 本地：开关 + 文本
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatalf("open local: %v", err)
	}
	tt.Frame()
	clickRole(t, tt, "关闭自动保存", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoAutoSave {
		t.Error("关闭自动保存 did not reach prefs")
	}
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.MockEnabled {
		t.Error("启动 Mock did not reach prefs")
	}
	clickInput(t, tt, "Mock 地址")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("127.0.0.1:18999")
	tt.Frame()
	if a.prefs.MockAddr != "127.0.0.1:18999" {
		t.Errorf("Mock 地址 = %q", a.prefs.MockAddr)
	}
}

// Closing the settings dialog without saving rolls the prefs back, and the
// controls the user sees on reopening hold the restored values — not the
// abandoned edits the form's signals still carried.
func TestSettingsFormRollsBackOnClose(t *testing.T) {
	quietThemeSource(t)
	a := testApp()
	origWindowed := a.prefs.StartWindowed
	origSplit := a.prefs.DocSplit

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	clickStepperPlus(t, tt, "文档分屏比例")
	tt.Frame()
	if a.prefs.StartWindowed == origWindowed || a.prefs.DocSplit != origSplit+1 {
		t.Fatalf("edits did not apply: windowed=%v split=%v", a.prefs.StartWindowed, a.prefs.DocSplit)
	}

	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("close settings: %v", err)
	}
	tt.Frame()
	if a.prefs.StartWindowed != origWindowed {
		t.Errorf("未保存的 启动时窗口化 留下了：%v", a.prefs.StartWindowed)
	}
	if a.prefs.DocSplit != origSplit {
		t.Errorf("未保存的 文档分屏比例 留下了：%v", a.prefs.DocSplit)
	}

	// Reopen: the controls show the restored values.
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("reopen settings: %v", err)
	}
	tt.Frame()
	if ai, ok := accessRole(tt, "启动时窗口化", ui.RoleCheckBox); !ok || ai.Checked != origWindowed {
		t.Errorf("启动时窗口化 shows %v (found=%v), want %v", ai.Checked, ok, origWindowed)
	}
	if want := strconv.FormatFloat(float64(origSplit), 'f', -1, 64); !hasTextFieldValue(tt, want) {
		t.Errorf("文档分屏比例 field does not show %q after reopening", want)
	}
}

// Saving keeps the edit: closing afterwards must not roll it back, and
// reopening shows what was saved.
func TestSettingsFormSaveKeepsEdits(t *testing.T) {
	quietThemeSource(t)
	a := testApp()
	origWindowed := a.prefs.StartWindowed

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if a.prefs.StartWindowed == origWindowed {
		t.Fatal("启动时窗口化 did not change")
	}
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	tt.Frame()
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("close settings: %v", err)
	}
	tt.Frame()
	if a.prefs.StartWindowed == origWindowed {
		t.Error("保存后的值被回滚了")
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("reopen settings: %v", err)
	}
	tt.Frame()
	if ai, ok := accessRole(tt, "启动时窗口化", ui.RoleCheckBox); !ok || ai.Checked != a.prefs.StartWindowed {
		t.Errorf("启动时窗口化 shows %v (found=%v), want %v", ai.Checked, ok, a.prefs.StartWindowed)
	}
}

// A change made outside the settings controls — the Mock service switched
// from its button, which writes a.prefs.MockEnabled — reaches the form, so
// the switch in the dialog agrees with the prefs.
func TestSettingsFormFollowsExternalPrefsWrite(t *testing.T) {
	a := testApp()
	// An ephemeral port so starting the service here cannot collide with a
	// test that bound the default one.
	a.prefs.MockAddr = "127.0.0.1:0"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatalf("open local: %v", err)
	}
	tt.Frame()
	if ai, ok := accessRole(tt, "启动 Mock", ui.RoleSwitch); !ok || ai.Checked != a.prefs.MockEnabled {
		t.Fatalf("启动 Mock shows %v (found=%v), prefs %v", ai.Checked, ok, a.prefs.MockEnabled)
	}

	// Toggled from the service's own button while the dialog is up.
	a.toggleMock()
	t.Cleanup(func() {
		if a.mockOn {
			a.toggleMock()
		}
	})
	tt.Frame()
	if !a.prefs.MockEnabled {
		t.Fatal("toggleMock did not enable the service")
	}
	ai, ok := accessRole(tt, "启动 Mock", ui.RoleSwitch)
	if !ok {
		t.Fatal("启动 Mock switch not found after the external toggle")
	}
	if !ai.Checked {
		t.Errorf("启动 Mock shows %v after the service started", ai.Checked)
	}

	// And back off.
	a.toggleMock()
	tt.Frame()
	ai, ok = accessRole(tt, "启动 Mock", ui.RoleSwitch)
	if !ok {
		t.Fatal("启动 Mock switch not found after the external toggle")
	}
	if ai.Checked || a.prefs.MockEnabled {
		t.Errorf("启动 Mock shows %v after the service stopped, prefs %v", ai.Checked, a.prefs.MockEnabled)
	}
}

// The language picker is a segmented control on the same form: picking
// English switches the interface (and remembers the language), picking 中文
// switches back — the segment that is already chosen must still report the
// click when the language was changed from outside.
func TestSettingsFormLanguageSwitch(t *testing.T) {
	defer setUILang(langZH)
	setUILang(langZH)
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	if err := tt.Click("English"); err != nil {
		t.Fatalf("pick English: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langEN {
		t.Fatalf("uiLang = %q, want en", i18n.Current())
	}
	if a.prefs.Language != langEN {
		t.Errorf("prefs.Language = %q, want en", a.prefs.Language)
	}
	if !tt.HasText("Language") || tt.HasText("语言") {
		t.Errorf("settings page not drawn in English: %q", tt.Texts())
	}

	// Back to Chinese through the same picker.
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("pick 中文: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langZH {
		t.Fatalf("uiLang = %q, want zh", i18n.Current())
	}
	if !tt.HasText("语言") {
		t.Errorf("settings page not drawn in Chinese: %q", tt.Texts())
	}

	// A switch from outside (an -lang flag, a test) moves the segment too: the
	// picker still switches back rather than being stuck on an equal value.
	setUILang(langEN)
	tt.Frame()
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("pick 中文 after an external switch: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langZH {
		t.Fatalf("uiLang = %q after picking 中文, want zh", i18n.Current())
	}
}

// 设置表单的镜像只从 a.prefs 流向控件：外部翻转一个设置后，对应的信号要跟上，
// 而 a.prefs 一个字段都不能被回写。回写方向的反例是「控件还停在旧值时打开对话框，
// 把刚在别处改好的设置又改回去」。
func TestSettingsFormSyncMirrorsWithoutWritingPrefs(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.prefs.MockEnabled = false
	a.prefs.MockAddr = "127.0.0.1:0"
	a.prefs.NoSealSecrets = false
	// 表单停在旧值上，就像控件先画出来、外部才改动一样。
	a.form.mockEnabled.Set(true)
	a.form.mockAddr.Set("")
	a.form.noSealSecrets.Set(true)

	a.prefs.MockEnabled = true
	a.prefs.NoSealSecrets = true
	before := a.prefs
	a.syncSettingsForm()

	if !a.form.mockEnabled.Peek() {
		t.Error("启动 Mock 信号没跟上外部翻转")
	}
	if got := a.form.mockAddr.Peek(); got != "127.0.0.1:0" {
		t.Errorf("Mock 地址信号 = %q，应为 prefs 的值", got)
	}
	if !a.form.noSealSecrets.Peek() {
		t.Error("明文保存密钥信号没跟上外部翻转")
	}
	if !reflect.DeepEqual(a.prefs, before) {
		t.Errorf("镜像把表单的值写回了 a.prefs：\n got %+v\nwant %+v", a.prefs, before)
	}
}
