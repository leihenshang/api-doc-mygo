package app

// 设置弹窗：外壳、分区导航与通用布局 helper。

import (
	"github.com/egoist/mygo/ui"
)

// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
// settingsSectionLabels are the six areas, in the order a.settingsSection
// indexes them.
// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
// settingsSectionLabels are the four areas, in the order a.settingsSection
// indexes them. MCP is not one: it has its own panel, opened from the status
// bar, because everything in it takes effect on the spot rather than on this
// dialog's 保存.
// 同步不再有全局页：它是每个集合的事，入口在底栏总览与集合概览的「同步设置」。
var settingsSectionLabels = []string{"外观", "网络", "本地", "关于"}

// settingsNavIcons are the marks of the five navigation items, in the same order
// as settingsSectionLabels: the shapes the design draws, stroked in currentColor
// so they take the item's text color (accent text on the chosen chip).
var settingsNavIcons = []*ui.SVG{
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M7 6.5h.01M10 6.5h.01"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`)),
}

// settingsDialog is the five-area shell: appearance, network, local, sync and
// about. MCP lives in its own panel — its changes apply on the spot, so it has
// no place in a dialog with a 保存 button.
//
// It is its own window, not appModal's: the design draws the settings dialog as
// a 960x760 landscape window with a 46 DIP title band, a 148 DIP navigation, a
// 54 DIP footer and a content area padded 16/20. appModal's 720 width is shared
// by every other dialog, and at 720 the same content reads as a tall strip.
//
// Three bands: a title with the close cross (ui设计/01 §7.1: every dialog has
// one), a body of a flat navigation column whose chosen item is the accent, a
// hairline, and the scrolling section, then a footer of just the two actions.
// The cross only closes; 完成 stays the primary exit.
func (a *app) settingsDialog(c *ui.Context) {
	// The design measures this window's frame in the window's own DIPs. mygo
	// scales everything in the view by the app's content zoom, so the frame is
	// asked for in layout units — design size over the zoom — and lands on the
	// design's 960x760, 148 navigation and 16/20 padding at any zoom. The
	// section content is left unscaled, so the zoom still enlarges what the
	// reader reads.
	frame := func(v float32) float32 {
		if a.zoom <= 0 {
			return v
		}
		return v / a.zoom
	}
	ui.Modal(c, &a.settingsOpen, func() {
		t := c.Theme()
		// Title band with the "设置" heading centred across it.
		ui.Row(c).Height(frame(appSettingsTitleBar)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("设置")).Bold().FontSize(appSettingsTitleSize).Grow(1)
			if dialogCloseButton(c, T("关闭设置窗口")) {
				a.settingsOpen = false
			}
		})
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			// 148 DIP navigation: no background of its own, the chosen item is a
			// solid accent chip, and a hairline separates it from the content.
			ui.Column(c).Width(frame(148)).Padding(0, frame(8)).Gap(2).Children(func() {
				for i, label := range settingsSectionLabels {
					i, label := i, label
					// Left aligned, not the base's centered text: a menu reads
					// as a list.
					b := ui.ButtonBase(c).Label(T("设置分区：")+T(label)).Height(appControlHeight).
						Padding(0, frame(8)).Radius(appControlRadius).Gap(8).Justify(ui.Start)
					sel := a.settingsSection == i
					if sel {
						b.Background(t.Accent)
					}
					b.Children(func() {
						col := t.Text
						if sel {
							col = t.AccentText
						}
						ui.Icon(c, settingsNavIcons[i]).Size(frame(15), frame(15)).TextColor(col).Shrink(0)
						ui.Text(c, T(label)).FontSize(12.5).TextColor(col)
					})
					if b.Clicked() {
						a.settingsSection = i
					}
				}
			})
			ui.Box(c).Width(frame(1)).Background(t.Border)
			// The content is padded 16/20 and takes whatever the title band and
			// the footer leave — the panel now has no vertical padding and no
			// gaps, so those two bands are all it gives up. It is bounded rather
			// than given a height: with a bound the scroll cuts a section taller
			// than the window, while a height would stand a short section at the
			// top of a box sized by a formula.
			panelH := frame(760)
			if _, winH := c.Size(); winH > 0 {
				panelH = min(panelH, winH-t.Space(10))
			}
			bodyH := panelH - frame(appSettingsTitleBar) - frame(appSettingsFooter)
			scroll := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Padding(frame(16), frame(20))
			if bodyH > 0 {
				scroll = scroll.MaxHeight(bodyH)
			}
			scroll.Children(func() {
				switch a.settingsSection {
				case 0:
					a.settingsAppearance(c)
				case 1:
					a.settingsNetwork(c)
				case 2:
					a.settingsLocal(c)
				case 3:
					a.settingsAbout(c)
				}
			})
		})
		// 54 DIP footer: no rule, no status line, just the two actions.
		ui.Row(c).Height(frame(appSettingsFooter)).AlignItems(ui.Center).Justify(ui.End).Padding(0, frame(14)).Gap(8).Children(func() {
			if controlButton(c, T("保存"), T("保存设置")).Clicked() {
				a.saveSettings()
				if client, err := newHTTPClient(clientOptions(a.prefs)); err == nil {
					a.client = client
				}
				a.setStatus(T("设置已保存"), false)
			}
			if controlPrimaryButton(c, T("完成"), T("关闭设置")).Clicked() {
				a.settingsOpen = false
			}
		})
	}).Width(frame(960)).Height(frame(760)).
		// The three bands are flush in the design: the title band, the body and
		// the footer each run edge to edge, with no gutter above or below and no
		// gap between them. mygo's modal pads 20 all round and spaces its
		// children 12; the horizontal 20 stays, because the content column is
		// measured from it, and the rest goes back to the bands.
		Padding(0, 20).Gap(0)
}

// settingsStack is a section's column: the page head and its groups, spaced the
// 14 DIP the design gives between them.
func settingsStack(c *ui.Context, body func()) {
	// 10 rather than 14: the title and footer bands grew, and the section has to
	// keep one screen at 1120x760. The tighter stack pays back ~12 DIP of that.
	ui.Column(c).Gap(10).Children(body)
}

// settingsPage is the section's head: a 16 DIP title over an 11.5 DIP muted
// subtitle, which is what tells the six areas apart at a glance.
func settingsPage(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, subtitle).FontSize(11.5).TextColor(t.TextMuted)
	})
}

// settingsGroupBg is the band behind a group title: the design's .group>h3 uses
// a pale blue-grey in the light theme and a deep one in the dark, so the band
// reads as a level rather than as a bright patch on a dark page. mygo has no
// token for it, which is why it is a function of the theme rather than a
// constant.
func settingsGroupBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#242b3a")
	}
	return ui.Hex("#eef2f8")
}

// settingsGroup is one titled group: a pale band holding a 3x14 accent bar and
// a 14 DIP bold title, then the body 12 DIP below. The band is the level
// signal — a bare title with only the bar was rejected in the first round.
func settingsGroup(c *ui.Context, title string, body func()) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(5, 10).Radius(appControlRadius).
			Background(settingsGroupBg(t)).Children(func() {
			ui.Box(c).Width(3).Height(14).Radius(2).Background(t.Accent)
			ui.Text(c, title).FontSize(14).Bold()
		})
		body()
	})
}

// settingsGrid lays two field columns side by side: mygo has no CSS grid, so two
// growing columns with MinWidth(0) stand in for it.
func settingsGrid(c *ui.Context, left, right func()) {
	ui.Row(c).Gap(18).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(left)
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(right)
	})
}

// settingsField is one label and the control under it, 4 DIP apart. The label is
// small and muted so the values, not the labels, carry the page.
func settingsField(c *ui.Context, label string, ctl func()) {
	t := c.Theme()
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ctl()
	})
}

// settingsCheckRow puts check boxes side by side in one row: the design lists
// them two across, which is also what keeps the appearance section on one
// screen.
func settingsCheckRow(c *ui.Context, boxes ...func()) {
	ui.Row(c).Gap(10).Children(func() {
		for _, box := range boxes {
			ui.Column(c).Grow(1).MinWidth(0).Children(box)
		}
	})
}

// settingsNote is a muted help line under a group.
func settingsNote(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(11).TextColor(c.Theme().TextMuted)
}

// settingsUnits puts a field's unit beside its stepper, as "20 秒" reads.
func settingsUnits(c *ui.Context, unit string) {
	if unit == "" {
		return
	}
	ui.Text(c, unit).FontSize(11).TextColor(c.Theme().TextMuted)
}

// settingsInfoRow is one key/value line of the about page: a 64 DIP muted key
// and whatever the value draws.
func settingsInfoRow(c *ui.Context, key string, value func()) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, key).Width(64).Shrink(0).FontSize(11).TextColor(t.TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Children(value)
	})
}
