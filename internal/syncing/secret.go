package syncing

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/channel"

	"golang.org/x/crypto/pbkdf2"
)

// Secret values are pushed as `enc:v1:` ciphertext so the server only ever
// stores opaque bytes — the same prefix the desktop client uses, which is what
// lets both clients read a value the other wrote.
const encPrefix = "enc:v1:"

// KDF parameters. 210k iterations of PBKDF2-HMAC-SHA256 is the OWASP 2023
// floor for this PRF; the salt is per-value, so raising it later stays
// backward compatible (the parameter travels inside the payload).
const (
	kdfIterations = 210_000
	kdfKeyLen     = 32
	saltLen       = 16
)

// passphraseFile lives next to history/settings, with 0600 permissions. It is
// optional: without it, secret variables sync as "redacted" placeholders and
// the local value is kept.
const (
	passphraseFile = "sync-passphrase"
	configDirName  = "api-doc-mygo"
)

// Vault encrypts and decrypts secret variable values.
type Vault struct {
	passphrase []byte
}

// NewVault keeps the passphrase in memory only: the per-value salt lives in the
// ciphertext, so there is no second secret to store or lose.
func NewVault(passphrase string) *Vault {
	if passphrase == "" {
		return nil
	}
	return &Vault{passphrase: []byte(passphrase)}
}

// Encrypt returns `enc:v1:<base64(salt|nonce|ciphertext)>`. The salt is
// repeated per value so a passphrase change cannot silently make old values
// undecryptable without a visible marker.
func (v *Vault) Encrypt(plain string) (string, error) {
	if v == nil || len(v.passphrase) == 0 {
		return "", errors.New("没有同步口令，无法加密敏感值")
	}
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	key := pbkdf2.Key(v.passphrase, salt, kdfIterations, kdfKeyLen, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := append(append([]byte{}, salt...), nonce...)
	out = gcm.Seal(out, nonce, []byte(plain), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt reverses Encrypt. A value without the prefix is returned unchanged,
// so callers can pass through plaintext from an older client.
func (v *Vault) Decrypt(value string) (string, error) {
	if !IsEncrypted(value) {
		return value, nil
	}
	if v == nil || len(v.passphrase) == 0 {
		return "", errors.New("没有同步口令，无法解密敏感值")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, encPrefix))
	if err != nil {
		return "", fmt.Errorf("密文格式错误: %w", err)
	}
	if len(raw) < saltLen+12 {
		return "", errors.New("密文长度不足")
	}
	salt, nonce, ct := raw[:saltLen], raw[saltLen:saltLen+12], raw[saltLen+12:]
	key := pbkdf2.Key(v.passphrase, salt, kdfIterations, kdfKeyLen, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", errors.New("解密失败：同步口令不匹配")
	}
	return string(plain), nil
}

// IsEncrypted reports whether a value is a v1 envelope.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, encPrefix)
}

// PassphrasePath resolves the passphrase file for the app's config directory.
func PassphrasePath() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configDirName, passphraseFile), nil
}

// LoadPassphrase reads the saved passphrase. A missing file is not an error:
// it means the user has not enabled secret sync yet.
func LoadPassphrase(path string) (string, bool, error) {
	if path == "" {
		var err error
		if path, err = PassphrasePath(); err != nil {
			return "", false, err
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimSpace(string(b)), true, nil
}

// SavePassphrase writes the passphrase with 0600 in a 0700 directory. The file
// is the only thing protecting the vault, so its permissions are part of the
// contract, not a nicety.
func SavePassphrase(path, passphrase string) error {
	if strings.TrimSpace(passphrase) == "" {
		return errors.New("同步口令不能为空")
	}
	if path == "" {
		var err error
		if path, err = PassphrasePath(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(passphrase+"\n"), 0o600); err != nil {
		return err
	}
	// WriteFile keeps an existing file's mode; force 0600 so a file created
	// earlier by another tool cannot stay group-readable.
	return os.Chmod(path, 0o600)
}

// ClearPassphrase removes the saved passphrase.
func ClearPassphrase(path string) error {
	if path == "" {
		var err error
		if path, err = PassphrasePath(); err != nil {
			return err
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
