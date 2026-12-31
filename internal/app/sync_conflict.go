// 冲突副本：推送时服务端说 base_rev 过期，说明同一份请求在别处被改过。
// 直接丢弃本地版本会悄悄吃掉用户的编辑，所以先把本地文件复制到
// `.conflicts/<源短ID>/` 再让后续拉取覆盖它。按源分目录是 W06 的要求：
// 两个源同时冲突时，副本不能互相覆盖，也不能混在一起分不清来自哪。
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/syncing"
)

// syncConflict is one item both sides changed, kept for the sync panel: enough
// to name it, show the two versions side by side, and act on it. It lives in
// the run's report, so a new run replaces it rather than growing a list nobody
// prunes.
type syncConflict struct {
	// Kind is the item type, as the wire protocol names it: api, doc, example,
	// variable, variable_env.
	Kind string
	UID  string
	Name string
	// Reason is what the server said, or the pull's own note.
	Reason string
	// Copy is where the copy on disk went, relative to the collection: the
	// local file for a push conflict, the server version for a kept pull.
	Copy string
	// Local and Server are the two versions as text, for the diff. They are
	// empty for the types this build cannot rewrite item by item.
	Local  string
	Server string
	// Payload is the server version, so "use the server" can write it without
	// another round trip.
	Payload syncing.Payload
	// FromPull tells which side won the write: a pull conflict kept the local
	// file, a push conflict had it refused.
	FromPull bool
	// Delete marks a conflict on a pending local deletion (the item file is
	// already gone; resolution is force-delete or revoke/restore).
	Delete bool
	// ServerDeleted marks a pull that found the item deleted on the server
	// while this device still has unpushed edits: resolution is "use mine"
	// (re-create on the server) or "use server" (accept the deletion locally).
	ServerDeleted bool
	// RecordID and SourceID identify the persisted conflict record, when the
	// conflict was written to .conflicts/<source>/.
	RecordID string
	SourceID string
	// ServerRev is the server's revision of this item when the conflict was
	// recorded. Saving a merge pushes with it as the base so the merged content
	// does not overwrite a newer edit made after the conflict.
	ServerRev int64
}

// diffLineCount caps the diff the panel draws: a long document would otherwise
// bury the actions under hundreds of rows.
const diffLineCount = 40

// recordConflict adds one item to the run's list. The report carries it, so a
// new run starts from an empty list instead of a growing one.
func recordConflict(rep *syncReport, cf syncConflict) {
	if rep == nil {
		return
	}
	rep.ConflictsDetail = append(rep.ConflictsDetail, cf)
}

// prettyJSON formats a payload so the diff compares field by field rather than
// one endless line. Unreadable JSON is shown as it came.
func prettyJSON(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(b)
}

// conflictName is what the panel lists: the request or document name, else the
// uid, never blank.
func conflictName(name, uid string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return uid
}

// payloadText formats a parsed payload for the diff, empty when it cannot be
// marshalled.
func payloadText(p syncing.Payload) string {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// conflictDir is where copies for one source live.
func conflictDir(col *collection, sourceID string) string {
	short := shortSourceID(sourceID)
	if short == "" {
		short = "local"
	}
	return filepath.Join(col.Dir, ".conflicts", short)
}

// saveConflictCopy keeps the local file of a request that the server refused.
// It copies the bytes on disk instead of re-serialising the model, so the copy
// is exactly what the user had — including fields this build does not parse.
func saveConflictCopy(col *collection, r *Request, sourceID string) (string, error) {
	if col == nil || r == nil || col.Dir == "" || r.ID == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	src := filepath.Join(col.Dir, filepath.FromSlash(r.ID))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	return saveConflictBytes(col, r.ID, data, sourceID)
}

// saveConflictBytes writes one copy and returns its path relative to the
// collection, which is what the sync report shows.
func saveConflictBytes(col *collection, relPath string, data []byte, sourceID string) (string, error) {
	if col == nil || col.Dir == "" || len(data) == 0 {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	dir := conflictDir(col, sourceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(filepath.FromSlash(relPath))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" {
		ext = ".yml"
	}
	name := fmt.Sprintf("%s.%s%s", stem, time.Now().Format("20060102-150405"), ext)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(col.Dir, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel), nil
}

// saveDocConflictCopy keeps the local markdown of a document the server refused.
func saveDocConflictCopy(col *collection, d *mdDoc, sourceID string) (string, error) {
	if col == nil || d == nil || col.Dir == "" || d.Path == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	src := filepath.Join(col.Dir, filepath.FromSlash(d.Path))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	return saveConflictBytes(col, d.Path, data, sourceID)
}

// saveServerAPIConflict keeps the server's version of a request beside the
// local file, as JSON: the user keeps the local edit, and this is what the
// server had, for a manual merge. The .server. stem tells it apart from a copy
// of the local file, which saveConflictCopy writes.
//
// A pull that would overwrite an unpushed local edit needs this: unlike a
// push conflict, nobody is told, so the server version must not be the only
// one left.
func saveServerAPIConflict(col *collection, r *Request, p syncing.Payload, sourceID string) (string, error) {
	if col == nil || r == nil || r.ID == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return "", err
	}
	stem := strings.TrimSuffix(r.ID, filepath.Ext(r.ID))
	return saveConflictBytes(col, stem+".server.json", data, sourceID)
}

// saveServerDocConflict keeps the server's markdown beside the local document.
func saveServerDocConflict(col *collection, d *mdDoc, p syncing.Payload, sourceID string) (string, error) {
	if col == nil || d == nil || d.Path == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	if strings.TrimSpace(p.Content) == "" {
		// Nothing to keep: the item changed only in its ordering.
		return "", errors.New(T("服务端版本为空，未保存"))
	}
	stem := strings.TrimSuffix(d.Path, filepath.Ext(d.Path))
	return saveConflictBytes(col, stem+".server.md", []byte(p.Content), sourceID)
}
