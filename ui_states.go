package main

import "github.com/egoist/mygo/ui"

// emptyState is the shared blank-content block: a title, one hint and an
// optional keyboard hint. It keeps empty panes from looking broken.
func emptyState(c *ui.Context, title, hint string) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(7).Padding(20).Children(func() {
		ui.Text(c, title).FontSize(17).Bold()
		ui.Text(c, hint).FontSize(12).TextColor(t.TextMuted)
	})
}

func loadingState(c *ui.Context, text string) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(10).Children(func() {
		ui.Spinner(c)
		ui.Text(c, text).FontSize(12).TextColor(t.TextMuted)
	})
}

func errorState(c *ui.Context, text string) {
	t := c.Theme()
	ui.Text(c, text).FontSize(12).TextColor(t.Danger).Selectable()
}
