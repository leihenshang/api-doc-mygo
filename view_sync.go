package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// syncDialog is the status-bar entry for synchronization. The transport and
// conflict engine arrive with P; this panel reports the current binding and
// lets the user re-check local state without pretending a remote is attached.
func (a *app) syncDialog(c *ui.Context) {
	if !a.syncOpen {
		return
	}
	appModal(c, &a.syncOpen, func() {
		t := c.Theme()
		ui.Text(c, "同步状态").Bold().FontSize(16)
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, "未打开集合。").TextColor(t.TextMuted)
		} else {
			ui.Text(c, "集合："+col.Name).FontSize(12)
			ui.Text(c, "路径："+col.Dir).FontSize(11).TextColor(t.TextMuted).Selectable()
			ui.Textf(c, "请求 %d · 文档 %d", len(allRequests(col)), len(allDocs(col))).FontSize(11).TextColor(t.TextMuted)
		}
		ui.Text(c, "绑定：未绑定（P 系列接入远端/本地同步）").FontSize(12)
		if a.syncLastCheck.IsZero() {
			ui.Text(c, "尚未检查本地状态。").FontSize(11).TextColor(t.TextMuted)
		} else {
			ui.Text(c, "上次检查："+a.syncLastCheck.Format("15:04:05")).FontSize(11).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "检查状态").Label("检查同步状态").Clicked() {
				a.syncLastCheck = time.Now()
				a.setStatus("同步状态已检查：未绑定", false)
			}
			if ui.Button(c, "设置").Label("打开同步设置").Clicked() {
				a.syncOpen = false
				a.settingsOpen = true
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, "关闭").Label("关闭同步面板").Clicked() {
				a.syncOpen = false
			}
		})
	})
}
