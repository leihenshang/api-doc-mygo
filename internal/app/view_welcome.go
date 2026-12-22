package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// welcomePane is the no-collection screen. The normal launcher falls back to
	// demoCollection, but a caller can construct an empty app (or close every
	// root); it must still render and offer a way forward.
)

func (a *app) welcomePane() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24)).Children(func() {
		ui.Icon(iconBrand).Style(s.FontSize(32), s.TextColor(s.Palette.Accent))
		ui.Text(Tf("欢迎使用 %s", appBrand)).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(T("还没有打开的集合。打开一个目录（没有 opencollection.yml 时会询问是否初始化），或先用示例集合。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			// The one button that is deliberately taller than the control frame:
			// this is the first screen's call to action, alone on an empty page,
			// so it carries more weight than a dialog footer.
			ui.PrimaryButton(T("打开集合")).Label(T("欢迎打开集合")).OnClick(func() {
				a.chooseCollectionDir()
			})
			// TODO(mygo 1.0): this handler changes a.collections, a.activeCol, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("使用示例"), T("欢迎使用示例")).OnClick(func() {
				a.collections = append(a.collections, demoCollection())
				a.activeCol = len(a.collections) - 1
				a.openOverview()
				a.remember()
			})
			controlButton(T("新建请求"), T("欢迎新建请求")).OnClick(func() {
				a.newScratch()
			})
		})
	})
}
