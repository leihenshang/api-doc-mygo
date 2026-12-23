package app

// 设置弹窗：外壳、分区导航与通用布局 helper。

import (
	"github.com/egoist/mygo/style"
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
// settingsSectionLabels are the four areas, in the order a.settingsSection
// indexes them. MCP is not one: it has its own panel, opened from the status
// bar, because everything in it takes effect on the spot rather than on this
// dialog's 保存.
// 同步不再有全局页：它是每个集合的事，入口在底栏总览与集合概览的「同步设置」。
var settingsSectionLabels = []string{"外观", "网络", "本地", "关于"}

// settingsNavIcons are the marks of the navigation items, in the same order
// as settingsSectionLabels: the shapes the design draws, stroked in currentColor
// so they take the item's text color (accent text on the chosen chip).
var settingsNavIcons = []*ui.SVG{
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M7 6.5h.01M10 6.5h.01"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`)),
}

// settingsDialog is the four-area shell: appearance, network, local and about.
// MCP lives in its own panel — its changes apply on the spot, so it has no
// place in a dialog with a 保存 button. Sync has no global page either: it is
// per collection, reached from the overview and the collection scope.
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
// settingsSectionSignal is the section the dialog shows, as a signal so the
// navigation chip, its label colour and the section body all follow a click:
// the view runs once, so a plain int read there could never change again. The
// plain field stays the source of truth for the rest of the app, and is seeded
// from it the first time the signal is made.
func (a *app) settingsSectionSignal() *ui.Signal[int] {
	if a.settingsSectionSig == nil {
		a.settingsSectionSig = ui.NewSignal(a.settingsSection)
	}
	return a.settingsSectionSig
}

// setSettingsSection switches the dialog's section from a handler.
func (a *app) setSettingsSection(i int) {
	a.settingsSection = i
	a.settingsSectionSignal().Set(i)
}

func (a *app) settingsDialog() {
	// The design measures this window's frame in the window's own DIPs. mygo
	// scales everything in the view by the app's content zoom, so the frame is
	// asked for in layout units — design size over the zoom — and lands on the
	// design's 960x760, 148 navigation and 16/20 padding at any zoom. The
	// section content is left unscaled, so the zoom still enlarges what the
	// reader reads.
	c := ui.Current()
	_ = c
	frame := func(v float32) float32 {
		if a.zoom <= 0 {
			return v
		}
		return v / a.zoom
	}
	// TODO(mygo 1.0): .Width(frame(960)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(frame(760)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Style(style.Width(frame(960)), style.Height(frame(760)), style.Padding(0, 20), style.Gap(0))
		t := c.Theme()
		// The section the dialog shows, as a signal: the navigation chip, the
		// section body and the pane it builds all follow it.
		section := a.settingsSectionSignal()
		// Title band with the "设置" heading centred across it.
		// TODO(mygo 1.0): .Height(frame(appSettingsTitleBar)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Height(frame(appSettingsTitleBar)), style.Align(style.Center)).Children(func() {
			ui.Text(T("设置")).Style(style.FontWeight(style.Bold), style.FontSize(appSettingsTitleSize), style.Grow(1))
			dialogCloseButton(T("关闭设置窗口"), func() {
				a.closeSettings()
			})
		})
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			// 148 DIP navigation: no background of its own, the chosen item is a
			// solid accent chip, and a hairline separates it from the content.
			// TODO(mygo 1.0): .Width(frame(148)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(frame(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(frame(148)), style.Padding(0, frame(8)), style.Gap(2)).Children(func() {
				// The labels are fixed, so the loop is the same set of elements
				// every time: only the chosen-chip styling follows the section
				// signal, so a click repaints this column in place.
				for i, label := range settingsSectionLabels {
					i, label := i, label
					// Left aligned, not the base's centered text: a menu reads
					// as a list.
					// TODO(mygo 1.0): .Padding(frame(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					b := ui.ButtonBase().Label(T("设置分区：")+T(label)).Style(style.Height(appControlHeight), style.Padding(0, frame(8)), style.Radius(appControlRadius), style.Gap(8), style.Justify(style.Start),
						style.When(func() bool { return section.Get() == i }, style.Background(style.Palette.Accent)))
					b.Children(func() {
						// The icon and the label take the accent's on-colour while
						// the item is the chosen one, and the ordinary text colour
						// otherwise; both follow the section signal.
						col := func() style.Color {
							if section.Get() == i {
								return style.Palette.AccentText
							}
							return style.Palette.Text
						}
						// TODO(mygo 1.0): .Size(frame(15)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(settingsNavIcons[i]).Style(style.Width(frame(15)), style.Height(frame(15)), style.TextColor(col), style.NoShrink(true))
						ui.Text(T(label)).Style(style.FontSize(12.5), style.TextColor(col))
					})
					b.OnClick(func() {
						a.setSettingsSection(i)
					})
				}
			})
			// TODO(mygo 1.0): .Width(frame(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(frame(1)), style.Background(style.Palette.Border))
			// The content is padded 16/20 and takes whatever the title band and
			// the footer leave — the panel now has no vertical padding and no
			// gaps, so those two bands are all it gives up. It is bounded rather
			// than given a height: with a bound the scroll cuts a section taller
			// than the window, while a height would stand a short section at the
			// top of a box sized by a formula.
			panelH := frame(760)
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if sz := c.Size().Get(); sz.Height > 0 {
				winH := sz.Height
				panelH = min(panelH, winH-t.Space(10))
			}
			bodyH := panelH - frame(appSettingsTitleBar) - frame(appSettingsFooter)
			// TODO(mygo 1.0): .Padding(frame(16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			scroll := ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Padding(frame(16), frame(20)))
			if bodyH > 0 {
				// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
				scroll = scroll.Style(style.MaxHeight(bodyH))
			}
			scroll.Children(func() {
				// The section body is rebuilt when the section changes: each pane
				// binds the prefs it edits when it is made, so it has to be made
				// again for the new section's controls to appear.
				// The pane is one child of the scroll's content: elements made
				// straight in a Dynamic's group take no layout from the scroll,
				// and the pane's controls came out sizeless and unclickable.
				ui.DynamicOn(section.Get, func(int) {
					ui.Column().Style(style.Width(style.Fill)).Children(func() {
						switch section.Get() {
						case 0:
							a.settingsAppearance()
						case 1:
							a.settingsNetwork()
						case 2:
							a.settingsLocal()
						case 3:
							a.settingsAbout()
						}
					})
				})
			})
		})
		// 54 DIP footer: no rule, no status line, just the two actions.
		// TODO(mygo 1.0): .Height(frame(appSettingsFooter)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(frame(14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Height(frame(appSettingsFooter)), style.Align(style.Center), style.Justify(style.End), style.Padding(0, frame(14)), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.client, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("保存"), T("保存设置")).OnClick(func() {
				a.saveSettings()
				if client, err := newHTTPClient(clientOptions(a.prefs)); err == nil {
					a.client = client
				}
				// clientOptions carries PersistCookies, but the jar is built once
				// at startup, so rebuilding only the client left the old mode in
				// force until a restart. SetPersist switches it in place and keeps
				// the cookies collected so far.
				a.cookies.SetPersist(!a.prefs.NoCookiePersist, cookiesPath())
				// Keep what was saved as the new baseline, so closing with 完成
				// does not roll it back.
				a.confirmSettingsSave()
				a.setStatus(T("设置已保存"), false)
			})
			controlPrimaryButton(T("完成"), T("关闭设置")).OnClick(func() {
				a.closeSettings()
			})
		})
	})
}

// settingsStack is a section's column: the page head and its groups, spaced the
// 14 DIP the design gives between them.
func settingsStack(body func()) {
	// 10 rather than 14: the title and footer bands grew, and the section has to
	// keep one screen at 1120x760. The tighter stack pays back ~12 DIP of that.
	ui.Column().Style(style.Gap(10)).Children(body)
}

// settingsPage is the section's head: a 16 DIP title over an 11.5 DIP muted
// subtitle, which is what tells the six areas apart at a glance.
func settingsPage(title, subtitle string) {
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Bold))
		ui.Text(subtitle).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
	})
}

// settingsGroupBg is the band behind a group title: the design's .group>h3 uses
// a pale blue-grey in the light theme and a deep one in the dark, so the band
// reads as a level rather than as a bright patch on a dark page. mygo has no
// token for it, which is why it is a function of the theme rather than a
// constant.
func settingsGroupBg(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#242b3a")
	}
	return style.Hex("#eef2f8")
}

// settingsGroup is one titled group: a pale band holding a 3x14 accent bar and
// a 14 DIP bold title, then the body 12 DIP below. The band is the level
// signal — a bare title with only the bar was rejected in the first round.
func settingsGroup(title string, body func()) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	ui.Column().Style(style.Gap(10)).Children(func() {
		// TODO(mygo 1.0): .Background(settingsGroupBg(t)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(5, 10), style.Radius(appControlRadius), style.Background(settingsGroupBg(t))).Children(func() {
			ui.Box().Style(style.Width(3), style.Height(14), style.Radius(2), style.Background(style.Palette.Accent))
			ui.Text(title).Style(style.FontSize(14), style.FontWeight(style.Bold))
		})
		body()
	})
}

// settingsGrid lays two field columns side by side: mygo has no CSS grid, so two
// growing columns with MinWidth(0) stand in for it.
func settingsGrid(left, right func()) {
	ui.Row().Style(style.Gap(18), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(10)).Children(left)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(10)).Children(right)
	})
}

// settingsField is one label and the control under it, 4 DIP apart. The label is
// small and muted so the values, not the labels, carry the page.
func settingsField(label string, ctl func()) {
	ui.Column().Style(style.Gap(3)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ctl()
	})
}

// settingsCheckRow puts check boxes side by side in one row: the design lists
// them two across, which is also what keeps the appearance section on one
// screen.
func settingsCheckRow(boxes ...func()) {
	ui.Row().Style(style.Gap(10)).Children(func() {
		for _, box := range boxes {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(box)
		}
	})
}

// settingsNote is a muted help line under a group.
func settingsNote(s string) {
	ui.Text(s).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

// settingsUnits puts a field's unit beside its stepper, as "20 秒" reads.
func settingsUnits(unit string) {
	if unit == "" {
		return
	}
	ui.Text(unit).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

// settingsInfoRow is one key/value line of the about page: a 64 DIP muted key
// and whatever the value draws.
func settingsInfoRow(key string, value func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
		ui.Text(key).Style(style.Width(64), style.NoShrink(true), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(value)
	})
}
