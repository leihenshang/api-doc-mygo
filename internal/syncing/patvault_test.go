package syncing

import (
	"path/filepath"
	"testing"
)

// A token is locked when this machine's key cannot open it, which is what a
// binding copied from another machine looks like. Plaintext is never locked:
// it still authenticates, just less safely.
func TestTokenLocked(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	if TokenLocked("") {
		t.Error("an empty token is not locked")
	}
	if TokenLocked("plain-text-pat") {
		t.Error("a plaintext token is not locked")
	}

	sealed, err := SealPAT("tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if TokenLocked(sealed) {
		t.Error("a token sealed with this machine's key must open")
	}

	foreign, err := SealPAT("tok", filepath.Join(t.TempDir(), "another-machine.key"))
	if err != nil {
		t.Fatal(err)
	}
	if !TokenLocked(foreign) {
		t.Error("a token sealed with another key must be reported locked")
	}
}
