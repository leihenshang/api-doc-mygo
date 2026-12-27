// Package secretbox seals environment secrets with AES-256-GCM. The key lives
// in the user's config directory, never in the collection, so copying a
// collection to another machine asks the user for the key instead of silently
// exposing plaintext.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"api-doc-mygo/internal/channel"
)

const Prefix = "seal:v1:"

var mu sync.Mutex

func keyPath() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), "secrets.key"), nil
}

func loadKey(create bool) ([]byte, error) {
	path, err := keyPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if len(b) != 32 {
			return nil, fmt.Errorf("密钥长度应为 32 字节")
		}
		return b, nil
	}
	if !os.IsNotExist(err) || !create {
		return nil, fmt.Errorf("读取密钥：%w", err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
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

// Seal encrypts plaintext and returns seal:v1:<base64>. A value that already
// has the prefix is returned unchanged.
func Seal(plain string) (string, error) {
	if plain == "" || IsSealed(plain) {
		return plain, nil
	}
	mu.Lock()
	defer mu.Unlock()
	key, err := loadKey(true)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return Prefix + base64.StdEncoding.EncodeToString(out), nil
}

// Unseal decrypts a sealed value. Plain legacy values are returned as-is.
func Unseal(value string) (string, error) {
	if !IsSealed(value) {
		return value, nil
	}
	mu.Lock()
	defer mu.Unlock()
	key, err := loadKey(false)
	if err != nil {
		return "", fmt.Errorf("无法解密敏感值（密钥不可用，可能来自另一台机器）：%w", err)
	}
	raw, err := base64.StdEncoding.DecodeString(value[len(Prefix):])
	if err != nil {
		return "", fmt.Errorf("敏感值格式错误：%w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("敏感值长度不足")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("敏感值解密失败（密钥不匹配）")
	}
	return string(plain), nil
}

func IsSealed(value string) bool {
	return len(value) >= len(Prefix) && value[:len(Prefix)] == Prefix
}
