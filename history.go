package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
		a.setStatus("保存历史失败："+err.Error(), true)
	}
}

func (a *app) clearHistory() {
	a.history = nil
	path, err := historyFile()
	if err == nil {
		_ = os.Remove(path)
	}
	a.setStatus("已清空请求历史", false)
}

func (a *app) historyMatches(filter string) []*result {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return a.history
	}
	out := make([]*result, 0, len(a.history))
	for _, h := range a.history {
		if strings.Contains(strings.ToLower(h.Method+" "+h.URL), filter) || fmt.Sprint(h.Status) == filter {
			out = append(out, h)
		}
	}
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
	r.Name = "历史 " + h.Method + " " + h.URL
	a.seq++
	a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq, splitSet: true, splitVertical: a.splitVertical, panePercent: a.panePercent, paneVertical: a.paneVertical})
	a.overview = false
	a.active = len(a.tabs) - 1
	a.historyOpen = false
	a.setStatus("已从历史新建请求", false)
}
