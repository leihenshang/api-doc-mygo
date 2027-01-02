package app

// 压力测试的展示与导出：把核心的统计和记录转成界面文字、TXT 标签与文件名，
// 并把一条记录写到用户选的文件。JSON/TXT 的正文由 internal/loadtest 生成，
// 这里只提供语言相关的固定标签和保存动作。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo"
)

// loadtestExportSave picks where a result is exported; a variable so headless
// tests can choose the destination without the native save dialog.
var loadtestExportSave = func(defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultName})
}

// loadtestSummary is the result block the dialog draws, for the current run and
// for a stored record alike, so the two read the same.
type loadtestSummary struct {
	Outcome     string
	Completed   int
	Success     int
	Failed      int
	Cancelled   int
	SuccessRate float64
	PerSecond   float64
	Latency     *loadtest.LatencyStats
	StatusCodes []loadtest.StatusCodeCount
	Failures    loadtest.Failures
	FirstError  string
}

func loadtestSummaryOfStats(st loadtest.Stats) loadtestSummary {
	return loadtestSummary{
		Outcome:     string(st.Outcome),
		Completed:   st.Completed,
		Success:     st.Success,
		Failed:      st.Failed,
		Cancelled:   st.Cancelled,
		SuccessRate: st.SuccessRate,
		PerSecond:   st.PerSecond,
		Latency:     st.Latency,
		StatusCodes: st.StatusCodes,
		Failures:    st.Failures,
		FirstError:  st.FirstError,
	}
}

func loadtestSummaryOfRecord(rec loadtest.Record) loadtestSummary {
	r := rec.Result
	return loadtestSummary{
		Outcome:     r.Outcome,
		Completed:   r.Completed,
		Success:     r.Success,
		Failed:      r.Failed,
		Cancelled:   r.Cancelled,
		SuccessRate: r.SuccessRate,
		PerSecond:   r.CompletedPerSecond,
		Latency:     r.LatencyMs,
		StatusCodes: r.StatusCodes,
		Failures:    r.Failures,
		FirstError:  r.FirstError,
	}
}

func loadtestOutcomeText(outcome string) string {
	switch loadtest.Outcome(outcome) {
	case loadtest.OutcomeCompleted:
		return T("已完成")
	case loadtest.OutcomeTimeUp:
		return T("到时结束")
	case loadtest.OutcomeStopped:
		return T("已手动停止")
	default:
		return outcome
	}
}

func loadtestRateText(s loadtestSummary) string {
	if s.Completed == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", s.SuccessRate*100)
}

func loadtestPerSecondText(s loadtestSummary) string {
	if s.Completed == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", s.PerSecond)
}

func loadtestAverageText(lat *loadtest.LatencyStats) string {
	if lat == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f ms", lat.Average)
}

// loadtestPercentileText renders p95/p99: a nil bound means the samples fell in
// the last bucket (over 60 seconds), and no latency at all shows a dash.
func loadtestPercentileText(lat *loadtest.LatencyStats, p *int) string {
	if lat == nil {
		return "—"
	}
	if p == nil {
		return T("超过 60 秒")
	}
	return fmt.Sprintf("%d ms", *p)
}

func loadtestSecondsText(d time.Duration) string {
	return fmt.Sprintf("%.1f", d.Seconds())
}

// loadtestPending is how many requests are still waiting for an answer.
func loadtestPending(st loadtest.Stats) int {
	n := st.Dispatched - st.Completed - st.Cancelled
	if n < 0 {
		return 0
	}
	return n
}

// loadtestTopStatusCodes returns the n most frequent status codes, a tie going
// to the smaller code.
func loadtestTopStatusCodes(codes []loadtest.StatusCodeCount, n int) []loadtest.StatusCodeCount {
	out := append([]loadtest.StatusCodeCount(nil), codes...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Status < out[j].Status
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

type loadtestFailureRow struct {
	name  string
	count int
}

// loadtestFailureRows lists the failure kinds that happened, most frequent
// first. Cancelled requests are not failures and are shown on their own.
func loadtestFailureRows(f loadtest.Failures) []loadtestFailureRow {
	rows := []loadtestFailureRow{
		{T("超时"), f.Timeout},
		{T("连接失败"), f.Connect},
		{T("发送或读取中断"), f.Interrupted},
		{T("其他"), f.Other},
	}
	out := rows[:0]
	for _, r := range rows {
		if r.count > 0 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].count > out[j].count })
	return out
}

// loadtestRecordTime renders a record's start time in local time.
func loadtestRecordTime(rec loadtest.Record) string {
	t, err := time.Parse(time.RFC3339, rec.Result.StartedAt)
	if err != nil {
		return rec.Result.StartedAt
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

// loadtestHistoryLine is the second line of a history row: target and the
// numbers that make two runs comparable at a glance.
func loadtestHistoryLine(rec loadtest.Record) string {
	parts := []string{rec.Request.Target}
	if rec.Config.Concurrency > 0 {
		parts = append(parts, T("并发数")+" "+fmt.Sprint(rec.Config.Concurrency))
	}
	sum := loadtestSummaryOfRecord(rec)
	parts = append(parts, T("已完成")+" "+fmt.Sprint(sum.Completed))
	parts = append(parts, T("成功率")+" "+loadtestRateText(sum))
	if sum.Latency != nil {
		parts = append(parts, T("平均延迟")+" "+loadtestAverageText(sum.Latency))
		parts = append(parts, T("95% 延迟")+" "+loadtestPercentileText(sum.Latency, sum.Latency.P95))
	}
	return strings.Join(parts, " · ")
}

// loadtestExportName is the default file name: loadtest-<请求名>-<开始时间>.<ext>.
func loadtestExportName(rec loadtest.Record, ext string) string {
	name := strings.TrimSpace(rec.Request.Name)
	if name == "" {
		name = "request"
	}
	clean := strings.TrimSpace(safeFileName(name))
	if clean == "" {
		clean = "request"
	}
	return "loadtest-" + clean + "-" + loadtestStartStamp(rec) + "." + ext
}

// loadtestStartStamp is the start time part of the file name. The record id
// begins with the local start time (20060102-150405), which is stable and needs
// no time-zone parsing.
func loadtestStartStamp(rec loadtest.Record) string {
	if len(rec.ID) >= 15 {
		if _, err := time.Parse("20060102-150405", rec.ID[:15]); err == nil {
			return rec.ID[:15]
		}
	}
	if t, err := time.Parse(time.RFC3339, rec.Result.StartedAt); err == nil {
		return t.Local().Format("20060102-150405")
	}
	return "unknown"
}

// loadtestExport writes the record as JSON or TXT to the file the user picks.
// Cancelling the save changes nothing; a failed write shows the reason under
// the buttons; a successful export never touches the history.
func (a *app) loadtestExport(rec loadtest.Record, ext string, note *loadtestNote) {
	var data string
	if ext == "json" {
		s, err := loadtest.FormatJSON(rec)
		if err != nil {
			*note = loadtestNote{text: err.Error(), err: true}
			a.lt.bump()
			return
		}
		data = s
	} else {
		data = loadtest.FormatText(rec, loadtestLabels())
	}
	path, err := loadtestExportSave(loadtestExportName(rec, ext))
	if err != nil {
		*note = loadtestNote{text: err.Error(), err: true}
		a.lt.bump()
		return
	}
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		*note = loadtestNote{text: err.Error(), err: true}
		a.lt.bump()
		return
	}
	*note = loadtestNote{text: Tf("已导出 %s", filepath.Base(path))}
	a.lt.bump()
}

// loadtestLabels is the fixed wording of a TXT export in the current UI
// language. Templates with a percent sign escape it as %%.
func loadtestLabels() loadtest.Labels {
	return loadtest.Labels{
		Title:            T("压力测试结果（记录 %s）"),
		RequestLine:      T("请求：%s %s"),
		NameLine:         T("名称：%s（集合：%s）"),
		NameOnly:         T("名称：%s"),
		SettingsCount:    T("设置：并发 %d；按次数；总请求数 %d"),
		SettingsDuration: T("设置：并发 %d；按时间；时长 %d 秒"),
		OutcomeLine:      T("结束方式：%s"),
		OutcomeCompleted: T("已完成"),
		OutcomeTimeUp:    T("到时结束"),
		OutcomeStopped:   T("已手动停止"),
		TimeLine:         T("时间：%s 至 %s，用时 %s 秒"),
		ResultLine:       T("结果：已完成 %d，成功 %d，失败 %d，已取消 %d"),
		SuccessRateLine:  T("成功率：%s"),
		PerSecondLine:    T("每秒完成：%s 个"),
		LatencyLine:      T("延迟（毫秒）：平均 %s；95%% 延迟%s；99%% 延迟%s；最小 %d；最大 %d"),
		LatencyNone:      T("延迟（毫秒）：无（没有拿到响应的请求）"),
		StatusCodesHead:  T("状态码："),
		StatusCodesNone:  T("状态码：无"),
		StatusCodeRow:    T("  %d × %d"),
		FailuresHead:     T("失败原因："),
		FailureRow:       T("  %s %d"),
		FailTimeout:      T("超时"),
		FailConnect:      T("连接失败"),
		FailInterrupted:  T("发送或读取中断"),
		FailOther:        T("其他"),
		FirstErrorLine:   T("第一条错误：%s"),
		None:             T("（无）"),
		Within:           T("不超过 %d"),
		Over60:           T("超过 60 秒"),
	}
}
