package loadtest

// 并发与统计：按次数精确发满、最大并发不超设定、按时间到点停发、
// 手动停止计入已取消、耗时区间与百分位、无响应样本与超过 60 秒的百分位。

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func okSample(elapsed time.Duration) Sample {
	return Sample{Status: 200, Elapsed: elapsed}
}

// TestRunnerSendsExactlyCount at concurrency 10 with 100 requests: exactly 100
// requests go out and no more than 10 are ever in flight at once.
func TestRunnerSendsExactlyCount(t *testing.T) {
	var inFlight, maxInFlight, total atomic.Int64
	do := func(ctx context.Context) Sample {
		cur := inFlight.Add(1)
		for {
			old := maxInFlight.Load()
			if cur <= old || maxInFlight.CompareAndSwap(old, cur) {
				break
			}
		}
		total.Add(1)
		time.Sleep(5 * time.Millisecond)
		inFlight.Add(-1)
		return okSample(5 * time.Millisecond)
	}
	r, err := Start(Config{Concurrency: 10, Count: 100, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if total.Load() != 100 {
		t.Errorf("实际发出 %d 个请求，应为 100", total.Load())
	}
	if st.Completed != 100 || st.Success != 100 || st.Failed != 0 || st.Cancelled != 0 {
		t.Errorf("统计 = %+v", st)
	}
	if st.Outcome != OutcomeCompleted {
		t.Errorf("结束方式 = %q", st.Outcome)
	}
	if maxInFlight.Load() > 10 {
		t.Errorf("最大同时在途 %d，超过并发数 10", maxInFlight.Load())
	}
	if maxInFlight.Load() <= 1 {
		t.Errorf("最大同时在途 %d，并发没有生效", maxInFlight.Load())
	}
	if st.SuccessRate != 1 {
		t.Errorf("成功率 = %v", st.SuccessRate)
	}
	if st.PerSecond <= 0 {
		t.Errorf("每秒完成 = %v", st.PerSecond)
	}
	if st.Elapsed <= 0 || st.EndedAt.Before(st.StartedAt) {
		t.Errorf("耗时应大于 0：%v", st.Elapsed)
	}
	if st.Dispatched != 100 {
		t.Errorf("Dispatched = %d", st.Dispatched)
	}
}

// TestRunnerDurationStopsDispatching 按时间模式：到点后不再发新请求，在途的
// 让它自己跑完，所以总时长可以超过设定时间。
func TestRunnerDurationStopsDispatching(t *testing.T) {
	var mu sync.Mutex
	var sent []time.Time
	var afterDeadline atomic.Int64
	start := time.Now()
	do := func(ctx context.Context) Sample {
		mu.Lock()
		sent = append(sent, time.Now())
		mu.Unlock()
		if time.Since(start) > time.Second+50*time.Millisecond {
			afterDeadline.Add(1)
		}
		time.Sleep(300 * time.Millisecond)
		return okSample(300 * time.Millisecond)
	}
	r, err := Start(Config{Concurrency: 3, StopBy: StopByDuration, DurationSec: 1}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Outcome != OutcomeTimeUp {
		t.Errorf("结束方式 = %q，应为 time_up", st.Outcome)
	}
	if st.Elapsed < time.Second {
		t.Errorf("用了 %v，应至少 1 秒", st.Elapsed)
	}
	if afterDeadline.Load() != 0 {
		t.Errorf("到点后又发出了 %d 个请求", afterDeadline.Load())
	}
	if st.Completed < 3 {
		t.Errorf("1 秒内应至少完成 3 个请求，实际 %d", st.Completed)
	}
	// 最后一个请求在到点之后才回来，所以总时长会超过设定时间一点。
	if st.Elapsed > 2*time.Second {
		t.Errorf("总时长 %v 超出太多", st.Elapsed)
	}
	if st.Completed != len(sent) {
		t.Errorf("发出 %d 个、完成 %d 个，应对得上", len(sent), st.Completed)
	}
	if st.Cancelled != 0 || st.Failed != 0 || st.Success != st.Completed {
		t.Errorf("到点不取消在途请求，统计应为全部完成：%+v", st)
	}
}

// TestRunnerManualStopCancelsInFlight 手动停止：在途请求被取消并单独计入
// 已取消，不计成功率、每秒完成数与延迟。
func TestRunnerManualStopCancelsInFlight(t *testing.T) {
	var dispatched atomic.Int64
	do := func(ctx context.Context) Sample {
		dispatched.Add(1)
		<-ctx.Done()
		return Sample{Failure: FailureCancelled}
	}
	r, err := Start(Config{Concurrency: 5, StopBy: StopByDuration, DurationSec: 30}, do)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	r.Stop()
	st := r.Wait()
	if st.Cancelled != 5 {
		t.Errorf("已取消 = %d，应为 5", st.Cancelled)
	}
	if st.Completed != 0 || st.Success != 0 || st.Failed != 0 {
		t.Errorf("被取消的请求不该算完成：%+v", st)
	}
	if st.SuccessRate != 0 || st.Latency != nil {
		t.Errorf("没有完成请求时不该有成功率与延迟样本：rate=%v latency=%v", st.SuccessRate, st.Latency)
	}
	if st.Outcome != OutcomeStopped {
		t.Errorf("结束方式 = %q，应为 stopped", st.Outcome)
	}
	if n := dispatched.Load(); n != 5 {
		t.Errorf("停止后不应再发新请求，实际发出 %d 个", n)
	}
	before := dispatched.Load()
	time.Sleep(50 * time.Millisecond)
	if dispatched.Load() != before {
		t.Error("停止后仍在发新请求")
	}
	r.Stop() // 再停一次不出问题
}

// TestRunnerStopMidCountKeepsFinished 中途停止时已经完成的请求照常统计。
func TestRunnerStopMidCountKeepsFinished(t *testing.T) {
	do := func(ctx context.Context) Sample {
		select {
		case <-time.After(10 * time.Millisecond):
			return okSample(10 * time.Millisecond)
		case <-ctx.Done():
			return Sample{Failure: FailureCancelled}
		}
	}
	r, err := Start(Config{Concurrency: 4, Count: 1000000, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	r.Stop()
	st := r.Wait()
	if st.Outcome != OutcomeStopped {
		t.Errorf("结束方式 = %q，应为 stopped", st.Outcome)
	}
	if st.Completed == 0 {
		t.Fatal("停止前应有已完成的请求")
	}
	if st.Completed+st.Cancelled > 1000000 {
		t.Errorf("统计 = %+v", st)
	}
	if st.Completed != st.Success+st.Failed {
		t.Errorf("完成数应对得上成功加失败：%+v", st)
	}
	if st.Latency == nil {
		t.Error("有完成的请求就该有延迟样本")
	}
	// 之后补停一次不影响已经判定的结束方式。
	r.Stop()
	if again := r.Wait(); again.Outcome != st.Outcome || again.Completed != st.Completed {
		t.Errorf("Wait 应返回同一份结果：%+v vs %+v", again, st)
	}
}

// TestRunnerCountsFailuresAndStatusCodes 状态码按大小排序、失败分四类、
// 第一条错误只留一条且去掉查询参数，非 2xx 不写第一条错误。
func TestRunnerCountsFailuresAndStatusCodes(t *testing.T) {
	var seq atomic.Int64
	samples := []Sample{
		{Status: 200, Elapsed: 20 * time.Millisecond},
		{Status: 500, Elapsed: 30 * time.Millisecond},
		{Status: 404, Elapsed: 25 * time.Millisecond},
		{Status: 503, Elapsed: 26 * time.Millisecond},
		{Failure: FailureTimeout, Error: `Get "http://api.example.com/orders?token=secret": context deadline exceeded`},
		{Failure: FailureConnect, Error: `dial tcp 127.0.0.1:9: connect: connection refused`},
		{Failure: FailureInterrupted, Error: "unexpected EOF"},
		{Failure: FailureOther, Error: "something else"},
		{Failure: FailureCancelled},
	}
	do := func(ctx context.Context) Sample {
		i := int(seq.Add(1)) - 1
		if i >= len(samples) {
			return Sample{Failure: FailureCancelled}
		}
		return samples[i]
	}
	r, err := Start(Config{Concurrency: 1, Count: len(samples), StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Completed != 8 || st.Success != 1 || st.Failed != 7 || st.Cancelled != 1 {
		t.Fatalf("统计 = %+v", st)
	}
	if st.Failures != (Failures{Timeout: 1, Connect: 1, Interrupted: 1, Other: 1}) {
		t.Errorf("失败分类 = %+v", st.Failures)
	}
	wantCodes := []StatusCodeCount{{200, 1}, {404, 1}, {500, 1}, {503, 1}}
	if len(st.StatusCodes) != len(wantCodes) {
		t.Fatalf("状态码 = %v，应为 %v", st.StatusCodes, wantCodes)
	}
	for i, want := range wantCodes {
		if st.StatusCodes[i] != want {
			t.Errorf("状态码第 %d 项 = %v，应为 %v", i, st.StatusCodes[i], want)
		}
	}
	if st.FirstError != `Get "http://api.example.com/orders": context deadline exceeded` {
		t.Errorf("第一条错误 = %q", st.FirstError)
	}
	// 拿到响应的 4 个请求有延迟样本，失败与取消的没有。
	if st.Latency == nil {
		t.Fatal("应有延迟样本")
	}
	if st.Latency.Min != 20 || st.Latency.Max != 30 {
		t.Errorf("最小/最大延迟 = %d/%d", st.Latency.Min, st.Latency.Max)
	}
	if st.Latency.Average != 25.3 { // (20+25+26+30)/4 = 25.25 → 25.3
		t.Errorf("平均延迟 = %v", st.Latency.Average)
	}
}

// TestRunnerNoResponseSamples 连不上、超时都没有延迟样本，成功率按 0 记。
func TestRunnerNoResponseSamples(t *testing.T) {
	do := func(ctx context.Context) Sample {
		return Sample{Failure: FailureTimeout, Error: "context deadline exceeded"}
	}
	r, err := Start(Config{Concurrency: 2, Count: 4, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Latency != nil {
		t.Errorf("没有响应时延迟应为 nil，实际 %+v", st.Latency)
	}
	if st.Completed != 4 || st.Failed != 4 || st.SuccessRate != 0 {
		t.Errorf("统计 = %+v", st)
	}
	if st.Failures.Timeout != 4 {
		t.Errorf("超时数量 = %d", st.Failures.Timeout)
	}
	if len(st.StatusCodes) != 0 {
		t.Errorf("没有响应时不该有状态码：%v", st.StatusCodes)
	}
}

// TestRunnerOver60SecondsPercentile 落在「超过 60 秒」那一档时，95% 与 99% 为
// nil（导出写 null），平均值与最大最小照常是数字。
func TestRunnerOver60SecondsPercentile(t *testing.T) {
	do := func(ctx context.Context) Sample {
		return okSample(61 * time.Second)
	}
	r, err := Start(Config{Concurrency: 2, Count: 4, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Latency == nil {
		t.Fatal("应有延迟样本")
	}
	if st.Latency.P95 != nil || st.Latency.P99 != nil {
		t.Errorf("超过 60 秒的百分位应为 nil：p95=%v p99=%v", st.Latency.P95, st.Latency.P99)
	}
	if st.Latency.Max != 61000 || st.Latency.Min != 61000 {
		t.Errorf("最小/最大 = %d/%d", st.Latency.Min, st.Latency.Max)
	}
}

// TestRunnerSmallPercentileUsesBucketUpper 20 毫秒的样本落在 20–21 毫秒这一档，
// 报出的 95% 与 99% 取该档上限 21。
func TestRunnerSmallPercentileUsesBucketUpper(t *testing.T) {
	var seq atomic.Int64
	do := func(ctx context.Context) Sample {
		n := seq.Add(1)
		if n <= 19 {
			return okSample(20 * time.Millisecond)
		}
		return okSample(20*time.Millisecond + 500*time.Microsecond)
	}
	r, err := Start(Config{Concurrency: 1, Count: 100, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Latency.P95 == nil || *st.Latency.P95 != 21 {
		t.Errorf("p95 = %v，应为 21", st.Latency.P95)
	}
	if st.Latency.P99 == nil || *st.Latency.P99 != 21 {
		t.Errorf("p99 = %v，应为 21", st.Latency.P99)
	}
	if st.Latency.Min != 20 {
		t.Errorf("min = %d，应为 20", st.Latency.Min)
	}
}

func TestBucketOfAndUpper(t *testing.T) {
	cases := []struct {
		ms    time.Duration
		idx   int
		upper int
		hasUp bool
	}{
		{0, 0, 1, true},
		{500 * time.Microsecond, 0, 1, true},
		{1 * time.Millisecond, 1, 2, true},
		{20 * time.Millisecond, 20, 21, true},
		{999 * time.Millisecond, 999, 1000, true},
		{1000 * time.Millisecond, 1000, 1010, true},
		{1009 * time.Millisecond, 1000, 1010, true},
		{1010 * time.Millisecond, 1001, 1020, true},
		{9999 * time.Millisecond, 1899, 10000, true},
		{10 * time.Second, 1900, 10100, true},
		{59 * time.Second, 2390, 59100, true},
		{59999 * time.Millisecond, 2399, 60000, true},
		{60 * time.Second, 2399, 60000, true},
		{60001 * time.Millisecond, overflowIdx, 0, false},
		{90 * time.Second, overflowIdx, 0, false},
	}
	for _, c := range cases {
		idx := bucketOf(c.ms)
		if idx != c.idx {
			t.Errorf("bucketOf(%v) = %d，应为 %d", c.ms, idx, c.idx)
			continue
		}
		upper, ok := bucketUpper(idx)
		if ok != c.hasUp || (ok && upper != c.upper) {
			t.Errorf("bucketUpper(%d) = %d,%v，应为 %d,%v", idx, upper, ok, c.upper, c.hasUp)
		}
	}
}

// TestPercentileNeedsAtLeastThatShare 95% 是「至少 95% 的样本不超过它」的最小值，
// 样本里混进几条慢请求不会把 95% 拽到最高档。
func TestPercentileNeedsAtLeastThatShare(t *testing.T) {
	var buckets [bucketCount]uint32
	for i := 0; i < 90; i++ {
		buckets[bucketOf(20*time.Millisecond)]++
	}
	for i := 0; i < 10; i++ {
		buckets[bucketOf(300*time.Millisecond)]++
	}
	got := percentile(&buckets, 100, 95)
	if got == nil || *got != 301 {
		t.Errorf("95%% = %v，应为 301", got)
	}
	if got := percentile(&buckets, 100, 99); got == nil || *got != 301 {
		t.Errorf("99%% = %v，应为 301", got)
	}
	if got := percentile(&buckets, 0, 95); got != nil {
		t.Errorf("没有样本时百分位应为 nil，实际 %v", got)
	}

	var one [bucketCount]uint32
	one[bucketOf(2000*time.Millisecond)] = 1
	if got := percentile(&one, 1, 95); got == nil || *got != 2010 {
		t.Errorf("单样本 95%% = %v，应为 2010", got)
	}
	var slow [bucketCount]uint32
	slow[bucketOf(61*time.Second)] = 1
	if got := percentile(&slow, 1, 95); got != nil {
		t.Errorf("超过 60 秒应为 nil，实际 %v", *got)
	}
}

// TestRunnerSnapshotDuringRun 运行中可以不停取快照，取到的数字只增不减，
// 最终结果与结束后的快照一致。
func TestRunnerSnapshotDuringRun(t *testing.T) {
	do := func(ctx context.Context) Sample {
		time.Sleep(3 * time.Millisecond)
		return okSample(3 * time.Millisecond)
	}
	r, err := Start(Config{Concurrency: 4, Count: 80, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	var lastCompleted int
	var mu sync.Mutex
	stopPolling := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stopPolling:
				return
			default:
			}
			snap := r.Snapshot()
			mu.Lock()
			if snap.Completed < lastCompleted {
				t.Errorf("快照里的完成数倒退了：%d → %d", lastCompleted, snap.Completed)
			}
			lastCompleted = snap.Completed
			mu.Unlock()
			if snap.Completed > 0 && snap.Latency == nil {
				t.Errorf("有完成的请求却没有延迟样本：%+v", snap)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	final := r.Wait()
	close(stopPolling)
	wg.Wait()
	if final.Completed != 80 {
		t.Errorf("完成数 = %d，应为 80", final.Completed)
	}
	after := r.Snapshot()
	if after.Completed != final.Completed || after.StartedAt != final.StartedAt ||
		after.EndedAt != final.EndedAt || after.Outcome != final.Outcome {
		t.Errorf("结束后的快照应与最终结果一致：%+v vs %+v", after, final)
	}
}

// TestRunnerStopAfterTimeUpStaysTimeUp 到点已经收尾的按时间测试，之后再调一次
// Stop 也不会把结束方式改成「已手动停止」。
func TestRunnerStopAfterTimeUpStaysTimeUp(t *testing.T) {
	do := func(ctx context.Context) Sample { return okSample(time.Millisecond) }
	r, err := Start(Config{Concurrency: 2, StopBy: StopByDuration, DurationSec: 1}, do)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	r.Stop()
	st := r.Wait()
	if st.Outcome != OutcomeTimeUp {
		t.Errorf("结束方式 = %q，应为 time_up", st.Outcome)
	}
	if st.Cancelled != 0 {
		t.Errorf("到点后没有在途请求了，不该有已取消：%d", st.Cancelled)
	}
}

// waitUntil polls a condition the runner reaches on its own workers.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

// TestRunnerStopWithAllDispatchedStillStopped 按次数模式里全部请求都派发出去、
// 还在等响应时手动停止：被取消的请求说明是手动停的，结束方式必须是已手动停止，
// 不能因为「总数已经派发完」算成已完成。
func TestRunnerStopWithAllDispatchedStillStopped(t *testing.T) {
	do := func(ctx context.Context) Sample {
		<-ctx.Done()
		return Sample{Failure: FailureCancelled}
	}
	r, err := Start(Config{Concurrency: 10, Count: 10, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "10 个请求全部派发", func() bool { return r.Snapshot().Dispatched == 10 })
	r.Stop()
	st := r.Wait()
	if st.Cancelled != 10 || st.Completed != 0 {
		t.Errorf("统计 = %+v，应为 10 个已取消、0 个完成", st)
	}
	if st.Outcome != OutcomeStopped {
		t.Errorf("结束方式 = %q，应为 stopped", st.Outcome)
	}
}

// TestRunnerStopInFlightAfterDeadlineIsStopped 按时间模式已过截止时间、还有请求
// 在途时手动停止：取消发生在收尾阶段，结束方式仍是已手动停止，不是到时结束。
func TestRunnerStopInFlightAfterDeadlineIsStopped(t *testing.T) {
	do := func(ctx context.Context) Sample {
		<-ctx.Done()
		return Sample{Failure: FailureCancelled}
	}
	r, err := Start(Config{Concurrency: 2, StopBy: StopByDuration, DurationSec: 1}, do)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "2 个请求全部派发", func() bool { return r.Snapshot().Dispatched == 2 })
	// 等过截止时间：这时已经没有新请求，但两个在途请求还没回来。
	time.Sleep(1100 * time.Millisecond)
	if snap := r.Snapshot(); snap.Dispatched != 2 {
		t.Fatalf("到点后又发出了新请求：Dispatched = %d", snap.Dispatched)
	}
	r.Stop()
	st := r.Wait()
	if st.Cancelled != 2 || st.Completed != 0 {
		t.Errorf("统计 = %+v，应为 2 个已取消、0 个完成", st)
	}
	if st.Outcome != OutcomeStopped {
		t.Errorf("结束方式 = %q，应为 stopped", st.Outcome)
	}
}

// TestRunnerNoCancelKeepsNaturalOutcome 没有请求被取消时，结束方式按原来的规则：
// 次数跑满算已完成，到时间算到时结束（即使到点后又调了一次 Stop）。
func TestRunnerNoCancelKeepsNaturalOutcome(t *testing.T) {
	do := func(ctx context.Context) Sample { return okSample(time.Millisecond) }
	r, err := Start(Config{Concurrency: 2, Count: 6, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	if st := r.Wait(); st.Outcome != OutcomeCompleted || st.Completed != 6 || st.Cancelled != 0 {
		t.Errorf("按次数跑满 = %+v", st)
	}
	r.Stop()
	if st := r.Wait(); st.Outcome != OutcomeCompleted {
		t.Errorf("跑完后补停一次仍是 completed，实际 %q", st.Outcome)
	}

	timed, err := Start(Config{Concurrency: 2, StopBy: StopByDuration, DurationSec: 1}, func(ctx context.Context) Sample {
		time.Sleep(50 * time.Millisecond)
		return okSample(50 * time.Millisecond)
	})
	if err != nil {
		t.Fatal(err)
	}
	if st := timed.Wait(); st.Outcome != OutcomeTimeUp || st.Cancelled != 0 || st.Completed == 0 {
		t.Errorf("按时间到点 = %+v", st)
	}
}

// TestRunnerConcurrencyAboveCount 并发数大于总次数时，worker 领不到号就退出，
// 实际只发出设定次数，不会多发。
func TestRunnerConcurrencyAboveCount(t *testing.T) {
	var total atomic.Int64
	do := func(ctx context.Context) Sample {
		total.Add(1)
		time.Sleep(5 * time.Millisecond)
		return okSample(5 * time.Millisecond)
	}
	r, err := Start(Config{Concurrency: 20, Count: 5, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if got := total.Load(); got != 5 {
		t.Errorf("实际发出 %d 个请求，应为 5", got)
	}
	if st.Dispatched != 5 || st.Completed != 5 || st.Success != 5 || st.Cancelled != 0 {
		t.Errorf("统计 = %+v", st)
	}
	if st.Outcome != OutcomeCompleted {
		t.Errorf("结束方式 = %q", st.Outcome)
	}
}

// TestRunnerMergesLatencyAcrossWorkers 两个协程的样本在最终合并里都算进去：
// 最小、最大、平均与状态码分布都合并，而不是只留一个协程的数字。
func TestRunnerMergesLatencyAcrossWorkers(t *testing.T) {
	var seq atomic.Int64
	do := func(ctx context.Context) Sample {
		if seq.Add(1) == 1 {
			return Sample{Status: 200, Elapsed: 10 * time.Millisecond}
		}
		return Sample{Status: 500, Elapsed: 30 * time.Millisecond}
	}
	r, err := Start(Config{Concurrency: 2, Count: 2, StopBy: StopByCount}, do)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Wait()
	if st.Completed != 2 || st.Success != 1 || st.Failed != 1 {
		t.Fatalf("统计 = %+v", st)
	}
	if st.Latency == nil {
		t.Fatal("应有延迟样本")
	}
	if st.Latency.Min != 10 || st.Latency.Max != 30 || st.Latency.Average != 20 {
		t.Errorf("合并延迟 = %+v，应为 min 10 / max 30 / avg 20", st.Latency)
	}
	if len(st.StatusCodes) != 2 || st.StatusCodes[0] != (StatusCodeCount{200, 1}) || st.StatusCodes[1] != (StatusCodeCount{500, 1}) {
		t.Errorf("合并状态码 = %+v", st.StatusCodes)
	}
}

// TestPercentileExactShareBoundary 至少 95% 的样本不超过它：95 个快样本加 5 个
// 慢样本时，95% 落在快样本的区间上限，99% 落在慢样本的区间上限。
func TestPercentileExactShareBoundary(t *testing.T) {
	var buckets [bucketCount]uint32
	for i := 0; i < 95; i++ {
		buckets[bucketOf(20*time.Millisecond)]++
	}
	for i := 0; i < 5; i++ {
		buckets[bucketOf(300*time.Millisecond)]++
	}
	if got := percentile(&buckets, 100, 95); got == nil || *got != 21 {
		t.Errorf("95%% = %v，应为 21（95 个快样本已经够 95%%）", got)
	}
	if got := percentile(&buckets, 100, 99); got == nil || *got != 301 {
		t.Errorf("99%% = %v，应为 301", got)
	}

	var small [bucketCount]uint32
	for i := 0; i < 19; i++ {
		small[bucketOf(20*time.Millisecond)]++
	}
	small[bucketOf(300*time.Millisecond)]++
	if got := percentile(&small, 20, 95); got == nil || *got != 21 {
		t.Errorf("20 个样本的 95%% = %v，应为 21", got)
	}
}
