package app

// 端到端：真实窗口事件循环 + httptest 真实服务，走完单接口压力测试的完整链路。
// 覆盖完整业务流、按时间到点、手动停止、关闭确认与退出取消、历史边界与导出。

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// e2eRealWindow creates an app with its own real window and event loop, plus a
// clean request tab whose URL the test fills in. The window's timer loop is
// what drives the 200 ms refresh and Window.Update result delivery.
func e2eRealWindow(t *testing.T) (*app, *tab) {
	t.Helper()
	return e2eRealWindowWith(t, nil)
}

// e2eRealWindowWith lets a test prepare the config dir before the app opens it
// (preloading a history file, blocking the app directory).
func e2eRealWindowWith(t *testing.T, prepare func(dir string)) (*app, *tab) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if prepare != nil {
		prepare(dir)
	}
	var a *app
	var tb *tab
	runOnMain(func() {
		a = testApp()
		a.history = nil
		a.openRequest(&Request{ID: "e2e-request", Kind: "http", Name: "列出订单", Method: "GET", URL: "http://127.0.0.1:1/orders"})
		tb = a.activeRequestTab()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "qa-loadtest-e2e",
			Width:   1120,
			Height:  760,
			Content: ui.View(a.view),
		})
	})
	if a == nil || tb == nil || tb.Req == nil {
		t.Fatal("真实窗口或请求页签没有建好")
	}
	t.Cleanup(func() {
		// Stop any run and let its finish callback land on the main thread
		// before t.Setenv restores XDG_CONFIG_HOME: the callback may write the
		// history file, and it must not reach the developer's real config dir.
		runOnMain(func() {
			if a.lt != nil && a.lt.runner != nil {
				a.cancelLoadtest()
			}
		})
		waitUntil(3*time.Second, func() bool {
			done := false
			runOnMain(func() { done = a.lt == nil || a.lt.runner == nil })
			return done
		})
		runOnMain(func() {
			if a.win != nil {
				a.win.Destroy()
			}
		})
	})
	return a, tb
}

// e2eState is what a test reads from the app on the main thread. Every field
// is copied there, so the test goroutine never touches live app state.
type e2eState struct {
	open        bool
	phase       int
	stats       loadtest.Stats
	hasRec      bool
	record      loadtest.Record
	hist        []loadtest.Record
	histErr     string
	histLoadErr string
	seg         int
	showDetail  bool
	selID       string
	confirmOpen bool
	confirmText string
	confirmOK   string
	curExport   loadtestNote
	histExport  loadtestNote
	errRun      string
	runnerBusy  bool
	clientGone  bool
}

func e2eSnap(a *app) e2eState {
	var s e2eState
	runOnMain(func() {
		lt := a.lt
		if lt == nil {
			return
		}
		s.open = lt.open.Peek()
		s.phase = lt.phaseNum
		s.stats = lt.stats
		s.hasRec = lt.hasRec
		s.record = lt.record
		s.hist = append([]loadtest.Record(nil), lt.hist...)
		s.histErr = lt.histErr
		s.histLoadErr = lt.histLoadErr
		s.seg = lt.seg.Peek()
		s.showDetail = lt.showDetail
		s.selID = lt.selID
		s.confirmOpen = a.confirmOpen.Get()
		s.confirmText = a.confirmText
		s.confirmOK = a.confirmOK
		s.curExport = lt.curExport
		s.histExport = lt.histExport
		s.errRun = lt.errRun.Get()
		s.runnerBusy = lt.runner != nil
		s.clientGone = lt.client == nil
	})
	return s
}

// e2eConfirmRun does what the confirm dialog's primary button does: clear the
// confirm state and run the captured action.
func e2eConfirmRun(a *app) {
	runOnMain(func() {
		run := a.confirmRun
		a.confirmOpen.Set(false)
		a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
		if run != nil {
			run()
		}
	})
}

// e2eStart opens the dialog (if not already open), sets the two inputs and
// starts the run on the main thread.
func e2eStart(t *testing.T, a *app, tb *tab, conc, count, dur string, byTime bool) {
	t.Helper()
	runOnMain(func() {
		if !a.lt.open.Peek() {
			a.openLoadtest(tb)
		}
		a.lt.conc.Set(conc)
		a.lt.count.Set(count)
		a.lt.dur.Set(dur)
		if byTime {
			a.lt.stopBy.Set(1)
		} else {
			a.lt.stopBy.Set(0)
		}
		a.loadtestStart()
	})
	if err := e2eSnap(a).errRun; err != "" {
		t.Fatalf("压测没有开始：%s", err)
	}
}

// e2eWaitFinished waits until the run's finish callback has been applied on
// the main thread: no runner is left and the phase is no longer running.
func e2eWaitFinished(t *testing.T, a *app, timeout time.Duration) e2eState {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		s := e2eSnap(a)
		if !s.runnerBusy && s.phase != ltRunning {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("压测 %s 内没有结束：phase=%d runner=%v", timeout, s.phase, s.runnerBusy)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func e2eWaitCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	if !waitUntil(timeout, cond) {
		t.Fatalf("%s 内没有等到：%s", timeout, what)
	}
}

func e2eHistoryPath(t *testing.T) string {
	t.Helper()
	want := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), channel.AppDir(), "loadtest-history.jsonl")
	if got := loadtestHistoryPath(); got != want {
		t.Fatalf("历史文件路径 = %q，应为 %q", got, want)
	}
	return want
}

func e2eReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return b
}

func e2eFileBytes(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// e2eExportTo replaces loadtestExportSave with a fixed destination and runs
// one export on the main thread. hist selects the history-detail note.
func e2eExportTo(t *testing.T, a *app, rec loadtest.Record, ext, out string, hist bool) (string, loadtestNote) {
	t.Helper()
	prev := loadtestExportSave
	var gotName string
	loadtestExportSave = func(name string) (string, error) {
		gotName = name
		return out, nil
	}
	t.Cleanup(func() { loadtestExportSave = prev })
	var note loadtestNote
	runOnMain(func() {
		if hist {
			a.loadtestExport(rec, ext, &a.lt.histExport)
			note = a.lt.histExport
		} else {
			a.loadtestExport(rec, ext, &a.lt.curExport)
			note = a.lt.curExport
		}
	})
	return gotName, note
}

// e2eSecrets are the values a record and an export must never contain.
var e2eSecrets = []string{
	"querysecret", "appuser", "apppass", "headersecret", "bodysecret", "cookiesecret", "authsecret",
}

func e2eAssertNoSecrets(t *testing.T, what string, data string) {
	t.Helper()
	for _, secret := range e2eSecrets {
		if strings.Contains(data, secret) {
			t.Errorf("%s 里出现了敏感值 %q：%s", what, secret, data)
		}
	}
	for _, key := range []string{`"headers"`, `"body"`, `"cookies"`, `"cookie"`, `"X-Secret"`, "X-Secret"} {
		if strings.Contains(data, key) {
			t.Errorf("%s 里出现了不应保存的字段 %s", what, key)
		}
	}
}

type e2eObserved struct {
	method, path          string
	queryToken, queryPage string
	xSecret, xTrace       string
	auth, cookie, ctype   string
	item, secret          string
	hasServerCookie       bool
	status                int
	started               time.Time
}

// TestLoadTestE2EFullFlow is the whole journey: a request carrying query
// parameters, headers, a JSON body with variables, bearer auth and a Cookie
// from the app jar; a concurrent 5 x 20 run against a real httptest server
// where every fifth response is a 500; the history file, its permissions and
// privacy; request history untouched; both exports from the current result and
// from the history detail; then a second app reading the same config dir.
func TestLoadTestE2EFullFlow(t *testing.T) {
	var mu sync.Mutex
	var obs []e2eObserved
	var hits, inFlight, maxInFlight atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		cur := inFlight.Add(1)
		for {
			old := maxInFlight.Load()
			if cur <= old || maxInFlight.CompareAndSwap(old, cur) {
				break
			}
		}
		defer inFlight.Add(-1)
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		item, _ := m["item"].(string)
		secret, _ := m["secret"].(string)
		cookie := r.Header.Get("Cookie")
		o := e2eObserved{
			method: r.Method, path: r.URL.Path,
			queryToken: r.URL.Query().Get("token"), queryPage: r.URL.Query().Get("page"),
			xSecret: r.Header.Get("X-Secret"), xTrace: r.Header.Get("X-Trace"),
			auth: r.Header.Get("Authorization"), cookie: cookie,
			ctype: r.Header.Get("Content-Type"), item: item, secret: secret,
			hasServerCookie: strings.Contains(cookie, "srv=servercookie"),
			started:         time.Now(),
		}
		time.Sleep(30 * time.Millisecond)
		http.SetCookie(w, &http.Cookie{Name: "srv", Value: "servercookie", Path: "/"})
		status := http.StatusOK
		if n%5 == 0 {
			status = http.StatusInternalServerError
		}
		o.status = status
		mu.Lock()
		obs = append(obs, o)
		mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	a, tb := e2eRealWindow(t)
	histPath := e2eHistoryPath(t)

	// The app's own cookie jar holds one cookie valid for the target.
	targetURL, err := url.Parse(srv.URL + "/api/orders")
	if err != nil {
		t.Fatal(err)
	}
	runOnMain(func() {
		a.cookies.SetCookies(targetURL, []*http.Cookie{{Name: "session", Value: "cookiesecret", Path: "/"}})
	})
	cookiesFile := cookiesPath()
	cookieBytesBefore, cookieFileBefore := e2eFileBytes(cookiesFile)
	var jarBefore []string
	runOnMain(func() {
		for _, c := range a.cookies.Cookies(targetURL) {
			jarBefore = append(jarBefore, c.Name+"="+c.Value)
		}
	})

	userinfo := strings.Replace(srv.URL, "http://", "http://appuser:apppass@", 1)
	var collName string
	runOnMain(func() {
		tb.Req.Name = "列出订单"
		tb.Req.Method = "POST"
		tb.Req.URL = userinfo + "/api/orders?token=querysecret"
		tb.Req.Params = []KV{{Name: "page", Value: "2", Enabled: true}}
		tb.Req.Headers = []KV{
			{Name: "X-Secret", Value: "headersecret", Enabled: true},
			{Name: "X-Trace", Value: "{{who}}-trace", Enabled: true},
		}
		tb.Req.BodyType = "json"
		tb.Req.BodyRaw = `{"item":"{{who}}","secret":"bodysecret"}`
		tb.Req.AuthType = "bearer"
		tb.Req.AuthToken = "authsecret"
		tb.Req.BodyForm = nil
		tb.Req.ScriptPre, tb.Req.ScriptPost = "", ""
		tb.Req.DefaultScriptPre, tb.Req.DefaultScriptPost = "", ""
		tb.Req.Assertions = nil
		tb.Req.Vars = []KV{{Name: "who", Value: "小明", Enabled: true}}
		tb.Req.TimeoutSec = 5
		if c := a.currentCollection(); c != nil {
			collName = c.Name
		}
	})
	histFileBefore, histFileHad := e2eFileBytes(mustHistoryFile(t))

	e2eStart(t, a, tb, "5", "20", "30", false)
	snap := e2eWaitFinished(t, a, 10*time.Second)
	if snap.phase != ltDone {
		t.Fatalf("结束状态 phase=%d，应为 %d", snap.phase, ltDone)
	}
	if !snap.open {
		t.Error("压测结束后弹窗不应自己关闭")
	}

	// Server-side facts.
	if got := hits.Load(); got != 20 {
		t.Errorf("服务端收到 %d 个请求，应为正好 20", got)
	}
	maxSeen := maxInFlight.Load()
	if maxSeen > 5 {
		t.Errorf("最大同时在途 %d，超过并发 5", maxSeen)
	}
	if maxSeen <= 1 {
		t.Errorf("最大同时在途 %d，并发没有生效", maxSeen)
	}
	mu.Lock()
	seen := append([]e2eObserved(nil), obs...)
	mu.Unlock()
	if len(seen) != 20 {
		t.Fatalf("服务端记录 %d 条，应为 20", len(seen))
	}
	n500 := 0
	withServerCookie := 0
	for i, o := range seen {
		if o.status == http.StatusInternalServerError {
			n500++
		}
		if o.hasServerCookie {
			withServerCookie++
		}
		if o.method != "POST" || o.path != "/api/orders" {
			t.Errorf("第 %d 个请求方法与路径不对：%s %s", i+1, o.method, o.path)
		}
		if o.queryToken != "querysecret" || o.queryPage != "2" {
			t.Errorf("第 %d 个请求查询参数不对：token=%q page=%q", i+1, o.queryToken, o.queryPage)
		}
		if o.xSecret != "headersecret" || o.xTrace != "小明-trace" {
			t.Errorf("第 %d 个请求头不对：X-Secret=%q X-Trace=%q", i+1, o.xSecret, o.xTrace)
		}
		if o.auth != "Bearer authsecret" {
			t.Errorf("第 %d 个请求认证头不对：%q", i+1, o.auth)
		}
		if !strings.Contains(o.ctype, "application/json") {
			t.Errorf("第 %d 个请求 Content-Type 不对：%q", i+1, o.ctype)
		}
		if o.item != "小明" || o.secret != "bodysecret" {
			t.Errorf("第 %d 个请求体解析不对：item=%q secret=%q", i+1, o.item, o.secret)
		}
		if !strings.Contains(o.cookie, "session=cookiesecret") {
			t.Errorf("第 %d 个请求没有带上原有 Cookie：%q", i+1, o.cookie)
		}
	}
	if n500 != 4 {
		t.Errorf("服务端返回了 %d 个 500，应为 4", n500)
	}
	if withServerCookie < 10 {
		t.Errorf("只有 %d 个请求带上了压测中下发的 Cookie，后续请求应带上", withServerCookie)
	}

	// Statistics from the dialog state.
	st := snap.stats
	if st.Outcome != loadtest.OutcomeCompleted || st.Completed != 20 || st.Success != 16 || st.Failed != 4 || st.Cancelled != 0 {
		t.Errorf("统计不对：outcome=%q completed=%d success=%d failed=%d cancelled=%d", st.Outcome, st.Completed, st.Success, st.Failed, st.Cancelled)
	}
	if st.SuccessRate != 0.8 {
		t.Errorf("成功率 = %v，应为 0.8", st.SuccessRate)
	}
	if st.PerSecond <= 0 || st.Elapsed <= 0 {
		t.Errorf("每秒完成或用时不对：%v %v", st.PerSecond, st.Elapsed)
	}
	if len(st.StatusCodes) != 2 || st.StatusCodes[0] != (loadtest.StatusCodeCount{Status: 200, Count: 16}) ||
		st.StatusCodes[1] != (loadtest.StatusCodeCount{Status: 500, Count: 4}) {
		t.Errorf("状态码分布不对：%+v", st.StatusCodes)
	}
	if st.Latency == nil || st.Latency.P95 == nil || st.Latency.P99 == nil {
		t.Errorf("拿到响应的请求应有延迟与百分位：%+v", st.Latency)
	} else if st.Latency.Min <= 0 || st.Latency.Max < st.Latency.Min || *st.Latency.P99 < *st.Latency.P95 {
		t.Errorf("延迟不合理：%+v", st.Latency)
	}
	if st.Failures != (loadtest.Failures{}) || st.FirstError != "" {
		t.Errorf("不应有失败原因或第一条错误：%+v %q", st.Failures, st.FirstError)
	}
	if !snap.hasRec {
		t.Fatal("完成了 20 个请求却没有生成记录")
	}

	// The app jar and its file must be untouched by the run: the server-set
	// cookie only lived in the run's isolated jar.
	var jarAfter []string
	runOnMain(func() {
		for _, c := range a.cookies.Cookies(targetURL) {
			jarAfter = append(jarAfter, c.Name+"="+c.Value)
		}
	})
	if strings.Join(jarAfter, ",") != strings.Join(jarBefore, ",") {
		t.Errorf("应用自己的 Cookie 被压测改动了：%v → %v", jarBefore, jarAfter)
	}
	if after, ok := e2eFileBytes(cookiesFile); ok != cookieFileBefore || after != cookieBytesBefore {
		t.Errorf("压测写动了 Cookie 文件：exists=%v（原 %v）", ok, cookieFileBefore)
	}

	// History file: exactly one record, right permissions, no secrets.
	info, err := os.Stat(histPath)
	if err != nil {
		t.Fatalf("历史文件没有生成：%v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("历史文件权限 = %o，应为 600", info.Mode().Perm())
	}
	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(filepath.Dir(histPath))
		if err != nil {
			t.Fatal(err)
		}
		if perm := dirInfo.Mode().Perm(); perm != 0o700 {
			t.Errorf("历史目录权限 = %o，应为 700", perm)
		}
	}
	rawHist := string(e2eReadFile(t, histPath))
	if n := strings.Count(rawHist, "\n"); n != 1 {
		t.Errorf("历史文件有 %d 行，应为 1 行", n)
	}
	e2eAssertNoSecrets(t, "历史文件", rawHist)
	recs, err := loadtest.LoadHistory(histPath)
	if err != nil || len(recs) != 1 {
		t.Fatalf("历史文件读回 %d 条（%v），应为 1", len(recs), err)
	}
	rec := recs[0]
	wantTarget := srv.URL + "/api/orders"
	if rec.Kind != loadtest.Kind || rec.Version != loadtest.Version || rec.ID != snap.record.ID {
		t.Errorf("记录头不对：kind=%q version=%d id=%q", rec.Kind, rec.Version, rec.ID)
	}
	if rec.Request.Name != "列出订单" || rec.Request.Method != "POST" ||
		rec.Request.Target != wantTarget || rec.Request.Collection != collName {
		t.Errorf("请求摘要不对：%+v（目标应为 %q，集合应为 %q）", rec.Request, wantTarget, collName)
	}
	if rec.Config.Concurrency != 5 || rec.Config.Count != 20 || rec.Config.StopBy != "count" || rec.Config.DurationSec != 0 {
		t.Errorf("配置不对：%+v", rec.Config)
	}
	r := rec.Result
	if r.Outcome != "completed" || r.Completed != 20 || r.Success != 16 || r.Failed != 4 || r.Cancelled != 0 {
		t.Errorf("记录结果不对：%+v", r)
	}
	if r.SuccessRate != 0.8 || r.CompletedPerSecond <= 0 || r.ElapsedMs <= 0 {
		t.Errorf("成功率/每秒完成/用时不对：%+v", r)
	}
	if strings.HasSuffix(r.StartedAt, "Z") || !strings.ContainsAny(r.StartedAt, "+-") {
		t.Errorf("开始时间应带数字时区偏移：%q", r.StartedAt)
	}
	if r.LatencyMs == nil || r.LatencyMs.P95 == nil || r.LatencyMs.P99 == nil {
		t.Errorf("记录里的延迟不全：%+v", r.LatencyMs)
	}
	if len(r.StatusCodes) != 2 || r.StatusCodes[0].Status != 200 || r.StatusCodes[0].Count != 16 ||
		r.StatusCodes[1].Status != 500 || r.StatusCodes[1].Count != 4 {
		t.Errorf("记录里的状态码不对：%+v", r.StatusCodes)
	}
	if r.Failures != (loadtest.Failures{}) || r.FirstError != "" {
		t.Errorf("记录里的失败原因不对：%+v %q", r.Failures, r.FirstError)
	}

	// The request history is untouched, both in memory and on disk.
	if len(a.history) != 0 {
		t.Errorf("压测写进了请求历史：%d 条", len(a.history))
	}
	if histFile, ok := e2eFileBytes(mustHistoryFile(t)); ok != histFileHad || histFile != histFileBefore {
		t.Errorf("请求历史文件被压测改动了：exists=%v（原 %v）", ok, histFileHad)
	}

	// Export the current result as JSON and TXT.
	outDir := t.TempDir()
	jsonPath := filepath.Join(outDir, "current.json")
	name, note := e2eExportTo(t, a, snap.record, "json", jsonPath, false)
	if name != "loadtest-列出订单-"+rec.ID[:15]+".json" {
		t.Errorf("默认文件名 = %q，应为带请求名与开始时间的名字", name)
	}
	if note.err || note.text != "已导出 current.json" {
		t.Errorf("导出提示不对：%+v", note)
	}
	rawJSON := string(e2eReadFile(t, jsonPath))
	e2eAssertNoSecrets(t, "导出的 JSON", rawJSON)
	var parsed loadtest.Record
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		t.Fatalf("导出的 JSON 解析失败：%v", err)
	}
	if parsed.ID != rec.ID || parsed.Request.Target != wantTarget || parsed.Result.Completed != 20 ||
		parsed.Result.Success != 16 || parsed.Result.Failed != 4 || len(parsed.Result.StatusCodes) != 2 {
		t.Errorf("导出的 JSON 与记录不一致：%+v", parsed)
	}
	var generic map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &generic); err != nil {
		t.Fatal(err)
	}
	jr := generic["result"].(map[string]any)
	for key, want := range map[string]float64{"completed": 20, "success": 16, "failed": 4, "cancelled": 0, "successRate": 0.8} {
		if got, ok := jr[key].(float64); !ok || got != want {
			t.Errorf("JSON result.%s = %v，应为 %v", key, jr[key], want)
		}
	}
	codes := jr["statusCodes"].([]any)
	if len(codes) != 2 {
		t.Fatalf("JSON statusCodes 有 %d 项，应为 2", len(codes))
	}
	first := codes[0].(map[string]any)
	if first["status"].(float64) != 200 || first["count"].(float64) != 16 {
		t.Errorf("JSON 第一项状态码不对：%v", first)
	}
	if strings.Contains(rawJSON, "token=") || strings.Contains(rawJSON, "appuser") {
		t.Error("导出的 JSON 含查询串或用户名")
	}

	txtPath := filepath.Join(outDir, "current.txt")
	name, note = e2eExportTo(t, a, snap.record, "txt", txtPath, false)
	if name != "loadtest-列出订单-"+rec.ID[:15]+".txt" {
		t.Errorf("TXT 默认文件名 = %q", name)
	}
	if note.err || note.text != "已导出 current.txt" {
		t.Errorf("TXT 导出提示不对：%+v", note)
	}
	rawTXT := string(e2eReadFile(t, txtPath))
	e2eAssertNoSecrets(t, "导出的 TXT", rawTXT)
	for _, want := range []string{
		"压力测试结果（记录 " + rec.ID + "）",
		"请求：POST " + wantTarget,
		"名称：列出订单（集合：" + collName + "）",
		"设置：并发 5；按次数；总请求数 20",
		"结束方式：已完成",
		"结果：已完成 20，成功 16，失败 4，已取消 0",
		"成功率：80.0%",
		"每秒完成：",
		"延迟（毫秒）：平均 ",
		"状态码：",
		"  200 × 16",
		"  500 × 4",
		"失败原因：",
		"  超时 0",
		"  连接失败 0",
		"  发送或读取中断 0",
		"  其他 0",
		"第一条错误：（无）",
	} {
		if !strings.Contains(rawTXT, want) {
			t.Errorf("TXT 缺少 %q：\n%s", want, rawTXT)
		}
	}
	histAfterExports := string(e2eReadFile(t, histPath))
	if histAfterExports != rawHist {
		t.Error("导出改动了历史文件")
	}

	// Read history from disk, open the detail and export both formats again.
	runOnMain(func() {
		a.loadtestLoadHistory()
		a.lt.seg.Set(1)
		a.loadtestOpenDetail(rec.ID)
	})
	st2 := e2eSnap(a)
	if len(st2.hist) != 1 || st2.hist[0].ID != rec.ID {
		t.Fatalf("历史列表读回 %d 条，应与刚写的 1 条一致：%+v", len(st2.hist), st2.hist)
	}
	if !st2.showDetail || st2.selID != rec.ID {
		t.Errorf("进详情失败：showDetail=%v selID=%q", st2.showDetail, st2.selID)
	}
	detailJSON := filepath.Join(outDir, "detail.json")
	_, note = e2eExportTo(t, a, rec, "json", detailJSON, true)
	if note.err || note.text != "已导出 detail.json" {
		t.Errorf("历史详情导出 JSON 提示不对：%+v", note)
	}
	detailTXT := filepath.Join(outDir, "detail.txt")
	_, note = e2eExportTo(t, a, rec, "txt", detailTXT, true)
	if note.err || note.text != "已导出 detail.txt" {
		t.Errorf("历史详情导出 TXT 提示不对：%+v", note)
	}
	if got := string(e2eReadFile(t, detailJSON)); got != rawJSON {
		t.Error("历史详情导出的 JSON 与当前结果导出的不一致")
	}
	if got := string(e2eReadFile(t, detailTXT)); got != rawTXT {
		t.Error("历史详情导出的 TXT 与当前结果导出的不一致")
	}
	if len(e2eHistoryRecords(t, histPath)) != 1 {
		t.Error("导出后历史条数变了")
	}

	// Close, then a fresh app on the same config dir still sees and exports it.
	runOnMain(func() { a.loadtestClose() })
	if s := e2eSnap(a); s.open || s.phase != ltIdle || s.hasRec {
		t.Errorf("关闭后本次测试没有清掉：open=%v phase=%d hasRec=%v", s.open, s.phase, s.hasRec)
	}
	var reloadPath string
	runOnMain(func() {
		a2 := testApp()
		a2.openRequest(&Request{ID: "e2e-reload", Kind: "http", Name: "列出订单", Method: "GET", URL: srv.URL + "/orders"})
		a2.openLoadtest(a2.activeRequestTab())
		if len(a2.lt.hist) != 1 || a2.lt.hist[0].ID != rec.ID {
			t.Errorf("重开应用后历史列表 = %+v，应看到 %q", a2.lt.hist, rec.ID)
		}
		if a2.lt.histLoadErr != "" {
			t.Errorf("重开应用读取历史报错：%q", a2.lt.histLoadErr)
		}
		a2.loadtestOpenDetail(rec.ID)
		reloadPath = filepath.Join(outDir, "reloaded.json")
		prev := loadtestExportSave
		loadtestExportSave = func(string) (string, error) { return reloadPath, nil }
		defer func() { loadtestExportSave = prev }()
		if sel, ok := a2.loadtestSelected(); !ok {
			t.Error("重开后详情里找不到这条记录")
		} else {
			a2.loadtestExport(sel, "json", &a2.lt.histExport)
		}
	})
	if reloaded := string(e2eReadFile(t, reloadPath)); reloaded != rawJSON {
		t.Error("重开应用导出的 JSON 与原来不一致")
	}
}

func mustHistoryFile(t *testing.T) string {
	t.Helper()
	p, err := historyFile()
	if err != nil {
		t.Fatalf("请求历史路径失败：%v", err)
	}
	return p
}

func e2eHistoryRecords(t *testing.T, path string) []loadtest.Record {
	t.Helper()
	recs, err := loadtest.LoadHistory(path)
	if err != nil {
		t.Fatalf("读取历史文件失败：%v", err)
	}
	return recs
}

// e2eRecord builds a stored record for a fixture.
func e2eRecord(name string, started time.Time, completed int) loadtest.Record {
	stats := loadtest.Stats{
		Outcome:     loadtest.OutcomeCompleted,
		StartedAt:   started,
		EndedAt:     started.Add(time.Second),
		Elapsed:     time.Second,
		Dispatched:  completed,
		Completed:   completed,
		Success:     completed,
		SuccessRate: 1,
		PerSecond:   float64(completed),
		StatusCodes: []loadtest.StatusCodeCount{{Status: 200, Count: completed}},
	}
	return loadtest.NewRecord(loadtest.RequestSummary{
		Name: name, Method: "GET", Target: "http://example.test/orders?token=x", Collection: "示例集合",
	}, loadtest.Config{Concurrency: 2, Count: completed, StopBy: loadtest.StopByCount}, stats)
}

type e2eBlockServer struct {
	fast      int
	hits      atomic.Int32
	fastDone  atomic.Int32
	active    atomic.Int32
	cancelled atomic.Int32
	srv       *httptest.Server
}

func e2eNewBlockServer(fast int) *e2eBlockServer {
	b := &e2eBlockServer{fast: fast}
	b.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(b.hits.Add(1))
		if n <= b.fast {
			b.fastDone.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		b.active.Add(1)
		defer b.active.Add(-1)
		<-r.Context().Done()
		b.cancelled.Add(1)
	}))
	return b
}

// cleanup registers the server cleanup now; the window cleanup registered later
// runs first and cancels the run, so a blocked handler never hangs Close.
func (b *e2eBlockServer) cleanup(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		b.srv.CloseClientConnections()
		b.srv.Close()
	})
}

// TestLoadTestE2ETimeModeAndManualStop exercises the 200 ms refresh on a real
// window, the timed stop (no new requests after the deadline, in-flight ones
// finish as completed, outcome time_up), and a manual stop whose cancelled
// requests stay out of success rate, latency and status codes.
func TestLoadTestE2ETimeModeAndManualStop(t *testing.T) {
	t.Run("time-up", func(t *testing.T) {
		var mu sync.Mutex
		var starts []time.Time
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			starts = append(starts, time.Now())
			mu.Unlock()
			time.Sleep(300 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}))
		t.Cleanup(func() {
			srv.CloseClientConnections()
			srv.Close()
		})
		a, tb := e2eRealWindow(t)
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.URL = srv.URL + "/slow"
			tb.Req.TimeoutSec = 5
		})
		e2eStart(t, a, tb, "2", "100", "2", true)

		// The real window's 200 ms timer should bring partial numbers into the
		// dialog while the run is still going.
		sawRunningNumbers := false
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			s := e2eSnap(a)
			if s.phase == ltRunning && s.runnerBusy && s.stats.Completed >= 1 && !s.stats.StartedAt.IsZero() {
				sawRunningNumbers = true
			}
			if !s.runnerBusy && s.phase != ltRunning {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !sawRunningNumbers {
			t.Error("运行中没有通过 200 毫秒刷新看到已完成的统计")
		}

		snap := e2eWaitFinished(t, a, 10*time.Second)
		st := snap.stats
		mu.Lock()
		seen := append([]time.Time(nil), starts...)
		mu.Unlock()
		if st.Outcome != loadtest.OutcomeTimeUp {
			t.Errorf("按时间到时结束的 outcome = %q，应为 time_up", st.Outcome)
		}
		if st.Cancelled != 0 {
			t.Errorf("按时间到点不应取消耗时中的请求：cancelled=%d", st.Cancelled)
		}
		if len(seen) == 0 || st.Completed != len(seen) || st.Success != len(seen) || st.Failed != 0 {
			t.Errorf("到点后所有在途请求都应完成：seen=%d completed=%d success=%d failed=%d", len(seen), st.Completed, st.Success, st.Failed)
		}
		if st.Elapsed < 2*time.Second || st.Elapsed > 7*time.Second {
			t.Errorf("总时长 %v 应在 2 秒与 7 秒之间", st.Elapsed)
		}
		if len(st.StatusCodes) != 1 || st.StatusCodes[0] != (loadtest.StatusCodeCount{Status: 200, Count: st.Completed}) {
			t.Errorf("状态码 = %+v", st.StatusCodes)
		}
		if st.Latency == nil || st.Latency.P95 == nil || st.Latency.P99 == nil {
			t.Errorf("延迟统计不完整：%+v", st.Latency)
		}
		runDeadline := st.StartedAt.Add(2 * time.Second)
		for i, at := range seen {
			if at.After(runDeadline.Add(250 * time.Millisecond)) {
				t.Errorf("到点后仍发出了第 %d 个请求：%v（截止 %v）", i+1, at.Sub(runDeadline), runDeadline)
			}
		}
		if snap.phase != ltDone || !snap.hasRec {
			t.Errorf("结束后 phase=%d hasRec=%v", snap.phase, snap.hasRec)
		}
		recs := e2eHistoryRecords(t, histPath)
		if len(recs) != 1 {
			t.Fatalf("历史 %d 条，应为 1", len(recs))
		}
		rec := recs[0]
		if rec.Result.Outcome != "time_up" || rec.Config.StopBy != "duration" ||
			rec.Config.DurationSec != 2 || rec.Config.Count != 0 || rec.Result.Cancelled != 0 {
			t.Errorf("到时结束的记录不对：%+v / %+v", rec.Config, rec.Result)
		}
		if rec.Result.Completed != st.Completed || rec.Result.Success != st.Success || rec.Result.Failed != 0 {
			t.Errorf("记录结果与统计不一致：%+v", rec.Result)
		}
		// After the run no more requests arrive.
		time.Sleep(150 * time.Millisecond)
		mu.Lock()
		after := len(starts)
		mu.Unlock()
		if after != len(seen) {
			t.Errorf("结束后又来了 %d 个新请求", after-len(seen))
		}
	})

	t.Run("manual-stop", func(t *testing.T) {
		b := e2eNewBlockServer(2)
		b.cleanup(t)
		a, tb := e2eRealWindow(t)
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.URL = b.srv.URL + "/slow"
			tb.Req.Method = "GET"
			tb.Req.TimeoutSec = 10
		})
		e2eStart(t, a, tb, "3", "100", "30", false)
		e2eWaitCondition(t, 3*time.Second, "两个请求完成、三个在途", func() bool {
			return b.fastDone.Load() == 2 && b.hits.Load() >= 5 && b.active.Load() == 3
		})
		// Give the cancelled requests a much longer life than the fast ones,
		// so a cancelled request leaking into latency would show up.
		time.Sleep(700 * time.Millisecond)
		runOnMain(func() { a.loadtestStop() })
		beforeStopHits := b.hits.Load()
		snap := e2eWaitFinished(t, a, 5*time.Second)
		st := snap.stats
		if st.Outcome != loadtest.OutcomeStopped {
			t.Errorf("手动停止的 outcome = %q，应为 stopped", st.Outcome)
		}
		if st.Completed != 2 || st.Success != 2 || st.Failed != 0 {
			t.Errorf("手动停止后已完成/成功/失败 = %d/%d/%d，应为 2/2/0（取消不计入）", st.Completed, st.Success, st.Failed)
		}
		if st.Cancelled != 3 {
			t.Errorf("已取消 = %d，应为 3（三个在途请求）", st.Cancelled)
		}
		if st.SuccessRate != 1 {
			t.Errorf("成功率 = %v，取消不应影响成功率（应为 1）", st.SuccessRate)
		}
		if st.Latency == nil {
			t.Fatal("两个完成请求应有延迟样本")
		}
		if st.Latency.Max >= 700 {
			t.Errorf("最大延迟 %d ms，取消的请求不应计入延迟（已等待 700 ms）", st.Latency.Max)
		}
		if len(st.StatusCodes) != 1 || st.StatusCodes[0] != (loadtest.StatusCodeCount{Status: 200, Count: 2}) {
			t.Errorf("状态码 = %+v，应为 200 × 2", st.StatusCodes)
		}
		if snap.phase != ltDone || !snap.hasRec {
			t.Errorf("结束后 phase=%d hasRec=%v", snap.phase, snap.hasRec)
		}
		// No new request after the stop; server handlers were cancelled.
		e2eWaitCondition(t, 2*time.Second, "服务端在途请求被取消", func() bool { return b.active.Load() == 0 })
		time.Sleep(150 * time.Millisecond)
		if got := b.hits.Load(); got != beforeStopHits {
			t.Errorf("停止后又发出了 %d 个新请求", got-beforeStopHits)
		}
		if got := b.cancelled.Load(); got < 3 {
			t.Errorf("服务端只观察到 %d 个请求被取消，应为至少 3", got)
		}
		recs := e2eHistoryRecords(t, histPath)
		if len(recs) != 1 {
			t.Fatalf("历史 %d 条，应为 1", len(recs))
		}
		rec := recs[0]
		if rec.Result.Outcome != "stopped" || rec.Result.Completed != 2 || rec.Result.Success != 2 ||
			rec.Result.Failed != 0 || rec.Result.Cancelled != 3 || rec.Result.SuccessRate != 1 {
			t.Errorf("手动停止的记录不对：%+v", rec.Result)
		}
		if rec.Config.Concurrency != 3 || rec.Config.Count != 100 || rec.Config.StopBy != "count" || rec.Config.DurationSec != 0 {
			t.Errorf("手动停止的配置不对：%+v", rec.Config)
		}
		if len(rec.Result.StatusCodes) != 1 || rec.Result.StatusCodes[0].Status != 200 || rec.Result.StatusCodes[0].Count != 2 {
			t.Errorf("手动停止的状态码不对：%+v", rec.Result.StatusCodes)
		}
		if rec.Result.LatencyMs == nil || rec.Result.LatencyMs.Max >= 700 {
			t.Errorf("手动停止记录的延迟不对：%+v", rec.Result.LatencyMs)
		}
	})
}

// TestLoadTestE2ECloseAndCancel covers closing a running dialog: it asks
// first, cancelling the question leaves the run going, confirming stops and
// closes and still writes a stopped record when at least one request finished;
// no finished request writes nothing; shutting the app down cancels the run's
// requests and the server sees the connections end.
func TestLoadTestE2ECloseAndCancel(t *testing.T) {
	t.Run("close-confirm-stopped", func(t *testing.T) {
		b := e2eNewBlockServer(1)
		b.cleanup(t)
		a, tb := e2eRealWindow(t)
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.URL = b.srv.URL + "/slow"
			tb.Req.TimeoutSec = 10
		})
		e2eStart(t, a, tb, "3", "100", "30", false)
		e2eWaitCondition(t, 3*time.Second, "一个请求完成、其余在途", func() bool {
			return b.fastDone.Load() == 1 && b.hits.Load() >= 4 && b.active.Load() == 3
		})

		// Closing while running asks first and does not stop anything yet.
		runOnMain(func() { a.loadtestCloseRequested() })
		s := e2eSnap(a)
		if !s.confirmOpen {
			t.Fatal("运行中点关闭没有先确认")
		}
		if s.confirmText != T("压力测试还在进行，关闭会停止测试") {
			t.Errorf("确认文案 = %q", s.confirmText)
		}
		if s.confirmOK != T("停止并关闭") {
			t.Errorf("确认按钮文案 = %q", s.confirmOK)
		}
		if !s.open || s.phase != ltRunning || !s.runnerBusy {
			t.Errorf("确认之前压测状态应保持运行：open=%v phase=%d runner=%v", s.open, s.phase, s.runnerBusy)
		}

		// Cancelling the question leaves the dialog and the run as they were.
		runOnMain(func() {
			a.confirmOpen.Set(false)
			a.confirmRun, a.confirmOK, a.confirmSaveCloseRun = nil, "", nil
		})
		s = e2eSnap(a)
		if s.confirmOpen || !s.open || s.phase != ltRunning || !s.runnerBusy {
			t.Errorf("取消确认后状态不对：confirm=%v open=%v phase=%d runner=%v", s.confirmOpen, s.open, s.phase, s.runnerBusy)
		}
		time.Sleep(100 * time.Millisecond)
		if s = e2eSnap(a); s.phase != ltRunning {
			t.Errorf("取消确认后压测提前停了：phase=%d", s.phase)
		}

		// Confirming stops the requests, closes the dialog and records the
		// finished part as manually stopped.
		runOnMain(func() { a.loadtestCloseRequested() })
		if !e2eSnap(a).confirmOpen {
			t.Fatal("第二次点关闭没有确认")
		}
		e2eConfirmRun(a)
		if !waitUntil(5*time.Second, func() bool {
			s := e2eSnap(a)
			return !s.runnerBusy && s.phase == ltIdle
		}) {
			t.Fatalf("关闭确认后收尾超时，当前状态 %+v", e2eSnap(a))
		}
		s = e2eSnap(a)
		if s.open {
			t.Error("确认后弹窗没有关闭")
		}
		if s.hasRec {
			t.Error("关闭后本次测试的结果没有清掉")
		}
		e2eWaitCondition(t, 2*time.Second, "服务端连接被取消", func() bool { return b.active.Load() == 0 })
		recs := e2eHistoryRecords(t, histPath)
		if len(recs) != 1 {
			t.Fatalf("历史 %d 条，应为 1", len(recs))
		}
		rec := recs[0]
		if rec.Result.Outcome != "stopped" || rec.Result.Completed != 1 || rec.Result.Success != 1 ||
			rec.Result.Failed != 0 || rec.Result.Cancelled < 2 {
			t.Errorf("关闭确认后的记录不对：%+v", rec.Result)
		}
		if len(rec.Result.StatusCodes) != 1 || rec.Result.StatusCodes[0] != (loadtest.StatusCodeCount{Status: 200, Count: 1}) {
			t.Errorf("状态码不对：%+v", rec.Result.StatusCodes)
		}
	})

	t.Run("close-confirm-zero-completed", func(t *testing.T) {
		b := e2eNewBlockServer(0)
		b.cleanup(t)
		a, tb := e2eRealWindow(t)
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.URL = b.srv.URL + "/slow"
			tb.Req.TimeoutSec = 10
		})
		e2eStart(t, a, tb, "2", "10", "30", false)
		e2eWaitCondition(t, 3*time.Second, "两个请求在途", func() bool {
			return b.hits.Load() >= 2 && b.active.Load() == 2
		})
		runOnMain(func() { a.loadtestCloseRequested() })
		if !e2eSnap(a).confirmOpen {
			t.Fatal("没有确认框")
		}
		e2eConfirmRun(a)
		if !waitUntil(5*time.Second, func() bool {
			s := e2eSnap(a)
			return !s.runnerBusy && s.phase == ltIdle
		}) {
			t.Fatalf("收尾超时，当前状态 %+v", e2eSnap(a))
		}
		if recs := e2eHistoryRecords(t, histPath); len(recs) != 0 {
			t.Errorf("一个请求都没完成却写了 %d 条历史", len(recs))
		}
		if _, err := os.Stat(histPath); !os.IsNotExist(err) {
			t.Errorf("没有完成请求时不应创建历史文件（stat err=%v）", err)
		}
	})

	t.Run("shutdown-cancels", func(t *testing.T) {
		b := e2eNewBlockServer(0)
		b.cleanup(t)
		a, tb := e2eRealWindow(t)
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.URL = b.srv.URL + "/slow"
			tb.Req.TimeoutSec = 10
		})
		e2eStart(t, a, tb, "3", "100", "30", false)
		e2eWaitCondition(t, 3*time.Second, "请求在途", func() bool {
			return b.hits.Load() >= 2 && b.active.Load() >= 2
		})
		runOnMain(func() { a.shutdown() })
		e2eWaitCondition(t, 2*time.Second, "服务端连接被取消且处理协程退出", func() bool {
			return b.active.Load() == 0 && b.cancelled.Load() >= 2
		})
		e2eWaitCondition(t, 2*time.Second, "退出后压测收尾", func() bool {
			s := e2eSnap(a)
			return !s.runnerBusy
		})
		s := e2eSnap(a)
		if !s.clientGone {
			t.Error("退出后压测专用的 HTTP 客户端没有关闭")
		}
		time.Sleep(120 * time.Millisecond)
		if b.active.Load() != 0 {
			t.Errorf("退出后仍有 %d 个服务端请求在途", b.active.Load())
		}
		if recs := e2eHistoryRecords(t, histPath); len(recs) != 0 {
			t.Errorf("退出时没有完成的请求不应写历史：%d 条", len(recs))
		}
	})
}

// TestLoadTestE2EHistoryBoundaries covers the history limits and edits with a
// real run: 200 records stay at 200 and drop the oldest, a reopened app sees
// the newest; bad lines and unknown versions are skipped; delete and clear
// keep file and list in step while the current result stays exportable; an
// unwritable history dir still shows and exports the result.
func TestLoadTestE2EHistoryBoundaries(t *testing.T) {
	t.Run("keeps-200-and-reloads", func(t *testing.T) {
		simple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}))
		t.Cleanup(func() { simple.Close() })
		var histPath string
		a, tb := e2eRealWindowWith(t, func(dir string) {
			histPath = filepath.Join(dir, channel.AppDir(), "loadtest-history.jsonl")
			base := time.Now().Add(-3 * time.Hour)
			for i := 0; i < loadtest.MaxRecords; i++ {
				if err := loadtest.AppendHistory(histPath, e2eRecord(fmt.Sprintf("请求 %d", i), base.Add(time.Duration(i)*time.Second), 1)); err != nil {
					t.Fatalf("预置第 %d 条历史失败：%v", i+1, err)
				}
			}
		})
		runOnMain(func() {
			tb.Req.Name = "列出订单"
			tb.Req.URL = simple.URL + "/orders"
		})
		e2eStart(t, a, tb, "1", "1", "30", false)
		snap := e2eWaitFinished(t, a, 5*time.Second)
		if !snap.hasRec || snap.record.Request.Name != "列出订单" {
			t.Fatalf("本次压测没有生成记录：hasRec=%v %+v", snap.hasRec, snap.record)
		}
		if len(snap.hist) != loadtest.MaxRecords {
			t.Fatalf("内存历史 %d 条，应为 %d", len(snap.hist), loadtest.MaxRecords)
		}
		if snap.hist[0].ID != snap.record.ID {
			t.Errorf("内存历史首条应是本次结果，实际 %q", snap.hist[0].Request.Name)
		}
		if snap.hist[loadtest.MaxRecords-1].Request.Name != "请求 1" {
			t.Errorf("丢掉最旧一条后内存末尾应是请求 1，实际 %q", snap.hist[loadtest.MaxRecords-1].Request.Name)
		}
		recs := e2eHistoryRecords(t, histPath)
		if len(recs) != loadtest.MaxRecords {
			t.Fatalf("文件 %d 条，应为 %d", len(recs), loadtest.MaxRecords)
		}
		if recs[0].Request.Name != "请求 1" {
			t.Errorf("文件首条应是请求 1（最旧的请求 0 被丢掉），实际 %q", recs[0].Request.Name)
		}
		if recs[len(recs)-1].ID != snap.record.ID {
			t.Errorf("文件末条应是本次结果，实际 %q", recs[len(recs)-1].Request.Name)
		}
		raw := string(e2eReadFile(t, histPath))
		if n := strings.Count(raw, "\n"); n != loadtest.MaxRecords {
			t.Errorf("文件 %d 行，应为 %d", n, loadtest.MaxRecords)
		}

		// A fresh app on the same config dir still sees the newest record.
		runOnMain(func() {
			a2 := testApp()
			a2.openRequest(&Request{ID: "e2e-reload-history", Kind: "http", Name: "列出订单", Method: "GET", URL: simple.URL + "/orders"})
			a2.openLoadtest(a2.activeRequestTab())
			if a2.lt.histLoadErr != "" {
				t.Errorf("重开读取历史报错：%q", a2.lt.histLoadErr)
			}
			if len(a2.lt.hist) != loadtest.MaxRecords {
				t.Fatalf("重开后历史 %d 条，应为 %d", len(a2.lt.hist), loadtest.MaxRecords)
			}
			if a2.lt.hist[0].ID != snap.record.ID {
				t.Errorf("重开后最新一条不是本次结果：%q", a2.lt.hist[0].Request.Name)
			}
			if a2.lt.hist[loadtest.MaxRecords-1].Request.Name != "请求 1" {
				t.Errorf("重开后最旧一条应为请求 1，实际 %q", a2.lt.hist[loadtest.MaxRecords-1].Request.Name)
			}
		})
	})

	t.Run("bad-lines-delete-clear", func(t *testing.T) {
		simple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}))
		t.Cleanup(func() { simple.Close() })
		base := time.Now().Add(-time.Hour)
		oldRec := e2eRecord("旧订单", base, 3)
		newRec := e2eRecord("新订单", base.Add(time.Minute), 4)
		future := newRec
		future.Version = loadtest.Version + 1
		future.ID = "future-record"
		var histPath string
		a, tb := e2eRealWindowWith(t, func(dir string) {
			histPath = filepath.Join(dir, channel.AppDir(), "loadtest-history.jsonl")
			if err := os.MkdirAll(filepath.Dir(histPath), 0o700); err != nil {
				t.Fatal(err)
			}
			encode := func(rec loadtest.Record) string {
				b, err := json.Marshal(rec)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			content := strings.Join([]string{
				encode(oldRec), "这不是 JSON", encode(future), encode(newRec),
			}, "\n") + "\n"
			if err := os.WriteFile(histPath, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		})
		open := e2eSnap(a)
		if open.open {
			t.Fatal("打开前弹窗不应是开着的")
		}
		runOnMain(func() { a.openLoadtest(tb) })
		s := e2eSnap(a)
		if s.histLoadErr != "" {
			t.Errorf("坏行不应让读取报错：%q", s.histLoadErr)
		}
		if len(s.hist) != 2 || s.hist[0].Request.Name != "新订单" || s.hist[1].Request.Name != "旧订单" {
			t.Fatalf("跳过后列表不对（最新在前，跳过坏行与未知版本）：%+v", s.hist)
		}
		for _, rec := range s.hist {
			if rec.ID == future.ID {
				t.Error("未知版本的记录被读出来了")
			}
		}

		// A real run adds the current result to the same list.
		runOnMain(func() {
			tb.Req.Name = "当前请求"
			tb.Req.URL = simple.URL + "/orders"
		})
		e2eStart(t, a, tb, "1", "1", "30", false)
		snap := e2eWaitFinished(t, a, 5*time.Second)
		if !snap.hasRec {
			t.Fatal("本次压测没有生成记录")
		}
		if len(snap.hist) != 3 || snap.hist[0].ID != snap.record.ID {
			t.Fatalf("内存历史应为当前结果 + 2 条旧记录，实际 %+v", snap.hist)
		}

		// Delete one seeded record through the confirmation dialog.
		deleteID := newRec.ID
		runOnMain(func() { a.loadtestAskDelete(deleteID) })
		if cs := e2eSnap(a); !cs.confirmOpen {
			t.Fatal("删除没有先确认")
		}
		e2eConfirmRun(a)
		s = e2eSnap(a)
		if len(s.hist) != 2 || s.hist[0].ID != snap.record.ID || s.hist[1].ID != oldRec.ID {
			t.Errorf("删除后内存列表不对：%+v", s.hist)
		}
		recs := e2eHistoryRecords(t, histPath)
		if len(recs) != 2 || recs[0].ID != oldRec.ID || recs[1].ID != snap.record.ID {
			t.Errorf("删除后文件与列表不一致：%+v", recs)
		}
		// Deleting a history record does not remove the current result; it
		// still exports.
		if !s.hasRec {
			t.Fatal("删除历史把当前结果删掉了")
		}
		outDir := t.TempDir()
		afterDelete := filepath.Join(outDir, "after-delete.json")
		if _, note := e2eExportTo(t, a, s.record, "json", afterDelete, false); note.err {
			t.Errorf("删除历史后当前结果导不出来：%+v", note)
		}
		var parsed loadtest.Record
		if err := json.Unmarshal(e2eReadFile(t, afterDelete), &parsed); err != nil {
			t.Fatalf("删除历史后导出的 JSON 解析失败：%v", err)
		}
		if parsed.ID != snap.record.ID || parsed.Result.Completed != 1 {
			t.Errorf("删除历史后导出的内容不对：%+v", parsed)
		}

		// Clear all: file empty, list empty, current result still exports.
		runOnMain(func() { a.loadtestAskClear() })
		if cs := e2eSnap(a); !cs.confirmOpen {
			t.Fatal("清空没有先确认")
		}
		e2eConfirmRun(a)
		s = e2eSnap(a)
		if len(s.hist) != 0 {
			t.Errorf("清空后内存列表还有 %d 条", len(s.hist))
		}
		if raw := string(e2eReadFile(t, histPath)); raw != "" {
			t.Errorf("清空后文件应为空，实际 %q", raw)
		}
		if !s.hasRec {
			t.Fatal("清空历史把当前结果清掉了")
		}
		afterClear := filepath.Join(outDir, "after-clear.txt")
		if _, note := e2eExportTo(t, a, s.record, "txt", afterClear, false); note.err {
			t.Errorf("清空历史后当前结果导不出来：%+v", note)
		}
		if txt := string(e2eReadFile(t, afterClear)); !strings.Contains(txt, "结束方式：已完成") {
			t.Errorf("清空历史后导出的 TXT 内容不对：%s", txt)
		}
	})

	t.Run("write-failure", func(t *testing.T) {
		simple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}))
		t.Cleanup(func() { simple.Close() })
		a, tb := e2eRealWindowWith(t, func(dir string) {
			// A plain file where the app directory should be: the history file
			// can neither be read nor written.
			if err := os.WriteFile(filepath.Join(dir, channel.AppDir()), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		})
		histPath := e2eHistoryPath(t)
		runOnMain(func() {
			tb.Req.Name = "写不进去"
			tb.Req.URL = simple.URL + "/orders"
		})
		runOnMain(func() { a.openLoadtest(tb) })
		if s := e2eSnap(a); s.histLoadErr == "" {
			t.Error("历史文件读不出来时应记下原因")
		}
		e2eStart(t, a, tb, "1", "1", "30", false)
		snap := e2eWaitFinished(t, a, 5*time.Second)
		if snap.phase != ltDone {
			t.Fatalf("写历史失败不应影响结果显示：phase=%d", snap.phase)
		}
		if !snap.hasRec || snap.record.Result.Completed != 1 {
			t.Fatalf("写历史失败后结果不完整：hasRec=%v %+v", snap.hasRec, snap.record.Result)
		}
		if !strings.Contains(snap.histErr, "没能写入本机测试历史") {
			t.Errorf("没有写明写入失败的原因：%q", snap.histErr)
		}
		if len(snap.hist) != 0 {
			t.Errorf("写失败后列表不应多出记录：%d 条", len(snap.hist))
		}
		out := filepath.Join(t.TempDir(), "still-export.json")
		if _, note := e2eExportTo(t, a, snap.record, "json", out, false); note.err {
			t.Errorf("写历史失败后不能导出：%+v", note)
		}
		var parsed loadtest.Record
		if err := json.Unmarshal(e2eReadFile(t, out), &parsed); err != nil {
			t.Fatalf("导出内容解析失败：%v", err)
		}
		if parsed.Result.Completed != 1 || parsed.Result.Success != 1 || parsed.Request.Name != "写不进去" {
			t.Errorf("导出内容不对：%+v", parsed)
		}
		if _, err := os.Stat(histPath); err == nil {
			t.Error("写入失败时历史文件不应存在")
		}
	})
}

// TestLoadTestE2EBackdropCloseStillAsksAfterLanguageSwitch: Esc or a backdrop
// click closes the dialog by flipping its open signal. That has to be turned
// back into the stop confirmation even after the dialogs were rebuilt for a
// new language or appearance (the watch that guards it must not be lost on
// rebuild).
func TestLoadTestE2EBackdropCloseStillAsksAfterLanguageSwitch(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeStopped, Completed: 2, Success: 2, Cancelled: 1, SuccessRate: 1,
	})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("50")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("压测没有开始，phase=%d", a.lt.phaseNum)
	}
	fake.Release()
	ltWait(t, tt, a)
	// The fake run has finished; start a second blocked one so the dialog is
	// running while the language changes.
	fake2 := newFakeRun()
	ltUseFake(t, fake2)
	ltClick(t, tt, "再次开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("再次开始没有进入运行中，phase=%d", a.lt.phaseNum)
	}

	i18n.SetLang(i18n.LangEN)
	t.Cleanup(func() { i18n.SetLang(i18n.LangZH) })
	tt.Frame()
	tt.Frame()

	// What Esc and a backdrop click do: close the dialog directly.
	a.lt.open.Set(false)
	tt.Frame()
	if !a.lt.open.Peek() {
		t.Fatal("切换语言后，运行中 Esc/点遮罩把弹窗直接关掉了")
	}
	if !a.confirmOpen.Get() {
		t.Error("切换语言后，运行中关闭没有弹出确认")
	}
	if a.lt.phaseNum != ltRunning {
		t.Errorf("压测提前停了：phase=%d", a.lt.phaseNum)
	}
	// Confirm, then finish so the fake runner's goroutine does not linger.
	e2eConfirmRun(a)
	fake2.Release()
	ltWait(t, tt, a)
	if s := e2eSnap(a); s.runnerBusy {
		t.Error("确认关闭后还有压测在跑")
	}
	if recs := e2eHistoryRecords(t, loadtestHistoryPath()); len(recs) < 1 {
		t.Error("停止并关闭后没有写历史")
	}
}

// TestLoadTestE2EPlanErrorHidesSecrets: a request that cannot be assembled
// before sending shows its reason in the dialog without the URL's user name,
// password or query string, and starts nothing / records nothing.
func TestLoadTestE2EPlanErrorHidesSecrets(t *testing.T) {
	a, tb := ltTestApp(t)
	tb.Req.URL = "http://appuser:apppass@127.0.0.1:bad/path?token=querysecret"
	tb.Req.Params = []KV{{Name: "page", Value: "2", Enabled: true}}
	ltOpenDialog(t, a, tb)
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltIdle {
		t.Fatalf("地址不合法时不应启动压测，phase=%d", a.lt.phaseNum)
	}
	errText := a.lt.errRun.Get()
	if errText == "" {
		t.Fatal("弹窗没有显示组装失败的原因")
	}
	for _, secret := range []string{"appuser", "apppass", "querysecret", "token="} {
		if strings.Contains(errText, secret) {
			t.Errorf("弹窗错误文案泄露了 %q：%q", secret, errText)
		}
	}
	if !tt.HasText(errText) {
		t.Errorf("弹窗里看不到清理后的错误原因 %q：%q", errText, tt.Texts())
	}
	if a.lt.hasRec || len(a.history) != 0 {
		t.Error("开始前失败不应产生历史")
	}
	if recs := e2eHistoryRecords(t, loadtestHistoryPath()); len(recs) != 0 {
		t.Errorf("开始前失败写了 %d 条历史", len(recs))
	}
}

// TestLoadTestE2EInsecureSSLClosesIdleConnections: a request that opts into
// insecure TLS gives the plan its own client with a cloned transport. When the
// run ends that transport's idle connections must be closed right away, not at
// its 90-second idle timeout.
func TestLoadTestE2EInsecureSSLClosesIdleConnections(t *testing.T) {
	closed := make(chan struct{}, 4)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	srv.StartTLS()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	a, tb := ltTestApp(t)
	insecure := true
	tb.Req.URL = srv.URL + "/ok"
	tb.Req.InsecureSSL = &insecure
	tb.Req.TimeoutSec = 5
	ltOpenDialog(t, a, tb)
	a.lt.conc.Set("1")
	a.lt.count.Set("1")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.stats.Completed != 1 || a.lt.stats.Success != 1 {
		t.Fatalf("自签证书 + 忽略证书的压测应成功：%+v err=%q", a.lt.stats, a.lt.errRun.Get())
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("压测结束后，InsecureSSL 克隆出的 Transport 空闲连接没有关闭")
	}
}

// TestLoadTestE2EHistoryPathUnavailable: when the config directory cannot be
// resolved, history load/append/delete/clear report "无法确定配置目录" and never
// fall back to a relative path in the working directory.
func TestLoadTestE2EHistoryPathUnavailable(t *testing.T) {
	dummy := "loadtest-history.jsonl"
	before, hadBefore := e2eFileBytes(dummy)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("AppData", "")
	if got := loadtestHistoryPath(); got != "" {
		t.Skipf("当前平台仍能解析配置目录：%q", got)
	}
	a, tb := ltTestAppWith(t)
	a.openLoadtest(tb)
	if !strings.Contains(a.lt.histLoadErr, "无法确定配置目录") {
		t.Errorf("读取历史应说明无法确定配置目录：%q", a.lt.histLoadErr)
	}
	if len(a.lt.hist) != 0 {
		t.Errorf("读取失败时列表应为空：%d 条", len(a.lt.hist))
	}
	rec := e2eRecord("旧订单", time.Now(), 1)
	if err := appendLoadtestHistory(rec); err == nil || !strings.Contains(err.Error(), "无法确定配置目录") {
		t.Errorf("写历史应报无法确定配置目录，实际 %v", err)
	}
	a.lt.hist = []loadtest.Record{rec}
	a.loadtestDelete(rec.ID)
	if !strings.Contains(a.lt.histMsg, "无法确定配置目录") {
		t.Errorf("删除应报无法确定配置目录：%q", a.lt.histMsg)
	}
	if len(a.lt.hist) != 1 {
		t.Errorf("删除失败后列表不应变化：%d 条", len(a.lt.hist))
	}
	a.lt.histMsg = ""
	a.loadtestClear()
	if !strings.Contains(a.lt.histMsg, "无法确定配置目录") {
		t.Errorf("清空应报无法确定配置目录：%q", a.lt.histMsg)
	}
	if len(a.lt.hist) != 1 {
		t.Errorf("清空失败后列表不应变化：%d 条", len(a.lt.hist))
	}
	after, hadAfter := e2eFileBytes(dummy)
	if hadAfter != hadBefore || after != before {
		t.Errorf("配置目录不可用时在工作目录写出了历史文件：exists=%v", hadAfter)
	}
}
