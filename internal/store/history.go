package store

// 请求与文档的编辑记录：每次写盘成功后，把写之前那份文件的完整原文留一份
// 快照。副本放在集合的 .history 目录里，不参与同步、不进导出包。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
	"gopkg.in/yaml.v3"
)

const (
	historyDirName       = ".history"
	historySettingsFile  = "settings.json"
	historyIndexFile     = "index.json"
	historySnapExt       = ".snap"
	historyDefaultDays   = 30
	historyDefaultMaxVer = 50
	historyDefaultMaxB   = int64(50) << 20 // 50 MiB
	// 自动保存的合并窗口：同一文件连续自动保存只留一条。
	historyMergeWindow = 60 * time.Second
	// 超过这个大小的文档降低记录频率，避免频繁写盘放大占用。
	historyLargeFileBytes = 512 << 10
	historyLargeInterval  = 10 * time.Minute
	// 超过这个大小不再留副本，只保留集合里的真实文件。
	historySkipFileBytes = 2 << 20
)

// 编辑记录的写入与清理共用一把锁，避免同一集合的并发保存互相覆盖索引。
var historyMu sync.Mutex

// 写盘来源由调用方在触发保存前设置，用来区分手动保存、自动保存与同步落盘。
var editHistorySource = "保存"

// SetEditHistorySource 设置下一次写盘记入编辑记录的来源；传空串恢复为「保存」。
func SetEditHistorySource(source string) {
	historyMu.Lock()
	defer historyMu.Unlock()
	if source == "" {
		editHistorySource = "保存"
	} else {
		editHistorySource = source
	}
}

func currentEditHistorySource() string {
	return editHistorySource
}

type EditHistorySettings = editHistorySettings

type editHistorySettings struct {
	Enabled     bool  `json:"enabled"`
	Days        int   `json:"days"`
	MaxVersions int   `json:"maxVersions"`
	MaxBytes    int64 `json:"maxBytes"`
}

type EditHistoryVersion = editHistoryVersion

type editHistoryVersion struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Source string    `json:"source"`
	Size   int       `json:"size"`
	SHA256 string    `json:"sha256"`
}

type editHistoryIndex struct {
	UID      string               `json:"uid,omitempty"`
	Rel      string               `json:"rel"`
	Kind     string               `json:"kind"`
	Name     string               `json:"name"`
	Versions []editHistoryVersion `json:"versions"`
}

type EditHistoryItem = editHistoryItem

type editHistoryItem struct {
	Key      string
	UID      string
	Rel      string
	Kind     string
	Name     string
	Versions []editHistoryVersion
}

func defaultEditHistorySettings() editHistorySettings {
	return editHistorySettings{
		Enabled:     true,
		Days:        historyDefaultDays,
		MaxVersions: historyDefaultMaxVer,
		MaxBytes:    historyDefaultMaxB,
	}
}

func historyRoot(col *collection) string {
	if col == nil || col.Dir == "" {
		return ""
	}
	return filepath.Join(col.Dir, historyDirName)
}

func historyKey(uid, rel string) string {
	if uid != "" {
		var b strings.Builder
		for _, r := range uid {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
				b.WriteRune(r)
			}
		}
		if b.Len() > 0 {
			return b.String()
		}
	}
	sum := sha256.Sum256([]byte(rel))
	return hex.EncodeToString(sum[:8])
}

func historySafeRel(rel string) bool {
	if rel == "" || filepath.IsAbs(rel) {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	return !strings.HasPrefix(clean, "..") && clean != "."
}

func historyItemDir(root, key string) (string, bool) {
	if key == "" || strings.ContainsAny(key, `/\:`) || key == "." || key == ".." {
		return "", false
	}
	return filepath.Join(root, key), true
}

func historySnapPath(root, key, id string) (string, bool) {
	dir, ok := historyItemDir(root, key)
	if !ok || id == "" || strings.ContainsAny(id, `/\:`) || strings.HasPrefix(id, ".") {
		return "", false
	}
	return filepath.Join(dir, id+historySnapExt), true
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, perm)
	return os.Rename(tmpName, path)
}

// LoadEditHistorySettings 读取集合的清理设置，缺失或损坏时返回默认值。
func LoadEditHistorySettings(col *collection) editHistorySettings {
	root := historyRoot(col)
	if root == "" {
		return defaultEditHistorySettings()
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	return loadEditHistorySettings(root)
}

func loadEditHistorySettings(root string) editHistorySettings {
	d := defaultEditHistorySettings()
	b, err := os.ReadFile(filepath.Join(root, historySettingsFile))
	if err != nil {
		return d
	}
	var got editHistorySettings
	if json.Unmarshal(b, &got) != nil {
		return d
	}
	if got.Days < 1 {
		got.Days = 1
	}
	if got.Days > 3650 {
		got.Days = 3650
	}
	if got.MaxVersions < 1 {
		got.MaxVersions = 1
	}
	if got.MaxVersions > 200 {
		got.MaxVersions = 200
	}
	if got.MaxBytes < 1<<20 {
		got.MaxBytes = 1 << 20
	}
	if got.MaxBytes > 512<<20 {
		got.MaxBytes = 512 << 20
	}
	return got
}

// SaveEditHistorySettings 写入集合的清理设置，并立即按新设置清理一次。
func SaveEditHistorySettings(col *collection, s editHistorySettings) error {
	root := historyRoot(col)
	if root == "" {
		return errors.New(i18n.T("内置示例集合没有磁盘目录，不能保存设置"))
	}
	s = normalizeEditHistorySettings(s)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	if err := writeAtomic(filepath.Join(root, historySettingsFile), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if s.Enabled {
		_, _ = cleanupEditHistoryLocked(root, s, time.Now())
	}
	return nil
}

func normalizeEditHistorySettings(s editHistorySettings) editHistorySettings {
	d := defaultEditHistorySettings()
	if s.Days < 1 {
		s.Days = d.Days
	}
	if s.Days > 3650 {
		s.Days = 3650
	}
	if s.MaxVersions < 1 {
		s.MaxVersions = d.MaxVersions
	}
	if s.MaxVersions > 200 {
		s.MaxVersions = 200
	}
	if s.MaxBytes < 1<<20 {
		s.MaxBytes = d.MaxBytes
	}
	if s.MaxBytes > 512<<20 {
		s.MaxBytes = 512 << 20
	}
	return s
}

func loadEditHistoryIndex(dir string) (editHistoryIndex, bool) {
	var idx editHistoryIndex
	b, err := os.ReadFile(filepath.Join(dir, historyIndexFile))
	if err != nil {
		return idx, false
	}
	if json.Unmarshal(b, &idx) != nil {
		return idx, false
	}
	return idx, true
}

func saveEditHistoryIndex(dir string, idx editHistoryIndex) error {
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, historyIndexFile), append(b, '\n'), 0o644)
}

func newHistoryID(now time.Time) string {
	return fmt.Sprintf("%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)
}

// RecordEditRevision 在写盘成功后调用，old 是写之前的完整文件原文，cur 是写之后的内容。
// 内容没变时不记；记录失败不阻塞保存，由调用方决定是否提示。
func RecordEditRevision(col *collection, rel, uid, kind, name, source string, old, cur []byte) error {
	root := historyRoot(col)
	if root == "" || !historySafeRel(rel) || len(old) == 0 {
		return nil
	}
	if len(old) > historySkipFileBytes {
		return nil
	}
	key := historyKey(uid, rel)
	dir, ok := historyItemDir(root, key)
	if !ok {
		return nil
	}
	sum := sha256.Sum256(old)
	hash := hex.EncodeToString(sum[:])
	curSum := sha256.Sum256(cur)
	if hash == hex.EncodeToString(curSum[:]) {
		return nil
	}
	now := time.Now()

	historyMu.Lock()
	defer historyMu.Unlock()
	idx, loaded := loadEditHistoryIndex(dir)
	if !loaded {
		idx = editHistoryIndex{UID: uid, Rel: rel, Kind: kind, Name: name}
	}
	idx.UID, idx.Rel, idx.Kind, idx.Name = uid, rel, kind, name

	n := len(idx.Versions)
	if n > 0 {
		last := idx.Versions[n-1]
		if last.SHA256 == hash {
			return nil
		}
		// 连续自动保存合并：用这次的旧内容替换最后一条，时间也跟着更新。
		if source == "自动保存" && last.Source == "自动保存" && now.Sub(last.At) < historyMergeWindow {
			if p, ok := historySnapPath(root, key, last.ID); ok {
				if err := writeAtomic(p, old, 0o644); err == nil {
					idx.Versions[n-1].At = now
					idx.Versions[n-1].Size = len(old)
					idx.Versions[n-1].SHA256 = hash
					return saveEditHistoryIndex(dir, idx)
				}
			}
		}
		// 超大文档降频：距上一条不足 10 分钟就不再新增。
		if len(old) > historyLargeFileBytes && now.Sub(last.At) < historyLargeInterval {
			return nil
		}
	}

	id := newHistoryID(now)
	if p, ok := historySnapPath(root, key, id); ok {
		if err := writeAtomic(p, old, 0o644); err != nil {
			return err
		}
	}
	idx.Versions = append(idx.Versions, editHistoryVersion{
		ID: id, At: now, Source: source, Size: len(old), SHA256: hash,
	})
	if err := saveEditHistoryIndex(dir, idx); err != nil {
		return err
	}
	if s := loadEditHistorySettings(root); s.Enabled {
		_, _ = cleanupEditHistoryLocked(root, s, now)
	}
	return nil
}

// ListEditHistory 列出集合里有记录的每个文件及其版本，按最近保存时间从新到旧。
func ListEditHistory(col *collection) []editHistoryItem {
	root := historyRoot(col)
	if root == "" {
		return nil
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []editHistoryItem
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		idx, ok := loadEditHistoryIndex(filepath.Join(root, e.Name()))
		if !ok || len(idx.Versions) == 0 {
			continue
		}
		versions := append([]editHistoryVersion(nil), idx.Versions...)
		sort.Slice(versions, func(i, j int) bool { return versions[i].At.After(versions[j].At) })
		out = append(out, editHistoryItem{
			Key: e.Name(), UID: idx.UID, Rel: idx.Rel, Kind: idx.Kind,
			Name: idx.Name, Versions: versions,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Versions) == 0 || len(out[j].Versions) == 0 {
			return out[i].Name < out[j].Name
		}
		return out[i].Versions[0].At.After(out[j].Versions[0].At)
	})
	return out
}

// ReadEditHistorySnapshot 读取某个版本的完整原文。
func ReadEditHistorySnapshot(col *collection, key, id string) ([]byte, error) {
	root := historyRoot(col)
	if root == "" {
		return nil, errors.New(i18n.T("内置示例集合没有编辑记录"))
	}
	p, ok := historySnapPath(root, key, id)
	if !ok {
		return nil, errors.New(i18n.T("版本不存在"))
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	return os.ReadFile(p)
}

// currentFileUID 读取集合里当前文件的身份编号，用于恢复前校验。
func currentFileUID(col *collection, rel, kind string) string {
	path := filepath.Join(col.Dir, filepath.FromSlash(rel))
	if kind == "doc" {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		s := string(b)
		if !strings.HasPrefix(s, "---\n") {
			return ""
		}
		if end := strings.Index(s[4:], "\n---"); end >= 0 {
			var fm struct {
				UID string `yaml:"uid"`
			}
			if yaml.Unmarshal([]byte(s[4:4+end]), &fm) == nil {
				return fm.UID
			}
		}
		return ""
	}
	if rf, err := explorer.ReadRequest(path); err == nil {
		return rf.Meta.UID
	}
	return ""
}

// RestoreEditRevision 把某个版本写回原文件。写回前按 uid 校验文件身份，
// 并把恢复前的当前内容记一条「恢复」来源的版本，保证恢复本身可逆。
func RestoreEditRevision(col *collection, key, id string) error {
	root := historyRoot(col)
	if root == "" {
		return errors.New(i18n.T("内置示例集合没有编辑记录"))
	}
	dir, ok := historyItemDir(root, key)
	if !ok {
		return errors.New(i18n.T("版本不存在"))
	}
	historyMu.Lock()
	idx, loaded := loadEditHistoryIndex(dir)
	if !loaded || !historySafeRel(idx.Rel) {
		historyMu.Unlock()
		return errors.New(i18n.T("编辑记录索引损坏，无法恢复"))
	}
	var found *editHistoryVersion
	for i := range idx.Versions {
		if idx.Versions[i].ID == id {
			found = &idx.Versions[i]
			break
		}
	}
	if found == nil {
		historyMu.Unlock()
		return errors.New(i18n.T("版本不存在"))
	}
	snap, ok := historySnapPath(root, key, id)
	if !ok {
		historyMu.Unlock()
		return errors.New(i18n.T("版本不存在"))
	}
	content, err := os.ReadFile(snap)
	if err != nil {
		historyMu.Unlock()
		return err
	}
	path := filepath.Join(col.Dir, filepath.FromSlash(idx.Rel))
	old, _ := os.ReadFile(path)
	curUID := currentFileUID(col, idx.Rel, idx.Kind)
	if idx.UID != "" && curUID != idx.UID {
		historyMu.Unlock()
		return errors.New(i18n.T("当前文件的身份编号与记录不一致，不能恢复"))
	}
	historyMu.Unlock()

	if err := writeCollectionFile(col.Dir, path, content, 0o644); err != nil {
		return err
	}
	// 恢复动作本身也留一条记录，内容是恢复前的当前版本。
	return RecordEditRevision(col, idx.Rel, idx.UID, idx.Kind, idx.Name, "恢复", old, content)
}

// DeleteEditRevisions 删除指定版本或整个文件的编辑记录，不碰集合里的真实文件。
func DeleteEditRevisions(col *collection, key string, ids []string) error {
	root := historyRoot(col)
	if root == "" {
		return nil
	}
	dir, ok := historyItemDir(root, key)
	if !ok {
		return errors.New(i18n.T("版本不存在"))
	}
	remove := map[string]bool{}
	for _, id := range ids {
		remove[id] = true
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	idx, loaded := loadEditHistoryIndex(dir)
	if !loaded {
		return nil
	}
	keep := idx.Versions[:0]
	for _, v := range idx.Versions {
		if remove[v.ID] {
			if p, ok := historySnapPath(root, key, v.ID); ok {
				_ = os.Remove(p)
			}
			continue
		}
		keep = append(keep, v)
	}
	idx.Versions = keep
	if len(keep) == 0 {
		_ = os.Remove(filepath.Join(dir, historyIndexFile))
		_ = os.Remove(dir)
		return nil
	}
	return saveEditHistoryIndex(dir, idx)
}

// ClearEditHistory 清空整个集合的编辑记录，包括设置文件。
func ClearEditHistory(col *collection) error {
	root := historyRoot(col)
	if root == "" {
		return nil
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	return os.RemoveAll(root)
}

// CleanupEditHistory 按保存期限、单文件条数和总大小清理旧版本。
func CleanupEditHistory(col *collection) (int, error) {
	root := historyRoot(col)
	if root == "" {
		return 0, nil
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	s := loadEditHistorySettings(root)
	if !s.Enabled {
		return 0, nil
	}
	return cleanupEditHistoryLocked(root, s, time.Now())
}

func cleanupEditHistoryLocked(root string, s editHistorySettings, now time.Time) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, nil
	}
	cutoff := now.AddDate(0, 0, -s.Days)
	removed := 0
	type itemState struct {
		key      string
		dir      string
		idx      editHistoryIndex
		versions []editHistoryVersion
	}
	var items []itemState
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		idx, ok := loadEditHistoryIndex(dir)
		if !ok {
			continue
		}
		// 索引统一按时间从旧到新保存；每个文件至少留最新一条，避免恢复入口消失。
		sort.Slice(idx.Versions, func(i, j int) bool { return idx.Versions[i].At.Before(idx.Versions[j].At) })
		keep := make([]editHistoryVersion, 0, len(idx.Versions))
		for i, v := range idx.Versions {
			if i < len(idx.Versions)-1 && (v.At.Before(cutoff) || i < len(idx.Versions)-s.MaxVersions) {
				if p, ok := historySnapPath(root, e.Name(), v.ID); ok {
					_ = os.Remove(p)
				}
				removed++
				continue
			}
			keep = append(keep, v)
		}
		idx.Versions = keep
		if len(keep) == 0 {
			_ = os.Remove(filepath.Join(dir, historyIndexFile))
			_ = os.Remove(dir)
			continue
		}
		if err := saveEditHistoryIndex(dir, idx); err != nil {
			return removed, err
		}
		items = append(items, itemState{key: e.Name(), dir: dir, idx: idx, versions: keep})
	}
	// 总量超限：从最旧的开始删，仍保留每个文件的最新一条。
	total := int64(0)
	for _, it := range items {
		for _, v := range it.versions {
			total += int64(v.Size)
		}
	}
	for total > s.MaxBytes {
		oldestIdx, oldestVer := -1, -1
		var oldestAt time.Time
		for i, it := range items {
			for j := 0; j < len(it.versions)-1; j++ {
				if oldestIdx < 0 || it.versions[j].At.Before(oldestAt) {
					oldestIdx, oldestVer, oldestAt = i, j, it.versions[j].At
				}
			}
		}
		if oldestIdx < 0 {
			break
		}
		it := &items[oldestIdx]
		v := it.versions[oldestVer]
		if p, ok := historySnapPath(root, it.key, v.ID); ok {
			_ = os.Remove(p)
		}
		total -= int64(v.Size)
		removed++
		it.versions = append(it.versions[:oldestVer], it.versions[oldestVer+1:]...)
		it.idx.Versions = it.versions
		if err := saveEditHistoryIndex(it.dir, it.idx); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// UpdateEditHistoryRel 重命名请求或文档后更新记录里的相对路径，保持历史不断。
func UpdateEditHistoryRel(col *collection, oldRel, newRel, uid string) {
	root := historyRoot(col)
	if root == "" || !historySafeRel(newRel) {
		return
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	for _, key := range []string{historyKey(uid, oldRel), historyKey("", oldRel)} {
		dir, ok := historyItemDir(root, key)
		if !ok {
			continue
		}
		idx, ok := loadEditHistoryIndex(dir)
		if !ok || idx.Rel != oldRel {
			continue
		}
		idx.Rel = newRel
		if uid != "" {
			idx.UID = uid
		}
		_ = saveEditHistoryIndex(dir, idx)
		return
	}
}
