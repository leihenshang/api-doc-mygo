package store

import (
	"testing"

	"api-doc-mygo/internal/model"
	"api-doc-mygo/internal/syncing"
)

// A token written by an older build is plaintext in a file users copy around.
// Loading seals it in place, and loading again must not seal it a second time.
func TestLoadSyncBindingSealsPlaintextToken(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	b := model.SyncBinding{
		Linked: true, ServerURL: "https://sync.example.com", ProjectID: 7,
		Mode: model.SyncModeManual, TokenEnc: "plain-pat",
	}
	if err := model.SaveSyncBinding(dir, b); err != nil {
		t.Fatal(err)
	}

	got := LoadSyncBinding(dir)
	if !syncing.IsSealedPAT(got.TokenEnc) {
		t.Fatalf("token was not sealed: %q", got.TokenEnc)
	}
	plain, err := syncing.OpenPAT(got.TokenEnc, "")
	if err != nil || plain != "plain-pat" {
		t.Fatalf("the sealed token does not open: %q %v", plain, err)
	}

	// The file itself now carries the sealed value: a plain read sees it too.
	if onDisk := model.LoadSyncBinding(dir); onDisk.TokenEnc != got.TokenEnc {
		t.Errorf("the migration was not written back: %q", onDisk.TokenEnc)
	}
	if again := LoadSyncBinding(dir); again.TokenEnc != got.TokenEnc {
		t.Error("a sealed token must not be sealed again")
	}
}

// An empty token, and one a previous load already sealed, are left alone.
func TestLoadSyncBindingLeavesTokensItCannotMigrate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := model.SaveSyncBinding(dir, model.SyncBinding{Linked: true, Mode: model.SyncModeManual}); err != nil {
		t.Fatal(err)
	}
	if got := LoadSyncBinding(dir); got.TokenEnc != "" {
		t.Errorf("an unbound token turned into %q", got.TokenEnc)
	}

	sealed, err := syncing.SealPAT("keep-me", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SaveSyncBinding(dir, model.SyncBinding{Linked: true, Mode: model.SyncModeManual, TokenEnc: sealed}); err != nil {
		t.Fatal(err)
	}
	if got := LoadSyncBinding(dir); got.TokenEnc != sealed {
		t.Errorf("a sealed token changed: %q", got.TokenEnc)
	}
}
