package app

import (
	"api-doc-mygo/internal/channel"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"

	"github.com/egoist/mygo/ui"
)

// syncReport is one run's outcome, shown in the sync panel and kept in the
// status bar log. Counts are deliberately separate: "applied 0, skipped 12"
// tells the user the cursor moved but nothing needed writing.
type syncReport struct {
	At        time.Time
	Duration  time.Duration
	Pulled    int
	Applied   int
	Deleted   int
	Pushed    int
	Conflicts int
	// Kept counts items whose local file was newer than the server's: the pull
	// left the edit in place and saved the server version instead of overwriting.
	Kept int
	// ConflictsDetail describes the items behind Conflicts and Kept, for the
	// panel to show and act on. It belongs to one run, like the counts.
	ConflictsDetail []syncConflict
	Rejected        int
	Skipped         int
	Gap             bool
	Cursor          int64
	Errors          []string
	// pullFailed records whether a requested pull did not finish; it keeps the
	// "server has updates" indicator until a pull actually consumes the cursor.
	pullFailed bool
	// pullIncomplete marks a pull that stopped early (item write failure, a
	// network error, or the page limit). Pushing items without a known server
	// revision in the same run could overwrite server data.
	pullIncomplete bool
	// skipPush holds "kind:uid" keys with an unresolved conflict record on
	// disk. Those items wait for the user to pick a side and are not pushed.
	skipPush map[string]bool
}

func (r *syncReport) skipConflict(kind, uid string) bool {
	return r != nil && r.skipPush != nil && r.skipPush[kind+":"+uid]
}

func (r *syncReport) skipVersionlessPull(b *syncBinding, uid string) bool {
	return r != nil && r.pullIncomplete && (b == nil || b.Revs[uid] <= 0)
}

func (r syncReport) hasErrors() bool { return len(r.Errors) > 0 }

// summary is the one-line status shown in the sync panel and the log.
func (r syncReport) summary() string {
	parts := []string{fmt.Sprintf(T("拉取 %d · 应用 %d"), r.Pulled, r.Applied)}
	if r.Deleted > 0 {
		parts = append(parts, fmt.Sprintf(T("删除 %d"), r.Deleted))
	}
	if r.Pushed > 0 {
		parts = append(parts, fmt.Sprintf(T("推送 %d"), r.Pushed))
	}
	if r.Conflicts > 0 {
		parts = append(parts, fmt.Sprintf(T("冲突 %d"), r.Conflicts))
	}
	if r.Kept > 0 {
		parts = append(parts, fmt.Sprintf(T("保留本地 %d"), r.Kept))
	}
	if r.Rejected > 0 {
		parts = append(parts, fmt.Sprintf(T("拒绝 %d"), r.Rejected))
	}
	if r.Skipped > 0 {
		parts = append(parts, fmt.Sprintf(T("跳过 %d"), r.Skipped))
	}
	if r.Gap {
		parts = append(parts, T("服务端历史缺口，已全量拉取"))
	}
	if r.hasErrors() {
		parts = append(parts, T("错误：")+strings.Join(r.Errors, T("；")))
	}
	return strings.Join(parts, " · ")
}

// syncLogLimit is how many run summaries the panel keeps in memory.
const syncLogLimit = 50

// recordSyncLog keeps the newest run first, so the panel lists recent activity
// without a scroll to the bottom of an append-only log.
func (a *app) recordSyncLog(line string) {
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	a.recordSyncLogLocked(line)
}

func (a *app) recordSyncLogLocked(line string) {
	a.syncLog = append([]string{time.Now().Format("15:04:05") + "  " + line}, a.syncLog...)
	if len(a.syncLog) > syncLogLimit {
		a.syncLog = a.syncLog[:syncLogLimit]
	}
}

// recordCollectionSyncLog is recordSyncLog scoped to one collection, so the
// sync sidebar can show each collection's own recent runs.
func (a *app) recordCollectionSyncLog(key, line string) {
	defer a.syncUIBumpAnywhere()
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	a.recordSyncLogLocked(line)
	if key == "" {
		return
	}
	if a.syncLogs == nil {
		a.syncLogs = map[string][]string{}
	}
	logs := append([]string{time.Now().Format("15:04:05") + "  " + line}, a.syncLogs[key]...)
	if len(logs) > syncLogLimit {
		logs = logs[:syncLogLimit]
	}
	a.syncLogs[key] = logs
}

// saveSyncReport stores one run's report and log line atomically; concurrent
// collection syncs each finish on their own goroutine.
func (a *app) saveSyncReport(key string, rep syncReport) {
	defer a.syncUIBumpAnywhere()
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	r := rep
	a.lastSyncReport = &r
	a.lastSyncReportKey = key
	a.syncLastCheck = rep.At
	if key == "" {
		return
	}
	if a.lastSyncReports == nil {
		a.lastSyncReports = map[string]syncReport{}
	}
	a.lastSyncReports[key] = rep
}

// setCollectionSyncReport stores a collection's latest run report by root key.
func (a *app) setCollectionSyncReport(key string, rep syncReport) {
	defer a.syncUIBumpAnywhere()
	if key == "" {
		return
	}
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	if a.lastSyncReports == nil {
		a.lastSyncReports = map[string]syncReport{}
	}
	a.lastSyncReports[key] = rep
}

// collectionSyncReport returns the last run report for a collection, if any.
// The legacy lastSyncReport pointer (mutated in place by older tests and
// conflict actions) wins only when it belongs to this exact collection.
func (a *app) collectionSyncReport(col *collection) (syncReport, bool) {
	if a == nil || col == nil {
		return syncReport{}, false
	}
	key := mockRootKey(col)
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	if a.lastSyncReport != nil && a.lastSyncReportKey == key {
		return *a.lastSyncReport, true
	}
	if a.lastSyncReports != nil {
		if rep, ok := a.lastSyncReports[key]; ok {
			return rep, true
		}
	}
	return syncReport{}, false
}

// collectionSyncLog returns the newest-first run log for one collection.
func (a *app) collectionSyncLog(col *collection) []string {
	if a == nil || col == nil {
		return nil
	}
	a.syncStateMu.Lock()
	defer a.syncStateMu.Unlock()
	if a.syncLogs == nil {
		return nil
	}
	return append([]string(nil), a.syncLogs[mockRootKey(col)]...)
}

// syncIsRunning reports whether a run is in flight for this collection.
// Runs are independent per collection (syncRunning keyed by root); syncBusy
// stays as the derived "anything running" flag with a fallback for older
// callers/tests that only set the flag.
func (a *app) syncIsRunning(col *collection) bool {
	if a == nil || col == nil {
		return false
	}
	if a.syncRunning != nil {
		if a.syncRunning[mockRootKey(col)] {
			return true
		}
	}
	return a.syncBusy && len(a.syncRunning) == 0
}

// syncRevSignal is the revision counter the sync sidebar and conflict surfaces
// rebuild from. Made on first use so an app built by a test needs no setup.
func (a *app) syncRevSignal() *ui.Signal[int] {
	if a.syncRev == nil {
		a.syncRev = ui.NewSignal(0)
	}
	return a.syncRev
}

// syncUIBump tells the sync surfaces that something they show has changed.
// Call it from UI handlers and from the main-thread callbacks of a run, never
// from the run's own goroutine: setting a signal off the window's thread is a
// race.
func (a *app) syncUIBump() {
	a.syncBumpMu.Lock()
	defer a.syncBumpMu.Unlock()
	rev := a.syncRevSignal()
	rev.Set(rev.Peek() + 1)
	// Record what the surfaces were just rebuilt from, so the per-frame bridge
	// does not see the same change and rebuild them a second time.
	a.syncFingerprint = a.syncStateFingerprint()
	// The rail's sync badge is the sum over the collections, so it moves with
	// the same state the sidebar reads.
	badge := a.syncBadgeSignal()
	badge.Set(a.syncPendingRemoteCount())
}

// syncUIBumpAnywhere is syncUIBump for a caller that may be a background
// goroutine: a run records its report and log off the window's thread, so the
// bump is handed to the window when there is one. A headless run (tests) has no
// window and drives everything on one goroutine.
func (a *app) syncUIBumpAnywhere() {
	if a.win != nil {
		a.win.Update(a.syncUIBump)
		return
	}
	a.syncUIBump()
}

// setSyncRunning marks one collection as running or idle while keeping the
// global busy flag in step for callers that only ask "anything busy".
func (a *app) setSyncRunning(col *collection, running bool) {
	defer a.syncUIBumpAnywhere()
	if a == nil || col == nil {
		return
	}
	if a.syncRunning == nil {
		a.syncRunning = map[string]bool{}
	}
	if running {
		a.syncRunning[mockRootKey(col)] = true
	} else {
		delete(a.syncRunning, mockRootKey(col))
	}
	a.syncBusy = len(a.syncRunning) > 0
}

// syncClientFor builds a client from the root's binding. The token is decrypted
// from .sync.json; an unreadable one asks the user to rebind instead of
// silently pushing to the server without auth.
func (a *app) syncClientFor(col *collection) (*syncing.Client, error) {
	if col == nil || col.Dir == "" {
		return nil, errors.New(T("内置示例集合没有目录，无法同步"))
	}
	b := col.Binding
	if !b.IsBound() {
		return nil, errors.New(T("这个集合还没有绑定同步项目"))
	}
	token, err := syncing.OpenPAT(b.TokenEnc, "")
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New(T("绑定的访问令牌为空，请重新绑定"))
	}
	return syncing.NewClient(b.ServerURL, token, a.deviceID(), a.deviceName())
}

// deviceName is what the server records for this device; the hostname is the
// most useful thing a teammate can see.
func (a *app) deviceName() string {
	if a.prefs.SyncDeviceName != "" {
		return a.prefs.SyncDeviceName
	}
	if host, err := osHostname(); err == nil && host != "" {
		return host
	}
	return channel.InstanceID()
}

// runSync performs one pull and/or push. It is the single entry point used by
// the panel's buttons; failures are reported, not panics, so a broken server
// never takes the UI down.
func (a *app) runSync(col *collection, pull, push bool) syncReport {
	rep := syncReport{At: time.Now(), pullFailed: pull}
	start := time.Now()
	key := mockRootKey(col)
	defer func() {
		rep.Duration = time.Since(start)
		a.saveSyncReport(key, rep)
		a.recordCollectionSyncLog(key, "同步："+rep.summary())
	}()

	// One process per collection directory: a second sync on the same root
	// would overwrite .sync.json and the collection files in parallel.
	lock, locked, lerr := acquireSyncDirLock(col.Dir)
	if locked {
		msg := T("另一个进程正在同步这个集合，请等它完成后再试")
		rep.Errors = append(rep.Errors, msg)
		if a.win != nil {
			a.setStatus(T("同步失败：")+msg, true)
		}
		return rep
	}
	if lerr != nil {
		// An unwritable directory cannot hold a lock; keep going so the
		// per-item write failures are reported by the pull/push itself.
		rep.Errors = append(rep.Errors, lerr.Error())
	}
	if lock != nil {
		defer lock.release()
	}
	cl, err := a.syncClientFor(col)
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		if a.win != nil {
			a.setStatus(T("同步失败：")+err.Error(), true)
		}
		return rep
	}
	if col.Binding.IsReadOnly() && push {
		push = false
		rep.Errors = append(rep.Errors, T("只读模式只拉不推，已跳过推送"))
	}
	protoBroken := false
	if meta, err := cl.Meta(); err != nil {
		rep.Errors = append(rep.Errors, T("能力协商失败：")+err.Error())
	} else if err := syncing.CheckProtocol(meta); err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		protoBroken = true
	}
	// A protocol failure is fatal: pushing to a server we do not understand is
	// how data gets silently mangled. The flag is explicit because matching the
	// message text would break as soon as the message is translated.
	if protoBroken {
		return rep
	}
	b := col.Binding
	// A restored or re-imported item cancels its own deletion before anything
	// is sent: the user changed their mind, so the file must win.
	a.reconcilePendingDeletes(col)
	if push && !b.IsReadOnly() {
		a.recordMissingGlobalDeletes(col, &b)
	}
	if pull {
		if err := a.pullChanges(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "拉取失败："+err.Error())
			rep.pullIncomplete = true
		} else {
			rep.pullFailed = false
		}
	}
	if push {
		rep.skipPush = a.unresolvedConflictKeys(col)
		// Groups first: a request or document that names a group_uid is
		// rejected with parent_missing if the group is not on the server yet.
		if err := a.pushGroups(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, T("推送分组失败：")+err.Error())
		}
		// Upload local images first: the document payloads must reference
		// /doc-assets/<hash>, not a path that only exists on this machine.
		a.syncDocAssetsForPush(context.Background(), cl, col, &rep)
		if err := a.pushLocal(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "推送失败："+err.Error())
		}
		if err := a.pushExamples(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, T("推送响应示例失败：")+err.Error())
		}
		if err := a.pushVariables(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "推送变量失败："+err.Error())
		}
		if err := a.pushDocs(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "推送文档失败："+err.Error())
		}
		// Deletions go last, and in their own batch: a project that allows
		// edits but not deletes must not fail every other push.
		if err := a.pushDeletes(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "推送删除失败："+err.Error())
		}
	}
	b.LastSync = time.Now()
	rep.Cursor = b.Cursor
	// Persist the cursor and push hashes even when an item failed: the next run
	// resumes from what was actually applied instead of replaying everything.
	if err := a.setSyncBinding(col, b); err != nil {
		rep.Errors = append(rep.Errors, "保存绑定失败："+err.Error())
	}
	// Auto-prune resolved conflict copies older than this collection's
	// retention (default 30 days, on by default). The sync lock is still held.
	if conflictAutoCleanEnabled(b) && col.Dir != "" {
		cutoff := time.Now().AddDate(0, 0, -conflictRetentionDays(b))
		_, _ = a.cleanupResolvedConflictCopiesBefore(col, cutoff)
	}
	if rep.hasErrors() {
		a.setStatus(T("同步完成但有问题：")+rep.summary(), true)
	} else {
		a.setStatus(T("同步完成：")+rep.summary(), false)
	}
	return rep
}

// syncVarHash is the dirty check for environment and variable pushes.
func syncVarHash(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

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
	a.syncNextPoll[mockRootKey(col)] = time.Now().Add(a.syncPollPeriodFor(col))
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

// autoSyncTick is the timer loop. Only manual sync exists: it polls due
// collections' server cursors and raises the "server has updates" indicator;
// pulling and pushing remain explicit clicks.
func (a *app) autoSyncTick() {
	if a.win == nil {
		return
	}
	targets := a.manualSyncTargets()
	if len(targets) == 0 {
		return
	}
	due := a.syncPollDue(targets, time.Now())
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
	changed := state.Cursor > col.Binding.Cursor || state.GlobalCursor > col.Binding.GlobalCursor
	if !changed {
		return false, 0, nil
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
		n = int(state.Cursor - col.Binding.Cursor)
		if n <= 0 {
			n = int(state.GlobalCursor - col.Binding.GlobalCursor)
		}
		if n <= 0 {
			n = 1
		}
	}
	if n > 999 {
		n = 999
	}
	return true, n, nil
}

// pollManualUpdates performs the timer's state-only check for every manual
// root. It never pulls, pushes or writes request files.
func (a *app) pollManualUpdates() {
	a.pollManualUpdateTargets(a.manualSyncTargets())
}

// pollManualUpdateTargets is the state-only probe for an explicit set of
// collections (the due ones from the timer, or all targets in tests).
func (a *app) pollManualUpdateTargets(targets []*collection) {
	if len(targets) == 0 {
		return
	}
	type polled struct {
		key            string
		cursor, global int64
		changed        bool
		count          int
	}
	run := func() {
		results := make([]polled, 0, len(targets))
		for _, col := range targets {
			cur, glob := col.Binding.Cursor, col.Binding.GlobalCursor
			changed, count, err := a.checkSyncState(col)
			if err != nil {
				continue
			}
			results = append(results, polled{key: mockRootKey(col), cursor: cur, global: glob, changed: changed, count: count})
		}
		apply := func() {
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

// pushOnly checks the server cursor first: if the server has newer changes it
// asks for confirmation and suggests pulling first; the user can still push,
// protected by the per-item base_rev conflict check.
func (a *app) pushOnly(col *collection) {
	if col == nil || !col.Binding.IsBound() {
		a.setStatus(T("请先绑定同步项目"), true)
		return
	}
	if a.syncIsRunning(col) {
		a.setStatus(T("这个集合已有同步在进行"), true)
		return
	}
	if col.Binding.IsReadOnly() {
		a.setStatus(T("只读模式只拉不推，已跳过推送"), true)
		return
	}
	check := func() {
		changed, count, err := a.checkSyncState(col)
		show := func() {
			if a.syncIsRunning(col) {
				return
			}
			if err == nil && changed {
				a.setSyncRemoteUpdateCount(col, true, count)
				a.confirmTitle = T("服务器有更新")
				a.confirmText = T("服务器上有新的改动，建议先拉取再推送。仍要仅推送吗？")
				a.confirmOK = T("继续推送")
				a.confirmRun = func() { a.startSync(col, false, true) }
				a.confirmOpen.Set(true)
				return
			}
			a.startSync(col, false, true)
		}
		if a.win != nil {
			a.win.Update(show)
		} else {
			show()
		}
	}
	if a.win != nil {
		a.jobs.Go(check)
	} else {
		check()
	}
}

// reloadCollectionQuiet refreshes the in-memory tree after a pull without the
// "已刷新集合" status line, which would overwrite the sync summary.
func (a *app) reloadCollectionQuiet(col *collection) {
	if col == nil || col.Dir == "" {
		return
	}
	// 同 reloadCollection：重载必须反映磁盘真实状态，短路先失效；省下的是
	// 未变文件的 YAML 解析（per-file 缓存）。
	dropCollectionCache(col.Dir)
	nc, err := loadCollection(col.Dir)
	if err != nil {
		return
	}
	// 按 Dir 定位：pull 期间可能已有一次 MCP 重载把结构体换掉，
	// 此时用旧指针比较会找不到，拉取结果被静默丢弃。
	if i := a.collectionIndex(col); i >= 0 {
		nc.Binding = col.Binding
		nc.SortMode = col.SortMode
		// 就地更新活跃指针，并把新树写回调用方手里的 col：拉取循环在
		// applySyncGroup 之后仍用同一个 col 查找后续分组的 parent/group_uid，
		// 只换 a.collections[i] 会让调用方继续查旧树，嵌套分组和接口落根。
		live := a.collections[i]
		if live != nil {
			*live = *nc
		} else {
			a.collections[i] = nc
			live = nc
		}
		if col != live {
			*col = *live
		}
	}
}
