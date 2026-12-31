package app

// 压力测试弹窗的「历史记录」分段：最新在前的两行摘要列表、空态，以及一条
// 记录的详情（与本次测试结果同样的统计块，加上返回、导出与删除）。

import (
	"fmt"
	"strings"

	"api-doc-mygo/internal/loadtest"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) loadtestHistoryPane(t *ui.Theme) {
	lt := a.lt
	ui.DynamicOn(lt.rev.Get, func(int) {
		if lt.showDetail {
			a.loadtestHistoryDetail(t)
			return
		}
		a.loadtestHistoryList(t)
	})
}

func (a *app) loadtestHistoryList(t *ui.Theme) {
	lt := a.lt
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(T("历史只保存在这台电脑上")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Grow(1), s.SingleLine(true))
		controlButton(T("清空历史"), T("清空测试历史")).Disabled(len(lt.hist) == 0).OnClick(func() { a.loadtestAskClear() })
	})
	if lt.histLoadErr != "" {
		ui.Text(T("读取测试历史失败：")+lt.histLoadErr).Style(s.FontSize(10.5), s.TextColor(t.Danger))
	}
	if lt.histMsg != "" {
		ui.Text(lt.histMsg).Style(s.FontSize(10.5), s.TextColor(t.Danger))
	}
	if len(lt.hist) == 0 {
		ui.Text(T("还没有测试记录。完成或停止一次压测后会出现在这里")).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(12, 0))
	} else {
		c := ui.Current()
		size := c.Size()
		maxH := func() float32 {
			h := dialogMaxHeight(size.Get().Height) - 300
			if h < 160 {
				h = 160
			}
			return h
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.MaxHeight(maxH)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				for i, rec := range lt.hist {
					a.loadtestHistoryRow(t, i, rec)
				}
			})
		})
	}
}

func (a *app) loadtestHistoryRow(t *ui.Theme, i int, rec loadtest.Record) {
	id := rec.ID
	row := ui.ButtonBase().Label(fmt.Sprintf(T("测试记录 %d"), i+1)).
		Style(s.Width(s.Fill), s.Height(52), s.Padding(8, 10), s.Radius(0))
	row.OnClick(func() { a.loadtestOpenDetail(id) })
	row.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(loadtestRecordTime(rec)).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
				ui.Text(loadtestMethodText(rec.Request.Method)).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(t.Accent), s.SingleLine(true))
				ui.Text(rec.Request.Name).Style(s.FontSize(12), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			})
			ui.Text(loadtestHistoryLine(rec)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
	})
}

func (a *app) loadtestHistoryDetail(t *ui.Theme) {
	lt := a.lt
	rec, ok := a.loadtestSelected()
	if !ok {
		lt.showDetail = false
		a.loadtestHistoryList(t)
		return
	}
	sum := loadtestSummaryOfRecord(rec)
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(loadtestRecordTime(rec)).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		ui.Text(T("结束方式：")+loadtestOutcomeText(sum.Outcome)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		if sum.Cancelled > 0 {
			ui.Text(Tf("已取消 %d 个", sum.Cancelled)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		}
	})
	loadtestTargetLine(t, rec.Request.Method, rec.Request.Name, rec.Request.Target)
	if line := loadtestRecordSettingsLine(rec); line != "" {
		ui.Text(line).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
	}
	a.loadtestStatsGrid(t, sum)
	a.loadtestStatusFailures(t, sum)
	if sum.FirstError != "" {
		a.loadtestFirstError(t, sum.FirstError)
	}
}

// loadtestHistoryActions is the footer of the history segment: only 关闭 on the
// list, and 返回历史 / 导出 / 删除 on a record's detail.
func (a *app) loadtestHistoryActions(t *ui.Theme) {
	lt := a.lt
	if lt.showDetail {
		rec, ok := a.loadtestSelected()
		if !ok {
			controlButton(T("关闭"), T("关闭压力测试")).OnClick(func() { a.loadtestClose() })
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				controlButton(T("返回历史"), T("返回历史")).OnClick(func() { a.loadtestBackToList() })
				controlButton(T("导出 JSON"), T("导出 JSON")).OnClick(func() { a.loadtestExport(rec, "json", &lt.histExport) })
				controlButton(T("导出 TXT"), T("导出 TXT")).OnClick(func() { a.loadtestExport(rec, "txt", &lt.histExport) })
				controlButton(T("删除这条记录"), T("删除这条记录")).Style(s.TextColor(t.Danger)).OnClick(func() { a.loadtestAskDelete(rec.ID) })
			})
			loadtestNoteLine(t, &lt.histExport)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		controlButton(T("关闭"), T("关闭压力测试")).OnClick(func() { a.loadtestClose() })
	})
}

// loadtestRecordSettingsLine is the settings summary a stored record keeps: the
// collection, the concurrency and the stop rule that was used.
func loadtestRecordSettingsLine(rec loadtest.Record) string {
	var parts []string
	if rec.Request.Collection != "" {
		parts = append(parts, T("所属集合")+" "+rec.Request.Collection)
	}
	if rec.Config.Concurrency > 0 {
		parts = append(parts, T("并发数")+" "+fmt.Sprint(rec.Config.Concurrency))
	}
	if rec.Config.StopBy == string(loadtest.StopByDuration) {
		parts = append(parts, T("按时间")+" "+fmt.Sprint(rec.Config.DurationSec)+" "+T("秒"))
	} else if rec.Config.Count > 0 {
		parts = append(parts, T("按次数")+" "+fmt.Sprint(rec.Config.Count))
	}
	return strings.Join(parts, " · ")
}
