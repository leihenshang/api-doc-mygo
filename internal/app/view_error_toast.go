package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// errToastStack draws the system-level errors in the window's lower-left
	// corner. They live here rather than in the status bar because a failure to
	// open a collection or export a file has to stay readable until the user has
	// dealt with it, and the bar's single line is overwritten by the next status
	// within a frame or two.
	//
	// Each card has its own close button: dismissing one leaves the rest, so a
	// failed export does not silently take the earlier failure with it.
)

const (
	errToastWidth float32 = 380
	errToastPad   float32 = 12 // inset from the window edge
)

func (a *app) errToastStack() {
	c := ui.Current()
	_ = c
	t := c.Theme()
	// The stack is rebuilt when a toast arrives or is dismissed: the list is a
	// plain slice behind a mutex, so its revision says when to read it again.
	ui.DynamicOn(a.toastSignal().Get, func(int) {
		a.errToastStackBody(t)
	})
}

func (a *app) errToastStackBody(t *ui.Theme) {
	toasts := a.errToastSnapshot()
	if len(toasts) == 0 {
		return
	}
	ui.Overlay(func() {
		// Bottom-up column, left-aligned: the newest message sits at the
		// bottom left, clear of the status bar's action buttons on the right.
		ui.Column().Style(s.Position(s.Absolute), s.Left(errToastPad), s.Bottom(errToastPad), s.Width(errToastWidth), s.Gap(8), s.Align(s.Start)).Children(func() {
			for i := len(toasts) - 1; i >= 0; i-- {
				a.errToastCard(t, i, toasts[i].Text)
			}
		})
	})
}

// errToastCard draws one message. The close button captures its own index; the
// stack is rebuilt on dismissal, and a stale handler would otherwise remove a
// different entry.
//
// The message is selectable (drag, double-click, Cmd/Ctrl+C) and has its own
// copy button: sync failures are long and often pasted into a chat or issue,
// and dragging across a wrapped paragraph is unreliable.
func (a *app) errToastCard(t *ui.Theme, i int, msg string) {
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(errToastWidth), s.Padding(10, 10), s.Gap(8), s.Align(s.Start), s.Radius(appControlRadius), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: s.RGBA(0, 0, 0, 0.12)})).Children(func() {
		// A danger bar reads as "this needs attention" before the text is
		// parsed, and keeps the card distinct from the panels behind it.
		// TODO(mygo 1.0): .Background(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(t.Danger), s.NoShrink(true), s.Margin(0, 4, 0, 0))
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("操作失败")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(t.Danger), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Style(s.FontSize(12), s.TextColor(t.Text)).Tooltip(msg).Selectable()
		})
		errToastIconButton(iconCopy, T("复制错误信息"), T("复制"), 20).OnClick(func() {
			writeClipboard(msg)
			a.setStatus(T("已复制错误信息"), false)
		})
		dialogCloseButtonSized(T("关闭提示"), 20, func() {
			a.dismissErrorToast(i)
		})
	})
}

// errToastIconButton is the compact 20px icon action used on a toast card. It
// mirrors dialogCloseButtonSized's three states so the copy and close buttons
// read as the same family.
func errToastIconButton(icon *ui.SVG, a11y, tip string, size float32) ui.Element {
	b := ui.ButtonBase().Label(a11y).Style(s.Width(size), s.Height(size), s.Padding(3), s.Radius(appControlRadius),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(0.16))),
		s.Hover(s.Background(s.Palette.SurfaceHover))).Tooltip(tip)
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)), s.Pressed(s.TextColor(s.Palette.Accent)))
	})
	return b
}
