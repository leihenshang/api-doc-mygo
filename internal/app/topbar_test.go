package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The top bar is 46 DIPs tall, sharing the height with the frameless title bar
// so the window buttons stay in the same band; its row keeps AlignItems(Center),
// so every control stays on the band's vertical midline instead of hugging the
// top edge, and nothing spills into the tab strip below.
func TestTopbarHeightAndVerticalCentering(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	const want = 46.0
	if d := appToolbarHeight - want; d > 0.01 || d < -0.01 {
		t.Fatalf("appToolbarHeight = %v, want %v", appToolbarHeight, want)
	}

	barH := appToolbarHeight * a.zoom
	mid := barH / 2
	var centres []float32
	// The bar is chips + 设置 + 分栏 + 主题; every control shares the midline.
	for _, name := range []string{"切换集合", "环境设置", "打开命令面板", "设置", "分栏", "深色模式"} {
		ai, ok := tt.AccessNamed(name)
		if !ok {
			t.Errorf("%q not found in the top bar", name)
			continue
		}
		cy := ai.Bounds.Y + ai.Bounds.H/2
		centres = append(centres, cy)
		// The row has a 1 DIP bottom border, so the optical centre sits half a
		// DIP above the frame's midpoint; anything past 1 DIP means the row
		// stopped centring and the tall icons (33.0) started riding high.
		if d := cy - mid; d > 1 || d < -1 {
			t.Errorf("%q centre %.1f, bar centre %.1f (diff %.1f)", name, cy, mid, d)
		}
		if ai.Bounds.Y < -0.5 || ai.Bounds.Y+ai.Bounds.H > barH+0.5 {
			t.Errorf("%q escapes the bar: %+v (barH %.1f)", name, ai.Bounds, barH)
		}
	}
	// The 27.7 DIP chips and the 33.0 DIP icon buttons are two different
	// heights: centring means they still share one midline, not that they are
	// flush at the top.
	for i := 1; i < len(centres); i++ {
		if d := centres[i] - centres[0]; d > 0.3 || d < -0.3 {
			t.Errorf("top bar controls do not share a midline: %v", centres)
			break
		}
	}

	// The tab strip must start at or below the bar: a shorter bar may never
	// overlap the row it sits on.
	if tabs, ok := tt.AccessNamed("标签：概览"); ok {
		if tabs.Bounds.Y < barH-1 {
			t.Errorf("tab strip Y %.1f overlaps the %.1f tall bar", tabs.Bounds.Y, barH)
		}
	}
}

// The collection/environment chips and the search field are 90% of a dialog
// control's height: at the full appControlHeight they out-weighed the labels
// next to them and made the bar read tall. They must shrink together, stay on
// the bar's midline, and leave a dialog field at the old size untouched.
func TestTopbarChipsAreDecimallyShorter(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	if d := appTopbarChipHeight - appControlHeight*0.9; d > 0.01 || d < -0.01 {
		t.Fatalf("appTopbarChipHeight = %v, want %v", appTopbarChipHeight, appControlHeight*0.9)
	}

	// The frame of Height(h) is h plus the theme's button padding, the same
	// amount for all three, so compare their frames to each other.
	var heights []float32
	for _, name := range []string{"切换集合", "环境设置", "打开命令面板"} {
		ai, ok := tt.AccessNamed(name)
		if !ok {
			t.Errorf("%q not found", name)
			continue
		}
		heights = append(heights, ai.Bounds.H)
		cy := ai.Bounds.Y + ai.Bounds.H/2
		if d := cy - appToolbarHeight*a.zoom/2; d > 1.5 || d < -1.5 {
			t.Errorf("%q centre %.1f is off the bar's midline", name, cy)
		}
	}
	if len(heights) != 3 {
		t.Fatalf("chips found = %d, want 3", len(heights))
	}
	for i := 1; i < len(heights); i++ {
		if d := heights[i] - heights[0]; d > 0.2 || d < -0.2 {
			t.Errorf("chip heights differ: %v", heights)
		}
	}
	// A 10% cut on 28 plus its frame padding lands well under the old frame
	// (30.8 DIP at zoom 1); anything at or above it means the constant was not
	// threaded through.
	if got := heights[0] / a.zoom; got >= appControlFrame-0.2 {
		t.Errorf("chip frame %.2f DIP is not shorter than a dialog control's %.2f", got, appControlFrame)
	}
}

// The collection chip switches the active root, and the search chip opens the
// command palette with requests, documents and commands.
func TestTopbarCollectionChipAndPalette(t *testing.T) {
	first := demoCollection()
	second := demoCollection()
	second.Name = "第二个集合"
	special := newRequest()
	special.Name = "第二集合请求"
	special.ID = "special.yml"
	second.Requests = append(second.Requests, special)

	a := newApp([]*collection{first, second})
	a.openRequest(first.Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)

	if a.currentCollection() != first {
		t.Fatalf("first root should be active")
	}
	if err := tt.Click("切换集合"); err != nil {
		t.Fatalf("open collection menu: %v", err)
	}
	if err := chooseMenuItem(tt, "第二个集合"); err != nil {
		t.Fatalf("choose second collection: %v", err)
	}
	if a.currentCollection() != second {
		t.Fatalf("active collection did not change: %+v", a.currentCollection())
	}
	tt.Frame()
	if !tt.HasText("第二个集合") {
		t.Errorf("top bar should show the new root: %q", tt.Texts())
	}

	if err := tt.Click("打开命令面板"); err != nil {
		t.Fatalf("open palette: %v", err)
	}
	if !tt.HasText("命令") {
		t.Fatalf("palette missing: %q", tt.Texts())
	}
	if err := tt.Click("命令搜索"); err != nil {
		t.Fatalf("focus palette search: %v", err)
	}
	tt.Type("第二集合")
	if err := tt.Click("打开：第二集合请求"); err != nil {
		t.Fatalf("open request from palette: %v", err)
	}
	if a.activeCol != 1 || a.activeTab() == nil || a.activeTab().Req.Name != "第二集合请求" {
		t.Fatalf("palette did not open the request: active=%d tab=%+v", a.activeCol, a.activeTab())
	}
}

// The settings dialog shows the zoom choice and reflects the app's zoom.
func TestSettingsZoomOption(t *testing.T) {
	a := testApp()
	if zoomLabel(a.zoom) != "110%" {
		t.Fatalf("default zoom label = %q, want 110%%", zoomLabel(a.zoom))
	}
	a.zoom = 1.25
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if !tt.HasText("界面缩放") {
		t.Errorf("zoom setting missing: %q", tt.Texts())
	}
	if !tt.HasText("125%") {
		t.Errorf("selected zoom not shown: %q", tt.Texts())
	}
	if zoomValue("80%") != 0.8 || zoomValue("200%") != 2 || zoomValue("90%") != 0.9 {
		t.Errorf("zoomValue mapping is wrong")
	}
	if zoomLabel(0.82) != "80%" || zoomLabel(1.26) != "125%" || zoomLabel(0.95) != "90%" {
		t.Errorf("zoomLabel nearest match is wrong")
	}
}

// Settings exposes the appearance switch and applies the theme in place.
// The launch-time title bar mode is no longer reported there: the signed-off
// design dropped that section, so the dialog claims nothing about the title bar.
func TestSettingsThemeSwitch(t *testing.T) {
	old := setThemeSource
	var calls []mygo.ThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	t.Cleanup(func() { setThemeSource = old })

	a := testApp()
	a.themeSource = mygo.ThemeLight
	tt := ui.NewTester(a.view, 1120, 760)

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if !tt.HasText("设置") || !tt.HasText("跟随系统") {
		t.Errorf("settings dialog texts = %q", tt.Texts())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("choose dark appearance: %v", err)
	}
	if a.themeSource != mygo.ThemeDark {
		t.Fatalf("theme = %q, want dark", a.themeSource)
	}
	if len(calls) != 1 || calls[0] != mygo.ThemeDark {
		t.Errorf("theme source calls = %v", calls)
	}
}

// The settings gear sits in the top bar, immediately left of 分栏, and opens
// the same dialog. The activity rail no longer carries one.
func TestSettingsGearOnTopbar(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	gear, ok := tt.AccessNamed("设置")
	if !ok {
		t.Fatal("settings gear not found")
	}
	split, ok := tt.AccessNamed("分栏")
	if !ok {
		t.Fatal("分栏 icon not found")
	}
	// Both are in the top bar and the gear precedes the view toggle.
	barH := appToolbarHeight * a.zoom
	if gear.Bounds.Y < -0.5 || gear.Bounds.Y+gear.Bounds.H > barH+0.5 {
		t.Errorf("gear escapes the top bar: %+v (barH %.1f)", gear.Bounds, barH)
	}
	if gear.Bounds.X >= split.Bounds.X {
		t.Errorf("gear X %.1f is not left of 分栏 X %.1f", gear.Bounds.X, split.Bounds.X)
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click gear: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("gear did not open the settings dialog")
	}
	if !tt.HasText("界面缩放") {
		t.Errorf("settings dialog contents changed: %q", tt.Texts())
	}
}

// The right end of the bar reads 设置 → 分栏 → 主题, with 主题 flush against
// the window's right padding. Nothing is left pinned to the activity rail.
func TestTopbarIconsShiftRightAfterGearMove(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	gear, ok := tt.AccessNamed("设置")
	if !ok {
		t.Fatal("设置 icon missing")
	}
	split, ok := tt.AccessNamed("分栏")
	if !ok {
		t.Fatal("分栏 icon missing")
	}
	themeName := "深色模式"
	if a.themeSource == mygo.ThemeDark {
		themeName = "浅色模式"
	}
	theme, ok := tt.AccessNamed(themeName)
	if !ok {
		t.Fatalf("%q icon missing", themeName)
	}

	if split.Bounds.X <= gear.Bounds.X {
		t.Errorf("分栏 icon X %.1f is not right of 设置 X %.1f", split.Bounds.X, gear.Bounds.X)
	}
	if theme.Bounds.X <= split.Bounds.X {
		t.Errorf("theme icon X %.1f is not right of 分栏 X %.1f", theme.Bounds.X, split.Bounds.X)
	}
	min, ok := tt.AccessNamed("最小化窗口")
	if !ok {
		t.Fatal("最小化窗口 button missing")
	}
	max, ok := tt.AccessNamed("最大化窗口")
	if !ok {
		t.Fatal("最大化窗口 button missing")
	}
	closeBtn, ok := tt.AccessNamed("关闭窗口")
	if !ok {
		t.Fatal("关闭窗口 button missing")
	}
	if min.Bounds.X <= theme.Bounds.X || max.Bounds.X <= min.Bounds.X || closeBtn.Bounds.X <= max.Bounds.X {
		t.Errorf("window buttons not right of theme in order: theme %.1f min %.1f max %.1f close %.1f",
			theme.Bounds.X, min.Bounds.X, max.Bounds.X, closeBtn.Bounds.X)
	}
	// Flush right: the only space left is the bar's own right padding.
	winRight := float32(1120) // the tester's width, in the units Bounds uses
	if rightGap := winRight - (closeBtn.Bounds.X + closeBtn.Bounds.W); rightGap > 8*a.zoom {
		t.Errorf("close button leaves %.1f DIP to the right edge, want ≤ %.1f", rightGap, 8*a.zoom)
	}
}

func TestTopbarWindowButtonsToggleRestoreIcon(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	has := func(name string) bool { _, ok := tt.AccessNamed(name); return ok }
	if !has("最大化窗口") {
		t.Fatal("windowed window should show the maximize control")
	}
	// Clicking without a live window is a no-op rather than a panic.
	if err := tt.Click("最小化窗口"); err != nil {
		t.Fatalf("click minimize: %v", err)
	}
	a.winMaximized.Set(true)
	tt.Frame()
	if !has("还原窗口") || has("最大化窗口") {
		t.Fatal("maximized window should swap the maximize control for restore")
	}
	a.winMaximized.Set(false)
	tt.Frame()
	if !has("最大化窗口") {
		t.Fatal("restored window should show the maximize control again")
	}
}

// The collection chip's menu separates the icon-bearing actions from the
// open and recent collections, and 清除最近打开 clears the recent list.
func TestCollectionChipMenuClearRecent(t *testing.T) {
	a := testApp()
	a.prefs.RecentCollections = []string{"/tmp/recent-one", "/tmp/recent-two"}
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)

	if err := tt.Click("切换集合"); err != nil {
		t.Fatalf("open collection menu: %v", err)
	}
	// The active root uses a check icon in the icon column, not a check-box
	// gutter that would misalign the icons and widen the menu.
	if _, ok := accessRole(tt, "示例集合", ui.RoleMenuItemCheckBox); ok {
		t.Error("active collection should not reserve a check-box gutter")
	}
	if _, ok := accessRole(tt, "示例集合", ui.RoleMenuItem); !ok {
		t.Error("active collection item missing")
	}
	groups := menuGroups(menuLabels(tt))
	want := [][]string{
		{"示例集合"},
		{"最近：recent-one", "最近：recent-two"},
		{"打开集合…", "关闭当前集合", "清除最近打开"},
	}
	if len(groups) != len(want) {
		t.Fatalf("menu groups = %v, want %v", groups, want)
	}
	for i := range want {
		if strings.Join(groups[i], ",") != strings.Join(want[i], ",") {
			t.Errorf("menu group %d = %v, want %v", i, groups[i], want[i])
		}
	}
	if err := chooseMenuItem(tt, "清除最近打开"); err != nil {
		t.Fatalf("choose clear recent: %v", err)
	}
	if len(a.prefs.RecentCollections) != 0 {
		t.Errorf("recent collections = %v, want empty", a.prefs.RecentCollections)
	}

	if err := tt.Click("切换集合"); err != nil {
		t.Fatalf("reopen collection menu: %v", err)
	}
	groups = menuGroups(menuLabels(tt))
	if len(groups) != 2 || strings.Join(groups[1], ",") != "打开集合…,关闭当前集合,清除最近打开" {
		t.Fatalf("menu after clearing = %v, want open collections and the three actions", groups)
	}
	for _, r := range menuRows(tt) {
		if r.name == "清除最近打开" && !r.disabled {
			t.Error("清除最近打开 should be disabled when there are no recent entries")
		}
	}
}
