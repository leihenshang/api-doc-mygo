package main

import (
	"fmt"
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
