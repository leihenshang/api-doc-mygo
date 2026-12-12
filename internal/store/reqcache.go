package store

// 请求文件的解析缓存。
//
// reloadCollection 会对整个集合做全量重扫：1000 个请求意味着读 1000 个文件、
// 每个解析两遍 YAML（normalizeEnabled 反序列化后再序列化，share 再解一次），
// 实测 14s。而绝大多数重载只改了一个文件——其余 999 个的内容和上次完全一样。
//
// 缓存的就是「读文件 + 解 YAML」这一步的产物 *RequestFile：它只读，装配 *Request
// 时只被读取，所以可以安全复用。*Request 本身不缓存：UI 会就地改它（脏标记、
// 响应结果），共享同一个对象会让两处编辑互相看到对方未保存的状态。
//
// 失效判据是 mtime + size，不用内容哈希：哈希要求先读文件，那已经省掉了主要的
// 一次 I/O。mtime 精度不足（某些文件系统 1 秒）会漏掉同一秒内的连续写入，因此
// 写路径（保存/导入）显式调用 InvalidateRequest，不依赖时间戳。
//
// 缓存按集合目录分区，且有一个全局上限：关掉的集合不会永远占着解析结果。

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"api-doc-mygo/internal/explorer"

	"gopkg.in/yaml.v3"
)

// requestCacheEntry is one parsed file plus the file stat it was read at.
type requestCacheEntry struct {
	rf      *explorer.RequestFile
	hash    string // DiskHash of the bytes the file was parsed from
	modTime time.Time
	size    int64
	// at is when the entry was last used, for the LRU bound.
	at time.Time
}

// requestCacheMax bounds the total entries across collections. A hand-maintained
// collection is a few hundred requests, so this holds several open roots without
// letting a long session grow without limit.
const requestCacheMax = 4000

var requestCache = struct {
	sync.Mutex
	byRoot map[string]map[string]*requestCacheEntry
	n      int
}{byRoot: map[string]map[string]*requestCacheEntry{}}

// cachedRequestFile returns the parsed file when the on-disk file is unchanged
// since it was read. A miss returns nil so the caller reads and parses.
//
// info is the stat the caller already took: LoadRequestFile needs one per file
// either way, and stat is the syscall this cache is trying to avoid doubling.
func cachedRequestFile(path, root string, info os.FileInfo) (*explorer.RequestFile, string) {
	if info == nil {
		return nil, ""
	}
	key := filepath.Clean(path)
	requestCache.Lock()
	defer requestCache.Unlock()
	files := requestCache.byRoot[root]
	if files == nil {
		return nil, ""
	}
	e := files[key]
	if e == nil || !e.modTime.Equal(info.ModTime()) || e.size != info.Size() {
		return nil, ""
	}
	e.at = time.Now()
	return e.rf, e.hash
}

// storeRequestFile remembers a parsed file. The stat is taken by the caller from
// the same read, so a file that changed while we were parsing is stored under
// the older stamp and simply misses next time.
func storeRequestFile(path, root string, rf *explorer.RequestFile, hash string, info os.FileInfo) {
	if rf == nil || info == nil {
		return
	}
	key := filepath.Clean(path)
	requestCache.Lock()
	defer requestCache.Unlock()
	files := requestCache.byRoot[root]
	if files == nil {
		files = map[string]*requestCacheEntry{}
		requestCache.byRoot[root] = files
	}
	if _, exists := files[key]; !exists {
		requestCache.n++
	}
	files[key] = &requestCacheEntry{rf: rf, hash: hash, modTime: info.ModTime(), size: info.Size(), at: time.Now()}
	if requestCache.n > requestCacheMax {
		evictOldestLocked()
	}
}

// InvalidateRequest drops one file from the cache. The write paths call it so a
// save is visible to the next load even when mtime has not moved — a coarse
// timestamp would otherwise serve the pre-save parse.
func InvalidateRequest(path string) {
	key := filepath.Clean(path)
	requestCache.Lock()
	defer requestCache.Unlock()
	for root, files := range requestCache.byRoot {
		if _, ok := files[key]; ok {
			delete(files, key)
			requestCache.n--
			if len(files) == 0 {
				delete(requestCache.byRoot, root)
			}
		}
	}
}

// DropRequestCache forgets everything parsed for one root, for when the
// collection is closed or its directory is gone.
func DropRequestCache(root string) {
	requestCache.Lock()
	defer requestCache.Unlock()
	if files, ok := requestCache.byRoot[root]; ok {
		requestCache.n -= len(files)
		delete(requestCache.byRoot, root)
	}
}

// evictOldestLocked trims to the bound by dropping the least recently used
// entries. It runs only when the cache grew, so the O(n) scan is rare.
func evictOldestLocked() {
	for requestCache.n > requestCacheMax {
		var oldestRoot, oldestKey string
		var oldest time.Time
		for root, files := range requestCache.byRoot {
			for k, e := range files {
				if oldest.IsZero() || e.at.Before(oldest) {
					oldestRoot, oldestKey, oldest = root, k, e.at
				}
			}
		}
		if oldestKey == "" {
			return
		}
		files := requestCache.byRoot[oldestRoot]
		delete(files, oldestKey)
		requestCache.n--
		if len(files) == 0 {
			delete(requestCache.byRoot, oldestRoot)
		}
	}
}

// cachedRequestFileFor is cachedRequestFile for callers that already know the
// root, returning just the parsed file.
func cachedRequestFileFor(path, root string) *explorer.RequestFile {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	rf, _ := cachedRequestFile(path, root, info)
	return rf
}

// cloneExtra deep-copies a decoded YAML value.
//
// The cache shares parsed files between loads, so a caller that wants to mutate
// one (SaveRequest rebuilds the Extra map when it writes) must not hand out the
// shared map: a write would leak into the next load and the file on screen would
// gain fields nobody saved. Round-tripping through YAML keeps every nested map
// and slice independent without a hand-written copier for each shape.
func cloneExtra(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	b, err := yaml.Marshal(in)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := yaml.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// cloneDescs copies the path→remark map the body block keeps.
func cloneDescs(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// statFor returns the file's stat, reusing the directory walk's DirEntry when
// the caller has one. DirEntry.Info() is served from the directory read on most
// platforms, so this avoids a syscall per file.
func statFor(entry os.DirEntry, path string) (os.FileInfo, error) {
	if entry != nil {
		if info, err := entry.Info(); err == nil {
			return info, nil
		}
	}
	return os.Stat(path)
}

// dirSnapshot is the fingerprint a reload compares before parsing anything: the
// modtime of every directory in the collection, plus the manifest's size and
// content hash.
//
// Why directories: on every platform we target, creating, deleting or renaming an
// entry bumps the parent directory's mtime, so any structural change shows up
// here. Editing a file's *content* does not bump it — and that is deliberate:
// content changes are caught by the per-file cache, structure by this. Measured
// on Windows; see TestDirMtimeSemantics for the table and the Linux/macOS notes.
//
// Why not a single root mtime: a change inside a subdirectory does not propagate
// to its parent, so every directory has to be visited.
type dirSnapshot struct {
	// listing is the set of entry names in each directory, joined and sorted.
	// It is the platform-independent half of the fingerprint: a filesystem whose
	// directory mtime we cannot trust (network shares, some FUSE mounts) still
	// changes this the moment an entry is created, deleted or renamed, because
	// ReadDir has to enumerate it anyway. mtime then only adds the cheap case.
	listing  map[string]string
	manifest string // hash of opencollection.yml
	// sidecar is the hash of .sync.json, which carries state the collection
	// struct exposes (the binding and its pull cursor) but which lives outside
	// the tree and outside the manifest. Without it, writing that file would
	// leave the shortcut serving a struct whose cursor never advanced.
	sidecar string
	ok      bool
}

// takeDirSnapshot walks every directory of a collection. It costs one ReadDir per
// directory and no file reads. A failure returns ok=false, which callers treat as
// "cannot decide, do the full load": a wrong answer here would show stale data.
func takeDirSnapshot(root string) dirSnapshot {
	snap := dirSnapshot{listing: map[string]string{}}
	manifest := filepath.Join(root, "opencollection.yml")
	if b, err := os.ReadFile(manifest); err == nil {
		sum := sha256.Sum256(b)
		snap.manifest = hex.EncodeToString(sum[:])
	} else {
		return snap
	}
	snap.sidecar = fileHashIfExists(filepath.Join(root, ".sync.json"))

	var walk func(dir string) bool
	walk = func(dir string) bool {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		// Names sorted, so the fingerprint is the directory's contents and not the
		// order the filesystem happens to return them in.
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		snap.listing[dir] = strings.Join(names, "\x00")

		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			// Same exclusions LoadCollection applies: hidden directories and the
			// asset store are not part of the tree. `examples/` is read on demand
			// per request (LoadResponseExamples), never by LoadCollection, so
			// walking it would add cost for a change that cannot affect the tree.
			// `environments/` is likewise loaded into its own map, not the tree.
			if strings.HasPrefix(name, ".") || name == "assets" || name == "environments" || name == "examples" {
				continue
			}
			if !walk(filepath.Join(dir, name)) {
				return false
			}
		}
		return true
	}
	snap.ok = walk(root)
	return snap
}

// equal reports whether two snapshots describe the same on-disk structure.
func (s dirSnapshot) equal(o dirSnapshot) bool {
	if !s.ok || !o.ok || s.manifest != o.manifest || s.sidecar != o.sidecar || len(s.listing) != len(o.listing) {
		return false
	}
	for dir, names := range s.listing {
		if o.listing[dir] != names {
			return false
		}
	}
	return true
}

// collectionCache is the last tree built for a root, plus the snapshot it was
// built from. A load whose snapshot matches can hand this tree back untouched.
type collectionCacheEntry struct {
	snap dirSnapshot
	col  *collection
}

var collectionCache = struct {
	sync.Mutex
	byRoot map[string]*collectionCacheEntry
}{byRoot: map[string]*collectionCacheEntry{}}

// cachedCollection returns the previously built tree when the given snapshot
// still matches what the tree was built from. The caller passes the snapshot it
// took, so the directory is walked once per load, not twice.
func cachedCollection(root string, snap dirSnapshot) *collection {
	collectionCache.Lock()
	defer collectionCache.Unlock()
	e := collectionCache.byRoot[root]
	if e == nil || !e.snap.equal(snap) {
		return nil
	}
	return e.col
}

// storeCollection remembers a freshly built tree with the snapshot taken *before*
// it was built. An edit that races the load then fails the next comparison, which
// is the safe direction: one extra full load instead of stale data.
func storeCollection(root string, snap dirSnapshot, c *collection) {
	if c == nil || !snap.ok {
		return
	}
	collectionCache.Lock()
	defer collectionCache.Unlock()
	collectionCache.byRoot[root] = &collectionCacheEntry{snap: snap, col: c}
}

// DropCollectionCache forgets the shortcut for one root. Write paths that change
// a file's content without touching a directory's mtime call this.
func DropCollectionCache(root string) {
	collectionCache.Lock()
	defer collectionCache.Unlock()
	delete(collectionCache.byRoot, root)
}

// writeCollectionFile writes a file inside a collection and drops the structural
// shortcut for that root.
//
// Writing content does not bump the parent directory's mtime, so the directory
// snapshot alone cannot see an edit in place — the snapshot would keep matching
// and LoadCollection would hand back the pre-edit tree. Every write inside a
// collection goes through here so that rule lives in one place instead of
// sixteen, where one omission would be a "my edit disappeared" report.
func writeCollectionFile(root, path string, data []byte, perm os.FileMode) error {
	if err := os.WriteFile(path, data, perm); err != nil {
		return err
	}
	InvalidateRequest(path)
	DropCollectionCache(root)
	return nil
}

// fileHashIfExists hashes a file, or returns "" when it is absent. An absent file
// and an empty file are different states, so absence is not the hash of nothing.
func fileHashIfExists(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
