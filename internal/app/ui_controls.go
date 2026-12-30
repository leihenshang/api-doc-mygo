package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// singleLineInputSignal is the default one-line text input frame for a value
// held in a signal: the field binds that signal directly and writes nothing
// back through a pointer. Every form field in the app starts from this frame
// (or from formCells.input, which applies the same padding and size) so that
// all fields share one height and one text inset.
//
// Why padding and not Height: MyGo draws the text from padding-top downwards, so
// a field given Height() without matching padding pushes its glyph to the top of
// the box and the leftover space sits under the text. Symmetric padding lets the
// frame grow to appControlFrame naturally and keeps the glyph centred.
//
// Multi-line editors (ui.TextArea) and the compact rows inside the request table
// (Height(26) + Padding(2, 8), FontSize 11.5) are deliberately NOT routed here:
// they have their own vertical rhythm.
func singleLineInputSignal(value *ui.Signal[string]) *appInput {
	el := &appInput{TextInputElement: ui.TextInput(value)}
	el.Style(s.Padding(appControlPadY, appControlPadX), s.FontSize(12))
	return el
}

// controlButton and controlPrimaryButton are the two button flavours at the
// shared control height.
//
// Both carry Height(appControlHeight) on purpose. Left alone, ui.Button lands on
// 39.6 and ui.PrimaryButton on 37.4, so a footer pair came out 2.2 DIP apart and
// the primary — the action that should read as the heavier one — sat 1.1 DIP
// lower than the cancel beside it. Routing the footers and the response toolbar
// through these two keeps them on appControlFrame and stops a new dialog from
// silently taking the framework default.
func controlButton(label, a11y string) ui.Element {
	return ui.Button(label).Label(a11y).Style(s.Height(appControlHeight))
}

func controlPrimaryButton(label, a11y string) ui.Element {
	return ui.PrimaryButton(label).Label(a11y).Style(s.Height(appControlHeight))
}

// compactSegmented is the shared two-to-three way selector: it sizes to its
// labels, sits at the start of its column, splits the width equally and takes
// the common control height. A plain Segmented inside a Column is stretched to
// the body width, where it reads as a text field rather than a switch (see
// doc/api-doc-mygo设计文档/ui设计/03-分段切换控件使用备忘.md).
//
// The width is measured, not guessed: 中文 / English and 跟随系统 / 浅色 / 深色
// have very different text widths, and the English table swaps every label.
// compactSegmentedSignal is the shared two-to-three way selector for a value
// held in a signal: it sizes to its labels, sits at the start of its column,
// splits the width equally and takes the common control height. A plain
// Segmented inside a Column is stretched to the body width, where it reads as
// a text field rather than a switch (see
// doc/api-doc-mygo设计文档/ui设计/03-分段切换控件使用备忘.md).
//
// The width is measured, not guessed: 中文 / English and 跟随系统 / 浅色 / 深色
// have very different text widths, and the English table swaps every label.
func compactSegmentedSignal(selected *ui.Signal[int], labels ...string) ui.Element {
	ch := ui.Segmented(selected, labels...)
	// A 9 DIP side padding instead of the theme's 12 keeps the three-way
	// 跟随系统 / 浅色 / 深色 track inside the settings column even at 150% UI
	// zoom, where the default padding cut the first label to "跟随…".
	for i := range labels {
		ch.Choice(i).Style(s.Padding(4, 9))
	}
	return ch.FillEqually().Style(s.FontSize(12), s.Height(appControlHeight), s.Width(compactSegmentedWidth(ui.Current(), labels)), s.MaxWidth(s.Percent(100)), s.AlignSelf(s.Start))
}

// compactSegmentedWidth measures the track a compact segmented control needs
// for its labels: the widest label sets the width every chip shares.
//
// MaxWidth keeps the measured track from running past the column it sits in:
// the measurement over-estimates a little, and a track wider than its column
// gets clipped at the column's end, which made the last chip (深色) impossible
// to press in the settings dialog's right column.
func compactSegmentedWidth(c *ui.Context, labels []string) float32 {
	const labelPad, breathing = 14, 8 // per side, plus room so a chip is not tight
	var textW float32
	for _, label := range labels {
		w := c.ShapeText(label, s.Of(s.FontSize(12), s.FontWeight(600)), 0).Width
		if w > textW {
			textW = w
		}
	}
	n := float32(len(labels))
	// Track: 2 DIP padding each side, 1 DIP border each side, 2 DIP between
	// segments. MeasureText runs a little narrow, so keep 6% back.
	return (n*(textW+2*labelPad+breathing) + 2*(n-1) + 6) * 1.06
}

// dialogField stacks a label over its control. Label on top (11 muted) rather
// than a left column: at 440 a left label eats the field's width, and the
// design asks every control to span the same column (ui设计/01 §2.4).
func dialogField(label string, control func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		control()
	})
}

// dialogCloseButton is the cross in a dialog's title bar: flat, 24 square, so
// it reads as an exit rather than as a second button competing with the footer.
// The a11y name must stay distinct from the footer's 关闭/取消 so tests and
// screen readers can tell the two exits apart.
//
// It paints its own three states instead of going through iconbutton.Button:
// that helper sets the background before the caller can, so a transparent
// override erased its hover/pressed feedback and the cross felt dead under the
// pointer. Hover tints the square and darkens the glyph; press goes one step
// darker, which is the click feedback the design asks for.
func dialogCloseButton(a11y string, onClose func()) {
	dialogCloseButtonSized(a11y, 24, onClose)
}

func dialogCloseButtonSized(a11y string, size float32, onClose func()) {
	b := ui.ButtonBase().Label(a11y).Style(s.Width(size), s.Height(size), s.Padding(3), s.Radius(appControlRadius),
		s.Background(s.Transparent),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(0.16))),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		// The close path spans half its 24 viewBox; an icon at three quarters of
		// the button draws a glyph about as tall as the title's text.
		ui.Icon(iconClose).Style(s.FontSize(size*0.75), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)), s.Pressed(s.TextColor(s.Palette.Accent)))
	})
	if onClose != nil {
		b.OnClick(onClose)
	}
}

// sectionTab draws one underline tab, the shape both the request page's ten
// segments and the response panel's three share.
//
// They used to be two different widgets: the request page had a ButtonBase row
// asking for Height(34), which the base's own padding overrode to 37.4 and
// spilled 3.4 DIP past the band it sits in; the response panel used ui.Tabs,
// whose internal padding pins every tab at 41.8 with no height knob (setting
// Height on it only shrank the box, so the tabs drew above it). One shape, two
// heights, next to each other. This draws the design's shape at the height the
// base actually reaches.
//
// Role keeps the tab semantics for assistive tech. Selectable and Selected are
// deliberately left off, and both for the same reason: MyGo's base paints a
// chosen tab as a solid accent block (the label disappears under it) and marks a
// Selectable node as a list item, after which a click reports "is not the input
// target" and never fires. The underline border is what shows the choice, as it
// did before. Arrow-key navigation between tabs is not implemented (ui.Tabs had
// it), so each tab is a normal focus stop instead.
// sectionTabOpts is what one tab needs. A struct rather than seven positional
// parameters: the response tabs carry a count, the request tabs a content dot,
// and both were starting to read the same at the call site.
type sectionTabOpts struct {
	label string
	a11y  string
	// selected is read in bindings, not once: the chosen chip has to move to
	// whichever tab the user picked.
	selected func() bool
	dotted   bool
	count    string // 右侧的浅色计数，空则画
	onPick   func()
}

func sectionTab(o sectionTabOpts) {
	// 6 DIP of side padding keeps ten segments on one line at 1440, where the
	// pane is about 605 DIP wide.
	sel := func() bool { return o.selected != nil && o.selected() }
	// The chosen tab carries a 2 DIP accent underline, accent label and the bold
	// weight; all three follow the selection, so picking another tab moves them.
	b := ui.ButtonBase().Label(o.a11y).Style(s.Height(appTabHeight), s.Padding(0, 6), s.Gap(4), s.NoShrink(true),
		s.When(sel, s.BorderWidth(0, 0, 2, 0), s.BorderColor(s.Palette.Accent))).
		Role(ui.RoleTab)
	b.Children(func() {
		if o.dotted {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(s.Palette.Accent.Alpha(0.85)))
		}
		ui.Text(o.label).Style(s.FontSize(12),
			s.TextColor(func() s.Color {
				if sel() {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}),
			s.FontWeight(func() s.Weight {
				if sel() {
					return s.Bold
				}
				return s.Regular
			}))
		if o.count != "" {
			ui.Text(o.count).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
	})
	b.OnClick(func() {
		if o.onPick != nil {
			o.onPick()
		}
	})
}

// orderToggleButton is the single sort-direction icon shared by the request
// history dialog and the MCP audit tab: the glyph points down for 倒序 (newest
// first) and flips for 正序. Height matches appControlHeight so it lines up
// with the dropdown beside it.
func orderToggleButton(order *ui.Signal[int], label string, onToggle func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(
		s.Width(appControlHeight), s.Height(appControlHeight),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(appControlRadius),
		s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true),
	).Tooltip(label)
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconSort).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted), s.Rotate(func() float32 {
			if order.Get() == 1 {
				return 180
			}
			return 0
		}))
	})
	b.OnClick(func() {
		order.Set(1 - order.Peek())
		if onToggle != nil {
			onToggle()
		}
	})
	return b
}
