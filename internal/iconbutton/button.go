// Package iconbutton builds compact buttons with SVG icons.
package iconbutton

import "github.com/egoist/mygo/ui"

// Button builds a themed, compact button showing an SVG icon. The label names
// it for assistive technology and for tests.
func Button(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(26).Padding(4).Radius(t.Radius).Background(t.Surface).Border(1, t.Border)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(13).TextColor(t.Text)
	})
	return b
}
