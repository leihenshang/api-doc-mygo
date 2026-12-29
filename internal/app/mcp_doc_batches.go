package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// docBatchesDirName holds import batch records inside a collection. A dot
// directory is skipped by the tree, sync and exports, like .history.
const docBatchesDirName = ".mcp-batches"

const docBatchKeep = 50

// docBatchItem records one change an import_docs call made, with enough of the
// previous state to undo it later.
type docBatchItem struct {
	Action      string `json:"action"` // created | updated | moved | deleted
	ID          string `json:"id,omitempty"`
	UID         string `json:"uid,omitempty"`
	Name        string `json:"name,omitempty"`
	Path        string `json:"path,omitempty"`
	OldPath     string `json:"oldPath,omitempty"`
	PrevContent string `json:"prevContent,omitempty"`
	PostVersion string `json:"postVersion,omitempty"`
	TrashEntry  string `json:"trashEntry,omitempty"`
}

type docBatchRecord struct {
	ID    string         `json:"id"`
	At    time.Time      `json:"at"`
	Items []docBatchItem `json:"items"`
}

type docBatchSummary struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Created int       `json:"created"`
	Updated int       `json:"updated"`
	Moved   int       `json:"moved"`
	Deleted int       `json:"deleted"`
}

func newDocBatchID() string {
	return "b-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func docBatchDir(c *collection) string {
	if c == nil {
		return ""
	}
	return filepath.Join(c.Dir, docBatchesDirName)
}

func docBatchIDValid(id string) bool {
	return id != "" && !strings.HasPrefix(id, ".") && !strings.ContainsAny(id, `/\`) && !strings.Contains(id, "..")
}

func saveDocBatchRecord(c *collection, rec docBatchRecord) error {
	if c == nil || c.Dir == "" || !docBatchIDValid(rec.ID) {
		return errors.New(T("集合没有目录，无法保存批次记录"))
	}
	dir := docBatchDir(c)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, rec.ID+".json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, rec.ID+".json")); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	pruneDocBatches(c, docBatchKeep)
	return nil
}

func loadDocBatchRecord(c *collection, id string) (*docBatchRecord, error) {
	if c == nil || c.Dir == "" {
		return nil, errNotFound(T("集合没有目录"))
	}
	if !docBatchIDValid(id) {
		return nil, errInvalidArg(T("批次编号无效：%s"), id)
	}
	p := filepath.Join(docBatchDir(c), id+".json")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, errNotFound(fmt.Sprintf(T("批次不存在：%s"), id))
	}
	var rec docBatchRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, errInvalidArg(T("批次记录损坏：%s"), id)
	}
	rec.ID = id
	if rec.At.IsZero() {
		if info, err := os.Stat(p); err == nil {
			rec.At = info.ModTime()
		}
	}
	return &rec, nil
}

func listDocBatches(c *collection) []docBatchSummary {
	out := make([]docBatchSummary, 0)
	if c == nil || c.Dir == "" {
		return out
	}
	entries, err := os.ReadDir(docBatchDir(c))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		rec, err := loadDocBatchRecord(c, id)
		if err != nil {
			continue
		}
		sum := docBatchSummary{ID: rec.ID, At: rec.At}
		for _, it := range rec.Items {
			switch it.Action {
			case "created":
				sum.Created++
			case "updated":
				sum.Updated++
			case "moved":
				sum.Moved++
			case "deleted":
				sum.Deleted++
			}
		}
		out = append(out, sum)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func pruneDocBatches(c *collection, keep int) {
	dir := docBatchDir(c)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= keep {
		return
	}
	type fileInfo struct {
		name string
		mod  time.Time
	}
	files := make([]fileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{name: e.Name(), mod: info.ModTime()})
	}
	if len(files) <= keep {
		return
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, f := range files[keep:] {
		_ = os.Remove(filepath.Join(dir, f.name))
	}
}

// restoreDocBatch undoes the supported parts of one import batch. It works in
// reverse order and refuses to overwrite a document that changed after the
// batch. With dryRun=true it only reports what would happen.
func (a *app) restoreDocBatch(c *collection, batchID string, dryRun bool) (map[string]any, bool, error) {
	rec, err := loadDocBatchRecord(c, batchID)
	if err != nil {
		return nil, false, err
	}
	results := make([]map[string]any, 0, len(rec.Items))
	restored, skipped, failed := 0, 0, 0
	findDocItem := func(it docBatchItem) *mdDoc {
		if d := findDocByUID(c, it.ID); d != nil {
			return d
		}
		if it.UID != "" {
			if d := findDocByUID(c, it.UID); d != nil {
				return d
			}
		}
		if it.Path != "" {
			return findDocByPath(c, it.Path)
		}
		return nil
	}
	for i := len(rec.Items) - 1; i >= 0; i-- {
		it := rec.Items[i]
		res := map[string]any{"action": it.Action, "id": it.ID, "path": it.Path}
		skip := func(reason string) {
			res["result"] = "skipped"
			res["reason"] = reason
			skipped++
			results = append(results, res)
		}
		fail := func(err error) {
			res["result"] = "failed"
			res["reason"] = err.Error()
			failed++
			results = append(results, res)
		}
		planned := func() {
			res["result"] = "planned"
			restored++
			results = append(results, res)
		}
		switch it.Action {
		case "created":
			d := findDocItem(it)
			if d == nil {
				skip(T("文档已不存在"))
				continue
			}
			if docVersion(d.Content) != it.PostVersion {
				skip(T("内容已变化"))
				continue
			}
			if dryRun {
				planned()
				continue
			}
			if err := a.recordPendingDelete(c, "doc", d.ID, d.Name); err != nil {
				fail(err)
				continue
			}
			if _, err := moveToTrash(c, d.Path); err != nil {
				_ = a.dropPendingDelete(c, d.ID)
				fail(err)
				continue
			}
			res["result"] = "deleted"
			restored++
			results = append(results, res)
		case "updated":
			d := findDocItem(it)
			if d == nil {
				skip(T("文档已不存在"))
				continue
			}
			if docVersion(d.Content) != it.PostVersion {
				skip(T("内容已变化"))
				continue
			}
			if dryRun {
				planned()
				continue
			}
			prev := d.Content
			d.Content = it.PrevContent
			setEditHistorySource("恢复")
			err := saveDoc(c, d)
			setEditHistorySource("")
			if err != nil {
				d.Content = prev
				fail(err)
				continue
			}
			res["result"] = "restored"
			restored++
			results = append(results, res)
		case "moved":
			d := findDocItem(it)
			if d == nil {
				skip(T("文档已不存在"))
				continue
			}
			if it.Path != "" && d.Path != it.Path {
				skip(T("文档位置已变化"))
				continue
			}
			if it.PostVersion != "" && docVersion(d.Content) != it.PostVersion {
				skip(T("内容已变化"))
				continue
			}
			oldFolder := ""
			if it.OldPath != "" {
				if dir := path.Dir(filepath.ToSlash(it.OldPath)); dir != "." {
					oldFolder = dir
				}
			}
			if dryRun {
				planned()
				continue
			}
			if _, err := a.moveDocWithLinkFix(c, d, oldFolder, true); err != nil {
				fail(err)
				continue
			}
			res["result"] = "movedBack"
			restored++
			results = append(results, res)
		case "deleted":
			if it.TrashEntry == "" || !mcpTrashEntrySafe(it.TrashEntry) {
				skip(T("回收站条目已不存在"))
				continue
			}
			found := false
			for _, rel := range trashEntries(c) {
				if rel == it.TrashEntry {
					found = true
					break
				}
			}
			if !found {
				skip(T("回收站条目已不存在"))
				continue
			}
			if dryRun {
				planned()
				continue
			}
			if err := restoreTrashEntry(c, it.TrashEntry); err != nil {
				fail(err)
				continue
			}
			uid := it.UID
			if uid == "" {
				uid = it.ID
			}
			_ = a.dropPendingDelete(c, uid)
			res["result"] = "restored"
			restored++
			results = append(results, res)
		}
	}
	changed := !dryRun && restored > 0
	return map[string]any{
		"dryRun": dryRun, "restored": restored, "skipped": skipped, "failed": failed, "items": results,
	}, changed, nil
}
