package app

import (
	"bytes"
	"image/png"
	"testing"

	"api-doc-mygo/internal/channel"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func checkPNGIcon(t *testing.T, data []byte, want int) {
	t.Helper()
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("icon is not PNG: %x", data[:min(8, len(data))])
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode icon PNG: %v", err)
	}
	if img.Bounds().Dx() != want || img.Bounds().Dy() != want {
		t.Fatalf("icon size = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), want, want)
	}
	// A blank icon would still be a valid PNG; make sure geometry was drawn.
	drawn := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0 {
				drawn++
			}
		}
	}
	if drawn == 0 {
		t.Fatal("icon PNG is fully transparent")
	}
}

func TestAppIconPNGDecodes(t *testing.T) {
	if _, err := png.Decode(bytes.NewReader(appIconPNGSrc)); err != nil {
		t.Fatalf("release icon PNG is not decodable: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(appIconDevPNGSrc)); err != nil {
		t.Fatalf("dev icon PNG is not decodable: %v", err)
	}
}

func TestSelfDrawnSVGIsUsable(t *testing.T) {
	s, err := parseIconSVG(drawnAPISVG)
	if err != nil {
		t.Fatalf("parse self-drawn SVG: %v", err)
	}
	w, h := s.Size()
	if w <= 0 || h <= 0 {
		t.Fatalf("drawn SVG has no size: %vx%v", w, h)
	}
}

func TestWindowAndTrayIconPNG(t *testing.T) {
	// Pin the release channel: other tests switch the process-wide channel,
	// and the release source is the 1024 one whose sizes this test asserts.
	channel.Detect("api-doc-mygo")
	for _, size := range []int{32, 256} {
		data, err := appIconPNG(size)
		if err != nil {
			t.Fatalf("rasterize %dpx icon: %v", size, err)
		}
		checkPNGIcon(t, data, size)
	}
}

// The dev channel's icon comes from the smaller pre-rendered PNG the desktop
// client ships: a 256 request is capped at the source's own side instead of
// being upscaled, and the mark must still be a valid non-blank PNG.
func TestDevChannelIconPNG(t *testing.T) {
	t.Setenv("API_DOC_MYGO_CHANNEL", "dev")
	channel.Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	defer channel.Detect("api-doc-mygo")
	data, err := appIconPNG(256)
	if err != nil {
		t.Fatalf("dev icon: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode dev icon: %v", err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 200 {
		t.Fatalf("dev icon = %v, want 200x200 (source size)", img.Bounds())
	}
}

func TestTitleBarFusionOption(t *testing.T) {
	hidden := appWindowOptions("hidden", nil)
	// The bar takes the toolbar's own height rather than a number of its own, so
	// the window buttons and the icons in the row share one band whatever that
	// height is.
	if hidden.TitleBarStyle != mygo.TitleBarHidden || hidden.TitleBarHeight != appToolbarTitleHeight || !hidden.HideWindowButtons {
		t.Errorf("hidden title bar: %q height %d hide=%v", hidden.TitleBarStyle, hidden.TitleBarHeight, hidden.HideWindowButtons)
	}
	normal := appWindowOptions("default", nil)
	if normal.TitleBarStyle != mygo.TitleBarDefault {
		t.Errorf("default title bar: %q", normal.TitleBarStyle)
	}
}

func TestWindowStartAndClosePolicy(t *testing.T) {
	a := testApp()
	a.prefs.StartWindowed = false
	if !a.startMaximized() {
		t.Fatal("default policy should start maximized")
	}
	a.prefs.StartWindowed = true
	if a.startMaximized() {
		t.Fatal("windowed preference should not maximize")
	}
	a.prefs.CloseToTray = false
	e := &mygo.CloseEvent{}
	a.handleWindowClose(e)
	if e.DefaultPrevented() {
		t.Fatal("close without tray preference should proceed")
	}
}

func TestWindowClosePolicyAllowsQuit(t *testing.T) {
	a := testApp()
	a.prefs.CloseToTray = true
	e := &mygo.CloseEvent{Quitting: true}
	a.handleWindowClose(e)
	if e.DefaultPrevented() {
		t.Fatal("quitting must not be intercepted by 关闭到托盘")
	}
}

func TestTrayMenuQuitAndMockToggle(t *testing.T) {
	a := testApp()
	items := a.trayMenu().Items()
	if len(items) != 4 {
		t.Fatalf("tray menu has %d items, want 4", len(items))
	}
	if items[0].Label != "显示主窗口" || items[1].Label != "启动 / 停止 Mock" {
		t.Errorf("tray menu labels = %q, %q", items[0].Label, items[1].Label)
	}
	if items[3].Label != "退出" || items[3].Role != mygo.RoleQuit {
		t.Errorf("quit item = label %q role %q, want 退出/%s", items[3].Label, items[3].Role, mygo.RoleQuit)
	}

	// Bind an ephemeral port so this test never collides with other tests
	// that use the default 2027 mock address.
	a.prefs.MockAddr = "127.0.0.1:0"
	a.toggleMock()
	t.Cleanup(func() {
		if a.mockOn {
			a.toggleMock()
		}
	})
	if !a.mockOn || !a.prefs.MockEnabled {
		t.Fatal("Mock did not start")
	}
	items[1].Click(items[1], nil)
	if a.mockOn || a.prefs.MockEnabled {
		t.Error("tray menu Mock item did not stop the service")
	}
}

func TestRestoreWindowKeepsMaximizedState(t *testing.T) {
	a := testApp()
	a.trayMaximized = true
	shown, maximized := 0, 0
	a.restoreWindowWith(func() { shown++ }, func() { maximized++ })
	if shown != 1 || maximized != 1 {
		t.Fatalf("maximized restore: shown=%d maximized=%d", shown, maximized)
	}
	if a.trayMaximized {
		t.Error("restore should clear the remembered state")
	}
	a.restoreWindowWith(func() { shown++ }, func() { maximized++ })
	if shown != 2 || maximized != 1 {
		t.Fatalf("windowed restore: shown=%d maximized=%d", shown, maximized)
	}
}

// 窗口模式（有真实窗口且未最大化）时整窗描一圈边线，最大化后收起，且覆盖层
// 不挡住界面点击。
func TestWindowedFrameOutline(t *testing.T) {
	a := testApp()
	a.win = &mygo.Window{}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	frame, ok := tt.Find(T("窗口边框"))
	if !ok {
		t.Fatal("windowed mode should draw the frame outline")
	}
	if frame.W < 900 || frame.H < 600 {
		t.Errorf("frame outline too small: %+v", frame)
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click through outline: %v", err)
	}
	tt.Frame()
	if !a.settingsOpen.Get() {
		t.Fatal("click through outline did not reach the toolbar")
	}
	a.winMaximized.Set(true)
	tt.Frame()
	if _, ok := tt.Find(T("窗口边框")); ok {
		t.Error("maximized window should drop the frame outline")
	}
}

// 窗口边框覆盖层铺满整窗，滚轮也必须能落到它下面的滚动区（beta.19 前它截获了
// 滚轮，app 曾靠 IgnoreInput 绕开；beta.20 #4957 让纯装饰盒不再吞滚轮，这条
// 用例守住覆盖层本身不带 IgnoreInput 也能滚）。用真实窗口状态复现：长文档
// 打开后，在预览区滚一格，滚动位置必须前进。
func TestWindowedFrameOutlinePassesWheel(t *testing.T) {
	c := testDiskCollection(t)
	if _, err := createDoc(c, "", "长文档"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	d := allDocs(c)[0]
	d.Content = longMDDoc()
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	a.win = &mygo.Window{}
	a.openDoc(allDocs(c)[0])
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	outline, ok := tt.Find(T("窗口边框"))
	if !ok {
		t.Fatal("windowed mode should draw the frame outline")
	}
	if outline.W != 1280 || outline.H != 820 {
		t.Fatalf("frame outline = %vx%v, want it over the whole window", outline.W, outline.H)
	}
	tb := a.activeTab()
	if tb.Md == nil || tb.Md.previewScroll.MaxY() <= 0 {
		t.Fatal("preview has nothing to scroll")
	}
	tt.Wheel(ui.Point{X: 800, Y: 400}, 0, 120, false, 0)
	tt.Frame()
	tt.Frame()
	if tb.Md.previewScroll.Y() <= 0 {
		t.Fatal("wheel over the framed window did not scroll the preview")
	}
}
