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
	a.syncLog = append([]string{time.Now().Format("15:04:05") + "  " + line}, a.syncLog...)
	if len(a.syncLog) > syncLogLimit {
		a.syncLog = a.syncLog[:syncLogLimit]
	}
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
// the panel's buttons and the auto mode; failures are reported, not panics, so
// a broken server never takes the UI down.
func (a *app) runSync(col *collection, pull, push bool) syncReport {
	rep := syncReport{At: time.Now()}
	start := time.Now()
	defer func() {
		rep.Duration = time.Since(start)
		a.lastSyncReport = &rep
		a.syncLastCheck = rep.At
		a.recordSyncLog("同步：" + rep.summary())
	}()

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
		rep.Errors = append(rep.Errors, T("镜像模式只拉不推，已跳过推送"))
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
	if pull {
		if err := a.pullChanges(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "拉取失败："+err.Error())
		}
	}
	if push {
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
		if err := a.pushFieldMappings(col, cl, &b, &rep); err != nil {
			rep.Errors = append(rep.Errors, "推送字段字典失败："+err.Error())
		}
	}
	b.LastSync = time.Now()
	rep.Cursor = b.Cursor
	// Persist the cursor and push hashes even when an item failed: the next run
	// resumes from what was actually applied instead of replaying everything.
	if err := a.setSyncBinding(col, b); err != nil {
		rep.Errors = append(rep.Errors, "保存绑定失败："+err.Error())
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

// autoSyncInterval is the default period between automatic runs. Five minutes
// is short enough to feel live and long enough not to hammer a small server.
const autoSyncInterval = 5 * time.Minute

// autoSyncTick starts a background run for auto/mirror roots. manual roots
// never auto-pull: that is the meaning of the mode. The timer is armed before
// the run so a slow server cannot make the UI schedule another run each frame.
func (a *app) autoSyncTick() {
	if a.win == nil {
		return // no timer loop without a window; headless tests call the gate
	}
	now := time.Now()
	col := a.currentCollection()
	// 底栏总览里关掉这个集合的同步后，自动调度停在这里；手动执行也被禁用，
	// 所以「关掉」是真的停，而不是只把界面变灰。
	if !a.syncRootEnabled(col) {
		return
	}
	if !autoSyncDue(col, a.syncBusy, a.nextAutoSync, now) {
		return
	}
	interval := a.syncInterval
	if interval <= 0 {
		interval = autoSyncInterval
	}
	a.nextAutoSync = now.Add(interval)
	a.startSync(col, true, col.Binding.Mode == syncModeAuto)
}

// autoSyncDue is the pure gate behind the tick: a bound, idle root in auto or
// mirror mode whose interval has elapsed.
func autoSyncDue(col *collection, busy bool, next, now time.Time) bool {
	if busy || col == nil || !col.Binding.IsBound() {
		return false
	}
	if !next.IsZero() && now.Before(next) {
		return false
	}
	return col.Binding.Mode == syncModeAuto || col.Binding.Mode == syncModeMirror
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
		a.collections[i] = nc
	}
}
