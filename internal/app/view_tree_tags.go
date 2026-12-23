package app

// 集合树的方法色标、文档徽标与行尾更多按钮。

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// methodColor maps a method to the desktop client's method palette, paired
// for light and dark. RGB avoids parsing hex strings on every frame.
func methodColor(method string, dark bool) s.Color {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET":
		if dark {
			return s.RGB(0x36, 0xad, 0x6a)
		}
		return s.RGB(0x18, 0xa0, 0x58)
	case "POST":
		if dark {
			return s.RGB(0x40, 0x98, 0xfc)
		}
		return s.RGB(0x20, 0x80, 0xf0)
	case "PUT":
		if dark {
			return s.RGB(0xf2, 0xc9, 0x7d)
		}
		return s.RGB(0xf0, 0xa0, 0x20)
	case "DELETE":
		if dark {
			return s.RGB(0xe8, 0x80, 0x80)
		}
		return s.RGB(0xd0, 0x30, 0x50)
	case "PATCH":
		if dark {
			return s.RGB(0xb9, 0x8a, 0xff)
		}
		return s.RGB(0x8a, 0x2b, 0xe2)
	case "GRPC":
		if dark {
			return s.RGB(0x48, 0xc2, 0xd6)
		}
		return s.RGB(0x0e, 0x94, 0xa8)
	}
	return s.RGB(0x8a, 0x91, 0x99)
}

// methodTag is the fixed column the method and the MD badge share, so request
// and document names line up in the tree.
func methodTag(method string, kind ...string) {
	c := ui.Current()
	_ = c
	if len(kind) > 0 && kind[0] == "grpc" {
		ui.Text("GRPC").Style(s.FontSize(12.5), s.FontWeight(500), s.MinWidth(34), s.SingleLine(true), s.TextColor(s.RGB(0x7c, 0x3a, 0xed)))
		return
	}
	if len(kind) > 0 && kind[0] == "sse" {
		ui.Text("SSE").Style(s.FontSize(12.5), s.FontWeight(500), s.MinWidth(34), s.SingleLine(true), s.TextColor(s.RGB(0x0e, 0x74, 0x90)))
		return
	}
	if len(kind) > 0 && kind[0] == "websocket" {
		ui.Text("WS").Style(s.FontSize(12.5), s.FontWeight(500), s.MinWidth(34), s.SingleLine(true), s.TextColor(s.RGB(0x0f, 0x76, 0x6e)))
		return
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		m = "GET"
	}
	// TODO(mygo 1.0): .TextColor(methodColor(m, c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(m).Style(s.FontSize(12.5), s.MinWidth(34), s.SingleLine(true), s.TextColor(methodColor(m, c.Theme().Dark)))
}

func docTag() {
	ui.Text("MD").Style(s.FontSize(12.5), s.FontWeight(500), s.MinWidth(34), s.TextColor(s.RGB(0x00, 0x78, 0xd4)))
}

// rowMoreButton is the compact "···" that opens a row's menu. It has no border
// or permanent background: it sits in the row and shows a chip while hovered.
//
// The menu is the window's own popover (PopoverMenuButton), not the system's,
// for one reason: the popover writes whether it is showing back into open. The
// row needs that bit to keep the button visible and the row lit while the menu
// is up, since the pointer leaves the row on its way into the menu. A system
// menu reports nothing, which is what forced the old "always drawn, never
// hidden" compromise.
//
// open is read at build time and written back by the button; callers own where
// it lives (app.treeMenuOpen) because the row's background needs the same bit.
func rowMoreButton(label string, open *ui.Signal[bool], menu func(*ui.Menu)) ui.Element {
	c := ui.Current()
	_ = c
	t := c.Theme()
	b := ui.ButtonBase().Label(label).Style(s.Width(appTreeRowActionWidth), s.Height(appTreeRowActionWidth), s.Padding(1), s.Radius(t.Radius), s.NoShrink(true))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	// End-aligned so the panel opens under the button's right edge: the tree
	// sits at the window's left, so a start-aligned menu would reach past the
	// sidebar into the request pane.
	// Each row's menu owns its open state: a map of bools on the app could not
	// drive a popover's signal, and the row's own button is what opens it.
	return b.PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Side: ui.SideBottom, Align: s.End}, Open: open,
	})
}

// rowGearButton is the local test harness's settings icon, drawn right of the
// "···" on collection and folder rows. Clicking it opens the right-hand drawer;
// it is deliberately not part of any menu.
func rowGearButton(label string, run func()) ui.Element {
	c := ui.Current()
	_ = c
	t := c.Theme()
	b := ui.ButtonBase().Label(label).Style(s.Width(appTreeRowActionWidth), s.Height(appTreeRowActionWidth), s.Padding(1), s.Radius(t.Radius), s.NoShrink(true)).
		Tooltip(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconGear).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
	return b
}
