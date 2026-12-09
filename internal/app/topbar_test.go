package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The top bar was cut 15% (55 → 46.75), raised 5% (→ 49.0875) and then cut a
// further 10% (→ 44.17875); its row keeps AlignItems(Center), so every control
// stays on the band's vertical midline instead of hugging the top edge, and
// nothing spills into the tab strip below.
func TestTopbarHeightAndVerticalCentering(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	const want = 44.17875 // 55 × 0.85 × 1.05 × 0.9
	if d := appToolbarHeight - want; d > 0.01 || d < -0.01 {
		t.Fatalf("appToolbarHeight = %v, want %v", appToolbarHeight, want)
	}

	barH := appToolbarHeight * a.zoom
	mid := barH / 2
	var centres []float32
	// 设置 moved to the bottom of the activity rail, so it is deliberately not
	// in this list; the row is chips + 分栏 + 主题.
	for _, name := range []string{"切换集合", "环境设置", "打开命令面板", "分栏", "深色模式"} {
		ai, ok := tt.Access(name)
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
	if tabs, ok := tt.Access("标签：概览"); ok {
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
		ai, ok := tt.Access(name)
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
	if err := tt.ChooseMenuItem("第二个集合"); err != nil {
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

// The settings gear left the top bar for the bottom of the activity rail. It
// must sit under 集合/工具 in the same column, hug the window's bottom edge,
// and still open the same dialog; the top bar must no longer carry one.
func TestSettingsGearOnActivityRailBottom(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	gear, ok := tt.Access("设置")
	if !ok {
		t.Fatal("settings gear not found")
	}
	col, ok := tt.Access("集合")
	if !ok {
		t.Fatal("activity rail 集合 button not found")
	}

	// Same column: the gear is centred on the rail, not somewhere in the bar.
	gx, cx := gear.Bounds.X+gear.Bounds.W/2, col.Bounds.X+col.Bounds.W/2
	if d := gx - cx; d > 0.6 || d < -0.6 {
		t.Errorf("gear centre X %.1f, rail centre X %.1f: not in the rail column", gx, cx)
	}
	// Below the two rail actions.
	if gear.Bounds.Y <= col.Bounds.Y+col.Bounds.H {
		t.Errorf("gear Y %.1f is not below the 集合 button (ends %.1f)", gear.Bounds.Y, col.Bounds.Y+col.Bounds.H)
	}
	// Pinned to the rail's lower edge. The rail ends where the status bar
	// starts, so the status bar's own action row gives that edge without
	// hard-coding a window height or the bar's metrics.
	status, ok := tt.Access("请求历史")
	if !ok {
		t.Fatal("status bar action not found")
	}
	railBottom := status.Bounds.Y // the status bar's top edge
	if gap := railBottom - (gear.Bounds.Y + gear.Bounds.H); gap > 12*a.zoom || gap < 0 {
		t.Errorf("gear ends %.1f DIP above the rail bottom (want 0..%.1f): not pinned", gap, 12*a.zoom)
	}

	// The top bar no longer holds it: the bar owns the area above the rail.
	barH := appToolbarHeight * a.zoom
	if gear.Bounds.Y+gear.Bounds.H <= barH {
		t.Error("gear is still inside the top bar")
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click gear: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen {
		t.Fatal("gear did not open the settings dialog")
	}
	if !tt.HasText("界面缩放") {
		t.Errorf("settings dialog contents changed: %q", tt.Texts())
	}
}

// With the gear gone from the top bar, the two remaining icons take the right
// edge: 分栏 sits immediately left of 主题, 主题 is the rightmost control, and
// nothing is left behind where the gear used to be.
func TestTopbarIconsShiftRightAfterGearMove(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	split, ok := tt.Access("分栏")
	if !ok {
		t.Fatal("分栏 icon missing")
	}
	themeName := "深色模式"
	if a.themeSource == mygo.ThemeDark {
		themeName = "浅色模式"
	}
	theme, ok := tt.Access(themeName)
	if !ok {
		t.Fatalf("%q icon missing", themeName)
	}

	if theme.Bounds.X <= split.Bounds.X {
		t.Errorf("theme icon X %.1f is not right of 分栏 X %.1f", theme.Bounds.X, split.Bounds.X)
	}
	// Flush right: the only space left is the bar's own right padding (6 DIP),
	// which is what a full row of icons would leave too. A leftover slot for
	// the removed button would be a whole 30 DIP button plus its gap wider.
	winRight := float32(1120) // the tester's width, in the units Bounds uses
	if rightGap := winRight - (theme.Bounds.X + theme.Bounds.W); rightGap > 8*a.zoom {
		t.Errorf("theme icon leaves %.1f DIP to the right edge, want ≤ %.1f", rightGap, 8*a.zoom)
	}
	// The only 设置 control left is in the rail (left of the tree).
	if gear, ok := tt.Access("设置"); ok && gear.Bounds.X > appActivityWidth*a.zoom {
		t.Errorf("a 设置 button is still outside the rail at X %.1f", gear.Bounds.X)
	}
}
