package syncing

import (
	"os"
	"path/filepath"
	"testing"

	"api-doc-mygo/internal/channel"
)

// PAT 密钥与同步口令都按通道分目录，开发通道不能解密正式通道的数据。
func TestVaultPathsFollowChannel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("API_DOC_MYGO_CHANNEL", "release")
	channel.Detect("api-doc-mygo")
	if got, err := PATKeyPath(); err != nil || got != filepath.Join(dir, "api-doc-mygo", patKeyFile) {
		t.Errorf("release PATKeyPath = %q, %v", got, err)
	}
	if got, err := PassphrasePath(); err != nil || got != filepath.Join(dir, "api-doc-mygo", passphraseFile) {
		t.Errorf("release PassphrasePath = %q, %v", got, err)
	}

	t.Setenv("API_DOC_MYGO_CHANNEL", "dev")
	channel.Detect("api-doc-mygo")
	t.Cleanup(func() {
		_ = os.Unsetenv("API_DOC_MYGO_CHANNEL")
		channel.Detect("api-doc-mygo")
	})
	if got, err := PATKeyPath(); err != nil || got != filepath.Join(dir, "api-doc-mygo-dev", patKeyFile) {
		t.Errorf("dev PATKeyPath = %q, %v", got, err)
	}
	if got, err := PassphrasePath(); err != nil || got != filepath.Join(dir, "api-doc-mygo-dev", passphraseFile) {
		t.Errorf("dev PassphrasePath = %q, %v", got, err)
	}
}
