package app

// Native desktop integration: window and tray icons, and a fused title bar.
// MyGo's SVG rasterizer mangles the multi-path artwork the desktop client
// ships (its blue and green marks come out recoloured), so both channels
// embed the pre-rendered PNGs the Wails client already produces instead:
// Chromium bakes the colours and the 8-10% breathing room in once, and the
// window/tray code only rescales them.

import (
	"api-doc-mygo/internal/channel"
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"log"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

// appIconPNGSrc is the release artwork (blue), 1024×1024, and appIconDevPNGSrc
// the green development variant (200×200), so the two installed builds tell
// themselves apart on a task bar.
//
//go:embed resources/app-icon.png
var appIconPNGSrc []byte

//go:embed resources/app-icon-dev.png
var appIconDevPNGSrc []byte

// drawnAPISVG is a fallback drawn here if the embedded PNGs cannot be decoded.
//
//go:embed resources/api-drawn.svg
var drawnAPISVG []byte

// parseIconSVG parses an exported SVG, retrying without the XML doctype and
// editor-only attributes that Figma exports carry. MyGo's SVG parser handles
// paths and fills but not DTD declarations.
func parseIconSVG(data []byte) (*ui.SVG, error) {
	if s, err := ui.ParseSVG(data); err == nil {
		return s, nil
	}
	return ui.ParseSVG(cleanSVG(data))
}

func cleanSVG(data []byte) []byte {
	s := string(data)
	if i := strings.Index(s, "<!DOCTYPE"); i >= 0 {
		if j := strings.Index(s[i:], ">"); j >= 0 {
			s = s[:i] + s[i+j+1:]
		}
	}
	for _, attr := range []string{" t=\"", " p-id=\""} {
		for {
			i := strings.Index(s, attr)
			if i < 0 {
				break
			}
			j := strings.Index(s[i+len(attr):], "\"")
			if j < 0 {
				break
			}
			s = s[:i] + s[i+len(attr)+j+1:]
		}
	}
	return []byte(s)
}

// appIconPNG returns the channel's icon as square PNG bytes of the requested
// side. The source PNG already carries the padding the desktop client's icon
// pipeline bakes in, so the task-bar mark reads the same size as the Wails
// build's. The dev source is only 200×200: Windows' icon API refuses images
// over 256, and upscaling past the source only blurs it, so a larger request
// is capped at the source's own side.
func appIconPNG(size int) ([]byte, error) {
	src := appIconPNGSrc
	if channel.IsDev() {
		src = appIconDevPNGSrc
	}
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		// Fall back to the self-drawn mark rather than shipping no icon.
		s, serr := parseIconSVG(drawnAPISVG)
		if serr != nil {
			return nil, err
		}
		return pngEncode(s.Image(size, size, nil))
	}
	b := img.Bounds()
	side := size
	if side > b.Dx() {
		side = b.Dx()
	}
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return pngEncode(dst)
}

func pngEncode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// toggleTray creates or removes the notification-area icon at runtime.
func (a *app) toggleTray() {
	defer a.bumpSettingsAction()
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
		a.setStatus(T("托盘图标已移除"), false)
		return
	}
	icon, err := appIconPNG(32)
	if err != nil {
		a.setStatus(T("托盘图标生成失败：")+err.Error(), true)
		return
	}
	opts := mygo.TrayOptions{
		ID:   channel.InstanceID(),
		Icon: icon,
		Menu: a.trayMenu(),
	}
	// Linux panels draw the StatusNotifierItem tooltip as a bubble under the
	// context menu, covering its last item and pushing the menu away from the
	// icon; keep the hover tip on the other platforms only.
	if runtime.GOOS != "linux" {
		opts.ToolTip = appBrand + " " + appVersion
	}
	tray, err := mygo.NewTray(opts)
	if err != nil {
		a.setStatus(T("托盘图标创建失败：")+err.Error(), true)
		return
	}
	// A menu alone answers only right-clicks on Windows and suppresses
	// activation on Linux. Listening for clicks makes the icon restore the
	// window on double-click (or a single click on panels that use Activate)
	// while the menu stays available on right-click.
	tray.OnClick(func() { a.restoreWindow() })
	a.tray = tray
	a.setStatus(T("托盘图标已添加"), false)
}

func (a *app) trayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.restoreWindow() }},
		{Label: "启动 / 停止 Mock", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleMock() }},
		mygo.Separator(),
		{Label: T("退出"), Role: mygo.RoleQuit},
	})
}

// restoreWindow brings the window back from the tray with the maximized state
// it had when it was hidden: GTK and Windows can unmaximize on Hide/Show.
func (a *app) restoreWindow() {
	if a.win == nil {
		return
	}
	a.restoreWindowWith(a.win.Show, a.win.Maximize)
}

func (a *app) restoreWindowWith(show, maximize func()) {
	maximized := a.trayMaximized
	a.trayMaximized = false
	show()
	if maximized {
		maximize()
		a.winMaximized.Set(true)
	}
}

// startMaximized follows the persisted StartWindowed preference: the desktop
// client starts maximized unless the user explicitly asks for a window.
func (a *app) startMaximized() bool { return !a.prefs.StartWindowed }

// handleWindowClose implements 关闭到托盘. Without a tray there is nothing to
// restore, so the close proceeds instead of trapping the user in a hidden app.
// A quit must also close: preventing it cancels App.Quit altogether.
func (a *app) handleWindowClose(e *mygo.CloseEvent) {
	if e == nil || e.Quitting || !a.prefs.CloseToTray {
		return
	}
	if a.tray == nil {
		a.toggleTray()
	}
	if a.tray == nil {
		return
	}
	e.PreventDefault()
	if a.win != nil {
		a.trayMaximized = a.win.IsMaximized()
		a.win.Hide()
	}
	a.setStatus(T("已隐藏到托盘；双击托盘图标或从托盘菜单恢复"), false)
}

func (a *app) shutdown() {
	// A load test still sending would keep its goroutines and connections
	// alive after the window is gone, so stop it before the queues drain.
	a.cancelLoadtest()
	// Let queued history and transfer writes finish before the files they
	// touch are torn down: a half-written history line or export would look
	// like corruption on the next start.
	a.historyJobs.Wait()
	a.transferJobs.Wait()
	a.stopFileWatch()
	a.prefs.SidebarWidth = a.sidebarWidth()
	// saveSettings only marks the debounce; quitting must not race it.
	a.saveSettings()
	a.flushSettingsNow()
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.mock != nil {
		_ = a.mock.Close()
	}
	a.closeSyncIndexes()
}

// installWindowIcon applies the channel's PNG to the window/taskbar.
func installWindowIcon(w *mygo.Window) {
	icon, err := appIconPNG(256)
	if err != nil {
		log.Println("window icon:", err)
		return
	}
	if err := w.SetIcon(icon); err != nil {
		log.Println("window icon:", err)
	}
}
