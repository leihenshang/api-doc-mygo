package main

import "github.com/egoist/mygo/ui"

// welcomePane is the no-collection screen. The normal launcher falls back to
// demoCollection, but a caller can construct an empty app (or close every
// root); it must still render and offer a way forward.
func (a *app) welcomePane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(12).Padding(24).Children(func() {
		ui.Icon(c, iconBrand).FontSize(32).TextColor(t.Accent)
		ui.Text(c, T("欢迎使用 api-doc-mygo")).FontSize(20).Bold()
		ui.Text(c, T("还没有打开的集合。打开一个含 opencollection.yml 的目录，或先用示例集合。")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, T("打开集合")).Label(T("欢迎打开集合")).Clicked() {
				a.chooseCollectionDir(c)
			}
			if ui.Button(c, T("使用示例")).Label(T("欢迎使用示例")).Clicked() {
				a.collections = append(a.collections, demoCollection())
				a.activeCol = len(a.collections) - 1
				a.overview = true
				a.remember()
			}
			if ui.Button(c, T("新建请求")).Label(T("欢迎新建请求")).Clicked() {
				a.newScratch()
			}
		})
	})
}
