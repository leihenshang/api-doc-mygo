package app

// 压力测试弹窗：720 宽的三段外壳、本次测试与历史记录两个分段、配置表单、
// 运行中的统计和结束后的结果区。历史列表与详情在 dialogs_loadtest_history.go。

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/loadtest"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// loadtestFooterHeight is the footer band's height (12 + 30.8 + 12): the body
// scrolls above it so the buttons stay in the card in an 800x520 window.
const loadtestFooterHeight float32 = 76

// loadtestModal is the dialog shell for the load test: the shared 48 DIP title
// bar, a body that scrolls when the window is short, and a fixed footer. It has
// a close handler of its own because closing while a test runs has to ask first
// instead of dropping the dialog.
func loadtestModal(open *ui.Signal[bool], onClose func(), body, footer func()) {
	c := ui.Current()
	size := c.Size()
	ui.Dialog(open, func(panel ui.Element) {
		panelWidth := func() float32 { return dialogPanelWidth(appDialogWide, size.Get().Width) }
		bodyMax := func() float32 {
			h := dialogMaxHeight(size.Get().Height) - appDialogTitleHeight - loadtestFooterHeight
			if h < 120 {
				h = 120
			}
			return h
		}
		panel.Style(s.Width(panelWidth), s.Padding(0), s.Gap(0))
		ui.Column().Style(s.Gap(0),
			s.MaxHeight(func() float32 { return dialogMaxHeight(size.Get().Height) })).Children(func() {
			ui.Row().Style(s.Height(appDialogTitleHeight), s.Padding(0, appDialogBodyPadH), s.Gap(8), s.Align(s.Center),
				s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(T("压力测试")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
				dialogCloseButton(T("关闭对话框"), onClose)
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(bodyMax), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(appDialogBodyPadV, appDialogBodyPadH)).Children(body)
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, appDialogBodyPadH)).Children(footer)
		})
	})
}

func (a *app) loadtestDialog() {
	lt := a.lt
	if lt == nil {
		return
	}
	c := ui.Current()
	// Esc 与点遮罩会直接改 open：运行中被这样关掉等于绕过确认，所以改回来
	// 再走同一句确认。dialogs() 会随语言与外观重建，新的 Watch 必须跟着重建，
	// 旧的那条已随旧分支一起销毁。
	ui.Watch(lt.open.Get, func(on, was bool) {
		if was && !on && lt.phaseNum == ltRunning && lt.runner != nil {
			lt.open.Set(true)
			a.loadtestAskClose()
		}
	})
	loadtestModal(lt.open, a.loadtestCloseRequested, func() {
		t := ui.Untrack(c.Theme)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			// 运行中（以及停止中）不能切到历史记录；结束后恢复。
			compactSegmentedSignal(lt.seg, T("本次测试"), T("历史记录")).
				Disabled(func() bool {
					p := lt.phase.Get()
					return p == ltRunning || p == ltStopping
				})
		})
		ui.DynamicOn(lt.seg.Get, func(seg int) {
			if seg == 1 {
				a.loadtestHistoryPane(t)
			} else {
				a.loadtestCurrentPane(t)
			}
		})
	}, func() {
		t := ui.Untrack(c.Theme)
		ui.DynamicOn(lt.seg.Get, func(seg int) {
			if seg == 0 {
				a.loadtestActions(t)
				return
			}
			ui.DynamicOn(lt.rev.Get, func(int) { a.loadtestHistoryActions(t) })
		})
	})
}

// loadtestMethodText is the method shown before a run: the request's own, or
// the GET a send would use.
func loadtestMethodText(m string) string {
	m = strings.ToUpper(strings.TrimSpace(m))
	if m == "" {
		return "GET"
	}
	return m
}

func loadtestTargetLine(t *ui.Theme, method, name, target string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(loadtestMethodText(method)).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(t.Accent), s.SingleLine(true))
		ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(t.Text), s.SingleLine(true))
		ui.Text(target).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(target)
	})
}

// loadtestErrorLine reserves one line under a field so a validation message
// does not push the fields below it around when it appears.
func loadtestErrorLine(err *ui.Signal[string]) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(13), s.Align(s.Center)).Children(func() {
		ui.Text(err).Style(s.FontSize(10.5), s.TextColor(s.Palette.Danger), s.SingleLine(true))
	})
}

func (a *app) loadtestCurrentPane(t *ui.Theme) {
	lt := a.lt
	loadtestTargetLine(t, loadtestMethodText(lt.req.Method), lt.req.Name, lt.target)
	if lt.reason != "" {
		ui.Text(lt.reason).Style(s.FontSize(11.5), s.TextColor(t.Danger))
	}
	dialogField(T("并发数"), func() {
		singleLineInputSignal(lt.conc).Placeholder("10").Style(s.Width(s.Fill)).Label(T("并发数")).
			Disabled(func() bool {
				p := lt.phase.Get()
				return p == ltRunning || p == ltStopping
			}).
			OnChange(func() { lt.errConc.Set("") })
		loadtestErrorLine(lt.errConc)
	})
	dialogField(T("停止方式"), func() {
		compactSegmentedSignal(lt.stopBy, T("按次数"), T("按时间")).
			Disabled(func() bool {
				p := lt.phase.Get()
				return p == ltRunning || p == ltStopping
			})
		ui.DynamicOn(lt.stopBy.Get, func(mode int) {
			if mode == 1 {
				dialogField(T("持续秒数"), func() {
					singleLineInputSignal(lt.dur).Placeholder("30").Style(s.Width(s.Fill)).Label(T("持续秒数")).
						Disabled(func() bool {
							p := lt.phase.Get()
							return p == ltRunning || p == ltStopping
						}).
						OnChange(func() { lt.errDur.Set("") })
					loadtestErrorLine(lt.errDur)
				})
			} else {
				dialogField(T("总请求数"), func() {
					singleLineInputSignal(lt.count).Placeholder("100").Style(s.Width(s.Fill)).Label(T("总请求数")).
						Disabled(func() bool {
							p := lt.phase.Get()
							return p == ltRunning || p == ltStopping
						}).
						OnChange(func() { lt.errCnt.Set("") })
					loadtestErrorLine(lt.errCnt)
				})
			}
		})
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(T("会向真实地址发送并发请求，成功只按 2xx 状态码判断。")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
		ui.Text(T("不运行前后脚本和断言，不写入请求历史；结束后的汇总会记入本机测试历史。")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
	})
	loadtestErrorLine(lt.errRun)
	ui.DynamicOn(lt.phase.Get, func(phase int) {
		switch phase {
		case ltRunning:
			ui.DynamicOn(lt.rev.Get, func(int) { a.loadtestRunningBody(t) })
		case ltStopping:
			ui.Text(T("上一次压测正在停止")).Style(s.FontSize(11), s.TextColor(t.Warning))
		case ltDone:
			ui.DynamicOn(lt.rev.Get, func(int) { a.loadtestResultBody(t) })
		}
	})
}

// loadtestRatio is the ProgressBar value: clamped to 0..1, 0 for no total.
func loadtestRatio(done, total float64) float64 {
	if total <= 0 {
		return 0
	}
	r := done / total
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

func (a *app) loadtestRunningBody(t *ui.Theme) {
	lt := a.lt
	st := lt.stats
	sum := loadtestSummaryOfStats(st)
	if lt.cfg.StopBy == loadtest.StopByDuration {
		ui.Text(loadtestSecondsText(st.Elapsed)+" / "+strconv.Itoa(lt.cfg.DurationSec)+" "+T("秒")).
			Style(s.FontSize(11), s.TextColor(t.TextMuted))
		ui.ProgressBar(loadtestRatio(st.Elapsed.Seconds(), float64(lt.cfg.DurationSec))).Style(s.Width(s.Fill))
		if pending := loadtestPending(st); st.Elapsed >= time.Duration(lt.cfg.DurationSec)*time.Second && pending > 0 {
			ui.Text(Tf("已停止发起，等待 %d 个请求结束", pending)).Style(s.FontSize(11), s.TextColor(t.Warning))
		}
	} else {
		ui.Text(fmt.Sprintf("%d / %d", st.Completed, lt.cfg.Count)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		ui.ProgressBar(loadtestRatio(float64(st.Completed), float64(lt.cfg.Count))).Style(s.Width(s.Fill))
	}
	// The block is rebuilt on every rev bump, so a peek is enough here.
	if lt.stopping.Peek() {
		ui.Text(T("正在停止…")).Style(s.FontSize(11), s.TextColor(t.Warning))
	}
	a.loadtestStatsGrid(t, sum)
	a.loadtestStatusFailures(t, sum)
	if sum.FirstError != "" {
		a.loadtestFirstError(t, sum.FirstError)
	}
}

func (a *app) loadtestResultBody(t *ui.Theme) {
	lt := a.lt
	sum := loadtestSummaryOfStats(lt.stats)
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(T("结束方式：")+loadtestOutcomeText(sum.Outcome)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(t.Text), s.SingleLine(true))
		if sum.Cancelled > 0 {
			ui.Text(Tf("已取消 %d 个", sum.Cancelled)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		}
	})
	a.loadtestStatsGrid(t, sum)
	a.loadtestStatusFailures(t, sum)
	if sum.FirstError != "" {
		a.loadtestFirstError(t, sum.FirstError)
	}
	if sum.Completed == 0 {
		ui.Text(T("本次压测没有完成的请求，不保存记录")).Style(s.FontSize(11), s.TextColor(t.Warning))
	}
	if lt.histErr != "" {
		ui.Text(lt.histErr).Style(s.FontSize(10.5), s.TextColor(t.Danger))
	}
	a.loadtestExportRow(t, lt.record, lt.hasRec, &lt.curExport)
}

func (a *app) loadtestStatsGrid(t *ui.Theme, sum loadtestSummary) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		loadtestStatCell(t, T("成功率"), loadtestRateText(sum))
		loadtestStatCell(t, T("已完成"), strconv.Itoa(sum.Completed))
		loadtestStatCell(t, T("每秒完成"), loadtestPerSecondText(sum))
		loadtestStatCell(t, T("平均延迟"), loadtestAverageText(sum.Latency))
		loadtestStatCell(t, T("95% 延迟"), loadtestPercentileText(sum.Latency, loadtestLatencyBound(sum.Latency, 95)))
		loadtestStatCell(t, T("99% 延迟"), loadtestPercentileText(sum.Latency, loadtestLatencyBound(sum.Latency, 99)))
	})
}

func loadtestLatencyBound(lat *loadtest.LatencyStats, p int) *int {
	if lat == nil {
		return nil
	}
	if p == 99 {
		return lat.P99
	}
	return lat.P95
}

func loadtestStatCell(t *ui.Theme, label, value string) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(t.Text), s.SingleLine(true))
	})
}

func (a *app) loadtestStatusFailures(t *ui.Theme, sum loadtestSummary) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(T("状态码：")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
		codes := loadtestTopStatusCodes(sum.StatusCodes, 5)
		if len(codes) == 0 {
			ui.Text("—").Style(s.FontSize(11), s.TextColor(t.TextMuted))
			return
		}
		ui.Row().Style(s.Gap(12)).Children(func() {
			for _, c := range codes {
				ui.Text(fmt.Sprintf("%d × %d", c.Status, c.Count)).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.Text), s.SingleLine(true))
			}
		})
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(T("失败原因：")).Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
		rows := loadtestFailureRows(sum.Failures)
		if len(rows) == 0 {
			ui.Text("—").Style(s.FontSize(11), s.TextColor(t.TextMuted))
			return
		}
		ui.Row().Style(s.Gap(12)).Children(func() {
			for _, r := range rows {
				ui.Text(fmt.Sprintf(T("%s × %d"), r.name, r.count)).Style(s.FontSize(11), s.TextColor(t.Danger), s.SingleLine(true))
			}
		})
	})
}

func (a *app) loadtestFirstError(t *ui.Theme, text string) {
	ui.Text(T("第一条错误：")+text).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true)).Tooltip(text)
}

// loadtestExportRow draws the two export buttons with the note under them.
// enabled is false when nothing is exportable (no completed request).
func (a *app) loadtestExportRow(t *ui.Theme, rec loadtest.Record, enabled bool, note *loadtestNote) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		controlButton(T("导出 JSON"), T("导出 JSON")).Disabled(!enabled).OnClick(func() {
			a.loadtestExport(rec, "json", note)
		})
		controlButton(T("导出 TXT"), T("导出 TXT")).Disabled(!enabled).OnClick(func() {
			a.loadtestExport(rec, "txt", note)
		})
	})
	loadtestNoteLine(t, note)
}

func loadtestNoteLine(t *ui.Theme, note *loadtestNote) {
	if note.text == "" {
		return
	}
	color := t.Success
	if note.err {
		color = t.Danger
	}
	ui.Text(note.text).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true))
}

// loadtestActions is the dialog's bottom row: the standing warning on the left
// and the buttons for the current phase on the right. It follows the phase
// signal, not the 200 ms refresh, so a running button is not rebuilt 5 times a
// second under the pointer.
func (a *app) loadtestActions(t *ui.Theme) {
	lt := a.lt
	ui.DynamicOn(lt.phase.Get, func(phase int) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("会向目标地址真实发送并发请求，请确认目标允许压测")).
				Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			switch phase {
			case ltRunning, ltStopping:
				// 停止中（点了停止等协程退出，或关闭后重开时旧压测还在收尾）
				// 都只有停止，且已禁用：不能开始新的，也不能重复取消。
				controlButton(T("停止"), T("停止压测")).
					Disabled(func() bool { return lt.stopping.Get() || lt.phase.Get() == ltStopping }).
					OnClick(func() { a.loadtestStop() })
			case ltDone:
				controlButton(T("关闭"), T("关闭压力测试")).OnClick(func() { a.loadtestClose() })
				controlPrimaryButton(T("再次开始"), T("再次开始压测")).OnClick(func() { a.loadtestStart() })
			default:
				controlButton(T("关闭"), T("关闭压力测试")).OnClick(func() { a.loadtestClose() })
				controlPrimaryButton(T("开始压测"), T("开始压测")).
					Disabled(func() bool { return lt.reason != "" || lt.phase.Get() == ltStopping }).
					OnClick(func() { a.loadtestStart() })
			}
		})
	})
}
