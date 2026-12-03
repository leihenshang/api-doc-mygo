package secretbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealRoundTripAndKeyMode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	sealed, err := Seal("super-secret")
	if err != nil {
		t.Fatal(err)
	}
	if !IsSealed(sealed) || sealed == "super-secret" {
		t.Fatalf("sealed = %q", sealed)
	}
	got, err := Unseal(sealed)
	if err != nil || got != "super-secret" {
		t.Fatalf("unseal = %q,%v", got, err)
	}
	plain, err := Unseal("legacy")
	if err != nil || plain != "legacy" {
		t.Fatalf("legacy = %q,%v", plain, err)
	}
	key := filepath.Join(dir, "api-doc-mygo", "secrets.key")
	info, err := os.Stat(key)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key mode = %o", info.Mode().Perm())
	}
}

func TestUnsealWithoutKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	sealed, err := Seal("x")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, "api-doc-mygo", "secrets.key"))
	if _, err := Unseal(sealed); err == nil {
		t.Fatal("expected missing key error")
	}
}
