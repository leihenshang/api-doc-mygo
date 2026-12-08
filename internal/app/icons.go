package app

import (
	"api-doc-mygo/internal/iconbutton"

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
)

// appIcon is the mark the task bar and the tray show, drawn in the top bar in
// its own colors rather than as a tinted glyph. It is parsed once from the same
// artwork installWindowIcon rasterizes, with the same fallback.
var appIcon = func() *ui.SVG {
	if s, err := parseIconSVG(wailsAPISVG); err == nil {
		return s
	}
	if s, err := parseIconSVG(drawnAPISVG); err == nil {
		return s
	}
	return nil
}()
