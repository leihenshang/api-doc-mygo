package app

import (
	"api-doc-mygo/internal/channel"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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
	Rejected  int
	Skipped   int
	Gap       bool
	Cursor    int64
	Errors    []string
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

// pullChanges applies changes since the stored cursor, falling back to a full
// snapshot when the server reports a gap (history trimmed) or when the local
// cursor is ahead of the server (project recreated).
func (a *app) pullChanges(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	state, err := cl.State(b.ProjectID)
	if err != nil {
		return err
	}
	if state.Cursor <= b.Cursor && state.GlobalCursor <= b.GlobalCursor {
		return nil
	}
	if b.Cursor > state.Cursor {
		// The server went back in time (project restored/rebuilt). A full pull
		// is the only way to converge.
		b.Cursor = 0
	}
	for page := 0; page < 200; page++ {
		ch, err := cl.Changes(b.ProjectID, b.Cursor, 200)
		if err != nil {
			return err
		}
		if ch.Gap || b.Cursor == 0 && ch.HasMore && len(ch.Items) == 0 {
			rep.Gap = true
			return a.pullSnapshot(col, cl, b, rep)
		}
		for _, it := range ch.Items {
			rep.Pulled++
			if err := a.applySyncItem(col, it, rep); err != nil {
				rep.Errors = append(rep.Errors, err.Error())
			}
		}
		if ch.Cursor > b.Cursor {
			b.Cursor = ch.Cursor
		}
		if !ch.HasMore {
			break
		}
	}
	a.reloadCollectionQuiet(col)
	// A pulled document may reference pictures this machine never saw; fetching
	// them here is what makes the document readable offline afterwards.
	a.syncDocAssetsForPull(context.Background(), cl, col, rep)
	return nil
}

// pullSnapshot walks the full snapshot and applies every item. Local entries
// the snapshot no longer lists are left alone: deleting them automatically is
// how a partial snapshot would wipe a user's work.
func (a *app) pullSnapshot(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	offset := 0
	for page := 0; page < 500; page++ {
		sn, err := cl.Snapshot(b.ProjectID, offset, 200)
		if err != nil {
			return err
		}
		for _, it := range sn.Items {
			rep.Pulled++
			if err := a.applySyncItem(col, it, rep); err != nil {
				rep.Errors = append(rep.Errors, err.Error())
			}
		}
		offset += len(sn.Items)
		if sn.Cursor > b.Cursor {
			b.Cursor = sn.Cursor
		}
		if !sn.HasMore || len(sn.Items) == 0 {
			break
		}
	}
	a.reloadCollectionQuiet(col)
	a.syncDocAssetsForPull(context.Background(), cl, col, rep)
	return nil
}

// syncOpID is the idempotency key of one op. The server keys sync_op by op_id
// alone, not by project, so a constant "<uid>:upsert" makes every later edit of
// the same item look like a retry and be skipped. Hashing the content version
// keeps retries idempotent while making a new edit a new op.
func syncOpID(kind, uid, version string) string {
	sum := sha256.Sum256([]byte(uid + "|" + version))
	return kind + ":" + hex.EncodeToString(sum[:10])
}

// pushGroups sends the folder tree before anything that points at it. Requests
// and documents carry group_uid; the server answers parent_missing when that
// UID has no group yet, so a collection with folders used to push nothing.
func (a *app) pushGroups(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil {
		return nil
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	opIDs := map[string]string{}
	var walk func(folders []*Folder, parent string)
	walk = func(folders []*Folder, parent string) {
		for _, f := range folders {
			if f == nil {
				continue
			}
			if f.UID == "" {
				// The reserved docs/assets directory has no folder.yml and no
				// entries to push; an empty synthetic folder is not an error.
				if len(f.Requests) > 0 {
					rep.Errors = append(rep.Errors, Tf("分组 %s 缺少 UID，已跳过（其下请求会因 parent_missing 被拒）", f.Name))
				}
				walk(f.Children, parent)
				continue
			}
			key := "group:" + f.UID
			hash := syncVarHash(f.UID, f.Name, f.Path, parent, strconv.Itoa(f.Seq))
			hashes[key] = hash
			if b.Pushed[key] != hash {
				p, _ := json.Marshal(syncing.Payload{Title: f.Name, PID: parent, Priority: f.Seq})
				id := syncOpID("group", f.UID, hash)
				opIDs[id] = f.UID
				ops = append(ops, syncing.Op{
					OpID: id, Op: "upsert", Type: "group", UID: f.UID,
					BaseRev: b.Revs[f.UID], Payload: p,
				})
			}
			walk(f.Children, f.UID)
		}
	}
	walk(col.Folders, "")
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	for _, res := range resp.Results {
		uid, ok := opIDs[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			b.Pushed["group:"+uid] = hashes["group:"+uid]
			if res.ItemRev > 0 {
				b.Revs[uid] = res.ItemRev
			}
		case "conflict":
			rep.Conflicts++
			rep.Errors = append(rep.Errors, T("分组冲突：")+uid+" "+(res.Reason))
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, T("分组被拒绝：")+uid+" "+(res.Reason))
		}
	}
	if resp.Cursor > b.Cursor && rep.Conflicts == 0 {
		b.Cursor = resp.Cursor
	}
	return nil
}

// pushLocal sends requests whose content changed since the last push. Deletes
// are not inferred: a request missing locally may simply never have been
// pulled on this machine, and a wrong tombstone destroys server data.
func (a *app) pushLocal(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	byUID := map[string]*Request{}
	opIDs := map[string]string{}
	for _, r := range allRequests(col) {
		if r.UID == "" {
			r.UID = newPackageUID("request")
			if err := saveRequest(col, r); err != nil {
				rep.Errors = append(rep.Errors, "写入 UID 失败："+err.Error())
				continue
			}
		}
		hash := syncRequestHash(r)
		hashes[r.UID] = hash
		byUID[r.UID] = r
		if b.Pushed[r.UID] == hash {
			continue
		}
		payload, err := syncPayloadFor(col, r)
		if err != nil {
			rep.Errors = append(rep.Errors, r.Name+"："+err.Error())
			continue
		}
		id := syncOpID("api", r.UID, hash)
		opIDs[id] = r.UID
		ops = append(ops, syncing.Op{
			OpID: id, Op: "upsert", Type: "api", UID: r.UID,
			BaseRev: b.Revs[r.UID], Payload: payload,
		})
	}
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	for _, res := range resp.Results {
		uid, ok := opIDs[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			b.Pushed[uid] = hashes[uid]
			if res.ItemRev > 0 {
				b.Revs[uid] = res.ItemRev
			}
		case "conflict":
			rep.Conflicts++
			// Keep the local edit before the next pull overwrites the file; the
			// copy is per source so two sources cannot clobber each other's.
			if r := byUID[uid]; r != nil {
				if path, cerr := saveConflictCopy(col, r, b.ID); cerr == nil {
					rep.Errors = append(rep.Errors, Tf("冲突：%s %s（本地副本 %s）", uid, res.Reason, path))
					continue
				}
			}
			rep.Errors = append(rep.Errors, T("冲突：")+uid+" "+(res.Reason))
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, "拒绝："+uid+" "+(res.Reason))
		}
	}
	// A conflict means the server version was not applied locally. Moving the
	// cursor past it would make the next pull skip that change and leave the
	// stale local file in place, so the conflict keeps the cursor where it was.
	if resp.Cursor > b.Cursor && rep.Conflicts == 0 {
		b.Cursor = resp.Cursor
	}
	return nil
}

// pushExamples uploads saved responses after their requests. The example UID
// is the server identity; the request's uid is the parent. Deletions are
// inferred from the pushed-hash keys, the same way the field dictionary works.
func (a *app) pushExamples(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	var ops []syncing.Op
	hashes := map[string]string{}
	opKeys := map[string]string{}
	present := map[string]bool{}
	for _, r := range allRequests(col) {
		if r == nil || r.UID == "" {
			continue
		}
		for _, ex := range loadResponseExamples(col, r) {
			if ex.UID == "" {
				continue
			}
			present[ex.UID] = true
			key := "example:" + ex.UID
			hash := syncVarHash(ex.UID, ex.Name, ex.Body, strconv.Itoa(ex.Status), ex.ContentType)
			hashes[key] = hash
			if b.Pushed[key] == hash {
				continue
			}
			p, err := json.Marshal(syncing.Payload{
				APIUID: r.UID, Name: ex.Name, Sample: ex.Body,
				Status: ex.Status, ContentType: ex.ContentType,
			})
			if err != nil {
				continue
			}
			id := syncOpID("example", ex.UID, hash)
			opKeys[id] = key
			ops = append(ops, syncing.Op{OpID: id, Op: "upsert", Type: "example", UID: ex.UID, Payload: p})
		}
	}
	for key := range b.Pushed {
		uid, ok := strings.CutPrefix(key, "example:")
		if !ok || uid == "" || present[uid] {
			continue
		}
		id := syncOpID("example-del", uid, "delete")
		opKeys[id] = key
		ops = append(ops, syncing.Op{OpID: id, Op: "delete", Type: "example", UID: uid})
		delete(b.Pushed, key)
	}
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	for _, res := range resp.Results {
		key, ok := opKeys[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			if hashes[key] != "" {
				b.Pushed[key] = hashes[key]
			}
		case "conflict":
			rep.Conflicts++
			rep.Errors = append(rep.Errors, T("响应示例冲突：")+key+" "+res.Reason)
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, "响应示例被拒绝："+key+" "+res.Reason)
		}
	}
	if resp.Cursor > b.Cursor && rep.Conflicts == 0 {
		b.Cursor = resp.Cursor
	}
	return nil
}

// pushVariables sends environments and their variables. Secret values are
// encrypted with the sync passphrase; without it they are skipped, never sent
// as plaintext. Variable pushes are not dirty-checked by hash: the count is
// small and the server's upsert is idempotent.
func (a *app) pushVariables(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if len(col.Envs) == 0 {
		return nil
	}
	var vault *syncing.Vault
	if a.syncPassphrase != "" {
		vault = syncing.NewVault(a.syncPassphrase)
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	opKeys := map[string]string{}
	skippedSecret := false
	for _, name := range col.EnvOrder {
		env := col.Envs[name]
		if env == nil {
			continue
		}
		if env.UID == "" {
			env.UID = newPackageUID("env")
			if err := saveEnvironment(col, env); err != nil {
				rep.Errors = append(rep.Errors, "写入环境 UID 失败："+err.Error())
				continue
			}
		}
		envKey := "env:" + env.UID
		envHash := syncVarHash(env.Name)
		hashes[envKey] = envHash
		if b.Pushed[envKey] != envHash {
			envPayload, _ := json.Marshal(syncing.Payload{Name: env.Name})
			id := syncOpID("env", env.UID, envHash)
			opKeys[id] = envKey
			ops = append(ops, syncing.Op{OpID: id, Op: "upsert", Type: "variable_env", UID: env.UID, Payload: envPayload})
		}
		for _, v := range env.Vars {
			if !v.Enabled || v.Name == "" {
				continue
			}
			value := v.Value
			if v.Secret {
				if vault == nil {
					skippedSecret = true
					continue
				}
				plain := env.Secrets[v.Name]
				sealed, err := vault.Encrypt(plain)
				if err != nil {
					rep.Errors = append(rep.Errors, "加密变量 "+v.Name+" 失败："+err.Error())
					continue
				}
				value = sealed
			}
			// The dirty check hashes the plaintext, never the ciphertext: the
			// ciphertext changes on every encryption because of its salt.
			varHash := syncVarHash(v.Name, env.Secrets[v.Name], strconv.FormatBool(v.Secret), strconv.FormatBool(v.Enabled))
			varKey := "var:" + env.UID + ":" + v.Name
			hashes[varKey] = varHash
			if b.Pushed[varKey] == varHash {
				continue
			}
			enabled := v.Enabled
			p, _ := json.Marshal(syncing.Payload{
				EnvUID: env.UID, Name: v.Name, Value: value, Secret: v.Secret,
				Enabled: &enabled, Scope: 2,
			})
			id := syncOpID("var", env.UID+":"+v.Name, varHash)
			opKeys[id] = varKey
			ops = append(ops, syncing.Op{OpID: id, Op: "upsert", Type: "variable", UID: env.UID + ":" + v.Name, Payload: p})
		}
	}
	if skippedSecret {
		rep.Errors = append(rep.Errors, T("未设置同步口令，secret 变量已跳过"))
	}
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	for _, res := range resp.Results {
		key, ok := opKeys[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			b.Pushed[key] = hashes[key]
		case "conflict":
			rep.Conflicts++
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, "变量被拒绝："+key+" "+res.Reason)
		}
	}
	return nil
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
	nc, err := loadCollection(col.Dir)
	if err != nil {
		return
	}
	for i, existing := range a.collections {
		if existing == col {
			nc.Binding = col.Binding
			a.collections[i] = nc
			return
		}
	}
}

// pushDocs sends markdown documents. DocSeq rides along because ordering is
// part of the document: a teammate who reorders a chapter expects the same
// order after pulling.
func (a *app) pushDocs(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	byUID := map[string]*mdDoc{}
	opIDs := map[string]string{}
	for _, d := range allDocs(col) {
		if d.ID == "" || strings.Contains(d.ID, "/") || strings.HasSuffix(d.ID, ".md") {
			// No frontmatter uid: the ID is a relative path. Sync addresses
			// documents by uid, and inventing one here would need a file rewrite
			// that the next save performs anyway.
			continue
		}
		folderUID := folderUIDForPath(col, d.Folder)
		hash := syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUID)
		key := "doc:" + d.ID
		hashes[key] = hash
		byUID[d.ID] = d
		if b.Pushed[key] == hash {
			continue
		}
		p, err := json.Marshal(syncing.Payload{
			Title: d.Name, Name: d.Name, Content: d.Content, DocSeq: d.Seq,
			GroupUID: folderUID,
		})
		if err != nil {
			continue
		}
		id := syncOpID("doc", d.ID, hash)
		opIDs[id] = d.ID
		ops = append(ops, syncing.Op{OpID: id, Op: "upsert", Type: "doc", UID: d.ID,
			BaseRev: b.Revs[d.ID], Payload: p})
	}
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	if b.Revs == nil {
		b.Revs = map[string]int64{}
	}
	for _, res := range resp.Results {
		uid, ok := opIDs[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			b.Pushed["doc:"+uid] = hashes["doc:"+uid]
			if res.ItemRev > 0 {
				b.Revs[uid] = res.ItemRev
			}
		case "conflict":
			rep.Conflicts++
			if d := byUID[uid]; d != nil {
				if path, cerr := saveDocConflictCopy(col, d, b.ID); cerr == nil {
					rep.Errors = append(rep.Errors, Tf("文档冲突：%s %s（本地副本 %s）", uid, res.Reason, path))
					continue
				}
			}
			rep.Errors = append(rep.Errors, T("文档冲突：")+uid+" "+(res.Reason))
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, "文档被拒绝："+uid+" "+(res.Reason))
		}
	}
	if resp.Cursor > b.Cursor && rep.Conflicts == 0 {
		b.Cursor = resp.Cursor
	}
	return nil
}

// pushFieldMappings sends the project dictionary. Rows are addressed by uid so
// a rename of the field path is an update, not a duplicate.
func (a *app) pushFieldMappings(col *collection, cl *syncing.Client, b *syncBinding, rep *syncReport) error {
	if col == nil || col.Dir == "" {
		return nil
	}
	items, err := loadFieldMappings(col.Dir)
	if err != nil {
		return err
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	var ops []syncing.Op
	hashes := map[string]string{}
	opKeys := map[string]string{}
	present := map[string]bool{}
	for _, fm := range items {
		present[fm.UID] = true
	}
	// A row removed locally must be removed on the server too, or the next
	// pull puts it straight back. Only rows this device pushed are deleted:
	// another device's dictionary is not ours to prune.
	for key := range b.Pushed {
		uid, ok := strings.CutPrefix(key, "fm:")
		if !ok || uid == "" || present[uid] {
			continue
		}
		id := syncOpID("fm-del", uid, "delete")
		opKeys[id] = key
		ops = append(ops, syncing.Op{OpID: id, Op: "delete", Type: "field_mapping", UID: uid})
		delete(b.Pushed, key)
	}
	for _, fm := range items {
		if fm.UID == "" {
			continue
		}
		hash := syncVarHash(fm.UID, fm.Field, fm.Type, fm.Description)
		key := "fm:" + fm.UID
		hashes[key] = hash
		if b.Pushed[key] == hash {
			continue
		}
		p, err := json.Marshal(syncing.Payload{Field: fm.Field, FieldType: fm.Type, Description: fm.Description})
		if err != nil {
			continue
		}
		id := syncOpID("fm", fm.UID, hash)
		opKeys[id] = key
		ops = append(ops, syncing.Op{OpID: id, Op: "upsert", Type: "field_mapping", UID: fm.UID, Payload: p})
	}
	if len(ops) == 0 {
		return nil
	}
	resp, err := cl.Push(&syncing.PushReq{ProjectID: b.ProjectID, Ops: ops})
	if err != nil {
		return err
	}
	for _, res := range resp.Results {
		key, ok := opKeys[res.OpID]
		if !ok {
			continue
		}
		switch res.Status {
		case "ok":
			rep.Pushed++
			if hashes[key] != "" {
				b.Pushed[key] = hashes[key]
			}
		case "conflict":
			rep.Conflicts++
		case "rejected":
			rep.Rejected++
			rep.Errors = append(rep.Errors, "字段字典被拒绝："+key+" "+res.Reason)
		}
	}
	if resp.Cursor > b.Cursor && rep.Conflicts == 0 {
		b.Cursor = resp.Cursor
	}
	return nil
}
