package loadtest

// 记录内容与隐私：目标地址只留协议、主机和路径；第一条错误去掉查询参数与
// 用户名密码并截到 160 字；时间带时区偏移，不写 UTC 的 Z；id 带随机后缀。

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCleanTargetDropsSecrets(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://api.example.com/orders", "https://api.example.com/orders"},
		{"https://api.example.com/orders?token=abc&page=2", "https://api.example.com/orders"},
		{"https://user:pass@api.example.com/orders", "https://api.example.com/orders"},
		{"https://user:pass@api.example.com/orders?token=abc#frag", "https://api.example.com/orders"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"http://127.0.0.1:8080/x/y?a=1", "http://127.0.0.1:8080/x/y"},
		{"https://api.example.com/orders#section", "https://api.example.com/orders"},
		{"", ""},
		{"   ", ""},
		{"http://[::1]:9000/p?a=1", "http://[::1]:9000/p"},
		// 解析不了的地址也要把查询串和用户名切掉。
		{"http://user:pw@host:port/bad path?x=1", "http://host:port/bad path"},
	}
	for _, c := range cases {
		if got := CleanTarget(c.in); got != c.want {
			t.Errorf("CleanTarget(%q) = %q，应为 %q", c.in, got, c.want)
		}
	}
}

func TestCleanErrorDropsQueryAndTruncates(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"去查询参数", `Get "http://api.example.com/orders?token=secret": context deadline exceeded`,
			`Get "http://api.example.com/orders": context deadline exceeded`},
		{"去用户名密码", `Get "https://admin:pw@api.example.com/orders?a=1": EOF`,
			`Get "https://api.example.com/orders": EOF`},
		{"两条地址都处理", `Post "http://a.test/x?k=1": redirect to "http://b.test/y?k=2" failed`,
			`Post "http://a.test/x": redirect to "http://b.test/y" failed`},
		{"没有地址时原样保留", "dial tcp 127.0.0.1:9: connect: connection refused",
			"dial tcp 127.0.0.1:9: connect: connection refused"},
		{"换行压成空格", "line one\nline two\r\nline three", "line one line two line three"},
		{"空文本", "   ", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CleanError(c.in); got != c.want {
				t.Errorf("CleanError = %q，应为 %q", got, c.want)
			}
		})
	}

	long := "x" + strings.Repeat("长", 200)
	got := CleanError(long)
	if n := utf8.RuneCountInString(got); n != 160 {
		t.Errorf("截断后 %d 个字，应为 160", n)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("截断后应以省略号收尾：%q", got[len(got)-6:])
	}
	if CleanError(strings.Repeat("短", 160)) != strings.Repeat("短", 160) {
		t.Error("正好 160 字不应被截断")
	}
}

func TestNewIDShape(t *testing.T) {
	zone := time.FixedZone("", 8*3600)
	at := time.Date(2026, 12, 31, 16, 15, 2, 0, zone)
	id := NewID(at)
	if !regexp.MustCompile(`^20261231-161502-[0-9a-f]{4}$`).MatchString(id) {
		t.Errorf("id = %q，应为 20261231-161502-xxxx", id)
	}
	// 时间按本地时区取：换个时区看到的小时数不同，但格式一样。
	if got := NewID(at.UTC()); !regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{4}$`).MatchString(got) {
		t.Errorf("UTC 时间下 id = %q", got)
	}
}

func TestNewRecordFields(t *testing.T) {
	zone := time.FixedZone("", 8*3600)
	started := time.Date(2026, 12, 31, 16, 15, 2, 0, zone)
	ended := started.Add(4123 * time.Millisecond)
	p95, p99 := 23, 31
	stats := Stats{
		Outcome:     OutcomeStopped,
		StartedAt:   started,
		EndedAt:     ended,
		Elapsed:     4123 * time.Millisecond,
		Completed:   100,
		Success:     90,
		Failed:      10,
		Cancelled:   2,
		SuccessRate: 0.9,
		PerSecond:   24.3,
		Latency:     &LatencyStats{Min: 18, Average: 22.4, P95: &p95, P99: &p99, Max: 95},
		StatusCodes: []StatusCodeCount{{Status: 200, Count: 90}, {Status: 500, Count: 10}},
		Failures:    Failures{Timeout: 3},
		FirstError:  `Get "http://a.test/x?k=1": EOF`,
	}
	rec := NewRecord(RequestSummary{
		Name: "列出订单", Method: "get",
		Target:     "https://user:pw@api.example.com/orders?token=abc#x",
		Collection: "示例集合",
	}, Config{Concurrency: 10, Count: 100, StopBy: StopByCount, DurationSec: 30}, stats)

	if rec.Kind != Kind || rec.Version != Version {
		t.Errorf("kind/version = %q/%d", rec.Kind, rec.Version)
	}
	if !regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{4}$`).MatchString(rec.ID) {
		t.Errorf("id = %q", rec.ID)
	}
	if rec.Request.Method != "GET" {
		t.Errorf("方法应大写：%q", rec.Request.Method)
	}
	if rec.Request.Target != "https://api.example.com/orders" {
		t.Errorf("目标未清理：%q", rec.Request.Target)
	}
	if rec.Config.StopBy != "count" || rec.Config.Count != 100 || rec.Config.DurationSec != 0 {
		t.Errorf("配置 = %+v，未用的秒数应写 0", rec.Config)
	}
	if rec.Result.Outcome != "stopped" || rec.Result.ElapsedMs != 4123 || rec.Result.Cancelled != 2 {
		t.Errorf("结果 = %+v", rec.Result)
	}
	if rec.Result.FirstError != `Get "http://a.test/x": EOF` {
		t.Errorf("第一条错误 = %q", rec.Result.FirstError)
	}
	if rec.Result.LatencyMs == nil || *rec.Result.LatencyMs.P95 != 23 {
		t.Errorf("延迟 = %+v", rec.Result.LatencyMs)
	}
}

// TestRecordTimesKeepNumericOffset 时间一律带偏移量，即使机器时区是 UTC 也不写 Z。
func TestRecordTimesKeepNumericOffset(t *testing.T) {
	at := time.Date(2026, 12, 31, 16, 15, 2, 0, time.UTC)
	rec := NewRecord(RequestSummary{Method: "GET", Target: "http://a.test/x"}, Config{
		Concurrency: 1, StopBy: StopByCount, Count: 1,
	}, Stats{Outcome: OutcomeCompleted, StartedAt: at, EndedAt: at.Add(time.Second), Elapsed: time.Second})
	if strings.HasSuffix(rec.Result.StartedAt, "Z") || strings.Contains(rec.Result.StartedAt, "Z") {
		t.Errorf("时间不该用 Z：%q", rec.Result.StartedAt)
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$`).MatchString(rec.Result.StartedAt) {
		t.Errorf("时间格式 = %q", rec.Result.StartedAt)
	}
}

// TestNewRecordKeepsEmptyStatusCodesAsArray 没有状态码时 JSON 要写 []，不是 null。
func TestNewRecordKeepsEmptyStatusCodesAsArray(t *testing.T) {
	at := time.Now()
	rec := NewRecord(RequestSummary{Method: "GET", Target: "http://a.test/x"}, Config{
		Concurrency: 1, StopBy: StopByDuration, DurationSec: 5,
	}, Stats{Outcome: OutcomeTimeUp, StartedAt: at, EndedAt: at.Add(time.Second), Elapsed: time.Second})
	if rec.Result.StatusCodes == nil {
		t.Fatal("StatusCodes 不能是 nil")
	}
	if rec.Config.Count != 0 || rec.Config.DurationSec != 5 {
		t.Errorf("配置 = %+v", rec.Config)
	}
	if rec.Result.LatencyMs != nil {
		t.Errorf("没有样本时延迟应为 nil：%+v", rec.Result.LatencyMs)
	}
}

// TestCleanErrorKeepsURLPunctuationInside 地址里的逗号、分号、括号与单引号是合法
// URL 字符：遇到它们不能把地址截断，否则后面的查询串会原样留在错误文本里。
func TestCleanErrorKeepsURLPunctuationInside(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			"查询串里的逗号",
			`Get "http://127.0.0.1:9/x?ids=1,2&token=secret": dial tcp 127.0.0.1:9: connect: connection refused`,
			`Get "http://127.0.0.1:9/x": dial tcp 127.0.0.1:9: connect: connection refused`,
		},
		{
			"路径里的分号",
			`Get "http://127.0.0.1:9/a;b?token=secret": EOF`,
			`Get "http://127.0.0.1:9/a;b": EOF`,
		},
		{
			"查询串里的括号与逗号",
			`Get "http://a.test/x?q=(1,2)&token=secret": EOF`,
			`Get "http://a.test/x": EOF`,
		},
		{
			"查询串里的单引号",
			`Get "http://a.test/x?q=it's&token=secret": EOF`,
			`Get "http://a.test/x": EOF`,
		},
		{
			"地址前面的逗号不影响起始位置",
			`failed: Post "http://a.test/x?token=secret": EOF`,
			`failed: Post "http://a.test/x": EOF`,
		},
		{
			"地址尾部属于句子的标点留给后文",
			`failed to reach http://a.test/x, retrying`,
			`failed to reach http://a.test/x, retrying`,
		},
		{
			"地址尾部括号留给后文",
			`proxy error (http://a.test/x?token=secret); retry`,
			`proxy error (http://a.test/x); retry`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := CleanError(c.in)
			if got != c.want {
				t.Errorf("CleanError = %q，应为 %q", got, c.want)
			}
			for _, secret := range []string{"token=secret", "&token", "secret"} {
				if strings.Contains(got, secret) {
					t.Errorf("错误文本里还留着敏感值 %q：%q", secret, got)
				}
			}
		})
	}
}
