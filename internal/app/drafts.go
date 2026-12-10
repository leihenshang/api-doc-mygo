package app

import (
	"api-doc-mygo/internal/channel"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type requestDraft struct {
	SavedAt time.Time `json:"savedAt"`
	Request *Request  `json:"request"`
}

func draftDir() (string, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, channel.AppDir(), "drafts"), nil
}

func draftPath(c *collection, id string) (string, error) {
	dir, err := draftDir()
	if err != nil || c == nil || id == "" {
		return "", errors.New(T("没有草稿路径"))
	}
	sum := sha256.Sum256([]byte(c.Dir + "|" + id))
	return filepath.Join(dir, fmt.Sprintf("%x.json", sum[:8])), nil
}

func saveDraft(c *collection, r *Request) error {
	path, err := draftPath(c, r.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(requestDraft{SavedAt: time.Now(), Request: r}, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadDraft(c *collection, id string) *Request {
	path, err := draftPath(c, id)
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var d requestDraft
	if json.Unmarshal(b, &d) != nil || d.Request == nil {
		return nil
	}
	return d.Request
}

func deleteDraft(c *collection, id string) {
	path, err := draftPath(c, id)
	if err == nil {
		_ = os.Remove(path)
	}
}
