package loadtest

// 导出：一条记录转成 JSON 字符串或纯文本，纯函数，不碰文件和界面。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FormatJSON renders one record as a file: two-space indent, a trailing
// newline, and Chinese written as-is instead of \u escapes. Field order is the
// struct order, so the same record always produces the same bytes.
func FormatJSON(rec Record) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rec); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Labels carries every fixed text FormatText writes, as fmt templates. The app
// supplies a Chinese or an English set, so the formatter never picks wording
// and never needs to know the language. A template that contains a percent
// sign writes it as %%.
type Labels struct {
	Title            string
	RequestLine      string
	NameLine         string
	NameOnly         string
	SettingsCount    string
	SettingsDuration string
	OutcomeLine      string
	OutcomeCompleted string
	OutcomeTimeUp    string
	OutcomeStopped   string
	TimeLine         string
	ResultLine       string
	SuccessRateLine  string
	PerSecondLine    string
	LatencyLine      string
	LatencyNone      string
	Within           string
	StatusCodesHead  string
	StatusCodesNone  string
	StatusCodeRow    string
	FailuresHead     string
	FailureRow       string
	FailTimeout      string
	FailConnect      string
	FailInterrupted  string
	FailOther        string
	FirstErrorLine   string
	None             string
	Over60           string
}

// FormatText renders one record as a readable text file. Numbers and their
// order match the JSON; the fixed wording comes from labels.
func FormatText(rec Record, labels Labels) string {
	lines := []string{
		fmt.Sprintf(labels.Title, rec.ID),
		"",
		fmt.Sprintf(labels.RequestLine, rec.Request.Method, rec.Request.Target),
		nameLine(rec.Request, labels),
		settingsLine(rec.Config, labels),
		fmt.Sprintf(labels.OutcomeLine, outcomeText(rec.Result.Outcome, labels)),
		fmt.Sprintf(labels.TimeLine, textTime(rec.Result.StartedAt), textTime(rec.Result.EndedAt),
			secondsText(rec.Result.ElapsedMs)),
		"",
		fmt.Sprintf(labels.ResultLine, rec.Result.Completed, rec.Result.Success, rec.Result.Failed, rec.Result.Cancelled),
		fmt.Sprintf(labels.SuccessRateLine, percentText(rec.Result.SuccessRate)),
		fmt.Sprintf(labels.PerSecondLine, decimalText(rec.Result.CompletedPerSecond)),
		latencyLine(rec.Result.LatencyMs, labels),
		"",
	}
	lines = append(lines, statusLines(rec.Result.StatusCodes, labels)...)
	lines = append(lines, "", labels.FailuresHead)
	for _, row := range []struct {
		name  string
		count int
	}{
		{labels.FailTimeout, rec.Result.Failures.Timeout},
		{labels.FailConnect, rec.Result.Failures.Connect},
		{labels.FailInterrupted, rec.Result.Failures.Interrupted},
		{labels.FailOther, rec.Result.Failures.Other},
	} {
		lines = append(lines, fmt.Sprintf(labels.FailureRow, row.name, row.count))
	}
	errText := rec.Result.FirstError
	if errText == "" {
		errText = labels.None
	}
	lines = append(lines, "", fmt.Sprintf(labels.FirstErrorLine, errText))
	return strings.Join(lines, "\n") + "\n"
}

func nameLine(req RequestSummary, labels Labels) string {
	if req.Collection == "" {
		return fmt.Sprintf(labels.NameOnly, req.Name)
	}
	return fmt.Sprintf(labels.NameLine, req.Name, req.Collection)
}

func settingsLine(cfg RecordConfig, labels Labels) string {
	if cfg.StopBy == string(StopByDuration) {
		return fmt.Sprintf(labels.SettingsDuration, cfg.Concurrency, cfg.DurationSec)
	}
	return fmt.Sprintf(labels.SettingsCount, cfg.Concurrency, cfg.Count)
}

func outcomeText(outcome string, labels Labels) string {
	switch Outcome(outcome) {
	case OutcomeCompleted:
		return labels.OutcomeCompleted
	case OutcomeTimeUp:
		return labels.OutcomeTimeUp
	case OutcomeStopped:
		return labels.OutcomeStopped
	}
	return outcome
}

func latencyLine(lat *LatencyStats, labels Labels) string {
	if lat == nil {
		return labels.LatencyNone
	}
	return fmt.Sprintf(labels.LatencyLine,
		decimalText(lat.Average), percentileText(lat.P95, labels), percentileText(lat.P99, labels),
		lat.Min, lat.Max)
}

func percentileText(p *int, labels Labels) string {
	if p == nil {
		return labels.Over60
	}
	return fmt.Sprintf(labels.Within, *p)
}

func statusLines(codes []StatusCodeCount, labels Labels) []string {
	if len(codes) == 0 {
		return []string{labels.StatusCodesNone}
	}
	lines := make([]string, 0, len(codes)+1)
	lines = append(lines, labels.StatusCodesHead)
	for _, c := range codes {
		lines = append(lines, fmt.Sprintf(labels.StatusCodeRow, c.Status, c.Count))
	}
	return lines
}

// textTime shows a record time the way a person reads it, with the offset the
// record was written with.
func textTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("2006-01-02 15:04:05 -07:00")
}

func secondsText(elapsedMs int64) string {
	return fmt.Sprintf("%.2f", float64(elapsedMs)/1000)
}

func percentText(rate float64) string {
	return fmt.Sprintf("%.1f%%", rate*100)
}

func decimalText(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}
