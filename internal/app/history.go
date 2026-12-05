package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const historyLimit = 300

type historyEntry struct {
	Status      int       `json:"status"`
	StatusText  string    `json:"statusText,omitempty"`
	DurationMs  int64     `json:"durationMs,omitempty"`
	Size        int       `json:"size,omitempty"`
	URL         string    `json:"url"`
	Method      string    `json:"method"`
	At          time.Time `json:"at"`
	Passed      int       `json:"passed,omitempty"`
	Failed      int       `json:"failed,omitempty"`
	Error       string    `json:"error,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Body        string    `json:"body,omitempty"`

	// Root/RootName isolate history per collection root; ReqID/ReqName make a
	// row jump back to the saved request. Old files lack them, and such rows
	// are shown under every root because their origin is unknown.
	Root     string `json:"root,omitempty"`
	RootName string `json:"rootName,omitempty"`
	ReqID    string `json:"reqId,omitempty"`
	ReqName  string `json:"reqName,omitempty"`

	// Snapshot of the response envelope, so the detail pane can show what was
	// received without replaying the request.
	Headers   []KV   `json:"headers,omitempty"`
	Proto     string `json:"proto,omitempty"`
	TLS       string `json:"tls,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Binary    bool   `json:"binary,omitempty"`

	// Assertions keeps the per-assertion list for new rows. Files written
	// before this field only carry the Passed/Failed tally, so the detail pane
	// falls back to the failures it can reconstruct (none) and shows the count.
	Assertions []AssertionOutcome `json:"assertions,omitempty"`
}

func historyFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "api-doc-mygo", "history.jsonl"), nil
}

func loadHistoryFile() []*result {
	path, err := historyFile()
	if err != nil {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []*result
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e historyEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		r := &result{
			Status: e.Status, StatusText: e.StatusText, Size: e.Size,
			URL: e.URL, Method: e.Method, At: e.At, Passed: e.Passed,
			Failed: e.Failed, ContentType: e.ContentType, Body: e.Body,
			Duration: time.Duration(e.DurationMs) * time.Millisecond,
			Root:     e.Root, RootName: e.RootName, ReqID: e.ReqID, ReqName: e.ReqName,
			Headers: e.Headers, Proto: e.Proto, TLS: e.TLS,
			Truncated: e.Truncated, Binary: e.Binary, Assertions: e.Assertions,
		}
		if e.Error != "" {
			r.Err = errors.New(e.Error)
		}
		out = append(out, r)
	}
	if len(out) > historyLimit {
		out = out[len(out)-historyLimit:]
	}
	return out
}

func saveHistoryFile(rows []*result) error {
	path, err := historyFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var b strings.Builder
	for _, r := range rows {
		if r == nil {
			continue
		}
		e := historyEntry{
			Status: r.Status, StatusText: r.StatusText, DurationMs: r.Duration.Milliseconds(),
			Size: r.Size, URL: r.URL, Method: r.Method, At: r.At, Passed: r.Passed,
			Failed: r.Failed, ContentType: r.ContentType, Body: r.Body,
			Root: r.Root, RootName: r.RootName, ReqID: r.ReqID, ReqName: r.ReqName,
			Headers: r.Headers, Proto: r.Proto, TLS: r.TLS,
			Truncated: r.Truncated, Binary: r.Binary, Assertions: r.Assertions,
		}
		if r.Err != nil {
			e.Error = r.Err.Error()
		}
		line, err := json.Marshal(e)
		if err != nil {
			continue
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *app) addHistory(r *result) {
	if r == nil {
		return
	}
	a.history = append(a.history, r)
	if len(a.history) > historyLimit {
		a.history = a.history[len(a.history)-historyLimit:]
	}
	if err := saveHistoryFile(a.history); err != nil {
		a.setStatus(T("保存历史失败：")+err.Error(), true)
	}
}

func (a *app) clearHistory() {
	a.history = nil
	path, err := historyFile()
	if err == nil {
		_ = os.Remove(path)
	}
	a.setStatus(T("已清空请求历史"), false)
}

// currentRoot is the directory of the collection the history pane is scoped
// to; the built-in demo collection has none, so its rows stay unscoped.
func (a *app) currentRoot() string {
	if col := a.currentCollection(); col != nil {
		return col.Dir
	}
	return ""
}

// collectionNameByDir maps a root directory back to its display name.
func (a *app) collectionNameByDir(dir string) string {
	if dir == "" {
		return ""
	}
	for _, col := range a.collections {
		if col.Dir == dir {
			return col.Name
		}
	}
	return ""
}

// historyInScope reports whether a row falls inside the chosen collection scope.
// An empty scope means "every collection". Rows written before roots were
// recorded (empty Root) stay visible in every scope: their origin cannot be
// proven, and hiding them would look like lost data.
func (a *app) historyInScope(h *result, scope string) bool {
	if h == nil || scope == "" {
		return true
	}
	if h.Root == "" {
		return true
	}
	return h.Root == scope
}

// historyMatches filters by the collection scope first, then by the text box.
// The text box also matches the root name, so "云端" finds rows from that
// collection even when the URL says nothing about it.
func (a *app) historyMatches(filter string) []*result {
	filter = strings.ToLower(strings.TrimSpace(filter))
	out := make([]*result, 0, len(a.history))
	for _, h := range a.history {
		if !a.historyInScope(h, a.historyRootFilter) {
			continue
		}
		if filter == "" {
			out = append(out, h)
			continue
		}
		hay := strings.ToLower(h.Method + " " + h.URL + " " + h.RootName + " " + h.ReqName)
		if strings.Contains(hay, filter) || fmt.Sprint(h.Status) == filter {
			out = append(out, h)
		}
	}
	return out
}

// historyScope is one entry of the collection filter: the value stored in
// historyRootFilter plus the label and row count shown in the dropdown.
type historyScope struct {
	Root  string // "" = every collection
	Name  string
	Count int
}

// historyScopes lists the collections that actually appear in history, busiest
// first, with "all collections" pinned to the front.
//
// It counts a.history instead of a.collections on purpose: history outlives the
// collection it came from, so a folder that was closed or deleted still needs a
// filter entry or its rows become unreachable.
func (a *app) historyScopes() []historyScope {
	out := []historyScope{{Root: "", Name: T("全部集合"), Count: len(a.history)}}
	idx := map[string]int{} // root -> position in out
	for _, h := range a.history {
		if h == nil || h.Root == "" {
			continue
		}
		if i, ok := idx[h.Root]; ok {
			out[i].Count++
			continue
		}
		name := h.RootName
		if name == "" {
			name = filepath.Base(h.Root)
		}
		idx[h.Root] = len(out)
		out = append(out, historyScope{Root: h.Root, Name: name, Count: 1})
	}
	sort.SliceStable(out[1:], func(x, y int) bool { return out[1+x].Count > out[1+y].Count })
	return out
}

// reopenHistory puts a history item's method and URL into a fresh scratch
// request, so the user can edit and resend without touching a saved request.
func (a *app) reopenHistory(h *result) {
	if h == nil {
		return
	}
	r := newRequest()
	r.Method, r.URL = h.Method, h.URL
	r.Root = h.Root
	r.Name = T("历史 ") + h.Method + " " + h.URL
	a.seq++
	a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.historyOpen = false
	a.setStatus(T("已从历史新建请求"), false)
}

// locateHistoryRequest jumps from a history row to the saved request that
// produced it: switch to its root, select it in the tree and open its tab.
// It reports false when the request was deleted or renamed away, so the
// caller can fall back to reopening a scratch copy.
func (a *app) locateHistoryRequest(h *result) bool {
	if h == nil || h.ReqID == "" {
		return false
	}
	target := -1
	for i, col := range a.collections {
		if h.Root != "" && col.Dir != h.Root {
			continue
		}
		if h.Root == "" && findRequest(col, h.ReqID) == nil {
			continue
		}
		if findRequest(col, h.ReqID) != nil {
			target = i
			break
		}
	}
	if target < 0 {
		return false
	}
	if target != a.activeCol {
		a.setActiveCollection(target)
	}
	col := a.collections[target]
	r := findRequest(col, h.ReqID)
	if r == nil {
		return false
	}
	a.historyOpen = false
	a.openRequest(r)
	a.setStatus(T("已定位到 ")+col.Name+" · "+displayName(r), false)
	return true
}
