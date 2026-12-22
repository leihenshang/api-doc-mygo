package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncPollMinutesDefaultAndClamp(t *testing.T) {
	if d := Default(); d.SyncPollMinutes != 0 {
		t.Fatalf("unset sync poll = %d, want 0 (meaning default %d)", d.SyncPollMinutes, DefaultSyncPollMinutes)
	}
	p := filepath.Join(t.TempDir(), "settings.json")
	// A hand-edited file out of range is clamped on read.
	raw, _ := json.Marshal(map[string]any{"version": Version, "syncPollMinutes": 99999})
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok, err := LoadFrom(p)
	if err != nil || !ok {
		t.Fatalf("load: ok=%v err=%v", ok, err)
	}
	if got.SyncPollMinutes != 0 {
		t.Errorf("out-of-range sync poll = %d, want unset (0)", got.SyncPollMinutes)
	}
	// Round-trip a valid value.
	s := Default()
	s.SyncPollMinutes = 15
	if err := SaveTo(p, s); err != nil {
		t.Fatal(err)
	}
	got, _, err = LoadFrom(p)
	if err != nil || got.SyncPollMinutes != 15 {
		t.Errorf("round-trip sync poll = %d (err=%v), want 15", got.SyncPollMinutes, err)
	}
}
