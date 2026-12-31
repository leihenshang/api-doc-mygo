package loadtest

// 本地历史文件：逐行读写、裁旧、删除、清空，临时文件改名替换。

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// maxHistoryFileBytes keeps a corrupt or hand-edited file from being read into
// memory on the main thread when the dialog opens. A real file stays far below
// this: 200 records are about 600 KB at most.
const maxHistoryFileBytes = 8 << 20

// LoadHistory reads the records from path, oldest first, keeping only the most
// recent MaxRecords so a file that somehow grew longer still shows the size the
// design promises. A missing file is an empty history, not an error. Bad lines
// and records whose kind or version is unknown are skipped, so one truncated
// line cannot stop the dialog opening; the next rewrite drops them.
func LoadHistory(path string) ([]Record, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if info.Size() > maxHistoryFileBytes {
		return nil, fmt.Errorf("history file is too large: %d bytes (limit %d bytes)", info.Size(), int64(maxHistoryFileBytes))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var rec Record
		if json.Unmarshal(line, &rec) != nil {
			continue
		}
		if rec.Kind != Kind || rec.Version != Version {
			continue
		}
		out = append(out, rec)
	}
	if len(out) > MaxRecords {
		out = out[len(out)-MaxRecords:]
	}
	return out, nil
}

// AppendHistory writes one record at the end of the history file. Up to
// MaxRecords it appends a single line; the record that would be number 201
// rewrites the file with the oldest one dropped, so the file cannot keep
// growing. A failed write leaves the file as it was.
func AppendHistory(path string, rec Record) error {
	line, err := encodeRecord(rec)
	if err != nil {
		return err
	}
	records, err := LoadHistory(path)
	if err != nil {
		return err
	}
	if len(records)+1 <= MaxRecords {
		return appendLine(path, line)
	}
	keep := make([]Record, 0, MaxRecords)
	keep = append(keep, records[len(records)-(MaxRecords-1):]...)
	keep = append(keep, rec)
	return writeRecords(path, keep)
}

// DeleteHistory removes the record with this id and rewrites the file. An id
// that is not there leaves the file untouched.
func DeleteHistory(path string, id string) error {
	records, err := LoadHistory(path)
	if err != nil {
		return err
	}
	kept := make([]Record, 0, len(records))
	found := false
	for _, rec := range records {
		if rec.ID == id {
			found = true
			continue
		}
		kept = append(kept, rec)
	}
	if !found {
		return nil
	}
	return writeRecords(path, kept)
}

// ClearHistory empties the history file, leaving no record in it.
func ClearHistory(path string) error {
	return writeRecords(path, nil)
}

func encodeRecord(rec Record) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rec); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// appendLine adds one line to the file. The file is created 0600 inside a 0700
// directory, the same as a rewrite. A file whose last line was cut short (a
// crash mid-write, a hand edit) gets a newline first, so the new record is not
// glued onto the broken line and lost with it.
func appendLine(path string, line []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	payload := make([]byte, 0, len(line)+2)
	if !endsWithNewline(f) {
		payload = append(payload, '\n')
	}
	payload = append(payload, line...)
	payload = append(payload, '\n')
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// endsWithNewline reports whether an existing file's last byte is a newline.
// An empty or unreadable file answers yes: writing the record is the only thing
// that matters there.
func endsWithNewline(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return true
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], info.Size()-1); err != nil {
		return true
	}
	return last[0] == '\n'
}

// writeRecords replaces the file through a temporary file in the same
// directory and a rename, so a half-written file never takes the old one's
// place.
func writeRecords(path string, records []Record) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, rec := range records {
		line, err := encodeRecord(rec)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	tmp, err := os.CreateTemp(dir, ".loadtest-history-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
