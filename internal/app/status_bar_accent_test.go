package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// accentPixels counts the pixels inside r drawn in the accent (allowing for
// anti-aliasing): the MCP status dot and the primary buttons use it.
func accentPixels(tt *ui.Tester, r ui.Rect) int {
	img := tt.Image()
	n := 0
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			c := img.RGBAAt(x, y)
			if c.R < 70 && c.G > 90 && c.G < 150 && c.B > 170 {
				n++
			}
		}
	}
	return n
}

// The MCP dot and the 发送 button keep their accent when the window is not the
// focused one. MyGo fades the theme's Accent to InactiveAccent (#71717a gray)
// by default; applyUIFont clears InactiveAccent so the app's fixed accent
// stays. The old behavior would paint both gray.
func TestStatusDotAndSendKeepAccentWithoutFocus(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[0])
	a.mcpOn = true
	a.refreshStatusView()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	tt.Frame()

	check := func(state string) {
		t.Helper()
		img := tt.Image()
		send := mustAccess(t, tt, "发送")
		r, g, b := visColorAt(img, send.Bounds.X+send.Bounds.W/2, send.Bounds.Y+send.Bounds.H/2)
		if r > 70 || g < 90 || g > 150 || b < 170 {
			t.Errorf("%s: 发送 background = (%d,%d,%d), want the accent blue (0,120,212)", state, r, g, b)
		}
		mcp := mustAccess(t, tt, "MCP")
		if n := accentPixels(tt, mcp.Bounds); n == 0 {
			t.Errorf("%s: MCP dot shows no accent pixels, want the accent blue", state)
		}
	}

	check("focused")
	tt.SetWindowActive(false)
	tt.Frame()
	tt.Frame()
	check("unfocused")
	tt.SetWindowActive(true)
	tt.Frame()
	check("focused again")
}
