package syncing

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/channel"
)

// A PAT is a long-lived credential. It is stored only as ciphertext in
// .sync.json (`pat:v1:`), sealed with a key file kept in the user's config
// directory at 0600. This is intentionally weaker than an OS keychain (W07
// upgrades it): the goal is that copying a collection directory — which users
// do — never carries a usable token.
const (
	patPrefix  = "pat:v1:"
	patKeyFile = "pat.key"
)

// PATKeyPath resolves the local sealing key for the app's config directory.
func PATKeyPath() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), patKeyFile), nil
}

// loadOrCreatePATKey reads the 32-byte key, creating it on first use. The
// directory is 0700 and the file 0600: anyone who can read this file can read
// the token, which is the same trust boundary as the settings file.
func loadOrCreatePATKey(path string) ([]byte, error) {
	if path == "" {
		var err error
		if path, err = PATKeyPath(); err != nil {
			return nil, err
		}
	}
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return b, nil
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// SealPAT encrypts a token for .sync.json. The key path is a parameter so a
// test can use a temporary directory.
func SealPAT(token, keyPath string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("令牌为空")
	}
	key, err := loadOrCreatePATKey(keyPath)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(token), nil)
	return patPrefix + base64.StdEncoding.EncodeToString(out), nil
}

// OpenPAT decrypts a stored token. A token without the prefix is returned as
// is, so a binding written by an older build (or a hand edit) still works.
func OpenPAT(sealed, keyPath string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	if !strings.HasPrefix(sealed, patPrefix) {
		return sealed, nil
	}
	key, err := loadOrCreatePATKey(keyPath)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, patPrefix))
	if err != nil {
		return "", fmt.Errorf("令牌密文格式错误: %w", err)
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("令牌密文长度不足")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", errors.New("令牌无法解密：本机密钥已变更，请重新填写")
	}
	return string(plain), nil
}

// IsSealedPAT reports whether a value carries the pat:v1 envelope.
func IsSealedPAT(v string) bool { return strings.HasPrefix(v, patPrefix) }

// TokenLocked reports whether a sealed token cannot be opened here: the
// binding was copied from another machine and its local key is missing. A
// plaintext token, which OpenPAT returns unchanged, is never locked.
//
// This lives beside the envelope it knows about, so a value layer holding a
// SyncBinding does not have to import the encryption at all.
func TokenLocked(sealed string) bool {
	if sealed == "" {
		return false
	}
	_, err := OpenPAT(sealed, "")
	return err != nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
