package app

// 压力测试 app 层用例：入口与不支持请求、参数校验、真实发送跑完写入历史、
// 0 完成不记录。运行中的交互与假 runner 的用例在 loadtest_dialog_test.go，
// 历史与导出分别在 loadtest_history_test.go、loadtest_export_test.go。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo/ui"
)

const loadtestDummyURL = "http://127.0.0.1:1/orders?token=secret"

// ltTestApp makes an isolated app with one clean request tab open.
func ltTestApp(t *testing.T) (*app, *tab) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return ltTestAppWith(t)
}

// ltTestAppWith is ltTestApp without touching the config directory: tests that
// break the history directory set XDG_CONFIG_HOME themselves first.
func ltTestAppWith(t *testing.T) (*app, *tab) {
	t.Helper()
	a := testApp()
	var req *Request
	for _, f := range a.collections[0].Folders {
		if len(f.Requests) > 0 {
			req = f.Requests[0]
			break
		}
	}
	if req == nil && len(a.collections[0].Requests) > 0 {
		req = a.collections[0].Requests[0]
	}
	if req == nil {
		t.Fatal("demo 集合里没有请求")
	}
	a.openRequest(req)
	tb := a.activeRequestTab()
	if tb == nil || tb.Req == nil {
		t.Fatal("请求页签没有打开")
	}
	ltCleanRequest(tb.Req)
	tb.Req.URL = loadtestDummyURL
	tb.Req.Name = "列出订单"
	tb.Req.Method = "GET"
	return a, tb
}

// ltCleanRequest makes the demo request a plain JSON-less GET that the load
// test accepts.
func ltCleanRequest(r *Request) {
	r.Kind = ""
	r.BodyType = ""
	r.BodyRaw = ""
	r.BodyForm = nil
	r.ScriptPre, r.ScriptPost = "", ""
	r.DefaultScriptPre, r.DefaultScriptPost = "", ""
	r.Assertions = nil
	r.TimeoutSec = 0
	r.Params = nil
	r.DefaultParams = nil
	r.Headers = nil
	r.DefaultHeaders = nil
	r.AuthType = "none"
}

// fakeRun is a controllable runner: Wait blocks until the test releases it, so
// "running" and "stopping" states can be observed. Stop only records the call;
// the test decides when the senders exit.
type fakeRun struct {
	mu      sync.Mutex
	snap    loadtest.Stats
	final   loadtest.Stats
	stopped bool
	release chan struct{}
	once    sync.Once
}

func newFakeRun() *fakeRun { return &fakeRun{release: make(chan struct{})} }

func (f *fakeRun) setSnapshot(s loadtest.Stats) {
	f.mu.Lock()
	f.snap = s
	f.mu.Unlock()
}

func (f *fakeRun) setFinal(s loadtest.Stats) {
	f.mu.Lock()
	f.final = s
	f.mu.Unlock()
}

func (f *fakeRun) Stop() {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
}

func (f *fakeRun) Snapshot() loadtest.Stats {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *fakeRun) Wait() loadtest.Stats {
	<-f.release
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.final
}

func (f *fakeRun) wasStopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

func (f *fakeRun) Release() { f.once.Do(func() { close(f.release) }) }

func ltUseFake(t *testing.T, fake *fakeRun) {
	t.Helper()
	prev := loadtestStartRun
	loadtestStartRun = func(loadtest.Config, loadtest.DoFunc) (loadtestRunner, error) {
		return fake, nil
	}
	t.Cleanup(func() { loadtestStartRun = prev })
}

func ltFrame(t *testing.T, a *app) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	return tt
}

func ltClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击「%s」失败：%v", label, err)
	}
	tt.Frame()
}

// ltWait pumps frames until the run's goroutines have exited and the result
// landed. The finish is posted to the main thread, so a Tester only sees it on
// a frame.
func ltWait(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	ch := a.lt.finished
	if ch == nil {
		t.Fatal("没有启动压测")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		tt.Frame()
		select {
		case <-ch:
			return
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("压测没有在 10 秒内结束")
		}
		time.Sleep(time.Millisecond)
	}
}

func ltOpenDialog(t *testing.T, a *app, tb *tab) {
	t.Helper()
	a.openLoadtest(tb)
	if !a.lt.open.Peek() {
		t.Fatal("压力测试弹窗没有打开")
	}
}

// ltDisabled reports whether the control with this accessible name is disabled.
// A Tester click does not fail on a disabled control, it just does nothing.
func ltDisabled(tt *ui.Tester, label string) bool {
	for _, ai := range tt.AccessAll() {
		if ai.Name == label && !ai.Offscreen {
			return ai.Disabled
		}
	}
	return false
}

func ltHistoryRecords(t *testing.T) []loadtest.Record {
	t.Helper()
	recs, err := loadtest.LoadHistory(loadtestHistoryPath())
	if err != nil {
		t.Fatalf("读取历史文件失败：%v", err)
	}
	return recs
}

// TestLoadTestMenuEntry: the ⋯ menu ends with 压力测试 and choosing it opens the
// dialog on the current request.
func TestLoadTestMenuEntry(t *testing.T) {
	a, _ := ltTestApp(t)
	tt := ltFrame(t, a)
	ltClick(t, tt, "请求更多")
	items := menuLabels(tt)
	if len(items) == 0 || items[len(items)-1] != T("压力测试") {
		t.Fatalf("⋯ 菜单最后一项应为「压力测试」，实际=%v", items)
	}
	if err := chooseMenuItem(tt, T("压力测试")); err != nil {
		t.Fatalf("点「压力测试」失败：%v", err)
	}
	tt.Frame()
	if !a.lt.open.Get() {
		t.Fatal("选了「压力测试」但弹窗没有打开")
	}
	for _, want := range []string{"压力测试", "本次测试", "历史记录", "并发数", "停止方式"} {
		if !tt.HasText(want) {
			t.Errorf("弹窗缺少文字「%s」：%q", want, tt.Texts())
		}
	}
	if !tt.HasText("列出订单") || !tt.HasText("http://127.0.0.1:1/orders") {
		t.Errorf("弹窗没有显示目标（名称与主机路径）：%q", tt.Texts())
	}
	if tt.HasText("token=secret") {
		t.Error("弹窗把查询参数也显示出来了")
	}
}

// TestLoadTestUnsupportedRequests: stream, multipart and scripted requests still
// open the dialog, say why they cannot run, and the start button stays off.
func TestLoadTestUnsupportedRequests(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *Request)
		want   string
	}{
		{"sse", func(r *Request) { r.Kind = "sse" }, "流式请求"},
		{"websocket", func(r *Request) { r.Kind = "websocket" }, "流式请求"},
		{"grpc", func(r *Request) { r.Kind = "grpc" }, "流式请求"},
		{"multipart", func(r *Request) { r.BodyType = "multipart" }, "文件上传"},
		{"pre-script", func(r *Request) { r.ScriptPre = "console.log(1)" }, "脚本"},
		{"post-script", func(r *Request) { r.ScriptPost = "console.log(1)" }, "脚本"},
		{"inherited-pre", func(r *Request) { r.DefaultScriptPre = "console.log(1)" }, "脚本"},
		{"inherited-post", func(r *Request) { r.DefaultScriptPost = "console.log(1)" }, "脚本"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tb := ltTestApp(t)
			tc.mutate(tb.Req)
			a.openLoadtest(tb)
			tt := ltFrame(t, a)
			if a.lt.reason == "" {
				t.Fatal("不支持的类型没有给出原因")
			}
			if !tt.HasText(tc.want) {
				t.Errorf("弹窗没有写明原因（含「%s」）：%q", tc.want, tt.Texts())
			}
			if !ltDisabled(tt, "开始压测") {
				t.Error("不支持的请求，「开始压测」仍可用")
			}
			_ = tt.Click("开始压测")
			tt.Frame()
			if a.lt.phaseNum != ltIdle {
				t.Errorf("不支持的请求启动了压测，phase=%d", a.lt.phaseNum)
			}
			if recs := ltHistoryRecords(t); len(recs) != 0 {
				t.Errorf("不支持的请求写了历史：%d 条", len(recs))
			}
		})
	}
}

// TestLoadTestValidation: out-of-range and non-integer inputs show a reason
// under their field and send nothing.
func TestLoadTestValidation(t *testing.T) {
	cases := []struct {
		name   string
		field  string // conc / count / dur
		value  string
		stopBy int
		errSig func(a *app) string
		want   string
	}{
		{"conc-zero", "conc", "0", 0, func(a *app) string { return a.lt.errConc.Get() }, "1 到 200"},
		{"conc-high", "conc", "201", 0, func(a *app) string { return a.lt.errConc.Get() }, "1 到 200"},
		{"conc-text", "conc", "ten", 0, func(a *app) string { return a.lt.errConc.Get() }, "1 到 200"},
		{"count-zero", "count", "0", 0, func(a *app) string { return a.lt.errCnt.Get() }, "1 到 1000000"},
		{"count-high", "count", "1000001", 0, func(a *app) string { return a.lt.errCnt.Get() }, "1 到 1000000"},
		{"count-float", "count", "1.5", 0, func(a *app) string { return a.lt.errCnt.Get() }, "1 到 1000000"},
		{"dur-zero", "dur", "0", 1, func(a *app) string { return a.lt.errDur.Get() }, "1 到 3600"},
		{"dur-high", "dur", "3601", 1, func(a *app) string { return a.lt.errDur.Get() }, "1 到 3600"},
		{"dur-text", "dur", "abc", 1, func(a *app) string { return a.lt.errDur.Get() }, "1 到 3600"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tb := ltTestApp(t)
			fake := newFakeRun()
			ltUseFake(t, fake)
			ltOpenDialog(t, a, tb)
			switch tc.field {
			case "conc":
				a.lt.conc.Set(tc.value)
			case "count":
				a.lt.count.Set(tc.value)
			case "dur":
				a.lt.dur.Set(tc.value)
			}
			a.lt.stopBy.Set(tc.stopBy)
			tt := ltFrame(t, a)
			ltClick(t, tt, "开始压测")
			if a.lt.phaseNum != ltIdle {
				t.Fatalf("非法输入启动了压测，phase=%d", a.lt.phaseNum)
			}
			if got := tc.errSig(a); !strings.Contains(got, tc.want) {
				t.Errorf("字段下方应写明原因（含「%s」），实际=%q", tc.want, got)
			}
			if !tt.HasText(tc.want) {
				t.Errorf("弹窗里看不到原因「%s」：%q", tc.want, tt.Texts())
			}
			if recs := ltHistoryRecords(t); len(recs) != 0 {
				t.Errorf("非法输入写了历史：%d 条", len(recs))
			}
		})
	}
}

// TestLoadTestValidBoundsAccepted: the boundary values start a run (the fake
// runner keeps it from sending anything).
func TestLoadTestValidBoundsAccepted(t *testing.T) {
	cases := []struct {
		name, conc, count, dur string
		stopBy                 int
	}{
		{"min", "1", "1", "1", 0},
		{"max-conc", "200", "100", "30", 0},
		{"max-count", "10", "1000000", "30", 0},
		{"max-dur", "10", "100", "3600", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tb := ltTestApp(t)
			fake := newFakeRun()
			fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeCompleted, Completed: 1, Success: 1})
			ltUseFake(t, fake)
			ltOpenDialog(t, a, tb)
			a.lt.conc.Set(tc.conc)
			a.lt.count.Set(tc.count)
			a.lt.dur.Set(tc.dur)
			a.lt.stopBy.Set(tc.stopBy)
			tt := ltFrame(t, a)
			ltClick(t, tt, "开始压测")
			if a.lt.phaseNum != ltRunning {
				t.Fatalf("合法输入没有开始，phase=%d errConc=%q errCnt=%q errDur=%q", a.lt.phaseNum,
					a.lt.errConc.Get(), a.lt.errCnt.Get(), a.lt.errDur.Get())
			}
			fake.Release()
			ltWait(t, tt, a)
		})
	}
}

// TestLoadTestRunsAgainstServerAndRecordsHistory: a real run against a local
// server completes, writes one local history record with the cleaned target,
// adds nothing to request history, and 再次开始 runs it again.
func TestLoadTestRunsAgainstServerAndRecordsHistory(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a, tb := ltTestApp(t)
	a.history = nil
	tb.Req.Name = "列出订单"
	tb.Req.URL = srv.URL + "/orders?token=secret"
	ltOpenDialog(t, a, tb)
	a.lt.conc.Set("4")
	a.lt.count.Set("8")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	// 本机服务很快，等待协程可能在断言前就已经把结果带回来了。
	if a.lt.phaseNum != ltRunning && a.lt.phaseNum != ltDone {
		t.Fatalf("压测没有开始，phase=%d err=%q", a.lt.phaseNum, a.lt.errRun.Get())
	}
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("压测结束状态不对：phase=%d", a.lt.phaseNum)
	}
	st := a.lt.stats
	if st.Completed != 8 || st.Success != 8 || st.Failed != 0 {
		t.Fatalf("统计不对：completed=%d success=%d failed=%d", st.Completed, st.Success, st.Failed)
	}
	if got := atomic.LoadInt32(&hits); got != 8 {
		t.Errorf("服务端收到 %d 个请求，应为 8", got)
	}
	if !a.lt.hasRec {
		t.Fatal("完成了 8 个请求却没有生成记录")
	}
	rec := a.lt.record
	if rec.Request.Name != "列出订单" || rec.Request.Method != "GET" {
		t.Errorf("记录里的请求摘要不对：%+v", rec.Request)
	}
	if want := srv.URL + "/orders"; rec.Request.Target != want {
		t.Errorf("记录里的目标 %q，应为 %q（不能带查询参数）", rec.Request.Target, want)
	}
	if len(a.history) != 0 {
		t.Errorf("压测写进了请求历史：%d 条", len(a.history))
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 1 || recs[0].ID != rec.ID {
		t.Fatalf("历史文件不对：%d 条，%+v", len(recs), recs)
	}
	if !tt.HasText("结束方式：") || !tt.HasText("导出 JSON") || !tt.HasText("导出 TXT") {
		t.Errorf("结果区缺少内容：%q", tt.Texts())
	}

	// 再次开始：清空上次统计，重新跑一遍，历史再加一条。
	ltClick(t, tt, "再次开始压测")
	if a.lt.phaseNum != ltRunning && a.lt.phaseNum != ltDone {
		t.Fatalf("再次开始没有进入运行状态，phase=%d", a.lt.phaseNum)
	}
	ltWait(t, tt, a)
	tt.Frame()
	if got := atomic.LoadInt32(&hits); got != 16 {
		t.Errorf("再次开始后服务端共收到 %d 个请求，应为 16", got)
	}
	if recs := ltHistoryRecords(t); len(recs) != 2 {
		t.Errorf("再次开始后历史 %d 条，应为 2", len(recs))
	}
}

// TestLoadTestZeroCompletionNotRecorded: a run stopped before any request
// finishes writes no record and cannot be exported.
func TestLoadTestZeroCompletionNotRecorded(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 2})
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeStopped, Cancelled: 2, Dispatched: 2})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("10")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("压测没有开始，phase=%d", a.lt.phaseNum)
	}
	ltClick(t, tt, "停止压测")
	if !fake.wasStopped() {
		t.Error("点停止没有调用 runner.Stop")
	}
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("停止后状态不对：phase=%d", a.lt.phaseNum)
	}
	if a.lt.hasRec {
		t.Error("0 完成却生成了记录")
	}
	if recs := ltHistoryRecords(t); len(recs) != 0 {
		t.Errorf("0 完成写了历史：%d 条", len(recs))
	}
	if !tt.HasText("本次压测没有完成的请求，不保存记录") {
		t.Errorf("缺少 0 完成的说明：%q", tt.Texts())
	}
	if !tt.HasText("已取消 2 个") {
		t.Errorf("没有显示已取消数：%q", tt.Texts())
	}
	saved := false
	prev := loadtestExportSave
	loadtestExportSave = func(string) (string, error) { saved = true; return "", nil }
	t.Cleanup(func() { loadtestExportSave = prev })
	if !ltDisabled(tt, "导出 JSON") || !ltDisabled(tt, "导出 TXT") {
		t.Error("0 完成时导出按钮仍可用")
	}
	_ = tt.Click("导出 JSON")
	tt.Frame()
	if saved {
		t.Error("0 完成时导出按钮仍打开了保存对话框")
	}
}

// TestLoadTestStatusAndFailureTopFive: only the five most frequent status codes
// and the failure kinds that happened are listed.
func TestLoadTestStatusAndFailureTopFive(t *testing.T) {
	codes := []loadtest.StatusCodeCount{
		{Status: 200, Count: 50},
		{Status: 201, Count: 2},
		{Status: 404, Count: 9},
		{Status: 500, Count: 12},
		{Status: 502, Count: 1},
		{Status: 503, Count: 7},
	}
	top := loadtestTopStatusCodes(codes, 5)
	if len(top) != 5 {
		t.Fatalf("取了 %d 个状态码，应为 5", len(top))
	}
	wantOrder := []int{200, 500, 404, 503, 201}
	for i, want := range wantOrder {
		if top[i].Status != want {
			t.Errorf("第 %d 个状态码是 %d，应为 %d（按数量降序）", i+1, top[i].Status, want)
		}
	}
	rows := loadtestFailureRows(loadtest.Failures{Timeout: 3, Connect: 0, Interrupted: 1, Other: 0})
	if len(rows) != 2 {
		t.Fatalf("失败原因 %d 行，应为 2 行（只列发生的）", len(rows))
	}
	if rows[0].count != 3 || rows[0].name != T("超时") {
		t.Errorf("失败原因排序或文案不对：%+v", rows)
	}
}

// TestLoadTestCookiesIsolated: cookies the server sets during a run are kept in
// the run's own jar (later requests carry them), the app's jar is untouched and
// nothing is written to the cookie file.
func TestLoadTestCookiesIsolated(t *testing.T) {
	var withCookie, total int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("lt_sid"); err == nil {
			atomic.AddInt32(&withCookie, 1)
		}
		atomic.AddInt32(&total, 1)
		http.SetCookie(w, &http.Cookie{Name: "lt_sid", Value: "s1", Path: "/"})
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a, tb := ltTestApp(t)
	tb.Req.URL = srv.URL + "/orders"
	if n := len(a.cookies.All()); n != 0 {
		t.Fatalf("夹具里的应用 Cookie 容器不是空的：%d", n)
	}
	ltOpenDialog(t, a, tb)
	a.lt.conc.Set("1")
	a.lt.count.Set("3")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	ltWait(t, tt, a)
	if got := atomic.LoadInt32(&total); got != 3 {
		t.Fatalf("服务端收到 %d 个请求，应为 3", got)
	}
	if got := atomic.LoadInt32(&withCookie); got < 2 {
		t.Errorf("后续请求没有带上服务器下发的 Cookie：%d 个带 Cookie", got)
	}
	if n := len(a.cookies.All()); n != 0 {
		t.Errorf("压测改动了应用的 Cookie 容器：%d 个", n)
	}
	if p := cookiesPath(); p != "" {
		if _, err := os.Stat(p); err == nil {
			t.Error("压测写了 Cookie 文件")
		}
	}
}
