package main

// 回收站：移入、还原、清空。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
const trashDir = ".trash"

// moveToTrash moves a collection-relative file or directory into .trash and
// returns its trash-relative path. The original path is gone, so callers can
// reload the tree exactly as before.
func moveToTrash(c *collection, rel string) (string, error) {
	if c == nil || c.Dir == "" || rel == "" {
		return "", errors.New(T("没有可删除的磁盘条目"))
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if _, err := os.Stat(src); err != nil {
		return "", err
	}
	dir := filepath.Join(c.Dir, trashDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := time.Now().Format("20060102-150405.000") + "-" + filepath.Base(rel)
	dest := filepath.Join(dir, name)
	if err := os.Rename(src, dest); err != nil {
		return "", err
	}
	_ = os.WriteFile(dest+".origin", []byte(filepath.ToSlash(rel)), 0o600)
	return filepath.ToSlash(filepath.Join(trashDir, name)), nil
}

// restoreFromTrash moves a .trash entry back to a collection-relative path.
func restoreFromTrash(c *collection, trashRel, destRel string) error {
	if c == nil || c.Dir == "" || trashRel == "" || destRel == "" {
		return errors.New(T("无效的回收站恢复路径"))
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	dest := filepath.Join(c.Dir, filepath.FromSlash(destRel))
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf(T("目标位置已存在：%s"), destRel)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dest)
}

// trashEntries lists .trash contents for a future restore panel.
func trashEntries(c *collection) []string {
	if c == nil || c.Dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(c.Dir, trashDir))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".origin") {
			continue
		}
		out = append(out, filepath.ToSlash(filepath.Join(trashDir, e.Name())))
	}
	return out
}

// trashOrigin reads the original collection-relative path recorded when the
// entry was deleted. Old trash entries without a sidecar fall back to the file
// name after the timestamp.
func trashOrigin(c *collection, trashRel string) string {
	if c == nil || c.Dir == "" || trashRel == "" {
		return ""
	}
	src := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	if b, err := os.ReadFile(src + ".origin"); err == nil && strings.TrimSpace(string(b)) != "" {
		return filepath.ToSlash(strings.TrimSpace(string(b)))
	}
	name := filepath.Base(trashRel)
	if i := strings.Index(name, "-"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func restoreTrashEntry(c *collection, trashRel string) error {
	origin := trashOrigin(c, trashRel)
	if origin == "" {
		return errors.New(T("找不到回收站条目的原路径"))
	}
	return restoreFromTrash(c, trashRel, origin)
}

func deleteTrashEntry(c *collection, trashRel string) error {
	if c == nil || c.Dir == "" || trashRel == "" {
		return errors.New(T("没有可删除的回收站条目"))
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(trashRel))
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	_ = os.Remove(path + ".origin")
	return nil
}

func emptyTrash(c *collection) error {
	for _, rel := range trashEntries(c) {
		if err := deleteTrashEntry(c, rel); err != nil {
			return err
		}
	}
	return nil
}
