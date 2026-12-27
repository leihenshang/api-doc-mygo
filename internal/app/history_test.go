package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHistoryJSONLLimitAndReload(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	for i := 0; i < historyLimit+5; i++ {
		a.addHistory(&result{Method: "GET", URL: fmt.Sprintf("http://x/%d", i), Status: 200, At: time.Unix(int64(i), 0)})
	}
	if len(a.history) != historyLimit {
		t.Fatalf("history = %d", len(a.history))
	}
	back := loadHistoryFile()
	if len(back) != historyLimit {
		t.Fatalf("reloaded = %d", len(back))
	}
	if back[len(back)-1].URL != fmt.Sprintf("http://x/%d", historyLimit+4) {
		t.Errorf("last = %q", back[len(back)-1].URL)
	}
	if got := len(a.historyMatches("x/30")); got == 0 {
		t.Error("filter found nothing")
	}
	a.clearHistory()
	if len(loadHistoryFile()) != 0 {
		t.Error("history file not cleared")
	}
}

// A huge response body is cut before it is written: history keeps a log of
// what happened, not an archive of 10 MiB responses.
func TestHistoryBodyTruncatedOnDisk(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	big := strings.Repeat("中", historyBodyLimit) // 3 bytes per rune
	r := &result{Method: "POST", URL: "http://x/big", Status: 200, Body: big}
	a.addHistory(r)

	rows := loadHistoryFile()
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	body := rows[0].Body
	if !strings.HasSuffix(body, historyBodyTruncated) {
		t.Errorf("stored body missing truncation mark (len %d)", len(body))
	}
	if len(body) > historyBodyLimit+len(historyBodyTruncated) {
		t.Errorf("stored body = %d bytes, want at most %d", len(body), historyBodyLimit+len(historyBodyTruncated))
	}
	if rows[0].Truncated {
		t.Error("receiver-side truncation flag was changed by the history cap")
	}
	if len(a.history[0].Body) != len(big) {
		t.Error("the in-memory row should keep the full body")
	}
}

// One oversized row must not hide the rows behind it: the old bufio.Scanner
// stopped at a line over its 4 MiB buffer and returned no error.
func TestLoadHistoryFileSkipsOversizedLine(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := historyFile()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	big := `{"method":"GET","url":"http://big/1","status":200,"body":"` + strings.Repeat("x", 5<<20) + `"}`
	small := `{"method":"GET","url":"http://small/1","status":200}`
	if err := os.WriteFile(path, []byte(big+"\n"+small+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := loadHistoryFile()
	if len(rows) != 1 || rows[0].URL != "http://small/1" {
		t.Fatalf("rows = %d (%v), want the row after the oversized line", len(rows), historyURLs(rows))
	}
}
