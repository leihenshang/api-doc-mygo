package app

import (
	"github.com/egoist/mygo/ui"
)

// singleLineInput is the default one-line text field. Every form row in the app
// should start from this instead of calling ui.TextInput directly, so that all
// fields share one height and one text inset.
//
// Why padding and not Height: MyGo draws the text from padding-top downwards, so
// a field given Height() without matching padding pushes its glyph to the top of
// the box and the leftover space sits under the text. Symmetric padding lets the
// frame grow to appControlFrame naturally and keeps the glyph centred.
//
// Multi-line editors (ui.TextArea) and the compact rows inside the request table
// (Height(26) + Padding(2, 8), FontSize 11.5) are deliberately NOT routed here:
// they have their own vertical rhythm.
func singleLineInput(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value).
		Padding(appControlPadY, appControlPadX).
		FontSize(12)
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
func controlButton(c *ui.Context, label, a11y string) ui.Element {
	return ui.Button(c, label).Label(a11y).Height(appControlHeight)
}

func controlPrimaryButton(c *ui.Context, label, a11y string) ui.Element {
	return ui.PrimaryButton(c, label).Label(a11y).Height(appControlHeight)
}

// compactSegmented is the shared two-to-three way selector: it sizes to its
// labels, sits at the start of its column, splits the width equally and takes
// the common control height. A plain Segmented inside a Column is stretched to
// the body width, where it reads as a text field rather than a switch (see
// doc/api-doc-mygo设计文档/ui设计/03-分段切换控件使用备忘.md).
//
// The width is measured, not guessed: 中文 / English and 跟随系统 / 浅色 / 深色
// have very different text widths, and the English table swaps every label.
func compactSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	const labelPad, breathing = 14, 8 // per side, plus room so a chip is not tight
	var textW float32
	for _, label := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 12, Weight: 600})
		if w > textW {
			textW = w
		}
	}
	n := float32(len(labels))
	// Track: 2 DIP padding each side, 1 DIP border each side, 2 DIP between
	// segments. MeasureText runs a little narrow, so keep 6% back.
	width := (n*(textW+2*labelPad+breathing) + 2*(n-1) + 6) * 1.06
	return ui.Segmented(c, selected, labels...).FontSize(12).Height(appControlHeight).
		FillEqually().Width(width).AlignSelf(ui.Start)
}

// dialogField stacks a label over its control. Label on top (11 muted) rather
// than a left column: at 440 a left label eats the field's width, and the
// design asks every control to span the same column (ui设计/01 §2.4).
func dialogField(c *ui.Context, label string, control func()) {
	t := c.Theme()
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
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
func dialogCloseButton(c *ui.Context, a11y string) bool {
	return dialogCloseButtonSized(c, a11y, 24)
}

func dialogCloseButtonSized(c *ui.Context, a11y string, size float32) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(a11y).Width(size).Height(size).Padding(3).Radius(appControlRadius)
	pressed, hovered := b.Pressed(), b.Hovered()
	glyph := t.TextMuted
	switch {
	case pressed:
		// A tinted press, not just one shade darker: at 24 square a 4%
		// grey step is almost invisible, so the click read as "nothing
		// happened". Accent at 16% is the acknowledgement, then the dialog
		// closes on release.
		b = b.Background(t.Accent.Alpha(0.16))
		glyph = t.Accent
	case hovered:
		b = b.Background(t.SurfaceHover)
		glyph = t.Text
	default:
		b = b.Background(ui.Transparent)
	}
	b.Children(func() {
		ui.Icon(c, iconClose).FontSize(12).TextColor(glyph)
	})
	return b.Clicked()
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
	label    string
	a11y     string
	selected bool
	dotted   bool
	count    string // 右侧的浅色计数，空则画
	onPick   func()
}

func sectionTab(c *ui.Context, o sectionTabOpts) {
	t := c.Theme()
	// 6 DIP of side padding keeps ten segments on one line at 1440, where the
	// pane is about 605 DIP wide.
	b := ui.ButtonBase(c).Label(o.a11y).Height(appTabHeight).Padding(0, 6).Gap(4).Shrink(0).
		Role(ui.RoleTab)
	if o.selected {
		b = b.BorderWidth(0, 0, 2, 0).BorderColor(t.Accent)
	}
	b.Children(func() {
		if o.dotted {
			ui.Box(c).Width(5).Height(5).Radius(2.5).Background(t.Accent.Alpha(0.85))
		}
		col := t.TextMuted
		if o.selected {
			col = t.Accent
		}
		txt := ui.Text(c, o.label).FontSize(12).TextColor(col)
		if o.selected {
			txt.Bold()
		}
		if o.count != "" {
			ui.Text(c, o.count).FontSize(10).TextColor(t.TextMuted).Shrink(0)
		}
	})
	if b.Clicked() && o.onPick != nil {
		o.onPick()
	}
}
