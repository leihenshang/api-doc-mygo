package main

import (
	"fmt"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) runnerDialog(c *ui.Context) {
	if !a.runnerOpen {
		return
	}
	appModal(c, &a.runnerOpen, func() {
		t := c.Theme()
		a.initRunnerSelection()
		ui.Text(c, "Runner").Bold().FontSize(16)
		ui.Textf(c, T("已选 %d / 共 %d 个请求；顺序执行，失败即停。"), len(a.runnerSelectedRequests()), len(a.runnerRequests())).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.runnerRunning {
				ui.Spinner(c)
				ui.Textf(c, T("执行中 %d / %d"), a.runnerDone, a.runnerTotal).FontSize(11).TextColor(t.TextMuted)
				if ui.Button(c, T("停止")).Label(T("停止 Runner")).Clicked() {
					a.stopRunner()
				}
			} else {
				if ui.PrimaryButton(c, T("运行")).Label(T("运行选中请求")).Clicked() {
					a.startRunner(false)
				}
				if ui.Button(c, T("重跑失败项")).Label(T("重跑失败项")).Disabled(len(a.runnerRecords) == 0).Clicked() {
					a.startRunner(true)
				}
				if ui.Button(c, T("导出 JUnit")).Label(T("导出 JUnit")).Disabled(len(a.runnerRecords) == 0).Clicked() {
					a.exportJUnit()
				}
			}
		})
		ui.Row(c).Grow(1).Gap(10).Children(func() {
			ui.Scroll(c).Width(380).MinHeight(180).MaxHeight(360).Children(func() {
				for _, r := range a.runnerRequests() {
					r := r
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						on := a.runnerSelected[r.ID]
						ui.Checkbox(c, &on, "").Disabled(a.runnerRunning).Label(T("Runner 选择 ") + r.Name).Changed()
						if on != a.runnerSelected[r.ID] {
							a.runnerSelected[r.ID] = on
						}
						ui.Text(c, r.Method).Width(48).FontSize(11).Bold()
						ui.Text(c, r.Name).Grow(1).FontSize(11).SingleLine()
					})
				}
			})
			ui.Scroll(c).Grow(1).MinHeight(180).MaxHeight(360).Children(func() {
				if len(a.runnerRecords) == 0 {
					ui.Text(c, T("还没有运行结果。")).TextColor(t.TextMuted)
				}
				for i, rec := range a.runnerRecords {
					ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingY(3).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).Width(20).FontSize(10.5).TextColor(t.TextMuted)
						ui.Text(c, rec.Name).Grow(1).FontSize(11).SingleLine()
						if rec.Err != nil {
							ui.Text(c, rec.Err.Error()).FontSize(10.5).TextColor(t.Danger).SingleLine()
						} else {
							ui.Textf(c, "%d · %d/%d", rec.Status, rec.Passed, rec.Passed+rec.Failed).FontSize(10.5).
								TextColor(map[bool]ui.Color{true: t.Success, false: t.Danger}[rec.ok()])
						}
						ui.Text(c, fmt.Sprintf("%dms", rec.Duration.Milliseconds())).Width(60).FontSize(10.5).TextColor(t.TextMuted)
					})
					for _, f := range rec.Failures {
						ui.Text(c, "  ✗ "+f).FontSize(10.5).TextColor(t.Danger)
					}
				}
			})
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if a.runnerStopped {
				ui.Text(c, T("已在失败项停止")).FontSize(11).TextColor(t.Warning)
			}
			if ui.Button(c, T("关闭")).Label(T("关闭 Runner")).Clicked() {
				a.runnerOpen = false
			}
		})
	})
}

func (a *app) exportJUnit() {
	data, err := junitXML(a.runnerRecords)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: "runner-junit.xml"})
	if err != nil || path == "" {
		if err != nil {
			a.setStatus(err.Error(), true)
		}
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus(T("已导出 JUnit ")+path, false)
}
