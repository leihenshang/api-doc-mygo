package app

// 更新轮询的定时循环用例：视图只跑一次，轮询必须由窗口定时器（c.After）
// 周期触发；同一时刻只跑一批探测，在途期间到期的只合并成一批；间隔变更
// 会重新排下一次唤醒；未绑定/关闭同步的集合不被探测。
// 全部用 Tester 的虚拟时钟推进（tt.Advance / tt.Frame），不用 sleep 等网络。

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The poll is a timer loop on the window, not a startup-only call: as the
// clock moves each collection's probe comes due again and again, and nothing
// is asked before then.
func TestSyncPollTimerRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stateCalls atomic.Int32
	srv := &syncServer{t: t, cursor: 2}
	base := srv.handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/state" {
			stateCalls.Add(1)
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.syncInterval = time.Minute

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	// The loop follows the tester's clock, so the test moves time with
	// tt.Advance; ordinary tests leave the loop off.
	a.syncAutoPoll = true
	a.syncNowFn = tt.Now
	a.rearmSyncPoll()

	// The first wakeup finds a collection never polled and probes it at once.
	tt.Advance(0)
	pumpFrames(t, tt, "the first probe", func() bool {
		return stateCalls.Load() == 1 && a.syncHasRemoteUpdate(c)
	})
	if got := stateCalls.Load(); got != 1 {
		t.Fatalf("state probes = %d, want 1", got)
	}
	if got := a.syncBadgeSignal().Peek(); got < 1 {
		t.Errorf("sync badge = %d, want the newer server state counted", got)
	}
	rev := a.syncRevSignal().Peek()
	if rev < 1 {
		t.Errorf("sync revision = %d, want the poll to bump the sync surfaces", rev)
	}

	// Half an interval later nothing is due: no request.
	tt.Advance(30 * time.Second)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := stateCalls.Load(); got != 1 {
		t.Fatalf("state probes before the next due = %d, want 1", got)
	}

	// A full period brings the next probe, and another the one after it.
	tt.Advance(30 * time.Second)
	pumpFrames(t, tt, "the second probe", func() bool { return stateCalls.Load() >= 2 })
	tt.Advance(time.Minute)
	pumpFrames(t, tt, "the third probe", func() bool { return stateCalls.Load() >= 3 })
	if got := stateCalls.Load(); got != 3 {
		t.Errorf("state probes after two more periods = %d, want 3", got)
	}
}

// While a probe batch is in flight, periods that come due do not start more
// probes: they leave one pending batch, which runs when the batch in flight
// lands. Slow probes therefore never storm the server.
func TestSyncPollCoalescesInFlight(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stateCalls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := &syncServer{t: t, cursor: 2}
	base := srv.handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/state" {
			if stateCalls.Add(1) == 1 {
				started <- struct{}{}
				<-release
			}
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	a.syncInterval = time.Minute
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.syncAutoPoll = true
	a.syncNowFn = tt.Now
	a.rearmSyncPoll()

	// Wake the loop once and wait until the probe is held inside the server.
	tt.Advance(0)
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the first probe never reached the server")
	}

	// Three periods pass while the probe is blocked: advancing the clock does
	// not wait for it, and the misses do not ask the server again.
	advanced := make(chan struct{})
	go func() {
		tt.Advance(3 * time.Minute)
		close(advanced)
	}()
	select {
	case <-advanced:
	case <-time.After(10 * time.Second):
		t.Fatal("Advance blocked on the in-flight probe")
	}
	if got := stateCalls.Load(); got != 1 {
		t.Fatalf("probes while the first was held = %d, want 1", got)
	}

	// Let the held answer land: the batch finishes and runs the one pending
	// batch, not one per missed period.
	close(release)
	pumpFrames(t, tt, "the coalesced batch", func() bool {
		return stateCalls.Load() >= 2 && a.syncHasRemoteUpdate(c)
	})
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if got := stateCalls.Load(); got != 2 {
		t.Fatalf("probes after release = %d, want 2 (held + one coalesced)", got)
	}

	// Periodic probing resumes from there.
	tt.Advance(2 * time.Minute)
	pumpFrames(t, tt, "the next periodic probe", func() bool { return stateCalls.Load() >= 3 })
}

// probeLog records the project_id of each /api/sync/state request.
type probeLog struct {
	mu  sync.Mutex
	ids []string
}

func (p *probeLog) add(id string) {
	p.mu.Lock()
	p.ids = append(p.ids, id)
	p.mu.Unlock()
}

func (p *probeLog) snapshot() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.ids...)
}

func (p *probeLog) count() int { return len(p.snapshot()) }

// Changing a collection's poll interval re-arms the loop: the next probe
// follows the new interval rather than the one it was sleeping toward, and an
// unbound or paused collection is never probed.
func TestSyncPollIntervalChangeRearms(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var probes probeLog
	srv := &syncServer{t: t, cursor: 2}
	base := srv.handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/state" {
			probes.add(r.URL.Query().Get("project_id"))
		}
		base.ServeHTTP(w, r)
	}))
	defer ts.Close()

	c := syncTestCollection(t)
	unbound := syncTestCollection(t) // same disk shape, but no binding: not a poll target
	a := newAppForTest(t, c, unbound)
	bindTestRoot(t, a, c, ts.URL)

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	a.syncAutoPoll = true
	a.syncNowFn = tt.Now
	a.rearmSyncPoll()

	// The first wakeup probes the never-polled bound collection; the unbound
	// collection is not a target and is not asked.
	tt.Advance(0)
	pumpFrames(t, tt, "the first probe", func() bool { return probes.count() == 1 })
	if ids := probes.snapshot(); len(ids) != 1 || ids[0] != "7" {
		t.Fatalf("probed projects = %v, want only 7", ids)
	}

	// A ten-minute interval keeps the collection quiet.
	if err := a.setSyncPollMinutes(c, 10); err != nil {
		t.Fatalf("set poll interval: %v", err)
	}
	if got := a.syncPollPeriodFor(c); got != 10*time.Minute {
		t.Fatalf("poll period = %v, want 10m", got)
	}
	if d := a.syncNextPoll[mockRootKey(c)].Sub(tt.Now()); d < 9*time.Minute || d > 10*time.Minute {
		t.Fatalf("next probe in %v, want about 10m on the app clock", d)
	}
	tt.Advance(2 * time.Minute)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := probes.count(); got != 1 {
		t.Fatalf("probed during the long interval: %d requests, want 1", got)
	}

	// Shortening the interval to a minute re-arms the loop at once: the probe
	// comes due after a minute rather than after the old ten.
	if err := a.setSyncPollMinutes(c, 1); err != nil {
		t.Fatalf("shorten poll interval: %v", err)
	}
	if d := a.syncNextPoll[mockRootKey(c)].Sub(tt.Now()); d <= 0 || d > time.Minute {
		t.Fatalf("next probe in %v, want within a minute", d)
	}
	tt.Advance(time.Minute)
	pumpFrames(t, tt, "the probe after the interval change", func() bool { return probes.count() == 2 })
	if got := a.syncPollPeriodFor(c); got != time.Minute {
		t.Errorf("poll period = %v, want 1m", got)
	}

	// Pausing the collection stops its probes: a couple of periods pass with no
	// request at all.
	a.setSyncRootEnabled(c, false)
	tt.Advance(2 * time.Minute)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := probes.count(); got != 2 {
		t.Fatalf("a paused collection was probed: %d requests, want 2", got)
	}
}
