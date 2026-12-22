package app

// 冲突副本手动清理（R7）：用户确认已处理完的冲突，其 .conflict.json 与
// 副本文件可以手动清掉，避免 .conflicts 越积越多。未处理的冲突、尚未合并的
// 服务端版本以及 baseline.json 始终保留；集合里的真实文件绝不在清理范围内
// （拉取冲突记录的 LocalFile 指向的就是集合里的文件本身）。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cleanableConflictCount is the number of resolved conflict records on disk.
// Used to decide whether the cleanup button is worth showing.
func (a *app) cleanableConflictCount(col *collection) int {
	if col == nil || col.Dir == "" {
		return 0
	}
	root := filepath.Join(col.Dir, ".conflicts")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	total := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		resolved, err := loadResolvedConflicts(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		total += len(resolved)
	}
	return total
}

// conflictCopyPathInDir resolves a record's stored collection-relative path and
// accepts it only when it is a file inside this source's .conflicts directory.
// The live collection file (a pull conflict's LocalFile) and metadata files are
// never eligible for deletion.
func conflictCopyPathInDir(col *collection, dir, rel string) (string, bool) {
	if col == nil || rel == "" {
		return "", false
	}
	clean := filepath.Clean(filepath.Join(col.Dir, filepath.FromSlash(rel)))
	base := filepath.Clean(dir)
	inside, err := filepath.Rel(base, clean)
	if err != nil || inside == "." || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", false
	}
	switch filepath.Base(clean) {
	case resolvedFileName, "baseline.json":
		return "", false
	}
	return clean, true
}

// conflictUnresolvedRefs collects the copy paths still referenced by records
// that are not resolved; cleanup never removes those even if a resolved record
// happens to point at the same file.
func conflictUnresolvedRefs(col *collection, dir string, resolved map[string]resolvedConflict) map[string]bool {
	out := map[string]bool{}
	files, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, f := range files {
		name := f.Name()
		if f.IsDir() || !strings.HasSuffix(name, conflictRecordSuffix) {
			continue
		}
		id := strings.TrimSuffix(name, conflictRecordSuffix)
		if _, done := resolved[id]; done {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var rec conflictRecord
		if json.Unmarshal(data, &rec) != nil {
			continue
		}
		for _, rel := range []string{rec.LocalFile, rec.ServerFile} {
			if full, ok := conflictCopyPathInDir(col, dir, rel); ok {
				out[full] = true
			}
		}
	}
	return out
}

// cleanupResolvedConflictCopies deletes records and copy files that belong to
// conflicts already marked resolved, prunes .resolved.json and removes empty
// conflict directories. It also removes unreferenced copy files left behind by
// earlier flows (for example the pre-overwrite local backup), but never touches
// unresolved records, their copies, baseline.json or live collection files.
func (a *app) cleanupResolvedConflictCopies(col *collection) (int, error) {
	if col == nil || col.Dir == "" {
		return 0, nil
	}
	if release, ok := a.lockForAction(col); !ok {
		return 0, errors.New(T("另一个进程正在同步这个集合，请等它完成后再试"))
	} else {
		defer release()
	}
	return a.cleanupResolvedConflictCopiesBefore(col, time.Time{})
}

// conflictRetentionDays resolves the saved retention preference (default 30,
// capped at ten years).
func conflictRetentionDays(b syncBinding) int {
	d := b.ConflictRetentionDays
	if d <= 0 {
		return 30
	}
	if d > 3650 {
		return 3650
	}
	return d
}

// conflictAutoCleanEnabled reports whether resolved conflict copies are pruned
// automatically (default on).
func conflictAutoCleanEnabled(b syncBinding) bool {
	return !b.DisableConflictAutoClean
}

// cleanupResolvedConflictCopiesBefore is the shared cleanup: zero cutoff means
// delete every resolved record/copy; a non-zero cutoff keeps resolved records
// (and unreferenced copies whose mtime is newer) newer than the cutoff.
func (a *app) cleanupResolvedConflictCopiesBefore(col *collection, cutoff time.Time) (int, error) {
	if col == nil || col.Dir == "" {
		return 0, nil
	}
	root := filepath.Join(col.Dir, ".conflicts")
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		resolved, err := loadResolvedConflicts(dir)
		if err != nil {
			return removed, err
		}
		keep := map[string]resolvedConflict{}
		protected := conflictUnresolvedRefs(col, dir, resolved)
		for id, rc := range resolved {
			if !cutoff.IsZero() && !rc.At.Before(cutoff) {
				keep[id] = rc
				continue
			}
			recPath := filepath.Join(dir, id+conflictRecordSuffix)
			var refs []string
			if raw, rerr := os.ReadFile(recPath); rerr == nil {
				var rec conflictRecord
				if json.Unmarshal(raw, &rec) == nil {
					refs = append(refs, rec.LocalFile, rec.ServerFile)
				}
			}
			if rerr := os.Remove(recPath); rerr != nil && !os.IsNotExist(rerr) {
				keep[id] = rc
				continue
			} else if rerr == nil {
				removed++
			}
			failedCopy := false
			for _, rel := range refs {
				full, ok := conflictCopyPathInDir(col, dir, rel)
				if !ok || protected[full] {
					continue
				}
				if rerr := os.Remove(full); rerr == nil {
					removed++
				} else if !os.IsNotExist(rerr) {
					// Keep the record unresolved so the next cleanup retries.
					protected[full] = true
					failedCopy = true
				}
			}
			if failedCopy {
				keep[id] = rc
			}
		}
		if len(resolved) > 0 {
			switch len(keep) {
			case 0:
				if err := os.Remove(filepath.Join(dir, resolvedFileName)); err != nil && !os.IsNotExist(err) {
					return removed, err
				}
			default:
				if err := saveResolvedConflicts(dir, keep); err != nil {
					return removed, err
				}
			}
		}
		// Remove copy files no unresolved/kept record points at any more. The
		// metadata files and baseline snapshot always stay.
		files, rerr := os.ReadDir(dir)
		if rerr != nil {
			return removed, rerr
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			name := f.Name()
			if name == "baseline.json" || name == resolvedFileName || strings.HasSuffix(name, conflictRecordSuffix) {
				continue
			}
			if !cutoff.IsZero() {
				if info, ierr := f.Info(); ierr != nil || !info.ModTime().Before(cutoff) {
					continue
				}
			}
			full := filepath.Clean(filepath.Join(dir, name))
			if protected[full] {
				continue
			}
			if rerr := os.Remove(full); rerr == nil {
				removed++
			} else if !os.IsNotExist(rerr) {
				return removed, rerr
			}
		}
		if rest, rerr := os.ReadDir(dir); rerr == nil && len(rest) == 0 {
			_ = os.Remove(dir)
		}
	}
	if rest, rerr := os.ReadDir(root); rerr == nil && len(rest) == 0 {
		_ = os.Remove(root)
	}
	return removed, nil
}

// syncConflictCleanupButton draws the manual cleanup action next to the
// conflict section header. It only appears when at least one handled record is
// waiting to be pruned.
func (a *app) syncConflictCleanupButton(col *collection, scope string, t *ui.Theme) {
	if a.cleanableConflictCount(col) <= 0 {
		return
	}
	label := Tf("清理已处理副本 %s", col.Name)
	if scope == "panel" {
		label = T("清理已处理副本")
	}
	b := ui.Button(T("清理已处理")).Label(label).Style(s.Height(22), s.Padding(0, 6), s.NoShrink(true)).
		Tooltip(T("删除已标为已处理的副本文件，未处理的冲突保留"))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
	b.OnClick(func() {
		removed, err := a.cleanupResolvedConflictCopies(col)
		if err != nil {
			a.setStatus(T("清理冲突副本失败：")+err.Error(), true)
			return
		}
		a.setStatus(Tf("已清理 %d 个已处理冲突副本", removed), false)

	})
}
