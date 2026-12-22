package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) cookieDialog() {
	if !a.cookieOpen {
		return
	}
	appModalAt(&a.cookieOpen, appDialogWide, "Cookie Jar", func() {
		persist := T("已关闭持久化")
		if !a.prefs.NoCookiePersist {
			persist = T("持久化到 cookies.json（0600）")
		}
		ui.Text(persist+T(" · 所有发送共用；删除后下一次请求不再携带。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		cookies := a.cookies.All()
		ui.ScrollView().Style(s.MinHeight(180), s.MaxHeight(360)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(cookies) == 0 {
				ui.Text(T("Cookie Jar 为空。")).Style(s.TextColor(s.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, ck := range cookies {
				ck := ck
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(3, 0, 3, 0)).Children(func() {
					ui.Text(ck.Domain).Style(s.Width(180), s.FontSize(11), s.SingleLine(true)).Tooltip(ck.Domain)
					ui.Text(ck.Name).Style(s.Width(150), s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(ck.Value).Style(s.Grow(1), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(ck.Value)
					ui.Text(ck.Path).Style(s.Width(70), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
					controlButton(T("删除"), T("删除 Cookie ")+ck.Name).OnClick(func() {
						a.cookies.Delete(ck.Domain, ck.Path, ck.Name)
						a.setStatus(T("已删除 Cookie ")+ck.Name, false)
					})
				})
			}
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			controlButton(T("清空 Cookie"), T("清空 Cookie Jar")).OnClick(func() {
				if len(cookies) > 0 {
					a.confirmTitle = T("清空 Cookie Jar")
					a.confirmText = fmt.Sprintf(T("将删除 %d 个 Cookie，下一次请求不再携带。"), len(cookies))
					a.confirmOK = T("清空")
					a.confirmRun = func() {
						a.cookies.Clear()
						a.setStatus(T("已清空 Cookie Jar"), false)
					}
					a.confirmOpen = true
				}
			})
			// TODO(mygo 1.0): this handler changes a.cookieOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("关闭"), T("关闭 Cookie 面板")).OnClick(func() {
				a.cookieOpen = false
			})
		})
	})
}
