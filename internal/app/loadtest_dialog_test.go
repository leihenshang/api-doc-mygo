package app

// 压力测试弹窗的运行中交互：每 200 毫秒刷新、按时间到点的收尾提示、运行中
// 不能切到历史记录、停止按钮、以及运行中关闭要先确认再按手动停止记录。

import (
	"testing"
	"time"

	"api-doc-mygo/internal/loadtest"

	"github.com/egoist/mygo/ui"
)

// TestLoadTestRefreshShowsRunningNumbers: the 200 ms wakeup pulls the merged
// numbers into the dialog, and the segment switch to history is off meanwhile.
func TestLoadTestRefreshShowsRunningNumbers(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 4, Completed: 3, Success: 3, SuccessRate: 1})
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeCompleted, Completed: 5, Success: 5, SuccessRate: 1})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.conc.Set("2")
	a.lt.count.Set("100")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("压测没有开始，phase=%d", a.lt.phaseNum)
	}
	if !tt.HasText("3 / 100") {
		t.Errorf("运行中没有显示「已完成 / 总数」：%q", tt.Texts())
	}
	// 运行中历史记录不可切换。
	if err := tt.Click("历史记录"); err == nil {
		tt.Frame()
		if a.lt.seg.Get() != 0 {
			t.Error("运行中切到了历史记录")
		}
	}
	// 每 200 毫秒一次的刷新把新的合并数字带进弹窗。
	fake.setSnapshot(loadtest.Stats{Dispatched: 8, Completed: 6, Success: 6, SuccessRate: 1})
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("6 / 100") {
		t.Errorf("200 毫秒刷新后没有更新数字：%q", tt.Texts())
	}
	if !a.lt.stats.StartedAt.IsZero() && a.lt.stats.Completed != 6 {
		t.Errorf("刷新后的合并统计 completed=%d，应为 6", a.lt.stats.Completed)
	}
	ltClick(t, tt, "停止压测")
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("结束后 phase=%d", a.lt.phaseNum)
	}
}

// TestLoadTestTimeUpShowsPending: after the deadline the text says how many
// requests are still in flight, and the final outcome is 到时结束.
func TestLoadTestTimeUpShowsPending(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{
		Elapsed: 6 * time.Second, Dispatched: 10, Completed: 8, Success: 8, SuccessRate: 1, PerSecond: 1.3,
		StatusCodes: []loadtest.StatusCodeCount{{Status: 200, Count: 8}},
		Failures:    loadtest.Failures{Timeout: 1},
	})
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeTimeUp, Elapsed: 7 * time.Second,
		Completed: 8, Success: 8, SuccessRate: 1, PerSecond: 1.1,
		StatusCodes: []loadtest.StatusCodeCount{{Status: 200, Count: 8}},
		Failures:    loadtest.Failures{Timeout: 1},
	})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.stopBy.Set(1)
	a.lt.dur.Set("5")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("按时间压测没有开始，phase=%d", a.lt.phaseNum)
	}
	if !tt.HasText("6.0 / 5 秒") {
		t.Errorf("没有显示「已过时间 / 设定时间」：%q", tt.Texts())
	}
	if !tt.HasText("已停止发起，等待 2 个请求结束") {
		t.Errorf("到点后没有提示等待在途请求：%q", tt.Texts())
	}
	if !tt.HasText("200 × 8") || !tt.HasText("超时 × 1") {
		t.Errorf("状态码或失败原因没有显示：%q", tt.Texts())
	}
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if !tt.HasText("结束方式：到时结束") {
		t.Errorf("结束方式应为到时结束：%q", tt.Texts())
	}
}

// TestLoadTestStopButtonRecordsStopped: 停止 cancels in-flight requests, shows
// the stopping state, and the result is recorded as manually stopped.
func TestLoadTestStopButtonRecordsStopped(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 7, Completed: 5, Success: 4, Failed: 1})
	fake.setFinal(loadtest.Stats{
		Outcome: loadtest.OutcomeStopped, Completed: 5, Success: 4, Failed: 1, Cancelled: 2,
		SuccessRate: 0.8, PerSecond: 2.5,
	})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("100")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	ltClick(t, tt, "停止压测")
	if !fake.wasStopped() {
		t.Fatal("点停止没有取消在途请求")
	}
	if !tt.HasText("正在停止…") {
		t.Errorf("停止后没有显示正在停止：%q", tt.Texts())
	}
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("停止后 phase=%d", a.lt.phaseNum)
	}
	if !tt.HasText("结束方式：已手动停止") || !tt.HasText("已取消 2 个") {
		t.Errorf("结果区缺少结束方式或已取消数：%q", tt.Texts())
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 1 || recs[0].Result.Outcome != string(loadtest.OutcomeStopped) || recs[0].Result.Completed != 5 {
		t.Fatalf("手动停止后的历史不对：%+v", recs)
	}
}

// TestLoadTestCloseWhileRunningAsksThenStops: closing while a test runs asks
// first; cancelling the question keeps it running; confirming stops the
// requests, records the finished part as manually stopped, and a reopen while
// stopping refuses to start another run.
func TestLoadTestCloseWhileRunningAsksThenStops(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 4, Completed: 2, Success: 2})
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeStopped, Completed: 3, Success: 3, Cancelled: 1, SuccessRate: 1})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("50")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("压测没有开始，phase=%d", a.lt.phaseNum)
	}

	// 运行中点 X 先确认，取消后弹窗与压测都还在。
	ltClick(t, tt, "关闭对话框")
	if !a.confirmOpen.Get() {
		t.Fatal("运行中点关闭没有弹出确认")
	}
	tt.Frame()
	if !tt.HasText("压力测试还在进行，关闭会停止测试") {
		t.Errorf("确认文案不对：%q", tt.Texts())
	}
	ltClick(t, tt, "取消停止并关闭")
	if a.confirmOpen.Get() {
		t.Fatal("取消后确认框没有关闭")
	}
	if !a.lt.open.Get() || a.lt.phaseNum != ltRunning {
		t.Fatalf("取消关闭后状态不对：open=%v phase=%d", a.lt.open.Get(), a.lt.phaseNum)
	}

	// 再关一次并确认：取消在途请求，等发送协程退出后记一条手动停止。
	ltClick(t, tt, "关闭对话框")
	ltClick(t, tt, "确认停止并关闭")
	if a.lt.open.Get() {
		t.Fatal("确认后弹窗没有关闭")
	}
	if !fake.wasStopped() {
		t.Fatal("确认关闭没有取消在途请求")
	}
	if a.lt.phaseNum != ltStopping {
		t.Fatalf("关闭后等协程退出期间应为停止中，phase=%d", a.lt.phaseNum)
	}

	// 上一个压测还在停止时重开，提示原因且不能开始新的。
	ltOpenDialog(t, a, tb)
	tt.Frame()
	if !tt.HasText("上一次压测正在停止") {
		t.Errorf("重开后没有提示上一次压测正在停止：%q", tt.Texts())
	}
	if !ltDisabled(tt, "停止压测") {
		t.Error("上一个压测还在停止时底部的停止按钮仍可点")
	}
	if err := tt.Click("开始压测"); err == nil {
		tt.Frame()
		t.Error("上一个压测还在停止时仍能点「开始压测」")
	}
	if a.lt.phaseNum == ltRunning {
		t.Error("上一个压测还在停止时开始了新的")
	}

	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("停止协程退出后 phase=%d", a.lt.phaseNum)
	}
	if !tt.HasText("结束方式：已手动停止") {
		t.Errorf("重开的弹窗没有显示结果：%q", tt.Texts())
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 1 || recs[0].Result.Outcome != string(loadtest.OutcomeStopped) || recs[0].Result.Completed != 3 {
		t.Fatalf("确认关闭后的历史不对：%+v", recs)
	}
	// 结束后历史记录恢复可切换。
	ltClick(t, tt, "历史记录")
	if a.lt.seg.Get() != 1 {
		t.Fatal("结束后切不到历史记录")
	}
	tt.Frame()
	if !tt.HasText("测试记录 1") {
		t.Errorf("历史列表里没有刚记下的那条：%q", tt.Texts())
	}
}

// TestLoadTestCloseAfterDoneNeedsNoConfirm: closing a finished dialog closes at
// once and drops the current result, while the history record stays.
func TestLoadTestCloseAfterDoneNeedsNoConfirm(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeCompleted, Completed: 2, Success: 2, SuccessRate: 1})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("2")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	ltClick(t, tt, "关闭压力测试")
	if a.confirmOpen.Get() {
		t.Error("已结束的弹窗关闭时还弹了确认")
	}
	if a.lt.open.Get() {
		t.Fatal("点关闭后弹窗没有关")
	}
	if a.lt.phaseNum != ltIdle || a.lt.hasRec {
		t.Errorf("关闭后没有清掉本次测试：phase=%d hasRec=%v", a.lt.phaseNum, a.lt.hasRec)
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 1 {
		t.Errorf("关闭弹窗后历史记录不见了：%d 条", len(recs))
	}
	// 重新打开时历史从磁盘读回，本次测试不再显示。
	ltOpenDialog(t, a, tb)
	tt.Frame()
	if a.lt.phaseNum != ltIdle {
		t.Errorf("重开后本次测试应回到未开始：phase=%d", a.lt.phaseNum)
	}
	if len(a.lt.hist) != 1 {
		t.Errorf("重开后从磁盘读回 %d 条历史，应为 1", len(a.lt.hist))
	}
}

// TestLoadTestReopenWhileStoppingKeepsOldRequest: closing while running and
// reopening for another request before the old senders exit keeps the old
// request's name and target, so the result that lands still belongs to it.
func TestLoadTestReopenWhileStoppingKeepsOldRequest(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 3, Completed: 2, Success: 2})
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeStopped, Completed: 2, Success: 2, Cancelled: 1, SuccessRate: 1})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("20")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")

	// 另一个请求：新开一个临时请求页签，指向别的地址。
	a.newScratch()
	tb2 := a.activeRequestTab()
	if tb2 == nil || tb2.Req == nil {
		t.Fatal("临时请求页签没有打开")
	}
	ltCleanRequest(tb2.Req)
	tb2.Req.Name = "另一个请求"
	tb2.Req.URL = "http://127.0.0.1:2/other?token=other"
	tt.Frame()

	// 运行中确认关闭：进入停止中，发送协程还没退出。
	ltClick(t, tt, "关闭对话框")
	ltClick(t, tt, "确认停止并关闭")
	if a.lt.phaseNum != ltStopping {
		t.Fatalf("确认关闭后应在停止中，phase=%d", a.lt.phaseNum)
	}

	// 停止未完成就为另一个请求重开：显示与快照仍是旧请求。
	ltOpenDialog(t, a, tb2)
	tt.Frame()
	if a.lt.req.Name != "列出订单" || a.lt.target != "http://127.0.0.1:1/orders" {
		t.Fatalf("停止中重开覆盖了旧压测的请求：name=%q target=%q", a.lt.req.Name, a.lt.target)
	}
	if !tt.HasText("列出订单") || tt.HasText("另一个请求") {
		t.Errorf("弹窗显示的目标不是旧请求：%q", tt.Texts())
	}
	if !tt.HasText("上一次压测正在停止") {
		t.Errorf("重开后没有提示上一次压测正在停止：%q", tt.Texts())
	}

	fake.Release()
	ltWait(t, tt, a)
	tt.Frame()
	if a.lt.phaseNum != ltDone {
		t.Fatalf("旧压测收尾后 phase=%d", a.lt.phaseNum)
	}
	if !a.lt.hasRec || a.lt.record.Request.Name != "列出订单" || a.lt.record.Request.Target != "http://127.0.0.1:1/orders" {
		t.Fatalf("记录不属于旧请求：%+v", a.lt.record.Request)
	}
	recs := ltHistoryRecords(t)
	if len(recs) != 1 || recs[0].Request.Name != "列出订单" {
		t.Fatalf("历史记录不对：%+v", recs)
	}
	if recs[0].Request.Name == "另一个请求" {
		t.Error("新请求被误记成了这次压测")
	}
	if !tt.HasText("结束方式：已手动停止") || !tt.HasText("列出订单") {
		t.Errorf("结果区没有显示旧请求的结果：%q", tt.Texts())
	}
	if tt.HasText("另一个请求") {
		t.Error("结果区把新请求显示成了这次压测的目标")
	}
}

// TestLoadTestEscapeWhileRunningAsks: Escape (and a backdrop click) closes the
// dialog directly in MyGo; while a test runs it must be turned back into the
// same question instead of dropping the dialog and leaving the run going.
func TestLoadTestEscapeWhileRunningAsks(t *testing.T) {
	a, tb := ltTestApp(t)
	fake := newFakeRun()
	fake.setSnapshot(loadtest.Stats{Dispatched: 2, Completed: 1, Success: 1})
	fake.setFinal(loadtest.Stats{Outcome: loadtest.OutcomeStopped, Completed: 1, Success: 1, Cancelled: 1, SuccessRate: 1})
	ltUseFake(t, fake)
	ltOpenDialog(t, a, tb)
	a.lt.count.Set("10")
	tt := ltFrame(t, a)
	ltClick(t, tt, "开始压测")
	if a.lt.phaseNum != ltRunning {
		t.Fatalf("压测没有开始，phase=%d", a.lt.phaseNum)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.lt.open.Get() {
		t.Fatal("运行中按 Esc 把弹窗直接关掉了")
	}
	if !a.confirmOpen.Get() {
		t.Fatal("运行中按 Esc 没有弹出关闭确认")
	}
	if !tt.HasText("压力测试还在进行，关闭会停止测试") {
		t.Errorf("关闭确认文案不对：%q", tt.Texts())
	}
	ltClick(t, tt, "取消停止并关闭")
	if a.lt.phaseNum != ltRunning || !a.lt.open.Get() {
		t.Fatalf("取消后状态不对：open=%v phase=%d", a.lt.open.Get(), a.lt.phaseNum)
	}
	fake.Release()
	// 取消后并没有停止请求，等待协程在测试结束时才收尾。
	a.lt.runner.Stop()
	ltWait(t, tt, a)
}
