package app

// 集合树的方法色标、文档徽标与行尾更多按钮。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// openPath is a variable so tests can observe the target without launching a
// file manager.
// methodColor maps a method to the desktop client's method palette, paired
// for light and dark. RGB avoids parsing hex strings on every frame.
func methodColor(method string, dark bool) ui.Color {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET":
		if dark {
			return ui.RGB(0x36, 0xad, 0x6a)
		}
		return ui.RGB(0x18, 0xa0, 0x58)
	case "POST":
		if dark {
			return ui.RGB(0x40, 0x98, 0xfc)
		}
		return ui.RGB(0x20, 0x80, 0xf0)
	case "PUT":
		if dark {
			return ui.RGB(0xf2, 0xc9, 0x7d)
		}
		return ui.RGB(0xf0, 0xa0, 0x20)
	case "DELETE":
		if dark {
			return ui.RGB(0xe8, 0x80, 0x80)
		}
		return ui.RGB(0xd0, 0x30, 0x50)
	case "PATCH":
		if dark {
			return ui.RGB(0xb9, 0x8a, 0xff)
		}
		return ui.RGB(0x8a, 0x2b, 0xe2)
	case "GRPC":
		if dark {
			return ui.RGB(0x48, 0xc2, 0xd6)
		}
		return ui.RGB(0x0e, 0x94, 0xa8)
	}
	return ui.RGB(0x8a, 0x91, 0x99)
}

// methodTag is the fixed column the method and the MD badge share, so request
// and document names line up in the tree.
func methodTag(c *ui.Context, method string, kind ...string) {
	if len(kind) > 0 && kind[0] == "grpc" {
		ui.Text(c, "GRPC").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x7c, 0x3a, 0xed))
		return
	}
	if len(kind) > 0 && kind[0] == "sse" {
		ui.Text(c, "SSE").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x0e, 0x74, 0x90))
		return
	}
	if len(kind) > 0 && kind[0] == "websocket" {
		ui.Text(c, "WS").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x0f, 0x76, 0x6e))
		return
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		m = "GET"
	}
	ui.Text(c, m).FontSize(12.5).MinWidth(34).SingleLine().TextColor(methodColor(m, c.Theme().Dark))
}

func docTag(c *ui.Context) {
	ui.Text(c, "MD").FontSize(12.5).FontWeight(500).MinWidth(34).TextColor(ui.RGB(0x00, 0x78, 0xd4))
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
func rowMoreButton(c *ui.Context, label string, open *bool, menu func(*ui.Menu)) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(appTreeRowActionWidth).Height(appTreeRowActionWidth).
		Padding(1).Radius(t.Radius).Shrink(0)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconMore).FontSize(11).TextColor(t.TextMuted)
	})
	// End-aligned so the panel opens under the button's right edge: the tree
	// sits at the window's left, so a start-aligned menu would reach past the
	// sidebar into the request pane.
	return b.PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{
		At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Open: open,
	})
}

// rowGearButton is the local test harness's settings icon, drawn right of the
// "···" on collection and folder rows. Clicking it opens the right-hand drawer;
// it is deliberately not part of any menu.
func rowGearButton(c *ui.Context, label string, run func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(appTreeRowActionWidth).Height(appTreeRowActionWidth).
		Padding(1).Radius(t.Radius).Shrink(0).
		Tooltip(label)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconGear).FontSize(11).TextColor(t.TextMuted)
	})
	if b.Clicked() && run != nil {
		run()
	}
	return b
}
