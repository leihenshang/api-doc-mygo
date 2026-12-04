package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *app) cookieDialog(c *ui.Context) {
	if !a.cookieOpen {
		return
	}
	appModal(c, &a.cookieOpen, func() {
		t := c.Theme()
		ui.Text(c, "Cookie Jar").Bold().FontSize(16)
		persist := T("已关闭持久化")
		if !a.prefs.NoCookiePersist {
			persist = T("持久化到 cookies.json（0600）")
		}
		ui.Text(c, persist+T(" · 所有发送共用；删除后下一次请求不再携带。")).FontSize(11).TextColor(t.TextMuted)
		cookies := a.cookies.all()
		ui.Scroll(c).MinHeight(180).MaxHeight(360).Children(func() {
			if len(cookies) == 0 {
				ui.Text(c, T("Cookie Jar 为空。")).TextColor(t.TextMuted)
			}
			for _, ck := range cookies {
				ck := ck
				ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(3).Children(func() {
					ui.Text(c, ck.Domain).Width(180).FontSize(11).SingleLine().Tooltip(ck.Domain)
					ui.Text(c, ck.Name).Width(150).FontSize(11).Bold().SingleLine()
					ui.Text(c, ck.Value).Grow(1).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(ck.Value)
					ui.Text(c, ck.Path).Width(70).FontSize(10.5).TextColor(t.TextMuted)
					if ui.Button(c, T("删除")).Label(T("删除 Cookie ") + ck.Name).Clicked() {
						a.cookies.delete(ck.Domain, ck.Path, ck.Name)
						a.setStatus(T("已删除 Cookie ")+ck.Name, false)
					}
				})
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if len(cookies) > 0 && ui.Button(c, T("清空 Cookie")).Label(T("清空 Cookie Jar")).Clicked() {
				a.confirmTitle = T("清空 Cookie Jar")
				a.confirmText = fmt.Sprintf(T("将删除 %d 个 Cookie，下一次请求不再携带。"), len(cookies))
				a.confirmOK = T("清空")
				a.confirmRun = func() {
					a.cookies.clear()
					a.setStatus(T("已清空 Cookie Jar"), false)
				}
				a.confirmOpen = true
			}
			if ui.Button(c, T("关闭")).Label(T("关闭 Cookie 面板")).Clicked() {
				a.cookieOpen = false
			}
		})
	})
}
