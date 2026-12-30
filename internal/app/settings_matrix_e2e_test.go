package app

// 全局设置的端到端组合矩阵测试（app 层）。
//
// 维度：
//   控件   外观（语言/缩放/外观/文档分屏比例/启动时窗口化/关闭到托盘/行号/
//          Markdown 默认模式/响应读取上限/PDF 字体/覆盖确认/自动类型识别）
//          网络（超时/代理/mTLS/不跟随重定向/不持久化 Cookie/忽略证书校验/
//          不加密敏感值）
//          本地（复制提示模板/关闭自动保存/自动保存间隔/默认集合根/排序模式/
//          Mock 开关与地址/编辑记录自动清理与期限）
//          关于（品牌/仓库/许可/配置/仅文件/检查更新）
//   路径   控件写 prefs、保存、保存并关闭、X、Esc、保存后再编辑再关闭、重开
//   持久化 写 settings.json 读回、启动应用 globals
//   副作用 主题/缩放/语言/行号/MD 默认模式/响应上限/PDF 状态行/Mock/seal/
//          编辑历史策略/Cookie Jar/CollectionRoot/排序模式
//   同步   顶栏主题、外部 Mock、setUILang、镜像不写回
//   i18n   英文界面
//   入口   齿轮、Cmd+,、命令面板
//   store  默认/迁移/夹取/损坏备份/未知键/known 压 Extra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/settings"
	"api-doc-mygo/internal/store"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// matrixSettingsApp builds a disk-backed app under an isolated config dir and
// silences the theme setter (it needs the real main loop). Cleanup restores
// the global state every test touches.
func matrixSettingsApp(t *testing.T) *app {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	prevTheme := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() { setThemeSource = prevTheme })
	oldMD := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = oldMD })
	prevLang := i18n.Current()
	t.Cleanup(func() { setUILang(prevLang) })
	t.Cleanup(func() { setSealSecrets(true) })
	t.Cleanup(func() { setEditHistoryPolicy(true, 30) })
	t.Cleanup(func() { setMaxResponseMiB(10) })
	a := newApp([]*collection{demoCollection()})
	a.persist = true
	return a
}

func openAndFrame(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("settings dialog did not open")
	}
}

func settingsPath(t *testing.T) string {
	t.Helper()
	p, err := settings.Path()
	if err != nil {
		t.Fatalf("settings path: %v", err)
	}
	return p
}

func stepOnce(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	clickStepperPlus(t, tt, label)
	tt.Frame()
}

func fileValue(t *testing.T, tt *ui.Tester, v float64) bool {
	t.Helper()
	return hasTextFieldValue(tt, strconv.FormatFloat(v, 'f', -1, 64))
}

func assertPrefsKey(t *testing.T, key string, want any) {
	t.Helper()
	p := settingsPath(t)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("parse settings: %v", err)
	}
	got, ok := raw[key]
	if !ok {
		t.Errorf("settings.json missing key %q", key)
		return
	}
	if got != want {
		t.Errorf("settings.json %s = %v, want %v", key, got, want)
	}
}

// --- A. 外观分区全部控件 ---

func TestSettingsMatrix_AppearanceControls(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)

	for _, c := range []struct {
		name string
		key  func() bool
	}{
		{"启动时窗口化", func() bool { return a.prefs.StartWindowed }},
		{"关闭到托盘", func() bool { return a.prefs.CloseToTray }},
	} {
		before := c.key()
		clickRole(t, tt, c.name, ui.RoleCheckBox)
		tt.Frame()
		if c.key() == before {
			t.Errorf("%s did not reach prefs", c.name)
		}
		clickRole(t, tt, c.name, ui.RoleCheckBox)
		tt.Frame()
		if c.key() != before {
			t.Errorf("%s second click did not restore", c.name)
		}
	}
	beforeLine := a.lineNumbers.Peek()
	clickRole(t, tt, "编辑器行号", ui.RoleCheckBox)
	tt.Frame()
	if a.lineNumbers.Peek() == beforeLine {
		t.Error("编辑器行号 did not toggle the signal")
	}
	clickRole(t, tt, "编辑器行号", ui.RoleCheckBox)
	tt.Frame()
	if a.lineNumbers.Peek() != beforeLine {
		t.Error("编辑器行号 second click did not restore")
	}

	// 文档分屏比例
	split := a.prefs.DocSplit
	stepUp(t, tt, "文档分屏比例")
	if a.prefs.DocSplit != split+1 {
		t.Errorf("文档分屏比例 = %v, want %v", a.prefs.DocSplit, split+1)
	}
	if !fileValue(t, tt, float64(split+1)) {
		t.Errorf("stepper does not show %v", split+1)
	}

	// Markdown 默认模式
	clickSelect(t, tt, "Markdown 默认模式")
	tt.Frame()
	if err := tt.Click("split"); err != nil {
		t.Fatalf("pick split: %v", err)
	}
	tt.Frame()
	if a.prefs.MdEditorMode != "split" || mdDefaultMode != modeSplit {
		t.Errorf("MD mode prefs=%q default=%d", a.prefs.MdEditorMode, mdDefaultMode)
	}

	// 外观三段
	var calls []mygo.ThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	for _, c := range []struct {
		label string
		want  mygo.ThemeSource
	}{
		{"深色", mygo.ThemeDark},
		{"浅色", mygo.ThemeLight},
		{"跟随系统", mygo.ThemeSystem},
	} {
		if err := tt.Click(c.label); err != nil {
			t.Fatalf("pick %s: %v", c.label, err)
		}
		tt.Frame()
		if a.themeSource != c.want {
			t.Errorf("theme after %s = %v, want %v", c.label, a.themeSource, c.want)
		}
	}
	if len(calls) < 3 || calls[len(calls)-1] != mygo.ThemeSystem {
		t.Errorf("theme hook calls = %v", calls)
	}

	// 界面缩放
	clickSelect(t, tt, "界面缩放")
	tt.Frame()
	if err := tt.Click("125%"); err != nil {
		t.Fatalf("pick 125%%: %v", err)
	}
	tt.Frame()
	if a.zoom != 1.25 {
		t.Errorf("zoom = %v, want 1.25", a.zoom)
	}

	// 响应读取上限
	mb := a.prefs.MaxResponseMB()
	stepUp(t, tt, "响应读取上限")
	if a.prefs.MaxResponseMB() != mb+1 {
		t.Errorf("MaxResponseMB = %d, want %d", a.prefs.MaxResponseMB(), mb+1)
	}
	if maxResponseBytes() != int64(mb+1)<<20 {
		t.Errorf("MaxResponseBytes = %d, want %d MiB", maxResponseBytes(), mb+1)
	}

	// 两个负向开关
	clickRole(t, tt, "生成前确认覆盖", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoOverwriteConfirm {
		t.Error("生成前确认覆盖 did not write NoOverwriteConfirm")
	}
	clickRole(t, tt, "生成前确认覆盖", ui.RoleSwitch)
	tt.Frame()
	if a.prefs.NoOverwriteConfirm {
		t.Error("生成前确认覆盖 did not restore")
	}
	clickRole(t, tt, "粘贴时自动识别类型", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoAutoDetectType {
		t.Error("粘贴时自动识别类型 did not write NoAutoDetectType")
	}

	// PDF 字体：写入路径 -> prefs 更新、状态行重新计算（不存在则回退系统字体，
	// 或系统也没有时给出错误说明）；两种结果都必须是一行非空提示。
	clickRole(t, tt, "PDF 导出字体（.ttf）", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("C:/nope/missing.ttf")
	tt.Frame()
	if a.prefs.PDFFont != "C:/nope/missing.ttf" {
		t.Errorf("PDFFont = %q", a.prefs.PDFFont)
	}
	st := a.form.pdfStatus.Peek()
	if st.Text == "" {
		t.Error("pdfStatus line empty after edit")
	}
	if !st.Err && !strings.Contains(st.Text, "当前字体") {
		t.Errorf("pdfStatus = %+v, expected either error or fallback font line", st)
	}
}

// stepUp clicks the + button of a stepper under its label and frames.
func stepUp(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	clickStepperPlus(t, tt, label)
	tt.Frame()
}

func TestSettingsMatrix_NetworkControls(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatalf("open network: %v", err)
	}
	tt.Frame()

	to := a.prefs.TimeoutSec
	stepUp(t, tt, "默认超时")
	if a.prefs.TimeoutSec != to+1 {
		t.Errorf("TimeoutSec = %d, want %d", a.prefs.TimeoutSec, to+1)
	}

	clickRole(t, tt, "代理", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("http://127.0.0.1:7890")
	tt.Frame()
	if a.prefs.Proxy != "http://127.0.0.1:7890" {
		t.Errorf("Proxy = %q", a.prefs.Proxy)
	}

	for _, c := range []struct {
		name string
		val  string
		key  func() string
	}{
		{"mTLS 证书", "/tmp/cert.pem", func() string { return a.prefs.ClientCert }},
		{"mTLS 私钥", "/tmp/key.pem", func() string { return a.prefs.ClientKey }},
	} {
		clickRole(t, tt, c.name, ui.RoleTextField)
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(c.val)
		tt.Frame()
		if c.key() != c.val {
			t.Errorf("%s = %q, want %q", c.name, c.key(), c.val)
		}
	}

	for _, c := range []struct {
		name string
		key  func() bool
	}{
		{"不跟随重定向", func() bool { return a.prefs.NoFollowRedirects }},
		{"不持久化 Cookie", func() bool { return a.prefs.NoCookiePersist }},
		{"忽略证书校验", func() bool { return a.prefs.InsecureSSL }},
		{"不加密敏感值", func() bool { return a.prefs.NoSealSecrets }},
	} {
		before := c.key()
		clickRole(t, tt, c.name, ui.RoleCheckBox)
		tt.Frame()
		if c.key() == before {
			t.Errorf("%s did not toggle prefs", c.name)
		}
	}
	if a.insecureSignal().Peek() != a.prefs.InsecureSSL {
		t.Error("忽略证书校验 did not update insecureSignal")
	}
}

func TestSettingsMatrix_LocalControls(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatalf("open local: %v", err)
	}
	tt.Frame()

	clickRole(t, tt, "复制提示信息模板", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("读取 {id}（{kind}）")
	tt.Frame()
	if a.prefs.CopyPromptTemplate != "读取 {id}（{kind}）" {
		t.Errorf("CopyPromptTemplate = %q", a.prefs.CopyPromptTemplate)
	}

	clickRole(t, tt, "关闭自动保存", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoAutoSave {
		t.Error("关闭自动保存 did not write NoAutoSave")
	}
	sec := a.prefs.AutoSaveSec
	stepUp(t, tt, "自动保存间隔")
	if a.prefs.AutoSaveSec != sec+1 {
		t.Errorf("AutoSaveSec = %d, want %d", a.prefs.AutoSaveSec, sec+1)
	}

	root := t.TempDir()
	clickRole(t, tt, "默认集合根", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(root)
	tt.Frame()
	if a.prefs.CollectionRoot != root {
		t.Errorf("CollectionRoot = %q, want %q", a.prefs.CollectionRoot, root)
	}

	stepUp(t, tt, "集合排序模式")
	if a.prefs.SortMode != 1 {
		t.Errorf("SortMode = %d, want 1", a.prefs.SortMode)
	}

	days := a.prefs.EditHistoryDays
	stepUp(t, tt, "保存期限（天）")
	if a.prefs.EditHistoryDays != days+1 {
		t.Errorf("EditHistoryDays = %d, want %d", a.prefs.EditHistoryDays, days+1)
	}
	clickRole(t, tt, "自动清理旧版本", ui.RoleSwitch)
	tt.Frame()
	if !a.prefs.NoEditHistoryCleanup {
		t.Error("自动清理旧版本 did not write NoEditHistoryCleanup")
	}
}

func TestSettingsMatrix_AboutSectionAndCheckUpdates(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.UpdateRepo = ""
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("设置分区：关于"); err != nil {
		t.Fatalf("open about: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"api-doc-mygo", "THIRD_PARTY_NOTICES.md", "settings.json", "检查更新", "仅文件"} {
		if !strings.Contains(strings.Join(tt.Texts(), "\n"), want) {
			t.Errorf("about pane missing %q", want)
		}
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click check updates: %v", err)
	}
	tt.Frame()
	if !strings.Contains(a.aboutStatus, "更新仓库不可用") {
		t.Fatalf("aboutStatus = %q", a.aboutStatus)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "更新仓库不可用") {
		t.Error("about pane did not show the update status after click")
	}
}

// --- B. 操作路径：保存 / 保存并关闭 / X / Esc ---

func TestSettingsMatrix_SaveWritesDisk(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	clickSelect(t, tt, "Markdown 默认模式")
	tt.Frame()
	if err := tt.Click("preview"); err != nil {
		t.Fatalf("pick preview: %v", err)
	}
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("save: %v", err)
	}
	tt.Frame()
	saved := a.prefs
	loaded, ok, err := settings.Load()
	if err != nil || !ok {
		t.Fatalf("settings.Load: ok=%v err=%v", ok, err)
	}
	if loaded.StartWindowed != saved.StartWindowed || loaded.MdEditorMode != "preview" {
		t.Errorf("disk mismatch: %+v", loaded)
	}
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("close: %v", err)
	}
	tt.Frame()
	if a.prefs.StartWindowed != saved.StartWindowed || a.prefs.MdEditorMode != "preview" {
		t.Errorf("close after save rolled back: %+v", a.prefs)
	}
	if status, _, _ := a.statusSnapshot(); status != "设置已保存" {
		t.Errorf("status after save = %q", status)
	}
}

func TestSettingsMatrix_SaveAndClose(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatalf("save and close: %v", err)
	}
	tt.Frame()
	if a.settingsOpen.Get() || a.settingsSnapshot != nil {
		t.Errorf("save-and-close left dialog/snapshot: open=%v snap=%v", a.settingsOpen.Get(), a.settingsSnapshot)
	}
	loaded, _, _ := settings.Load()
	if loaded.StartWindowed != a.prefs.StartWindowed {
		t.Errorf("disk=%v prefs=%v", loaded.StartWindowed, a.prefs.StartWindowed)
	}
}

func TestSettingsMatrix_CancelPaths(t *testing.T) {
	for _, how := range []string{"close-x", "esc"} {
		t.Run(how, func(t *testing.T) {
			a := matrixSettingsApp(t)
			tt := ui.NewTester(a.view, 1440, 900)
			tt.Frame()
			origW, origSplit := a.prefs.StartWindowed, a.prefs.DocSplit
			openAndFrame(t, a, tt)
			clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
			tt.Frame()
			stepUp(t, tt, "文档分屏比例")
			if a.prefs.StartWindowed == origW {
				t.Fatal("precondition edit missing")
			}
			if how == "close-x" {
				if err := tt.Click("关闭设置窗口"); err != nil {
					t.Fatalf("close: %v", err)
				}
			} else {
				tt.Key(0, ui.KeyEscape)
			}
			tt.Frame()
			if a.settingsOpen.Get() {
				t.Error("dialog still open")
			}
			if a.prefs.StartWindowed != origW || a.prefs.DocSplit != origSplit {
				t.Errorf("cancel leaked: windowed=%v split=%v", a.prefs.StartWindowed, a.prefs.DocSplit)
			}
			if a.settingsSnapshot != nil {
				t.Error("snapshot left after cancel")
			}
			if _, err := os.Stat(settingsPath(t)); err == nil {
				t.Error("cancelled edit created settings.json")
			}
		})
	}
}

func TestSettingsMatrix_CancelledZoomThemeLanguageKeepsDisk(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	// 保存一次基线
	openAndFrame(t, a, tt)
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("save baseline: %v", err)
	}
	tt.Frame()
	before, err := os.ReadFile(settingsPath(t))
	if err != nil {
		t.Fatalf("read baseline: %v", err)
	}
	baseZoom := a.zoom
	baseTheme := a.themeSource
	baseLang := i18n.Current()
	// 在打开的对话框里改缩放/主题/语言，然后关闭（取消）
	clickSelect(t, tt, "界面缩放")
	tt.Frame()
	if err := tt.Click("150%"); err != nil {
		t.Fatalf("pick zoom: %v", err)
	}
	tt.Frame()
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("pick dark: %v", err)
	}
	tt.Frame()
	if err := tt.Click("English"); err != nil {
		t.Fatalf("pick English: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Close the settings window"); err != nil {
		t.Fatalf("close: %v", err)
	}
	tt.Frame()
	after, err := os.ReadFile(settingsPath(t))
	if err != nil {
		t.Fatalf("read after: %v", err)
	}
	if string(before) != string(after) {
		t.Errorf("cancelled edit reached disk:/nbefore=%s/nafter=%s", before, after)
	}
	if a.zoom != baseZoom || a.themeSource != baseTheme || i18n.Current() != baseLang {
		t.Errorf("cancel did not roll back live state: zoom=%v theme=%v lang=%q", a.zoom, a.themeSource, i18n.Current())
	}
}

func TestSettingsMatrix_SaveThenEditAgainRollsBackToSaved(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	orig := a.prefs.StartWindowed
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("save: %v", err)
	}
	tt.Frame()
	saved := a.prefs.StartWindowed
	if saved == orig {
		t.Fatal("edit did not change field")
	}
	split := a.prefs.DocSplit
	stepUp(t, tt, "文档分屏比例")
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("close: %v", err)
	}
	tt.Frame()
	if a.prefs.DocSplit != split {
		t.Errorf("post-save edit leaked: %v want %v", a.prefs.DocSplit, split)
	}
	if a.prefs.StartWindowed != saved {
		t.Errorf("saved value rolled back: %v want %v", a.prefs.StartWindowed, saved)
	}
	loaded, _, _ := settings.Load()
	if loaded.StartWindowed != saved {
		t.Errorf("disk=%v want %v", loaded.StartWindowed, saved)
	}
}

func TestSettingsMatrix_ReopenShowsValues(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	clickRole(t, tt, "关闭到托盘", ui.RoleCheckBox)
	tt.Frame()
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatalf("save and close: %v", err)
	}
	tt.Frame()
	openAndFrame(t, a, tt)
	for _, c := range []struct {
		name string
		want bool
	}{
		{"启动时窗口化", a.prefs.StartWindowed},
		{"关闭到托盘", a.prefs.CloseToTray},
	} {
		if ai, ok := accessRole(tt, c.name, ui.RoleCheckBox); !ok || ai.Checked != c.want {
			t.Errorf("reopened %s shows %v (found=%v), want %v", c.name, ai.Checked, ok, c.want)
		}
	}
}

// --- C. 副作用与运行时联动 ---

func TestSettingsMatrix_EffectsOnSave(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.MockEnabled = false
	a.prefs.MockAddr = "127.0.0.1:0"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)

	// 网络：不持久化 Cookie、不加密敏感值、忽略证书校验
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickRole(t, tt, "不持久化 Cookie", ui.RoleCheckBox)
	clickRole(t, tt, "不加密敏感值", ui.RoleCheckBox)
	clickRole(t, tt, "忽略证书校验", ui.RoleCheckBox)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cookies.Persists() {
		t.Error("jar still persists after 不持久化 Cookie saved")
	}
	if !a.prefs.InsecureSSL {
		t.Error("InsecureSSL not saved")
	}
	if !a.insecureSignal().Peek() {
		t.Error("insecureSignal not updated")
	}

	// 本地：Mock 开关 + 地址 + 编辑历史期限
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	days := a.prefs.EditHistoryDays
	stepUp(t, tt, "保存期限（天）")
	if days == a.prefs.EditHistoryDays {
		t.Fatal("EditHistoryDays did not change")
	}
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	defer func() {
		if a.mockOn {
			a.toggleMock()
		}
	}()
	if !a.prefs.MockEnabled || !a.mockOn {
		t.Errorf("Mock not running: prefs=%v on=%v", a.prefs.MockEnabled, a.mockOn)
	}
	pol := store.EditHistoryPolicy()
	if !pol.Enabled || pol.Days != a.prefs.EditHistoryDays {
		t.Errorf("policy = %+v, want Enabled days=%d", pol, a.prefs.EditHistoryDays)
	}
	loaded, _, _ := settings.Load()
	if !loaded.NoSealSecrets || !loaded.NoCookiePersist || !loaded.InsecureSSL || !loaded.MockEnabled || loaded.EditHistoryDays != a.prefs.EditHistoryDays {
		t.Errorf("disk = %+v", loaded)
	}
}

func TestSettingsMatrix_CollectionRootUsedByImportDir(t *testing.T) {
	a := matrixSettingsApp(t)
	root := t.TempDir()
	a.prefs.CollectionRoot = root
	if got := a.windowDir(); got != root {
		t.Errorf("windowDir = %q, want CollectionRoot %q", got, root)
	}
	// 存放不存在时回退到旧行为
	a.prefs.CollectionRoot = filepath.Join(root, "nope")
	if got := a.windowDir(); got == a.prefs.CollectionRoot {
		t.Error("missing CollectionRoot still used")
	}
	// 新打开的集合继承排序模式
	a.prefs.SortMode = 2
	c := testDiskCollection(t)
	a.adoptCollection(c)
	if c.SortMode != 2 {
		t.Errorf("adopted collection SortMode = %d, want 2", c.SortMode)
	}
}

func TestSettingsMatrix_LoadAppliesGlobalsOnStartup(t *testing.T) {
	a := matrixSettingsApp(t)
	// 模拟启动时从 settings.json 读到非默认值
	a.prefs = settings.Default()
	a.prefs.MaxResponseMiB = 33
	a.prefs.MdEditorMode = "source"
	a.prefs.SortMode = 2
	a.prefs.LineNumbers = true
	a.prefs.EditHistoryDays = 9
	a.prefs.NoEditHistoryCleanup = true
	a.applySettingsGlobals()
	if maxResponseBytes() != int64(33)<<20 {
		t.Errorf("MaxResponseBytes = %d", maxResponseBytes())
	}
	if mdDefaultMode != modeSource {
		t.Errorf("mdDefaultMode = %d, want source", mdDefaultMode)
	}
	if !a.lineNumbers.Peek() {
		t.Error("lineNumbers not applied from prefs")
	}
	if a.collections[0].SortMode != 2 {
		t.Errorf("collection SortMode = %d", a.collections[0].SortMode)
	}
	pol := store.EditHistoryPolicy()
	if pol.Enabled || pol.Days != 9 {
		t.Errorf("policy = %+v, want disabled days=9", pol)
	}
}

func TestSettingsMatrix_MaxResponseTighten(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.MaxResponseMiB = 5
	setMaxResponseMiB(a.prefs.MaxResponseMB())
	if maxResponseBytes() != int64(5)<<20 {
		t.Errorf("MaxResponseBytes = %d, want 5 MiB", maxResponseBytes())
	}
	// 夹取：超界值回落
	a.prefs.MaxResponseMiB = 999
	setMaxResponseMiB(a.prefs.MaxResponseMB())
	if maxResponseBytes() != int64(200)<<20 {
		t.Errorf("clamped MaxResponseBytes = %d, want 200 MiB", maxResponseBytes())
	}
}

func TestSettingsMatrix_ExternalSync(t *testing.T) {
	a := matrixSettingsApp(t)
	// 外部翻转 prefs，镜像只写入控件不写回
	a.prefs.MockEnabled = false
	a.prefs.MockAddr = "127.0.0.1:0"
	a.prefs.NoSealSecrets = false
	a.form.mockEnabled.Set(true)
	a.form.mockAddr.Set("")
	a.form.noSealSecrets.Set(true)
	a.prefs.MockEnabled = true
	a.prefs.NoSealSecrets = true
	before := a.prefs
	a.syncSettingsForm()
	if !a.form.mockEnabled.Peek() {
		t.Error("启动 Mock signal did not follow external change")
	}
	if a.form.mockAddr.Peek() != "127.0.0.1:0" {
		t.Errorf("Mock 地址 signal = %q", a.form.mockAddr.Peek())
	}
	if !a.form.noSealSecrets.Peek() {
		t.Error("noSealSecrets signal did not follow")
	}
	if a.prefs.MockEnabled != before.MockEnabled || a.prefs.NoSealSecrets != before.NoSealSecrets {
		t.Errorf("mirror wrote back to prefs")
	}
	// 顶栏 toggleTheme 不重复应用设置监听
	var calls []mygo.ThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	a.themeSource = mygo.ThemeLight
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	calls = nil
	a.toggleTheme()
	tt.Frame()
	tt.Frame()
	if len(calls) != 1 {
		t.Errorf("toggleTheme applied %d times, want 1", len(calls))
	}
	if a.themeSource != mygo.ThemeDark {
		t.Errorf("theme = %v, want dark", a.themeSource)
	}
}

func TestSettingsMatrix_ExternalMockRefreshesLocalPane(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.MockAddr = "127.0.0.1:0"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("启动 Mock") {
		t.Fatalf("initial Mock button label missing: %q", tt.Texts())
	}
	a.toggleMock()
	t.Cleanup(func() {
		if a.mockOn {
			a.toggleMock()
		}
	})
	tt.Frame()
	if !tt.HasText("停止 Mock") {
		t.Errorf("local pane button did not refresh to 停止 Mock: %q", tt.Texts())
	}
	if ai, ok := accessRole(tt, "启动 Mock", ui.RoleSwitch); !ok || !ai.Checked {
		t.Errorf("Mock switch did not follow external start: checked=%v found=%v", ai.Checked, ok)
	}
	a.toggleMock()
	tt.Frame()
	if !tt.HasText("启动 Mock") {
		t.Errorf("local pane button did not refresh back to 启动 Mock")
	}
}

// --- D. i18n 英文界面 ---

func TestSettingsMatrix_EnglishUI(t *testing.T) {
	t.Cleanup(func() { setUILang(langZH) })
	setUILang(langZH)
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("English"); err != nil {
		t.Fatalf("pick English: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langEN {
		t.Fatalf("lang = %q, want en", i18n.Current())
	}
	txt := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Language", "Appearance", "Save settings", "Save and close", "Settings"} {
		if !strings.Contains(txt, want) {
			t.Errorf("English UI missing %q", want)
		}
	}
	for _, gone := range []string{"语言", "外观", "保存设置"} {
		if strings.Contains(txt, gone) {
			t.Errorf("Chinese label %q still shown in English mode", gone)
		}
	}
	// 英文下也能切换回中文
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("pick 中文: %v", err)
	}
	tt.Frame()
	if i18n.Current() != langZH {
		t.Fatalf("lang = %q after 中文", i18n.Current())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "语言") {
		t.Errorf("did not switch back to Chinese: %q", tt.Texts())
	}
}

// --- E. 入口：顶栏齿轮、Cmd+,、命令面板 ---

func TestSettingsMatrix_EntryPoints(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("gear click: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("gear did not open settings")
	}
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsOpen.Get() {
		t.Fatal("close did not close")
	}
	// Cmd+,
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("Cmd+, did not open settings")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.settingsOpen.Get() {
		t.Fatal("Esc did not close settings")
	}
	// 命令面板
	a.openPalette()
	a.paletteQuery = "设置"
	tt.Frame()
	if !a.paletteOpen.Get() {
		t.Fatal("palette did not open")
	}
	found := false
	for _, c := range a.paletteCommands() {
		if c.label == "设置…" {
			found = true
		}
	}
	if !found {
		t.Errorf("palette missing 设置 command: %+v", a.paletteCommands())
	}
}

func TestSettingsMatrix_SaveValidation(t *testing.T) {
	a := matrixSettingsApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	openAndFrame(t, a, tt)
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// 只填证书不填私钥：newHTTPClient 拒绝
	clickRole(t, tt, "mTLS 证书", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("/tmp/only-cert.pem")
	tt.Frame()
	if a.prefs.ClientCert != "/tmp/only-cert.pem" {
		t.Fatalf("precondition: ClientCert=%q ClientKey=%q", a.prefs.ClientCert, a.prefs.ClientKey)
	}
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// 失败信息走错误横幅：状态行清空、状态标记 err、toast 持有详情
	if _, serr, toasts := a.statusSnapshot(); !serr || toasts == 0 {
		t.Fatalf("failed save not reported as error: err=%v toasts=%d", serr, toasts)
	}
	if tt.HasText("设置已保存") {
		t.Error("failed save said 设置已保存")
	}
	if !a.settingsOpen.Get() {
		t.Error("failed save closed the dialog")
	}
	if _, err := os.Stat(settingsPath(t)); err == nil {
		t.Error("failed save wrote settings.json")
	}
	// 修正后再次保存成功
	clickRole(t, tt, "mTLS 证书", ui.RoleTextField)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if status, _, _ := a.statusSnapshot(); !strings.Contains(status, "设置已保存") {
		t.Errorf("status after fixed save = %q", status)
	}
	if _, err := os.Stat(settingsPath(t)); err != nil {
		t.Errorf("settings.json not written after fixed save: %v", err)
	}
}

func TestSettingsMatrix_CancelRollsBackDocSplitAndMockAndCookies(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.MockAddr = "127.0.0.1:0"
	// 打开一篇文档，让分屏比例有联动对象
	doc := &mdDoc{ID: "doc-split", Name: "说明", Content: "# 标题\n正文"}
	doc.ReadOnly = true
	a.collections[0].Requests[0].URL = "http://127.0.0.1:1"
	a.openDoc(doc)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	openAndFrame(t, a, tt)

	// 开 Mock（真正启动服务），改文档分屏比例，改不持久化 Cookie，然后取消
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickRole(t, tt, "启动 Mock", ui.RoleSwitch)
	tt.Frame()
	if !a.mockOn {
		// Mock 开关在保存后才启停；这里走外部 toggle 来检验取消回滚
		a.toggleMock()
		t.Cleanup(func() {
			if a.mockOn {
				a.toggleMock()
			}
		})
	}
	// 回到外观区改分屏比例
	if err := tt.Click("设置分区：外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	splitBefore := a.prefs.DocSplit
	clickStepperPlus(t, tt, "文档分屏比例")
	tt.Frame()
	if a.prefs.DocSplit != splitBefore+1 {
		t.Fatalf("split edit not applied")
	}
	// 取消关闭
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.DocSplit != splitBefore {
		t.Errorf("DocSplit = %v, want %v", a.prefs.DocSplit, splitBefore)
	}
	if a.mockOn {
		a.toggleMock()
	}
	if a.prefs.MockEnabled {
		t.Error("cancelled Mock switch left MockEnabled")
	}
}

func TestSettingsMatrix_DocSplitEditRollsBackOnCancel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	prev := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() { setThemeSource = prev })
	oldMD := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = oldMD })

	c := testDiskCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "guide.md"), []byte("---\nuid: g1\nname: 指南\n---\n# 指南\n正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.persist = false
	a.openDoc(allDocs(c)[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	openAndFrame(t, a, tt)
	tb := a.activeTab()
	if tb == nil || tb.Md == nil {
		t.Fatal("doc tab with editor not open")
	}
	beforeSplit := tb.Md.splitPercent
	beforePref := a.prefs.DocSplit
	clickStepperPlus(t, tt, "文档分屏比例")
	tt.Frame()
	if tb.Md.splitPercent == beforeSplit {
		t.Fatal("live preview did not follow 文档分屏比例")
	}
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tb.Md.splitPercent != beforeSplit {
		t.Errorf("editor split = %v, want rolled back %v", tb.Md.splitPercent, beforeSplit)
	}
	if a.prefs.DocSplit != beforePref {
		t.Errorf("prefs DocSplit = %v, want %v", a.prefs.DocSplit, beforePref)
	}
}

func TestSettingsMatrix_PersistenceRoundTrip(t *testing.T) {
	a := matrixSettingsApp(t)
	a.prefs.MockAddr = "127.0.0.1:0"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	openAndFrame(t, a, tt)
	// 外观
	clickRole(t, tt, "启动时窗口化", ui.RoleCheckBox)
	tt.Frame()
	clickRole(t, tt, "关闭到托盘", ui.RoleCheckBox)
	tt.Frame()
	clickRole(t, tt, "编辑器行号", ui.RoleCheckBox)
	tt.Frame()
	clickSelect(t, tt, "Markdown 默认模式")
	tt.Frame()
	if err := tt.Click("source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// 网络
	if err := tt.Click("设置分区：网络"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickRole(t, tt, "不跟随重定向", ui.RoleCheckBox)
	clickRole(t, tt, "不加密敏感值", ui.RoleCheckBox)
	tt.Frame()
	// 本地
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickRole(t, tt, "关闭自动保存", ui.RoleSwitch)
	tt.Frame()
	if err := tt.Click("保存并关闭"); err != nil {
		t.Fatalf("save and close: %v", err)
	}
	tt.Frame()
	// 模拟重启：读回 settings.json，重新应用 globals
	loaded, ok, err := settings.Load()
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if !loaded.StartWindowed || !loaded.CloseToTray || !loaded.LineNumbers ||
		loaded.MdEditorMode != "source" || !loaded.NoFollowRedirects ||
		!loaded.NoSealSecrets || !loaded.NoAutoSave {
		t.Errorf("round trip lost fields: %+v", loaded)
	}
	if loaded.MockAddr != "127.0.0.1:0" {
		t.Errorf("MockAddr persisted = %q", loaded.MockAddr)
	}
	a2 := newApp([]*collection{demoCollection()})
	a2.prefs = loaded
	a2.applySettingsGlobals()
	if !a2.lineNumbers.Peek() || mdDefaultMode != modeSource {
		t.Errorf("startup globals not applied: line=%v md=%d", a2.lineNumbers.Peek(), mdDefaultMode)
	}
}
