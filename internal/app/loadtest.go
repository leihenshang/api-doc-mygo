package app

// 单接口压力测试的状态与动作：开窗时复制请求与环境，开始后跑一次并发压测，
// 每 200 毫秒把合并统计送回弹窗，结束时写一条本机历史。界面在
// dialogs_loadtest*.go，历史与导出的读写和格式化在 loadtest_history.go 与
// loadtest_format.go。

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo/ui"
)

const (
	loadtestDefaultConcurrency = 10
	loadtestDefaultCount       = 100
	loadtestDefaultDuration    = 30
	// 界面每 200 毫秒读一次合并统计；刷新快慢不拖慢压测，见设计 §5。
	loadtestPollInterval = 200 * time.Millisecond
)

// 一次弹窗的状态：未开始、运行中、已点停止等协程退出、已结束。
const (
	ltIdle = iota
	ltRunning
	ltStopping
	ltDone
)

// loadtestRunner is the part of a running test the dialog drives. The real
// implementation is internal/loadtest's Runner; tests substitute a fake so a
// mid-flight dialog (stop, close confirmation, 200 ms refresh) can be exercised
// without real requests.
type loadtestRunner interface {
	Stop()
	Wait() loadtest.Stats
	Snapshot() loadtest.Stats
}

// loadtestStartRun starts one run. A variable so tests can hand the dialog a
// controllable runner through its own start path.
var loadtestStartRun = func(cfg loadtest.Config, do loadtest.DoFunc) (loadtestRunner, error) {
	return loadtest.Start(cfg, do)
}

// iconLoadtest is the gauge mark of the 压力测试 menu item: the shared icon set
// has no gauge yet.
var iconLoadtest = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 17a9 9 0 1 1 16 0"/><path d="m12 13 4-4"/></svg>`))

// loadtestNote is one inline message under an export button: success or the
// reason the write failed.
type loadtestNote struct {
	text string
	err  bool
}

// loadtestState is everything the dialog, the run and the history need. It is
// owned by the app and changed on the main thread (in tests, before the
// finished channel is closed).
type loadtestState struct {
	open  *ui.Signal[bool]
	seg   *ui.Signal[int] // 0 本次测试，1 历史记录
	phase *ui.Signal[int]
	rev   *ui.Signal[int] // 统计数字、历史列表与导出提示的重绘信号

	conc    *ui.Signal[string]
	stopBy  *ui.Signal[int] // 0 按次数，1 按时间
	count   *ui.Signal[string]
	dur     *ui.Signal[string]
	errConc *ui.Signal[string]
	errCnt  *ui.Signal[string]
	errDur  *ui.Signal[string]
	errRun  *ui.Signal[string]

	// 打开弹窗时复制下来的目标：请求（含未保存修改）、当前环境、集合名、
	// 只含主机与路径的地址，以及不能开始的原因。
	req    *Request
	env    *environment
	coll   string
	target string
	reason string

	phaseNum int
	// stopping is set when the user stopped the run (the footer's 停止 turns
	// off; the wait goroutine applies the finish).
	stopping  *ui.Signal[bool]
	runner    loadtestRunner
	client    *http.Client
	closeIdle func() // closes the plan's own client (per-request insecure TLS)
	cfg       loadtest.Config
	stats     loadtest.Stats
	record    loadtest.Record
	hasRec    bool
	histErr   string // 这次结果没能写入历史的原因
	// finished closes when the run's goroutines have exited and the finish has
	// been applied; tests wait on it instead of sleeping.
	finished chan struct{}

	method  string
	planURL string
	// 写记录用的名称与集合名在开始时拍下：停止还没退完就为新请求重开弹窗时，
	// 老压测的记录不能用新请求的数据。
	recName string
	recColl string

	hist        []loadtest.Record // 最新在前
	histLoadErr string
	histMsg     string // 删除或清空失败的原因
	selID       string
	showDetail  bool

	curExport  loadtestNote
	histExport loadtestNote
}

func newLoadtestState() *loadtestState {
	return &loadtestState{
		open:     ui.NewSignal(false),
		seg:      ui.NewSignal(0),
		phase:    ui.NewSignal(ltIdle),
		rev:      ui.NewSignal(0),
		conc:     ui.NewSignal(strconv.Itoa(loadtestDefaultConcurrency)),
		stopBy:   ui.NewSignal(0),
		count:    ui.NewSignal(strconv.Itoa(loadtestDefaultCount)),
		dur:      ui.NewSignal(strconv.Itoa(loadtestDefaultDuration)),
		errConc:  ui.NewSignal(""),
		errCnt:   ui.NewSignal(""),
		errDur:   ui.NewSignal(""),
		errRun:   ui.NewSignal(""),
		stopping: ui.NewSignal(false),
	}
}

// startLoadtestPoll hands the 200 ms refresh to the window's periodic loop
// (periodic.go), as auto-save and the sync poll do. The view calls it once.
func (a *app) startLoadtestPoll(c *ui.Context) {
	a.ltLoop.enabled = func() bool { return a.lt != nil && a.lt.runner != nil }
	a.ltLoop.wait = func() time.Duration { return loadtestPollInterval }
	a.ltLoop.wake = a.loadtestWake
	a.ltLoop.start(c)
}

func (a *app) loadtestWake() { a.loadtestRefresh() }

// loadtestRefresh merges the workers' numbers into the dialog. Snapshot is safe
// from any goroutine, which is what lets the workers keep sending meanwhile.
func (a *app) loadtestRefresh() {
	lt := a.lt
	if lt == nil || lt.runner == nil {
		return
	}
	lt.stats = lt.runner.Snapshot()
	lt.bump()
}

func (s *loadtestState) bump() { s.rev.Set(s.rev.Peek() + 1) }

func (a *app) loadtestSetPhase(p int) {
	lt := a.lt
	lt.phaseNum = p
	lt.phase.Set(p)
	lt.bump()
}

// openLoadtest opens the dialog for the request in tab. The request is copied
// now, with its unsaved edits and the current environment, so editing them
// while the dialog is open cannot change what will be tested.
func (a *app) openLoadtest(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	lt := a.lt
	// 旧压测还在收尾：保留它的请求快照与目标显示，等它结束再换新请求，
	// 否则旧结果会挂着新请求的名称与地址。
	if lt.phaseNum == ltStopping {
		lt.open.Set(true)
		lt.bump()
		return
	}
	lt.req = tab.Req.Clone()
	lt.env = cloneEnvironment(a.currentEnv())
	lt.coll = a.loadtestCollectionName(lt.req)
	lt.target = loadtest.CleanTarget(lt.req.URL)
	lt.reason = loadtestUnsupported(lt.req)

	lt.conc.Set(strconv.Itoa(loadtestDefaultConcurrency))
	lt.stopBy.Set(0)
	lt.count.Set(strconv.Itoa(loadtestDefaultCount))
	lt.dur.Set(strconv.Itoa(loadtestDefaultDuration))
	lt.errConc.Set("")
	lt.errCnt.Set("")
	lt.errDur.Set("")
	lt.errRun.Set("")
	lt.seg.Set(0)
	lt.histExport = loadtestNote{}
	lt.curExport = loadtestNote{}
	lt.histMsg = ""
	// A run closed while still stopping keeps draining; its finish handler
	// records it and shows the results in the reopened dialog.
	if lt.phaseNum != ltStopping {
		lt.phaseNum = ltIdle
		lt.phase.Set(ltIdle)
		lt.stats = loadtest.Stats{}
		lt.record = loadtest.Record{}
		lt.hasRec = false
		lt.histErr = ""
		lt.stopping.Set(false)
	}
	a.loadtestLoadHistory()
	lt.open.Set(true)
	lt.bump()
}

// cloneEnvironment copies the variable layer a run resolves against: the
// settings or environment dialog can change the live one while requests are in
// flight, and the plan must not follow those edits.
func cloneEnvironment(env *environment) *environment {
	if env == nil {
		return nil
	}
	cp := *env
	cp.Vars = append([]KV(nil), env.Vars...)
	if env.Secrets != nil {
		cp.Secrets = map[string]string{}
		for k, v := range env.Secrets {
			cp.Secrets[k] = v
		}
	}
	return &cp
}

func (a *app) loadtestCollectionName(req *Request) string {
	if c := a.currentCollection(); c != nil && (req.Root == "" || req.Root == c.Dir) {
		return c.Name
	}
	if req.Root != "" {
		return a.collectionNameByDir(req.Root)
	}
	return ""
}

// loadtestUnsupported says why a request cannot be load tested, or "" when it
// can. The entry stays clickable for every request; this reason is what the
// dialog shows instead of enabling the start button.
func loadtestUnsupported(r *Request) string {
	if r == nil {
		return ""
	}
	switch r.Kind {
	case "", "http":
	default:
		return T("流式请求（SSE / WebSocket / gRPC）不支持压力测试")
	}
	if r.BodyType == "multipart" {
		return T("带文件上传的表单不支持压力测试")
	}
	for _, s := range []string{r.ScriptPre, r.ScriptPost, r.DefaultScriptPre, r.DefaultScriptPost} {
		if strings.TrimSpace(s) != "" {
			return T("带前置或后置脚本的请求不支持压力测试")
		}
	}
	return ""
}

// loadtestInt parses a whole number in [lo, hi] from a dialog field.
func loadtestInt(raw string, lo, hi int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

// loadtestStart validates the inputs, builds the send plan and its own client,
// and starts the run. Nothing is sent when validation or plan building fails.
func (a *app) loadtestStart() {
	lt := a.lt
	if lt.reason != "" || lt.phaseNum == ltRunning || lt.phaseNum == ltStopping || lt.runner != nil {
		return
	}
	lt.errConc.Set("")
	lt.errCnt.Set("")
	lt.errDur.Set("")
	lt.errRun.Set("")
	ok := true
	conc, okConc := loadtestInt(lt.conc.Get(), loadtest.MinConcurrency, loadtest.MaxConcurrency)
	if !okConc {
		lt.errConc.Set(Tf("并发数需要是 %d 到 %d 之间的整数", loadtest.MinConcurrency, loadtest.MaxConcurrency))
		ok = false
	}
	cfg := loadtest.Config{Concurrency: conc, StopBy: loadtest.StopByCount}
	if lt.stopBy.Get() == 1 {
		cfg.StopBy = loadtest.StopByDuration
		dur, okDur := loadtestInt(lt.dur.Get(), loadtest.MinDurationSec, loadtest.MaxDurationSec)
		if !okDur {
			lt.errDur.Set(Tf("持续秒数需要是 %d 到 %d 之间的整数", loadtest.MinDurationSec, loadtest.MaxDurationSec))
			ok = false
		}
		cfg.DurationSec = dur
	} else {
		cnt, okCnt := loadtestInt(lt.count.Get(), loadtest.MinCount, loadtest.MaxCount)
		if !okCnt {
			lt.errCnt.Set(Tf("总请求数需要是 %d 到 %d 之间的整数", loadtest.MinCount, loadtest.MaxCount))
			ok = false
		}
		cfg.Count = cnt
	}
	if !ok {
		lt.bump()
		return
	}

	req := lt.req.Clone()
	// 单个请求的超时沿用请求自己的设置，请求没设就用全局。
	if req.TimeoutSec <= 0 {
		req.TimeoutSec = a.prefs.TimeoutSec
	}
	env := cloneEnvironment(lt.env)
	// 第一遍只用来拿到解析后的最终地址：隔离 Cookie 容器只复制对这个地址
	// 有效的 Cookie，而客户端要在组装发送计划前就带上它。
	probe, err := buildPlan(req, env, req.Vars, nil)
	if err != nil {
		a.loadtestPlanFailed(err)
		return
	}
	u, err := url.Parse(probe.URL)
	if err != nil {
		a.loadtestPlanFailed(err)
		return
	}
	client, err := newLoadtestClient(clientOptions(a.prefs), cfg.Concurrency, isolatedJar(a.cookies, u))
	if err != nil {
		a.loadtestPlanFailed(err)
		return
	}
	plan, err := buildPlan(req, env, req.Vars, client)
	if err != nil {
		client.CloseIdleConnections()
		a.loadtestPlanFailed(err)
		return
	}
	do := func(ctx context.Context) loadtest.Sample {
		pr := sendPlan(ctx, plan)
		s := loadtest.Sample{Status: pr.Status, Elapsed: pr.Elapsed, Bytes: pr.Bytes, Failure: loadtest.Failure(pr.Kind)}
		if pr.Err != nil {
			s.Error = pr.Err.Error()
		}
		return s
	}
	runner, err := loadtestStartRun(cfg, do)
	if err != nil {
		plan.CloseIdleConnections()
		client.CloseIdleConnections()
		a.loadtestPlanFailed(err)
		return
	}

	lt.cfg = cfg
	lt.client = client
	lt.closeIdle = plan.CloseIdleConnections
	lt.runner = runner
	lt.method = plan.Method
	lt.planURL = plan.URL
	lt.recName = req.Name
	lt.recColl = lt.coll
	lt.record = loadtest.Record{}
	lt.hasRec = false
	lt.histErr = ""
	lt.curExport = loadtestNote{}
	lt.stopping.Set(false)
	lt.stats = runner.Snapshot()
	finished := make(chan struct{})
	lt.finished = finished
	a.loadtestSetPhase(ltRunning)
	a.ltLoop.rearm()
	viewCtx := a.ltLoop.window()
	go func() {
		st := runner.Wait()
		apply := func() {
			a.loadtestFinished(runner, st)
			close(finished)
		}
		// 结果回到主线程：窗口走 Update，无窗口的 Tester 走 Post（下一次
		// Frame 里执行），状态与信号不在发送协程里改。
		if a.win != nil {
			a.win.Update(apply)
		} else if viewCtx != nil {
			viewCtx.Post(apply)
		} else {
			apply()
		}
	}()
}

// loadtestPlanFailed shows why the run could not start. No request went out and
// no record is made.
func (a *app) loadtestPlanFailed(err error) {
	// 组装失败的信息会带着原始地址（可能含查询串和明文密码），弹窗里只显示
	// 清理过的版本，和写进记录的第一条错误同一套规则。
	a.lt.errRun.Set(loadtest.CleanError(err.Error()))
	a.lt.bump()
}

// loadtestStop ends the test by hand: in-flight requests are cancelled and the
// wait goroutine applies the final numbers once every sender has exited.
func (a *app) loadtestStop() {
	lt := a.lt
	if lt.phaseNum != ltRunning || lt.runner == nil {
		return
	}
	lt.stopping.Set(true)
	lt.runner.Stop()
	lt.bump()
}

// loadtestFinished applies the final numbers, records the run when at least one
// request completed, and shows the result (or resets when the dialog is gone).
func (a *app) loadtestFinished(runner loadtestRunner, st loadtest.Stats) {
	lt := a.lt
	if lt.runner != runner {
		return
	}
	lt.runner = nil
	lt.stopping.Set(false)
	a.loadtestCloseIdle(lt)
	lt.stats = st
	lt.record = loadtest.Record{}
	lt.hasRec = false
	lt.histErr = ""
	// 一个请求都没完成时不记录也不可导出；已完成≥1 才写一条。
	if st.Completed >= 1 {
		rec := loadtest.NewRecord(loadtest.RequestSummary{
			Name:       lt.recName,
			Method:     lt.method,
			Target:     lt.planURL,
			Collection: lt.recColl,
		}, lt.cfg, st)
		lt.record, lt.hasRec = rec, true
		if err := appendLoadtestHistory(rec); err != nil {
			lt.histErr = T("这次结果已显示，但没能写入本机测试历史：") + err.Error()
		} else {
			lt.hist = append([]loadtest.Record{rec}, lt.hist...)
			if len(lt.hist) > loadtest.MaxRecords {
				lt.hist = lt.hist[:loadtest.MaxRecords]
			}
		}
	}
	if !lt.open.Peek() {
		a.loadtestResetCurrent()
		return
	}
	a.loadtestSetPhase(ltDone)
}

// loadtestResetCurrent drops what the dialog showed for the current test. The
// history list is dropped too: it is read from disk again on the next open.
func (a *app) loadtestResetCurrent() {
	lt := a.lt
	lt.phaseNum = ltIdle
	lt.phase.Set(ltIdle)
	lt.stats = loadtest.Stats{}
	lt.record = loadtest.Record{}
	lt.hasRec = false
	lt.histErr = ""
	lt.stopping.Set(false)
	lt.curExport = loadtestNote{}
	lt.histExport = loadtestNote{}
	lt.errRun.Set("")
	lt.hist = nil
	lt.histLoadErr = ""
	lt.histMsg = ""
	lt.selID = ""
	lt.showDetail = false
	lt.bump()
}

// loadtestCloseRequested is the X and the footer's 关闭: while a test runs it
// asks first, everything else closes at once.
func (a *app) loadtestCloseRequested() {
	lt := a.lt
	if lt.phaseNum == ltRunning && lt.runner != nil {
		a.loadtestAskClose()
		return
	}
	a.loadtestClose()
}

// loadtestAskClose is the question a running test asks before the dialog goes.
func (a *app) loadtestAskClose() {
	a.confirmTitle = T("关闭压力测试")
	a.confirmText = T("压力测试还在进行，关闭会停止测试")
	a.confirmOK = T("停止并关闭")
	a.confirmRun = a.loadtestStopAndClose
	a.confirmOpen.Set(true)
}

func (a *app) loadtestClose() {
	lt := a.lt
	lt.open.Set(false)
	lt.seg.Set(0)
	if lt.phaseNum == ltStopping || lt.runner != nil {
		// The stop is still draining; its finish handler records the result.
		return
	}
	a.loadtestResetCurrent()
}

// loadtestStopAndClose cancels the run and closes the dialog. The wait goroutine
// records the finished part as manually stopped once the senders have exited.
func (a *app) loadtestStopAndClose() {
	lt := a.lt
	runner := lt.runner
	if lt.phaseNum != ltRunning || runner == nil {
		lt.open.Set(false)
		lt.seg.Set(0)
		if lt.phaseNum != ltStopping {
			a.loadtestResetCurrent()
		}
		return
	}
	// 先进入停止中再关窗：open 变 false 时那个把运行中关闭改回确认的
	// Watch 会看 phase，顺序反了会把弹窗又打开一次。
	lt.phaseNum = ltStopping
	lt.phase.Set(ltStopping)
	lt.stopping.Set(true)
	lt.stats = loadtest.Stats{}
	lt.curExport = loadtestNote{}
	runner.Stop()
	lt.open.Set(false)
	lt.seg.Set(0)
	lt.bump()
}

// cancelLoadtest stops a run when the application quits, so its goroutines and
// connections do not outlive the window.
func (a *app) cancelLoadtest() {
	lt := a.lt
	if lt == nil || lt.runner == nil {
		return
	}
	lt.runner.Stop()
	lt.runner.Wait()
	a.loadtestCloseIdle(lt)
}

// loadtestCloseIdle closes the run's HTTP clients: the load-test client and the
// plan's own client copy, which owns a cloned transport when the request opted
// into insecure TLS.
func (a *app) loadtestCloseIdle(lt *loadtestState) {
	if lt.client != nil {
		lt.client.CloseIdleConnections()
		lt.client = nil
	}
	if lt.closeIdle != nil {
		lt.closeIdle()
		lt.closeIdle = nil
	}
}
