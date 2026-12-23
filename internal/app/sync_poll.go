package app

import (
	"errors"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// autoSyncInterval is the default period between update polls for a
// collection. Five minutes is short enough to feel live and long enough not to
// hammer a small server.
const autoSyncInterval = 5 * time.Minute

// maxSyncPollMinutes bounds one collection's interval: one day is the longest
// a user can wait between checks.
const maxSyncPollMinutes = 1440

// syncPollPeriodFor resolves the update-poll interval of one collection:
// tests may override it with syncInterval; otherwise the collection's own
// pollMinutes wins, falling back to five minutes when unset and clamping to
// one day.
func (a *app) syncPollPeriodFor(col *collection) time.Duration {
	if a.syncInterval > 0 {
		return a.syncInterval
	}
	minutes := 0
	if col != nil {
		minutes = col.Binding.PollMinutes
	}
	if minutes <= 0 {
		return autoSyncInterval
	}
	if minutes > maxSyncPollMinutes {
		minutes = maxSyncPollMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// setSyncPollMinutes saves one collection's poll interval into its .sync.json
// and rearms that collection's next probe.
func (a *app) setSyncPollMinutes(col *collection, minutes int) error {
	if col == nil {
		return errors.New(T("没有集合"))
	}
	if minutes < 1 {
		minutes = 1
	}
	if minutes > maxSyncPollMinutes {
		minutes = maxSyncPollMinutes
	}
	b := col.Binding
	b.PollMinutes = minutes
	if err := a.setSyncBinding(col, b); err != nil {
		return err
	}
	if a.syncNextPoll == nil {
		a.syncNextPoll = map[string]time.Time{}
	}
	a.syncNextPoll[mockRootKey(col)] = a.syncNow().Add(a.syncPollPeriodFor(col))
	// The loop may be sleeping toward the old, later time: re-arm it so the new
	// interval takes effect now.
	a.rearmSyncPoll()
	return nil
}

// syncPollDue returns the targets whose next probe is due and rearms them.
// Each collection carries its own next-poll time, so a short interval on one
// root never accelerates another root's probing.
func (a *app) syncPollDue(targets []*collection, now time.Time) []*collection {
	if a.syncNextPoll == nil {
		a.syncNextPoll = map[string]time.Time{}
	}
	var due []*collection
	for _, col := range targets {
		if a.syncIsRunning(col) {
			continue
		}
		key := mockRootKey(col)
		if next, ok := a.syncNextPoll[key]; ok && now.Before(next) {
			continue
		}
		due = append(due, col)
		a.syncNextPoll[key] = now.Add(a.syncPollPeriodFor(col))
	}
	return due
}

// syncNow reads the clock the update poll uses: time.Now unless a test set
// syncNowFn (a Tester's Now, so due times follow its virtual clock).
func (a *app) syncNow() time.Time {
	if a.syncNowFn != nil {
		return a.syncNowFn()
	}
	return time.Now()
}

// syncPollMaxWait is the longest the poll loop sleeps between wakeups: it
// bounds how long a binding, an enabled switch or an interval changed
// elsewhere takes to be noticed, without waking for nothing (a wakeup with no
// collection due sends no request).
const syncPollMaxWait = 15 * time.Second

// startSyncPoll records the window's context and arms the update-poll loop
// when auto polling is on. The view calls it once; a second call re-arms the
// one loop rather than starting another. The timer belongs to the window, so
// closing it stops the loop.
func (a *app) startSyncPoll(c *ui.Context) {
	a.syncPollCtx = c
	if !a.syncAutoPoll {
		return
	}
	a.armSyncPoll()
}

// rearmSyncPoll reschedules the armed wakeup after the poll times changed (an
// interval edited) or a test turned the loop on after the view was built.
func (a *app) rearmSyncPoll() {
	if !a.syncAutoPoll || a.syncPollCtx == nil {
		return
	}
	a.armSyncPoll()
}

// armSyncPoll cancels the armed wakeup, if any, and arms the next one: the
// earliest due collection, or the heartbeat when nothing is due sooner.
func (a *app) armSyncPoll() {
	if a.syncPollCancel != nil {
		a.syncPollCancel()
		a.syncPollCancel = nil
	}
	c := a.syncPollCtx
	if c == nil || !a.syncAutoPoll {
		return
	}
	a.syncPollCancel = c.After(a.nextSyncPollWait(a.syncNow()), func() {
		// This wakeup has fired: nothing is armed until syncPollWake re-arms.
		a.syncPollCancel = nil
		a.syncPollWake(c)
	})
}

// nextSyncPollWait is how long the loop may sleep until the earliest manual
// collection's next probe, capped at the heartbeat. A manual collection with
// no next-probe time yet (never polled) is due at once.
func (a *app) nextSyncPollWait(now time.Time) time.Duration {
	wait := syncPollMaxWait
	for _, col := range a.manualSyncTargets() {
		next, ok := a.syncNextPoll[mockRootKey(col)]
		if !ok {
			return 0
		}
		if d := next.Sub(now); d < wait {
			if d < 0 {
				d = 0
			}
			wait = d
		}
	}
	return wait
}

// syncPollWake is one wakeup of the timer loop: it fires the due probes (or
// leaves one pending batch when a batch is in flight) and arms the next
// wakeup.
func (a *app) syncPollWake(c *ui.Context) {
	if !a.syncAutoPoll {
		return
	}
	a.syncPollStep(a.syncNow(), c.Post)
	a.armSyncPoll()
}

// syncPollStep probes the manual collections due at now, or leaves them as one
// pending batch while a probe batch is in flight: slow probes never storm the
// server however many wakeups miss them. post brings the results back to the
// main thread.
func (a *app) syncPollStep(now time.Time, post func(func())) {
	due := a.syncPollDue(a.manualSyncTargets(), now)
	if len(due) == 0 {
		return
	}
	if a.syncPollInFlight {
		a.addSyncPollPending(due)
		return
	}
	a.startSyncPollBatch(due, post)
}

// addSyncPollPending adds due to the single pending batch, once per
// collection: repeated misses during one long probe still run one more batch,
// not one per miss.
func (a *app) addSyncPollPending(due []*collection) {
	for _, col := range due {
		seen := false
		for _, p := range a.syncPollPending {
			if p == col {
				seen = true
				break
			}
		}
		if !seen {
			a.syncPollPending = append(a.syncPollPending, col)
		}
	}
}

// startSyncPollBatch probes targets on a worker goroutine (HTTP off the main
// thread) and posts the results back through post, where they are applied and,
// when a batch came due meanwhile, one more batch starts.
func (a *app) startSyncPollBatch(targets []*collection, post func(func())) {
	batch := append([]*collection(nil), targets...)
	// The probe's inputs are taken here, on the main thread: the goroutine then
	// only does HTTP and reads nothing of the app.
	tasks := a.syncPollTasks(batch)
	a.syncPollInFlight = true
	a.jobs.Go(func() {
		results := pollSyncTasks(tasks)
		post(func() {
			a.syncPollInFlight = false
			a.applySyncPollResults(results)
			if len(a.syncPollPending) > 0 {
				next := a.syncPollPending
				a.syncPollPending = nil
				a.startSyncPollBatch(next, post)
			}
		})
	})
}

// autoSyncTick probes the due manual-sync collections inline at the app's
// clock: one step for tests and internal callers. The window’s loop runs
// syncPollWake on its timer instead, off the main thread and coalesced.
func (a *app) autoSyncTick() {
	due := a.syncPollDue(a.manualSyncTargets(), a.syncNow())
	if len(due) == 0 {
		return
	}
	a.pollManualUpdateTargets(due)
}

// syncHasRemoteUpdate reports whether the last lightweight poll saw a newer
// server cursor for this collection.
func (a *app) syncHasRemoteUpdate(col *collection) bool {
	if a == nil || col == nil {
		return false
	}
	return a.syncRemoteUpdates[mockRootKey(col)]
}

// syncRemoteUpdateCount is the approximate number of newer server items seen
// by the last poll, at least 1 whenever an update is flagged.
func (a *app) syncRemoteUpdateCount(col *collection) int {
	if a == nil || col == nil || !a.syncHasRemoteUpdate(col) {
		return 0
	}
	if a.syncRemoteUpdateCounts != nil {
		if n := a.syncRemoteUpdateCounts[mockRootKey(col)]; n > 0 {
			return n
		}
	}
	return 1
}

func (a *app) setSyncRemoteUpdate(col *collection, has bool) {
	count := 0
	if has {
		count = 1
	}
	a.setSyncRemoteUpdateCount(col, has, count)
}

func (a *app) setSyncRemoteUpdateCount(col *collection, has bool, count int) {
	defer a.syncUIBumpAnywhere()
	if a == nil || col == nil {
		return
	}
	if a.syncRemoteUpdates == nil {
		a.syncRemoteUpdates = map[string]bool{}
	}
	if a.syncRemoteUpdateCounts == nil {
		a.syncRemoteUpdateCounts = map[string]int{}
	}
	key := mockRootKey(col)
	if has {
		a.syncRemoteUpdates[key] = true
		if count <= 0 {
			count = 1
		}
		a.syncRemoteUpdateCounts[key] = count
	} else {
		delete(a.syncRemoteUpdates, key)
		delete(a.syncRemoteUpdateCounts, key)
	}
}

// manualSyncTargets lists enabled, bound collections in manual mode. Polling
// all of them is cheap (one state request per collection per interval).
func (a *app) manualSyncTargets() []*collection {
	var out []*collection
	for _, col := range a.collections {
		if col == nil || !col.Binding.IsBound() {
			continue
		}
		if !a.syncRootEnabled(col) {
			continue
		}
		out = append(out, col)
	}
	return out
}

// checkSyncState asks the server for its current cursors and reports whether
// either project-level or global-variable changes are newer than the binding,
// plus an approximate count of the newer items for the sidebar badge.
func (a *app) checkSyncState(col *collection) (bool, int, error) {
	if col == nil || !col.Binding.IsBound() {
		return false, 0, nil
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		return false, 0, err
	}
	state, err := cl.StateSince(col.Binding.ProjectID, col.Binding.Cursor, col.Binding.GlobalCursor)
	if err != nil {
		return false, 0, err
	}
	changed, n := syncStateUpdate(state, col.Binding.Cursor, col.Binding.GlobalCursor)
	if !changed {
		return false, 0, nil
	}
	return true, n, nil
}

// pollManualUpdates performs the timer's state-only check for every manual
// root. It never pulls, pushes or writes request files.
func (a *app) pollManualUpdates() {
	a.pollManualUpdateTargets(a.manualSyncTargets())
}

// syncPollTask is what one collection's probe needs, taken on the main thread
// before the probe runs so its goroutine reads nothing of the app.
type syncPollTask struct {
	key            string
	client         *syncing.Client
	projectID      uint64
	cursor, global int64
	err            error
}

// syncPollResult is what a probe saw, to apply to the live collection back on
// the main thread (a sync may have moved the binding meanwhile).
type syncPollResult struct {
	key            string
	cursor, global int64
	changed        bool
	count          int
}

// syncPollTasks takes the probe inputs for targets, on the main thread.
func (a *app) syncPollTasks(targets []*collection) []syncPollTask {
	tasks := make([]syncPollTask, 0, len(targets))
	for _, col := range targets {
		b := col.Binding
		t := syncPollTask{key: mockRootKey(col), projectID: b.ProjectID, cursor: b.Cursor, global: b.GlobalCursor}
		cl, err := a.syncClientFor(col)
		if err != nil {
			t.err = err
		} else {
			t.client = cl
		}
		tasks = append(tasks, t)
	}
	return tasks
}

// pollSyncTasks runs the probes on the calling goroutine and returns the
// results of those that answered: HTTP only, no app state.
func pollSyncTasks(tasks []syncPollTask) []syncPollResult {
	results := make([]syncPollResult, 0, len(tasks))
	for _, t := range tasks {
		if t.err != nil || t.client == nil {
			continue
		}
		state, err := t.client.StateSince(t.projectID, t.cursor, t.global)
		if err != nil {
			continue
		}
		changed, n := syncStateUpdate(state, t.cursor, t.global)
		results = append(results, syncPollResult{key: t.key, cursor: t.cursor, global: t.global, changed: changed, count: n})
	}
	return results
}

// syncStateUpdate compares the server's cursors with the binding's and
// reports whether either project-level or global-variable changes are newer,
// with an approximate count of the newer items for the sidebar badge.
func syncStateUpdate(state *syncing.StateCounts, cursor, global int64) (bool, int) {
	changed := state.Cursor > cursor || state.GlobalCursor > global
	if !changed {
		return false, 0
	}
	// Prefer the server's row count (it knows how many change_log rows are
	// pending). Old servers omit both fields, so fall back to the cursor gap.
	n := 0
	if state.PendingCount != nil || state.PendingGlobalCount != nil {
		if state.PendingCount != nil {
			n += *state.PendingCount
		}
		if state.PendingGlobalCount != nil {
			n += *state.PendingGlobalCount
		}
		if n <= 0 {
			n = 1
		}
	} else {
		n = int(state.Cursor - cursor)
		if n <= 0 {
			n = int(state.GlobalCursor - global)
		}
		if n <= 0 {
			n = 1
		}
	}
	if n > 999 {
		n = 999
	}
	return true, n
}

// applySyncPollResults applies one probe batch's results on the main thread.
func (a *app) applySyncPollResults(results []syncPollResult) {
	for _, r := range results {
		var live *collection
		for _, c := range a.collections {
			if c != nil && mockRootKey(c) == r.key {
				live = c
				break
			}
		}
		if live == nil || !live.Binding.IsBound() || !a.syncRootEnabled(live) {
			continue
		}
		// A sync may have advanced the binding while the poll was in flight.
		if live.Binding.Cursor != r.cursor || live.Binding.GlobalCursor != r.global {
			continue
		}
		a.setSyncRemoteUpdateCount(live, r.changed, r.count)
	}
}

// pollManualUpdateTargets is the state-only probe for an explicit set of
// collections (the due ones from the timer, or all targets in tests). With a
// window the probe runs on a worker goroutine and its results are applied on
// the main thread; headless it runs inline, so direct callers and tests see
// the result when it returns.
func (a *app) pollManualUpdateTargets(targets []*collection) {
	if len(targets) == 0 {
		return
	}
	batch := append([]*collection(nil), targets...)
	tasks := a.syncPollTasks(batch)
	run := func() {
		results := pollSyncTasks(tasks)
		apply := func() { a.applySyncPollResults(results) }
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		a.jobs.Go(run)
	} else {
		run()
	}
}
