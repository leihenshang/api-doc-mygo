package app

import (
	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/iconbutton"
	"image"

	"github.com/egoist/mygo/ui"
)

// Icon aliases keep the existing view code readable while the SVG assets live
// with the button component in internal/iconbutton.
var (
	iconPlus     = iconbutton.Plus
	iconMinus    = iconbutton.Minus
	iconClose    = iconbutton.Close
	iconHelp     = iconbutton.Help
	iconMore     = iconbutton.More
	iconChevron  = iconbutton.Chevron
	iconBrand    = iconbutton.Brand
	iconClock    = iconbutton.Clock
	iconCode     = iconbutton.Code
	iconFolder   = iconbutton.Folder
	iconGear     = iconbutton.Gear
	iconGlobe    = iconbutton.Globe
	iconLayers   = iconbutton.Layers
	iconMoon     = iconbutton.Moon
	iconSearch   = iconbutton.Search
	iconSort     = iconbutton.Sort
	iconSun      = iconbutton.Sun
	iconCopy     = iconbutton.Copy
	iconFormat   = iconbutton.Format
	iconTrash    = iconbutton.Trash
	iconCookie   = iconbutton.Cookie
	iconServer   = iconbutton.Server
	iconPlug     = iconbutton.Plug
	iconSplit    = iconbutton.Split
	iconTransfer = iconbutton.Transfer
	iconConvert  = iconbutton.Convert
	iconPull     = iconbutton.Pull
	iconPush     = iconbutton.Push
	iconShuffle  = iconbutton.Shuffle
	iconWrench   = iconbutton.Wrench
	iconCloud    = iconbutton.Cloud
)

// Window control glyphs: the same thin round-capped line style as the
// top bar's own icons so the three buttons read as part of that row rather
// than as GTK's heavier symbolic set.
var (
	iconWinMinimize = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M3 12h18"/></svg>`))
	iconWinMaximize = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="16" height="16" rx="2.5"/></svg>`))
	iconWinRestore  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="8" width="12" height="12" rx="2"/><path d="M8 8V6a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2"/></svg>`))
	iconWinClose    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M4 4l16 16M20 4L4 20"/></svg>`))
)

// iconDot is the accent-colored dot marking the active collection in the menu,
// sharing the icon column with the menu's other actions instead of the text
// check mark gutter mygo reserves for Checked items.
var iconDot = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="12" r="4.5"/></svg>`))

// iconRefresh is the arrow-circle of the project list's refresh button in the
// sync binding form (no iconbutton asset draws one).
var iconRefresh = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 1 0-2.4 5.7"/><path d="M20 4v7h-7"/></svg>`))

// appIcon is the mark the task bar and the tray show, drawn in the top bar in
// its own colors rather than as a tinted glyph. It decodes the channel's
// pre-rendered PNG (blue release / green dev); when that fails the self-drawn
// SVG takes over, as in installWindowIcon.
var appIcon = func() *ui.Bitmap {
	src := appIconPNGSrc
	if channel.IsDev() {
		src = appIconDevPNGSrc
	}
	if b, err := ui.DecodeBitmapScaled(src, 64); err == nil {
		return b
	}
	if s, err := parseIconSVG(drawnAPISVG); err == nil {
		if b, err := ui.DecodeBitmapScaled(pngMust(s.Image(64, 64, nil)), 64); err == nil {
			return b
		}
	}
	return nil
}()

// pngMust PNG-encodes an image for DecodeBitmapScaled; the fallback mark is
// tiny and static, so an encode error simply yields a nil icon.
func pngMust(img image.Image) []byte {
	data, err := pngEncode(img)
	if err != nil {
		return nil
	}
	return data
}
