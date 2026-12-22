package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// emptyState is the shared blank-content block: a title, one hint and an
	// optional keyboard hint. It keeps empty panes from looking broken.
)

func emptyState(title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(20)).Children(func() {
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func loadingState(text string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(10)).Children(func() {
		ui.Spinner()
		ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func errorState(text string) {
	ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
}
