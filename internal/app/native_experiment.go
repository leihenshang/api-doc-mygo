package app

// Native desktop experiments: SVG icons, a system tray icon and a fused
// title bar. MyGo's UI widgets draw SVG directly, but Window.SetIcon and
// TrayOptions.Icon take PNG bytes, so the SVG has to be rasterized first.
// The rasterizer is mygo's own ui.SVG.Image, which keeps this a pure-Go
// experiment with no external image tooling at runtime.

import (
	"api-doc-mygo/internal/channel"
	"bytes"
	_ "embed"
	"image/png"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// wailsAPISVG is copied verbatim from the Wails client's design/icon.
//
//go:embed resources/wails-api.svg
var wailsAPISVG []byte

// drawnAPISVG is a fallback drawn here if the exported SVG cannot be parsed.
//
//go:embed resources/api-drawn.svg
var drawnAPISVG []byte

// parseIconSVG parses an exported SVG, retrying without the XML doctype and
// editor-only attributes that Wails/Figma exports carry. MyGo's SVG parser
// handles paths and fills but not DTD declarations.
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

// appIconPNG rasterizes the best available SVG to square PNG bytes.
func appIconPNG(size int) ([]byte, error) {
	s, err := parseIconSVG(wailsAPISVG)
	if err != nil {
		s, err = parseIconSVG(drawnAPISVG)
		if err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, s.Image(size, size, nil)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// toggleTray creates or removes the notification-area icon at runtime.
func (a *app) toggleTray() {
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
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      channel.InstanceID(),
		Icon:    icon,
		ToolTip: appBrand + " " + appVersion,
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.win.Show() }},
			{Label: "启动 / 停止 Mock", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleMock() }},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}),
	})
	if err != nil {
		a.setStatus(T("托盘图标创建失败：")+err.Error(), true)
		return
	}
	a.tray = tray
	a.setStatus(T("托盘图标已添加"), false)
}

// startMaximized follows the persisted StartWindowed preference: the desktop
// client starts maximized unless the user explicitly asks for a window.
func (a *app) startMaximized() bool { return !a.prefs.StartWindowed }

// handleWindowClose implements 关闭到托盘. Without a tray there is nothing to
// restore, so the close proceeds instead of trapping the user in a hidden app.
func (a *app) handleWindowClose(e *mygo.CloseEvent) {
	if e == nil || !a.prefs.CloseToTray {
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
		a.win.Hide()
	}
	a.setStatus(T("已隐藏到托盘；从托盘菜单恢复"), false)
}

func (a *app) shutdown() {
	a.stopFileWatch()
	a.prefs.SidebarWidth = a.sidebarWidth
	a.saveSettings()
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.mock != nil {
		_ = a.mock.Close()
	}
	a.closeSyncIndexes()
}

// installWindowIcon applies the same rasterized SVG to the window/taskbar.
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
