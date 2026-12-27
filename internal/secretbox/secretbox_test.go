package secretbox

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"api-doc-mygo/internal/channel"
)

// 密钥按通道分目录：开发通道不能读写正式通道的 secrets.key。
func TestKeyPathFollowsChannel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("API_DOC_MYGO_CHANNEL", "release")
	channel.Detect("api-doc-mygo")
	release, err := keyPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "api-doc-mygo", "secrets.key"); release != want {
		t.Errorf("release keyPath = %q, want %q", release, want)
	}

	t.Setenv("API_DOC_MYGO_CHANNEL", "dev")
	channel.Detect("api-doc-mygo")
	t.Cleanup(func() {
		_ = os.Unsetenv("API_DOC_MYGO_CHANNEL")
		channel.Detect("api-doc-mygo")
	})
	dev, err := keyPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "api-doc-mygo-dev", "secrets.key"); dev != want {
		t.Errorf("dev keyPath = %q, want %q", dev, want)
	}
}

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
	// Windows reports 0666 for a file created 0600: its access control is an
	// ACL, and Go's Mode only synthesises the read-only bit. The mode is a Unix
	// guarantee, so check it only where the platform has one.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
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
