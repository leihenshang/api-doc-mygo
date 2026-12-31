package loadtest

// 导出：JSON 的字段名、顺序、缩进与两种 null；TXT 的中英两套标签与特殊空值。

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// labelsZH and labelsEN are the two label sets the dialog passes in. They live
// here so the formatter is tested in both languages without the UI.
var labelsZH = Labels{
	Title:            "压力测试结果（记录 %s）",
	RequestLine:      "请求：%s %s",
	NameLine:         "名称：%s（集合：%s）",
	NameOnly:         "名称：%s",
	SettingsCount:    "设置：并发 %d；按次数；总请求数 %d",
	SettingsDuration: "设置：并发 %d；按时间；时长 %d 秒",
	OutcomeLine:      "结束方式：%s",
	OutcomeCompleted: "已完成",
	OutcomeTimeUp:    "到时结束",
	OutcomeStopped:   "已手动停止",
	TimeLine:         "时间：%s 至 %s，用时 %s 秒",
	ResultLine:       "结果：已完成 %d，成功 %d，失败 %d，已取消 %d",
	SuccessRateLine:  "成功率：%s",
	PerSecondLine:    "每秒完成：%s 个",
	LatencyLine:      "延迟（毫秒）：平均 %s；95%% 延迟%s；99%% 延迟%s；最小 %d；最大 %d",
	LatencyNone:      "延迟（毫秒）：无（没有拿到响应的请求）",
	Within:           "不超过 %d",
	StatusCodesHead:  "状态码：",
	StatusCodesNone:  "状态码：无",
	StatusCodeRow:    "  %d × %d",
	FailuresHead:     "失败原因：",
	FailureRow:       "  %s %d",
	FailTimeout:      "超时",
	FailConnect:      "连接失败",
	FailInterrupted:  "发送或读取中断",
	FailOther:        "其他",
	FirstErrorLine:   "第一条错误：%s",
	None:             "（无）",
	Over60:           "超过 60 秒",
}

var labelsEN = Labels{
	Title:            "Load test result (record %s)",
	RequestLine:      "Request: %s %s",
	NameLine:         "Name: %s (collection: %s)",
	NameOnly:         "Name: %s",
	SettingsCount:    "Settings: concurrency %d; by count; total %d requests",
	SettingsDuration: "Settings: concurrency %d; by duration; %d seconds",
	OutcomeLine:      "Outcome: %s",
	OutcomeCompleted: "completed",
	OutcomeTimeUp:    "time up",
	OutcomeStopped:   "stopped by hand",
	TimeLine:         "Time: %s to %s, %s seconds",
	ResultLine:       "Result: completed %d, success %d, failed %d, cancelled %d",
	SuccessRateLine:  "Success rate: %s",
	PerSecondLine:    "Completed per second: %s",
	LatencyLine:      "Latency (ms): average %s; 95%% latency %s; 99%% latency %s; min %d; max %d",
	LatencyNone:      "Latency (ms): none (no response received)",
	Within:           "within %d",
	StatusCodesHead:  "Status codes:",
	StatusCodesNone:  "Status codes: none",
	StatusCodeRow:    "  %d × %d",
	FailuresHead:     "Failure reasons:",
	FailureRow:       "  %s %d",
	FailTimeout:      "timeout",
	FailConnect:      "connection failed",
	FailInterrupted:  "send or read interrupted",
	FailOther:        "other",
	FirstErrorLine:   "First error: %s",
	None:             "(none)",
	Over60:           "over 60 seconds",
}

// designRecord is the example from the design document, field for field.
func designRecord() Record {
	p95, p99 := 23, 31
	return Record{
		Kind: Kind, Version: Version, ID: "20261231-161502-a1b2",
		Request: RequestSummary{
			Name: "列出订单", Method: "GET",
			Target: "https://api.example.com/orders", Collection: "示例集合",
		},
		Config: RecordConfig{Concurrency: 10, Count: 100, StopBy: "count", DurationSec: 0},
		Result: RecordResult{
			Outcome:   "completed",
			StartedAt: "2026-12-31T16:15:02+08:00", EndedAt: "2026-12-31T16:15:06+08:00",
			ElapsedMs: 4123, Completed: 100, Success: 90, Failed: 10, Cancelled: 0,
			SuccessRate: 0.9, CompletedPerSecond: 24.3,
			LatencyMs:   &LatencyStats{Min: 18, Average: 22.4, P95: &p95, P99: &p99, Max: 95},
			StatusCodes: []StatusCodeCount{{Status: 200, Count: 90}, {Status: 500, Count: 10}},
			Failures:    Failures{},
			FirstError:  "",
		},
	}
}

func TestFormatJSONShape(t *testing.T) {
	out, err := FormatJSON(designRecord())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Error("JSON 应以换行结尾")
	}
	if strings.Contains(out, "\\u") {
		t.Error("中文不该被转义")
	}
	if !strings.Contains(out, "\n  \"kind\": \"api-doc-mygo.loadtest\",\n") {
		t.Errorf("应是两格缩进：\n%s", out)
	}
	var back Record
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatalf("导出的 JSON 不能解析：%v", err)
	}
	if back.ID != "20261231-161502-a1b2" || back.Result.Completed != 100 ||
		back.Result.LatencyMs == nil || *back.Result.LatencyMs.P95 != 23 ||
		back.Request.Name != "列出订单" || back.Request.Collection != "示例集合" {
		t.Errorf("解析回来的内容不一致：%+v", back)
	}
	// 字段顺序固定：kind → version → id → request → config → result。
	order := []string{"\"kind\"", "\"version\"", "\"id\"", "\"request\"", "\"config\"", "\"result\""}
	last := -1
	for _, key := range order {
		i := strings.Index(out, key)
		if i < 0 {
			t.Fatalf("缺少字段 %s", key)
		}
		if i < last {
			t.Errorf("字段 %s 的位置不对", key)
		}
		last = i
	}
	for _, key := range []string{"\"outcome\"", "\"startedAt\"", "\"endedAt\"", "\"elapsedMs\"",
		"\"completed\"", "\"success\"", "\"failed\"", "\"cancelled\"", "\"successRate\"",
		"\"completedPerSecond\"", "\"latencyMs\"", "\"statusCodes\"", "\"failures\"", "\"firstError\""} {
		if !strings.Contains(out, key) {
			t.Errorf("缺少字段 %s", key)
		}
	}
}

func TestFormatJSONNulls(t *testing.T) {
	rec := designRecord()
	rec.Result.LatencyMs = nil
	rec.Result.StatusCodes = []StatusCodeCount{}
	out, err := FormatJSON(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\"latencyMs\": null") {
		t.Errorf("没有样本时 latencyMs 应为 null：\n%s", out)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatal(err)
	}
	result := raw["result"].(map[string]any)
	codes, ok := result["statusCodes"].([]any)
	if !ok || len(codes) != 0 {
		t.Errorf("没有状态码时应写空数组：%#v", result["statusCodes"])
	}
	failures := result["failures"].(map[string]any)
	for _, key := range []string{"timeout", "connect", "interrupted", "other"} {
		if _, ok := failures[key]; !ok {
			t.Errorf("failures 缺少 %s", key)
		}
	}

	// 只有 95% 落在「超过 60 秒」时，只把 p95 写 null。
	rec = designRecord()
	p99 := 61000
	rec.Result.LatencyMs.P95 = nil
	rec.Result.LatencyMs.P99 = &p99
	out, err = FormatJSON(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\"p95\": null") {
		t.Errorf("p95 应为 null：\n%s", out)
	}
	if !strings.Contains(out, "\"p99\": 61000") {
		t.Errorf("p99 应照常是数字：\n%s", out)
	}
}

func TestFormatJSONKeepsNoSecrets(t *testing.T) {
	rec := NewRecord(RequestSummary{
		Name: "列出订单", Method: "GET",
		Target:     "https://user:pass@api.example.com/orders?token=secret#frag",
		Collection: "示例集合",
	}, Config{Concurrency: 10, Count: 100, StopBy: StopByCount}, Stats{
		Outcome: OutcomeCompleted, StartedAt: time.Now(), EndedAt: time.Now().Add(time.Second),
		Elapsed: time.Second, Completed: 1, Success: 1, SuccessRate: 1,
		FirstError: `Get "https://user:pass@api.example.com/orders?token=secret": EOF`,
	})
	out, err := FormatJSON(rec)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"token=secret", "user:pass", "frag"} {
		if strings.Contains(out, secret) {
			t.Errorf("导出内容里出现了 %q：\n%s", secret, out)
		}
	}
	for _, key := range []string{"\"headers\"", "\"body\"", "\"cookies\"", "\"assertions\"", "\"cookie\""} {
		if strings.Contains(out, key) {
			t.Errorf("记录里不该出现 %s", key)
		}
	}
}

func TestFormatTextChineseMatchesDesign(t *testing.T) {
	want := strings.Join([]string{
		"压力测试结果（记录 20261231-161502-a1b2）",
		"",
		"请求：GET https://api.example.com/orders",
		"名称：列出订单（集合：示例集合）",
		"设置：并发 10；按次数；总请求数 100",
		"结束方式：已完成",
		"时间：2026-12-31 16:15:02 +08:00 至 2026-12-31 16:15:06 +08:00，用时 4.12 秒",
		"",
		"结果：已完成 100，成功 90，失败 10，已取消 0",
		"成功率：90.0%",
		"每秒完成：24.3 个",
		"延迟（毫秒）：平均 22.4；95% 延迟不超过 23；99% 延迟不超过 31；最小 18；最大 95",
		"",
		"状态码：",
		"  200 × 90",
		"  500 × 10",
		"",
		"失败原因：",
		"  超时 0",
		"  连接失败 0",
		"  发送或读取中断 0",
		"  其他 0",
		"",
		"第一条错误：（无）",
	}, "\n") + "\n"
	got := FormatText(designRecord(), labelsZH)
	if got != want {
		t.Errorf("中文 TXT 不一致\n实际：\n%s\n应为：\n%s", got, want)
	}
}

func TestFormatTextEnglish(t *testing.T) {
	rec := designRecord()
	rec.Request.Collection = ""
	rec.Config = RecordConfig{Concurrency: 4, StopBy: "duration", DurationSec: 30}
	rec.Result.Outcome = "time_up"
	rec.Result.FirstError = "context deadline exceeded"
	rec.Result.Failures = Failures{Timeout: 3, Connect: 1}
	rec.Result.StatusCodes = []StatusCodeCount{{Status: 200, Count: 86}}
	got := FormatText(rec, labelsEN)
	for _, want := range []string{
		"Load test result (record 20261231-161502-a1b2)",
		"Request: GET https://api.example.com/orders",
		"Name: 列出订单",
		"Settings: concurrency 4; by duration; 30 seconds",
		"Outcome: time up",
		"Success rate: 90.0%",
		"Completed per second: 24.3",
		"Latency (ms): average 22.4; 95% latency within 23; 99% latency within 31; min 18; max 95",
		"Status codes:",
		"  200 × 86",
		"Failure reasons:",
		"  timeout 3",
		"  connection failed 1",
		"  send or read interrupted 0",
		"  other 0",
		"First error: context deadline exceeded",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("英文 TXT 缺少 %q：\n%s", want, got)
		}
	}
	if strings.Contains(got, "（集合") {
		t.Errorf("集合为空时不该出现集合标签：\n%s", got)
	}
}

func TestFormatTextEmptyCases(t *testing.T) {
	rec := designRecord()
	rec.Result.LatencyMs = nil
	rec.Result.StatusCodes = nil
	rec.Result.Outcome = "stopped"
	rec.Result.Completed = 1
	rec.Result.Success = 0
	rec.Result.Failed = 1
	rec.Result.Cancelled = 4
	rec.Result.SuccessRate = 0
	rec.Result.CompletedPerSecond = 0
	rec.Result.FirstError = `Get "http://a.test/x": EOF`
	got := FormatText(rec, labelsZH)
	for _, want := range []string{
		"结束方式：已手动停止",
		"延迟（毫秒）：无（没有拿到响应的请求）",
		"状态码：无",
		"结果：已完成 1，成功 0，失败 1，已取消 4",
		"第一条错误：Get \"http://a.test/x\": EOF",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("中文 TXT 缺少 %q：\n%s", want, got)
		}
	}
	if strings.Contains(got, "状态码：\n") {
		t.Errorf("没有状态码时不该出现表头：\n%s", got)
	}

	p99 := 61000
	rec = designRecord()
	rec.Result.LatencyMs.P95 = nil
	rec.Result.LatencyMs.P99 = &p99
	got = FormatText(rec, labelsZH)
	if !strings.Contains(got, "95% 延迟超过 60 秒；99% 延迟不超过 61000") {
		t.Errorf("超过 60 秒的百分位写法不对：\n%s", got)
	}
	got = FormatText(rec, labelsEN)
	if !strings.Contains(got, "95% latency over 60 seconds; 99% latency within 61000") {
		t.Errorf("英文超过 60 秒的写法不对：\n%s", got)
	}
}

// TestFormatTextDoesNotEscapeLabels 标签里的 %% 在模板里转义，输出是一个 %。
func TestFormatTextDoesNotEscapeLabels(t *testing.T) {
	got := FormatText(designRecord(), labelsZH)
	if strings.Contains(got, "%%") {
		t.Errorf("输出里还留着 %%：\n%s", got)
	}
}

func TestFormatTextIsLFOnly(t *testing.T) {
	got := FormatText(designRecord(), labelsZH)
	if strings.Contains(got, "\r") {
		t.Error("换行只能用 \\n")
	}
	if !strings.HasSuffix(got, "\n") {
		t.Error("TXT 应以换行结尾")
	}
}
