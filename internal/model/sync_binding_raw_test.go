package model

import (
	"encoding/json"
	"testing"
)

// A clear of a known field must survive a save/load round trip: the raw map
// keeps unknown keys, but a key this build models must not be resurrected from
// the old file when the new value is empty.
func TestSyncBindingClearKnownFieldSticks(t *testing.T) {
	dir := t.TempDir()
	b := SyncBinding{
		Linked: true, ServerURL: "https://s.example.com", ProjectID: 7,
		Pushed: map[string]string{"api-1": "hash"},
		Revs:   map[string]int64{"api-1": 2},
	}
	if err := SaveSyncBinding(dir, b); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSyncBinding(dir)
	loaded.Revs = map[string]int64{}
	loaded.Pushed = map[string]string{}
	if err := SaveSyncBinding(dir, loaded); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(loaded)
	t.Logf("after clear: %s", raw)
	again := LoadSyncBinding(dir)
	if len(again.Revs) != 0 || len(again.Pushed) != 0 {
		t.Fatalf("cleared maps came back: revs=%v pushed=%v", again.Revs, again.Pushed)
	}
}
