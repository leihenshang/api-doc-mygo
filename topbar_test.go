package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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

// Settings exposes the appearance switch and reports the launch-time title
// bar mode instead of pretending it can change it at runtime.
func TestSettingsThemeAndTitlebarMode(t *testing.T) {
	old := setThemeSource
	var calls []mygo.ThemeSource
	setThemeSource = func(s mygo.ThemeSource) { calls = append(calls, s) }
	t.Cleanup(func() { setThemeSource = old })

	a := testApp()
	a.themeSource = mygo.ThemeLight
	a.titlebarMode = "hidden"
	tt := ui.NewTester(a.view, 1120, 760)

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if !tt.HasText("设置") || !tt.HasText("顶栏") {
		t.Errorf("settings dialog texts = %q", tt.Texts())
	}
	if !tt.HasText("融合（-titlebar hidden）") {
		t.Errorf("title bar mode not reported: %q", tt.Texts())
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
