package app

import "github.com/egoist/mygo/ui"

// errToastStack draws the system-level errors in the window's lower-left
// corner. They live here rather than in the status bar because a failure to
// open a collection or export a file has to stay readable until the user has
// dealt with it, and the bar's single line is overwritten by the next status
// within a frame or two.
//
// Each card has its own close button: dismissing one leaves the rest, so a
// failed export does not silently take the earlier failure with it.

const (
	errToastWidth float32 = 380
	errToastPad   float32 = 12 // inset from the window edge
)

func (a *app) errToastStack(c *ui.Context) {
	toasts := a.errToastSnapshot()
	if len(toasts) == 0 {
		return
	}
	t := c.Theme()
	ui.Overlay(c, func() {
		// Bottom-up column, left-aligned: the newest message sits at the
		// bottom left, clear of the status bar's action buttons on the right.
		ui.Column(c).Absolute().Left(errToastPad).Bottom(errToastPad).
			Width(errToastWidth).Gap(8).AlignItems(ui.Start).Children(func() {
			for i := len(toasts) - 1; i >= 0; i-- {
				a.errToastCard(c, t, i, toasts[i].Text)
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
func (a *app) errToastCard(c *ui.Context, t *ui.Theme, i int, msg string) {
	ui.Row(c).Width(errToastWidth).Padding(10, 10).Gap(8).AlignItems(ui.Start).
		Radius(appControlRadius).Background(t.Surface).
		Border(1, t.Border).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.12)).Children(func() {
		// A danger bar reads as "this needs attention" before the text is
		// parsed, and keeps the card distinct from the panels behind it.
		ui.Column(c).Width(3).Height(16).Radius(2).
			Background(t.Danger).Shrink(0).Margin(0, 4, 0, 0)
		ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, T("操作失败")).FontSize(12).Bold().TextColor(t.Danger).SingleLine()
			ui.Text(c, msg).FontSize(12).TextColor(t.Text).Wrap().Tooltip(msg).Selectable()
		})
		if errToastIconButton(c, iconCopy, T("复制错误信息"), T("复制"), 20).Clicked() {
			writeClipboard(msg)
			a.setStatus(T("已复制错误信息"), false)
		}
		if dialogCloseButtonSized(c, T("关闭提示"), 20) {
			a.dismissErrorToast(i)
		}
	})
}

// errToastIconButton is the compact 20px icon action used on a toast card. It
// mirrors dialogCloseButtonSized's three states so the copy and close buttons
// read as the same family.
func errToastIconButton(c *ui.Context, icon *ui.SVG, a11y, tip string, size float32) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(a11y).Width(size).Height(size).Padding(3).Radius(appControlRadius).Tooltip(tip)
	pressed, hovered := b.Pressed(), b.Hovered()
	glyph := t.TextMuted
	switch {
	case pressed:
		b = b.Background(t.Accent.Alpha(0.16))
		glyph = t.Accent
	case hovered:
		b = b.Background(t.SurfaceHover)
		glyph = t.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(glyph)
	})
	return b
}
