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
	iconPull     = iconbutton.Pull
	iconPush     = iconbutton.Push
	iconShuffle  = iconbutton.Shuffle
)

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
