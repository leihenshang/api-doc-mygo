// 冲突副本：推送时服务端说 base_rev 过期，说明同一份请求在别处被改过。
// 直接丢弃本地版本会悄悄吃掉用户的编辑，所以先把本地文件复制到
// `.conflicts/<源短ID>/` 再让后续拉取覆盖它。按源分目录是 W06 的要求：
// 两个源同时冲突时，副本不能互相覆盖，也不能混在一起分不清来自哪。
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// conflictDir is where copies for one source live.
func conflictDir(col *collection, sourceID string) string {
	short := shortSourceID(sourceID)
	if short == "" {
		short = "local"
	}
	return filepath.Join(col.Dir, ".conflicts", short)
}

// saveConflictCopy keeps the local file of a request that the server refused.
// It copies the bytes on disk instead of re-serialising the model, so the copy
// is exactly what the user had — including fields this build does not parse.
func saveConflictCopy(col *collection, r *Request, sourceID string) (string, error) {
	if col == nil || r == nil || col.Dir == "" || r.ID == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	src := filepath.Join(col.Dir, filepath.FromSlash(r.ID))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	return saveConflictBytes(col, r.ID, data, sourceID)
}

// saveConflictBytes writes one copy and returns its path relative to the
// collection, which is what the sync report shows.
func saveConflictBytes(col *collection, relPath string, data []byte, sourceID string) (string, error) {
	if col == nil || col.Dir == "" || len(data) == 0 {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	dir := conflictDir(col, sourceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(filepath.FromSlash(relPath))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" {
		ext = ".yml"
	}
	name := fmt.Sprintf("%s.%s%s", stem, time.Now().Format("20060102-150405"), ext)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(col.Dir, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel), nil
}

// saveDocConflictCopy keeps the local markdown of a document the server refused.
func saveDocConflictCopy(col *collection, d *mdDoc, sourceID string) (string, error) {
	if col == nil || d == nil || col.Dir == "" || d.Path == "" {
		return "", errors.New(T("没有可保存的冲突副本"))
	}
	src := filepath.Join(col.Dir, filepath.FromSlash(d.Path))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	return saveConflictBytes(col, d.Path, data, sourceID)
}
