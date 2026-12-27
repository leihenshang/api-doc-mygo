package app

import (
	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/redact"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const historyLimit = 300

// historyBodyLimit caps the response body kept in one history row. History is
// a scrollback log, not an archive of responses: a 10 MiB response kept whole
// made each row hundreds of kilobytes in memory and on disk, and the old
// reader's 4 MiB line buffer then lost every row behind it.
const historyBodyLimit = 256 << 10

// historyBodyTruncated marks a body cut to historyBodyLimit. It is not
// translated: the history file is plain JSONL that sync and MCP read, so the
// stored text is the same whatever language the UI runs in.
const historyBodyTruncated = "\n…（正文已截断）"

// historyLineLimit bounds one line the loader keeps. A row written before the
// body cap can be larger; such a line is consumed without being kept so the
// rows behind it still load.
const historyLineLimit = 4 << 20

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
	// RootKey is a hash of the collection's full directory. Root holds only the
	// last path element, so two collections both named "api" scoped their
	// history together. The key is a digest rather than the path itself: the
	// history file can be exported, and an absolute path names the user's
	// machine. Rows written before this field have no key and fall back to the
	// name comparison.
	RootKey string `json:"rootKey,omitempty"`
	ReqID   string `json:"reqId,omitempty"`
	ReqName string `json:"reqName,omitempty"`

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

	// Provenance: 谁 / 方式 / 操作 / 汇总。Old files lack them and fall back to
	// "未记录来源" rather than pretending they came from the UI.
	// Query parameters as sent. Only single sends fill them: a batch has no one
	// URL or parameter set, so its row stays empty and the detail says so.
	Params      []KV `json:"params,omitempty"`
	ParamsTotal int  `json:"paramsTotal,omitempty"`
	ParamsTrunc bool `json:"paramsTruncated,omitempty"`

	Actor   string `json:"actor,omitempty"`
	Channel string `json:"channel,omitempty"`
	Action  string `json:"action,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

func historyFile() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), "history.jsonl"), nil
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
	r := bufio.NewReaderSize(f, 64*1024)
	for {
		line, long, err := historyLine(r, historyLineLimit)
		if err != nil {
			break
		}
		if long {
			continue
		}
		var e historyEntry
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		out = append(out, e.result())
	}
	if len(out) > historyLimit {
		out = out[len(out)-historyLimit:]
	}
	return out
}

// historyLine reads one JSONL line, without its line ending. A line longer
// than limit is consumed and reported long rather than held in memory: with
// bufio.Scanner one oversized line ended the scan and every row behind it was
// lost. It reports io.EOF when the input is exhausted, and returns the last
// line without a newline before that.
func historyLine(r *bufio.Reader, limit int) ([]byte, bool, error) {
	var buf []byte
	long := false
	for {
		part, err := r.ReadSlice('\n')
		if !long && len(part) > 0 {
			if len(buf)+len(part) > limit {
				long, buf = true, nil
			} else {
				buf = append(buf, part...)
			}
		}
		switch err {
		case bufio.ErrBufferFull:
			continue
		case nil:
		case io.EOF:
			if len(buf) == 0 && !long {
				return nil, false, io.EOF
			}
		default:
			return nil, false, err
		}
		if long {
			return nil, true, nil
		}
		return bytes.TrimRight(buf, "\r\n"), false, nil
	}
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
		line, err := json.Marshal(toHistoryEntry(r))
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
	trimmed := len(a.history) > historyLimit
	if trimmed {
		a.history = a.history[len(a.history)-historyLimit:]
	}
	// Snapshot on the main thread: the writer goroutine must neither touch a
	// result the UI may still show nor read a.history while a later append
	// re-slices it. The row is built here too, so its body is cut now.
	var entry historyEntry
	var rows []*result
	if trimmed {
		rows = append([]*result(nil), a.history...)
	} else {
		entry = toHistoryEntry(r)
	}
	// Append one line, not the whole file. The reader is line-based JSONL, and
	// rewriting 300 rows (with bodies) measured ~11ms every time a request
	// finished — on the main thread, for an append. The whole file is only
	// rewritten when rows are dropped, which is exactly when the tail must go.
	write := func() error {
		if trimmed {
			return saveHistoryFile(rows)
		}
		return appendHistoryEntry(entry)
	}
	if a.win == nil {
		if err := write(); err != nil {
			a.setStatus(T("保存历史失败：")+err.Error(), true)
		}
		return
	}
	// Its own single-slot queue: the shared jobs queue can be filled by SSE
	// and WebSocket sends, and history is append-only so two writes must not
	// interleave. Chaining on the previous write keeps the lines in the order
	// they were added: the queue's semaphore does not promise goroutines take
	// their turn in submission order.
	prev := a.historyWriteDone
	done := make(chan struct{})
	a.historyWriteDone = done
	a.historyJobs.Go(func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		if err := write(); err != nil {
			msg := T("保存历史失败：") + err.Error()
			a.win.Update(func() { a.setStatus(msg, true) })
		}
	})
}

// appendHistoryEntry adds one marshalled row to the end of the JSONL history.
func appendHistoryEntry(e historyEntry) error {
	path, err := historyFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (a *app) clearHistory() {
	a.history = nil
	// The dialog clamps the index, so this never crashed, but leaving a stale
	// number meant the next open started on a row that no longer exists.
	a.historySelected = 0
	a.historySelectedKey = ""
	a.touchHistory()
	// A write still in flight would recreate the file after this returns.
	a.historyJobs.Wait()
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
	// The key settles it when both sides have one: two collections can share a
	// directory name, and only the full path tells them apart.
	if key := scopeKey(scope); h.RootKey != "" && key != "" {
		return h.RootKey == key
	}
	if h.Root == scope {
		return true
	}
	// Rows from before RootKey existed (or a scope with no directory, like the
	// built-in sample) fall back to the name comparison: their origin cannot be
	// proven otherwise, and hiding them would look like lost data.
	return h.Root == redact.Path(scope)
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
	nb := &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical}
	nb.setPanePercent(a.panePercent())
	nb.setPaneVertical(a.paneVertical())
	a.tabs = append(a.tabs, nb)
	a.overview = false
	a.active = len(a.tabs) - 1
	a.historyOpen.Set(false)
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
	a.historyOpen.Set(false)
	a.openRequest(r)
	a.setStatus(T("已定位到 ")+col.Name+" · "+displayName(r), false)
	return true
}

// stampHistory fills the provenance of one record: who, how, what, and a
// one-line outcome. Digest is set from the result unless the caller already
// provided one (a batch record summarizes several sends and has no single code).
func (a *app) stampHistory(r *result, actor, channel, action string) {
	if r == nil {
		return
	}
	if r.Actor == "" {
		r.Actor = actor
	}
	if r.Channel == "" {
		r.Channel = channel
	}
	if r.Action == "" {
		r.Action = action
	}
	if r.Digest == "" {
		if r.Err != nil {
			r.Digest = r.Err.Error()
		} else {
			r.Digest = r.Summary()
		}
	}
}

// batchResult folds one batch run into a single history record. History is a
// list of "what happened", and a 50-request run is one event with a digest,
// not 50 rows that bury everything else.
func batchResult(rows []*result, actor, channel string, started time.Time, total time.Duration) *result {
	ok, failed := 0, 0
	var slowest time.Duration
	status := 0
	var errs []string
	for _, r := range rows {
		if r == nil {
			continue
		}
		if r.Err != nil || r.Status >= 400 || r.Failed > 0 {
			failed++
			if r.Err != nil {
				errs = append(errs, r.ReqName+": "+r.Err.Error())
			}
		} else {
			ok++
		}
		if r.Duration > slowest {
			slowest = r.Duration
		}
		// A batch has no single status code: the results can disagree (0, 500,
		// 200 became "500" next to "passed 1, failed 1", which reads as
		// neither). Leave it zero and let Digest's counts carry the verdict.
		if status == 0 && len(rows) == 1 {
			status = r.Status
		}
	}
	out := &result{
		// 批量没有单一 URL 与参数：这两项只属于单发记录。
		Method:   "RUN",
		At:       started,
		Duration: total,
		Passed:   ok,
		Failed:   failed,
		Status:   status,
		Actor:    actor,
		Channel:  channel,
		Action:   fmt.Sprintf(T("批量运行 %d 个请求"), len(rows)),
	}
	digest := fmt.Sprintf(T("%d 个请求 · 通过 %d · 失败 %d · 总耗时 %s"),
		len(rows), ok, failed, historyDuration(total))
	if slowest > 0 {
		digest += fmt.Sprintf(T(" · 最慢 %s"), historyDuration(slowest))
	}
	if len(errs) > 0 {
		digest += " · " + strings.Join(errs[:min(len(errs), 2)], "；")
	}
	out.Digest = digest
	// 批量的「地址」是各请求最终发出的地址（已含参数）拼接，一条一行。
	// 上限防止 200 个请求把一条记录撑到几兆。
	const maxBatchURLs = 50
	const maxBatchURLBytes = 16 << 10
	var urls []string
	size := 0
	omitted := 0
	for _, r := range rows {
		if r == nil || r.URL == "" {
			continue
		}
		if len(urls) >= maxBatchURLs || size+len(r.URL) > maxBatchURLBytes {
			omitted++
			continue
		}
		size += len(r.URL) + 1
		urls = append(urls, r.URL)
	}
	if len(urls) > 0 {
		out.URL = strings.Join(urls, "\n")
		if omitted > 0 {
			out.URL += fmt.Sprintf("\n"+T("…（另有 %d 个地址未记录）"), omitted)
		}
	}
	// Body keeps the per-request detail, capped so one run cannot bloat the
	// history file past its scanner limit.
	var b strings.Builder
	for _, r := range rows {
		if r == nil {
			continue
		}
		line := fmt.Sprintf("%s %s \u2192 ", r.Method, r.ReqName)
		if r.Err != nil {
			line += T("失败：") + r.Err.Error()
		} else {
			line += fmt.Sprintf("%d %s · %d ms · %d/%d 通过", r.Status, r.StatusText, r.Duration.Milliseconds(), r.Passed, r.Passed+r.Failed)
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if b.Len() > 32<<10 {
			b.WriteString(T("…（明细已截断）"))
			break
		}
	}
	out.Body = b.String()
	out.Size = len(out.Body)
	return out
}

// scopeKey digests a collection directory so history rows can be scoped by it
// without the file carrying the path. Empty (the built-in sample) has no key.
func scopeKey(dir string) string {
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return hex.EncodeToString(sum[:8])
}

// toHistoryEntry is the on-disk shape of one row, shared by the full rewrite and
// the append path so the two can never drift apart.
func toHistoryEntry(r *result) historyEntry {
	body := r.Body
	if len(body) > historyBodyLimit {
		body = truncateUTF8(body, historyBodyLimit) + historyBodyTruncated
	}
	e := historyEntry{
		Status: r.Status, StatusText: r.StatusText, DurationMs: r.Duration.Milliseconds(),
		Size: r.Size, URL: r.URL, Method: r.Method, At: r.At, Passed: r.Passed,
		Failed: r.Failed, ContentType: r.ContentType, Body: body,
		// Root names the collection's directory. The history file is plain JSONL
		// that sync, MCP and backups can read, so only the last element is
		// stored: enough to scope the pane, never the user's layout.
		Root: redact.Path(r.Root), RootName: r.RootName, RootKey: scopeKey(r.Root),
		ReqID: r.ReqID, ReqName: r.ReqName,
		Headers: r.Headers, Proto: r.Proto, TLS: r.TLS,
		Truncated: r.Truncated, Binary: r.Binary, Assertions: r.Assertions,
		Actor: r.Actor, Channel: r.Channel, Action: r.Action, Digest: r.Digest,
		Params: r.Params, ParamsTotal: r.ParamsTotal, ParamsTrunc: r.ParamsTrunc,
	}
	if r.Err != nil {
		e.Error = r.Err.Error()
	}
	return e
}

// result rebuilds the in-memory row from its on-disk shape — the other half of
// toHistoryEntry, kept beside it so the two field lists can be read as a pair.
// A field missing here loads as zero (the pane shows it blank); a field missing
// there never reaches the file. TestHistoryEntryRoundTripCoversEveryField walks
// every field in both directions.
func (e historyEntry) result() *result {
	r := &result{
		Status: e.Status, StatusText: e.StatusText, Size: e.Size,
		URL: e.URL, Method: e.Method, At: e.At, Passed: e.Passed,
		Failed: e.Failed, ContentType: e.ContentType, Body: e.Body,
		Duration: time.Duration(e.DurationMs) * time.Millisecond,
		Root:     e.Root, RootName: e.RootName, RootKey: e.RootKey, ReqID: e.ReqID, ReqName: e.ReqName,
		Headers: e.Headers, Proto: e.Proto, TLS: e.TLS,
		Truncated: e.Truncated, Binary: e.Binary, Assertions: e.Assertions,
		Actor: e.Actor, Channel: e.Channel, Action: e.Action, Digest: e.Digest,
		Params: e.Params, ParamsTotal: e.ParamsTotal, ParamsTrunc: e.ParamsTrunc,
	}
	if e.Error != "" {
		r.Err = errors.New(e.Error)
	}
	return r
}
