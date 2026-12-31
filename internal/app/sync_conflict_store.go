package app

// 冲突副本落盘：每个冲突写一份 <编号>.conflict.json（两版文本、副本位置和
// 服务端结构化内容），处理完写进同目录的 .resolved.json。这样跨轮、跨重启
// 都能看到未解决项，也不依赖内存里只留一轮的冲突清单。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"api-doc-mygo/internal/syncing"
)

const (
	conflictRecordSuffix = ".conflict.json"
	resolvedFileName     = ".resolved.json"
)

// conflictRecord is one persisted conflict. The two versions are kept as text
// for the diff; the payload keeps the server's structured version so "use the
// server" can write it back without another request.
type conflictRecord struct {
	ID            string          `json:"id"`
	Kind          string          `json:"kind"`
	UID           string          `json:"uid"`
	Name          string          `json:"name"`
	Reason        string          `json:"reason,omitempty"`
	FromPull      bool            `json:"fromPull,omitempty"`
	Delete        bool            `json:"delete,omitempty"`
	ServerDeleted bool            `json:"serverDeleted,omitempty"`
	SourceID      string          `json:"sourceId,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
	Local         string          `json:"local,omitempty"`
	Server        string          `json:"server,omitempty"`
	LocalFile     string          `json:"localFile,omitempty"`
	ServerFile    string          `json:"serverFile,omitempty"`
	Payload       syncing.Payload `json:"payload,omitempty"`
	ServerRev     int64           `json:"serverRev,omitempty"`

	// dir is the record's own directory, so resolving knows where to write
	// .resolved.json without guessing the source's short id again.
	dir string
}

// resolvedConflict is one processed entry in .resolved.json. The copy files
// stay on disk for rollback; only the list hides them.
type resolvedConflict struct {
	Action string    `json:"action"`
	At     time.Time `json:"at"`
	UID    string    `json:"uid,omitempty"`
}

func (r conflictRecord) toSyncConflict() syncConflict {
	return syncConflict{
		Kind:          r.Kind,
		UID:           r.UID,
		Name:          r.Name,
		Reason:        r.Reason,
		Copy:          r.LocalFile,
		Local:         r.Local,
		Server:        r.Server,
		Payload:       r.Payload,
		FromPull:      r.FromPull,
		Delete:        r.Delete,
		ServerDeleted: r.ServerDeleted,
		RecordID:      r.ID,
		ServerRev:     r.ServerRev,
	}
}

var conflictRecordSeq atomic.Uint64

// conflictRecordID makes a file-safe id that differs per conflict event: the
// same item may conflict again within the same second (for example right after
// the user resolved an earlier one) and must not look already resolved.
func conflictRecordID(cf syncConflict) string {
	sum := sha256.Sum256([]byte(cf.UID))
	now := time.Now()
	if cf.RecordID != "" {
		return cf.RecordID
	}
	seq := conflictRecordSeq.Add(1)
	return fmt.Sprintf("%s-%s-%s-%d", cf.Kind, hex.EncodeToString(sum[:4]), now.Format("20060102-150405.000"), seq)
}

// conflictSourceDir is the source's conflict directory; an empty source id
// falls back to "local", the same convention conflictDir uses.
func conflictSourceDir(col *collection, sourceID string) string {
	short := shortSourceID(sourceID)
	if short == "" {
		short = "local"
	}
	return filepath.Join(col.Dir, ".conflicts", short)
}

func saveConflictRecord(col *collection, rec conflictRecord) (string, error) {
	if col == nil || col.Dir == "" || rec.ID == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	dir := conflictSourceDir(col, rec.SourceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, rec.ID+conflictRecordSuffix)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(col.Dir, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel), nil
}

func loadResolvedConflicts(dir string) (map[string]resolvedConflict, error) {
	path := filepath.Join(dir, resolvedFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]resolvedConflict{}, nil
		}
		return nil, err
	}
	out := map[string]resolvedConflict{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func saveResolvedConflicts(dir string, resolved map[string]resolvedConflict) error {
	data, err := json.MarshalIndent(resolved, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, resolvedFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// markConflictResolved records a processed conflict in its directory's
// .resolved.json. A failure is reported to the caller but never undoes the
// write-back that already succeeded.
func markConflictResolved(dir, id, action, uid string) error {
	if dir == "" || id == "" {
		return nil
	}
	resolved, err := loadResolvedConflicts(dir)
	if err != nil {
		// A broken file must not block resolving: start a fresh map, the old
		// entries only affect what the list hides.
		resolved = map[string]resolvedConflict{}
	}
	resolved[id] = resolvedConflict{Action: action, At: time.Now(), UID: uid}
	return saveResolvedConflicts(dir, resolved)
}

// conflictRecordDir resolves a persisted record's directory, falling back to
// the binding's source directory when the record was read without its dir.
func conflictRecordDir(col *collection, rec conflictRecord) string {
	if rec.dir != "" {
		return rec.dir
	}
	source := rec.SourceID
	if source == "" && col != nil {
		source = bindingSourceID(&col.Binding)
	}
	if col == nil || col.Dir == "" {
		return ""
	}
	return conflictSourceDir(col, source)
}

// markConflictResolvedByRecord is markConflictResolved for an in-memory
// conflict that was persisted.
func (a *app) markConflictResolvedByRecord(col *collection, cf syncConflict, action string) {
	if col == nil || col.Dir == "" || cf.RecordID == "" {
		return
	}
	dir := conflictSourceDir(col, bindingSourceID(&col.Binding))
	if cf.SourceID != "" {
		dir = conflictSourceDir(col, cf.SourceID)
	}
	if err := markConflictResolved(dir, cf.RecordID, action, cf.UID); err != nil {
		a.setStatus(T("冲突副本状态未能保存：")+err.Error(), true)
	}
}

// unresolvedConflictKeys loads the "kind:uid" keys of API and document items
// that still have an unresolved conflict record on disk. Sync skips pushing
// them until the user picks a side.
func (a *app) unresolvedConflictKeys(col *collection) map[string]bool {
	out := map[string]bool{}
	recs, err := loadConflictRecords(col)
	if err != nil {
		return out
	}
	for _, rec := range recs {
		out[rec.Kind+":"+rec.UID] = true
	}
	return out
}

// loadConflictRecords reads every unresolved conflict record under
// .conflicts/*/. A missing directory is an empty list; a corrupt record or
// resolved file is an error so the sidebar can say "读取失败" instead of
// pretending there are none.
func loadConflictRecords(col *collection) ([]conflictRecord, error) {
	if col == nil || col.Dir == "" {
		return nil, nil
	}
	root := filepath.Join(col.Dir, ".conflicts")
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []conflictRecord
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		resolved, err := loadResolvedConflicts(dir)
		if err != nil {
			return nil, err
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			name := f.Name()
			if f.IsDir() || !strings.HasSuffix(name, conflictRecordSuffix) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			var rec conflictRecord
			if err := json.Unmarshal(data, &rec); err != nil {
				return nil, err
			}
			if rec.ID == "" {
				rec.ID = strings.TrimSuffix(name, conflictRecordSuffix)
			}
			if _, done := resolved[rec.ID]; done {
				continue
			}
			rec.dir = dir
			out = append(out, rec)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// persistConflictRecord writes the copies (for api/doc) and the conflict
// record. All types persist a record so the row survives a restart; only
// api/doc carry diffable text and writable payloads. Existing copy files stay
// where they are; the record only points at them. A repeated conflict for the
// same kind/uid/delete replaces the unresolved record in place: the server may
// have moved to a newer revision since the last run, and keeping the old
// record made "save merged result" push against a stale base_rev and fail.
func (a *app) persistConflictRecord(col *collection, cf *syncConflict, sourceID string) {
	if col == nil || col.Dir == "" || cf == nil || cf.UID == "" {
		return
	}
	var replaced conflictRecord
	if recs, err := loadConflictRecords(col); err == nil {
		for _, r := range recs {
			if r.Kind == cf.Kind && r.UID == cf.UID && r.Delete == cf.Delete && r.ServerDeleted == cf.ServerDeleted {
				replaced = r
				break
			}
		}
	}
	if replaced.ID != "" {
		// The new event replaces the old row in the same order/generation. A
		// record with a fresh revision, payload or server copy supersedes it;
		// otherwise keep the existing one untouched.
		if replaced.ServerRev == cf.ServerRev && replaced.Server == cf.Server &&
			replaced.Local == cf.Local && payloadText(replaced.Payload) == payloadText(cf.Payload) {
			cf.RecordID = replaced.ID
			cf.SourceID = replaced.SourceID
			return
		}
		if dir := conflictRecordDir(col, replaced); dir != "" {
			_ = markConflictResolved(dir, replaced.ID, "superseded", replaced.UID)
		}
	}
	localFile, serverFile := "", ""
	if !cf.Delete && (cf.Kind == syncing.TypeAPI || cf.Kind == syncing.TypeDoc) {
		if cf.FromPull {
			// The local version is the collection file itself; the server copy was
			// saved before the pull left the local edit in place.
			localFile = collectionConflictPath(col, cf.Kind, cf.UID)
			serverFile = cf.Copy
		} else {
			// The local copy was saved when the push was refused; save the server
			// version beside it so both sides survive a restart.
			localFile = cf.Copy
			switch cf.Kind {
			case syncing.TypeAPI:
				if r := findRequestByUID(col, cf.UID); r != nil {
					if p, err := saveServerAPIConflict(col, r, cf.Payload, sourceID); err == nil {
						serverFile = p
					}
				}
			case syncing.TypeDoc:
				if d := findDocByUID(col, cf.UID); d != nil {
					if p, err := saveServerDocConflict(col, d, cf.Payload, sourceID); err == nil {
						serverFile = p
					}
				}
			}
		}
	}
	rec := conflictRecord{
		ID:            conflictRecordID(*cf),
		Kind:          cf.Kind,
		UID:           cf.UID,
		Name:          cf.Name,
		Reason:        cf.Reason,
		FromPull:      cf.FromPull,
		Delete:        cf.Delete,
		ServerDeleted: cf.ServerDeleted,
		SourceID:      sourceID,
		CreatedAt:     time.Now(),
		Local:         cf.Local,
		Server:        cf.Server,
		LocalFile:     localFile,
		ServerFile:    serverFile,
		Payload:       cf.Payload,
		ServerRev:     cf.ServerRev,
	}
	if _, err := saveConflictRecord(col, rec); err != nil {
		return
	}
	cf.RecordID = rec.ID
	cf.SourceID = sourceID
}

// collectionConflictPath is the collection-relative path of the item's own
// file, used as the local side of a pull conflict.
func collectionConflictPath(col *collection, kind, uid string) string {
	switch kind {
	case syncing.TypeAPI:
		if r := findRequestByUID(col, uid); r != nil {
			return r.ID
		}
	case syncing.TypeDoc:
		if d := findDocByUID(col, uid); d != nil {
			return d.Path
		}
	}
	return ""
}

// backupLocalBeforeOverwrite saves the current local file into .conflicts so
// "use the server" never destroys an unpushed edit without a copy. A missing
// file has nothing to back up and is not an error.
func (a *app) backupLocalBeforeOverwrite(col *collection, cf syncConflict, sourceID string) error {
	switch cf.Kind {
	case syncing.TypeAPI:
		r := findRequestByUID(col, cf.UID)
		if r == nil {
			return nil
		}
		if _, err := os.Stat(filepath.Join(col.Dir, filepath.FromSlash(r.ID))); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		_, err := saveConflictCopy(col, r, sourceID)
		return err
	case syncing.TypeDoc:
		d := findDocByUID(col, cf.UID)
		if d == nil {
			return nil
		}
		if _, err := os.Stat(filepath.Join(col.Dir, filepath.FromSlash(d.Path))); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		_, err := saveDocConflictCopy(col, d, sourceID)
		return err
	}
	return nil
}
