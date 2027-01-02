package loadtest

// 运行器：并发发送、按次数或时间停发、手动停止、每个协程本地统计与合并。

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Latency samples are counted per bucket instead of being kept: 1 ms steps up
// to a second, 10 ms steps up to ten seconds, 100 ms steps up to a minute, and
// one bucket for anything longer.
const (
	msLimit     = 1000 // 0–1 s, 1 ms per bucket
	tenSCount   = 900  // 1–10 s, 10 ms per bucket
	minuteCount = 500  // 10–60 s, 100 ms per bucket
	overflowIdx = msLimit + tenSCount + minuteCount
	bucketCount = overflowIdx + 1
)

// bucketOf maps one latency to its bucket. A value just over a bucket bound
// falls into the next bucket, so a reported percentile is never below the real
// value.
func bucketOf(d time.Duration) int {
	ms := float64(d) / float64(time.Millisecond)
	switch {
	case ms < 1000:
		if ms <= 0 {
			return 0
		}
		return int(ms)
	case ms < 10000:
		return msLimit + int((ms-1000)/10)
	case ms < 60000:
		return msLimit + tenSCount + int((ms-10000)/100)
	case ms <= 60000:
		// Exactly one minute still fits the last timed bucket; only longer
		// samples belong to the overflow bucket.
		return overflowIdx - 1
	default:
		return overflowIdx
	}
}

// bucketUpper is the millisecond bound a reported percentile stands for. The
// last bucket has no bound in milliseconds: it means more than 60 seconds.
func bucketUpper(i int) (int, bool) {
	switch {
	case i < 0 || i >= bucketCount:
		return 0, false
	case i < msLimit:
		return i + 1, true
	case i < msLimit+tenSCount:
		return 1000 + (i-msLimit+1)*10, true
	case i < overflowIdx:
		return 10000 + (i-msLimit-tenSCount+1)*100, true
	default:
		return 0, false
	}
}

// worker holds one sending goroutine's own numbers. Each worker takes only its
// own lock, so requests never queue behind each other for a shared counter.
type worker struct {
	mu         sync.Mutex
	dispatched int
	completed  int
	success    int
	failed     int
	cancelled  int
	samples    int
	sum        time.Duration
	min        time.Duration
	max        time.Duration
	buckets    [bucketCount]uint32
	status     map[int]int
	failures   Failures
	firstError string
}

func (w *worker) begin() {
	w.mu.Lock()
	w.dispatched++
	w.mu.Unlock()
}

func (w *worker) record(s Sample) {
	if s.Failure == FailureNone && s.Status == 0 {
		// A request that neither got a response nor said why still finished
		// badly; counting it as "other" keeps the numbers adding up.
		s.Failure = FailureOther
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if s.Failure == FailureCancelled {
		w.cancelled++
		return
	}
	w.completed++
	if s.Status > 0 {
		if w.status == nil {
			w.status = map[int]int{}
		}
		w.status[s.Status]++
		w.samples++
		w.sum += s.Elapsed
		if w.samples == 1 || s.Elapsed < w.min {
			w.min = s.Elapsed
		}
		if w.samples == 1 || s.Elapsed > w.max {
			w.max = s.Elapsed
		}
		w.buckets[bucketOf(s.Elapsed)]++
	}
	switch s.Failure {
	case FailureTimeout:
		w.failed++
		w.failures.Timeout++
	case FailureConnect:
		w.failed++
		w.failures.Connect++
	case FailureInterrupted:
		w.failed++
		w.failures.Interrupted++
	case FailureOther:
		w.failed++
		w.failures.Other++
	case FailureNone:
		if s.Status >= 200 && s.Status < 300 {
			w.success++
		} else {
			w.failed++
		}
	}
	if s.Failure != FailureNone && w.firstError == "" {
		w.firstError = CleanError(s.Error)
	}
}

// Runner is one running load test. Its zero value is not usable; Start makes
// one.
type Runner struct {
	cfg      Config
	do       DoFunc
	started  time.Time
	deadline time.Time

	ctx    context.Context
	cancel context.CancelFunc
	stop   atomic.Bool
	next   atomic.Int64

	workers []*worker
	wg      sync.WaitGroup

	mu     sync.Mutex
	waited bool
	final  Stats
}

// Start checks cfg and launches one goroutine per concurrent request. In count
// mode the workers share one counter, so exactly Count requests go out. In
// duration mode a worker stops taking new requests once the deadline passes,
// and requests already on the wire are left to finish on their own timeout.
func Start(cfg Config, do DoFunc) (*Runner, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if do == nil {
		return nil, errors.New("loadtest: send function is nil")
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	r := &Runner{cfg: cfg, do: do, started: now, ctx: ctx, cancel: cancel}
	if cfg.StopBy == StopByDuration {
		r.deadline = now.Add(time.Duration(cfg.DurationSec) * time.Second)
	}
	r.workers = make([]*worker, cfg.Concurrency)
	for i := range r.workers {
		r.workers[i] = &worker{}
		r.wg.Add(1)
		go r.work(i)
	}
	return r, nil
}

// Stop ends the test by hand: no new request is taken and every request still
// waiting for an answer is cancelled and counted as cancelled. Calling it after
// the test finished does nothing.
func (r *Runner) Stop() {
	r.stop.Store(true)
	r.cancel()
}

// Snapshot is the merged numbers at this moment. It is safe to call from any
// goroutine while the test runs, which is how the dialog refreshes.
func (r *Runner) Snapshot() Stats {
	r.mu.Lock()
	done, final := r.waited, r.final
	r.mu.Unlock()
	if done {
		return final
	}
	return r.merge(time.Now())
}

// Wait blocks until every sending goroutine has exited and returns the final
// numbers. Calling it again returns the same result.
func (r *Runner) Wait() Stats {
	r.mu.Lock()
	if r.waited {
		st := r.final
		r.mu.Unlock()
		return st
	}
	r.mu.Unlock()
	r.wg.Wait()
	r.cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.waited {
		r.final = r.merge(time.Now())
		r.waited = true
	}
	return r.final
}

func (r *Runner) work(i int) {
	defer r.wg.Done()
	w := r.workers[i]
	for {
		if r.stop.Load() || !r.claim() {
			return
		}
		w.begin()
		s := r.do(r.ctx)
		w.record(s)
		if r.ctx.Err() != nil {
			return
		}
	}
}

func (r *Runner) claim() bool {
	if r.cfg.StopBy == StopByCount {
		return r.next.Add(1) <= int64(r.cfg.Count)
	}
	return time.Now().Before(r.deadline)
}

// merge combines the workers' numbers. It runs at most once per snapshot, not
// once per request.
func (r *Runner) merge(ended time.Time) Stats {
	st := Stats{StartedAt: r.started, EndedAt: ended, Elapsed: ended.Sub(r.started)}
	if st.Elapsed < 0 {
		st.Elapsed = 0
	}
	var buckets [bucketCount]uint32
	status := map[int]int{}
	var sum, minD, maxD time.Duration
	samples := 0
	for _, w := range r.workers {
		w.mu.Lock()
		st.Dispatched += w.dispatched
		st.Completed += w.completed
		st.Success += w.success
		st.Failed += w.failed
		st.Cancelled += w.cancelled
		st.Failures.Timeout += w.failures.Timeout
		st.Failures.Connect += w.failures.Connect
		st.Failures.Interrupted += w.failures.Interrupted
		st.Failures.Other += w.failures.Other
		if st.FirstError == "" && w.firstError != "" {
			st.FirstError = w.firstError
		}
		if w.samples > 0 {
			if samples == 0 || w.min < minD {
				minD = w.min
			}
			if samples == 0 || w.max > maxD {
				maxD = w.max
			}
			sum += w.sum
			samples += w.samples
			for i, c := range w.buckets {
				if c != 0 {
					buckets[i] += c
				}
			}
			for code, n := range w.status {
				status[code] += n
			}
		}
		w.mu.Unlock()
	}
	if st.Completed > 0 {
		st.SuccessRate = round4(float64(st.Success) / float64(st.Completed))
	}
	if secs := st.Elapsed.Seconds(); secs > 0 {
		st.PerSecond = round1(float64(st.Completed) / secs)
	}
	if samples > 0 {
		st.Latency = &LatencyStats{
			Min:     int(math.Round(msOf(minD))),
			Average: round1(msOf(sum) / float64(samples)),
			P95:     percentile(&buckets, samples, 95),
			P99:     percentile(&buckets, samples, 99),
			Max:     int(math.Round(msOf(maxD))),
		}
	}
	if len(status) > 0 {
		codes := make([]int, 0, len(status))
		for code := range status {
			codes = append(codes, code)
		}
		sort.Ints(codes)
		st.StatusCodes = make([]StatusCodeCount, 0, len(codes))
		for _, code := range codes {
			st.StatusCodes = append(st.StatusCodes, StatusCodeCount{Status: code, Count: status[code]})
		}
	}
	st.Outcome = r.outcome(st)
	return st
}

// outcome reports how the run ended. A request that was cancelled means the
// user stopped the test by hand, so that is what it counts as, even when every
// request had already been sent or the deadline had already passed; with
// nothing cancelled, a count run completed and a timed run ran out of time.
func (r *Runner) outcome(st Stats) Outcome {
	if st.Cancelled > 0 {
		return OutcomeStopped
	}
	if r.cfg.StopBy == StopByDuration {
		return OutcomeTimeUp
	}
	return OutcomeCompleted
}

// percentile finds the smallest bucket bound at least p percent of the samples
// do not exceed. A nil result means that bound is past 60 seconds.
func percentile(buckets *[bucketCount]uint32, n int, p int) *int {
	if n <= 0 {
		return nil
	}
	target := (n*p + 99) / 100
	sum := 0
	for i, c := range buckets {
		sum += int(c)
		if sum >= target {
			upper, ok := bucketUpper(i)
			if !ok {
				return nil
			}
			return &upper
		}
	}
	return nil
}

func msOf(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
