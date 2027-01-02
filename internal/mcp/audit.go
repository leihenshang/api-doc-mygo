package mcp

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"api-doc-mygo/internal/redact"
)

// AuditEntry is one JSONL audit row. Arguments are redacted before storage.
type AuditEntry struct {
	Time       time.Time      `json:"time"`
	Tool       string         `json:"tool"`
	Args       map[string]any `json:"args,omitempty"`
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
	DurationMs int64          `json:"durationMs"`
}

// auditRotateBytes is the size at which the JSONL audit file is rotated.
const auditRotateBytes = 2 << 20

// auditArgPreviewBytes caps one string argument kept in the audit record.
// Longer values (document body, bodyRaw, base64 image) are stored as a preview
// plus their byte count so the file stays readable and get_audit stays small.
const auditArgPreviewBytes = 2048

// AuditLog stores recent calls in memory and appends JSONL to path.
type AuditLog struct {
	mu      sync.Mutex
	path    string
	entries []AuditEntry
	limit   int
	// file is held open across writes. Every call used to open, write and close
	// the same file; an agent loop can call tools many times a minute, and the
	// open/close pair is the expensive part. It is reopened after rotation,
	// Clear and Close.
	file *os.File
}

func NewAuditLog(path string) *AuditLog {
	return &AuditLog{path: path, limit: 500}
}

func (l *AuditLog) Record(e AuditEntry) {
	if l == nil {
		return
	}
	e.Args = redactMap(e.Args)
	// Redact here rather than trusting every caller: the entry is written to a
	// file the user can export, and one forgotten redact.Error upstream would
	// put a filesystem path in it.
	e.Error = redact.Message(e.Error)
	l.mu.Lock()
	l.entries = append(l.entries, e)
	if len(l.entries) > l.limit {
		l.entries = l.entries[len(l.entries)-l.limit:]
	}
	path := l.path
	l.mu.Unlock()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	// Rotate at 2 MB: a long-running MCP session can log thousands of calls,
	// and an audit file nobody can open is not an audit. One previous file is
	// kept (path.1) — enough to cover "what happened just before".
	rotated := false
	if fi, err := os.Stat(path); err == nil && fi.Size() > auditRotateBytes {
		// The handle must be closed before the rename, or the next write goes
		// to the renamed file.
		l.mu.Lock()
		l.closeFileLocked()
		l.mu.Unlock()
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
		rotated = true
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if rotated {
		l.closeFileLocked()
	}
	f, err := l.fileLocked()
	if err != nil {
		return
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return
	}
	// Flush per row: an audit that loses the last calls on a crash is not an
	// audit. Sync on an open handle is still far cheaper than open+write+close,
	// and it keeps a reader (the tests, a tail) seeing what was just written.
	_ = f.Sync()
}

// fileLocked returns the open audit file, opening it on first use. The caller
// holds the lock.
func (l *AuditLog) fileLocked() (*os.File, error) {
	if l.file != nil {
		return l.file, nil
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	l.file = f
	return f, nil
}

func (l *AuditLog) closeFileLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// Close releases the audit file. Tests and shutdown call it; a running server
// keeps the handle for its lifetime.
func (l *AuditLog) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := error(nil)
	if l.file != nil {
		err = l.file.Close()
		l.file = nil
	}
	return err
}

func (l *AuditLog) Recent(n int) []AuditEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.entries) {
		n = len(l.entries)
	}
	out := append([]AuditEntry(nil), l.entries[len(l.entries)-n:]...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	// Never nil: get_audit serializes this, and null where the schema promises
	// an array makes stricter clients fail on an empty log.
	if out == nil {
		out = []AuditEntry{}
	}
	return out
}

func (l *AuditLog) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.entries = nil
	l.closeFileLocked()
	path := l.path
	l.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

func (l *AuditLog) Export() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	for _, e := range l.entries {
		data, _ := json.Marshal(e)
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

// ReadAuditFile reads the JSONL audit file, newest first.
func ReadAuditFile(path string, limit int) ([]AuditEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []AuditEntry
	sc := bufio.NewScanner(f)
	// A row carrying a bodyRaw can exceed the scanner's default 64 KB line cap;
	// the line was dropped whole and the audit lost the call. Same 4 MB as the
	// HTTP request cap, which is the largest row a call can produce.
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		var e AuditEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, sc.Err()
}
