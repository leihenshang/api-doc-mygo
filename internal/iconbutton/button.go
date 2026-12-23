// Package iconbutton builds compact buttons with SVG icons.
package iconbutton

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Button builds a themed, compact button showing an SVG icon. The label names
	// it for assistive technology and for tests.
)

func Button(icon *ui.SVG, label string) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	b := ui.ButtonBase().Label(label).Style(s.Width(26), s.Padding(4), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
	})
	return b
}
