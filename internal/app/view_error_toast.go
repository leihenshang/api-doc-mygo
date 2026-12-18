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
	if len(a.errToasts) == 0 {
		return
	}
	t := c.Theme()
	ui.Overlay(c, func() {
		// Bottom-up column, left-aligned: the newest message sits at the
		// bottom left, clear of the status bar's action buttons on the right.
		ui.Column(c).Absolute().Left(errToastPad).Bottom(errToastPad).
			Width(errToastWidth).Gap(8).AlignItems(ui.Start).Children(func() {
			for i := len(a.errToasts) - 1; i >= 0; i-- {
				a.errToastCard(c, t, i)
			}
		})
	})
}

// errToastCard draws one message. The close button captures its own index; the
// stack is rebuilt on dismissal, and a stale handler would otherwise remove a
// different entry.
func (a *app) errToastCard(c *ui.Context, t *ui.Theme, i int) {
	msg := a.errToasts[i].Text
	ui.Row(c).Width(errToastWidth).Padding(10, 10).Gap(8).AlignItems(ui.Start).
		Radius(appControlRadius).Background(t.Surface).
		Border(1, t.Border).Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.12)).Children(func() {
		// A danger bar reads as "this needs attention" before the text is
		// parsed, and keeps the card distinct from the panels behind it.
		ui.Column(c).Width(3).Height(16).Radius(2).
			Background(t.Danger).Shrink(0).Margin(0, 4, 0, 0)
		ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, T("操作失败")).FontSize(12).Bold().TextColor(t.Danger).SingleLine()
			ui.Text(c, msg).FontSize(12).TextColor(t.Text).Wrap().Tooltip(msg)
		})
		if dialogCloseButtonSized(c, T("关闭提示"), 20) {
			a.dismissErrorToast(i)
		}
	})
}
